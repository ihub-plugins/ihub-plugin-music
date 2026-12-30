package main

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

func TestKitRunHealthRouteAndTokenAuth(t *testing.T) {
	if os.Getenv("IHUB_MUSIC_KIT_HELPER") == "1" {
		main()
		os.Exit(0)
	}

	root := setupTempEnv(t)
	cmd := exec.Command(os.Args[0], "-test.run=^TestKitRunHealthRouteAndTokenAuth$")
	cmd.Env = append(os.Environ(),
		"IHUB_MUSIC_KIT_HELPER=1",
		"IHUB_CONFIG_DIR="+root,
		"IHUB_LISTEN=tcp://127.0.0.1:0",
		"IHUB_TOKEN=kit-secret-token",
	)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	type lineRes struct {
		line string
		err  error
	}
	lch := make(chan lineRes, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		if sc.Scan() {
			lch <- lineRes{line: sc.Text()}
		} else {
			lch <- lineRes{err: sc.Err()}
		}
	}()
	var addr string
	select {
	case r := <-lch:
		if r.err != nil {
			t.Fatalf("reading listen addr failed: %v", r.err)
		}
		m := map[string]string{}
		if json.Unmarshal([]byte(r.line), &m) != nil || m["addr"] == "" {
			t.Fatalf("unexpected listen announce line: %s", r.line)
		}
		addr = "http://" + m["addr"]
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for plugin listen announce")
	}

	client := &http.Client{Timeout: 3 * time.Second}
	// 1. Without token -> 401
	resp, err := client.Get(addr + "/health")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without X-IHub-Token, got %d", resp.StatusCode)
	}

	// 2. With token -> reaches outer mux /health and returns plugin music + busy bool.
	req, _ := http.NewRequest(http.MethodGet, addr+"/health", nil)
	req.Header.Set("X-IHub-Token", "kit-secret-token")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	bodyBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("expected 200 with token, got %d %s", resp.StatusCode, bodyBytes)
	}
	m := map[string]any{}
	if json.Unmarshal(bodyBytes, &m) != nil || m["ok"] != true || m["plugin"] != "music" {
		t.Fatalf("/health must come from outer mux with plugin=music, got %s", bodyBytes)
	}
	if _, ok := m["busy"].(bool); !ok {
		t.Fatalf("expected busy bool in /health, got %s", bodyBytes)
	}

	// 3. Graceful SIGTERM -> exit 0 without orphans.
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("kit.Run process exited with %v", err)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("kit.Run process did not exit on SIGTERM")
	}
}
