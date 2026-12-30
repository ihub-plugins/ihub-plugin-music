package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strings"
	"sync"
	"time"
)

type imageEntry struct {
	data  []byte
	mime  string
	ts    time.Time
}

type ImageRegistry struct {
	mu       sync.Mutex
	refs     map[string]string
	order    []string
	bytes    map[string]imageEntry
	bytesOrd []string
}

func NewImageRegistry() *ImageRegistry {
	return &ImageRegistry{
		refs:  make(map[string]string),
		bytes: make(map[string]imageEntry),
	}
}

func touchOrder(order []string, key string) []string {
	out := order[:0]
	for _, k := range order {
		if k != key {
			out = append(out, k)
		}
	}
	return append(out, key)
}

func (r *ImageRegistry) Register(u string) string {
	if u == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(u))
	key := hex.EncodeToString(sum[:])[:16]
	r.mu.Lock()
	defer r.mu.Unlock()
	r.refs[key] = u
	r.order = touchOrder(r.order, key)
	for len(r.order) > 800 {
		oldest := r.order[0]
		r.order = r.order[1:]
		delete(r.refs, oldest)
	}
	return key
}

func (r *ImageRegistry) Resolve(key string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	u := r.refs[key]
	if u != "" {
		r.order = touchOrder(r.order, key)
	}
	return u
}

func (r *ImageRegistry) getCached(key string) ([]byte, string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.bytes[key]
	if !ok {
		return nil, "", false
	}
	if time.Since(e.ts) > 30*time.Minute {
		delete(r.bytes, key)
		r.bytesOrd = touchOrder(r.bytesOrd, key)[:len(r.bytesOrd)]
		return nil, "", false
	}
	r.bytesOrd = touchOrder(r.bytesOrd, key)
	return e.data, e.mime, true
}

func (r *ImageRegistry) putCached(key string, data []byte, mime string) {
	if len(data) > 512*1024 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.bytes[key] = imageEntry{data: data, mime: mime, ts: time.Now()}
	r.bytesOrd = touchOrder(r.bytesOrd, key)
	for len(r.bytesOrd) > 120 {
		oldest := r.bytesOrd[0]
		r.bytesOrd = r.bytesOrd[1:]
		delete(r.bytes, oldest)
	}
}

func percentQuote(s string) string {
	var b strings.Builder
	const hexDigits = "0123456789ABCDEF"
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '.' || c == '-' || c == '~' {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(hexDigits[c>>4])
			b.WriteByte(hexDigits[c&0xF])
		}
	}
	return b.String()
}

func resolveImageCandidate(cand any, serverURL string, size int) string {
	base := strings.TrimRight(serverURL, "/")
	switch c := cand.(type) {
	case string:
		raw := strings.TrimSpace(c)
		if raw == "" {
			return ""
		}
		if strings.HasPrefix(raw, "data:image/") || strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
			return raw
		}
		if strings.HasPrefix(raw, "/") {
			return base + raw
		}
	case map[string]any:
		proxyID := strings.TrimSpace(asString(c["proxy_id"]))
		if proxyID != "" && base != "" {
			return base + "/imageproxy/" + percentQuote(proxyID) + "?size=" + itoa(size)
		}
		p := strings.TrimSpace(asString(c["path"]))
		if p == "" {
			return ""
		}
		if strings.HasPrefix(p, "data:image/") {
			return p
		}
		provider := strings.TrimSpace(asString(c["provider"]))
		if provider == "" {
			provider = "builtin"
		}
		if asBool(c["remotely_accessible"]) && (strings.HasPrefix(p, "http://") || strings.HasPrefix(p, "https://")) {
			return p
		}
		if strings.HasPrefix(p, "/imageproxy") {
			return base + p
		}
		qs := url.Values{}
		qs.Set("path", p)
		qs.Set("provider", provider)
		qs.Set("size", itoa(size))
		return base + "/imageproxy?" + qs.Encode()
	}
	return ""
}

func extractImageURL(item map[string]any, serverURL string, size int) string {
	if item == nil {
		return ""
	}
	var candidates []any
	if sd, ok := item["streamdetails"].(map[string]any); ok {
		if sm, ok := sd["stream_metadata"].(map[string]any); ok && sm["image_url"] != nil {
			candidates = append(candidates, asString(sm["image_url"]))
		}
	}
	if v := item["image_url"]; v != nil && asString(v) != "" {
		candidates = append(candidates, asString(v))
	}
	if v := item["image"]; v != nil {
		candidates = append(candidates, v)
	}
	if meta, ok := item["metadata"].(map[string]any); ok {
		if imgs, ok := meta["images"].([]any); ok {
			for _, im := range imgs {
				if m, ok := im.(map[string]any); ok && m["type"] == "thumb" {
					candidates = append(candidates, m)
				}
			}
			for _, im := range imgs {
				if m, ok := im.(map[string]any); ok && m["type"] != "thumb" {
					candidates = append(candidates, m)
				}
			}
		}
	}
	for _, nk := range []string{"media_item", "album"} {
		if nested, ok := item[nk].(map[string]any); ok {
			if u := extractImageURL(nested, serverURL, size); u != "" {
				return u
			}
		}
	}
	for _, cand := range candidates {
		if u := resolveImageCandidate(cand, serverURL, size); u != "" {
			return u
		}
	}
	return ""
}

func extractHTTPSThumbURL(item map[string]any) string {
	if item == nil {
		return ""
	}
	var candidates []any
	if v := item["image_url"]; v != nil && asString(v) != "" {
		candidates = append(candidates, asString(v))
	}
	if v := item["image"]; v != nil {
		candidates = append(candidates, v)
	}
	if meta, ok := item["metadata"].(map[string]any); ok {
		if imgs, ok := meta["images"].([]any); ok {
			for _, im := range imgs {
				if m, ok := im.(map[string]any); ok && m["type"] == "thumb" {
					candidates = append(candidates, m)
				}
			}
			for _, im := range imgs {
				if m, ok := im.(map[string]any); ok && m["type"] != "thumb" {
					candidates = append(candidates, m)
				}
			}
		}
	}
	for _, nk := range []string{"media_item", "album"} {
		if nested, ok := item[nk].(map[string]any); ok {
			if u := extractHTTPSThumbURL(nested); u != "" {
				return u
			}
		}
	}
	for _, cand := range candidates {
		raw := ""
		switch c := cand.(type) {
		case string:
			raw = strings.TrimSpace(c)
		case map[string]any:
			remotely := true
			if v, ok := c["remotely_accessible"]; ok {
				remotely = asBool(v)
			}
			if remotely {
				raw = strings.TrimSpace(asString(c["path"]))
			}
		}
		if strings.HasPrefix(raw, "https://") {
			if strings.Contains(raw, "music.126.net/") && !strings.Contains(raw, "?") {
				return raw + "?param=140y140"
			}
			return raw
		}
	}
	return ""
}
