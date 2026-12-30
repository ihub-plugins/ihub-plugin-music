package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	kit "ihub-plugin-music/kit"
)

const (
	defaultServerURL = "http://192.168.128.115:8095"
	envURLKey        = "IHUB_MUSIC_URL"
	envTokenKey      = "IHUB_MUSIC_TOKEN"
	localPlayerID    = "local:mac"
	sendspinName     = "ihub (Mac)"
)

var validServerURLRe = regexp.MustCompile(`(?i)^https?://[^\s/$.?#].[^\s]*$`)

type MAError struct {
	Message string
	Hint    string
	Code    string
}

func (e *MAError) Error() string { return e.Message }

func maErrf(code, msg, hint string) *MAError {
	return &MAError{Message: msg, Hint: hint, Code: code}
}

func normalizeServerURL(raw string) string {
	u := strings.TrimRight(strings.TrimSpace(raw), "/")
	if u == "" {
		return ""
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		u = "http://" + u
	}
	if !validServerURLRe.MatchString(u) {
		return ""
	}
	return u
}

func readDotEnv(path string) map[string]string {
	out := map[string]string{}
	data, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || !strings.Contains(line, "=") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		k, v := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
		if len(v) >= 2 && v[0] == v[len(v)-1] && (v[0] == '\'' || v[0] == '"') {
			v = v[1 : len(v)-1]
		}
		if k != "" {
			out[k] = v
		}
	}
	return out
}

func formatEnvValue(val string) string {
	if strings.ContainsAny(val, " #'\" \n\r\t") {
		esc := strings.ReplaceAll(val, `\`, `\\`)
		esc = strings.ReplaceAll(esc, `"`, `\"`)
		return `"` + esc + `"`
	}
	return val
}

func updateDotEnv(path string, updates map[string]*string) error {
	var lines []string
	if data, err := os.ReadFile(path); err == nil {
		text := strings.TrimSuffix(string(data), "\n")
		if text != "" {
			lines = strings.Split(text, "\n")
		}
	}
	remaining := make(map[string]*string, len(updates))
	for k, v := range updates {
		remaining[k] = v
	}
	newLines := make([]string, 0, len(lines)+len(updates))
	for _, raw := range lines {
		stripped := strings.TrimSpace(raw)
		if stripped != "" && !strings.HasPrefix(stripped, "#") && strings.Contains(stripped, "=") {
			k := strings.TrimSpace(strings.SplitN(stripped, "=", 2)[0])
			if val, ok := remaining[k]; ok {
				delete(remaining, k)
				if val != nil && *val != "" {
					newLines = append(newLines, k+"="+formatEnvValue(*val))
				}
				continue
			}
		}
		newLines = append(newLines, raw)
	}
	for k, val := range remaining {
		if val != nil && *val != "" {
			newLines = append(newLines, k+"="+formatEnvValue(*val))
		}
	}
	content := ""
	if len(newLines) > 0 {
		content = strings.Join(newLines, "\n") + "\n"
	}
	return kit.WriteFileAtomic(path, []byte(content), 0o600)
}

type PluginConfig struct {
	ServerURL          string `json:"server_url"`
	DefaultPlayer      string `json:"default_player"`
	LocalAudioEnabled  bool   `json:"local_audio_enabled"`
	SearchLimit        int    `json:"search_limit"`
	WallPlaylistLimit  int    `json:"wall_playlist_limit"`
}

func readPluginConfig() PluginConfig {
	cfg := PluginConfig{
		ServerURL:         defaultServerURL,
		DefaultPlayer:     localPlayerID,
		LocalAudioEnabled: true,
		SearchLimit:       20,
		WallPlaylistLimit: 12,
	}
	data, err := os.ReadFile(filepath.Join(kit.ConfigRoot(), "settings.json"))
	if err != nil {
		return cfg
	}
	var root map[string]any
	if json.Unmarshal(data, &root) != nil {
		return cfg
	}
	plugins, _ := root["plugins"].(map[string]any)
	sec, _ := plugins["music"].(map[string]any)
	if sec == nil {
		return cfg
	}
	if v, ok := sec["server_url"].(string); ok && strings.TrimSpace(v) != "" {
		if norm := normalizeServerURL(v); norm != "" {
			cfg.ServerURL = norm
		}
	}
	if v, ok := sec["default_player"].(string); ok && strings.TrimSpace(v) != "" {
		cfg.DefaultPlayer = strings.TrimSpace(v)
	}
	if v, ok := sec["local_audio_enabled"]; ok && v != nil {
		if b, ok := v.(bool); ok {
			cfg.LocalAudioEnabled = b
		}
	}
	if v, ok := toInt(sec["search_limit"]); ok {
		cfg.SearchLimit = clamp(v, 5, 50)
	}
	if v, ok := toInt(sec["wall_playlist_limit"]); ok {
		cfg.WallPlaylistLimit = clamp(v, 4, 30)
	}
	return cfg
}

func getCredentials() (string, string) {
	cfg := readPluginConfig()
	envData := readDotEnv(filepath.Join(kit.ConfigRoot(), ".env"))
	rawURL := strings.TrimSpace(os.Getenv(envURLKey))
	if rawURL == "" {
		rawURL = strings.TrimSpace(envData[envURLKey])
	}
	if rawURL == "" {
		rawURL = cfg.ServerURL
	}
	u := normalizeServerURL(rawURL)
	if u == "" {
		u = defaultServerURL
	}
	tok := strings.TrimSpace(os.Getenv(envTokenKey))
	if tok == "" {
		tok = strings.TrimSpace(envData[envTokenKey])
	}
	return u, tok
}

func saveCredentials(serverURL *string, token *string) (map[string]any, error) {
	updates := map[string]*string{}
	if serverURL != nil {
		norm := normalizeServerURL(*serverURL)
		if norm == "" {
			return nil, maErrf("bad_url", "Invalid Music Assistant server URL", "")
		}
		updates[envURLKey] = &norm
	}
	if token != nil {
		cleaned := strings.TrimSpace(*token)
		if cleaned != "" {
			updates[envTokenKey] = &cleaned
		} else {
			updates[envTokenKey] = nil
		}
	}
	if len(updates) > 0 {
		if err := updateDotEnv(filepath.Join(kit.ConfigRoot(), ".env"), updates); err != nil {
			return nil, maErrf("io_error", err.Error(), "")
		}
	}
	u, tok := getCredentials()
	return map[string]any{
		"server_url": u,
		"token_set":  tok != "",
		"configured": u != "" && tok != "",
	}, nil
}

type stateStore struct {
	mu   sync.Mutex
	path func() string
}

func (s *stateStore) filePath() string {
	if s.path != nil {
		return s.path()
	}
	dir := musicDataDir()
	return filepath.Join(dir, "state.json")
}

func musicDataDir() string {
	d := filepath.Join(kit.ConfigRoot(), "data", "music")
	_ = os.MkdirAll(d, 0o755)
	return d
}

func (s *stateStore) read() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return readJSONMap(s.filePath())
}

func readJSONMap(path string) map[string]any {
	out := map[string]any{}
	data, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	if json.Unmarshal(data, &out) != nil || out == nil {
		return map[string]any{}
	}
	return out
}

func (s *stateStore) update(patch map[string]any) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := readJSONMap(s.filePath())
	for k, v := range patch {
		cur[k] = v
	}
	data, _ := json.MarshalIndent(cur, "", "  ")
	data = append(data, '\n')
	_ = kit.WriteFileAtomic(s.filePath(), data, 0o644)
	return cur
}

func findFFplay() string {
	if p, err := exec.LookPath("ffplay"); err == nil {
		return p
	}
	for _, c := range []string{"/opt/homebrew/bin/ffplay", "/usr/local/bin/ffplay", "/usr/bin/ffplay"} {
		if st, err := os.Stat(c); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return c
		}
	}
	return ""
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func toInt(v any) (int, bool) {
	f, ok := toFloat(v)
	if !ok {
		return 0, false
	}
	return int(f), true
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64(); return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f, err == nil
	}
	return 0, false
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

func asBool(v any) bool {
	switch b := v.(type) {
	case bool:
		return b
	case string:
		return b == "true" || b == "1" || b == "yes"
	case float64:
		return b != 0
	}
	return false
}

func hostTheme() string {
	root := kit.ConfigRoot()
	if data, err := os.ReadFile(filepath.Join(root, "wall.yaml")); err == nil {
		re := regexp.MustCompile(`(?mi)^\s*theme\s*:\s*['"]?(light|dark)['"]?\s*$`)
		if m := re.FindSubmatch(data); m != nil {
			return strings.ToLower(string(m[1]))
		}
	}
	if data, err := os.ReadFile(filepath.Join(root, "settings.json")); err == nil {
		obj := map[string]any{}
		if json.Unmarshal(data, &obj) == nil {
			for _, k := range []string{"theme", "ui_theme", "color_scheme"} {
				v := strings.ToLower(asString(obj[k]))
				if v == "light" || v == "dark" {
					return v
				}
			}
		}
	}
	return ""
}
