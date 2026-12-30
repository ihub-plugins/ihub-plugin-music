package main

import (
	"bytes"
	"context"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"golang.org/x/crypto/chacha20poly1305"
	kit "ihub-plugin-music/kit"
)

var errReconnectRequested = errors.New("reconnect requested")

func b64uEnc(raw []byte) string {
	return base64.RawURLEncoding.EncodeToString(raw)
}

func b64uDec(text string) ([]byte, error) {
	s := strings.TrimSpace(text)
	s = strings.TrimRight(s, "=")
	return base64.RawURLEncoding.DecodeString(s)
}

type noiseCipher struct {
	aead cipher.AEAD
	n    uint64
}

func newNoiseCipher(key []byte) (*noiseCipher, error) {
	if len(key) == 0 {
		return &noiseCipher{}, nil
	}
	aead, err := chacha20poly1305.New(key)
	if err != nil {
		return nil, err
	}
	return &noiseCipher{aead: aead}, nil
}

func (c *noiseCipher) nonce() []byte {
	nb := make([]byte, 12)
	binary.LittleEndian.PutUint64(nb[4:], c.n)
	return nb
}

func (c *noiseCipher) encrypt(ad, pt []byte) ([]byte, error) {
	if c.aead == nil {
		return pt, nil
	}
	out := c.aead.Seal(nil, c.nonce(), pt, ad)
	c.n++
	return out, nil
}

func (c *noiseCipher) decrypt(ad, ct []byte) ([]byte, error) {
	if c.aead == nil {
		return ct, nil
	}
	out, err := c.aead.Open(nil, c.nonce(), ct, ad)
	if err != nil {
		return nil, err
	}
	c.n++
	return out, nil
}

func noiseHKDF(ck, ikm []byte, count int) [][]byte {
	mac := hmac.New(sha256.New, ck)
	mac.Write(ikm)
	prk := mac.Sum(nil)
	out := make([][]byte, 0, count)
	var prev []byte
	for i := 1; i <= count; i++ {
		m := hmac.New(sha256.New, prk)
		m.Write(prev)
		m.Write([]byte{byte(i)})
		prev = m.Sum(nil)
		out = append(out, prev)
	}
	return out
}

func mixHash(h []byte, data []byte) []byte {
	s := sha256.Sum256(append(append([]byte{}, h...), data...))
	return s[:]
}

type noiseResponder struct {
	h    []byte
	ck   []byte
	cs   *noiseCipher
	s    *ecdh.PrivateKey
	sPub []byte
	rs   *ecdh.PublicKey
	re   *ecdh.PublicKey
}

func newNoiseResponder(prologue, localPrivBytes, rsBytes []byte) (*noiseResponder, error) {
	curve := ecdh.X25519()
	s, err := curve.NewPrivateKey(localPrivBytes)
	if err != nil {
		return nil, err
	}
	rs, err := curve.NewPublicKey(rsBytes)
	if err != nil {
		return nil, err
	}
	proto := "Noise_" + "KKpsk2_25519_ChaChaPoly_SHA256"
	pb := []byte(proto)
	var h []byte
	if len(pb) <= 32 {
		h = append(append([]byte{}, pb...), make([]byte, 32-len(pb))...)
	} else {
		sum := sha256.Sum256(pb)
		h = sum[:]
	}
	cs, _ := newNoiseCipher(nil)
	nr := &noiseResponder{
		h:    append([]byte(nil), h...),
		ck:   append([]byte(nil), h...),
		cs:   cs,
		s:    s,
		sPub: s.PublicKey().Bytes(),
		rs:   rs,
	}
	nr.h = mixHash(nr.h, prologue)
	nr.h = mixHash(nr.h, rsBytes)
	nr.h = mixHash(nr.h, nr.sPub)
	return nr, nil
}

func (nr *noiseResponder) mixKey(ikm []byte) error {
	outs := noiseHKDF(nr.ck, ikm, 2)
	nr.ck = outs[0]
	cs, err := newNoiseCipher(outs[1])
	if err != nil {
		return err
	}
	nr.cs = cs
	return nil
}

func (nr *noiseResponder) mixKeyAndHash(ikm []byte) error {
	outs := noiseHKDF(nr.ck, ikm, 3)
	nr.ck = outs[0]
	nr.h = mixHash(nr.h, outs[1])
	cs, err := newNoiseCipher(outs[2])
	if err != nil {
		return err
	}
	nr.cs = cs
	return nil
}

func (nr *noiseResponder) dh(priv *ecdh.PrivateKey, pub *ecdh.PublicKey) ([]byte, error) {
	return priv.ECDH(pub)
}

func (nr *noiseResponder) readMsg1(data []byte) error {
	if len(data) < 32 {
		return errors.New("noise msg1 too short")
	}
	reBytes, rest := data[:32], data[32:]
	re, err := ecdh.X25519().NewPublicKey(reBytes)
	if err != nil {
		return err
	}
	nr.re = re
	nr.h = mixHash(nr.h, reBytes)
	if err := nr.mixKey(reBytes); err != nil {
		return err
	}
	d1, err := nr.dh(nr.s, re)
	if err != nil {
		return err
	}
	if err := nr.mixKey(d1); err != nil {
		return err
	}
	d2, err := nr.dh(nr.s, nr.rs)
	if err != nil {
		return err
	}
	if err := nr.mixKey(d2); err != nil {
		return err
	}
	if _, err := nr.cs.decrypt(nr.h, rest); err != nil {
		return err
	}
	nr.h = mixHash(nr.h, rest)
	return nil
}

func (nr *noiseResponder) writeMsg2(psk []byte) ([]byte, error) {
	if nr.re == nil {
		return nil, errors.New("missing remote ephemeral key")
	}
	ePriv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	ePubBytes := ePriv.PublicKey().Bytes()
	nr.h = mixHash(nr.h, ePubBytes)
	if err := nr.mixKey(ePubBytes); err != nil {
		return nil, err
	}
	if d, err := nr.dh(ePriv, nr.re); err != nil {
		return nil, err
	} else if err := nr.mixKey(d); err != nil {
		return nil, err
	}
	if d, err := nr.dh(ePriv, nr.rs); err != nil {
		return nil, err
	} else if err := nr.mixKey(d); err != nil {
		return nil, err
	}
	if err := nr.mixKeyAndHash(psk); err != nil {
		return nil, err
	}
	ct, err := nr.cs.encrypt(nr.h, []byte("{}"))
	if err != nil {
		return nil, err
	}
	nr.h = mixHash(nr.h, ct)
	return append(append([]byte{}, ePubBytes...), ct...), nil
}

func (nr *noiseResponder) split() (*noiseCipher, *noiseCipher, error) {
	outs := noiseHKDF(nr.ck, nil, 2)
	recvCS, err := newNoiseCipher(outs[0])
	if err != nil {
		return nil, nil, err
	}
	sendCS, err := newNoiseCipher(outs[1])
	if err != nil {
		return nil, nil, err
	}
	return recvCS, sendCS, nil
}

func sentinelPSK() []byte {
	sum := sha256.Sum256([]byte("sendspin-sentinel-psk-v1"))
	return sum[:]
}

func loadOrCreateIdentity() (*ecdh.PrivateKey, string, error) {
	dir := musicDataDir()
	path := filepath.Join(dir, "sendspin_identity.json")
	curve := ecdh.X25519()
	if data, err := os.ReadFile(path); err == nil {
		m := map[string]any{}
		if json.Unmarshal(data, &m) == nil {
			if raw, derr := b64uDec(asString(m["sk"])); derr == nil && len(raw) == 32 {
				if priv, kerr := curve.NewPrivateKey(raw); kerr == nil {
					return priv, b64uEnc(priv.PublicKey().Bytes()), nil
				}
			}
		}
	}
	priv, err := curve.GenerateKey(rand.Reader)
	if err != nil {
		return nil, "", err
	}
	b, _ := json.Marshal(map[string]string{"sk": b64uEnc(priv.Bytes())})
	b = append(b, '\n')
	if err := kit.WriteFileAtomic(path, b, 0o600); err != nil {
		return nil, "", err
	}
	return priv, b64uEnc(priv.PublicKey().Bytes()), nil
}

type wsInMsg struct {
	typ websocket.MessageType
	b   []byte
	err error
}

type wsInbox struct {
	ctx context.Context
	ch  chan wsInMsg
}

func (in *wsInbox) next(timeout time.Duration) (wsInMsg, error) {
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case m, ok := <-in.ch:
		if !ok {
			return wsInMsg{}, errors.New("websocket reader closed")
		}
		if m.err != nil {
			return wsInMsg{}, m.err
		}
		return m, nil
	case <-in.ctx.Done():
		return wsInMsg{}, in.ctx.Err()
	case <-t.C:
		return wsInMsg{}, errors.New("websocket receive timeout")
	}
}

type spSession struct {
	ctx    context.Context
	conn   *websocket.Conn
	sendCS *noiseCipher
	sendMu sync.Mutex
	bridge *SendspinBridge
}

func (sess *spSession) sendCtrl(obj any) error {
	b, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	plain := append([]byte{0}, b...)
	sess.sendMu.Lock()
	defer sess.sendMu.Unlock()
	ct, err := sess.sendCS.encrypt(nil, plain)
	if err != nil {
		return err
	}
	wctx, cancel := context.WithTimeout(sess.ctx, 5*time.Second)
	defer cancel()
	return sess.conn.Write(wctx, websocket.MessageBinary, ct)
}

func (sess *spSession) pushState() error {
	vol, muted := sess.bridge.volMute()
	return sess.sendCtrl(map[string]any{
		"type": "client/state",
		"payload": map[string]any{
			"player": map[string]any{
				"state":              "synchronized",
				"volume":             vol,
				"muted":              muted,
				"supported_commands": []string{"volume", "mute"},
			},
		},
	})
}

func (sess *spSession) sendTime() {
	_ = sess.sendCtrl(map[string]any{
		"type": "client/time",
		"payload": map[string]any{
			"client_transmitted": time.Since(sess.bridge.createdMono).Microseconds(),
		},
	})
}

type SendspinBridge struct {
	mu           sync.Mutex
	state        *stateStore
	sink         *PcmSink
	volume       int
	muted        bool
	connected    bool
	maPlayerID   string
	lastError    string
	started      bool
	currentURL   string
	currentToken string
	cancel       context.CancelFunc
	reconnectCh  chan struct{}
	runWG        sync.WaitGroup
	activeSess   *spSession
	ffplayBin    string
	createdMono  time.Time
}

func NewSendspinBridge(state *stateStore) *SendspinBridge {
	saved := state.read()
	vol := 80
	if f, ok := toFloat(saved["local_volume"]); ok {
		vol = clamp(int(f), 0, 100)
	}
	b := &SendspinBridge{
		state:       state,
		volume:      vol,
		muted:       asBool(saved["local_muted"]),
		maPlayerID:  asString(saved["sendspin_player_id"]),
		createdMono: time.Now(),
	}
	b.sink = newPcmSink(b.volMute)
	return b
}

func (b *SendspinBridge) setFFplayBin(bin string) {
	b.mu.Lock()
	b.ffplayBin = bin
	b.sink.ffplayBin = bin
	b.mu.Unlock()
}

func (b *SendspinBridge) volMute() (int, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.volume, b.muted
}

func (b *SendspinBridge) available() bool {
	b.mu.Lock()
	bin := b.ffplayBin
	b.mu.Unlock()
	if bin != "" || os.Getenv("IHUB_MUSIC_FFPLAY_BIN") != "" {
		return true
	}
	return findFFplay() != ""
}

func (b *SendspinBridge) isConnected() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.connected
}

func (b *SendspinBridge) maPlayerIDValue() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.maPlayerID
}

func (b *SendspinBridge) setMAPlayerID(pid string) {
	if pid == "" {
		return
	}
	b.mu.Lock()
	changed := b.maPlayerID != pid
	if changed {
		b.maPlayerID = pid
	}
	b.mu.Unlock()
	if changed {
		b.state.update(map[string]any{"sendspin_player_id": pid})
	}
}

func (b *SendspinBridge) ensureStarted() {
	if !b.available() {
		return
	}
	u, tok := getCredentials()
	if u == "" || tok == "" {
		return
	}
	b.mu.Lock()
	if b.started {
		changed := u != b.currentURL || tok != b.currentToken
		b.currentURL, b.currentToken = u, tok
		b.mu.Unlock()
		if changed {
			b.notifyReconnect()
		}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	b.cancel = cancel
	b.reconnectCh = make(chan struct{}, 4)
	b.currentURL, b.currentToken = u, tok
	b.started = true
	reconnectCh := b.reconnectCh
	b.runWG.Add(1)
	b.mu.Unlock()

	go func() {
		defer b.runWG.Done()
		b.supervisor(ctx, reconnectCh)
	}()
}

func (b *SendspinBridge) notifyReconnect() {
	b.mu.Lock()
	ch := b.reconnectCh
	started := b.started
	b.mu.Unlock()
	if started && ch != nil {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// shutdown stops the bridge completely and resets started=false so it can be restarted.
func (b *SendspinBridge) shutdown() {
	b.mu.Lock()
	cancel := b.cancel
	ch := b.reconnectCh
	b.started = false
	b.connected = false
	b.activeSess = nil
	b.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if ch != nil {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	b.sink.stop()
	// Wait for supervisor to finish (bounded so shutdown never hangs).
	done := make(chan struct{})
	go func() { b.runWG.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
}

func (b *SendspinBridge) setConnected(v bool) {
	b.mu.Lock()
	b.connected = v
	b.mu.Unlock()
}

func (b *SendspinBridge) supervisor(ctx context.Context, reconnectCh chan struct{}) {
	defer b.sink.stop()
	backoff := time.Second
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		u, tok := getCredentials()
		if u == "" || tok == "" {
			b.setConnected(false)
			select {
			case <-ctx.Done():
				return
			case <-reconnectCh:
			case <-time.After(2 * time.Second):
			}
			continue
		}
		err := b.connectOnce(ctx, u, tok, reconnectCh)
		b.sink.stop()
		b.setConnected(false)
		if ctx.Err() != nil {
			return
		}
		if err == nil || errors.Is(err, errReconnectRequested) {
			backoff = time.Second
		} else {
			b.mu.Lock()
			b.lastError = err.Error()
			b.mu.Unlock()
		}
		if errors.Is(err, errReconnectRequested) {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-reconnectCh:
			backoff = time.Second
			continue
		case <-time.After(backoff):
			backoff = time.Duration(float64(backoff) * 1.6)
			if backoff > 15*time.Second {
				backoff = 15 * time.Second
			}
		}
	}
}

func wsURLForServer(serverURL string) string {
	u := strings.Replace(serverURL, "http://", "ws://", 1)
	u = strings.Replace(u, "https://", "wss://", 1)
	return strings.TrimRight(u, "/") + "/sendspin"
}

func writeJSONText(ctx context.Context, conn *websocket.Conn, v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	wctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := conn.Write(wctx, websocket.MessageText, b); err != nil {
		return nil, err
	}
	return b, nil
}

func (b *SendspinBridge) connectOnce(ctx context.Context, serverURL, token string, reconnectCh chan struct{}) error {
	priv, clientID, err := loadOrCreateIdentity()
	if err != nil {
		return err
	}
	wsURL := wsURLForServer(serverURL)
	dialCtx, dialCancel := context.WithTimeout(ctx, 10*time.Second)
	conn, _, err := websocket.Dial(dialCtx, wsURL, nil)
	dialCancel()
	if err != nil {
		return err
	}
	conn.SetReadLimit(4 * 1024 * 1024)
	defer conn.CloseNow()

	in := &wsInbox{ctx: ctx, ch: make(chan wsInMsg, 32)}
	go func() {
		defer close(in.ch)
		for {
			typ, data, rerr := conn.Read(ctx)
			if rerr != nil {
				select {
				case in.ch <- wsInMsg{err: rerr}:
				case <-ctx.Done():
				default:
				}
				return
			}
			select {
			case in.ch <- wsInMsg{typ: typ, b: data}:
			case <-ctx.Done():
				return
			}
		}
	}()

	// 1. Auth proxy message
	if _, err := writeJSONText(ctx, conn, map[string]any{
		"type": "auth", "token": token, "client_id": clientID,
	}); err != nil {
		return err
	}
	am, err := in.next(8 * time.Second)
	if err != nil {
		return err
	}
	if am.typ == websocket.MessageText {
		ao := map[string]any{}
		if json.Unmarshal(am.b, &ao) == nil {
			if ao["type"] == "auth_error" || asBool(ao["error"]) {
				return errors.New("Sendspin proxy auth failed")
			}
		}
	}

	// 2. client/init -> server/init
	rawCinit, err := writeJSONText(ctx, conn, map[string]any{
		"type": "client/init",
		"payload": map[string]any{
			"client_id": clientID, "version": 1, "suite": "25519_ChaChaPoly_SHA256",
		},
	})
	if err != nil {
		return err
	}
	sm, err := in.next(8 * time.Second)
	if err != nil {
		return err
	}
	if sm.typ != websocket.MessageText {
		return errors.New("Expected text server/init")
	}
	rawSinit := sm.b
	sinit := map[string]any{}
	if err := json.Unmarshal(rawSinit, &sinit); err != nil || sinit["type"] != "server/init" {
		return errors.New("Sendspin server refused init")
	}
	sPayload, _ := sinit["payload"].(map[string]any)
	serverPubBytes, err := b64uDec(asString(sPayload["server_id"]))
	if err != nil || len(serverPubBytes) != 32 {
		return errors.New("Invalid server_id in server/init")
	}

	// 3. Noise KKpsk2 responder
	prologue := append(append([]byte{}, rawCinit...), rawSinit...)
	hs, err := newNoiseResponder(prologue, priv.Bytes(), serverPubBytes)
	if err != nil {
		return err
	}
	m1, err := in.next(8 * time.Second)
	if err != nil {
		return err
	}
	msg1 := map[string]any{}
	if err := json.Unmarshal(m1.b, &msg1); err != nil || msg1["type"] != "noise/handshake" {
		return errors.New("Unexpected handshake frame")
	}
	msg1Payload, _ := msg1["payload"].(map[string]any)
	msg1Bytes, err := b64uDec(asString(msg1Payload["data"]))
	if err != nil {
		return err
	}
	if err := hs.readMsg1(msg1Bytes); err != nil {
		return err
	}
	msg2Bytes, err := hs.writeMsg2(sentinelPSK())
	if err != nil {
		return err
	}
	if _, err := writeJSONText(ctx, conn, map[string]any{
		"type":    "noise/handshake",
		"payload": map[string]any{"data": b64uEnc(msg2Bytes)},
	}); err != nil {
		return err
	}

	recvCS, sendCS, err := hs.split()
	if err != nil {
		return err
	}
	sess := &spSession{ctx: ctx, conn: conn, sendCS: sendCS, bridge: b}
	b.mu.Lock()
	b.activeSess = sess
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		if b.activeSess == sess {
			b.activeSess = nil
		}
		b.mu.Unlock()
	}()

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	// Send goodbye best-effort on exit using a fresh short-lived context.
	defer func() {
		gctx, gcancel := context.WithTimeout(context.Background(), time.Second)
		defer gcancel()
		gb, _ := json.Marshal(map[string]any{"type": "client/goodbye", "payload": map[string]any{"reason": "shutdown"}})
		sess.sendMu.Lock()
		if ct, err := sess.sendCS.encrypt(nil, append([]byte{0}, gb...)); err == nil {
			_ = conn.Write(gctx, websocket.MessageBinary, ct)
		}
		sess.sendMu.Unlock()
	}()

	var fragOrig byte
	var fragBuf bytes.Buffer
	fragActive := false

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-reconnectCh:
			return errReconnectRequested
		case <-ticker.C:
			sess.sendTime()
		case m, ok := <-in.ch:
			if !ok || m.err != nil {
				if m.err != nil {
					return m.err
				}
				return errors.New("websocket closed")
			}
			if m.typ != websocket.MessageBinary {
				continue
			}
			plain, err := recvCS.decrypt(nil, m.b)
			if err != nil {
				return err
			}
			if len(plain) == 0 {
				continue
			}
			mtype := plain[0]
			if mtype == 1 {
				if len(plain) < 2 {
					continue
				}
				flags := plain[1]
				if flags&252 != 0 {
					fragActive = false
					fragBuf.Reset()
					continue
				}
				if flags&2 != 0 {
					if len(plain) < 3 {
						continue
					}
					fragActive = true
					fragOrig = plain[2]
					fragBuf.Reset()
					fragBuf.Write(plain[3:])
				} else {
					if !fragActive {
						continue
					}
					fragBuf.Write(plain[2:])
				}
				if fragBuf.Len() > 4*1024*1024 {
					fragActive = false
					fragBuf.Reset()
					continue
				}
				if flags&1 == 0 {
					continue
				}
				plain = append([]byte{fragOrig}, fragBuf.Bytes()...)
				fragActive = false
				fragBuf.Reset()
				mtype = plain[0]
			} else {
				fragActive = false
				fragBuf.Reset()
			}

			switch mtype {
			case 0:
				msg := map[string]any{}
				if err := json.Unmarshal(plain[1:], &msg); err != nil {
					continue
				}
				tname := asString(msg["type"])
				payload, _ := msg["payload"].(map[string]any)
				switch tname {
				case "server/hello":
					if err := sess.sendCtrl(map[string]any{
						"type": "client/hello",
						"payload": map[string]any{
							"name":                   sendspinName,
							"supported_roles":        []string{"player@v1", "controller@v1", "metadata@v1"},
							"supported_pair_methods": map[string]any{},
							"unpaired_access":        map[string]any{"enabled": true},
							"device_info": map[string]any{
								"product_name": "ihub Music", "manufacturer": "ihub", "software_version": "0.1.1",
							},
							"player@v1_support": map[string]any{
								"supported_formats": []map[string]any{
									{"codec": "pcm", "channels": 2, "sample_rate": 48000, "bit_depth": 16},
									{"codec": "pcm", "channels": 2, "sample_rate": 44100, "bit_depth": 16},
								},
								"buffer_capacity":    4194304,
								"supported_commands": []string{"volume", "mute"},
							},
						},
					}); err != nil {
						return err
					}
					sess.sendTime()
				case "server/activate":
					b.mu.Lock()
					b.connected = true
					b.lastError = ""
					b.mu.Unlock()
					if err := sess.pushState(); err != nil {
						return err
					}
				case "stream/start":
					pfmt, _ := payload["player"].(map[string]any)
					sr, ch, bd := 44100, 2, 16
					if v, ok := toInt(pfmt["sample_rate"]); ok && v != 0 {
						sr = v
					}
					if v, ok := toInt(pfmt["channels"]); ok && v != 0 {
						ch = v
					}
					if v, ok := toInt(pfmt["bit_depth"]); ok && v != 0 {
						bd = v
					}
					b.sink.startStream(sr, ch, bd)
				case "stream/clear":
					b.sink.clear()
				case "stream/end":
					b.sink.stop()
				case "server/command":
					pcmd, _ := payload["player"].(map[string]any)
					switch asString(pcmd["command"]) {
					case "volume":
						if pcmd["volume"] != nil {
							b.setVolumeLocal(asIntVal(pcmd["volume"]))
						}
					case "mute":
						if pcmd["mute"] != nil {
							b.setMuteLocal(asBool(pcmd["mute"]))
						}
					}
				}
			case 4:
				if len(plain) > 9 {
					b.sink.feed(plain[9:])
				}
			}
		}
	}
}

func (b *SendspinBridge) setVolumeLocal(volume int) {
	vol := clamp(volume, 0, 100)
	b.mu.Lock()
	b.volume = vol
	if vol > 0 && b.muted {
		b.muted = false
	}
	v, m, sess := b.volume, b.muted, b.activeSess
	b.mu.Unlock()
	b.state.update(map[string]any{"local_volume": v, "local_muted": m})
	if sess != nil {
		go func() { _ = sess.pushState() }()
	}
}

func (b *SendspinBridge) setMuteLocal(muted bool) {
	b.mu.Lock()
	b.muted = muted
	m, sess := b.muted, b.activeSess
	b.mu.Unlock()
	b.state.update(map[string]any{"local_muted": m})
	if sess != nil {
		go func() { _ = sess.pushState() }()
	}
}

func (b *SendspinBridge) close() {
	b.shutdown()
}
