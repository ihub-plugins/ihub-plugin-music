package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	kit "ihub-plugin-music/kit"
)

//go:embed panel/*
var panelFS embed.FS

func writeJSONError(w http.ResponseWriter, status int, msg, hint string) {
	kit.WriteJSON(w, status, map[string]any{"ok": false, "error": msg, "hint": hint})
}

func writeServiceError(w http.ResponseWriter, err error) {
	var re *routeError
	if errors.As(err, &re) {
		writeJSONError(w, http.StatusBadRequest, re.msg, re.hint)
		return
	}
	writeJSONError(w, http.StatusBadRequest, err.Error(), "")
}

func readBodyMap(r *http.Request) (map[string]any, error) {
	m := map[string]any{}
	if r.Body == nil {
		return m, nil
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return m, nil
	}
	if err := json.Unmarshal(body, &m); err != nil || m == nil {
		return nil, errors.New("invalid JSON body")
	}
	return m, nil
}

func queryInt(r *http.Request, key string, def, lo, hi int, bounded bool) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return def, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, errors.New("invalid integer parameter: " + key)
	}
	if bounded && (v < lo || (hi > 0 && v > hi)) {
		return 0, errors.New("parameter out of range: " + key)
	}
	return v, nil
}

func mergeOK(m map[string]any) map[string]any {
	out := map[string]any{"ok": true}
	for k, v := range m {
		out[k] = v
	}
	return out
}

func (a *App) hydrateWallThumbs(ctx context.Context, items []map[string]any, maxInline int) {
	inlined := 0
	for _, it := range items {
		if asString(it["thumb_url"]) != "" {
			continue
		}
		ref := asString(it["image_ref"])
		if ref == "" || inlined >= maxInline {
			continue
		}
		if uri := a.client.imageDataURI(ctx, ref, 24*1024); uri != "" {
			it["thumb_url"] = uri
			inlined++
		}
	}
}

func (a *App) playlistsView(ctx context.Context, locale, q string, limit, offset int) (map[string]any, error) {
	items, err := a.client.listPlaylists(ctx, q, limit, offset)
	if err != nil {
		return nil, raiseMA(err, locale)
	}
	return map[string]any{"ok": true, "count": len(items), "playlists": items}, nil
}

func (a *App) tracksView(ctx context.Context, locale, itemID, provider string, limit int) (map[string]any, error) {
	if provider == "" {
		provider = "library"
	}
	tracks, err := a.client.playlistTracks(ctx, itemID, provider, limit, 0)
	if err != nil {
		return nil, raiseMA(err, locale)
	}
	return map[string]any{
		"ok": true, "item_id": itemID, "provider": provider, "count": len(tracks), "tracks": tracks,
	}, nil
}

func (a *App) searchView(ctx context.Context, locale, q, mediaType string, limit int) (map[string]any, error) {
	mt := strings.ToLower(strings.TrimSpace(mediaType))
	if mt == "" {
		mt = "all"
	}
	types := []string{"track", "playlist", "album", "artist"}
	switch mt {
	case "track", "playlist", "album", "artist":
		types = []string{mt}
	}
	res, err := a.client.searchWithError(ctx, q, types, limit)
	if err != nil {
		return nil, raiseMA(err, locale)
	}
	return map[string]any{
		"ok": true, "query": q, "media_type": mt,
		"tracks": res["tracks"], "playlists": res["playlists"],
		"albums": res["albums"], "artists": res["artists"],
	}, nil
}

func (a *App) queueView(ctx context.Context, locale, playerID string, limit int) (map[string]any, error) {
	items, err := a.getQueue(ctx, locale, playerID, limit)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []map[string]any{}
	}
	return map[string]any{"ok": true, "count": len(items), "items": items}, nil
}

// NewHandler builds the HTTP mux serving all /api/music routes, /tile/cells and /health.
func NewHandler(apps ...*App) http.Handler {
	var app *App
	if len(apps) > 0 && apps[0] != nil {
		app = apps[0]
	} else {
		app = NewApp()
	}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		kit.WriteJSON(w, http.StatusOK, map[string]any{
			"ok": true, "plugin": "music", "busy": app.Busy(),
		})
	})
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		kit.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "plugin": "music"})
	})
	mux.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) {
		lang := kit.ConfiguredLocale()
		kit.WriteJSON(w, http.StatusOK, map[string]any{
			"ok":          true,
			"ui_language": lang,
			"settings":    map[string]any{"ui_language": lang},
		})
	})
	mux.HandleFunc("GET /tile/cells", func(w http.ResponseWriter, r *http.Request) {
		kit.WriteJSON(w, http.StatusOK, map[string]any{
			"cells": []map[string]any{app.buildCell(r.Context(), kit.Locale(r))},
		})
	})

	mux.HandleFunc("GET /api/music/status", func(w http.ResponseWriter, r *http.Request) {
		kit.WriteJSON(w, http.StatusOK, app.buildStatePayload(r.Context(), kit.Locale(r), "", false, false, 30))
	})
	mux.HandleFunc("POST /api/music/state", func(w http.ResponseWriter, r *http.Request) {
		m, err := readBodyMap(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error(), "")
			return
		}
		kit.WriteJSON(w, http.StatusOK, app.buildStatePayload(
			r.Context(), kit.Locale(r), asString(m["player_id"]),
			asBool(m["include_cover_data"]), asBool(m["include_queue"]), 30,
		))
	})
	mux.HandleFunc("GET /api/music/config", func(w http.ResponseWriter, r *http.Request) {
		u, tok := getCredentials()
		info, err := app.client.serverInfo(r.Context(), u)
		reachable := err == nil
		kit.WriteJSON(w, http.StatusOK, map[string]any{
			"ok": true, "server_url": u, "token_set": tok != "", "configured": u != "" && tok != "",
			"reachable": reachable, "server_name": asString(info["name"]), "server_version": asString(info["server_version"]),
			"local_available": app.local.available(), "config": readPluginConfig(),
		})
	})
	mux.HandleFunc("POST /api/music/config", func(w http.ResponseWriter, r *http.Request) {
		m, err := readBodyMap(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error(), "")
			return
		}
		var uPtr, tPtr *string
		if v, ok := m["server_url"]; ok && v != nil {
			s := asString(v)
			uPtr = &s
		}
		if v, ok := m["token"]; ok && v != nil {
			s := asString(v)
			tPtr = &s
		}
		saved, err := saveCredentials(uPtr, tPtr)
		if err != nil {
			writeServiceError(w, raiseMA(err, kit.Locale(r)))
			return
		}
		if asBool(saved["token_set"]) {
			if _, lerr := app.client.listPlayers(r.Context()); lerr != nil {
				writeServiceError(w, raiseMA(lerr, kit.Locale(r)))
				return
			}
			app.sendspin.ensureStarted()
			app.sendspin.notifyReconnect()
		}
		kit.WriteJSON(w, http.StatusOK, mergeOK(saved))
	})
	mux.HandleFunc("POST /api/music/auth/login", func(w http.ResponseWriter, r *http.Request) {
		m, err := readBodyMap(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error(), "")
			return
		}
		username, password := asString(m["username"]), asString(m["password"])
		if strings.TrimSpace(username) == "" || password == "" {
			writeJSONError(w, http.StatusBadRequest, "username and password are required", "")
			return
		}
		res, err := app.client.loginWithPassword(r.Context(), username, password, asString(m["server_url"]))
		if err != nil {
			writeServiceError(w, raiseMA(err, kit.Locale(r)))
			return
		}
		app.sendspin.ensureStarted()
		app.sendspin.notifyReconnect()
		kit.WriteJSON(w, http.StatusOK, mergeOK(res))
	})
	mux.HandleFunc("POST /api/music/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		app.local.Stop()
		app.sendspin.shutdown()
		empty := ""
		saved, err := saveCredentials(nil, &empty)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		kit.WriteJSON(w, http.StatusOK, mergeOK(saved))
	})
	mux.HandleFunc("GET /api/music/players", func(w http.ResponseWriter, r *http.Request) {
		locale := kit.Locale(r)
		players, remoteErr := app.allPlayers(r.Context(), locale, true)
		active := app.resolveActivePlayer(players, "")
		pid := ""
		if active != nil {
			pid = asString(active["player_id"])
		}
		kit.WriteJSON(w, http.StatusOK, map[string]any{
			"ok": true, "active_player_id": pid, "players": players, "remote_error": remoteErr,
		})
	})
	mux.HandleFunc("GET /api/music/playlists", func(w http.ResponseWriter, r *http.Request) {
		limit, err1 := queryInt(r, "limit", 50, 1, 200, true)
		offset, err2 := queryInt(r, "offset", 0, 0, 0, true)
		if err1 != nil || err2 != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid pagination parameters", "")
			return
		}
		res, err := app.playlistsView(r.Context(), kit.Locale(r), r.URL.Query().Get("q"), limit, offset)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		kit.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /api/music/playlists", func(w http.ResponseWriter, r *http.Request) {
		m, err := readBodyMap(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error(), "")
			return
		}
		limit := intOr(m["limit"], 30)
		if m["limit"] == nil || limit == 0 {
			limit = 30
		}
		offset := intOr(m["offset"], 0)
		res, err := app.playlistsView(r.Context(), kit.Locale(r), asString(m["q"]), limit, offset)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		app.hydrateWallThumbs(r.Context(), res["playlists"].([]map[string]any), 8)
		kit.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("GET /api/music/playlists/tracks", func(w http.ResponseWriter, r *http.Request) {
		itemID := r.URL.Query().Get("item_id")
		if itemID == "" {
			writeJSONError(w, http.StatusBadRequest, "item_id is required", "")
			return
		}
		limit, err := queryInt(r, "limit", 200, 1, 500, true)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error(), "")
			return
		}
		provider := r.URL.Query().Get("provider")
		if provider == "" {
			provider = "library"
		}
		res, err := app.tracksView(r.Context(), kit.Locale(r), itemID, provider, limit)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		kit.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /api/music/playlists/tracks", func(w http.ResponseWriter, r *http.Request) {
		m, err := readBodyMap(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error(), "")
			return
		}
		itemID := asString(m["item_id"])
		if itemID == "" {
			writeJSONError(w, http.StatusBadRequest, "item_id is required", "")
			return
		}
		provider := strOr(m["provider"], "library")
		limit := intOr(m["limit"], 100)
		if m["limit"] == nil || limit == 0 {
			limit = 100
		}
		res, err := app.tracksView(r.Context(), kit.Locale(r), itemID, provider, limit)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		app.hydrateWallThumbs(r.Context(), res["tracks"].([]map[string]any), 8)
		kit.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("GET /api/music/search", func(w http.ResponseWriter, r *http.Request) {
		limit, err := queryInt(r, "limit", 20, 1, 50, true)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error(), "")
			return
		}
		mt := r.URL.Query().Get("media_type")
		if mt == "" {
			mt = "all"
		}
		res, err := app.searchView(r.Context(), kit.Locale(r), r.URL.Query().Get("q"), mt, limit)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		kit.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /api/music/search", func(w http.ResponseWriter, r *http.Request) {
		m, err := readBodyMap(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error(), "")
			return
		}
		limit := intOr(m["limit"], 15)
		if m["limit"] == nil || limit == 0 {
			limit = 15
		}
		res, err := app.searchView(r.Context(), kit.Locale(r), asString(m["q"]), strOr(m["media_type"], "all"), limit)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		for _, b := range []string{"tracks", "playlists", "albums"} {
			app.hydrateWallThumbs(r.Context(), res[b].([]map[string]any), 6)
		}
		kit.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("GET /api/music/recent", func(w http.ResponseWriter, r *http.Request) {
		limit, err := queryInt(r, "limit", 16, 1, 50, true)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error(), "")
			return
		}
		locale := kit.Locale(r)
		items, merr := app.client.recentlyPlayed(r.Context(), limit)
		if merr != nil {
			writeServiceError(w, raiseMA(merr, locale))
			return
		}
		kit.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(items), "items": items})
	})
	mux.HandleFunc("GET /api/music/queue", func(w http.ResponseWriter, r *http.Request) {
		limit, err := queryInt(r, "limit", 60, 1, 200, true)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error(), "")
			return
		}
		res, err := app.queueView(r.Context(), kit.Locale(r), r.URL.Query().Get("player_id"), limit)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		kit.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /api/music/queue", func(w http.ResponseWriter, r *http.Request) {
		m, err := readBodyMap(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error(), "")
			return
		}
		limit := intOr(m["limit"], 50)
		if m["limit"] == nil || limit == 0 {
			limit = 50
		}
		res, err := app.queueView(r.Context(), kit.Locale(r), asString(m["player_id"]), limit)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		kit.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /api/music/play", func(w http.ResponseWriter, r *http.Request) {
		m, err := readBodyMap(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error(), "")
			return
		}
		res, err := app.playItem(r.Context(), kit.Locale(r), parsePlayRequest(m))
		if err != nil {
			writeServiceError(w, err)
			return
		}
		kit.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /api/music/control", func(w http.ResponseWriter, r *http.Request) {
		m, err := readBodyMap(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error(), "")
			return
		}
		if strings.TrimSpace(asString(m["action"])) == "" {
			writeJSONError(w, http.StatusBadRequest, t(kit.Locale(r), "err.bad_action", "action", asString(m["action"])), "")
			return
		}
		res, err := app.control(r.Context(), kit.Locale(r), m)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		kit.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("GET /api/music/image", func(w http.ResponseWriter, r *http.Request) {
		data, mime, ok := app.client.fetchImage(r.Context(), r.URL.Query().Get("ref"))
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", mime)
		w.Header().Set("Cache-Control", "public, max-age=1800")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	})
	mux.HandleFunc("GET /api/music/stream", func(w http.ResponseWriter, r *http.Request) {
		provider, itemID := r.URL.Query().Get("provider"), r.URL.Query().Get("item_id")
		if provider == "" || itemID == "" {
			writeJSONError(w, http.StatusBadRequest, "provider and item_id are required", "")
			return
		}
		app.streamCount.Add(1)
		defer app.streamCount.Add(-1)

		upstream, ctype, err := app.client.openAudioStream(r.Context(), provider, itemID, r.Header.Get("Range"))
		if err != nil {
			writeServiceError(w, raiseMA(err, kit.Locale(r)))
			return
		}
		defer upstream.Body.Close()

		h := w.Header()
		h.Set("Content-Type", ctype)
		h.Set("Cache-Control", "no-store")
		for _, k := range []string{"Content-Range", "Accept-Ranges", "Content-Length", "ETag", "Last-Modified"} {
			if v := upstream.Header.Get(k); v != "" {
				h.Set(k, v)
			}
		}
		status := upstream.StatusCode
		if status < 200 || status >= 300 {
			status = http.StatusOK
		}
		w.WriteHeader(status)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		_, _ = io.Copy(w, upstream.Body)
	})
	mux.HandleFunc("GET /api/music/assets/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		mime := ""
		switch name {
		case "style.css":
			mime = "text/css; charset=utf-8"
		case "app.js":
			mime = "application/javascript; charset=utf-8"
		default:
			writeJSONError(w, http.StatusBadRequest, t(kit.Locale(r), "err.bad_asset"), "")
			return
		}
		data, err := panelFS.ReadFile("panel/" + name)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, t(kit.Locale(r), "err.bad_asset"), "")
			return
		}
		w.Header().Set("Content-Type", mime)
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	})

	return mux
}
