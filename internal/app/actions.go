package app

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"openfetch/internal/media"
	"openfetch/internal/plugin"
	"openfetch/internal/theme"
)

type MediaState struct {
	Meta   media.Meta
	Photo  *media.Frame
	Player *media.Player
}

type ModalKind int

const (
	ModalNone ModalKind = iota
	ModalInput
	ModalHelp
	ModalPlugins
	ModalLoading
)

type InputState struct {
	Text   []rune
	Cursor int
	Err    string
}

type LoadingState struct {
	Name  string
	Kind  string
	Stage string
}

type loadResult struct {
	seq int
	ms  *MediaState
	err error
}

type PluginState struct {
	Manifest plugin.Manifest
	Result   plugin.Result
	LastRun  time.Time
	Running  bool
	NextRun  time.Time
	RunCount int
	Disabled bool
}

type pluginEvent struct {
	Name string
	Res  plugin.Result
}

// ---------------------------------------------------------------------------
// Config persistence helpers

func (a *App) saveConfig() {
	if a.noSave {
		return
	}
	a.cfg.Theme = a.th.Key
	a.cfg.Border = a.border.Key()
	a.cfg.Compact = a.compact
	a.cfg.Speed = a.speed
	a.cfg.MediaCube = a.cube
	_ = a.cfg.Save(a.cfgPath)
}

// ---------------------------------------------------------------------------
// Themes & logos

func (a *App) applyThemeIndex(idx int, persist bool) {
	if len(a.themes) == 0 {
		return
	}
	idx %= len(a.themes)
	if idx < 0 {
		idx += len(a.themes)
	}
	a.themeIdx = idx
	th := a.themes[idx]
	if a.opts.Accent != "" {
		th = theme.ApplyAccent(th, a.opts.Accent)
	}
	a.th = th
	a.scene.Th = th
	if persist {
		a.cfg.Theme = th.Key
		if !a.noSave {
			_ = a.cfg.Save(a.cfgPath)
		}
	}
}

func (a *App) nextTheme(delta int) {
	if len(a.themes) == 0 {
		return
	}
	a.applyThemeIndex(a.themeIdx+delta, true)
	// Switching theme is also a nice moment to refresh plugin accents by
	// letting interval-based plugins pick it up on their next run.
	a.pushToast("Theme → "+a.th.Name, 0)
}

func (a *App) currentLogoKey() string {
	if len(a.logos) == 0 {
		return "openfetch"
	}
	if a.logoIdx < 0 {
		a.logoIdx = 0
	}
	if a.logoIdx >= len(a.logos) {
		a.logoIdx = 0
	}
	return a.logos[a.logoIdx]
}

func (a *App) cycleLogo(delta int) {
	if len(a.logos) == 0 {
		return
	}
	a.logoIdx = (a.logoIdx + delta) % len(a.logos)
	if a.logoIdx < 0 {
		a.logoIdx += len(a.logos)
	}
	if a.cube {
		a.cube = false
	}
	key := a.currentLogoKey()
	label := "OpenFetch Monogram"
	saveVal := key
	switch key {
	case "arch":
		label = "Arch Emblem"
	case "custom":
		label = filepath.Base(a.customLogoPath)
		saveVal = a.customLogoPath
	}
	a.cfg.Logo = saveVal
	if !a.noSave {
		a.cfg.MediaCube = false
		_ = a.cfg.Save(a.cfgPath)
	}
	a.pushToast("Logo → "+label, 0)
}

// setupLogo resolves the configured logo (builtin name or image path).
func (a *App) setupLogo(requested string) {
	a.logos = []string{"openfetch", "arch"}
	a.logoIdx = 0
	req := strings.TrimSpace(requested)
	if req == "" {
		req = "openfetch"
	}
	switch strings.ToLower(req) {
	case "openfetch", "default", "of":
		a.logoIdx = 0
		return
	case "arch":
		a.logoIdx = 1
		return
	}
	// Treat anything else as a custom image path.
	path := expandPath(req)
	meta, err := media.Probe(path)
	if err == nil && meta.IsVideo {
		err = errors.New("custom logo must be a still image")
	}
	if err == nil && !meta.IsVideo {
		var fr *media.Frame
		fr, err = media.DecodeImage(meta)
		if err == nil {
			a.customLogo = fr
			a.customLogoPath = meta.Path
			a.logos = append(a.logos, "custom")
			a.logoIdx = 2
			return
		}
	}
	if err != nil {
		a.initialErrors = append(a.initialErrors, "Logo: "+err.Error())
	}
	a.logoIdx = 0
}

// ---------------------------------------------------------------------------
// Plugins

func (a *App) startDuePlugins(now time.Time) {
	for _, ps := range a.plugins {
		if ps.Disabled || ps.Running {
			continue
		}
		due := false
		if ps.RunCount == 0 {
			due = ps.NextRun.IsZero() || !now.Before(ps.NextRun)
		} else if !ps.NextRun.IsZero() && !now.Before(ps.NextRun) {
			due = true
		}
		if !due {
			continue
		}
		a.startPlugin(ps, now)
	}
}

func (a *App) startPlugin(ps *PluginState, now time.Time) {
	ps.Running = true
	if ps.Manifest.Interval > 0 {
		ps.NextRun = now.Add(time.Duration(ps.Manifest.Interval) * time.Second)
	} else {
		ps.NextRun = time.Time{}
	}
	stdin := plugin.BuildContext(a.info, a.th.Key)
	m := ps.Manifest
	themeName := a.th.Key
	go func() {
		res := plugin.Run(m, stdin, themeName)
		select {
		case a.pluginCh <- pluginEvent{Name: m.Name, Res: res}:
		default:
		}
	}()
}

func (a *App) handlePluginEvent(ev pluginEvent) {
	for _, ps := range a.plugins {
		if ps.Manifest.Name == ev.Name {
			ps.Running = false
			ps.Result = ev.Res
			ps.LastRun = ev.Res.Updated
			ps.RunCount++
			if ps.Manifest.Interval > 0 && ps.NextRun.IsZero() {
				ps.NextRun = a.now.Add(time.Duration(ps.Manifest.Interval) * time.Second)
			}
			return
		}
	}
}

func (a *App) refreshPluginsNow() {
	for _, ps := range a.plugins {
		if ps.Disabled || ps.Running {
			continue
		}
		ps.NextRun = a.now
		if ps.RunCount == 0 {
			ps.NextRun = time.Time{}
		}
	}
}

func (a *App) pluginDirDisplay() string {
	return filepath.Join("~/.config/openfetch/plugins")
}

// ---------------------------------------------------------------------------
// Media loading

func (a *App) pushToast(text string, kind int) {
	dur := 2200 * time.Millisecond
	if kind == 2 {
		dur = 3800 * time.Millisecond
	}
	a.toasts = append(a.toasts, toastItem{text: text, kind: kind, expires: a.now.Add(dur)})
	if len(a.toasts) > 4 {
		a.toasts = a.toasts[len(a.toasts)-4:]
	}
}

func (a *App) openInputModal() {
	a.modalKind = ModalInput
	a.input = InputState{}
}

func expandPath(p string) string {
	p = strings.TrimSpace(p)
	if i := strings.IndexAny(p, "\r\n"); i >= 0 {
		p = strings.TrimSpace(p[:i])
	}
	if strings.HasPrefix(p, "file://") {
		if u, err := url.Parse(p); err == nil {
			if u.Path != "" {
				p = u.Path
			}
		}
	}
	// Strip matching surrounding quotes.
	if len(p) >= 2 {
		if (p[0] == '"' && p[len(p)-1] == '"') || (p[0] == '\'' && p[len(p)-1] == '\'') {
			p = p[1 : len(p)-1]
		}
	}
	// Undo shell-style backslash escapes from drag & drop.
	var sb strings.Builder
	for i := 0; i < len(p); i++ {
		if p[i] == '\\' && i+1 < len(p) {
			next := p[i+1]
			if next == ' ' || next == '\'' || next == '"' || next == '\\' || next == '(' || next == ')' || next == '[' || next == ']' {
				sb.WriteByte(next)
				i++
				continue
			}
		}
		sb.WriteByte(p[i])
	}
	p = sb.String()
	p = strings.TrimSpace(p)
	if p == "~" {
		if h, err := os.UserHomeDir(); err == nil {
			return h
		}
	}
	if strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, p[2:])
		}
	}
	return p
}

// startMediaLoad validates a raw path and begins asynchronous loading.
func (a *App) startMediaLoad(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("Enter a path to a photo or video")
	}
	path := expandPath(raw)
	st, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return errors.New("File not found: " + path)
		}
		return errors.New("Cannot access file: " + err.Error())
	}
	if st.IsDir() {
		return errors.New("That is a folder — enter a path to a media file")
	}
	if st.Size() == 0 {
		return errors.New("File is empty")
	}
	abs, _ := filepath.Abs(path)
	name := filepath.Base(abs)
	ext := strings.ToLower(filepath.Ext(abs))
	if ext == ".gif" || ext == ".apng" {
		a.loading = &LoadingState{Name: name, Kind: "animated image", Stage: "probe"}
	} else {
		a.loading = &LoadingState{Name: name, Kind: "photo / video", Stage: "probe"}
	}
	a.modalKind = ModalLoading
	a.loadSeq++
	seq := a.loadSeq
	go func() {
		meta, err := media.Probe(abs)
		if err != nil {
			a.loadCh <- loadResult{seq: seq, err: err}
			return
		}
		if meta.IsVideo {
			pl, err := media.NewVideoPlayer(meta)
			if err != nil {
				a.loadCh <- loadResult{seq: seq, err: err}
				return
			}
			if err := pl.WaitReady(8 * time.Second); err != nil {
				pl.Close()
				a.loadCh <- loadResult{seq: seq, err: err}
				return
			}
			a.loadCh <- loadResult{seq: seq, ms: &MediaState{Meta: meta, Player: pl}}
			return
		}
		fr, err := media.DecodeImage(meta)
		if err != nil {
			a.loadCh <- loadResult{seq: seq, err: err}
			return
		}
		a.loadCh <- loadResult{seq: seq, ms: &MediaState{Meta: meta, Photo: fr}}
	}()
	return nil
}

func (a *App) submitInput() {
	if err := a.startMediaLoad(string(a.input.Text)); err != nil {
		a.input.Err = err.Error()
	}
}

func (a *App) handleLoadResult(res loadResult) {
	if res.seq != a.loadSeq {
		if res.ms != nil {
			res.ms.Close()
		}
		return
	}
	a.modalKind = ModalNone
	a.loading = nil
	if res.err != nil {
		a.pushToast("Media error: "+shortErr(res.err.Error()), 2)
		return
	}
	old := a.ms
	a.ms = res.ms
	if old != nil {
		old.Close()
	}
	a.view = viewMedia
	a.pushToast("Loaded "+res.ms.Meta.Name, 1)
}

func shortErr(s string) string {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > 64 {
		s = string([]rune(s)[:63]) + "…"
	}
	return s
}

func (a *App) closeMedia() {
	if a.ms == nil {
		return
	}
	a.ms.Close()
	a.ms = nil
	a.view = viewSystem
	a.pushToast("Media closed", 0)
}

// completeInputPath performs a simple shell-like path completion on Tab.
func (a *App) completeInputPath() {
	typed := string(a.input.Text[:a.input.Cursor])
	if typed == "" || strings.HasPrefix(typed, "\"") || strings.HasPrefix(typed, "'") {
		return
	}
	if strings.Contains(typed, "file://") {
		return
	}
	// Expand ~ for reading the directory, but remember to restore the prefix.
	tilde := false
	rest := typed
	if rest == "~" {
		tilde = true
		rest = "~/"
	} else if strings.HasPrefix(rest, "~/") {
		tilde = true
	}
	expanded := expandPath(rest)
	dir, base := filepath.Split(expanded)
	if dir == "" {
		dir = "."
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var matches []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, base) {
			matches = append(matches, name)
		}
	}
	if len(matches) == 0 {
		return
	}
	sort.Strings(matches)
	common := matches[0]
	for _, m := range matches[1:] {
		common = commonPrefix(common, m)
	}
	completed := common
	if len(matches) == 1 {
		full := filepath.Join(dir, matches[0])
		if st, err := os.Stat(full); err == nil && st.IsDir() {
			completed = matches[0] + "/"
		} else {
			completed = matches[0]
		}
	}
	if len(completed) <= len(base) {
		// Ambiguous with no additional common prefix; do nothing.
		return
	}
	newTyped := dir + completed
	if dir == "." && !strings.HasPrefix(typed, "./") {
		newTyped = completed
	}
	if tilde {
		if h, err := os.UserHomeDir(); err == nil {
			if strings.HasPrefix(newTyped, h+"/") {
				newTyped = "~/" + strings.TrimPrefix(newTyped, h+"/")
			} else if newTyped == h {
				newTyped = "~"
			} else if strings.HasPrefix(newTyped, h) {
				// keep absolute
			}
		}
	}
	rs := []rune(newTyped)
	// Replace the completed portion, keeping any text after the cursor.
	tail := append([]rune(nil), a.input.Text[a.input.Cursor:]...)
	a.input.Text = append(rs, tail...)
	a.input.Cursor = len(rs)
	a.input.Err = ""
}

func commonPrefix(a, b string) string {
	ra, rb := []rune(a), []rune(b)
	n := len(ra)
	if len(rb) < n {
		n = len(rb)
	}
	i := 0
	for i < n && ra[i] == rb[i] {
		i++
	}
	return string(ra[:i])
}

// formatSpeed renders the animation speed compactly ("1×", "1.25×").
func formatSpeed(s float64) string {
	if s == float64(int(s)) {
		return fmt.Sprintf("%.0f×", s)
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", s), "0"), ".") + "×"
}
