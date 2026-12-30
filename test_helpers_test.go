package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func setupTempEnv(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("IHUB_CONFIG_DIR", root)
	t.Setenv("IHUB_DATA_DIR", filepath.Join(root, "data-env"))
	t.Setenv("IHUB_CACHE_DIR", filepath.Join(root, "cache-env"))
	t.Setenv("IHUB_PLUGIN_DIR", filepath.Join(root, "plugins-env"))
	t.Setenv("IHUB_MUSIC_URL", "")
	t.Setenv("IHUB_MUSIC_TOKEN", "")
	t.Setenv("IHUB_TOKEN", "")
	return root
}

type rpcCall struct {
	Command string
	Args    map[string]any
	Token   string
	Raw     map[string]any
}

type mockMA struct {
	srv         *httptest.Server
	mu          sync.Mutex
	token       string
	calls       []rpcCall
	rawBodies   [][]byte
	players     []map[string]any
	queues      []map[string]any
	queueItems  []map[string]any
	playlists   []map[string]any
	tracks      []map[string]any
	recent      []map[string]any
	search      map[string]any
	authLogin   map[string]any
	rpcLoginErr bool
	restToken   string
	failQueues  bool
	imgBytes    []byte
	imgHits     int
	streamHits  int
	lastRange   string
	previewMode string
}

func sampleMedia(id, name, mediaType string) map[string]any {
	return map[string]any{
		"item_id":    id,
		"provider":   "library",
		"uri":        "library://" + mediaType + "/" + id,
		"media_type": mediaType,
		"name":       name,
		"duration":   180,
		"artists":    []any{map[string]any{"name": "Artist " + id}},
		"album":      map[string]any{"name": "Album"},
		"provider_mappings": []any{
			map[string]any{"provider_instance": "netease--1", "provider_domain": "netease", "item_id": "s" + id, "available": true},
		},
		"metadata": map[string]any{
			"images": []any{map[string]any{
				"type": "thumb", "path": "/imageproxy?p=" + id, "provider": "builtin", "remotely_accessible": false,
			}},
		},
	}
}

func newMockMA(t *testing.T) *mockMA {
	t.Helper()
	m := &mockMA{
		token:    "test-token-123",
		imgBytes: []byte("PNGDATA-test-image-bytes"),
		search: map[string]any{
			"tracks":    []any{sampleMedia("t9", "SearchTrack", "track")},
			"playlists": []any{},
			"albums":    []any{sampleMedia("a9", "SearchAlbum", "album")},
			"artists":   []any{sampleMedia("ar9", "SearchArtist", "artist")},
		},
		authLogin: map[string]any{
			"success": true, "access_token": "session-token-abc",
			"user": map[string]any{"display_name": "Todd"},
		},
		restToken: "rest-session-token",
	}
	p1 := map[string]any{
		"player_id": "plremote001", "display_name": "Living Room", "name": "Living Room",
		"provider": "airplay", "available": true, "enabled": true, "state": "playing",
		"volume_level": 42.0, "volume_muted": false,
	}
	p2 := map[string]any{
		"player_id": "plremote002", "display_name": "Bedroom", "name": "Bedroom",
		"provider": "sonos", "available": true, "enabled": true, "state": "paused",
		"volume_level": 30.0, "volume_muted": false,
	}
	m.players = []map[string]any{p1, p2}
	m.queues = []map[string]any{
		{
			"queue_id": "plremote001", "state": "playing", "shuffle_enabled": false, "repeat_mode": "off",
			"elapsed_time": 10.0, "elapsed_time_last_updated": float64(time.Now().Add(-2 * time.Second).Unix()),
			"current_index": 0, "items": 2,
			"current_item": map[string]any{
				"queue_item_id": "qi-0", "duration": 180.0, "name": "Track 1",
				"media_item": sampleMedia("100", "Track 1", "track"),
			},
		},
		{
			"queue_id": "plremote002", "state": "paused", "shuffle_enabled": true, "repeat_mode": "one",
			"elapsed_time": 20.0, "current_index": 0, "items": 1,
			"current_item": map[string]any{
				"queue_item_id": "qi-1", "duration": 200.0, "name": "Track B",
				"media_item": sampleMedia("200", "Track B", "track"),
			},
		},
	}
	for i := 0; i < 5; i++ {
		m.queueItems = append(m.queueItems, map[string]any{
			"queue_item_id": fmt.Sprintf("qid-%d", i), "duration": 180.0, "name": fmt.Sprintf("Track %d", i),
			"media_item": sampleMedia(fmt.Sprint(100+i), fmt.Sprintf("Track %d", i), "track"),
		})
	}
	for i := 0; i < 15; i++ {
		m.playlists = append(m.playlists, sampleMedia(fmt.Sprint(i+1), fmt.Sprintf("Playlist %d", i+1), "playlist"))
	}
	for i := 0; i < 6; i++ {
		m.tracks = append(m.tracks, sampleMedia(fmt.Sprint(300+i), fmt.Sprintf("PLTrack %d", i), "track"))
	}
	m.recent = []map[string]any{sampleMedia("501", "Recent Track", "track"), sampleMedia("601", "Recent Album", "album")}

	m.srv = httptest.NewServer(http.HandlerFunc(m.handleHTTP))
	t.Cleanup(m.srv.Close)
	return m
}

func (m *mockMA) url() string { return m.srv.URL }

func (m *mockMA) handleHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/info":
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"Mock Music Assistant","server_version":"2.11.3","server_id":"srv-test-1","schema_version":28}`))
		return
	case r.URL.Path == "/api":
		body, _ := io.ReadAll(r.Body)
		req := map[string]any{}
		_ = json.Unmarshal(body, &req)
		cmd := asString(req["command"])
		args, _ := req["args"].(map[string]any)
		authHdr := r.Header.Get("Authorization")

		m.mu.Lock()
		m.calls = append(m.calls, rpcCall{Command: cmd, Args: args, Token: authHdr, Raw: req})
		m.rawBodies = append(m.rawBodies, append([]byte(nil), body...))
		m.mu.Unlock()

		if cmd == "auth/login" {
			if m.rpcLoginErr {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte("not found"))
				return
			}
			writeMAReply(w, asString(req["message_id"]), m.authLogin)
			return
		}
		m.mu.Lock()
		expectedTok := m.token
		m.mu.Unlock()
		if authHdr != "Bearer "+expectedTok && !(cmd == "auth/token/create" && strings.HasPrefix(authHdr, "Bearer ")) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"detail":"unauthorized"}`))
			return
		}
		m.mu.Lock()
		switch cmd {
		case "auth/token/create":
			writeMAReply(w, asString(req["message_id"]), "long-lived-token-999")
		case "auth/me":
			writeMAReply(w, asString(req["message_id"]), map[string]any{"display_name": "Todd", "username": "todd"})
		case "players/all":
			writeMAReply(w, asString(req["message_id"]), m.players)
		case "player_queues/all":
			if m.failQueues {
				writeMAReply(w, asString(req["message_id"]), []any{})
			} else {
				writeMAReply(w, asString(req["message_id"]), m.queues)
			}
		case "player_queues/items":
			writeMAReply(w, asString(req["message_id"]), m.queueItems)
		case "music/playlists/library_items":
			limit := intOr(args["limit"], len(m.playlists))
			list := m.playlists
			if limit >= 0 && len(list) > limit {
				list = list[:limit]
			}
			writeMAReply(w, asString(req["message_id"]), list)
		case "music/playlists/playlist_tracks", "music/albums/album_tracks", "music/artists/artist_tracks":
			writeMAReply(w, asString(req["message_id"]), m.tracks)
		case "music/search":
			mtFilter := map[string]bool{}
			if mts, ok := args["media_types"].([]any); ok {
				for _, mt := range mts {
					mtFilter[asString(mt)] = true
				}
			}
			filtered := map[string]any{}
			for _, bk := range []string{"tracks", "playlists", "albums", "artists"} {
				single := map[string]string{"tracks": "track", "playlists": "playlist", "albums": "album", "artists": "artist"}[bk]
				if len(mtFilter) == 0 || mtFilter[single] {
					filtered[bk] = m.search[bk]
				} else {
					filtered[bk] = []any{}
				}
			}
			writeMAReply(w, asString(req["message_id"]), filtered)
		case "music/recently_played_items":
			writeMAReply(w, asString(req["message_id"]), m.recent)
		case "music/tracks/preview":
			if m.previewMode == "none" {
				writeMAReply(w, asString(req["message_id"]), "")
			} else {
				u := m.srv.URL + "/preview?id=" + asString(args["item_id"])
				writeMAReply(w, asString(req["message_id"]), u)
			}
		case "player_queues/play_media", "players/cmd/play_pause", "players/cmd/play", "players/cmd/pause",
			"players/cmd/stop", "players/cmd/next", "players/cmd/previous", "players/cmd/volume_set",
			"players/cmd/volume_mute", "player_queues/seek", "player_queues/shuffle", "player_queues/repeat",
			"player_queues/clear", "player_queues/play_index":
			writeMAReply(w, asString(req["message_id"]), map[string]any{"ok": true})
		default:
			writeMAReply(w, asString(req["message_id"]), map[string]any{})
		}
		m.mu.Unlock()
		return
	case r.URL.Path == "/auth/login":
		b, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(b, &body)
		creds, _ := body["credentials"].(map[string]any)
		if asString(creds["password"]) != "goodpass" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": m.restToken, "user": map[string]any{"username": asString(creds["username"])},
		})
		return
	case strings.HasPrefix(r.URL.Path, "/imageproxy") || strings.HasPrefix(r.URL.Path, "/img/"):
		m.mu.Lock()
		m.imgHits++
		m.mu.Unlock()
		if strings.Contains(r.URL.Path, "badmime") {
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("not an image"))
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "max-age=60")
		_, _ = w.Write(m.imgBytes)
		return
	case r.URL.Path == "/preview":
		m.mu.Lock()
		m.streamHits++
		m.lastRange = r.Header.Get("Range")
		m.mu.Unlock()
		data := []byte("0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ-stream-data-abcdefghijklmnopqrstuvwxyz")
		w.Header().Set("Content-Type", "audio/mpeg")
		if rng := r.Header.Get("Range"); rng != "" {
			w.Header().Set("Content-Range", "bytes 0-9/76")
			w.Header().Set("Accept-Ranges", "bytes")
			w.Header().Set("Content-Length", "10")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(data[:10])
			return
		}
		_, _ = w.Write(data)
		return
	}
	w.WriteHeader(http.StatusNotFound)
}

func writeMAReply(w http.ResponseWriter, id string, result any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"message_id": id, "result": result})
}

func (m *mockMA) configureCreds(t *testing.T) {
	t.Helper()
	u := m.srv.URL
	tok := m.token
	if _, err := saveCredentials(&u, &tok); err != nil {
		t.Fatalf("saveCredentials: %v", err)
	}
}

func (m *mockMA) findCalls(cmd string) []rpcCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []rpcCall
	for _, c := range m.calls {
		if c.Command == cmd {
			out = append(out, c)
		}
	}
	return out
}

// writeFakeFFplayScript writes an executable shell script used in place of ffplay.
func writeFakeFFplayScript(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "ffplay-fake")
	content := "#!/bin/sh\n" + body + "\n"
	if err := os.WriteFile(p, []byte(content), 0o755); err != nil {
		t.Fatalf("write fake ffplay: %v", err)
	}
	return p
}
