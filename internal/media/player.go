package media

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

type frameMsg struct {
	gen int
	fr  *Frame
}

// Player streams a video (or animated image) through ffmpeg with real-time
// pacing, looping, pause/resume and seeking. Frames are decoded at a small
// terminal-friendly resolution.
type Player struct {
	Meta   Meta
	ffmpeg string
	tw, th int
	fps    int

	mu          sync.Mutex
	cmd         *exec.Cmd
	seekGen     int
	seekVal     float64
	pendingSeek bool
	paused      bool
	pausedPos   float64
	wake        bool // allow one frame update while paused (after seeking)
	offset      float64
	startTime   time.Time
	cur         *Frame
	closed      bool
	streamFPS   int

	incoming chan frameMsg
	errCh    chan error
	stop     chan struct{}
	done     chan struct{}
}

// NewVideoPlayer creates a streaming player for a probed video/animated file.
func NewVideoPlayer(meta Meta) (*Player, error) {
	ffmpeg, _ := ffmpegPaths()
	if ffmpeg == "" {
		return nil, errors.New("ffmpeg is required for video playback")
	}
	tw, th := TargetSize(meta.Width, meta.Height, MaxDecodeSide)
	fps := int(math.Round(meta.FPS))
	if fps <= 0 {
		fps = 30
	}
	if fps > 30 {
		fps = 30
	}
	if fps < 5 {
		fps = 5
	}
	p := &Player{
		Meta: meta, ffmpeg: ffmpeg, tw: tw, th: th,
		fps:       fps,
		streamFPS: fps,
		incoming:  make(chan frameMsg, 2),
		errCh:     make(chan error, 1),
		stop:      make(chan struct{}),
		done:      make(chan struct{}),
	}
	go p.run()
	return p, nil
}

// Size returns the decoded frame dimensions.
func (p *Player) Size() (int, int) { return p.tw, p.th }

// Errors exposes fatal decoder errors (buffered, non-blocking).
func (p *Player) Errors() <-chan error { return p.errCh }

// WaitReady blocks until the first frame arrives, a fatal error occurs, or the
// timeout elapses.
func (p *Player) WaitReady(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		if p.Drain() && p.CurrentFrame() != nil {
			return nil
		}
		select {
		case err := <-p.errCh:
			return err
		default:
		}
		if time.Now().After(deadline) {
			return errors.New("timed out waiting for the video decoder")
		}
		time.Sleep(4 * time.Millisecond)
	}
}

// Drain consumes decoded frames without blocking. It should be called on every
// UI tick. While paused it does nothing so ffmpeg naturally back-pressures.
func (p *Player) Drain() bool {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return false
	}
	paused := p.paused
	wake := p.wake
	p.mu.Unlock()
	if paused && !wake {
		return false
	}
	changed := false
	for {
		select {
		case msg := <-p.incoming:
			p.mu.Lock()
			valid := msg.gen == p.seekGen
			if valid && (!p.paused || p.wake) {
				p.cur = msg.fr
				changed = true
				p.wake = false
				if p.paused {
					p.mu.Unlock()
					return true
				}
			}
			p.mu.Unlock()
		default:
			return changed
		}
	}
}

// CurrentFrame returns the most recent displayed frame (may be nil).
func (p *Player) CurrentFrame() *Frame {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cur
}

// Paused reports whether playback is paused.
func (p *Player) Paused() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.paused
}

// TogglePause pauses or resumes playback.
func (p *Player) TogglePause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	now := time.Now()
	if !p.paused {
		p.pausedPos = p.positionLocked(now)
		p.paused = true
	} else {
		p.paused = false
		// Shift the playback clock so the position resumes exactly where it stopped.
		elapsedPaused := (p.pausedPos - p.offset)
		p.startTime = now.Add(-time.Duration(elapsedPaused * float64(time.Second)))
	}
}

// Position returns the current playback position in seconds.
func (p *Player) Position() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.positionLocked(time.Now())
}

func (p *Player) positionLocked(now time.Time) float64 {
	if p.paused {
		return p.pausedPos
	}
	pos := p.offset + now.Sub(p.startTime).Seconds()
	if pos < 0 {
		pos = 0
	}
	if p.Meta.Duration > 0 && pos > p.Meta.Duration {
		pos = p.Meta.Duration
	}
	return pos
}

// SeekBy moves the playback position by delta seconds (negative rewinds).
func (p *Player) SeekBy(delta float64) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	now := time.Now()
	dur := p.Meta.Duration
	target := p.positionLocked(now) + delta
	if target < 0 {
		target = 0
	}
	if dur > 0 && target > dur-0.08 {
		target = dur - 0.08
		if target < 0 {
			target = 0
		}
	}
	p.seekVal = target
	p.seekGen++
	p.pendingSeek = true
	if p.paused {
		p.pausedPos = target
		p.offset = target
		p.wake = true
	} else {
		p.offset = target
		p.startTime = now
	}
	cmd := p.cmd
	p.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

// Restart restarts playback from the beginning.
func (p *Player) Restart() { p.SeekTo(0) }

// SeekTo moves playback to an absolute position in seconds.
func (p *Player) SeekTo(pos float64) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	now := time.Now()
	dur := p.Meta.Duration
	if pos < 0 {
		pos = 0
	}
	if dur > 0 && pos > dur-0.08 {
		pos = dur - 0.08
		if pos < 0 {
			pos = 0
		}
	}
	p.seekVal = pos
	p.seekGen++
	p.pendingSeek = true
	if p.paused {
		p.pausedPos = pos
		p.offset = pos
		p.wake = true
	} else {
		p.offset = pos
		p.startTime = now
	}
	cmd := p.cmd
	p.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

// Close stops the decoder and releases its process. It is safe to call twice.
func (p *Player) Close() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	cmd := p.cmd
	p.mu.Unlock()
	close(p.stop)
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	<-p.done
}

func (p *Player) ffmpegArgs(seek float64) []string {
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	if seek > 0.001 {
		args = append(args, "-ss", strconv.FormatFloat(seek, 'f', 3, 64))
	}
	args = append(args, "-re", "-i", p.Meta.Path, "-an", "-sn", "-dn")
	vf := fmt.Sprintf("fps=%d,scale=%d:%d:flags=lanczos", p.streamFPS, p.tw, p.th)
	args = append(args, "-vf", vf, "-f", "rawvideo", "-pix_fmt", "rgb24", "-")
	return args
}

func (p *Player) run() {
	defer close(p.done)
	target := 0.0
	failCount := 0
	for {
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			return
		}
		gen := p.seekGen
		if p.pendingSeek {
			target = p.seekVal
			p.pendingSeek = false
		}
		p.mu.Unlock()

		dur := p.Meta.Duration
		if target < 0 {
			target = 0
		}
		if dur > 0 && target > dur-0.05 {
			target = math.Max(0, dur-0.05)
		}

		cmd := exec.Command(p.ffmpeg, p.ffmpegArgs(target)...)
		configureChild(cmd)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			p.sendErr(fmt.Errorf("video decoder: %v", err))
			return
		}
		var stderr limitedBuffer
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			p.sendErr(fmt.Errorf("cannot start ffmpeg: %v", err))
			return
		}

		// Register the process and re-check for seeks that raced with Start.
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return
		}
		if p.seekGen != gen {
			p.mu.Unlock()
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			continue
		}
		p.cmd = cmd
		p.offset = target
		if !p.paused {
			p.startTime = time.Now()
		}
		p.mu.Unlock()

		frameBytes := p.tw * p.th * 3
		readFrames := 0
		for {
			buf := make([]byte, frameBytes)
			if _, err := io.ReadFull(stdout, buf); err != nil {
				break
			}
			readFrames++
			if readFrames == 1 {
				// Align the playback clock with the first decoded frame so
				// process startup latency does not shift the timeline.
				p.mu.Lock()
				if !p.closed && p.seekGen == gen && !p.paused {
					p.offset = target
					p.startTime = time.Now()
				}
				p.mu.Unlock()
			}
			msg := frameMsg{gen: gen, fr: &Frame{W: p.tw, H: p.th, RGB: buf}}
			select {
			case p.incoming <- msg:
			case <-p.stop:
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
				return
			}
		}
		_ = cmd.Wait()

		p.mu.Lock()
		if p.cmd == cmd {
			p.cmd = nil
		}
		closed := p.closed
		genChanged := p.seekGen != gen
		if genChanged {
			target = p.seekVal
		}
		p.mu.Unlock()
		if closed {
			return
		}

		if readFrames == 0 {
			failCount++
			if failCount >= 3 {
				msg := strings.TrimSpace(stderr.String())
				if i := strings.IndexByte(msg, '\n'); i >= 0 {
					msg = msg[:i]
				}
				if msg == "" {
					msg = "the video decoder could not read this file"
				}
				p.sendErr(fmt.Errorf("%s", msg))
				return
			}
			select {
			case <-time.After(140 * time.Millisecond):
			case <-p.stop:
				return
			}
			continue
		}
		failCount = 0
		if !genChanged {
			target = 0 // loop playback
		}
	}
}

func (p *Player) sendErr(err error) {
	select {
	case p.errCh <- err:
	default:
	}
}

// limitedBuffer keeps at most max bytes of stderr output.
type limitedBuffer struct {
	buf bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(b []byte) (int, error) {
	if l.max == 0 {
		l.max = 4096
	}
	if l.buf.Len() < l.max {
		remain := l.max - l.buf.Len()
		if len(b) > remain {
			l.buf.Write(b[:remain])
		} else {
			l.buf.Write(b)
		}
	}
	return len(b), nil
}

func (l *limitedBuffer) String() string { return l.buf.String() }
