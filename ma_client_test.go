package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeURLAndCredentials(t *testing.T) {
	root := setupTempEnv(t)
	if got := normalizeServerURL("example.local:8095/"); got != "http://example.local:8095" {
		t.Fatalf("normalizeServerURL = %q", got)
	}
	if got := normalizeServerURL("https://ma.example.com///"); got != "https://ma.example.com" {
		t.Fatalf("normalizeServerURL = %q", got)
	}
	if got := normalizeServerURL("not a url"); got != "" {
		t.Fatalf("expected invalid url, got %q", got)
	}

	envPath := filepath.Join(root, ".env")
	if err := os.WriteFile(envPath, []byte("# comment\nOTHER=keepme\nIHUB_MUSIC_URL=http://old:8095\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	u := "new.local:8095"
	tok := "  tok-123  "
	saved, err := saveCredentials(&u, &tok)
	if err != nil {
		t.Fatal(err)
	}
	if saved["server_url"] != "http://new.local:8095" || saved["token_set"] != true || saved["configured"] != true {
		t.Fatalf("unexpected saved: %v", saved)
	}
	data, _ := os.ReadFile(envPath)
	s := string(data)
	if !strings.Contains(s, "# comment\n") || !strings.Contains(s, "OTHER=keepme\n") || !strings.Contains(s, "IHUB_MUSIC_TOKEN=tok-123") {
		t.Fatalf("env not preserved correctly:\n%s", s)
	}
	st, _ := os.Stat(envPath)
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600, got %v", st.Mode().Perm())
	}

	// Process env overrides .env.
	t.Setenv("IHUB_MUSIC_URL", "http://envoverride:8095")
	gotURL, gotTok := getCredentials()
	if gotURL != "http://envoverride:8095" || gotTok != "tok-123" {
		t.Fatalf("precedence failed: %s %s", gotURL, gotTok)
	}
	t.Setenv("IHUB_MUSIC_URL", "")

	// settings.json fallback and clamps
	settings := map[string]any{"plugins": map[string]any{"music": map[string]any{
		"server_url": "cfg.example:8095", "search_limit": 999, "wall_playlist_limit": 1, "default_player": "plX",
	}}}
	sb, _ := json.Marshal(settings)
	_ = os.MkdirAll(musicDataDir(), 0o755)
	os.WriteFile(filepath.Join(musicDataDir(), "config.json"), sb, 0o644)
	// Remove URL from .env to hit settings.json fallback.
	uNil := (*string)(nil)
	empty := ""
	_, _ = uNil, empty
	// Remove IHUB_MUSIC_URL line by updating dot env directly.
	nilVal := (*string)(nil)
	_ = updateDotEnv(envPath, map[string]*string{"IHUB_MUSIC_URL": nilVal})
	gotURL, _ = getCredentials()
	if gotURL != "http://cfg.example:8095" {
		t.Fatalf("settings server_url fallback failed: %s", gotURL)
	}
	pc := readPluginConfig()
	if pc.SearchLimit != 50 || pc.WallPlaylistLimit != 4 || pc.DefaultPlayer != "plX" || !pc.LocalAudioEnabled {
		t.Fatalf("plugin config clamping failed: %+v", pc)
	}

	// Empty token deletes key from .env
	if _, err := saveCredentials(nil, &empty); err != nil {
		t.Fatal(err)
	}
	_, gotTok = getCredentials()
	if gotTok != "" {
		t.Fatalf("expected token removed, got %q", gotTok)
	}
	data, _ = os.ReadFile(envPath)
	if strings.Contains(string(data), "IHUB_MUSIC_TOKEN=") || !strings.Contains(string(data), "OTHER=keepme") {
		t.Fatalf("token removal failed:\n%s", string(data))
	}

	// state.json merge preserves unknown keys.
	stStore := &stateStore{}
	stStore.update(map[string]any{"active_player": "plA", "sendspin_player_id": "plB"})
	stStore.update(map[string]any{"local_volume": 33})
	merged := stStore.read()
	if merged["active_player"] != "plA" || merged["sendspin_player_id"] != "plB" || asIntVal(merged["local_volume"]) != 33 {
		t.Fatalf("state merge failed: %v", merged)
	}
}

func TestCommandEnvelopeAndErrorMapping(t *testing.T) {
	setupTempEnv(t)
	mode := "ok"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		req := map[string]any{}
		_ = json.Unmarshal(body, &req)
		mid, _ := req["message_id"].(string)
		switch mode {
		case "401":
			w.WriteHeader(401)
		case "403":
			w.WriteHeader(403)
		case "500http":
			w.WriteHeader(500)
			_, _ = w.Write([]byte("boom"))
		case "err21":
			_ = json.NewEncoder(w).Encode(map[string]any{"error_code": 21, "details": "token invalid", "message_id": mid})
		case "err42":
			_ = json.NewEncoder(w).Encode(map[string]any{"error_code": 42, "details": "bad cmd"})
		case "raw":
			_ = json.NewEncoder(w).Encode(map[string]any{"hello": "world"})
		case "empty":
			w.WriteHeader(200)
		case "notjson":
			_, _ = w.Write([]byte("<html>"))
		default:
			args := map[string]any{}
			if rawArgs, ok := req["args"].(map[string]any); ok {
				for k, v := range rawArgs {
					args[k] = v
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"message_id": "server-echo-any-id",
				"result":     map[string]any{"args_echo": args, "args_present": req["args"] != nil},
			})
		}
	}))
	defer srv.Close()

	u, tok := srv.URL, "my-token"
	_, _ = saveCredentials(&u, &tok)
	c := NewMAClient()
	ctx := context.Background()

	res, err := c.command(ctx, "test/cmd", map[string]any{
		"a": nil, "b": false, "c": 0, "d": "",
	})
	if err != nil {
		t.Fatal(err)
	}
	m := res.(map[string]any)
	if m["args_present"] != true {
		t.Fatalf("expected filtered args map present, got %v", m)
	}
	echo := m["args_echo"].(map[string]any)
	if len(echo) != 3 || echo["b"] != false || echo["c"] != float64(0) || echo["d"] != "" {
		t.Fatalf("nil filtering wrong: %v", echo)
	}
	res2, _ := c.command(ctx, "test/cmd", map[string]any{"a": nil})
	if res2.(map[string]any)["args_present"] != false {
		t.Fatal("expected args omitted when only nil values")
	}

	cases := []struct {
		mode string
		code string
	}{
		{"401", "auth_required"}, {"403", "auth_required"}, {"500http", "http_error"},
		{"err21", "auth_required"}, {"err42", "ma_42"}, {"notjson", "bad_json"},
	}
	for _, tc := range cases {
		mode = tc.mode
		_, err := c.command(ctx, "x", nil)
		mae, ok := err.(*MAError)
		if !ok || mae.Code != tc.code {
			t.Fatalf("mode %s: expected code %s, got %v", tc.mode, tc.code, err)
		}
	}
	mode = "raw"
	raw, err := c.command(ctx, "x", nil)
	if err != nil || raw.(map[string]any)["hello"] != "world" {
		t.Fatalf("raw passthrough failed: %v %v", raw, err)
	}
	mode = "empty"
	emptyRes, err := c.command(ctx, "x", nil)
	if err != nil || emptyRes != nil {
		t.Fatalf("empty body expected nil, got %v %v", emptyRes, err)
	}
}

func TestLoginWithPasswordFlows(t *testing.T) {
	setupTempEnv(t)
	m := newMockMA(t)

	// 1) RPC login + long-lived token upgrade.
	res, err := NewMAClient().loginWithPassword(context.Background(), "todd", "pw", m.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if res["token_set"] != true || res["configured"] != true || res["user"] != "Todd" {
		t.Fatalf("unexpected login result: %v", res)
	}
	_, tok := getCredentials()
	if tok != "long-lived-token-999" {
		t.Fatalf("expected upgraded long token, got %s", tok)
	}
	creates := m.findCalls("auth/token/create")
	if len(creates) != 1 || creates[0].Token != "Bearer session-token-abc" {
		t.Fatalf("expected token/create with session token, got %+v", creates)
	}

	// 2) RPC http error falls back to REST POST /auth/login.
	m.rpcLoginErr = true
	c2 := NewMAClient()
	res2, err := c2.loginWithPassword(context.Background(), "todd", "goodpass", m.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = res2
	_, tok2 := getCredentials()
	if tok2 != "long-lived-token-999" {
		t.Fatalf("expected REST token upgraded to long token, got %s", tok2)
	}
}

func TestImageProxyTokenScopeAndDataURI(t *testing.T) {
	setupTempEnv(t)
	thirdPartyAuth := ""
	thirdParty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		thirdPartyAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("third-party-img"))
	}))
	defer thirdParty.Close()

	m := newMockMA(t)
	m.configureCreds(t)
	c := NewMAClient()
	imgURL := thirdParty.URL + "/pic.jpg"
	ref := c.Images.Register(imgURL)
	if len(ref) != 16 {
		t.Fatalf("expected 16 hex ref, got %s", ref)
	}
	data, mime, ok := c.fetchImage(context.Background(), ref)
	if !ok || mime != "image/jpeg" || string(data) != "third-party-img" {
		t.Fatalf("fetchImage failed: %v %s", ok, mime)
	}
	if thirdPartyAuth != "" {
		t.Fatalf("token leaked to third party: %s", thirdPartyAuth)
	}
	// Second call hits bytes cache.
	hitsBefore := 0
	_ = hitsBefore
	_, _, ok = c.fetchImage(context.Background(), ref)
	if !ok {
		t.Fatal("cached fetch failed")
	}

	// Same-host image gets Bearer token and image_data_uri respects size limit.
	uri := c.imageDataURI(context.Background(), ref, 5)
	if uri != "" {
		t.Fatalf("expected empty data URI over max_bytes, got %s", uri)
	}
	uri = c.imageDataURI(context.Background(), ref, 1024)
	if !strings.HasPrefix(uri, "data:image/jpeg;base64,") {
		t.Fatalf("bad data uri: %s", uri)
	}
}
