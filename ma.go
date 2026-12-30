package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

type callOptions struct {
	serverURL   string
	token       string
	tokenSet    bool
	requireAuth bool
	timeout     time.Duration
}

type callOpt func(*callOptions)

func withServerURL(u string) callOpt      { return func(o *callOptions) { o.serverURL = u } }
func withToken(t string) callOpt          { return func(o *callOptions) { o.token = t; o.tokenSet = true } }
func withoutAuth() callOpt                { return func(o *callOptions) { o.requireAuth = false } }
func withTimeout(d time.Duration) callOpt { return func(o *callOptions) { o.timeout = d } }

type MAClient struct {
	hc      *http.Client
	Images  *ImageRegistry
	mu      sync.Mutex
	infoTS  time.Time
	infoURL string
	info    map[string]any
	userTS  time.Time
	userKey string
	user    string
}

func NewMAClient() *MAClient {
	tr := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       60 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
	}
	return &MAClient{
		hc:     &http.Client{Transport: tr, CheckRedirect: safeRedirect},
		Images: NewImageRegistry(),
	}
}

func safeRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return fmt.Errorf("stopped after 10 redirects")
	}
	if len(via) > 0 {
		orig := via[0].URL.Host
		if !strings.EqualFold(orig, req.URL.Host) {
			req.Header.Del("Authorization")
		}
	}
	return nil
}

func sameHost(rawA, rawB string) bool {
	a, errA := url.Parse(rawA)
	b, errB := url.Parse(rawB)
	if errA != nil || errB != nil {
		return false
	}
	return strings.EqualFold(a.Host, b.Host)
}

func newMessageID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (c *MAClient) command(ctx context.Context, cmd string, args map[string]any, opts ...callOpt) (any, error) {
	o := callOptions{requireAuth: true, timeout: 10 * time.Second}
	for _, fn := range opts {
		fn(&o)
	}
	cfgURL, cfgTok := getCredentials()
	base := cfgURL
	if o.serverURL != "" {
		base = normalizeServerURL(o.serverURL)
	}
	tok := cfgTok
	if o.tokenSet {
		tok = strings.TrimSpace(o.token)
	}
	if base == "" {
		return nil, maErrf("not_configured", "Music Assistant server URL is not configured", "")
	}
	if o.requireAuth && tok == "" {
		return nil, maErrf("auth_required", "Music Assistant authentication required",
			"Sign in with your Music Assistant account or paste an access token in the Music panel.")
	}

	payload := map[string]any{
		"message_id": newMessageID(),
		"command":    cmd,
	}
	if len(args) > 0 {
		cleaned := map[string]any{}
		for k, v := range args {
			if v != nil {
				cleaned[k] = v
			}
		}
		if len(cleaned) > 0 {
			payload["args"] = cleaned
		}
	}
	body, _ := json.Marshal(payload)
	ctx, cancel := context.WithTimeout(ctx, o.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api", bytes.NewReader(body))
	if err != nil {
		return nil, maErrf("network_error", err.Error(), "")
	}
	req.Header.Set("User-Agent", "ihub-plugin-music/0.1")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, maErrf("network_error", fmt.Sprintf("Music Assistant request failed (%s): %v", cmd, err),
			fmt.Sprintf("Verify %s is reachable on your network.", base))
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, maErrf("auth_required", "Music Assistant rejected the access token",
			"Sign in again or generate a new Long-Lived Access Token in Music Assistant Settings -> Profile -> Security.")
	}
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		detail := strings.TrimSpace(string(b))
		if len(detail) > 240 {
			detail = detail[:240]
		}
		if detail == "" {
			detail = cmd
		}
		return nil, maErrf("http_error", fmt.Sprintf("Music Assistant HTTP %d: %s", resp.StatusCode, detail),
			"Check Music Assistant server logs or API version.")
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, maErrf("network_error", err.Error(), "")
	}
	if len(raw) == 0 {
		return nil, nil
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, maErrf("bad_json", fmt.Sprintf("Music Assistant returned non-JSON for %s", cmd), "")
	}
	if m, ok := decoded.(map[string]any); ok {
		if m["error_code"] != nil {
			ec := asIntVal(m["error_code"])
			details := asString(m["details"])
			if details == "" {
				details = "Unknown Music Assistant error"
			}
			switch ec {
			case 20, 21, 22, 23:
				return nil, maErrf("auth_required", details, "Sign in again or generate a Long-Lived Access Token in Music Assistant.")
			default:
				return nil, maErrf(fmt.Sprintf("ma_%d", ec), details, "")
			}
		}
		if _, hasRes := m["result"]; hasRes {
			if _, hasID := m["message_id"]; hasID {
				return m["result"], nil
			}
		}
	}
	return decoded, nil
}

func (c *MAClient) serverInfo(ctx context.Context, serverURL string) (map[string]any, error) {
	base := normalizeServerURL(serverURL)
	if base == "" {
		base, _ = getCredentials()
	}
	if base == "" {
		return nil, maErrf("no_url", "Server URL is empty", "")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/info", nil)
	if err != nil {
		return nil, maErrf("unreachable", fmt.Sprintf("Cannot reach Music Assistant at %s", base), "")
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, maErrf("unreachable", fmt.Sprintf("Cannot reach Music Assistant at %s", base),
			"Check that Music Assistant is running and reachable from this machine.")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, maErrf("unreachable", fmt.Sprintf("Cannot reach Music Assistant at %s", base),
			"Check that Music Assistant is running and reachable from this machine.")
	}
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil || m == nil {
		return nil, maErrf("invalid_server", fmt.Sprintf("Invalid response from %s/info", base),
			"Verify the URL points to a Music Assistant server (default port 8095).")
	}
	return m, nil
}

func (c *MAClient) cachedServerInfo(ctx context.Context, serverURL string) map[string]any {
	base := normalizeServerURL(serverURL)
	if base == "" {
		base, _ = getCredentials()
	}
	if base == "" {
		return map[string]any{}
	}
	c.mu.Lock()
	if c.infoURL == base && time.Since(c.infoTS) < 300*time.Second && c.info != nil {
		info := c.info
		c.mu.Unlock()
		return info
	}
	c.mu.Unlock()

	info, err := c.serverInfo(ctx, base)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		if c.infoURL == base && c.info != nil {
			return c.info
		}
		return map[string]any{}
	}
	c.infoTS, c.infoURL, c.info = time.Now(), base, info
	return info
}

func (c *MAClient) cachedCurrentUser(ctx context.Context) string {
	base, tok := getCredentials()
	if base == "" || tok == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(tok))
	key := base + ":" + hex.EncodeToString(sum[:])[:12]
	c.mu.Lock()
	if c.userKey == key && time.Since(c.userTS) < 300*time.Second {
		u := c.user
		c.mu.Unlock()
		return u
	}
	c.mu.Unlock()

	name := ""
	if res, err := c.command(ctx, "auth/me", nil, withTimeout(4*time.Second)); err == nil {
		if m, ok := res.(map[string]any); ok {
			name = strings.TrimSpace(asString(m["display_name"]))
			if name == "" {
				name = strings.TrimSpace(asString(m["username"]))
			}
		}
	}
	c.mu.Lock()
	c.userTS, c.userKey, c.user = time.Now(), key, name
	c.mu.Unlock()
	return name
}

func (c *MAClient) loginWithPassword(ctx context.Context, username, password, serverURL string) (map[string]any, error) {
	base := strings.TrimSpace(serverURL)
	if base != "" {
		base = normalizeServerURL(base)
	} else {
		base, _ = getCredentials()
	}
	if base == "" {
		return nil, maErrf("bad_url", "Server URL is required", "")
	}
	if strings.TrimSpace(username) == "" || password == "" {
		return nil, maErrf("bad_args", "Username and password are required", "")
	}
	token := ""
	userInfo := map[string]any{}
	res, err := c.command(ctx, "auth/login", map[string]any{
		"username": strings.TrimSpace(username), "password": password, "device_name": "ihub-music",
	}, withServerURL(base), withToken(""), withoutAuth())
	if err == nil {
		if m, ok := res.(map[string]any); ok {
			if succ, ok := m["success"].(bool); ok && !succ {
				msg := asString(m["error"])
				if msg == "" {
					msg = "Invalid credentials"
				}
				return nil, maErrf("auth_failed", msg, "")
			}
			token = strings.TrimSpace(asString(m["access_token"]))
			if token == "" {
				token = strings.TrimSpace(asString(m["token"]))
			}
			if u, ok := m["user"].(map[string]any); ok {
				userInfo = u
			}
		}
	} else if mae, ok := err.(*MAError); ok && (mae.Code == "auth_failed" || mae.Code == "network_error" || mae.Code == "unreachable") {
		return nil, mae
	} else {
		// Fallback REST login
		body, _ := json.Marshal(map[string]any{"credentials": map[string]any{"username": strings.TrimSpace(username), "password": password}})
		rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		req, rerr := http.NewRequestWithContext(rctx, http.MethodPost, base+"/auth/login", bytes.NewReader(body))
		if rerr != nil {
			return nil, maErrf("auth_failed", "Login failed: "+rerr.Error(), "")
		}
		req.Header.Set("Content-Type", "application/json")
		resp, rerr := c.hc.Do(req)
		if rerr != nil {
			return nil, maErrf("auth_failed", fmt.Sprintf("Login failed: %v", rerr), "")
		}
		defer resp.Body.Close()
		if resp.StatusCode == 401 || resp.StatusCode == 403 || resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, maErrf("auth_failed", "Invalid username or password", "")
		}
		var b map[string]any
		if json.NewDecoder(resp.Body).Decode(&b) != nil {
			return nil, maErrf("auth_failed", "Login failed: invalid response", "")
		}
		token = strings.TrimSpace(asString(b["access_token"]))
		if token == "" {
			token = strings.TrimSpace(asString(b["token"]))
		}
		if u, ok := b["user"].(map[string]any); ok {
			userInfo = u
		}
	}
	if token == "" {
		return nil, maErrf("auth_failed", "Music Assistant did not return an access token", "")
	}
	if longRes, lerr := c.command(ctx, "auth/token/create", map[string]any{
		"name": fmt.Sprintf("ihub-music-%d", time.Now().Unix()%10000),
	}, withServerURL(base), withToken(token)); lerr == nil {
		switch v := longRes.(type) {
		case string:
			if s := strings.TrimSpace(v); s != "" {
				token = s
			}
		case map[string]any:
			if s := strings.TrimSpace(asString(v["token"])); s != "" {
				token = s
			}
		}
	}
	saved, err := saveCredentials(&base, &token)
	if err != nil {
		return nil, err
	}
	userName := asString(userInfo["display_name"])
	if userName == "" {
		userName = asString(userInfo["username"])
	}
	if userName == "" {
		userName = strings.TrimSpace(username)
	}
	saved["user"] = userName
	return saved, nil
}

func extractItems(raw any) []any {
	if m, ok := raw.(map[string]any); ok {
		if arr, ok := m["items"].([]any); ok {
			return arr
		}
		return nil
	}
	if arr, ok := raw.([]any); ok {
		return arr
	}
	return nil
}

func (c *MAClient) listPlayers(ctx context.Context) ([]map[string]any, error) {
	base, _ := getCredentials()
	rawPlayers, err := c.command(ctx, "players/all", nil)
	if err != nil {
		return nil, err
	}
	queueMap := map[string]map[string]any{}
	if rawQueues, qerr := c.command(ctx, "player_queues/all", nil); qerr == nil {
		if arr, ok := rawQueues.([]any); ok {
			for _, q := range arr {
				if qm, ok := q.(map[string]any); ok && asString(qm["queue_id"]) != "" {
					queueMap[asString(qm["queue_id"])] = qm
				}
			}
		}
	}
	out := []map[string]any{}
	if arr, ok := rawPlayers.([]any); ok {
		for _, p := range arr {
			pm, ok := p.(map[string]any)
			if !ok || asString(pm["player_id"]) == "" {
				continue
			}
			if v, exists := pm["enabled"]; exists && v == false {
				continue
			}
			pid := asString(pm["player_id"])
			out = append(out, normalizePlayer(pm, queueMap[pid], base, c.Images))
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		ai, aj := out[i]["available"].(bool), out[j]["available"].(bool)
		if ai != aj {
			return ai
		}
		pi, pj := out[i]["state"] == "playing", out[j]["state"] == "playing"
		if pi != pj {
			return pi
		}
		return strings.ToLower(asString(out[i]["name"])) < strings.ToLower(asString(out[j]["name"]))
	})
	return out, nil
}

func (c *MAClient) listPlaylists(ctx context.Context, search string, limit, offset int) ([]map[string]any, error) {
	base, _ := getCredentials()
	args := map[string]any{"limit": limit, "offset": offset}
	if s := strings.TrimSpace(search); s != "" {
		args["search"] = s
	}
	raw, err := c.command(ctx, "music/playlists/library_items", args)
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, it := range extractItems(raw) {
		if m, ok := it.(map[string]any); ok {
			out = append(out, normalizeMediaItem(m, base, c.Images, "playlist"))
		}
	}
	return out, nil
}

func (c *MAClient) playlistTracks(ctx context.Context, itemID, provider string, limit, offset int) ([]map[string]any, error) {
	base, _ := getCredentials()
	if provider == "" {
		provider = "library"
	}
	raw, err := c.command(ctx, "music/playlists/playlist_tracks", map[string]any{
		"item_id": itemID, "provider_instance_id_or_domain": provider, "limit": limit, "offset": offset,
	})
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, it := range extractItems(raw) {
		if m, ok := it.(map[string]any); ok {
			out = append(out, normalizeMediaItem(m, base, c.Images, "track"))
		}
	}
	return out, nil
}

func (c *MAClient) albumTracks(ctx context.Context, itemID, provider string) ([]map[string]any, error) {
	base, _ := getCredentials()
	if provider == "" {
		provider = "library"
	}
	raw, err := c.command(ctx, "music/albums/album_tracks", map[string]any{
		"item_id": itemID, "provider_instance_id_or_domain": provider,
	})
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, it := range extractItems(raw) {
		if m, ok := it.(map[string]any); ok {
			out = append(out, normalizeMediaItem(m, base, c.Images, "track"))
		}
	}
	return out, nil
}

func (c *MAClient) artistTracks(ctx context.Context, itemID, provider string) ([]map[string]any, error) {
	base, _ := getCredentials()
	if provider == "" {
		provider = "library"
	}
	raw, err := c.command(ctx, "music/artists/artist_tracks", map[string]any{
		"item_id": itemID, "provider_instance_id_or_domain": provider,
	})
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, it := range extractItems(raw) {
		if m, ok := it.(map[string]any); ok {
			out = append(out, normalizeMediaItem(m, base, c.Images, "track"))
		}
	}
	return out, nil
}

func (c *MAClient) searchWithError(ctx context.Context, query string, mediaTypes []string, limit int) (map[string][]map[string]any, error) {
	res := map[string][]map[string]any{
		"tracks": {}, "playlists": {}, "albums": {}, "artists": {},
	}
	q := strings.TrimSpace(query)
	if q == "" {
		return res, nil
	}
	if len(mediaTypes) == 0 {
		mediaTypes = []string{"track", "playlist", "album", "artist"}
	}
	base, _ := getCredentials()
	raw, err := c.command(ctx, "music/search", map[string]any{
		"search_query": q, "media_types": mediaTypes, "limit": limit,
	}, withTimeout(25*time.Second))
	if err != nil {
		return nil, err
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return res, nil
	}
	for key, dt := range map[string]string{"tracks": "track", "playlists": "playlist", "albums": "album", "artists": "artist"} {
		arr := []map[string]any{}
		if list, ok := m[key].([]any); ok {
			for _, it := range list {
				if im, ok := it.(map[string]any); ok {
					arr = append(arr, normalizeMediaItem(im, base, c.Images, dt))
				}
			}
		}
		res[key] = arr
	}
	return res, nil
}

func (c *MAClient) recentlyPlayed(ctx context.Context, limit int) ([]map[string]any, error) {
	base, _ := getCredentials()
	raw, err := c.command(ctx, "music/recently_played_items", map[string]any{"limit": limit})
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, it := range extractItems(raw) {
		if m, ok := it.(map[string]any); ok {
			out = append(out, normalizeMediaItem(m, base, c.Images, "track"))
		}
	}
	return out, nil
}

func (c *MAClient) queueItems(ctx context.Context, queueID string, limit, offset int) ([]map[string]any, error) {
	base, _ := getCredentials()
	raw, err := c.command(ctx, "player_queues/items", map[string]any{
		"queue_id": queueID, "limit": limit, "offset": offset,
	})
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for idx, it := range extractItems(raw) {
		qi, ok := it.(map[string]any)
		if !ok {
			continue
		}
		media := qi
		if m, ok := qi["media_item"].(map[string]any); ok {
			media = m
		}
		norm := normalizeMediaItem(media, base, c.Images, "track")
		qid := asString(qi["queue_item_id"])
		if qid == "" {
			qid = itoa(idx)
		}
		norm["queue_item_id"] = qid
		norm["index"] = offset + idx
		if f, ok := toFloat(qi["duration"]); ok && f > 0 && asIntVal(norm["duration"]) == 0 {
			norm["duration"] = maxInt(0, int(f))
		}
		out = append(out, norm)
	}
	return out, nil
}

func (c *MAClient) trackPreviewURL(ctx context.Context, provider, itemID string) (string, error) {
	base, _ := getCredentials()
	if provider == "" {
		provider = "library"
	}
	res, err := c.command(ctx, "music/tracks/preview", map[string]any{
		"provider_instance_id_or_domain": provider, "item_id": itemID,
	})
	if err != nil {
		return "", err
	}
	rawURL := ""
	switch v := res.(type) {
	case string:
		rawURL = strings.TrimSpace(v)
	case map[string]any:
		rawURL = strings.TrimSpace(asString(v["url"]))
		if rawURL == "" {
			rawURL = strings.TrimSpace(asString(v["preview_url"]))
		}
	}
	if rawURL == "" {
		return "", maErrf("no_stream", "Music Assistant did not return an audio stream URL", "")
	}
	if strings.HasPrefix(rawURL, "http://") || strings.HasPrefix(rawURL, "https://") {
		return rawURL, nil
	}
	bu, err := url.Parse(strings.TrimRight(base, "/") + "/")
	if err != nil {
		return "", maErrf("no_stream", "Invalid base URL", "")
	}
	rel, err := url.Parse(strings.TrimLeft(rawURL, "/"))
	if err != nil {
		return "", maErrf("no_stream", "Invalid stream URL", "")
	}
	return bu.ResolveReference(rel).String(), nil
}

func (c *MAClient) playMedia(ctx context.Context, queueID, media, option, startItem string, shuffle *bool) (any, error) {
	if option == "" {
		option = "play"
	}
	args := map[string]any{"queue_id": queueID, "media": media, "option": option}
	if startItem != "" {
		args["start_item"] = startItem
	}
	if shuffle != nil {
		args["shuffle"] = *shuffle
	}
	return c.command(ctx, "player_queues/play_media", args)
}

func (c *MAClient) playerCmd(ctx context.Context, playerID, cmd string, extra map[string]any) (any, error) {
	args := map[string]any{"player_id": playerID}
	for k, v := range extra {
		args[k] = v
	}
	return c.command(ctx, "players/cmd/"+cmd, args)
}

func (c *MAClient) queueCmd(ctx context.Context, queueID, cmd string, extra map[string]any) (any, error) {
	args := map[string]any{"queue_id": queueID}
	for k, v := range extra {
		args[k] = v
	}
	return c.command(ctx, "player_queues/"+cmd, args)
}

func (c *MAClient) fetchImage(ctx context.Context, ref string) ([]byte, string, bool) {
	if ref == "" {
		return nil, "", false
	}
	if data, mime, ok := c.Images.getCached(ref); ok {
		return data, mime, true
	}
	upstream := c.Images.Resolve(ref)
	if upstream == "" {
		return nil, "", false
	}
	base, tok := getCredentials()
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, upstream, nil)
	if err != nil {
		return nil, "", false
	}
	req.Header.Set("Accept", "image/*")
	if tok != "" && sameHost(upstream, base) {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, "", false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", false
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil || len(data) == 0 {
		return nil, "", false
	}
	mime := strings.TrimSpace(strings.SplitN(resp.Header.Get("Content-Type"), ";", 2)[0])
	if mime == "" {
		mime = "image/jpeg"
	}
	if !strings.HasPrefix(mime, "image/") {
		return nil, "", false
	}
	c.Images.putCached(ref, data, mime)
	return data, mime, true
}

func (c *MAClient) imageDataURI(ctx context.Context, ref string, maxBytes int) string {
	if ref == "" {
		return ""
	}
	data, mime, ok := c.fetchImage(ctx, ref)
	if !ok || len(data) > maxBytes {
		return ""
	}
	return fmt.Sprintf("data:%s;base64,%s", mime, base64.StdEncoding.EncodeToString(data))
}

func (c *MAClient) openAudioStream(ctx context.Context, provider, itemID, rangeHeader string) (*http.Response, string, error) {
	streamURL, err := c.trackPreviewURL(ctx, provider, itemID)
	if err != nil {
		return nil, "", err
	}
	base, tok := getCredentials()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, streamURL, nil)
	if err != nil {
		return nil, "", maErrf("stream_error", fmt.Sprintf("Failed to stream audio: %v", err), "")
	}
	if tok != "" && sameHost(streamURL, base) {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	if rangeHeader != "" {
		req.Header.Set("Range", rangeHeader)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, "", maErrf("stream_error", fmt.Sprintf("Failed to stream audio: %v", err), "")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		return nil, "", maErrf("stream_error", fmt.Sprintf("Failed to stream audio: HTTP %d", resp.StatusCode), "")
	}
	ctype := resp.Header.Get("Content-Type")
	if ctype == "" {
		ctype = "audio/mpeg"
	}
	return resp, ctype, nil
}
