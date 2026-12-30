package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	kit "ihub-plugin-music/kit"
)

type schemaSpec struct {
	TopKeys           []string          `json:"top_keys"`
	Types             map[string]string `json:"types"`
	PlayersItemKeys   []string          `json:"players_item_keys"`
	ActivePlayerKeys  []string          `json:"active_player_keys"`
	TrackKeys         []string          `json:"track_keys"`
	ConfigKeys        []string          `json:"config_keys"`
	PlaylistsItemKeys []string          `json:"playlists_item_keys"`
	ItemsItemKeys     []string          `json:"items_item_keys"`
}

type cellSpec struct {
	CellKeys         []string `json:"cell_keys"`
	EmbedKeys        []string `json:"embed_keys"`
	DataKeys         []string `json:"data_keys"`
	LabelsKeys       []string `json:"labels_keys"`
	PlaylistItemKeys []string `json:"playlist_item_keys"`
	PlayerItemKeys   []string `json:"player_item_keys"`
}

type baselines struct {
	Status    schemaSpec `json:"status"`
	Config    schemaSpec `json:"config"`
	Players   schemaSpec `json:"players"`
	Playlists schemaSpec `json:"playlists"`
	Recent    schemaSpec `json:"recent"`
	Search    schemaSpec `json:"search"`
	Queue     schemaSpec `json:"queue"`
	Cell      cellSpec   `json:"cell"`
}

func loadBaselines(t *testing.T) baselines {
	t.Helper()
	data, err := os.ReadFile("testdata/baseline_schemas.json")
	if err != nil {
		t.Fatal(err)
	}
	var b baselines
	if err := json.Unmarshal(data, &b); err != nil {
		t.Fatal(err)
	}
	return b
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func jsonTypeOf(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "bool"
	case string:
		return "string"
	case float64:
		return "number"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return "unknown"
}

func doReq(t *testing.T, h http.Handler, method, target string, body any, headers ...string) (int, http.Header, []byte) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, target, rdr)
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Header(), rec.Body.Bytes()
}

func decodeObj(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	m := map[string]any{}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("non-JSON response: %v\n%s", err, string(raw))
	}
	return m
}

func assertSchema(t *testing.T, label string, obj map[string]any, spec schemaSpec) {
	t.Helper()
	if !reflect.DeepEqual(sortedKeys(obj), spec.TopKeys) {
		t.Fatalf("%s top keys mismatch:\ngot %v\nwant %v", label, sortedKeys(obj), spec.TopKeys)
	}
	for k, wantType := range spec.Types {
		gotType := jsonTypeOf(obj[k])
		if wantType == "int" {
			if gotType != "number" {
				t.Fatalf("%s.%s expected number, got %T", label, k, obj[k])
			}
			continue
		}
		if gotType != wantType {
			t.Fatalf("%s.%s expected %s, got %s (%v)", label, k, wantType, gotType, obj[k])
		}
	}
	if len(spec.PlayersItemKeys) > 0 {
		arr, ok := obj["players"].([]any)
		if !ok || len(arr) == 0 {
			t.Fatalf("%s expected non-empty players array", label)
		}
		pm := arr[0].(map[string]any)
		if !reflect.DeepEqual(sortedKeys(pm), spec.PlayersItemKeys) {
			t.Fatalf("%s player item keys mismatch:\ngot %v\nwant %v", label, sortedKeys(pm), spec.PlayersItemKeys)
		}
	}
	if len(spec.ActivePlayerKeys) > 0 && obj["active_player"] != nil {
		ap := obj["active_player"].(map[string]any)
		if !reflect.DeepEqual(sortedKeys(ap), spec.ActivePlayerKeys) {
			t.Fatalf("%s active_player keys mismatch", label)
		}
		if ct, ok := ap["current_track"].(map[string]any); ok && len(spec.TrackKeys) > 0 {
			if !reflect.DeepEqual(sortedKeys(ct), spec.TrackKeys) {
				t.Fatalf("%s current_track keys mismatch: got %v", label, sortedKeys(ct))
			}
		}
	}
	if len(spec.ConfigKeys) > 0 {
		cm := obj["config"].(map[string]any)
		if !reflect.DeepEqual(sortedKeys(cm), spec.ConfigKeys) {
			t.Fatalf("%s config keys mismatch: %v", label, sortedKeys(cm))
		}
	}
	if len(spec.PlaylistsItemKeys) > 0 {
		arr := obj["playlists"].([]any)
		if len(arr) == 0 {
			t.Fatalf("%s expected non-empty playlists", label)
		}
		pm := arr[0].(map[string]any)
		if !reflect.DeepEqual(sortedKeys(pm), spec.PlaylistsItemKeys) {
			t.Fatalf("%s playlist item keys mismatch", label)
		}
	}
	if len(spec.ItemsItemKeys) > 0 {
		arr := obj["items"].([]any)
		if len(arr) == 0 {
			t.Fatalf("%s expected non-empty items", label)
		}
		im := arr[0].(map[string]any)
		if !reflect.DeepEqual(sortedKeys(im), spec.ItemsItemKeys) {
			t.Fatalf("%s item keys mismatch: got %v want %v", label, sortedKeys(im), spec.ItemsItemKeys)
		}
	}
}

func TestAllMusicRoutesAgainstBaselines(t *testing.T) {
	_ = setupTempEnv(t)
	b := loadBaselines(t)
	m := newMockMA(t)
	m.configureCreds(t)

	// Disable local ffplay so remote baseline shapes are isolated; local provider tested separately.
	cfgSettings := `{"plugins":{"music":{"local_audio_enabled":false}}}`
	_ = os.MkdirAll(musicDataDir(), 0o755)
	os.WriteFile(filepath.Join(musicDataDir(), "config.json"), []byte(cfgSettings), 0o644)

	app := NewApp()
	defer app.Close()
	h := NewHandler(app)

	// 1. GET /api/music/status
	code, _, raw := doReq(t, h, "GET", "/api/music/status", nil)
	if code != 200 {
		t.Fatalf("status HTTP %d: %s", code, raw)
	}
	assertSchema(t, "status", decodeObj(t, raw), b.Status)

	// 2. POST /api/music/state (cover + queue)
	code, _, raw = doReq(t, h, "POST", "/api/music/state", map[string]any{
		"include_cover_data": true, "include_queue": true,
	})
	if code != 200 {
		t.Fatalf("state HTTP %d: %s", code, raw)
	}
	st := decodeObj(t, raw)
	assertSchema(t, "state", st, b.Status)
	if len(st["queue"].([]any)) != 5 {
		t.Fatalf("expected queue of 5 items, got %v", st["queue"])
	}
	if !strings.HasPrefix(asString(st["cover_data_uri"]), "data:image/png;base64,") {
		t.Fatalf("expected cover_data_uri data uri, got %q", st["cover_data_uri"])
	}

	// 3. GET /api/music/config
	code, _, raw = doReq(t, h, "GET", "/api/music/config", nil)
	if code != 200 {
		t.Fatalf("config GET %d", code)
	}
	assertSchema(t, "config", decodeObj(t, raw), b.Config)

	// 4. GET /api/music/players
	code, _, raw = doReq(t, h, "GET", "/api/music/players", nil)
	if code != 200 {
		t.Fatalf("players %d", code)
	}
	plObj := decodeObj(t, raw)
	assertSchema(t, "players", plObj, b.Players)
	if plObj["active_player_id"] != "plremote001" {
		t.Fatalf("unexpected active player: %v", plObj["active_player_id"])
	}

	// 5. GET & POST /api/music/playlists
	_, _, raw = doReq(t, h, "GET", "/api/music/playlists?q=&limit=50&offset=0", nil)
	assertSchema(t, "playlists GET", decodeObj(t, raw), b.Playlists)
	_, _, raw = doReq(t, h, "POST", "/api/music/playlists", map[string]any{"limit": 30})
	postPL := decodeObj(t, raw)
	assertSchema(t, "playlists POST", postPL, b.Playlists)
	// POST hydrates up to 8 data URI thumbs (items lacking thumb_url); our sample images are
	// proxy paths so thumb_url is empty and image_ref set -> hydrated data URIs.
	hydrated := 0
	for _, it := range postPL["playlists"].([]any) {
		if strings.HasPrefix(asString(it.(map[string]any)["thumb_url"]), "data:image/png;base64,") {
			hydrated++
		}
	}
	if hydrated != 8 {
		t.Fatalf("expected 8 hydrated thumbs on POST playlists, got %d", hydrated)
	}
	_, _, rawGetPL := doReq(t, h, "GET", "/api/music/playlists?limit=50", nil)
	for _, it := range decodeObj(t, rawGetPL)["playlists"].([]any) {
		if strings.HasPrefix(asString(it.(map[string]any)["thumb_url"]), "data:") {
			t.Fatal("GET playlists must not hydrate data URI thumbs")
		}
	}

	// 6. GET & POST /api/music/playlists/tracks
	code, _, raw = doReq(t, h, "GET", "/api/music/playlists/tracks?item_id=19&provider=library&limit=200", nil)
	trObj := decodeObj(t, raw)
	if code != 200 || trObj["count"].(float64) != 6 || trObj["item_id"] != "19" {
		t.Fatalf("tracks GET unexpected: %d %s", code, raw)
	}
	trKeys := []string{"album", "artist", "duration", "favorite", "image_ref", "image_url", "is_editable", "item_id", "media_type", "name", "owner", "provider", "stream_item_id", "stream_provider", "thumb_url", "uri"}
	firstTr := trObj["tracks"].([]any)[0].(map[string]any)
	if !reflect.DeepEqual(sortedKeys(firstTr), trKeys) {
		t.Fatalf("track keys mismatch: %v", sortedKeys(firstTr))
	}
	_, _, raw = doReq(t, h, "POST", "/api/music/playlists/tracks", map[string]any{"item_id": "19"})
	trPost := decodeObj(t, raw)
	if trPost["count"].(float64) != 6 {
		t.Fatalf("tracks POST failed: %s", raw)
	}
	code, _, _ = doReq(t, h, "GET", "/api/music/playlists/tracks", nil)
	if code != 400 {
		t.Fatalf("missing item_id expected 400, got %d", code)
	}

	// 7. GET & POST /api/music/search (empty and non-empty q)
	_, _, raw = doReq(t, h, "GET", "/api/music/search", nil)
	assertSchema(t, "search GET empty", decodeObj(t, raw), b.Search)
	_, _, raw = doReq(t, h, "GET", "/api/music/search?q=rock&media_type=all&limit=20", nil)
	sObj := decodeObj(t, raw)
	assertSchema(t, "search GET q", sObj, b.Search)
	if sObj["query"] != "rock" || len(sObj["tracks"].([]any)) != 1 || len(sObj["artists"].([]any)) != 1 {
		t.Fatalf("search GET q content wrong: %s", raw)
	}
	_, _, raw = doReq(t, h, "POST", "/api/music/search", map[string]any{"q": "rock", "media_type": "track", "limit": 15})
	sPost := decodeObj(t, raw)
	assertSchema(t, "search POST", sPost, b.Search)
	if sPost["media_type"] != "track" || len(sPost["artists"].([]any)) != 0 {
		t.Fatalf("search POST media_type filter wrong: %s", raw)
	}

	// 8. GET /api/music/recent
	_, _, raw = doReq(t, h, "GET", "/api/music/recent?limit=16", nil)
	assertSchema(t, "recent", decodeObj(t, raw), b.Recent)

	// 9. GET & POST /api/music/queue
	_, _, raw = doReq(t, h, "GET", "/api/music/queue?player_id=plremote001&limit=60", nil)
	assertSchema(t, "queue GET", decodeObj(t, raw), b.Queue)
	_, _, raw = doReq(t, h, "POST", "/api/music/queue", map[string]any{"player_id": "plremote001", "limit": 40})
	assertSchema(t, "queue POST", decodeObj(t, raw), b.Queue)

	// 10. POST /api/music/play (remote branch)
	code, _, raw = doReq(t, h, "POST", "/api/music/play", map[string]any{
		"uri": "library://track/100", "media_type": "track", "item_id": "100", "provider": "library",
		"player_id": "plremote001", "option": "play", "start_item": "library://track/100", "shuffle": false,
	})
	if code != 200 {
		t.Fatalf("play HTTP %d: %s", code, raw)
	}
	playObj := decodeObj(t, raw)
	if !reflect.DeepEqual(sortedKeys(playObj), []string{"ok", "player", "player_id"}) {
		t.Fatalf("play response keys: %v", sortedKeys(playObj))
	}
	pm := m.findCalls("player_queues/play_media")
	if len(pm) != 1 || pm[0].Args["queue_id"] != "plremote001" || pm[0].Args["start_item"] != "library://track/100" || pm[0].Args["shuffle"] != false {
		t.Fatalf("play_media args wrong: %+v", pm)
	}
	// URI completion when uri omitted
	code, _, _ = doReq(t, h, "POST", "/api/music/play", map[string]any{
		"item_id": "999", "provider": "library", "player_id": "plremote001",
	})
	if code != 200 {
		t.Fatal("play by item_id failed")
	}
	pm = m.findCalls("player_queues/play_media")
	if pm[len(pm)-1].Args["media"] != "library://track/999" {
		t.Fatalf("expected synthesized uri, got %v", pm[len(pm)-1].Args["media"])
	}

	// 11. POST /api/music/control — exercise all actions + select_player
	actions := []map[string]any{
		{"action": "play_pause"}, {"action": "play"}, {"action": "pause"}, {"action": "stop"},
		{"action": "next"}, {"action": "previous"}, {"action": "prev"},
		{"action": "volume", "value": "55.4"}, {"action": "mute", "value": "true"},
		{"action": "seek", "value": "42.6"}, {"action": "shuffle", "value": ""}, {"action": "repeat", "value": ""},
		{"action": "clear"}, {"action": "play_index", "value": "3"},
		{"action": "select_player", "value": "plremote002"},
	}
	for _, body := range actions {
		if body["player_id"] == nil && body["action"] != "select_player" {
			body["player_id"] = "plremote001"
		}
		code, _, raw := doReq(t, h, "POST", "/api/music/control", body)
		if code != 200 {
			t.Fatalf("control %v failed HTTP %d: %s", body["action"], code, raw)
		}
		res := decodeObj(t, raw)
		if res["ok"] != true || res["player"] == nil {
			t.Fatalf("control %v bad response: %v", body["action"], res)
		}
	}
	if got := m.findCalls("players/cmd/volume_set"); len(got) != 1 || got[0].Args["volume_level"] != float64(55) {
		t.Fatalf("volume_set args wrong: %+v", got)
	}
	if got := m.findCalls("player_queues/seek"); len(got) != 1 || got[0].Args["position"] != float64(43) {
		t.Fatalf("seek args wrong: %+v", got)
	}
	code, _, raw = doReq(t, h, "POST", "/api/music/control", map[string]any{"action": "not_an_action", "player_id": "plremote001"})
	if code != 400 || decodeObj(t, raw)["ok"] != false {
		t.Fatalf("bad action expected 400 ok:false, got %d %s", code, raw)
	}

	// 12. GET /api/music/image
	imgRef := app.client.Images.Register(m.srv.URL + "/imageproxy/test?size=160")
	code, hdr, raw := doReq(t, h, "GET", "/api/music/image?ref="+imgRef, nil)
	if code != 200 || hdr.Get("Content-Type") != "image/png" || hdr.Get("Cache-Control") != "public, max-age=1800" || !bytes.Equal(raw, m.imgBytes) {
		t.Fatalf("image proxy failed: %d %v %q", code, hdr, raw)
	}
	code, _, raw = doReq(t, h, "GET", "/api/music/image?ref=deadbeefdeadbeef", nil)
	if code != 404 || len(raw) != 0 {
		t.Fatalf("unknown image ref expected 404 empty, got %d %q", code, raw)
	}
	badRef := app.client.Images.Register(m.srv.URL + "/imageproxy/badmime")
	code, _, _ = doReq(t, h, "GET", "/api/music/image?ref="+badRef, nil)
	if code != 404 {
		t.Fatalf("non-image mime expected 404, got %d", code)
	}

	// 13. GET /api/music/stream (+ Range pass-through)
	code, hdr, raw = doReq(t, h, "GET", "/api/music/stream?provider=library&item_id=100", nil)
	if code != 200 || hdr.Get("Content-Type") != "audio/mpeg" || hdr.Get("Cache-Control") != "no-store" || len(raw) == 0 {
		t.Fatalf("stream failed: %d %s %s", code, hdr.Get("Content-Type"), raw)
	}
	code, hdr, raw = doReq(t, h, "GET", "/api/music/stream?provider=library&item_id=100", nil, "Range", "bytes=0-9")
	if code != 206 || hdr.Get("Content-Range") == "" || string(raw) != "0123456789" {
		t.Fatalf("stream Range passthrough failed: %d %s %q", code, hdr.Get("Content-Range"), raw)
	}
	m.mu.Lock()
	lastR := m.lastRange
	m.mu.Unlock()
	if lastR != "bytes=0-9" {
		t.Fatalf("upstream did not receive Range header: %q", lastR)
	}

	// 14. Assets, settings, health routes
	code, hdr, raw = doReq(t, h, "GET", "/api/music/assets/style.css?v=4", nil)
	if code != 200 || hdr.Get("Content-Type") != "text/css; charset=utf-8" || len(raw) < 1000 {
		t.Fatalf("style.css asset failed: %d %s", code, hdr.Get("Content-Type"))
	}
	code, hdr, raw = doReq(t, h, "GET", "/api/music/assets/app.js?v=4", nil)
	if code != 200 || hdr.Get("Content-Type") != "application/javascript; charset=utf-8" || len(raw) < 1000 {
		t.Fatalf("app.js asset failed: %d %s", code, hdr.Get("Content-Type"))
	}
	code, _, _ = doReq(t, h, "GET", "/api/music/assets/secret.txt", nil)
	if code != 400 {
		t.Fatalf("non-whitelisted asset expected 400, got %d", code)
	}
	_, _, raw = doReq(t, h, "GET", "/api/settings", nil)
	setObj := decodeObj(t, raw)
	if setObj["ok"] != true || setObj["settings"].(map[string]any)["ui_language"] != kit.ConfiguredLocale() {
		t.Fatalf("settings route wrong: %s", raw)
	}
	_, _, raw = doReq(t, h, "GET", "/health", nil)
	hObj := decodeObj(t, raw)
	if hObj["plugin"] != "music" || hObj["ok"] != true {
		t.Fatalf("/health wrong: %s", raw)
	}
	if _, ok := hObj["busy"].(bool); !ok {
		t.Fatalf("/health busy must be bool: %s", raw)
	}

	// 15. Config POST save token, login, logout (run last to avoid clearing creds for other checks)
	code, _, raw = doReq(t, h, "POST", "/api/music/config", map[string]any{"server_url": m.srv.URL, "token": m.token})
	if code != 200 || decodeObj(t, raw)["token_set"] != true {
		t.Fatalf("config POST failed: %d %s", code, raw)
	}
	code, _, raw = doReq(t, h, "POST", "/api/music/auth/login", map[string]any{
		"username": "todd", "password": "pw", "server_url": m.srv.URL,
	})
	if code != 200 || decodeObj(t, raw)["user"] != "Todd" {
		t.Fatalf("auth/login failed: %d %s", code, raw)
	}
	// Restore mock token before testing auth-required and logout
	m.configureCreds(t)
	code, _, raw = doReq(t, h, "POST", "/api/music/auth/logout", map[string]any{})
	logoutObj := decodeObj(t, raw)
	if code != 200 || logoutObj["token_set"] != false || logoutObj["configured"] != false {
		t.Fatalf("logout failed: %d %s", code, raw)
	}
	// After logout, status should be unconfigured / not authenticated.
	_, _, raw = doReq(t, h, "GET", "/api/music/status", nil, "X-IHub-Locale", "zh-CN")
	stAfter := decodeObj(t, raw)
	if stAfter["configured"] != false || stAfter["authenticated"] != false {
		t.Fatalf("expected unauthenticated after logout: %s", raw)
	}
}

func TestWallCardCellContract(t *testing.T) {
	root := setupTempEnv(t)
	b := loadBaselines(t)
	m := newMockMA(t)
	m.configureCreds(t)
	// Also add own Sendspin player to exercise provider=="sendspin" -> kind local mapping.
	m.players = append([]map[string]any{
		{"player_id": "pl7226505bb957", "name": "ihub (Mac)", "provider": "sendspin", "available": true, "enabled": true, "state": "idle", "volume_level": 80},
	}, m.players...)

	app := NewApp()
	defer app.Close()
	h := NewHandler(app)

	// Verify Sendspin native player is exposed as kind=local with provider=sendspin and original pl... id.
	players, _ := app.allPlayers(t.Context(), "zh-CN", true)
	if len(players) != 3 {
		t.Fatalf("expected 3 players (sendspin local + 2 remote), got %d", len(players))
	}
	first := players[0]
	if first["player_id"] != "pl7226505bb957" || first["provider"] != "sendspin" || first["kind"] != "local" || first["name"] != "本机播放" {
		t.Fatalf("sendspin local mapping wrong: %v", first)
	}
	// `local:mac` alias resolves to current local player (Sendspin pl...).
	resolved := app.resolveActivePlayer(players, "local:mac")
	if asString(resolved["player_id"]) != "pl7226505bb957" {
		t.Fatalf("local:mac alias mapping failed: %v", resolved)
	}
	// state.json persisted sendspin_player_id
	if asString(app.state.read()["sendspin_player_id"]) != "pl7226505bb957" {
		t.Fatalf("sendspin_player_id not persisted: %v", app.state.read())
	}

	code, _, raw := doReq(t, h, "GET", "/tile/cells", nil, "X-IHub-Locale", "zh-CN")
	if code != 200 {
		t.Fatalf("/tile/cells HTTP %d", code)
	}
	top := decodeObj(t, raw)
	cells := top["cells"].([]any)
	if len(cells) != 1 {
		t.Fatalf("expected 1 cell, got %d", len(cells))
	}
	cell := cells[0].(map[string]any)
	// Check cell keys (baseline includes host-only enabled/staleness which /tile/cells omits).
	if !reflect.DeepEqual(sortedKeys(cell), b.Cell.CellKeys) {
		t.Fatalf("cell keys mismatch:\ngot %v\nwant %v", sortedKeys(cell), b.Cell.CellKeys)
	}
	if cell["id"] != "music.player" || cell["href"] != "/?tool=music" || cell["zone"] != "status" ||
		cell["source"] != "music" || cell["title"] != "音乐" || cell["stale_after"] != float64(60) || cell["order"] != float64(35) {
		t.Fatalf("cell static fields wrong: %v", cell)
	}
	embed := cell["embed"].(map[string]any)
	if !reflect.DeepEqual(sortedKeys(embed), b.Cell.EmbedKeys) || embed["height"] != float64(340) {
		t.Fatalf("embed envelope mismatch: %v", sortedKeys(embed))
	}
	if embed["html"] != wallCardHTML {
		t.Fatal("embedded wall_card.html must match exact bytes")
	}
	data := embed["data"].(map[string]any)
	if !reflect.DeepEqual(sortedKeys(data), b.Cell.DataKeys) {
		t.Fatalf("embed.data keys mismatch: %v", sortedKeys(data))
	}
	labels := data["labels"].(map[string]any)
	lk := make([]string, 0, len(labels))
	for k := range labels {
		lk = append(lk, k)
	}
	sort.Strings(lk)
	if !reflect.DeepEqual(lk, b.Cell.LabelsKeys) {
		t.Fatalf("labels keys mismatch: %v", lk)
	}
	pl0 := data["playlists"].([]any)[0].(map[string]any)
	if !reflect.DeepEqual(sortedKeys(pl0), b.Cell.PlaylistItemKeys) {
		t.Fatalf("embed playlist item keys mismatch: %v", sortedKeys(pl0))
	}
	p0 := data["players"].([]any)[0].(map[string]any)
	if !reflect.DeepEqual(sortedKeys(p0), b.Cell.PlayerItemKeys) {
		t.Fatalf("embed player item keys mismatch: %v", sortedKeys(p0))
	}
	_ = root
}

func TestWallSummaryBranchesAndUnauthenticated(t *testing.T) {
	_ = setupTempEnv(t)
	m := newMockMA(t)
	app := NewApp()
	defer app.Close()
	h := NewHandler(app)

	// No token configured -> unconfigured warn summary.
	_, _, raw := doReq(t, h, "GET", "/tile/cells", nil, "X-IHub-Locale", "zh-CN")
	cell := decodeObj(t, raw)["cells"].([]any)[0].(map[string]any)
	if cell["status"] != "warn" || cell["summary"] != "请先连接 Music Assistant" {
		t.Fatalf("unconfigured summary wrong: %v %v", cell["status"], cell["summary"])
	}
	data := cell["embed"].(map[string]any)["data"].(map[string]any)
	if data["playlists"] != nil {
		t.Fatal("unauthenticated embed playlists should be null")
	}

	// Token configured & playing remote -> Playing: summary.
	m.configureCreds(t)
	// Remove Sendspin local entry from players by making default_player point to plremote001 and
	// disable local audio so active resolves to plremote001.
	_ = os.MkdirAll(musicDataDir(), 0o755)
	os.WriteFile(filepath.Join(musicDataDir(), "config.json"), []byte(`{"plugins":{"music":{"local_audio_enabled":false}}}`), 0o644)
	_, _, raw = doReq(t, h, "GET", "/tile/cells", nil, "X-IHub-Locale", "en")
	cell = decodeObj(t, raw)["cells"].([]any)[0].(map[string]any)
	if cell["title"] != "Music" || cell["status"] != "ok" || !strings.HasPrefix(asString(cell["summary"]), "Playing: Track 1") {
		t.Fatalf("playing summary wrong: %v %v", cell["title"], cell["summary"])
	}
}

func TestRemoteControlVolumeSendspinSyncAndErrorShapes(t *testing.T) {
	setupTempEnv(t)
	m := newMockMA(t)
	m.configureCreds(t)
	app := NewApp()
	defer app.Close()
	h := NewHandler(app)

	app.sendspin.setMAPlayerID("plremote001")
	app.sendspin.setVolumeLocal(80)
	code, _, raw := doReq(t, h, "POST", "/api/music/control", map[string]any{
		"action": "volume", "player_id": "plremote001", "value": "45",
	})
	if code != 200 {
		t.Fatalf("sendspin volume control failed: %d %s", code, raw)
	}
	if vol, _ := app.sendspin.volMute(); vol != 45 {
		t.Fatalf("expected local sendspin volume synced to 45, got %d", vol)
	}
	if got := m.findCalls("players/cmd/volume_set"); len(got) == 0 || got[len(got)-1].Args["volume_level"] != float64(45) {
		t.Fatalf("volume_set RPC not sent: %+v", got)
	}

	// Invalid pagination / missing fields return 400 ok:false JSON.
	for _, u := range []string{
		"/api/music/playlists?limit=0",
		"/api/music/playlists?limit=abc",
		"/api/music/search?limit=99",
		"/api/music/recent?limit=-1",
		"/api/music/queue?limit=0",
		"/api/music/stream?provider=library",
	} {
		c, _, body := doReq(t, h, "GET", u, nil)
		if c != 400 || decodeObj(t, body)["ok"] != false {
			t.Fatalf("%s expected 400 JSON error, got %d %s", u, c, body)
		}
	}
	// Auth-required MA RPC maps to localized need_credentials with hint.
	m.mu.Lock()
	m.token = "different-expected-token"
	m.mu.Unlock()
	code, _, body := doReq(t, h, "GET", "/api/music/playlists", nil, "X-IHub-Locale", "en")
	if code != 400 {
		t.Fatalf("expected 400 on upstream auth rejection, got %d %s", code, body)
	}
	errObj := decodeObj(t, body)
	if errObj["ok"] != false || errObj["error"] != "Music Assistant is not signed in yet." || asString(errObj["hint"]) == "" {
		t.Fatalf("auth_required error shape wrong: %v", errObj)
	}
}

func TestURLQueryEscapingSanity(t *testing.T) {
	// Guard helper used by routes.
	u := "/api/music/image?ref=" + url.QueryEscape("abc123")
	if u != "/api/music/image?ref=abc123" {
		t.Fatal("sanity")
	}
}
