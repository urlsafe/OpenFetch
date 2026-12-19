package media

import (
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestVideoPlayerLifecycle(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}
	path := filepath.Join(t.TempDir(), "clip.mp4")
	// 2-second synthetic clip.
	cmd := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=160x90:rate=20:duration=2",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-preset", "ultrafast", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("cannot generate test clip: %v (%s)", err, out)
	}
	meta, err := Probe(path)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	if !meta.IsVideo || meta.Duration < 1.5 || meta.Duration > 2.5 || meta.Width != 160 || meta.Height != 90 {
		t.Fatalf("unexpected meta: %+v", meta)
	}
	p, err := NewVideoPlayer(meta)
	if err != nil {
		t.Fatalf("new player: %v", err)
	}
	defer p.Close()
	if err := p.WaitReady(8 * time.Second); err != nil {
		t.Fatalf("wait ready: %v", err)
	}
	fr := p.CurrentFrame()
	if fr == nil || fr.W == 0 || len(fr.RGB) != fr.W*fr.H*3 {
		t.Fatalf("bad first frame")
	}
	// Drain continuously, like the UI's frame ticker would.
	stopDrain := make(chan struct{})
	go func() {
		tk := time.NewTicker(8 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-stopDrain:
				return
			case <-tk.C:
				p.Drain()
			}
		}
	}()
	defer close(stopDrain)
	// Play across the loop boundary; position must never exceed duration and
	// the player must keep producing frames after the end.
	time.Sleep(2300 * time.Millisecond)
	p.Drain()
	pos := p.Position()
	if pos < 0 || pos > meta.Duration+0.01 {
		t.Fatalf("position out of range after loop: %v (duration %v)", pos, meta.Duration)
	}
	if pos > 1.2 {
		t.Errorf("expected playback to have looped back near the start, pos=%v", pos)
	}
	fr = p.CurrentFrame()
	if fr == nil {
		t.Fatalf("no frame after loop")
	}
	// Pause freezes the clock.
	p.TogglePause()
	if !p.Paused() {
		t.Fatalf("should be paused")
	}
	a := p.Position()
	time.Sleep(250 * time.Millisecond)
	if b := p.Position(); b != a {
		t.Errorf("position moved while paused: %v -> %v", a, b)
	}
	p.TogglePause()
	time.Sleep(250 * time.Millisecond)
	if b := p.Position(); b == a {
		t.Errorf("position did not advance after resume")
	}
	// Seek restarts near zero.
	p.SeekTo(0.1)
	time.Sleep(350 * time.Millisecond)
	p.Drain()
	if pos := p.Position(); pos > 1.0 {
		t.Errorf("seek to 0.1 did not take effect: pos=%v", pos)
	}
	if p.CurrentFrame() == nil {
		t.Errorf("no frame after seek")
	}
}
