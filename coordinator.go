package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed wall_card.html
var wallCardHTML string

type routeError struct {
	msg  string
	hint string
}

func (e *routeError) Error() string { return e.msg }

type App struct {
	client      *MAClient
	local       *LocalMacPlayer
	sendspin    *SendspinBridge
	state       *stateStore
	streamCount atomic.Int64
	closeOnce   sync.Once
}

func NewApp() *App {
	st := &stateStore{}
	cli := NewMAClient()
	app := &App{
		state:    st,
		client:   cli,
		local:    NewLocalMacPlayer(cli, st),
		sendspin: NewSendspinBridge(st),
	}
	app.sendspin.ensureStarted()
	return app
}

func (a *App) Close() {
	a.closeOnce.Do(func() {
		a.local.Shutdown()
		a.sendspin.shutdown()
	})
}

// busy reports whether local speakers are actively playing audio or a browser
// stream is actively pulling audio through /api/music/stream.
func (a *App) Busy() bool {
	if a.local.busy() || a.sendspin.sink.busy() {
		return true
	}
	return a.streamCount.Load() > 0
}

func raiseMA(err error, locale string) error {
	if err == nil {
		return nil
	}
	var mae *MAError
	if errors.As(err, &mae) {
		if mae.Code == "auth_required" {
			return &routeError{msg: t(locale, "err.need_credentials"), hint: t(locale, "err.hint_signin")}
		}
		return &routeError{msg: mae.Message, hint: mae.Hint}
	}
	return &routeError{msg: err.Error()}
}

func strOr(v any, def string) string {
	s := asString(v)
	if s == "" {
		return def
	}
	return s
}

func intOr(v any, def int) int {
	if v == nil {
		return def
	}
	f, ok := toFloat(v)
	if !ok {
		return def
	}
	return int(f)
}

func lowerASCII(s string) string { return strings.ToLower(s) }

func (a *App) allPlayers(ctx context.Context, locale string, includeRemote bool) ([]map[string]any, string) {
	cfg := readPluginConfig()
	localEnabled := cfg.LocalAudioEnabled
	remoteError := ""
	remote := []map[string]any{}
	var sendspinLocal map[string]any

	if includeRemote {
		_, tok := getCredentials()
		if tok != "" {
			if localEnabled {
				a.sendspin.ensureStarted()
			}
			rawRemote, err := a.client.listPlayers(ctx)
			if err == nil {
				knownSPID := a.sendspin.maPlayerIDValue()
				for _, p := range rawRemote {
					pid := asString(p["player_id"])
					pname := asString(p["name"])
					isOurs := asString(p["provider"]) == "sendspin" &&
						(pname == sendspinName || (knownSPID != "" && pid == knownSPID))
					if isOurs {
						a.sendspin.setMAPlayerID(pid)
						if avail, _ := p["available"].(bool); avail {
							cp := make(map[string]any, len(p))
							for k, v := range p {
								cp[k] = v
							}
							cp["kind"] = "local"
							cp["name"] = t(locale, "wall.local_name")
							vol, muted := a.sendspin.volMute()
							cp["volume"] = vol
							cp["muted"] = muted
							sendspinLocal = cp
						}
						continue
					}
					remote = append(remote, p)
				}
			} else {
				remoteError = err.Error()
			}
		} else {
			remoteError = "auth_required"
		}
	}

	players := []map[string]any{}
	if localEnabled {
		if sendspinLocal != nil {
			players = append(players, sendspinLocal)
		} else {
			snap := a.local.snapshot()
			snap["name"] = t(locale, "wall.local_name")
			players = append(players, snap)
		}
	}
	players = append(players, remote...)
	return players, remoteError
}

func (a *App) resolveActivePlayer(players []map[string]any, requested string) map[string]any {
	if len(players) == 0 {
		return nil
	}
	byID := map[string]map[string]any{}
	var localP map[string]any
	for _, p := range players {
		pid := asString(p["player_id"])
		byID[pid] = p
		if localP == nil && asString(p["kind"]) == "local" {
			localP = p
		}
	}
	lookup := func(pid string) map[string]any {
		if pid == "" {
			return nil
		}
		if p := byID[pid]; p != nil {
			return p
		}
		if pid == localPlayerID && localP != nil {
			return localP
		}
		return nil
	}
	saved := a.state.read()
	for _, cand := range []string{
		strings.TrimSpace(requested),
		strings.TrimSpace(asString(saved["active_player"])),
		strings.TrimSpace(readPluginConfig().DefaultPlayer),
	} {
		if hit := lookup(cand); hit != nil {
			return hit
		}
	}
	for _, p := range players {
		if p["state"] == "playing" {
			return p
		}
	}
	if localP != nil {
		if av, _ := localP["available"].(bool); av {
			return localP
		}
	}
	for _, p := range players {
		if av, _ := p["available"].(bool); av {
			return p
		}
	}
	return players[0]
}

func (a *App) buildStatePayload(ctx context.Context, locale, playerID string, includeCoverData, includeQueue bool, queueLimit int) map[string]any {
	serverURL, tok := getCredentials()
	configured := serverURL != "" && tok != ""
	reachable := true
	authOK := configured
	errMsg := ""

	players, remoteErr := a.allPlayers(ctx, locale, configured)
	if remoteErr != "" {
		if remoteErr == "auth_required" {
			authOK = false
		} else {
			errMsg = remoteErr
			low := strings.ToLower(remoteErr)
			if strings.Contains(low, "auth") || strings.Contains(low, "token") {
				authOK = false
			} else {
				reachable = false
			}
		}
	}
	serverInfo := a.client.cachedServerInfo(ctx, serverURL)
	if !configured {
		reachable = len(serverInfo) > 0
	}
	currentUser := ""
	if configured && authOK {
		currentUser = a.client.cachedCurrentUser(ctx)
	}
	active := a.resolveActivePlayer(players, playerID)
	coverDataURI := ""
	if includeCoverData && active != nil {
		if curTr, ok := active["current_track"].(map[string]any); ok {
			ref := asString(curTr["image_ref"])
			if ref != "" {
				coverDataURI = a.client.imageDataURI(ctx, ref, 64*1024)
			}
			if coverDataURI == "" {
				coverDataURI = asString(curTr["thumb_url"])
			}
		}
	}
	queue := []map[string]any{}
	if includeQueue && active != nil {
		if q, err := a.getQueue(ctx, locale, asString(active["player_id"]), queueLimit); err == nil {
			queue = q
		}
	}
	var activeVal any
	activeID := ""
	if active != nil {
		activeVal = active
		activeID = asString(active["player_id"])
	}
	return map[string]any{
		"ok":                 true,
		"configured":         configured,
		"authenticated":      authOK,
		"reachable":          reachable,
		"server_url":         serverURL,
		"server_name":        asString(serverInfo["name"]),
		"server_version":     asString(serverInfo["server_version"]),
		"current_user":       currentUser,
		"sendspin_connected": a.sendspin.isConnected(),
		"error":              errMsg,
		"local_available":    a.local.available(),
		"active_player_id":   activeID,
		"active_player":      activeVal,
		"cover_data_uri":     coverDataURI,
		"players":            players,
		"queue":              queue,
		"ts":                 roundFloat(float64(time.Now().UnixMilli())/1000.0, 2),
	}
}

func (a *App) getQueue(ctx context.Context, locale, playerID string, limit int) ([]map[string]any, error) {
	players, _ := a.allPlayers(ctx, locale, true)
	active := a.resolveActivePlayer(players, playerID)
	if active == nil {
		return []map[string]any{}, nil
	}
	pid := asString(active["player_id"])
	if pid == localPlayerID {
		return a.local.queueItems(limit, 0), nil
	}
	items, err := a.client.queueItems(ctx, pid, limit, 0)
	if err != nil {
		return nil, raiseMA(err, locale)
	}
	return items, nil
}

func parseURIParts(uri string) (string, string, string) {
	raw := strings.TrimSpace(uri)
	if !strings.Contains(raw, "://") {
		return "", "", ""
	}
	kv := strings.SplitN(raw, "://", 2)
	restParts := strings.SplitN(kv[1], "/", 2)
	if len(restParts) != 2 {
		return kv[0], "", ""
	}
	return kv[0], strings.ToLower(restParts[0]), restParts[1]
}

type playRequest struct {
	URI            string
	MediaType      string
	ItemID         string
	Provider       string
	StreamProvider string
	StreamItemID   string
	Name           string
	Artist         string
	Album          string
	Duration       int
	ImageRef       string
	ImageURL       string
	PlayerID       string
	Option         string
	StartItem      string
	StartIndex     int
	Shuffle        *bool
}

func parsePlayRequest(m map[string]any) playRequest {
	var shuf *bool
	if v, ok := m["shuffle"]; ok && v != nil {
		b := asBool(v)
		shuf = &b
	}
	return playRequest{
		URI:            asString(m["uri"]),
		MediaType:      strOr(m["media_type"], "track"),
		ItemID:         asString(m["item_id"]),
		Provider:       strOr(m["provider"], "library"),
		StreamProvider: asString(m["stream_provider"]),
		StreamItemID:   asString(m["stream_item_id"]),
		Name:           asString(m["name"]),
		Artist:         asString(m["artist"]),
		Album:          asString(m["album"]),
		Duration:       intOr(m["duration"], 0),
		ImageRef:       asString(m["image_ref"]),
		ImageURL:       asString(m["image_url"]),
		PlayerID:       asString(m["player_id"]),
		Option:         strOr(m["option"], "play"),
		StartItem:      asString(m["start_item"]),
		StartIndex:     intOr(m["start_index"], 0),
		Shuffle:        shuf,
	}
}

func (a *App) playItem(ctx context.Context, locale string, req playRequest) (map[string]any, error) {
	players, _ := a.allPlayers(ctx, locale, true)
	active := a.resolveActivePlayer(players, req.PlayerID)
	if active == nil {
		return nil, &routeError{msg: t(locale, "err.no_player")}
	}
	pid := asString(active["player_id"])
	a.state.update(map[string]any{"active_player": pid})

	uri, mediaType, itemID, provider := req.URI, req.MediaType, req.ItemID, req.Provider
	if uri != "" && (itemID == "" || mediaType == "") {
		uProv, uType, uID := parseURIParts(uri)
		if provider == "" && uProv != "" {
			provider = uProv
		}
		if provider == "" {
			provider = "library"
		}
		if uType != "" {
			mediaType = uType
		}
		if itemID == "" {
			itemID = uID
		}
	}
	if uri == "" && itemID != "" {
		p := provider
		if p == "" {
			p = "library"
		}
		mt := mediaType
		if mt == "" {
			mt = "track"
		}
		uri = fmt.Sprintf("%s://%s/%s", p, mt, itemID)
	}
	mtype := strings.ToLower(mediaType)
	if mtype == "" {
		mtype = "track"
	}

	if pid == localPlayerID {
		var tracks []map[string]any
		var err error
		var snap map[string]any
		switch mtype {
		case "playlist":
			tracks, err = a.client.playlistTracks(ctx, itemID, provider, 200, 0)
			if err == nil {
				idx := maxInt(0, req.StartIndex)
				if req.StartItem != "" {
					for i, tr := range tracks {
						if tr["uri"] == req.StartItem || tr["item_id"] == req.StartItem {
							idx = i
							break
						}
					}
				}
				snap, err = a.local.PlayTracks(tracks, req.Option, idx, req.Shuffle)
			}
		case "album":
			tracks, err = a.client.albumTracks(ctx, itemID, provider)
			if err == nil {
				snap, err = a.local.PlayTracks(tracks, req.Option, maxInt(0, req.StartIndex), req.Shuffle)
			}
		case "artist":
			tracks, err = a.client.artistTracks(ctx, itemID, provider)
			if err == nil {
				snap, err = a.local.PlayTracks(tracks, req.Option, 0, req.Shuffle)
			}
		default:
			track := map[string]any{
				"item_id":         itemID,
				"provider":        provider,
				"stream_provider": strOr(req.StreamProvider, provider),
				"stream_item_id":  strOr(req.StreamItemID, itemID),
				"uri":             uri,
				"media_type":      "track",
				"name":            strOr(req.Name, strOr(itemID, "Track")),
				"artist":          req.Artist,
				"album":           req.Album,
				"duration":        maxInt(0, req.Duration),
				"image_ref":       req.ImageRef,
				"image_url":       req.ImageURL,
			}
			snap, err = a.local.PlayTracks([]map[string]any{track}, req.Option, 0, req.Shuffle)
		}
		if err != nil {
			return nil, raiseMA(err, locale)
		}
		snap["name"] = t(locale, "wall.local_name")
		return map[string]any{"ok": true, "player_id": pid, "player": snap}, nil
	}

	if asString(a.local.snapshot()["state"]) == "playing" {
		a.local.Stop()
	}
	if uri == "" {
		return nil, &routeError{msg: "Media URI or item_id is required"}
	}
	if _, err := a.client.playMedia(ctx, pid, uri, req.Option, req.StartItem, req.Shuffle); err != nil {
		return nil, raiseMA(err, locale)
	}
	select {
	case <-ctx.Done():
	case <-time.After(150 * time.Millisecond):
	}
	state := a.buildStatePayload(ctx, locale, pid, false, false, 30)
	return map[string]any{"ok": true, "player_id": pid, "player": state["active_player"]}, nil
}

func parseBoolValue(val string, def bool) bool {
	if val == "" {
		return def
	}
	switch strings.ToLower(val) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func isIntString(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	s = strings.TrimPrefix(s, "-")
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func repeatCycle(cur string) string {
	switch cur {
	case "off":
		return "all"
	case "all":
		return "one"
	default:
		return "off"
	}
}

func (a *App) control(ctx context.Context, locale string, m map[string]any) (map[string]any, error) {
	actionRaw := asString(m["action"])
	act := strings.ToLower(strings.TrimSpace(actionRaw))
	playerID := asString(m["player_id"])
	valStr := ""
	if m["value"] != nil {
		valStr = asString(m["value"])
	}
	indexVal := intOr(m["index"], 0)

	if act == "select_player" {
		target := strings.TrimSpace(valStr)
		if target == "" {
			target = strings.TrimSpace(playerID)
		}
		players, _ := a.allPlayers(ctx, locale, true)
		for _, p := range players {
			if asString(p["player_id"]) == target && target != "" {
				a.state.update(map[string]any{"active_player": target})
				return map[string]any{"ok": true, "player_id": target, "player": p}, nil
			}
		}
		return nil, &routeError{msg: t(locale, "err.no_player")}
	}

	players, _ := a.allPlayers(ctx, locale, true)
	active := a.resolveActivePlayer(players, playerID)
	if active == nil {
		return nil, &routeError{msg: t(locale, "err.no_player")}
	}
	pid := asString(active["player_id"])

	if pid == localPlayerID {
		lp := a.local
		var snap map[string]any
		var err error
		switch act {
		case "play_pause":
			snap, err = lp.PlayPause()
		case "play":
			snap, err = lp.Resume()
		case "pause":
			snap = lp.Pause()
		case "stop":
			snap = lp.Stop()
		case "next":
			snap, err = lp.NextTrack()
		case "previous", "prev":
			snap, err = lp.PreviousTrack()
		case "volume":
			f, ok := toFloat(valStr)
			if !ok {
				return nil, &routeError{msg: "invalid volume value"}
			}
			snap, err = lp.SetVolume(int(f))
		case "mute":
			muted := parseBoolValue(valStr, !asBool(lp.snapshot()["muted"]))
			snap, err = lp.SetMute(muted)
		case "seek":
			f, ok := toFloat(valStr)
			if !ok {
				return nil, &routeError{msg: "invalid seek value"}
			}
			snap, err = lp.Seek(f)
		case "shuffle":
			shuf := parseBoolValue(valStr, !asBool(lp.snapshot()["shuffle"]))
			snap = lp.SetShuffle(shuf)
		case "repeat":
			mode := strings.ToLower(valStr)
			if mode == "" {
				mode = repeatCycle(asString(lp.snapshot()["repeat"]))
			}
			snap = lp.SetRepeat(mode)
		case "clear":
			snap = lp.ClearQueue()
		case "play_index":
			idx := indexVal
			if isIntString(valStr) {
				f, _ := toFloat(valStr)
				idx = int(f)
			}
			snap, err = lp.PlayIndex(idx)
		default:
			return nil, &routeError{msg: t(locale, "err.bad_action", "action", actionRaw)}
		}
		if err != nil {
			return nil, raiseMA(err, locale)
		}
		snap["name"] = t(locale, "wall.local_name")
		return map[string]any{"ok": true, "player_id": pid, "player": snap}, nil
	}

	cli := a.client
	sendspinPID := a.sendspin.maPlayerIDValue()
	var rpcErr error
	switch act {
	case "play_pause":
		_, rpcErr = cli.playerCmd(ctx, pid, "play_pause", nil)
	case "play":
		_, rpcErr = cli.playerCmd(ctx, pid, "play", nil)
	case "pause":
		_, rpcErr = cli.playerCmd(ctx, pid, "pause", nil)
	case "stop":
		_, rpcErr = cli.playerCmd(ctx, pid, "stop", nil)
	case "next":
		_, rpcErr = cli.playerCmd(ctx, pid, "next", nil)
	case "previous", "prev":
		_, rpcErr = cli.playerCmd(ctx, pid, "previous", nil)
	case "volume":
		f, ok := toFloat(valStr)
		if !ok {
			return nil, &routeError{msg: "invalid volume value"}
		}
		lvl := clamp(int(math.Round(f)), 0, 100)
		if pid == sendspinPID && sendspinPID != "" {
			a.sendspin.setVolumeLocal(lvl)
			_, _ = cli.playerCmd(ctx, pid, "volume_set", map[string]any{"volume_level": lvl})
		} else {
			_, rpcErr = cli.playerCmd(ctx, pid, "volume_set", map[string]any{"volume_level": lvl})
		}
	case "mute":
		muted := parseBoolValue(valStr, !asBool(active["muted"]))
		if pid == sendspinPID && sendspinPID != "" {
			a.sendspin.setMuteLocal(muted)
			_, _ = cli.playerCmd(ctx, pid, "volume_mute", map[string]any{"muted": muted})
		} else {
			_, rpcErr = cli.playerCmd(ctx, pid, "volume_mute", map[string]any{"muted": muted})
		}
	case "seek":
		f, ok := toFloat(valStr)
		if !ok {
			return nil, &routeError{msg: "invalid seek value"}
		}
		pos := maxInt(0, int(math.Round(f)))
		_, rpcErr = cli.queueCmd(ctx, pid, "seek", map[string]any{"position": pos})
	case "shuffle":
		shuf := parseBoolValue(valStr, !asBool(active["shuffle"]))
		_, rpcErr = cli.queueCmd(ctx, pid, "shuffle", map[string]any{"shuffle_enabled": shuf})
	case "repeat":
		mode := strings.ToLower(valStr)
		if mode == "" {
			mode = repeatCycle(asString(active["repeat"]))
		}
		_, rpcErr = cli.queueCmd(ctx, pid, "repeat", map[string]any{"repeat_mode": mode})
	case "clear":
		_, rpcErr = cli.queueCmd(ctx, pid, "clear", nil)
	case "play_index":
		idx := indexVal
		if isIntString(valStr) {
			f, _ := toFloat(valStr)
			idx = int(f)
		}
		_, rpcErr = cli.queueCmd(ctx, pid, "play_index", map[string]any{"index": idx})
	default:
		return nil, &routeError{msg: t(locale, "err.bad_action", "action", actionRaw)}
	}
	if rpcErr != nil {
		return nil, raiseMA(rpcErr, locale)
	}
	select {
	case <-ctx.Done():
	case <-time.After(100 * time.Millisecond):
	}
	state := a.buildStatePayload(ctx, locale, pid, false, false, 30)
	return map[string]any{"ok": true, "player_id": pid, "player": state["active_player"]}, nil
}

var wallLabelKeys = []string{
	"tab_playlists", "tab_search", "tab_queue", "idle_title", "idle_sub",
	"search_placeholder", "empty_playlists", "empty_search", "no_results",
	"empty_queue", "back", "play_all", "loading", "setup_title", "setup_hint",
	"url_placeholder", "user_placeholder", "pass_placeholder", "token_placeholder",
	"connect_btn", "use_token", "use_login", "tracks_unit",
}

func clip80(s string) string {
	r := []rune(s)
	if len(r) > 80 {
		return string(r[:80])
	}
	return s
}

func (a *App) buildCell(ctx context.Context, locale string) map[string]any {
	state := a.buildStatePayload(ctx, locale, "", true, false, 30)
	active, _ := state["active_player"].(map[string]any)
	track, _ := active["current_track"].(map[string]any)
	auth := asBool(state["authenticated"])
	reachable := asBool(state["reachable"])

	var playlists any
	if auth {
		limit := readPluginConfig().WallPlaylistLimit
		rawPL, err := a.client.listPlaylists(ctx, "", limit, 0)
		if err == nil {
			if len(rawPL) > limit {
				rawPL = rawPL[:limit]
			}
			out := []map[string]any{}
			for _, p := range rawPL {
				out = append(out, map[string]any{
					"item_id":    p["item_id"],
					"provider":   p["provider"],
					"uri":        p["uri"],
					"media_type": "playlist",
					"name":       p["name"],
					"owner":      p["owner"],
					"thumb_url":  p["thumb_url"],
				})
			}
			playlists = out
		}
	}

	summary := ""
	statusStr := "ok"
	switch {
	case !auth:
		summary = t(locale, "status.unconfigured")
		statusStr = "warn"
	case !reachable:
		summary = t(locale, "status.unreachable")
		statusStr = "warn"
	case active != nil && active["state"] == "playing" && track != nil && asString(track["name"]) != "":
		summary = clip80(t(locale, "status.playing", "title", track["name"]))
	case active != nil && active["state"] == "paused" && track != nil && asString(track["name"]) != "":
		summary = clip80(t(locale, "status.paused", "title", track["name"]))
	default:
		players, _ := state["players"].([]map[string]any)
		summary = clip80(t(locale, "status.idle", "players", len(players)))
	}

	playersOut := []map[string]any{}
	if ps, ok := state["players"].([]map[string]any); ok {
		for i, p := range ps {
			if i >= 12 {
				break
			}
			playersOut = append(playersOut, map[string]any{
				"player_id": p["player_id"],
				"name":      p["name"],
				"kind":      p["kind"],
				"available": p["available"],
				"state":     p["state"],
				"volume":    p["volume"],
				"muted":     p["muted"],
			})
		}
	}
	labels := map[string]string{}
	for _, k := range wallLabelKeys {
		labels[k] = t(locale, "wall."+k)
	}
	var activeData any
	if active != nil {
		activeData = active
	}
	embedData := map[string]any{
		"authenticated":    auth,
		"reachable":        reachable,
		"server_url":       state["server_url"],
		"error":            state["error"],
		"active_player_id": state["active_player_id"],
		"active_player":    activeData,
		"cover_data_uri":   state["cover_data_uri"],
		"players":          playersOut,
		"playlists":        playlists,
		"labels":           labels,
		"theme_hint":       hostTheme(),
	}
	return map[string]any{
		"id":          "music.player",
		"title":       t(locale, "tile.player.title"),
		"status":      statusStr,
		"summary":     summary,
		"href":        "/?tool=music",
		"zone":        "status",
		"order":       35,
		"stale_after": 60,
		"source":      "music",
		"updated_at":  time.Now().Unix(),
		"embed": map[string]any{
			"html":   wallCardHTML,
			"height": 340,
			"data":   embedData,
		},
	}
}
