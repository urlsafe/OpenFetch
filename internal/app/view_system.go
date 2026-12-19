package app

import (
	"fmt"
	"strings"

	"openfetch/internal/plugin"
	"openfetch/internal/render"
	"openfetch/internal/sysinfo"
)

const version = "1.0.0"

type infoRow struct {
	key      string
	label    string
	value    string
	suffix   string
	bar      float64 // <0 means no bar
	pct      int
	barColor render.Color
	priority int
	bad      bool
}

type infoSection struct {
	name   string
	key    string
	accent render.Color
	rows   []infoRow
}

func (a *App) isHidden(key string) bool {
	if key == "" {
		return false
	}
	_, ok := a.hidden[key]
	return ok
}

// buildInfoSections assembles every info row from the current snapshot.
func (a *App) buildInfoSections() []infoSection {
	th := a.th
	inf := a.info

	system := infoSection{name: "SYSTEM", key: "system", accent: th.Accent}
	add := func(sec *infoSection, r infoRow) {
		if a.isHidden(r.key) {
			return
		}
		if r.value == "" && r.suffix == "" {
			return
		}
		sec.rows = append(sec.rows, r)
	}

	osSuffix := ""
	if inf.Arch != "" {
		osSuffix = " " + inf.Arch
	}
	add(&system, infoRow{key: "os", label: "OS", value: inf.Distro, suffix: osSuffix, priority: 100, bar: -1})
	add(&system, infoRow{key: "kernel", label: "Kernel", value: inf.Kernel, priority: 95, bar: -1})
	add(&system, infoRow{key: "uptime", label: "Uptime", value: sysinfo.UptimeLong(inf.UptimeSec), priority: 82, bar: -1})
	add(&system, infoRow{key: "packages", label: "Packages", value: inf.Packages, priority: 50, bar: -1})
	add(&system, infoRow{key: "shell", label: "Shell", value: inf.Shell, priority: 62, bar: -1})
	add(&system, infoRow{key: "terminal", label: "Terminal", value: inf.Terminal, priority: 46, bar: -1})
	add(&system, infoRow{key: "desktop", label: "Desktop", value: inf.Desktop, priority: 56, bar: -1})

	hw := infoSection{name: "HARDWARE", key: "hardware", accent: th.Accent2}
	cpuText := inf.CPUModel
	if inf.CPUThreads > 0 {
		cpuText += fmt.Sprintf(" · %d threads", inf.CPUThreads)
	}
	cpuFrac := inf.CPULoadPct / 100
	if cpuFrac < 0 {
		cpuFrac = 0
	}
	if cpuFrac > 1 {
		cpuFrac = 1
	}
	cpuPct := int(cpuFrac*100 + 0.5)
	cpuColor := th.Good
	if cpuPct >= 85 {
		cpuColor = th.Bad
	} else if cpuPct >= 60 {
		cpuColor = th.Warn
	}
	add(&hw, infoRow{key: "cpu", label: "CPU", value: cpuText, bar: cpuFrac, pct: cpuPct, barColor: cpuColor, priority: 100})
	add(&hw, infoRow{key: "gpu", label: "GPU", value: inf.GPU, priority: 42, bar: -1})

	memFrac := sysinfo.Frac(inf.MemUsed, inf.MemTotal)
	memPct := sysinfo.Pct(inf.MemUsed, inf.MemTotal)
	add(&hw, infoRow{
		key: "memory", label: "Memory", value: sysinfo.HumanBytes(inf.MemUsed),
		suffix: " / " + sysinfo.HumanBytes(inf.MemTotal), bar: memFrac, pct: memPct,
		barColor: th.Accent, priority: 100,
	})
	if inf.SwapTotal > 0 {
		add(&hw, infoRow{
			key: "swap", label: "Swap", value: sysinfo.HumanBytes(inf.SwapUsed),
			suffix: " / " + sysinfo.HumanBytes(inf.SwapTotal), bar: sysinfo.Frac(inf.SwapUsed, inf.SwapTotal),
			pct: sysinfo.Pct(inf.SwapUsed, inf.SwapTotal), barColor: th.Accent2, priority: 34,
		})
	}
	diskSuffix := " / " + sysinfo.HumanBytes(inf.DiskTotal)
	if inf.DiskMount != "" {
		diskSuffix += " (" + inf.DiskMount + ")"
	}
	add(&hw, infoRow{
		key: "disk", label: "Disk", value: sysinfo.HumanBytes(inf.DiskUsed), suffix: diskSuffix,
		bar: sysinfo.Frac(inf.DiskUsed, inf.DiskTotal), pct: sysinfo.Pct(inf.DiskUsed, inf.DiskTotal),
		barColor: th.Accent3, priority: 86,
	})
	add(&hw, infoRow{key: "display", label: "Display", value: inf.Resolution, priority: 30, bar: -1})
	if inf.HasBattery {
		battColor := th.Good
		if inf.BatteryPct <= 20 {
			battColor = th.Bad
		} else if inf.BatteryPct <= 40 {
			battColor = th.Warn
		}
		add(&hw, infoRow{
			key: "battery", label: "Battery", value: fmt.Sprintf("%d%%", inf.BatteryPct),
			suffix: " · " + inf.BatteryState, bar: float64(inf.BatteryPct) / 100.0, pct: inf.BatteryPct,
			barColor: battColor, priority: 38,
		})
	}

	net := infoSection{name: "NETWORK", key: "network", accent: th.Accent3}
	ipSuffix := ""
	if inf.Iface != "" {
		ipSuffix = " (" + inf.Iface + ")"
	}
	add(&net, infoRow{key: "ip", label: "Local IP", value: inf.LocalIP, suffix: ipSuffix, priority: 72, bar: -1})
	if inf.Locale != "" && inf.Locale != "C" && inf.Locale != "POSIX" {
		add(&net, infoRow{key: "locale", label: "Locale", value: inf.Locale, priority: 20, bar: -1})
	}

	var sections []infoSection
	if len(system.rows) > 0 {
		sections = append(sections, system)
	}
	if len(hw.rows) > 0 {
		sections = append(sections, hw)
	}
	if len(net.rows) > 0 {
		sections = append(sections, net)
	}

	// Plugin rows.
	if !a.isHidden("plugins") {
		pl := infoSection{name: "PLUGINS", key: "plugins", accent: th.Good}
		for _, ps := range a.plugins {
			if ps.Disabled || !ps.Manifest.IsEnabled() {
				continue
			}
			if ps.Result.Err != nil && len(ps.Result.Items) == 0 {
				if ps.RunCount == 0 {
					continue // still loading for the first time
				}
				pl.rows = append(pl.rows, infoRow{
					key: "plugin:" + ps.Manifest.Name, label: displayPluginName(ps.Manifest),
					value: "unavailable", suffix: " · " + ps.Result.Err.Error(), priority: 60, bar: -1, bad: true,
				})
				continue
			}
			for j, it := range ps.Result.Items {
				label := it.Label
				if label == "" {
					label = displayPluginName(ps.Manifest)
				}
				pl.rows = append(pl.rows, infoRow{
					key: fmt.Sprintf("plugin:%s:%d", ps.Manifest.Name, j), label: label, value: it.Value,
					priority: 66, bar: -1,
				})
				if len(pl.rows) >= 8 {
					break
				}
			}
		}
		if len(pl.rows) > 0 {
			sections = append(sections, pl)
		}
	}
	return sections
}

func displayPluginName(m plugin.Manifest) string {
	if m.Name != "" {
		return m.Name
	}
	return m.Dir
}

func infoHeight(sections []infoSection, compact bool) int {
	total := 0 // content rows only; title/underline/padding are added by the caller
	if compact {
		for _, s := range sections {
			total += len(s.rows)
		}
		return total
	}
	nonEmpty := 0
	for _, s := range sections {
		if len(s.rows) == 0 {
			continue
		}
		if nonEmpty > 0 {
			total++ // blank separator
		}
		total += 1 + len(s.rows)
		nonEmpty++
	}
	return total
}

// fitInfo removes the lowest-priority rows until the panel fits.
func fitInfo(sections []infoSection, maxHeight int, compact bool) []infoSection {
	for infoHeight(sections, compact) > maxHeight {
		bi, ri, best := -1, -1, 1<<30
		for i := range sections {
			for j := range sections[i].rows {
				if sections[i].rows[j].priority < best {
					best = sections[i].rows[j].priority
					bi, ri = i, j
				}
			}
		}
		if bi < 0 {
			break
		}
		rows := sections[bi].rows
		sections[bi].rows = append(rows[:ri], rows[ri+1:]...)
	}
	out := sections[:0]
	for _, s := range sections {
		if len(s.rows) > 0 {
			out = append(out, s)
		}
	}
	return out
}

// drawSystemPanel renders the info panel into a local buffer and composites
// it with the intro reveal animation.
func (a *App) drawSystemPanel(dst *render.Buffer, x, y, w, h int) {
	if w <= 4 || h <= 2 {
		return
	}
	th := a.th
	tmp := render.NewBuffer(w, h, th.Bg)
	compact := a.compact
	if h < 24 {
		// Small or stacked panels use the flat list; it fits far more facts.
		compact = true
	}
	contentTop := 3
	if compact && h < 18 {
		contentTop = 2
	}

	// Title line: user@host + theme badge on the right.
	tx := 0
	tx = tmp.Text(tx, 0, a.info.User, th.Accent, th.Bg, render.Bold)
	tx = tmp.Text(tx, 0, "@", th.Muted, th.Bg, 0)
	tx = tmp.TextMax(tx, 0, w-tx, a.info.Hostname, th.Accent2, th.Bg, render.Bold)
	badge := "◆ " + th.Name
	if w-tx-2 >= render.RuneLen(badge)+1 {
		bx := w - render.RuneLen(badge)
		tmp.Text(bx, 0, "◆", th.Accent3, th.Bg, 0)
		tmp.Text(bx+2, 0, th.Name, th.Dim, th.Bg, 0)
	}
	// Underline: gradient segment followed by a subtle rule.
	if h > 1 {
		gradLen := minInt(26, w)
		stops := []render.Color{th.Accent, th.Accent2, th.Accent3}
		render.GradientText(tmp, 0, 1, strings.Repeat("─", gradLen), stops, th.Bg, 0)
		for xx := gradLen; xx < w; xx++ {
			tmp.Set(xx, 1, '─', th.Border, th.Bg, 0)
		}
	}
	if h <= contentTop {
		a.compositeInfo(dst, tmp, x, y)
		return
	}

	sections := a.buildInfoSections()
	avail := h - contentTop
	// Leave room for a little breathing space; rows are removed by priority.
	sections = fitInfo(sections, avail, compact)

	labelW := 10
	valueX := 13
	if w < 58 {
		labelW = 8
		valueX = 11
	}
	rowY := contentTop
	drawRowFn := func(sec infoSection, r infoRow, yy int) {
		// Bullet.
		accent := sec.accent
		if r.bad {
			accent = th.Bad
		}
		tmp.Set(0, yy, '▸', accent, th.Bg, render.Bold)
		label := render.Truncate(r.label, labelW)
		tmp.Text(2, yy, label, accent, th.Bg, 0)
		// Value and optional bar.
		barLen := 12
		if w < 80 {
			barLen = 10
		}
		if w < 62 {
			barLen = 6
		}
		barX := -1
		pctX := -1
		valueMaxW := w - valueX
		if r.bar >= 0 {
			pctX = w - 4
			barX = pctX - 2 - barLen
			if barX-valueX >= 12 {
				valueMaxW = barX - 2 - valueX
			} else {
				barX, pctX = -1, -1
			}
		}
		if valueMaxW < 4 {
			return
		}
		// Primary value + dim suffix.
		valColor, sufColor := th.Text, th.Dim
		if r.bad {
			valColor, sufColor = th.Bad, th.Muted
		}
		primary := r.value
		suffix := ""
		if render.RuneLen(primary)+render.RuneLen(r.suffix) <= valueMaxW {
			suffix = r.suffix
		} else if render.RuneLen(primary) > valueMaxW {
			primary = render.Truncate(primary, valueMaxW)
			suffix = ""
		}
		vx := valueX
		vx = tmp.Text(vx, yy, primary, valColor, th.Bg, 0)
		if suffix != "" && vx < valueX+valueMaxW {
			tmp.TextMax(vx, yy, valueX+valueMaxW-vx, suffix, sufColor, th.Bg, 0)
		}
		if barX >= 0 {
			track := render.Mix(th.Border, th.BorderHi, 0.45)
			render.HBar(tmp, barX, yy, barLen, r.bar, r.barColor, track, th.Bg)
			pct := fmt.Sprintf("%3d%%", r.pct)
			tmp.Text(pctX, yy, pct, th.Dim, th.Bg, 0)
		}
	}

	if compact {
		for _, sec := range sections {
			for _, r := range sec.rows {
				if rowY >= h {
					break
				}
				drawRowFn(sec, r, rowY)
				rowY++
			}
		}
	} else {
		for si, sec := range sections {
			if si > 0 {
				rowY++ // blank separator
			}
			if rowY >= h {
				break
			}
			// Section header: colored bar, name, subtle rule.
			name := sec.name
			tmp.Set(0, rowY, '▎', sec.accent, th.Bg, 0)
			tmp.Text(2, rowY, name, th.Muted, th.Bg, render.Bold)
			lineX := 2 + render.RuneLen(name) + 1
			for xx := lineX; xx < w; xx++ {
				tmp.Set(xx, rowY, '─', th.Border, th.Bg, 0)
			}
			rowY++
			for _, r := range sec.rows {
				if rowY >= h {
					break
				}
				drawRowFn(sec, r, rowY)
				rowY++
			}
		}
	}
	a.compositeInfo(dst, tmp, x, y)
}

func (a *App) compositeInfo(dst *render.Buffer, tmp *render.Buffer, x, y int) {
	p := 1.0
	revealing := a.introActive
	if revealing {
		p = a.introProgress()
	}
	for yy := 0; yy < tmp.H; yy++ {
		alpha := 1.0
		if revealing {
			start := 0.10 + float64(yy)*0.014
			alpha = render.Smoothstep(start, start+0.22, p)
			if alpha <= 0.001 {
				continue
			}
		}
		if alpha >= 0.999 {
			for xx := 0; xx < tmp.W; xx++ {
				c := tmp.Cells[yy*tmp.W+xx]
				dst.Set(x+xx, y+yy, c.Ch, c.FG, c.BG, c.Attr)
			}
			continue
		}
		for xx := 0; xx < tmp.W; xx++ {
			c := tmp.Cells[yy*tmp.W+xx]
			fg := render.Fade(c.FG, c.BG, alpha)
			dst.Set(x+xx, y+yy, c.Ch, fg, c.BG, c.Attr)
		}
	}
}

func (a *App) introProgress() float64 {
	if !a.introActive {
		return 1
	}
	if a.introDur <= 0 {
		return 1
	}
	p := float64(a.now.Sub(a.introStart)) / float64(a.introDur)
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}

// drawHeader renders the top application bar.
func (a *App) drawHeader(b *render.Buffer, L layout) {
	th := a.th
	y := L.headerY
	x0, x1 := L.mx, L.mx+L.contentW
	if y < 0 || y >= b.H {
		return
	}
	// Wordmark.
	x := x0
	b.Set(x, y, '◆', th.Accent, th.Bg, render.Bold)
	x++
	b.Set(x, y, ' ', th.Bg, th.Bg, 0)
	x++
	x = render.GradientText(b, x, y, "OPENFETCH", []render.Color{th.Accent, th.Accent2, th.Accent3}, th.Bg, render.Bold)
	x = b.Text(x, y, "  v"+version, th.Muted, th.Bg, 0)

	// Right side: live FPS + date/time.
	fps := a.displayFPS()
	clock := a.now.Format("02 Jan 2006 · 15:04")
	if L.W < 120 {
		clock = a.now.Format("15:04")
	}
	clockW := render.RuneLen(clock)
	rightW := 1 + 1 + render.RuneLen(fps) + 4 + 5 + clockW
	if x+2+rightW <= x1 {
		// "● 30 FPS  │  20 Dec 2026 · 04:10"
		rx := x1 - rightW
		b.Set(rx, y, '●', th.Good, th.Bg, 0)
		rx += 2
		rx = b.Text(rx, y, fps, th.Text, th.Bg, render.Bold)
		rx = b.Text(rx, y, " FPS", th.Dim, th.Bg, 0)
		rx = b.Text(rx, y, "  │  ", th.Border, th.Bg, 0)
		b.TextRight(x1, y, clock, th.Dim, th.Bg, 0)
	} else if x+2+render.RuneLen(clock) <= x1 {
		b.TextRight(x1, y, clock, th.Dim, th.Bg, 0)
	}
	// Subtitle only when there is plenty of room.
	if sub := "  ·  3D system dashboard"; L.W >= 132 && x+render.RuneLen(sub) < x1-rightW-2 {
		b.Text(x, y, sub, th.Muted, th.Bg, 0)
	}

	// Divider.
	dy := L.dividerY
	if dy >= 0 && dy < b.H {
		grad := minInt(38, L.contentW)
		render.GradientText(b, x0, dy, strings.Repeat("─", grad), []render.Color{th.Accent, th.Accent2, th.Accent3}, th.Bg, 0)
		for xx := x0 + grad; xx < x1; xx++ {
			b.Set(xx, dy, '─', th.Border, th.Bg, 0)
		}
	}
}

type hint struct {
	key  string
	desc string
}

func (a *App) footerHints(L layout) []hint {
	if L.zen {
		if L.mediaZen && a.ms != nil {
			if a.ms.Player != nil {
				pause := "Pause"
				if a.ms.Player.Paused() {
					pause = "Resume"
				}
				return []hint{
					{"Space", pause}, {"←/→", "Seek 5s"}, {"R", "Restart"}, {"T", "Theme"},
					{"P", "Replace"}, {"Esc", "Exit focus"}, {"?", "Help"}, {"Q", "Quit"},
				}
			}
			return []hint{{"T", "Theme"}, {"M", "3D cube"}, {"P", "Replace"}, {"Esc", "Exit focus"}, {"?", "Help"}, {"Q", "Quit"}}
		}
		return []hint{
			{"T", "Theme"}, {"L", "Logo"}, {"M", "3D cube"}, {"P", "Media"}, {"S", "Stars"},
			{"B", "Border"}, {"Esc", "Exit focus"}, {"?", "Help"}, {"Q", "Quit"},
		}
	}
	hasMedia := a.ms != nil
	hasVideo := hasMedia && a.ms.Player != nil
	if a.view == viewMedia && hasMedia {
		var h []hint
		if hasVideo {
			pause := "Pause"
			if a.ms.Player.Paused() {
				pause = "Resume"
			}
			h = append(h, hint{"Space", pause}, hint{"←/→", "Seek 5s"}, hint{"R", "Restart"})
		}
		h = append(h, hint{"P", "Replace"}, hint{"M", "3D cube"}, hint{"Tab", "System"}, hint{"X", "Close"},
			hint{"T", "Theme"}, hint{"F", "Focus"}, hint{"?", "Help"}, hint{"Q", "Quit"}, hint{"L", "Logo"}, hint{"B", "Border"})
		return h
	}
	h := []hint{{"P", "Photo / video"}}
	if hasMedia {
		h = append(h, hint{"Tab", "Media"}, hint{"M", "3D cube"})
	}
	h = append(h, hint{"T", "Theme"}, hint{"L", "Logo"})
	if hasVideo || hasMedia {
		h = append(h, hint{"Space", "Pause"})
	}
	h = append(h, hint{"F", "Focus"}, hint{"?", "Help"}, hint{"Q", "Quit"},
		hint{"S", "Stars"}, hint{"B", "Border"}, hint{"+/-", "Speed"}, hint{"I", "Density"}, hint{"G", "Plugins"})
	return h
}

func (a *App) drawFooter(b *render.Buffer, L layout, y int) {
	th := a.th
	if y < 0 || y >= b.H {
		return
	}
	hints := a.footerHints(L)
	x := L.mx
	limit := L.mx + L.contentW
	// Reserve a small right-aligned brand mark.
	brand := "OpenFetch v" + version
	brandX := limit - render.RuneLen(brand)
	limitHints := limit
	if L.H >= 26 && brandX > x+40 {
		b.Text(brandX, y, "OpenFetch", th.Muted, th.Bg, 0)
		b.Text(brandX+9, y, " v"+version, th.BorderHi, th.Bg, 0)
		limitHints = brandX - 2
	}
	keyBG := render.Mix(th.PanelHi, th.Accent, 0.14)
	for _, h := range hints {
		need := render.PillWidth(h.key) + 1 + render.RuneLen(h.desc)
		if x+need > limitHints {
			continue
		}
		x = render.KeyHint(b, x, y, h.key, h.desc, th.Accent, keyBG, th.Dim, th.Bg)
		x += 2
	}
}

// drawSystemView renders the default dashboard (3D stage + system info).
func (a *App) drawSystemView(b *render.Buffer, L layout) {
	a.drawHeader(b, L)
	a.drawStageCard(b, L.leftX, L.leftY, L.leftW, L.leftH, false)
	a.drawSystemPanel(b, L.rightX, L.rightY, L.rightW, L.rightH)
	a.drawFooter(b, L, L.footerY)
}
