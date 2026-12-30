package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"
)

func TestLocalFFplayQueueAndBusyLifecycle(t *testing.T) {
	setupTempEnv(t)
	fakeFF := writeFakeFFplayScript(t, "exec sleep 30")
	t.Setenv("IHUB_MUSIC_FFPLAY_BIN", fakeFF)

	m := newMockMA(t)
	m.configureCreds(t)
	app := NewApp()
	defer app.Close()
	h := NewHandler(app)

	// Play playlist on local:mac.
	code, _, raw := doReq(t, h, "POST", "/api/music/play", map[string]any{
		"uri": "library://playlist/19", "media_type": "playlist", "item_id": "19", "provider": "library",
		"player_id": "local:mac", "option": "play",
	})
	if code != 200 {
		t.Fatalf("local play failed: %d %s", code, raw)
	}
	p := decodeObj(t, raw)["player"].(map[string]any)
	if p["provider"] != "local_ffplay" || p["state"] != "playing" || p["queue_items_count"] != float64(6) || p["name"] != "本机播放" {
		t.Fatalf("unexpected local play snapshot: %v", p)
	}
	if !app.Busy() {
		t.Fatal("busy must be true while local ffplay is playing")
	}
	if _, _, raw := doReq(t, h, "GET", "/health", nil); decodeObj(t, raw)["busy"] != true {
		t.Fatalf("/health should report busy=true: %s", raw)
	}

	// Local queue shape (17 keys with queue_item_id local-N and index).
	code, _, raw = doReq(t, h, "GET", "/api/music/queue?player_id=local:mac&limit=80", nil)
	if code != 200 {
		t.Fatalf("local queue failed: %d", code)
	}
	qObj := decodeObj(t, raw)
	items := qObj["items"].([]any)
	if len(items) != 6 || items[0].(map[string]any)["queue_item_id"] != "local-0" || items[1].(map[string]any)["index"] != float64(1) {
		t.Fatalf("local queue items wrong: %s", raw)
	}

	// Pause -> busy false (ffplay killed). Resume -> busy true.
	_, _, raw = doReq(t, h, "POST", "/api/music/control", map[string]any{"action": "pause", "player_id": "local:mac"})
	if decodeObj(t, raw)["player"].(map[string]any)["state"] != "paused" || app.Busy() {
		t.Fatalf("pause failed or busy still true: %s", raw)
	}
	_, _, raw = doReq(t, h, "POST", "/api/music/control", map[string]any{"action": "play", "player_id": "local:mac"})
	if decodeObj(t, raw)["player"].(map[string]any)["state"] != "playing" || !app.Busy() {
		t.Fatalf("resume failed: %s", raw)
	}

	// next / previous / play_index / shuffle / repeat / volume / mute.
	for _, tc := range []struct {
		body    map[string]any
		wantIdx float64
	}{
		{map[string]any{"action": "next"}, 1},
		{map[string]any{"action": "play_index", "value": "4"}, 4},
	} {
		tc.body["player_id"] = "local:mac"
		_, _, r := doReq(t, h, "POST", "/api/music/control", tc.body)
		got := decodeObj(t, r)["player"].(map[string]any)
		if got["current_index"] != tc.wantIdx || got["state"] != "playing" {
			t.Fatalf("control %v unexpected: %v", tc.body, got)
		}
	}
	_, _, _ = doReq(t, h, "POST", "/api/music/control", map[string]any{"action": "seek", "value": "10", "player_id": "local:mac"})
	_, _, _ = doReq(t, h, "POST", "/api/music/control", map[string]any{"action": "volume", "value": "65", "player_id": "local:mac"})
	if !app.Busy() {
		t.Fatal("still expected busy after seek/volume restart")
	}

	// External ffplay crash -> state becomes idle and busy turns false automatically.
	app.local.mu.Lock()
	pr := app.local.proc
	app.local.mu.Unlock()
	if pr == nil {
		t.Fatal("expected live ffplay proc")
	}
	_ = pr.cmd.Process.Kill()
	waitCond(t, "local state idle after external kill", 3*time.Second, func() bool {
		return asString(app.local.snapshot()["state"]) == "idle" && !app.Busy()
	})

	// Resume again then switch to remote playback -> local stops and remote play_media RPC fires.
	_, _, _ = doReq(t, h, "POST", "/api/music/control", map[string]any{"action": "play", "player_id": "local:mac"})
	if !app.Busy() {
		t.Fatal("expected local busy before remote switch")
	}
	code, _, raw = doReq(t, h, "POST", "/api/music/play", map[string]any{
		"uri": "library://track/100", "player_id": "plremote001",
	})
	if code != 200 {
		t.Fatalf("remote switch play failed: %d %s", code, raw)
	}
	if app.local.snapshot()["state"] != "idle" {
		t.Fatal("local player must be stopped before remote play")
	}
	if app.Busy() {
		t.Fatal("busy must be false after local stopped and remote playing (MA remote speakers do not require local keepalive)")
	}

	// clear queue -> idle, 0 items.
	_, _, raw = doReq(t, h, "POST", "/api/music/control", map[string]any{"action": "select_player", "value": "local:mac"})
	if decodeObj(t, raw)["player_id"] != "local:mac" {
		t.Fatalf("select_player local:mac exact failed: %s", raw)
	}
	_, _, raw = doReq(t, h, "POST", "/api/music/control", map[string]any{"action": "clear", "player_id": "local:mac"})
	if decodeObj(t, raw)["player"].(map[string]any)["queue_items_count"] != float64(0) || app.Busy() {
		t.Fatalf("clear queue failed: %s", raw)
	}
}

func TestSignalShutdownCleansUpFFplayAndWS(t *testing.T) {
	if os.Getenv("IHUB_MUSIC_SIGNAL_HELPER") == "1" {
		// Child helper process: run the real main() loop.
		main()
		os.Exit(0)
	}

	for _, sigName := range []string{"SIGTERM", "SIGINT"} {
		t.Run(sigName, func(t *testing.T) {
			setupTempEnv(t)
			tmpDir := t.TempDir()
			pidFile := filepath.Join(tmpDir, "child.pid")
			outFile := filepath.Join(tmpDir, "audio.out")
			fakeFF := writeFakeFFplayScript(t, fmt.Sprintf("echo $$ > %s\nexec cat > %s", pidFile, outFile))

			m := newMockMA(t)
			srvURL, handles := newCombinedMAAndSPServer(t, m, "sig-tok")

			// Also create credentials file in the child's IHUB_CONFIG_DIR (same temp env).
			u, tok := srvURL, "sig-tok"
			if _, err := saveCredentials(&u, &tok); err != nil {
				t.Fatal(err)
			}

			cmd := exec.Command(os.Args[0], "-test.run=^TestSignalShutdownCleansUpFFplayAndWS$")
			cmd.Env = append(os.Environ(),
				"IHUB_MUSIC_SIGNAL_HELPER=1",
				"IHUB_MUSIC_FFPLAY_BIN="+fakeFF,
				"IHUB_LISTEN=tcp://127.0.0.1:0",
			)
			cmd.Stdout = nil
			cmd.Stderr = nil
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = cmd.Process.Kill() }()

			var h1 *spTestHandle
			select {
			case h1 = <-handles:
			case <-time.After(10 * time.Second):
				t.Fatal("helper process did not establish Sendspin WS")
			}
			// Ask helper to start PCM stream via MA WS messages.
			if err := h1.do(func(s *spTestHandle) error {
				if err := s.sendCtrl(map[string]any{
					"type": "stream/start", "payload": map[string]any{"player": map[string]any{"sample_rate": 48000, "channels": 2, "bit_depth": 16}},
				}); err != nil {
					return err
				}
				pcm := make([]byte, 1920)
				for i := 0; i < 20; i++ {
					_ = s.sendAudio(pcm)
					time.Sleep(5 * time.Millisecond)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}

			var childAudioPID int
			waitCond(t, "ffplay child started by helper", 5*time.Second, func() bool {
				b, err := os.ReadFile(pidFile)
				if err != nil || len(b) == 0 {
					return false
				}
				childAudioPID, _ = strconv.Atoi(string(bytesTrim(b)))
				return childAudioPID > 0
			})

			var sig syscall.Signal
			if sigName == "SIGTERM" {
				sig = syscall.SIGTERM
			} else {
				sig = syscall.SIGINT
			}
			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}

			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("helper exited with error on %s: %v", sigName, err)
				}
			case <-time.After(8 * time.Second):
				t.Fatalf("helper did not exit cleanly on %s", sigName)
			}

			// WS must be closed by server view and ffplay child process dead (no orphans).
			select {
			case <-h1.closedCh:
			case <-time.After(3 * time.Second):
				t.Fatalf("Sendspin WS still open after helper exit (%s)", sigName)
			}
			if err := syscall.Kill(childAudioPID, 0); err != syscall.ESRCH {
				t.Fatalf("ffplay orphan still alive (pid=%d) after %s: err=%v", childAudioPID, sigName, err)
			}
		})
	}
}
