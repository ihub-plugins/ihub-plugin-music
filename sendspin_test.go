package main

import (
	"context"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"
	"golang.org/x/crypto/chacha20poly1305"
)

func TestScalePCM16ExactMath(t *testing.T) {
	in := []byte{1, 2, 3, 4, 5}
	if got := scalePCM16(in, 50, true); len(got) != 5 {
		t.Fatalf("muted scale length wrong: %v", got)
	}
	for _, b := range scalePCM16(in, 50, true) {
		if b != 0 {
			t.Fatal("muted scale must be all zeros")
		}
	}
	if got := scalePCM16(in, 0, false); len(got) != 5 {
		t.Fatalf("vol 0 scale length wrong: %v", got)
	}
	full := scalePCM16(in, 100, false)
	if string(full) != string(in) {
		t.Fatal("vol 100 should return chunk unchanged")
	}

	chunk := make([]byte, 7)
	samples := []int16{10000, -10000, -123}
	for i, s := range samples {
		binary.LittleEndian.PutUint16(chunk[i*2:], uint16(s))
	}
	chunk[6] = 0xFF
	got := scalePCM16(chunk, 50, false)
	if len(got) != 6 {
		t.Fatalf("expected odd tail dropped -> 6 bytes, got %d", len(got))
	}
	gain := math.Pow(0.5, 1.8)
	for i, s := range samples {
		want := int(float64(s) * gain) // truncates toward zero like Python int()
		gotS := int(binary.LittleEndian.Uint16(got[i*2:]))
		gotSigned := int(int16(gotS))
		if gotSigned != want {
			t.Fatalf("sample %d: expected %d, got %d", i, want, gotSigned)
		}
	}
	// Verify negative fractional sample truncates toward zero (e.g. -123 * 0.287 = -35.3 -> -35 not -36).
	negIn := make([]byte, 2)
	negS := int16(-123)
	binary.LittleEndian.PutUint16(negIn, uint16(negS))
	negOut := scalePCM16(negIn, 50, false)
	gotVal := int(int16(binary.LittleEndian.Uint16(negOut)))
	wantVal := int(-123.0 * gain)
	if wantVal == -36 {
		t.Fatalf("test vector sanity expected truncation -35, got %d", wantVal)
	}
	if gotVal != wantVal {
		t.Fatalf("negative trunc expected %d, got %d", wantVal, gotVal)
	}
}

func TestIdentityPersistenceAndPermissions(t *testing.T) {
	setupTempEnv(t)
	priv1, id1, err := loadOrCreateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	priv2, id2, err := loadOrCreateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if id1 != id2 || len(id1) != 43 || !equalBytes(priv1.Bytes(), priv2.Bytes()) {
		t.Fatalf("identity not persisted stably: %s vs %s", id1, id2)
	}
	path := filepath.Join(musicDataDir(), "sendspin_identity.json")
	data, _ := os.ReadFile(path)
	m := map[string]any{}
	_ = json.Unmarshal(data, &m)
	if s := asString(m["sk"]); len(s) != 43 {
		t.Fatalf("expected 43-char unpadded base64url sk, got %q", s)
	}
	st, _ := os.Stat(path)
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("identity file permission expected 0600, got %v", st.Mode().Perm())
	}
}

func equalBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ---- Test-side independent Noise initiator ----

type initNoise struct {
	h   []byte
	ck  []byte
	cs  cipher.AEAD
	n   uint64
}

func (hi *initNoise) hkdf(ikm []byte, n int) [][]byte {
	mac := hmac.New(sha256.New, hi.ck)
	mac.Write(ikm)
	prk := mac.Sum(nil)
	out := make([][]byte, 0, n)
	prev := []byte{}
	for i := 1; i <= n; i++ {
		m := hmac.New(sha256.New, prk)
		m.Write(prev)
		m.Write([]byte{byte(i)})
		prev = m.Sum(nil)
		out = append(out, prev)
	}
	return out
}

func (hi *initNoise) mixHash(d []byte) {
	s := sha256.Sum256(append(append([]byte(nil), hi.h...), d...))
	hi.h = s[:]
}

func (hi *initNoise) mixKey(d []byte) {
	o := hi.hkdf(d, 2)
	hi.ck = o[0]
	hi.cs, _ = chacha20poly1305.New(o[1])
	hi.n = 0
}

func (hi *initNoise) mixKeyAndHash(d []byte) {
	o := hi.hkdf(d, 3)
	hi.ck = o[0]
	hi.mixHash(o[1])
	hi.cs, _ = chacha20poly1305.New(o[2])
	hi.n = 0
}

func (hi *initNoise) nonce() []byte {
	b := make([]byte, 12)
	binary.LittleEndian.PutUint64(b[4:], hi.n)
	return b
}

func (hi *initNoise) enc(ad, pt []byte) []byte {
	out := hi.cs.Seal(nil, hi.nonce(), pt, ad)
	hi.n++
	return out
}

func dhPair(priv *ecdh.PrivateKey, pubBytes []byte) ([]byte, error) {
	pub, err := ecdh.X25519().NewPublicKey(pubBytes)
	if err != nil {
		return nil, err
	}
	return priv.ECDH(pub)
}

// testInitiatorMsg1 produces msg1 and returns a finisher that processes msg2 and yields transport send/recv.
func testInitiatorMsg1(prologue []byte, srvStatic *ecdh.PrivateKey, clientStaticPub []byte) ([]byte, func([]byte) (*noiseCipher, *noiseCipher, error), error) {
	proto := []byte("Noise_" + "KKpsk2_25519_ChaChaPoly_SHA256")
	h := sha256.Sum256(proto)
	hi := &initNoise{h: append([]byte(nil), h[:]...), ck: append([]byte(nil), h[:]...)}
	hi.mixHash(prologue)
	hi.mixHash(srvStatic.PublicKey().Bytes()) // initiator static pub pre-message
	hi.mixHash(clientStaticPub)               // responder static pub pre-message

	e1, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	ePub := e1.PublicKey().Bytes()
	hi.mixHash(ePub)
	hi.mixKey(ePub)
	if d, err := dhPair(e1, clientStaticPub); err != nil {
		return nil, nil, err
	} else {
		hi.mixKey(d) // es: DH(e_init, s_resp)
	}
	if d, err := dhPair(srvStatic, clientStaticPub); err != nil {
		return nil, nil, err
	} else {
		hi.mixKey(d) // ss: DH(s_init, s_resp)
	}
	ct1 := hi.enc(hi.h, []byte("{}"))
	hi.mixHash(ct1)
	msg1 := append(append([]byte(nil), ePub...), ct1...)

	finish := func(msg2 []byte) (*noiseCipher, *noiseCipher, error) {
		if len(msg2) < 32 {
			return nil, nil, errors.New("short msg2")
		}
		e2Pub, ct2 := msg2[:32], msg2[32:]
		hi.mixHash(e2Pub)
		hi.mixKey(e2Pub)
		dEE, err := dhPair(e1, e2Pub)
		if err != nil {
			return nil, nil, err
		}
		hi.mixKey(dEE) // ee
		dSE, err := dhPair(srvStatic, e2Pub)
		if err != nil {
			return nil, nil, err
		}
		hi.mixKey(dSE) // se: DH(s_init, e_resp)
		hi.mixKeyAndHash(sentinelPSK())
		// decrypt payload with current counter before mixHash(ct)
		pt, err := hi.cs.Open(nil, hi.nonce(), ct2, hi.h)
		if err != nil {
			return nil, nil, fmt.Errorf("decrypt msg2: %w", err)
		}
		hi.n++
		if string(pt) != "{}" {
			return nil, nil, fmt.Errorf("unexpected msg2 pt: %q", string(pt))
		}
		hi.mixHash(ct2)
		// HKDF split: k1 = initiator->responder (server send), k2 = responder->initiator (server recv)
		outs := hi.hkdf(nil, 2)
		sendCS, err := newNoiseCipher(outs[0])
		if err != nil {
			return nil, nil, err
		}
		recvCS, err := newNoiseCipher(outs[1])
		if err != nil {
			return nil, nil, err
		}
		return sendCS, recvCS, nil
	}
	return msg1, finish, nil
}

// ---- Test Sendspin WebSocket server harness ----

type spSrvCmd struct {
	fn   func(*spTestHandle) error
	done chan error
}

type spTestHandle struct {
	conn     *websocket.Conn
	sendCS   *noiseCipher
	clientCh chan []byte
	closedCh chan struct{}
	cmdCh    chan spSrvCmd
}

func (h *spTestHandle) do(fn func(*spTestHandle) error) error {
	d := make(chan error, 1)
	select {
	case h.cmdCh <- spSrvCmd{fn: fn, done: d}:
	case <-h.closedCh:
		return errors.New("server handle closed")
	}
	select {
	case err := <-d:
		return err
	case <-time.After(5 * time.Second):
		return errors.New("server cmd timeout")
	}
}

func (h *spTestHandle) sendPlainBinary(plain []byte) error {
	ct, err := h.sendCS.encrypt(nil, plain)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return h.conn.Write(ctx, websocket.MessageBinary, ct)
}

func (h *spTestHandle) sendCtrl(obj map[string]any) error {
	b, _ := json.Marshal(obj)
	return h.sendPlainBinary(append([]byte{0}, b...))
}

func (h *spTestHandle) sendAudio(pcm []byte) error {
	plain := make([]byte, 9+len(pcm))
	plain[0] = 4
	binary.BigEndian.PutUint64(plain[1:9], uint64(time.Now().UnixMicro()))
	copy(plain[9:], pcm)
	return h.sendPlainBinary(plain)
}

func readCtrlFrom(ch <-chan []byte, wantType string, timeout time.Duration) (map[string]any, error) {
	deadline := time.After(timeout)
	for {
		select {
		case raw, ok := <-ch:
			if !ok {
				return nil, errors.New("client stream closed")
			}
			if len(raw) < 1 || raw[0] != 0 {
				continue
			}
			m := map[string]any{}
			if json.Unmarshal(raw[1:], &m) != nil {
				continue
			}
			if m["type"] == wantType {
				return m, nil
			}
		case <-deadline:
			return nil, fmt.Errorf("timeout waiting for %s", wantType)
		}
	}
}

func waitCond(t *testing.T, desc string, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("condition not met within %v: %s", timeout, desc)
}

type spMockServer struct {
	m     *mockMA
	hs    []*httptest.Server
	hndl  chan *spTestHandle
}

func newCombinedMAAndSPServer(t *testing.T, m *mockMA, expectedToken string) (string, chan *spTestHandle) {
	t.Helper()
	handles := make(chan *spTestHandle, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sendspin" {
			m.handleHTTP(w, r)
			return
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		conn.SetReadLimit(4 * 1024 * 1024)
		go func() {
			defer conn.CloseNow()
			ctx := context.Background()
			// 1. Auth
			typ, authRaw, err := conn.Read(ctx)
			if err != nil || typ != websocket.MessageText {
				return
			}
			am := map[string]any{}
			_ = json.Unmarshal(authRaw, &am)
			clientID := asString(am["client_id"])
			if am["type"] != "auth" || asString(am["token"]) != expectedToken || clientID == "" {
				_ = conn.Write(ctx, websocket.MessageText, []byte(`{"type":"auth_error","error":"bad token"}`))
				return
			}
			if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"auth_ok"}`)); err != nil {
				return
			}
			// 2. client/init -> server/init
			typ, rawCinit, err := conn.Read(ctx)
			if err != nil || typ != websocket.MessageText {
				return
			}
			ci := map[string]any{}
			_ = json.Unmarshal(rawCinit, &ci)
			ciPayload, _ := ci["payload"].(map[string]any)
			if ci["type"] != "client/init" || asString(ciPayload["client_id"]) != clientID {
				t.Errorf("client/init mismatch: %s", rawCinit)
				return
			}
			clientStaticPub, err := b64uDec(clientID)
			if err != nil || len(clientStaticPub) != 32 {
				t.Errorf("invalid client_id")
				return
			}
			srvStatic, _ := ecdh.X25519().GenerateKey(rand.Reader)
			rawSinit, _ := json.Marshal(map[string]any{
				"type":    "server/init",
				"payload": map[string]any{"server_id": b64uEnc(srvStatic.PublicKey().Bytes())},
			})
			if err := conn.Write(ctx, websocket.MessageText, rawSinit); err != nil {
				return
			}
			// 3. Noise KKpsk2: server(initiator) sends msg1, receives msg2
			prologue := append(append([]byte(nil), rawCinit...), rawSinit...)
			msg1, finish, err := testInitiatorMsg1(prologue, srvStatic, clientStaticPub)
			if err != nil {
				t.Errorf("initiator msg1 err: %v", err)
				return
			}
			msg1JSON, _ := json.Marshal(map[string]any{
				"type":    "noise/handshake",
				"payload": map[string]any{"data": b64uEnc(msg1)},
			})
			if err := conn.Write(ctx, websocket.MessageText, msg1JSON); err != nil {
				return
			}
			_, msg2Raw, err := conn.Read(ctx)
			if err != nil {
				return
			}
			m2 := map[string]any{}
			_ = json.Unmarshal(msg2Raw, &m2)
			m2p, _ := m2["payload"].(map[string]any)
			msg2Bytes, err := b64uDec(asString(m2p["data"]))
			if err != nil || m2["type"] != "noise/handshake" {
				t.Errorf("invalid msg2 frame")
				return
			}
			sendCS, recvCS, err := finish(msg2Bytes)
			if err != nil {
				t.Errorf("finish noise: %v", err)
				return
			}

			h := &spTestHandle{
				conn:     conn,
				sendCS:   sendCS,
				clientCh: make(chan []byte, 256),
				closedCh: make(chan struct{}),
				cmdCh:    make(chan spSrvCmd),
			}
			// Single reader goroutine decrypts k2 stream sequentially.
			go func() {
				defer close(h.clientCh)
				defer close(h.closedCh)
				for {
					mt, data, rerr := conn.Read(ctx)
					if rerr != nil {
						return
					}
					if mt != websocket.MessageBinary {
						continue
					}
					plain, derr := recvCS.decrypt(nil, data)
					if derr != nil {
						t.Errorf("server recvCS decrypt failed: %v", derr)
						return
					}
					select {
					case h.clientCh <- plain:
					case <-ctx.Done():
						return
					}
				}
			}()

			// 4. server/hello -> expect client/hello + client/time
			if err := h.sendCtrl(map[string]any{"type": "server/hello", "payload": map[string]any{}}); err != nil {
				return
			}
			ch, err := readCtrlFrom(h.clientCh, "client/hello", 5*time.Second)
			if err != nil {
				t.Errorf("client/hello missing: %v", err)
				return
			}
			cp, _ := ch["payload"].(map[string]any)
			if cp["name"] != sendspinName || cp["player@v1_support"] == nil {
				t.Errorf("client/hello payload incomplete: %v", cp)
				return
			}
			if _, err := readCtrlFrom(h.clientCh, "client/time", 3*time.Second); err != nil {
				t.Errorf("client/time after hello missing: %v", err)
				return
			}
			// 5. server/activate -> expect client/state synchronized
			if err := h.sendCtrl(map[string]any{"type": "server/activate", "payload": map[string]any{}}); err != nil {
				return
			}
			csMsg, err := readCtrlFrom(h.clientCh, "client/state", 3*time.Second)
			if err != nil {
				t.Errorf("client/state missing: %v", err)
				return
			}
			csPayload, _ := csMsg["payload"].(map[string]any)
			cplayer, _ := csPayload["player"].(map[string]any)
			if cplayer["state"] != "synchronized" {
				t.Errorf("client/state must be synchronized: %v", cplayer)
			}

			handles <- h
			for {
				select {
				case <-h.closedCh:
					return
				case sc := <-h.cmdCh:
					err := sc.fn(h)
					sc.done <- err
				}
			}
		}()
	}))
	t.Cleanup(srv.Close)
	return srv.URL, handles
}

func TestSendspinEndToEndWSAndBusyLifecycle(t *testing.T) {
	setupTempEnv(t)
	tmpDir := t.TempDir()
	pidFile := filepath.Join(tmpDir, "ffplay.pid")
	outFile := filepath.Join(tmpDir, "out.pcm")
	fakeFF := writeFakeFFplayScript(t, fmt.Sprintf("echo $$ > %s\nexec cat > %s", pidFile, outFile))
	t.Setenv("IHUB_MUSIC_FFPLAY_BIN", fakeFF)
	(&stateStore{}).update(map[string]any{"local_volume": 70, "local_muted": false})

	m := newMockMA(t)
	srvURL, handles := newCombinedMAAndSPServer(t, m, "sp-secret-token")
	u, tok := srvURL, "sp-secret-token"
	if _, err := saveCredentials(&u, &tok); err != nil {
		t.Fatal(err)
	}

	app := NewApp()
	defer app.Close()
	h := NewHandler(app)

	var h1 *spTestHandle
	select {
	case h1 = <-handles:
	case <-time.After(8 * time.Second):
		t.Fatal("Sendspin bridge did not connect and complete handshake in time")
	}
	waitCond(t, "sendspin connected", 3*time.Second, func() bool { return app.sendspin.isConnected() })

	// Initial client/state after server/activate must report volume 70.
	// (Consumed in handshake only state type check; volume check via current volMute.)
	if v, m := app.sendspin.volMute(); v != 70 || m {
		t.Fatalf("initial volume expected 70/false, got %d/%v", v, m)
	}

	// Push volume via server/command -> local PCM scale updated and client/state pushed.
	err := h1.do(func(s *spTestHandle) error {
		return s.sendCtrl(map[string]any{
			"type": "server/command", "payload": map[string]any{"player": map[string]any{"command": "volume", "volume": 40}},
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	waitCond(t, "volume synced to 40", 3*time.Second, func() bool {
		v, _ := app.sendspin.volMute()
		return v == 40
	})
	// Wait for outgoing client/state with volume 40.
	deadline := time.Now().Add(3 * time.Second)
	foundState := false
	for time.Now().Before(deadline) && !foundState {
		// Drain clientCh non-blocking in short windows.
		select {
		case raw := <-h1.clientCh:
			m := map[string]any{}
			if len(raw) > 1 && raw[0] == 0 && json.Unmarshal(raw[1:], &m) == nil && m["type"] == "client/state" {
				p := m["payload"].(map[string]any)["player"].(map[string]any)
				if asIntVal(p["volume"]) == 40 {
					foundState = true
				}
			}
		case <-time.After(50 * time.Millisecond):
		}
	}
	if !foundState {
		t.Fatal("expected client/state push after server/command volume change")
	}

	// Fragmented server/command message (mtype==1, START/flags/END) -> volume 66.
	err = h1.do(func(s *spTestHandle) error {
		payload, _ := json.Marshal(map[string]any{
			"type": "server/command", "payload": map[string]any{"player": map[string]any{"command": "volume", "volume": 66}},
		})
		// Inner plaintext: 0x00 + JSON
		inner := append([]byte{0}, payload...)
		// Fragment 1: type=1, flags=START(2), orig=inner[0]=0, bytes of inner[1:n1]
		n1 := len(inner) / 3
		frag1 := append([]byte{1, 2, inner[0]}, inner[1:n1]...)
		n2 := 2 * len(inner) / 3
		frag2 := append([]byte{1, 0}, inner[n1:n2]...)
		frag3 := append([]byte{1, 1}, inner[n2:]...)
		if err := s.sendPlainBinary(frag1); err != nil {
			return err
		}
		time.Sleep(10 * time.Millisecond)
		if err := s.sendPlainBinary(frag2); err != nil {
			return err
		}
		time.Sleep(10 * time.Millisecond)
		return s.sendPlainBinary(frag3)
	})
	if err != nil {
		t.Fatal(err)
	}
	waitCond(t, "fragmented volume command applied (66)", 3*time.Second, func() bool {
		v, _ := app.sendspin.volMute()
		return v == 66
	})

	// stream/start -> ffplay spawns on stdin pipe, but busy stays false until PCM flows.
	err = h1.do(func(s *spTestHandle) error {
		return s.sendCtrl(map[string]any{
			"type": "stream/start", "payload": map[string]any{"player": map[string]any{"sample_rate": 48000, "channels": 2, "bit_depth": 16}},
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	waitCond(t, "sink running", 3*time.Second, app.sendspin.sink.isRunning)

	// Feed PCM frames continuously -> busy flips true and /health reports busy:true.
	pcm := make([]byte, 1920)
	for i := range pcm {
		pcm[i] = byte(i % 251)
	}
	stopFeed := make(chan struct{})
	feedDone := make(chan struct{})
	go func() {
		defer close(feedDone)
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stopFeed:
				return
			case <-ticker.C:
				_ = h1.do(func(s *spTestHandle) error { return s.sendAudio(pcm) })
			}
		}
	}()
	waitCond(t, "busy becomes true during PCM stream", 3*time.Second, func() bool { return app.Busy() })
	code, _, raw := doReq(t, h, "GET", "/health", nil)
	if code != 200 || decodeObj(t, raw)["busy"] != true {
		t.Fatalf("expected /health busy=true while PCM flows, got %d %s", code, raw)
	}
	// Let several PCM chunks flow so sink busy and audio pipe stay warm.
	time.Sleep(200 * time.Millisecond)
	close(stopFeed)
	<-feedDone

	// Read pid and verify PCM bytes arrived at fake ffplay stdin.
	var childPID int
	waitCond(t, "fake ffplay pidfile written", 3*time.Second, func() bool {
		pidData, err := os.ReadFile(pidFile)
		if err != nil || len(pidData) == 0 {
			return false
		}
		childPID, _ = strconv.Atoi(string(bytesTrim(pidData)))
		return childPID > 0
	})

	// stream/end -> stops ffplay and busy becomes false immediately.
	err = h1.do(func(s *spTestHandle) error {
		return s.sendCtrl(map[string]any{"type": "stream/end", "payload": map[string]any{}})
	})
	if err != nil {
		t.Fatal(err)
	}
	waitCond(t, "sink stopped on stream/end", 3*time.Second, func() bool { return !app.sendspin.sink.isRunning() })
	if app.Busy() {
		t.Fatal("expected busy=false right after stream/end")
	}
	_, _, raw = doReq(t, h, "GET", "/health", nil)
	if decodeObj(t, raw)["busy"] != false {
		t.Fatalf("expected /health busy=false after stream/end, got %s", raw)
	}
	waitCond(t, "child process reaped (ESRCH)", 3*time.Second, func() bool {
		return syscall.Kill(childPID, 0) == syscall.ESRCH
	})
	if outData, _ := os.ReadFile(outFile); len(outData) == 0 {
		t.Fatal("fake ffplay output file should contain PCM bytes")
	}

	// If ffplay exits on its own, sink isRunning and busy must become false.
	app.sendspin.sink.ffplayBin = writeFakeFFplayScript(t, "sleep 0.05; exit 0")
	app.sendspin.sink.startStream(48000, 2, 16)
	app.sendspin.sink.feed(pcm)
	waitCond(t, "sink auto-exit detection", 3*time.Second, func() bool { return !app.sendspin.sink.isRunning() })
	if app.Busy() {
		t.Fatal("busy must be false after ffplay process exits")
	}

	// shutdown must close WS, stop sink, and reset started so a later login restarts it.
	app.sendspin.shutdown()
	waitCond(t, "WS closed on shutdown", 3*time.Second, func() bool {
		select {
		case <-h1.closedCh:
			return true
		default:
			return false
		}
	})
	if app.sendspin.isConnected() {
		t.Fatal("connected must be false after shutdown")
	}

	// Restart via ensureStarted -> second connection handshakes and activates (logout/login bug fix).
	app.sendspin.ensureStarted()
	select {
	case h2 := <-handles:
		waitCond(t, "sendspin reconnected", 3*time.Second, app.sendspin.isConnected)
		_ = h2.do(func(s *spTestHandle) error { return s.conn.Close(websocket.StatusNormalClosure, "done") })
	case <-time.After(10 * time.Second):
		t.Fatal("Sendspin bridge failed to restart after shutdown")
	}
}

func bytesTrim(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r' || b[len(b)-1] == ' ') {
		b = b[:len(b)-1]
	}
	return b
}
