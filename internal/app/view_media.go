package app

import (
	"fmt"
	"math"
	"strings"

	"openfetch/internal/media"
	"openfetch/internal/render"
	"openfetch/internal/sysinfo"
	"openfetch/internal/theme"
)

// frame returns the currently displayable frame for a media state.
func (m *MediaState) Frame() *media.Frame {
	if m == nil {
		return nil
	}
	if m.Photo != nil {
		return m.Photo
	}
	if m.Player != nil {
		return m.Player.CurrentFrame()
	}
	return nil
}

func (m *MediaState) Close() {
	if m == nil {
		return
	}
	if m.Player != nil {
		m.Player.Close()
		m.Player = nil
	}
}

func (a *App) mediaDetailsHeight(h int) (playerH, detailsH int) {
	detailsH = 11
	if h < 28 {
		detailsH = 9
	}
	if h < 20 {
		detailsH = 6
	}
	playerH = h - detailsH
	if playerH < 8 {
		playerH = 8
		detailsH = h - playerH
	}
	if detailsH < 0 {
		detailsH = 0
	}
	return
}

// drawPlayerCard renders a framed photo/video viewport and returns its interior
// origin, useful for callers that need to position overlays.
func (a *App) drawPlayerCard(b *render.Buffer, x, y, w, h int, titleSuffix string) {
	if w < 6 || h < 4 || a.ms == nil {
		return
	}
	th := a.th
	meta := a.ms.Meta
	kind := "Photo"
	if meta.IsVideo {
		kind = "Video"
	}
	if titleSuffix != "" {
		kind += " · " + titleSuffix
	}
	left := []render.Span{
		render.Sp("MEDIA PLAYER", th.Accent, th.Bg, render.Bold),
		render.Sp(" · ", th.Muted, th.Bg, 0),
		render.Sp(kind, th.Dim, th.Bg, 0),
	}
	right := []render.Span{
		render.Sp(meta.Format, th.Text, th.Bg, 0),
		render.Sp(" · ", th.Muted, th.Bg, 0),
		render.Sp(fmt.Sprintf("%dx%d", meta.Width, meta.Height), th.Dim, th.Bg, 0),
	}
	render.DrawCardStyled(b, x, y, w, h, th.Panel, th.Bg, th.Border, left, right, a.border)

	cols, rows := w-2, h-2
	pw, ph := cols, rows*2
	if pw < 2 || ph < 2 {
		return
	}
	if len(a.playerPix) != pw*ph {
		a.playerPix = make([]render.Color, pw*ph)
	}
	pix := a.playerPix
	fillSceneBackdrop(pix, pw, ph, th, 0)
	// Subtle dark vignette so the media stands out.
	fr := a.ms.Frame()
	if fr != nil {
		mx := 2
		my := 2
		if pw < 24 {
			mx = 1
		}
		if ph < 16 {
			my = 1
		}
		boxW, boxH := pw-2*mx, ph-2*my
		dw, dh := fitSize(fr.W, fr.H, boxW, boxH)
		dx := mx + (boxW-dw)/2
		dy := my + (boxH-dh)/2
		blitFrame(pix, pw, ph, fr, dx, dy, dw, dh)
	}
	render.DrawHalfBlocks(b, x+1, y+1, cols, rows, pix, pw)

	// Overlay badges (drawn as cells on top of the pixels).
	ix, iy := x+1, y+1
	if iy < b.H && cols >= 8 {
		// Top-left: media kind or paused state.
		label := "◆ PHOTO"
		fg := th.Accent2
		if meta.IsVideo {
			if a.ms.Player != nil && a.ms.Player.Paused() {
				label = "❚❚ PAUSED"
				fg = th.Warn
			} else {
				label = "● VIDEO"
				fg = th.Good
			}
		}
		pw1 := render.PillWidth(label)
		if pw1+4 <= cols {
			render.Pill(b, ix+1, iy, label, fg, th.Bg, render.Bold)
		}
		// Top-right: filename.
		maxName := cols - pw1 - 6
		if maxName >= 6 {
			name := render.MiddleTruncate(meta.Name, maxName)
			nx := ix + cols - 1 - render.RuneLen(name)
			if nx > ix+pw1+2 {
				b.Text(nx, iy, name, th.Text, th.Bg, render.Bold)
				// small accent marker before the name
				b.Set(nx-2, iy, '▸', th.Accent, th.Bg, 0)
			}
		}
	}
}

func progressRow(b *render.Buffer, x, y, w int, pl *media.Player, duration float64, th theme.Theme, t float64) {
	if pl == nil || w < 16 {
		return
	}
	paused := pl.Paused()
	pos := pl.Position()
	if duration <= 0 {
		duration = 0
	}
	frac := 0.0
	curStr := sysinfo.FormatClock(pos)
	durStr := sysinfo.FormatClock(duration)
	if duration <= 0 {
		durStr = "LIVE"
		frac = 0.55 + 0.35*math.Sin(t*1.4)
	} else {
		frac = pos / duration
	}
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	// Left: play / pause indicator + current time.
	icon := '▶'
	iconColor := th.Good
	if paused {
		icon = '❚'
		iconColor = th.Warn
	}
	b.Set(x, y, icon, iconColor, th.Bg, render.Bold)
	if paused {
		b.Set(x+1, y, '❚', iconColor, th.Bg, render.Bold)
	}
	curX := x + 2
	curW := render.RuneLen(curStr)
	durW := render.RuneLen(durStr)
	// Align times using the wider of current/duration widths.
	timeW := curW
	if durW > timeW {
		timeW = durW
	}
	b.Text(curX+(timeW-curW), y, curStr, th.Dim, th.Bg, 0)
	trackX := curX + timeW + 2
	trackEnd := x + w - durW - 1
	trackW := trackEnd - trackX
	if trackW < 6 {
		// Not enough room: just show times.
		b.TextMax(x+w-durW, y, durW, durStr, th.Dim, th.Bg, 0)
		return
	}
	b.Text(x+w-durW, y, durStr, th.Dim, th.Bg, 0)
	knob := int(frac * float64(trackW-1))
	for i := 0; i < trackW; i++ {
		if i == knob {
			b.Set(trackX+i, y, '●', th.Text, th.Bg, render.Bold)
			continue
		}
		if i < knob {
			t := 0.0
			if trackW > 1 {
				t = float64(i) / float64(trackW-1)
			}
			c := render.Gradient3(th.Accent, th.Accent2, th.Accent3, t)
			b.Set(trackX+i, y, '━', c, th.Bg, 0)
		} else {
			b.Set(trackX+i, y, '─', th.BorderHi, th.Bg, 0)
		}
	}
}

// drawRichHints draws a row of "KEY  description" pairs, clipped to maxW.
func drawRichHints(b *render.Buffer, x, y, maxW int, pairs [][2]string, th theme.Theme) {
	end := x + maxW
	cx := x
	for i, kv := range pairs {
		if i > 0 {
			if cx+2 > end {
				return
			}
			cx += 2
		}
		key, desc := kv[0], kv[1]
		need := render.RuneLen(key) + 1 + render.RuneLen(desc)
		if cx+need > end {
			return
		}
		cx = b.Text(cx, y, key, th.Accent, th.Bg, render.Bold)
		cx++
		cx = b.Text(cx, y, desc, th.Dim, th.Bg, 0)
	}
}

// drawMediaDetails renders metadata, playback controls and a compact system
// snapshot below the player card.
func (a *App) drawMediaDetails(b *render.Buffer, x, y, w, h int) {
	if a.ms == nil || w < 12 || h <= 0 {
		return
	}
	th := a.th
	meta := a.ms.Meta
	line := 0

	// Title line: accent bar + file name + metadata.
	b.Set(x, y+line, '▎', th.Accent3, th.Bg, 0)
	nameMax := w - 2
	name := meta.Name
	metaStr := fmt.Sprintf("%s · %dx%d · %s", meta.Format, meta.Width, meta.Height, media.HumanSize(meta.FileSize))
	if meta.IsVideo && meta.FPS > 0 {
		metaStr += fmt.Sprintf(" · %.0f fps", meta.FPS)
	}
	nameW := render.RuneLen(name)
	metaW := render.RuneLen(metaStr)
	availName := nameMax
	if nameW+2+metaW <= nameMax {
		availName = nameW
	}
	b.TextMax(x+2, y+line, availName, name, th.Text, th.Bg, render.Bold)
	used := 2 + render.RuneLen(render.Truncate(name, availName))
	if used+2+metaW <= w {
		b.Text(x+used+2, y+line, metaStr, th.Dim, th.Bg, 0)
	}
	line++

	// Blank spacer.
	line++
	if line >= h {
		return
	}

	if meta.IsVideo && a.ms.Player != nil {
		progressRow(b, x, y+line, w, a.ms.Player, meta.Duration, th, a.simTime)
		line++
		if line < h {
			pauseLabel := "pause"
			if a.ms.Player.Paused() {
				pauseLabel = "resume"
			}
			drawRichHints(b, x, y+line, w, [][2]string{
				{"←/→", "seek 5s"}, {"R", "restart"}, {"Space", pauseLabel}, {"M", "3D HoloCube"}, {"X", "close"},
			}, th)
			line++
		}
	} else {
		// Photo tip line.
		tip1 := "◆ Rotate this photo on a 3D HoloCube"
		tip2 := " — press M"
		if render.RuneLen(tip1) <= w {
			nx := b.Text(x, y+line, "◆", th.Accent2, th.Bg, render.Bold)
			nx = b.Text(nx, y+line, " Rotate this photo on a 3D HoloCube", th.Text, th.Bg, 0)
			if nx+render.RuneLen(tip2) <= x+w {
				b.Text(nx, y+line, tip2, th.Dim, th.Bg, 0)
			}
		} else {
			b.TextMax(x, y+line, w, "Press M for 3D HoloCube", th.Text, th.Bg, 0)
		}
		line++
		if line < h {
			drawRichHints(b, x, y+line, w, [][2]string{
				{"M", "3D HoloCube"}, {"P", "replace"}, {"X", "close"}, {"Tab", "system info"},
			}, th)
			line++
		}
	}

	// Ensure a blank line before the snapshot when space allows.
	if line < h {
		line++
	}
	// Section header.
	if line < h {
		b.Set(x, y+line, '▎', th.Accent, th.Bg, 0)
		b.Text(x+2, y+line, "SYSTEM SNAPSHOT", th.Muted, th.Bg, render.Bold)
		hx := x + 2 + len("SYSTEM SNAPSHOT") + 1
		for xx := hx; xx < x+w; xx++ {
			b.Set(xx, y+line, '─', th.Border, th.Bg, 0)
		}
		line++
	}
	if line >= h {
		return
	}
	// Two-column compact facts.
	inf := a.info
	colGap := 2
	colW := (w - colGap) / 2
	if colW < 14 {
		return
	}
	labelW := 7
	leftFacts := [][2]string{
		{"OS", strings.TrimSpace(inf.Distro + " " + inf.Arch)},
		{"Memory", fmt.Sprintf("%s / %s (%d%%)", sysinfo.HumanBytes(inf.MemUsed), sysinfo.HumanBytes(inf.MemTotal), sysinfo.Pct(inf.MemUsed, inf.MemTotal))},
		{"Uptime", sysinfo.UptimeShort(inf.UptimeSec)},
	}
	cpuFact := inf.CPUModel
	if inf.CPUThreads > 0 {
		cpuFact += fmt.Sprintf(" · %dT", inf.CPUThreads)
	}
	ipFact := inf.LocalIP
	if inf.Iface != "" {
		ipFact += " (" + inf.Iface + ")"
	}
	if ipFact == "" {
		ipFact = inf.Locale
	}
	rightFacts := [][2]string{
		{"CPU", cpuFact},
		{"Disk", fmt.Sprintf("%s / %s (%d%%)", sysinfo.HumanBytes(inf.DiskUsed), sysinfo.HumanBytes(inf.DiskTotal), sysinfo.Pct(inf.DiskUsed, inf.DiskTotal))},
		{"IP", ipFact},
	}
	drawFact := func(fx, fy, cw int, label, value string) {
		if cw < 10 {
			return
		}
		b.Set(fx, fy, '▸', th.Accent2, th.Bg, 0)
		b.Text(fx+2, fy, render.Truncate(label, labelW), th.Dim, th.Bg, 0)
		vx := fx + 2 + labelW + 1
		b.TextMax(vx, fy, fx+cw-vx, value, th.Text, th.Bg, 0)
	}
	for i := 0; i < 3 && line < h; i++ {
		drawFact(x, y+line, colW, leftFacts[i][0], leftFacts[i][1])
		drawFact(x+colW+colGap, y+line, colW, rightFacts[i][0], rightFacts[i][1])
		line++
	}
}

func (a *App) drawMediaPanel(b *render.Buffer, x, y, w, h int) {
	if a.ms == nil || w < 12 || h < 6 {
		return
	}
	playerH, _ := a.mediaDetailsHeight(h)
	a.drawPlayerCard(b, x, y, w, playerH, "")
	a.drawMediaDetails(b, x, y+playerH, w, h-playerH)
}

// drawMediaView renders the split view: 3D stage on the left, media player and
// system snapshot on the right.
func (a *App) drawMediaView(b *render.Buffer, L layout) {
	a.drawHeader(b, L)
	a.drawStageCard(b, L.leftX, L.leftY, L.leftW, L.leftH, false)
	a.drawMediaPanel(b, L.rightX, L.rightY, L.rightW, L.rightH)
	a.drawFooter(b, L, L.footerY)
}

// drawZenView renders focus mode, either the enlarged 3D stage or a fullscreen
// media player.
func (a *App) drawZenView(b *render.Buffer, L layout) {
	th := a.th
	if L.mediaZen && a.ms != nil {
		a.drawPlayerCard(b, L.zenX, L.zenY, L.zenW, L.zenH, "")
		if a.ms.Player != nil {
			progressRow(b, L.mx, L.mediaControlsY, L.contentW, a.ms.Player, a.ms.Meta.Duration, th, a.simTime)
		} else {
			b.Text(L.mx, L.mediaControlsY, "◆ Still image — press M to render it on the 3D HoloCube, or Esc to exit focus.", th.Dim, th.Bg, 0)
		}
		a.drawFooter(b, L, L.mediaHintsY)
		return
	}
	a.drawStageCard(b, L.zenX, L.zenY, L.zenW, L.zenH, true)
	a.drawFooter(b, L, L.zenFooterY)
}
