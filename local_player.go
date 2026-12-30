package main

import (
	"context"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"syscall"
	"time"
)

type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
	max int
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = append([]byte(nil), t.buf[len(t.buf)-t.max:]...)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}

type lpProc struct {
	cmd  *exec.Cmd
	done chan struct{}
	err  error
	errb *tailBuffer
}

type LocalMacPlayer struct {
	mu          sync.Mutex
	client      *MAClient
	state       *stateStore
	queue       []map[string]any
	index       int
	stateStr    string
	volume      int
	muted       bool
	shuffle     bool
	repeat      string
	elapsedBase float64
	startedMono time.Time
	proc        *lpProc
	gen         int
	lastError   string
	ffplayBin   string // optional override (tests)
}

func NewLocalMacPlayer(client *MAClient, state *stateStore) *LocalMacPlayer {
	saved := state.read()
	vol := 75
	if f, ok := toFloat(saved["local_volume"]); ok {
		vol = clamp(int(f), 0, 100)
	}
	repeat := asString(saved["local_repeat"])
	if repeat != "off" && repeat != "all" && repeat != "one" {
		repeat = "off"
	}
	return &LocalMacPlayer{
		client:   client,
		state:    state,
		queue:    []map[string]any{},
		index:    -1,
		stateStr: "idle",
		volume:   vol,
		muted:    asBool(saved["local_muted"]),
		shuffle:  asBool(saved["local_shuffle"]),
		repeat:   repeat,
	}
}

func (p *LocalMacPlayer) ffplayPath() string {
	if p.ffplayBin != "" {
		return p.ffplayBin
	}
	if env := os.Getenv("IHUB_MUSIC_FFPLAY_BIN"); env != "" {
		return env
	}
	return findFFplay()
}

func (p *LocalMacPlayer) available() bool {
	return p.ffplayPath() != ""
}

func (p *LocalMacPlayer) currentTrackLocked() map[string]any {
	if p.index >= 0 && p.index < len(p.queue) {
		return p.queue[p.index]
	}
	return nil
}

func (p *LocalMacPlayer) elapsedLocked() float64 {
	el := p.elapsedBase
	if p.stateStr == "playing" && !p.startedMono.IsZero() {
		el += time.Since(p.startedMono).Seconds()
	}
	if cur := p.currentTrackLocked(); cur != nil {
		if d := asIntVal(cur["duration"]); d > 0 && el > float64(d) {
			el = float64(d)
		}
	}
	if el < 0 {
		el = 0
	}
	return roundFloat(el, 1)
}

func procAlive(pr *lpProc) bool {
	if pr == nil {
		return false
	}
	select {
	case <-pr.done:
		return false
	default:
		return true
	}
}

func (p *LocalMacPlayer) killProcLocked() {
	pr := p.proc
	p.proc = nil
	if pr == nil {
		return
	}
	if procAlive(pr) {
		_ = pr.cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-pr.done:
		case <-time.After(time.Second):
			_ = pr.cmd.Process.Kill()
			select {
			case <-pr.done:
			case <-time.After(time.Second):
			}
		}
	}
}

func (p *LocalMacPlayer) snapshot() map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.snapshotUnsafe()
}

func (p *LocalMacPlayer) busy() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stateStr == "playing" && procAlive(p.proc)
}

func (p *LocalMacPlayer) queueItems(limit, offset int) []map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	if offset < 0 {
		offset = 0
	}
	if offset > len(p.queue) {
		offset = len(p.queue)
	}
	end := offset + limit
	if end > len(p.queue) || limit < 0 {
		end = len(p.queue)
	}
	out := []map[string]any{}
	for i := offset; i < end; i++ {
		cp := make(map[string]any, len(p.queue[i])+2)
		for k, v := range p.queue[i] {
			cp[k] = v
		}
		cp["index"] = i
		cp["queue_item_id"] = fmt.Sprintf("local-%d", i)
		out = append(out, cp)
	}
	return out
}

func (p *LocalMacPlayer) bumpGenLocked() int {
	p.gen++
	p.killProcLocked()
	p.stateStr = "buffering"
	return p.gen
}

func (p *LocalMacPlayer) PlayTracks(tracks []map[string]any, option string, startIndex int, shuffle *bool) (map[string]any, error) {
	if len(tracks) == 0 {
		return nil, maErrf("empty_tracks", "No playable tracks found", "")
	}
	if !p.available() {
		return nil, maErrf("no_ffplay", "Local playback requires ffplay (ffmpeg)",
			"Install ffmpeg via Homebrew (`brew install ffmpeg`) or choose a Music Assistant speaker.")
	}
	clean := make([]map[string]any, 0, len(tracks))
	for _, tr := range tracks {
		cp := make(map[string]any, len(tr))
		for k, v := range tr {
			cp[k] = v
		}
		clean = append(clean, cp)
	}
	opt := option
	if opt == "" {
		opt = "play"
	}
	opt = lowerASCII(opt)

	p.mu.Lock()
	if shuffle != nil {
		p.shuffle = *shuffle
		p.state.update(map[string]any{"local_shuffle": p.shuffle})
	}
	switch opt {
	case "next":
		insertAt := p.index + 1
		if p.index < 0 || insertAt > len(p.queue) {
			insertAt = len(p.queue)
		}
		p.queue = append(p.queue[:insertAt], append(append([]map[string]any{}, clean...), p.queue[insertAt:]...)...)
		snap := p.snapshotUnsafe()
		p.mu.Unlock()
		return snap, nil
	case "add":
		p.queue = append(p.queue, clean...)
		snap := p.snapshotUnsafe()
		p.mu.Unlock()
		return snap, nil
	}
	if p.shuffle && len(clean) > 1 && startIndex == 0 {
		rand.Shuffle(len(clean), func(i, j int) { clean[i], clean[j] = clean[j], clean[i] })
	}
	p.queue = clean
	p.index = clamp(startIndex, 0, len(p.queue)-1)
	p.elapsedBase = 0
	p.lastError = ""
	gen := p.bumpGenLocked()
	track := p.queue[p.index]
	p.mu.Unlock()

	if err := p.startTrack(track, 0, gen); err != nil {
		return nil, err
	}
	return p.snapshot(), nil
}

func (p *LocalMacPlayer) snapshotUnsafe() map[string]any {
	cur := p.currentTrackLocked()
	dur := 0
	var ci any
	var curCopy any
	if cur != nil {
		dur = asIntVal(cur["duration"])
		ci = p.index
		cp := make(map[string]any, len(cur))
		for k, v := range cur {
			cp[k] = v
		}
		curCopy = cp
	}
	return map[string]any{
		"player_id":         localPlayerID,
		"name":              "Local (Mac)",
		"kind":              "local",
		"provider":          "local_ffplay",
		"available":         p.available(),
		"enabled":           true,
		"state":             p.stateStr,
		"volume":            p.volume,
		"muted":             p.muted,
		"shuffle":           p.shuffle,
		"repeat":            p.repeat,
		"elapsed":           p.elapsedLocked(),
		"duration":          dur,
		"current_index":     ci,
		"queue_items_count": len(p.queue),
		"current_track":     curCopy,
		"last_error":        p.lastError,
	}
}

func (p *LocalMacPlayer) snapshotLocked() map[string]any { return p.snapshotUnsafe() }

func (p *LocalMacPlayer) PlayIndex(index int) (map[string]any, error) {
	p.mu.Lock()
	if index < 0 || index >= len(p.queue) {
		p.mu.Unlock()
		return nil, maErrf("bad_index", "Queue index out of range", "")
	}
	p.index = index
	p.elapsedBase = 0
	p.lastError = ""
	gen := p.bumpGenLocked()
	track := p.queue[p.index]
	p.mu.Unlock()
	if err := p.startTrack(track, 0, gen); err != nil {
		return nil, err
	}
	return p.snapshot(), nil
}

func (p *LocalMacPlayer) Pause() map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stateStr != "playing" {
		return p.snapshotLocked()
	}
	p.elapsedBase = p.elapsedLocked()
	p.startedMono = time.Time{}
	p.gen++
	p.killProcLocked()
	p.stateStr = "paused"
	return p.snapshotLocked()
}

func (p *LocalMacPlayer) Resume() (map[string]any, error) {
	p.mu.Lock()
	cur := p.currentTrackLocked()
	if cur == nil {
		if len(p.queue) > 0 {
			p.index = 0
			cur = p.queue[0]
			p.elapsedBase = 0
		} else {
			defer p.mu.Unlock()
			return p.snapshotLocked(), nil
		}
	}
	if p.stateStr == "playing" {
		defer p.mu.Unlock()
		return p.snapshotLocked(), nil
	}
	pos := p.elapsedBase
	gen := p.bumpGenLocked()
	p.mu.Unlock()
	if err := p.startTrack(cur, pos, gen); err != nil {
		return nil, err
	}
	return p.snapshot(), nil
}

func (p *LocalMacPlayer) PlayPause() (map[string]any, error) {
	p.mu.Lock()
	playing := p.stateStr == "playing"
	p.mu.Unlock()
	if playing {
		return p.Pause(), nil
	}
	return p.Resume()
}

func (p *LocalMacPlayer) Stop() map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.gen++
	p.killProcLocked()
	p.elapsedBase = 0
	p.startedMono = time.Time{}
	p.stateStr = "idle"
	return p.snapshotLocked()
}

func (p *LocalMacPlayer) Shutdown() {
	p.Stop()
}

func (p *LocalMacPlayer) ClearQueue() map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.gen++
	p.killProcLocked()
	p.queue = []map[string]any{}
	p.index = -1
	p.elapsedBase = 0
	p.startedMono = time.Time{}
	p.stateStr = "idle"
	p.lastError = ""
	return p.snapshotLocked()
}

func (p *LocalMacPlayer) pickNextIndexLocked(manual bool) (int, bool) {
	n := len(p.queue)
	if n == 0 {
		return 0, false
	}
	if !manual && p.repeat == "one" && p.index >= 0 && p.index < n {
		return p.index, true
	}
	if p.shuffle && n > 1 {
		choices := make([]int, 0, n-1)
		for i := 0; i < n; i++ {
			if i != p.index {
				choices = append(choices, i)
			}
		}
		return choices[rand.IntN(len(choices))], true
	}
	if p.index+1 < n {
		return p.index + 1, true
	}
	if p.repeat == "all" {
		return 0, true
	}
	return 0, false
}

func (p *LocalMacPlayer) NextTrack() (map[string]any, error) {
	return p.stepTrack(true)
}

func (p *LocalMacPlayer) stepTrack(manual bool) (map[string]any, error) {
	p.mu.Lock()
	if len(p.queue) == 0 {
		defer p.mu.Unlock()
		return p.snapshotLocked(), nil
	}
	nextIdx, ok := p.pickNextIndexLocked(manual)
	if !ok {
		p.gen++
		p.killProcLocked()
		p.stateStr = "idle"
		p.elapsedBase = 0
		defer p.mu.Unlock()
		return p.snapshotLocked(), nil
	}
	p.index = nextIdx
	p.elapsedBase = 0
	p.lastError = ""
	gen := p.bumpGenLocked()
	track := p.queue[p.index]
	p.mu.Unlock()
	if err := p.startTrack(track, 0, gen); err != nil {
		return nil, err
	}
	return p.snapshot(), nil
}

func (p *LocalMacPlayer) PreviousTrack() (map[string]any, error) {
	p.mu.Lock()
	if len(p.queue) == 0 {
		defer p.mu.Unlock()
		return p.snapshotLocked(), nil
	}
	prevIdx := 0
	if p.elapsedLocked() > 4.0 && p.index >= 0 && p.index < len(p.queue) {
		prevIdx = p.index
	} else if p.index > 0 {
		prevIdx = p.index - 1
	} else if p.repeat == "all" {
		prevIdx = len(p.queue) - 1
	}
	p.index = prevIdx
	p.elapsedBase = 0
	p.lastError = ""
	gen := p.bumpGenLocked()
	track := p.queue[p.index]
	p.mu.Unlock()
	if err := p.startTrack(track, 0, gen); err != nil {
		return nil, err
	}
	return p.snapshot(), nil
}

func (p *LocalMacPlayer) Seek(position float64) (map[string]any, error) {
	if position < 0 {
		position = 0
	}
	p.mu.Lock()
	cur := p.currentTrackLocked()
	if cur == nil {
		defer p.mu.Unlock()
		return p.snapshotLocked(), nil
	}
	if d := asIntVal(cur["duration"]); d > 0 {
		maxPos := float64(d) - 1.0
		if maxPos < 0 {
			maxPos = 0
		}
		if position > maxPos {
			position = maxPos
		}
	}
	p.elapsedBase = position
	if p.stateStr != "playing" {
		defer p.mu.Unlock()
		return p.snapshotLocked(), nil
	}
	gen := p.bumpGenLocked()
	p.mu.Unlock()
	if err := p.startTrack(cur, position, gen); err != nil {
		return nil, err
	}
	return p.snapshot(), nil
}

func (p *LocalMacPlayer) SetVolume(volume int) (map[string]any, error) {
	vol := clamp(volume, 0, 100)
	p.mu.Lock()
	changed := vol != p.volume
	p.volume = vol
	if vol > 0 && p.muted {
		p.muted = false
		changed = true
	}
	p.state.update(map[string]any{"local_volume": p.volume, "local_muted": p.muted})
	cur := p.currentTrackLocked()
	if !changed || p.stateStr != "playing" || cur == nil {
		defer p.mu.Unlock()
		return p.snapshotLocked(), nil
	}
	pos := p.elapsedLocked()
	p.elapsedBase = pos
	gen := p.bumpGenLocked()
	p.mu.Unlock()
	if err := p.startTrack(cur, pos, gen); err != nil {
		return nil, err
	}
	return p.snapshot(), nil
}

func (p *LocalMacPlayer) SetMute(muted bool) (map[string]any, error) {
	p.mu.Lock()
	changed := muted != p.muted
	p.muted = muted
	p.state.update(map[string]any{"local_muted": p.muted})
	cur := p.currentTrackLocked()
	if !changed || p.stateStr != "playing" || cur == nil {
		defer p.mu.Unlock()
		return p.snapshotLocked(), nil
	}
	pos := p.elapsedLocked()
	p.elapsedBase = pos
	gen := p.bumpGenLocked()
	p.mu.Unlock()
	if err := p.startTrack(cur, pos, gen); err != nil {
		return nil, err
	}
	return p.snapshot(), nil
}

func (p *LocalMacPlayer) SetShuffle(enabled bool) map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.shuffle = enabled
	p.state.update(map[string]any{"local_shuffle": p.shuffle})
	return p.snapshotLocked()
}

func (p *LocalMacPlayer) SetRepeat(mode string) map[string]any {
	norm := lowerASCII(mode)
	if norm != "off" && norm != "all" && norm != "one" {
		norm = "off"
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.repeat = norm
	p.state.update(map[string]any{"local_repeat": p.repeat})
	return p.snapshotLocked()
}

func (p *LocalMacPlayer) resolveStreamURL(ctx context.Context, track map[string]any) (string, error) {
	sp := asString(track["stream_provider"])
	si := asString(track["stream_item_id"])
	prov := asString(track["provider"])
	iid := asString(track["item_id"])
	type pair struct{ a, b string }
	var attempts []pair
	if sp != "" && si != "" {
		attempts = append(attempts, pair{sp, si})
	}
	if prov != "" && iid != "" {
		exists := false
		for _, a := range attempts {
			if a == (pair{prov, iid}) {
				exists = true
			}
		}
		if !exists {
			attempts = append(attempts, pair{prov, iid})
		}
	}
	if len(attempts) == 0 {
		return "", maErrf("bad_track", "Track is missing provider/item_id", "")
	}
	var lastErr error
	for _, a := range attempts {
		u, err := p.client.trackPreviewURL(ctx, a.a, a.b)
		if err == nil {
			return u, nil
		}
		lastErr = err
	}
	if mae, ok := lastErr.(*MAError); ok {
		return "", mae
	}
	return "", maErrf("no_stream", fmt.Sprintf("Could not resolve stream URL: %v", lastErr), "")
}

func (p *LocalMacPlayer) startTrack(track map[string]any, position float64, gen int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	streamURL, err := p.resolveStreamURL(ctx, track)
	cancel()
	if err != nil {
		p.mu.Lock()
		if gen == p.gen {
			p.stateStr = "idle"
			p.lastError = err.Error()
		}
		p.mu.Unlock()
		return err
	}

	p.mu.Lock()
	if gen != p.gen {
		p.mu.Unlock()
		return nil
	}
	bin := p.ffplayPath()
	if bin == "" {
		bin = "ffplay"
	}
	effVol := p.volume
	if p.muted {
		effVol = 0
	}
	args := []string{"-nodisp", "-autoexit", "-loglevel", "error", "-volume", strconv.Itoa(clamp(effVol, 0, 100))}
	base, tok := getCredentials()
	if tok != "" && sameHost(streamURL, base) {
		args = append(args, "-headers", "Authorization: Bearer "+tok+"\r\n")
	}
	if position > 0.5 {
		args = append(args, "-ss", fmt.Sprintf("%.1f", position))
	}
	args = append(args, streamURL)
	cmd := exec.Command(bin, args...)
	cmd.Stdout = io.Discard
	cmd.Stdin = nil
	errb := &tailBuffer{max: 4096}
	cmd.Stderr = errb
	if err := cmd.Start(); err != nil {
		p.stateStr = "idle"
		p.lastError = err.Error()
		p.mu.Unlock()
		return maErrf("ffplay_error", fmt.Sprintf("Failed to launch ffplay: %v", err), "")
	}
	pr := &lpProc{cmd: cmd, done: make(chan struct{}), errb: errb}
	p.proc = pr
	p.elapsedBase = position
	p.startedMono = time.Now()
	p.stateStr = "playing"
	p.lastError = ""
	p.mu.Unlock()

	go func() {
		pr.err = cmd.Wait()
		close(pr.done)
		p.watchProc(pr, gen)
	}()
	return nil
}

func (p *LocalMacPlayer) watchProc(pr *lpProc, gen int) {
	p.mu.Lock()
	if gen != p.gen {
		p.mu.Unlock()
		return
	}
	p.proc = nil
	p.startedMono = time.Time{}
	if pr.err != nil {
		p.stateStr = "idle"
		msg := pr.errb.String()
		if msg == "" {
			msg = pr.err.Error()
		}
		p.lastError = msg
		p.mu.Unlock()
		return
	}
	nextIdx, ok := p.pickNextIndexLocked(false)
	if !ok {
		p.stateStr = "idle"
		p.elapsedBase = 0
		p.mu.Unlock()
		return
	}
	p.index = nextIdx
	p.elapsedBase = 0
	nextGen := p.bumpGenLocked()
	nextTrack := p.queue[p.index]
	p.mu.Unlock()
	_ = p.startTrack(nextTrack, 0, nextGen)
}
