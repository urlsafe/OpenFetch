package app

import (
	"fmt"
	"strings"
	"time"

	"openfetch/internal/render"
	"openfetch/internal/theme"
)

func (a *App) modalRect(w, h int) (int, int, int, int) {
	W, H := a.width, a.height
	if w > W-4 {
		w = W - 4
	}
	if w < 20 {
		w = maxInt(8, W-4)
	}
	if h > H-2 {
		h = H - 2
	}
	if h < 4 {
		h = maxInt(2, H-2)
	}
	x := (W - w) / 2
	y := (H - h) / 2
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	return x, y, w, h
}

func (a *App) drawInputModal(b *render.Buffer) {
	th := a.th
	w, h := 88, 11
	x, y, w, h := a.modalRect(w, h)
	a.modalX, a.modalY, a.modalW, a.modalH = x, y, w, h
	outer := th.Bg
	// backdrop
	b.Dim(0.28)
	left := []render.Span{
		render.Sp("INSERT MEDIA", th.Accent, outer, render.Bold),
		render.Sp(" · Photo / Video", th.Dim, outer, 0),
	}
	right := []render.Span{render.Sp("Esc cancel", th.Muted, outer, 0)}
	render.DrawCardStyled(b, x, y, w, h, th.PanelHi, outer, th.Accent2, left, right, a.border)
	ix, iy := x+1, y+1
	iw, ih := w-2, h-2
	if iw < 10 || ih < 4 {
		return
	}
	// caption
	nx := b.Text(ix+1, iy, "◆", th.Accent2, th.PanelHi, render.Bold)
	b.TextMax(nx+1, iy, iw-4, "Paste or type a path to a photo or video (drag & drop works too)", th.Text, th.PanelHi, 0)

	// input field
	fieldX := ix + 1
	fieldW := iw - 2
	fieldY := iy + 2
	if fieldW > 4 && fieldY+2 < iy+ih {
		b.Fill(fieldX, fieldY, fieldW, 3, ' ', th.Text, th.Field, 0)
		// prompt
		b.Text(fieldX+1, fieldY+1, "❯", th.Accent, th.Field, render.Bold)
		textX := fieldX + 3
		textW := fieldW - 4
		if textW < 1 {
			textW = 1
		}
		// scroll
		rs := a.input.Text
		cur := a.input.Cursor
		if cur < 0 {
			cur = 0
		}
		if cur > len(rs) {
			cur = len(rs)
		}
		scroll := 0
		if cur >= textW {
			scroll = cur - textW + 1
		}
		if scroll > len(rs) {
			scroll = maxInt(0, len(rs)-1)
		}
		displayLen := len(rs) - scroll
		if displayLen > textW {
			displayLen = textW
		}
		if len(rs) == 0 {
			// placeholder
			b.TextMax(textX, fieldY+1, textW-1, "~/Pictures/photo.jpg  ·  ~/Videos/clip.mp4", th.Muted, th.Field, 0)
		}
		for i := 0; i < displayLen; i++ {
			idx := scroll + i
			fg := th.Text
			bg := th.Field
			attr := render.Attr(0)
			if idx == cur {
				fg, bg, attr = th.Bg, th.Accent, render.Bold
			}
			b.Set(textX+i, fieldY+1, rs[idx], fg, bg, attr)
		}
		if cur >= scroll+displayLen && cur-scroll < textW {
			b.Set(textX+(cur-scroll), fieldY+1, ' ', th.Bg, th.Accent, 0)
		}
		// scroll indicators
		if scroll > 0 {
			b.Set(fieldX+fieldW-1, fieldY, '‹', th.Accent, th.Field, 0)
		}
		if scroll+textW < len(rs) {
			b.Set(fieldX+fieldW-1, fieldY+2, '›', th.Accent, th.Field, 0)
		}
	}

	// error line
	errY := iy + 6
	if errY < iy+ih {
		if a.input.Err != "" {
			b.Text(ix+1, errY, "×", th.Bad, th.PanelHi, render.Bold)
			b.TextMax(ix+3, errY, iw-4, a.input.Err, th.Bad, th.PanelHi, 0)
		} else {
			b.TextMax(ix+1, errY, iw-2, "Try a photo (PNG, JPG, WebP, AVIF, HEIC, GIF) or a video (MP4, WebM, MKV, MOV…)", th.Muted, th.PanelHi, 0)
		}
	}
	// hints
	hintY := iy + ih - 1
	if hintY > errY {
		type kh struct{ k, d string }
		items := []kh{{"Enter", "load"}, {"Tab", "complete"}, {"Ctrl+U", "clear"}, {"Esc", "cancel"}}
		cx := ix + 1
		for _, it := range items {
			textW := render.PillWidth(it.k) + 1 + render.RuneLen(it.d)
			need := textW + 2
			if cx+need > ix+iw {
				break
			}
			hover := a.mouseOver(cx, hintY, cx+textW-1, hintY)
			keyBG := render.Mix(th.PanelHi, th.Accent, 0.14)
			descColor := th.Dim
			if hover {
				keyBG = render.Mix(th.PanelHi, th.Accent, 0.36)
				descColor = th.Text
			}
			a.addHit(hitRect{kind: "modal_key", key: it.k, x0: cx, y0: hintY, x1: cx + textW - 1, y1: hintY})
			cx = render.KeyHint(b, cx, hintY, it.k, it.d, th.Accent, keyBG, descColor, th.PanelHi)
			cx += 2
		}
	}
}

type helpItem struct {
	header string
	key    string
	desc   string
	text   string
}

type helpRow struct {
	left, right       helpItem
	hasLeft, hasRight bool
}

func (a *App) drawHelpModal(b *render.Buffer) {
	th := a.th
	W, H := a.width, a.height
	w := minInt(118, W-6)
	if w < 36 {
		w = maxInt(20, W-4)
	}
	// content
	leftCol := []helpItem{
		{header: "MEDIA & NAVIGATION"},
		{key: "P", desc: "Insert photo or video (path or drop)"},
		{key: "Tab", desc: "Switch System info / Media view"},
		{key: "M", desc: "Toggle 3D HoloCube (media cube)"},
		{key: "Space", desc: "Pause / resume video or 3D scene"},
		{key: "← →", desc: "Seek video by 5 seconds"},
		{key: "R", desc: "Restart video from the start"},
		{key: "X", desc: "Close current media"},
		{key: "F", desc: "Focus (zen) mode"},
		{key: "G", desc: "Plugins manager (R refreshes)"},
		{key: "Q", desc: "Quit OpenFetch (or Ctrl+C)"},
	}
	rightCol := []helpItem{
		{header: "APPEARANCE & CUSTOMISATION"},
		{key: "T", desc: "Next theme (Shift+T = previous)"},
		{key: "L", desc: "Cycle 3D logo (Shift+L = previous)"},
		{key: "S", desc: "Toggle particles / stars"},
		{key: "B", desc: "Cycle border style"},
		{key: "I", desc: "Toggle compact info density"},
		{key: "+ -", desc: "Adjust 3D animation speed"},
		{key: "0", desc: "Reset 3D zoom and rotation"},
		{key: "?", desc: "This help screen"},
		{header: "MOUSE"},
		{key: "Click", desc: "Footer buttons, stage or player pause"},
		{key: "Drag", desc: "Rotate logo on stage, seek on progress"},
		{key: "Wheel", desc: "Zoom stage; seek over the video player"},
		{header: "PLUGINS & CUSTOM THEMES"},
		{text: "Plugins: one folder per plugin, with plugin.json,"},
		{text: "inside ~/.config/openfetch/plugins. Commands get"},
		{text: "system JSON on stdin and print JSON items or"},
		{text: "\"Label: Value\" lines (see G for the manager)."},
		{text: "Themes: drop *.json palettes in ~/.config/"},
		{text: "openfetch/themes — they appear in the T cycle."},
	}
	twoCol := w >= 84
	var rows []helpRow
	if twoCol {
		n := len(leftCol)
		if len(rightCol) > n {
			n = len(rightCol)
		}
		for i := 0; i < n; i++ {
			var r helpRow
			if i < len(leftCol) {
				r.left, r.hasLeft = leftCol[i], true
			}
			if i < len(rightCol) {
				r.right, r.hasRight = rightCol[i], true
			}
			rows = append(rows, r)
		}
	} else {
		for _, l := range leftCol {
			rows = append(rows, helpRow{left: l, hasLeft: true})
		}
		for _, l := range rightCol {
			rows = append(rows, helpRow{left: l, hasLeft: true})
		}
	}
	body := 4 + len(rows) + 1 // intro lines above, blank after
	h := body + 2
	if h > H-2 {
		h = H - 2
	}
	x, y, w, h := a.modalRect(w, h)
	a.modalX, a.modalY, a.modalW, a.modalH = x, y, w, h
	outer := th.Bg
	b.Dim(0.28)
	left := []render.Span{
		render.Sp("HELP", th.Accent, outer, render.Bold),
		render.Sp(" · OpenFetch v"+version, th.Dim, outer, 0),
	}
	right := []render.Span{render.Sp("? / Esc close", th.Muted, outer, 0)}
	render.DrawCardStyled(b, x, y, w, h, th.PanelHi, outer, th.Accent2, left, right, a.border)
	ix, iy := x+1, y+1
	iw, ih := w-2, h-2
	if iw < 10 || ih < 2 {
		return
	}
	cx := render.GradientText(b, ix+1, iy, "OPENFETCH", []render.Color{th.Accent, th.Accent2, th.Accent3}, th.PanelHi, render.Bold)
	b.TextMax(cx+1, iy, iw-4, "— fastfetch, reimagined with a live 3D stage", th.Dim, th.PanelHi, 0)
	row := iy + 1
	if row < iy+ih {
		for xx := ix + 1; xx < ix+iw-1; xx++ {
			b.Set(xx, row, '─', th.Border, th.PanelHi, 0)
		}
	}
	row++
	if row < iy+ih {
		b.TextMax(ix+1, row, iw-2, "Config, custom themes and plugins live in ~/.config/openfetch.", th.Muted, th.PanelHi, 0)
	}
	row += 2 // blank line

	drawItem := func(baseX, baseY, width int, it helpItem) {
		if width <= 2 {
			return
		}
		if it.header != "" {
			b.Set(baseX, baseY, '▎', th.Accent2, th.PanelHi, 0)
			b.TextMax(baseX+2, baseY, width-2, it.header, th.Muted, th.PanelHi, render.Bold)
			return
		}
		if it.text != "" {
			b.TextMax(baseX, baseY, width, it.text, th.Dim, th.PanelHi, 0)
			return
		}
		keyW := 8
		if width < keyW+4 {
			return
		}
		b.Text(baseX, baseY, render.Truncate(it.key, keyW-1), th.Accent, th.PanelHi, render.Bold)
		b.TextMax(baseX+keyW, baseY, width-keyW, it.desc, th.Text, th.PanelHi, 0)
	}
	if twoCol {
		colW := (iw - 3) / 2
		rightX := ix + 1 + colW + 2
		for _, r := range rows {
			if row >= iy+ih {
				break
			}
			if r.hasLeft {
				drawItem(ix+1, row, colW, r.left)
			}
			if r.hasRight {
				drawItem(rightX, row, iw-colW-3, r.right)
			}
			row++
		}
	} else {
		for _, r := range rows {
			if row >= iy+ih {
				break
			}
			drawItem(ix+1, row, iw-2, r.left)
			row++
		}
	}
}

func (a *App) drawPluginsModal(b *render.Buffer) {
	th := a.th
	w := minInt(104, a.width-6)
	if w < 40 {
		w = maxInt(20, a.width-4)
	}
	shown := a.plugins
	maxList := 10
	if len(shown) > maxList {
		shown = shown[:maxList]
	}
	overflow := 0
	if len(a.plugins) > len(shown) {
		overflow = 1
	}
	h := 11 + len(shown) + overflow
	if len(a.plugins) == 0 {
		h = 17
	}
	if h > a.height-2 {
		h = a.height - 2
	}
	x, y, w, h := a.modalRect(w, h)
	a.modalX, a.modalY, a.modalW, a.modalH = x, y, w, h
	outer := th.Bg
	b.Dim(0.28)
	enabled := 0
	for _, ps := range a.plugins {
		if !ps.Disabled && ps.Manifest.IsEnabled() {
			enabled++
		}
	}
	left := []render.Span{
		render.Sp("PLUGINS", th.Accent, outer, render.Bold),
		render.Sp(fmt.Sprintf(" · %d loaded, %d enabled", len(a.plugins), enabled), th.Dim, outer, 0),
	}
	right := []render.Span{render.Sp("R refresh · G / Esc close", th.Muted, outer, 0)}
	render.DrawCardStyled(b, x, y, w, h, th.PanelHi, outer, th.Accent2, left, right, a.border)
	ix, iy := x+1, y+1
	iw, ih := w-2, h-2
	if iw < 20 || ih < 3 {
		return
	}
	row := iy + 1
	// table header
	nameW := 16
	verW := 8
	statusW := 12
	intW := 8
	descW := iw - 2 - nameW - verW - statusW - intW
	if descW < 8 {
		nameW = 12
		verW = 0
		statusW = 10
		intW = 6
		descW = iw - 2 - nameW - statusW - intW
	}
	if descW < 4 {
		descW = 4
	}
	drawTableRow := func(yy int, name, ver, status, interval, desc string, statusColor, nameColor, descColor render.Color, boldName bool) {
		cx := ix + 1
		attr := render.Attr(0)
		if boldName {
			attr = render.Bold
		}
		cx = b.TextMax(cx, yy, nameW, name, nameColor, th.PanelHi, attr)
		cx = ix + 1 + nameW
		if verW > 0 {
			b.TextMax(cx, yy, verW, ver, th.Dim, th.PanelHi, 0)
			cx += verW
		}
		b.TextMax(cx, yy, statusW, status, statusColor, th.PanelHi, 0)
		cx += statusW
		b.TextMax(cx, yy, intW, interval, th.Dim, th.PanelHi, 0)
		cx += intW
		b.TextMax(cx, yy, descW, desc, descColor, th.PanelHi, 0)
	}
	drawTableRow(row, "NAME", "VER", "STATUS", "EVERY", "DESCRIPTION", th.Muted, th.Muted, th.Muted, false)
	row++
	if len(a.plugins) == 0 {
		b.TextMax(ix+1, row, iw-2, "No plugins found yet.", th.Text, th.PanelHi, render.Bold)
		row += 2
		b.TextMax(ix+1, row, iw-2, "Create ~/.config/openfetch/plugins/<name>/plugin.json with:", th.Dim, th.PanelHi, 0)
		row++
		b.TextMax(ix+1, row, iw-2, `{ "name": "hello", "command": "./run.sh", "interval": 60 }`, th.Accent, th.PanelHi, 0)
		row++
		b.TextMax(ix+1, row, iw-2, "run.sh receives system info JSON on stdin and prints \"Label: Value\" or JSON.", th.Dim, th.PanelHi, 0)
		row++
		b.TextMax(ix+1, row, iw-2, "Or run: openfetch --init-config  to scaffold an example plugin.", th.Muted, th.PanelHi, 0)
		row++
	} else {
		for _, ps := range shown {
			if row >= iy+ih-4 {
				break
			}
			status := "○ waiting"
			scol := th.Muted
			switch {
			case ps.Disabled || !ps.Manifest.IsEnabled():
				status = "○ disabled"
				scol = th.Muted
			case ps.Running:
				status = "◐ running"
				scol = th.Accent
			case ps.RunCount > 0 && ps.Result.Err != nil:
				status = "● error"
				scol = th.Bad
			case ps.RunCount > 0 && len(ps.Result.Items) == 0:
				status = "○ empty"
				scol = th.Dim
			case ps.RunCount > 0:
				status = fmt.Sprintf("● ok %dms", ps.Result.Duration.Milliseconds())
				scol = th.Good
			}
			interval := "once"
			if ps.Manifest.Interval > 0 {
				interval = fmt.Sprintf("%ds", ps.Manifest.Interval)
			}
			ver := ps.Manifest.Version
			if ps.Manifest.Enabled != nil && !*ps.Manifest.Enabled {
				ver = "off"
			}
			desc := ps.Manifest.Description
			if ps.RunCount > 0 && ps.Result.Err != nil {
				desc = "error: " + ps.Result.Err.Error()
			}
			drawTableRow(row, ps.Manifest.Name, ver, status, interval, desc, scol, th.Text, th.Dim, true)
			row++
		}
		if len(a.plugins) > len(shown) {
			b.TextMax(ix+1, row, iw-2, fmt.Sprintf("… and %d more plugins", len(a.plugins)-len(shown)), th.Muted, th.PanelHi, 0)
			row++
		}
		row++
	}
	// footer
	if row < iy+ih {
		b.Set(ix+1, row, '▎', th.Accent2, th.PanelHi, 0)
		b.TextMax(ix+3, row, iw-5, "HOW PLUGINS WORK", th.Muted, th.PanelHi, render.Bold)
		row++
	}
	notes := []string{
		"Each plugin is a folder in ~/.config/openfetch/plugins with plugin.json:",
		"name, command, interval (seconds, 0 = once), timeout_ms, description.",
		"Stdin: JSON system snapshot. Stdout: \"Label: Value\" lines or {\"items\":[…]}.",
		"Disable a plugin in its manifest (\"enabled\": false) or in config.json.",
		"Plugins directory: " + a.pluginDirDisplay(),
	}
	for _, n := range notes {
		if row >= iy+ih {
			break
		}
		b.TextMax(ix+1, row, iw-2, n, th.Dim, th.PanelHi, 0)
		row++
	}
}

func (a *App) drawLoadingModal(b *render.Buffer) {
	th := a.th
	w, h := 66, 8
	x, y, w, h := a.modalRect(w, h)
	a.modalX, a.modalY, a.modalW, a.modalH = x, y, w, h
	outer := th.Bg
	b.Dim(0.28)
	left := []render.Span{
		render.Sp("LOADING MEDIA", th.Accent, outer, render.Bold),
		render.Sp(" · "+a.loading.Kind, th.Dim, outer, 0),
	}
	right := []render.Span{render.Sp("Esc cancel", th.Muted, outer, 0)}
	render.DrawCardStyled(b, x, y, w, h, th.PanelHi, outer, th.Accent2, left, right, a.border)
	ix, iy := x+1, y+1
	iw, ih := w-2, h-2
	if iw < 10 || ih < 2 {
		return
	}
	spinner := []string{"|", "/", "-", "\\"}[int(a.now.UnixMilli()/90)%4]
	line := iy + 2
	sx := ix + (iw-render.RuneLen(a.loading.Name)-6)/2
	if sx < ix+1 {
		sx = ix + 1
	}
	cx := b.Text(sx, line, spinner, th.Accent, th.PanelHi, render.Bold)
	cx = b.Text(cx+1, line, render.Truncate(a.loading.Name, iw-12), th.Text, th.PanelHi, render.Bold)
	b.Text(cx, line, " ...", th.Muted, th.PanelHi, 0)
	stageText := "Probing media with ffprobe"
	if a.loading.Stage == "decode" {
		stageText = "Decoding media with ffmpeg"
	} else if a.loading.Stage == "video" {
		stageText = "Spawning video decoder"
	}
	sub := stageText + strings.Repeat(".", int(a.now.UnixMilli()/350)%4)
	b.TextCenter(ix, line+2, iw, sub, th.Dim, th.PanelHi, 0)
}

type toastItem struct {
	text    string
	kind    int // 0 info, 1 success, 2 error
	expires time.Time
}

func (a *App) drawToasts(b *render.Buffer, L layout) {
	now := a.now
	// newest toast
	var live *toastItem
	for i := range a.toasts {
		if now.Before(a.toasts[i].expires) {
			live = &a.toasts[i]
		}
	}
	if live == nil {
		return
	}
	th := a.th
	// header slot or floating pill
	if L.zen {
		text := render.Truncate(live.text, maxInt(10, a.width-10))
		tw := render.RuneLen(text) + 5
		tx := (a.width - tw) / 2
		if tx < 1 {
			tx = 1
		}
		if a.height > 0 {
			a.drawToastAt(b, tx, 0, tw, text, live.kind, th)
		}
		return
	}
	tx, ty := -1, -1
	if L.W >= 122 {
		start := L.mx + 54
		end := L.mx + L.contentW - 44
		avail := end - start
		if avail >= 14 {
			text := render.Truncate(live.text, avail-5)
			tw := render.RuneLen(text) + 5
			tx = start + (avail-tw)/2
			ty = L.headerY
			if tx < start {
				tx = start
			}
			a.drawToastAt(b, tx, ty, tw, text, live.kind, th)
			return
		}
	}
	text := render.Truncate(live.text, maxInt(10, a.width-14))
	tw := render.RuneLen(text) + 5
	tx = a.width - L.mx - tw
	if tx < 1 {
		tx = 1
	}
	ty = L.footerY - 2
	if ty < 0 {
		ty = 0
	}
	if ty >= b.H {
		return
	}
	a.drawToastAt(b, tx, ty, tw, text, live.kind, th)
}

func (a *App) drawToastAt(b *render.Buffer, tx, ty, tw int, text string, kind int, th theme.Theme) {
	accent := th.Accent
	icon := '●'
	switch kind {
	case 1:
		accent = th.Good
		icon = '✓'
	case 2:
		accent = th.Bad
		icon = '!'
	}
	bg := th.PanelHi
	b.Fill(tx, ty, tw, 1, ' ', th.Text, bg, 0)
	b.Set(tx, ty, '▎', accent, bg, 0)
	b.Set(tx+2, ty, icon, accent, bg, render.Bold)
	b.TextMax(tx+4, ty, tw-5, text, th.Text, bg, 0)
}
