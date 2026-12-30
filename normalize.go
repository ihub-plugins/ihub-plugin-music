package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

func itoa(n int) string { return strconv.Itoa(n) }

func bestProviderAndID(raw map[string]any) (string, string) {
	itemID := asString(raw["item_id"])
	provider := asString(raw["provider"])
	if provider != "" && itemID != "" {
		return provider, itemID
	}
	if mappings, ok := raw["provider_mappings"].([]any); ok && len(mappings) > 0 {
		if first, ok := mappings[0].(map[string]any); ok {
			prov := asString(first["provider_instance"])
			if prov == "" {
				prov = asString(first["provider_domain"])
			}
			if prov == "" {
				prov = "library"
			}
			iid := asString(first["item_id"])
			if iid == "" {
				iid = itemID
			}
			return prov, iid
		}
	}
	if provider == "" {
		provider = "library"
	}
	return provider, itemID
}

func extractArtists(raw map[string]any) string {
	if artists, ok := raw["artists"].([]any); ok && len(artists) > 0 {
		var names []string
		for _, a := range artists {
			switch v := a.(type) {
			case map[string]any:
				if n := asString(v["name"]); n != "" {
					names = append(names, n)
				}
			case string:
				if s := strings.TrimSpace(v); s != "" {
					names = append(names, s)
				}
			}
		}
		if len(names) > 0 {
			return strings.Join(names, ", ")
		}
	}
	for _, k := range []string{"artist", "artist_str", "owner"} {
		switch v := raw[k].(type) {
		case string:
			if s := strings.TrimSpace(v); s != "" {
				return s
			}
		case map[string]any:
			if n := asString(v["name"]); n != "" {
				return n
			}
		}
	}
	return ""
}

func extractAlbum(raw map[string]any) string {
	switch alb := raw["album"].(type) {
	case map[string]any:
		if n := asString(alb["name"]); n != "" {
			return n
		}
	case string:
		if s := strings.TrimSpace(alb); s != "" {
			return s
		}
	}
	return ""
}

func normalizeMediaItem(raw map[string]any, serverURL string, images *ImageRegistry, defaultType string) map[string]any {
	if defaultType == "" {
		defaultType = "track"
	}
	mediaType := strings.ToLower(asString(raw["media_type"]))
	if mediaType == "" {
		mediaType = defaultType
	}
	provider, itemID := bestProviderAndID(raw)
	uri := asString(raw["uri"])
	if uri == "" && itemID != "" {
		uri = fmt.Sprintf("%s://%s/%s", provider, mediaType, itemID)
	}
	imgUpstream := extractImageURL(raw, serverURL, 160)
	imgKey, imageURL := "", ""
	if strings.HasPrefix(imgUpstream, "data:") {
		imageURL = imgUpstream
	} else if imgUpstream != "" {
		imgKey = images.Register(imgUpstream)
		if imgKey != "" {
			imageURL = "/api/music/image?ref=" + imgKey
		}
	}
	name := asString(raw["name"])
	if name == "" {
		name = asString(raw["title"])
	}
	if name == "" {
		name = "Untitled"
	}
	duration := 0
	if f, ok := toFloat(raw["duration"]); ok {
		duration = maxInt(0, int(f))
	}
	owner := ""
	if raw["owner"] != nil {
		owner = asString(raw["owner"])
	}
	streamProvider, streamItemID := provider, itemID
	if mappings, ok := raw["provider_mappings"].([]any); ok && len(mappings) > 0 {
		var avail []map[string]any
		for _, m := range mappings {
			if mm, ok := m.(map[string]any); ok {
				if v, exists := mm["available"]; !exists || asBool(v) {
					avail = append(avail, mm)
				}
			}
		}
		var chosen map[string]any
		if len(avail) > 0 {
			chosen = avail[0]
		} else if mm, ok := mappings[0].(map[string]any); ok {
			chosen = mm
		}
		if chosen != nil && asString(chosen["item_id"]) != "" {
			sp := asString(chosen["provider_instance"])
			if sp == "" {
				sp = asString(chosen["provider_domain"])
			}
			if sp == "" {
				sp = provider
			}
			streamProvider = sp
			streamItemID = asString(chosen["item_id"])
		}
	}
	return map[string]any{
		"item_id":          itemID,
		"provider":         provider,
		"stream_provider":  streamProvider,
		"stream_item_id":   streamItemID,
		"uri":              uri,
		"media_type":       mediaType,
		"name":             name,
		"artist":           extractArtists(raw),
		"album":            extractAlbum(raw),
		"duration":         duration,
		"favorite":         asBool(raw["favorite"]),
		"is_editable":      asBool(raw["is_editable"]),
		"owner":            owner,
		"image_ref":        imgKey,
		"image_url":        imageURL,
		"thumb_url":        extractHTTPSThumbURL(raw),
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func roundFloat(v float64, decimals int) float64 {
	p := math.Pow10(decimals)
	return math.Round(v*p) / p
}

func normalizePlayer(player map[string]any, queue map[string]any, serverURL string, images *ImageRegistry) map[string]any {
	pid := asString(player["player_id"])
	name := asString(player["display_name"])
	if name == "" {
		name = asString(player["name"])
	}
	if name == "" {
		name = pid
	}
	available := true
	if v, ok := player["available"]; ok {
		available = asBool(v)
	}
	enabled := true
	if v, ok := player["enabled"]; ok {
		enabled = asBool(v)
	}
	rawState := "idle"
	if queue != nil {
		rawState = asString(queue["state"])
	}
	if rawState == "" {
		rawState = asString(player["state"])
	}
	if rawState == "" {
		rawState = "idle"
	}
	rawState = strings.ToLower(rawState)
	switch rawState {
	case "playing", "paused", "idle", "buffering":
	default:
		rawState = "idle"
	}
	volume := 50
	if v := player["volume_level"]; v != nil {
		if f, ok := toFloat(v); ok {
			volume = clamp(int(math.Round(f)), 0, 100)
		}
	} else if gv, ok := toFloat(player["group_volume"]); ok {
		volume = clamp(int(math.Round(gv)), 0, 100)
	}

	elapsed, elapsedUpdated := 0.0, 0.0
	if queue != nil && queue["elapsed_time"] != nil {
		if f, ok := toFloat(queue["elapsed_time"]); ok {
			elapsed = math.Max(0, f)
		}
		if f, ok := toFloat(queue["elapsed_time_last_updated"]); ok {
			elapsedUpdated = f
		}
	} else if player["elapsed_time"] != nil {
		if f, ok := toFloat(player["elapsed_time"]); ok {
			elapsed = math.Max(0, f)
		}
		if f, ok := toFloat(player["elapsed_time_last_updated"]); ok {
			elapsedUpdated = f
		}
	}
	if rawState == "playing" && elapsedUpdated > 0 {
		drift := math.Max(0, float64(time.Now().UnixMilli())/1000.0-elapsedUpdated)
		if drift < 3600 {
			elapsed += drift
		}
	}

	var nowPlaying map[string]any
	qItem, _ := queue["current_item"].(map[string]any)
	if qItem != nil {
		media := qItem
		if m, ok := qItem["media_item"].(map[string]any); ok {
			media = m
		}
		norm := normalizeMediaItem(media, serverURL, images, "track")
		if asString(norm["image_url"]) == "" {
			if altImg := extractImageURL(qItem, serverURL, 160); altImg != "" {
				if strings.HasPrefix(altImg, "data:") {
					norm["image_ref"] = ""
					norm["image_url"] = altImg
				} else {
					key := images.Register(altImg)
					norm["image_ref"] = key
					norm["image_url"] = "/api/music/image?ref=" + key
				}
			}
		}
		if asString(norm["thumb_url"]) == "" {
			norm["thumb_url"] = extractHTTPSThumbURL(qItem)
		}
		if f, ok := toFloat(qItem["duration"]); ok && f > 0 && asIntVal(norm["duration"]) == 0 {
			norm["duration"] = maxInt(0, int(f))
		}
		if qn := asString(qItem["name"]); qn != "" && norm["name"] == "Untitled" {
			norm["name"] = qn
		}
		nowPlaying = norm
	} else if cm, ok := player["current_media"].(map[string]any); ok {
		imgUpstream := extractImageURL(cm, serverURL, 256)
		imgKey, imgURL := "", ""
		if strings.HasPrefix(imgUpstream, "data:") {
			imgURL = imgUpstream
		} else if imgUpstream != "" {
			imgKey = images.Register(imgUpstream)
			imgURL = "/api/music/image?ref=" + imgKey
		}
		dur := 0
		if f, ok := toFloat(cm["duration"]); ok {
			dur = int(f)
		}
		cmName := asString(cm["title"])
		if cmName == "" {
			cmName = asString(cm["name"])
		}
		mt := asString(cm["media_type"])
		if mt == "" {
			mt = "track"
		}
		nowPlaying = map[string]any{
			"item_id":          "",
			"provider":         asString(player["provider"]),
			"stream_provider":  "",
			"stream_item_id":   "",
			"uri":              asString(cm["uri"]),
			"media_type":       mt,
			"name":             cmName,
			"artist":           asString(cm["artist"]),
			"album":            asString(cm["album"]),
			"duration":         dur,
			"favorite":         false,
			"is_editable":      false,
			"owner":            "",
			"image_ref":        imgKey,
			"image_url":        imgURL,
			"thumb_url":        extractHTTPSThumbURL(cm),
		}
		if cmName == "" {
			nowPlaying = nil
		}
	}
	duration := 0
	if nowPlaying != nil {
		duration = asIntVal(nowPlaying["duration"])
		if duration > 0 && elapsed > float64(duration) {
			elapsed = float64(duration)
		}
	}
	var currentIndex any
	shuffle := false
	repeatMode := "off"
	queueItemsCount := 0
	if queue != nil {
		if ci, ok := queue["current_index"]; ok {
			currentIndex = ci
		}
		shuffle = asBool(queue["shuffle_enabled"])
		if rm := asString(queue["repeat_mode"]); rm != "" {
			repeatMode = strings.ToLower(rm)
		}
		if f, ok := toFloat(queue["items"]); ok {
			queueItemsCount = int(f)
		}
	}
	return map[string]any{
		"player_id":         pid,
		"name":              name,
		"kind":              "remote",
		"provider":          asString(player["provider"]),
		"available":         available,
		"enabled":           enabled,
		"state":             rawState,
		"volume":            volume,
		"muted":             asBool(player["volume_muted"]),
		"shuffle":           shuffle,
		"repeat":            repeatMode,
		"elapsed":           roundFloat(elapsed, 1),
		"duration":          duration,
		"current_index":     currentIndex,
		"queue_items_count": queueItemsCount,
		"current_track":     nowPlaying,
	}
}

func asIntVal(v any) int {
	f, _ := toFloat(v)
	return int(f)
}
