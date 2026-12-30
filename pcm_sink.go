package main

import (
	"encoding/binary"
	"io"
	"math"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

type sinkSession struct {
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	q        chan []byte
	done     chan struct{}
	stopCh   chan struct{}
	stopOnce sync.Once
	bitDepth int
	sr       int
	ch       int
}

type PcmSink struct {
	mu         sync.Mutex
	sess       *sinkSession
	bitDepth   int
	lastWrite  atomic.Int64
	getVolMute func() (int, bool)
	ffplayBin  string // optional override (tests)
}

func newPcmSink(getVolMute func() (int, bool)) *PcmSink {
	return &PcmSink{getVolMute: getVolMute}
}

func (s *PcmSink) binPath() string {
	if s.ffplayBin != "" {
		return s.ffplayBin
	}
	if env := os.Getenv("IHUB_MUSIC_FFPLAY_BIN"); env != "" {
		return env
	}
	return findFFplay()
}

func scalePCM16(chunk []byte, volume int, muted bool) []byte {
	if muted || volume <= 0 {
		return make([]byte, len(chunk))
	}
	if volume >= 100 {
		return chunk
	}
	usable := len(chunk) - (len(chunk) % 2)
	if usable <= 0 {
		return []byte{}
	}
	gain := math.Pow(float64(volume)/100.0, 1.8)
	out := make([]byte, usable)
	for i := 0; i < usable; i += 2 {
		s := int16(binary.LittleEndian.Uint16(chunk[i:]))
		v := int(float64(s) * gain)
		if v > 32767 {
			v = 32767
		} else if v < -32768 {
			v = -32768
		}
		binary.LittleEndian.PutUint16(out[i:], uint16(int16(v)))
	}
	return out
}

func (s *PcmSink) startStream(sampleRate, channels, bitDepth int) {
	bin := s.binPath()
	if bin == "" {
		return
	}
	if sampleRate <= 0 {
		sampleRate = 44100
	}
	if channels <= 0 {
		channels = 2
	}
	if bitDepth != 16 && bitDepth != 24 && bitDepth != 32 {
		bitDepth = 16
	}
	s.stop()
	fmtFlag := "s16le"
	if bitDepth == 24 {
		fmtFlag = "s24le"
	} else if bitDepth == 32 {
		fmtFlag = "s32le"
	}
	chLayout := map[int]string{1: "mono", 2: "stereo", 6: "5.1", 8: "7.1"}[channels]
	if chLayout == "" {
		chLayout = strconv.Itoa(channels) + "c"
	}
	cmd := exec.Command(bin,
		"-nodisp", "-autoexit", "-loglevel", "error",
		"-f", fmtFlag, "-ar", strconv.Itoa(sampleRate), "-ch_layout", chLayout,
		"-i", "pipe:0",
	)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return
	}
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return
	}
	sess := &sinkSession{
		cmd:      cmd,
		stdin:    stdin,
		q:        make(chan []byte, 450),
		done:     make(chan struct{}),
		stopCh:   make(chan struct{}),
		bitDepth: bitDepth,
		sr:       sampleRate,
		ch:       channels,
	}
	go func() {
		_ = cmd.Wait()
		close(sess.done)
	}()

	s.mu.Lock()
	s.sess = sess
	s.bitDepth = bitDepth
	s.mu.Unlock()

	go s.writerLoop(sess)
}

func (s *PcmSink) writerLoop(sess *sinkSession) {
	for {
		select {
		case <-sess.stopCh:
			return
		case item := <-sess.q:
			vol, muted := s.getVolMute()
			data := item
			if sess.bitDepth == 16 {
				data = scalePCM16(item, vol, muted)
			}
			if _, err := sess.stdin.Write(data); err != nil {
				return
			}
			s.lastWrite.Store(time.Now().UnixNano())
		}
	}
}

func (s *PcmSink) feed(pcm []byte) {
	if len(pcm) == 0 {
		return
	}
	s.mu.Lock()
	sess := s.sess
	s.mu.Unlock()
	if sess == nil {
		return
	}
	select {
	case <-sess.done:
		return
	default:
	}
	select {
	case sess.q <- pcm:
	default:
		select {
		case <-sess.q:
		default:
		}
		select {
		case sess.q <- pcm:
		default:
		}
	}
}

func (s *PcmSink) clear() {
	s.mu.Lock()
	sess := s.sess
	bd := s.bitDepth
	s.mu.Unlock()
	if sess == nil {
		return
	}
	// Restart with last known format so queued PCM is dropped immediately.
	// Reuse stream/start defaults (44.1k stereo 16-bit) if format was lost.
	s.startStream(sess.sr, sess.ch, bd)
}

func (s *PcmSink) stop() {
	s.mu.Lock()
	sess := s.sess
	s.sess = nil
	s.mu.Unlock()
	s.lastWrite.Store(0)
	if sess != nil {
		s.stopSession(sess)
	}
}

func (s *PcmSink) stopSession(sess *sinkSession) {
	sess.stopOnce.Do(func() {
		close(sess.stopCh)
		_ = sess.stdin.Close()
		select {
		case <-sess.done:
			return
		default:
		}
		_ = sess.cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-sess.done:
		case <-time.After(500 * time.Millisecond):
			_ = sess.cmd.Process.Kill()
			select {
			case <-sess.done:
			case <-time.After(time.Second):
			}
		}
	})
}

func (s *PcmSink) isRunning() bool {
	s.mu.Lock()
	sess := s.sess
	s.mu.Unlock()
	if sess == nil {
		return false
	}
	select {
	case <-sess.done:
		return false
	default:
		return true
	}
}

// busy reports whether PCM is actively being written into a live ffplay process.
func (s *PcmSink) busy() bool {
	if !s.isRunning() {
		return false
	}
	lw := s.lastWrite.Load()
	if lw == 0 {
		return false
	}
	return time.Since(time.Unix(0, lw)) < 2*time.Second
}
