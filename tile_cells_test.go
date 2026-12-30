package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func loadBaselineMusicCell(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile("testdata/b3_music_cells.json")
	if err != nil {
		t.Fatalf("read baseline cells: %v", err)
	}
	var list []map[string]any
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatalf("parse baseline cells: %v", err)
	}
	for _, c := range list {
		if c["id"] == "music.player" {
			return c
		}
	}
	t.Fatal("baseline does not contain music.player cell")
	return nil
}

func TestTileCellsAlwaysReturnsMusicPlayerBaselineCard(t *testing.T) {
	baseline := loadBaselineMusicCell(t)
	baseEmbed := baseline["embed"].(map[string]any)
	if baseEmbed["html"] != wallCardHTML {
		t.Fatal("wall_card.html embedded bytes differ from baseline embed.html")
	}

	t.Run("unconfigured", func(t *testing.T) {
		setupTempEnv(t)
		app := NewApp()
		defer app.Close()
		assertMusicPlayerCell(t, NewHandler(app), baseline)
	})

	t.Run("unreachable_ma", func(t *testing.T) {
		setupTempEnv(t)
		u, tok := "http://127.0.0.1:1", "dummy-token"
		if _, err := saveCredentials(&u, &tok); err != nil {
			t.Fatalf("saveCredentials: %v", err)
		}
		app := NewApp()
		defer app.Close()
		assertMusicPlayerCell(t, NewHandler(app), baseline)
	})

	t.Run("idle_with_players", func(t *testing.T) {
		_ = setupTempEnv(t)
		m := newMockMA(t)
		m.mu.Lock()
		for _, p := range m.players {
			p["state"] = "idle"
		}
		m.mu.Unlock()
		m.configureCreds(t)
		_ = os.MkdirAll(musicDataDir(), 0o755)
		os.WriteFile(filepath.Join(musicDataDir(), "config.json"), []byte(`{"plugins":{"music":{"local_audio_enabled":false}}}`), 0o644)
		app := NewApp()
		defer app.Close()
		assertMusicPlayerCell(t, NewHandler(app), baseline)
	})

	t.Run("playing", func(t *testing.T) {
		_ = setupTempEnv(t)
		m := newMockMA(t)
		m.configureCreds(t)
		_ = os.MkdirAll(musicDataDir(), 0o755)
		os.WriteFile(filepath.Join(musicDataDir(), "config.json"), []byte(`{"plugins":{"music":{"local_audio_enabled":false}}}`), 0o644)
		app := NewApp()
		defer app.Close()
		assertMusicPlayerCell(t, NewHandler(app), baseline)
	})
}

func assertMusicPlayerCell(t *testing.T, h http.Handler, baseline map[string]any) {
	t.Helper()
	code, _, raw := doReq(t, h, "GET", "/tile/cells", nil, "X-IHub-Locale", "zh-CN")
	if code != 200 {
		t.Fatalf("/tile/cells status = %d, body=%s", code, raw)
	}
	top := decodeObj(t, raw)
	cells, ok := top["cells"].([]any)
	if !ok || len(cells) == 0 {
		t.Fatalf("expected non-empty cells array, got %T (%v)", top["cells"], top["cells"])
	}
	var cell map[string]any
	for _, c := range cells {
		m, _ := c.(map[string]any)
		if m != nil && m["id"] == "music.player" {
			cell = m
			break
		}
	}
	if cell == nil {
		t.Fatalf("no music.player cell in %v", cells)
	}

	for _, key := range []string{"order", "zone", "stale_after", "source", "href", "title"} {
		if cell[key] != baseline[key] {
			t.Errorf("cell[%q] = %v, baseline = %v", key, cell[key], baseline[key])
		}
	}
	embed, ok := cell["embed"].(map[string]any)
	if !ok || embed == nil {
		t.Fatal("music.player cell missing embed object")
	}
	baseEmbed := baseline["embed"].(map[string]any)
	if embed["html"] != baseEmbed["html"] {
		t.Error("embed.html does not exactly match baseline embed.html")
	}
	if embed["height"] != baseEmbed["height"] {
		t.Errorf("embed.height = %v, baseline = %v", embed["height"], baseEmbed["height"])
	}
	data, ok := embed["data"].(map[string]any)
	if !ok {
		t.Fatal("embed.data must be an object")
	}
	for k := range baseEmbed["data"].(map[string]any) {
		if _, exists := data[k]; !exists {
			t.Errorf("embed.data missing baseline key %q", k)
		}
	}
}
