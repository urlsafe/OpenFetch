package app

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"openfetch/internal/config"
	"openfetch/internal/logo3d"
	"openfetch/internal/media"
	"openfetch/internal/plugin"
	"openfetch/internal/render"
	"openfetch/internal/sysinfo"
	"openfetch/internal/term"
	"openfetch/internal/theme"
)

// Options carries command-line overrides and startup switches.
type Options struct {
	Image        string
	Video        string
	Media        string
	Positional   string
	Logo         string
	Theme        string
	Accent       string
	FPS          int
	Speed        float64
	NoAnimations bool
	NoParticles  bool
	NoIntro      bool
	NoPlugins    bool
	PluginsDirs  []string
	ThemeDirs    []string
	Zen          bool
	Compact      bool
	Border       string
	Hide         string
	NoSave       bool
	HideFields   []string
}

const (
	viewSystem = 0
	viewMedia  = 1
)

// App holds all interactive state.
type App struct {
	opts     Options
	cfg      config.Config
	cfgPath  string
	noSave   bool
	width    int
	height   int
	screen   *render.Screen
	buf      *render.Buffer
	outBuf   bytes.Buffer
	out      *os.File
	raw      *term.RawState
	headless bool

	info        sysinfo.Info
	cpuSampler  *sysinfo.CPUSampler
	lastRefresh time.Time

	themes   []theme.Theme
	themeIdx int
	th       theme.Theme
	hidden   map[string]bool

	scene          *logo3d.Renderer
	scenePixW      int
	scenePixH      int
	customLogo     *media.Frame
	customLogoPath string
	customLogoPix  []render.Color
	logos          []string
	logoIdx        int
	playerPix      []render.Color

	ms    *MediaState
	view  int
	cube  bool
	speed float64

	paused      bool
	simTime     float64
	lastTick    time.Time
	now         time.Time
	introStart  time.Time
	introDur    time.Duration
	introActive bool

	zen     bool
	compact bool
	border  render.BoxStyle

	modalKind ModalKind
	input     InputState
	loading   *LoadingState
	loadSeq   int
	loadCh    chan loadResult
	toasts    []toastItem

	initialErrors    []string
	startupMedia     string
	pluginLoadErrors []string

	plugins  []*PluginState
	pluginCh chan pluginEvent

	keyChunks chan []byte
	readErr   chan error
	parser    term.Parser
	winch     chan os.Signal
	termSig   chan os.Signal
	quit      bool

	fpsEMA         float64
	fpsFrames      int
	fpsWindowStart time.Time
}

// resolveDirs builds the theme/plugin search path. Later directories override
// earlier ones when names collide.
func resolveDirs(sub string, envKey string, cfgDirs, optDirs []string) []string {
	var dirs []string
	add := func(d string) {
		d = strings.TrimSpace(d)
		if d == "" {
			return
		}
		dirs = append(dirs, d)
	}
	// Executable-relative project directories (running from a source checkout).
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		d := filepath.Dir(exe)
		cand := filepath.Join(d, "..", sub)
		if st, err := os.Stat(cand); err == nil && st.IsDir() {
			add(cand)
		}
		cand = filepath.Join(d, sub)
		if st, err := os.Stat(cand); err == nil && st.IsDir() {
			add(cand)
		}
	}
	// User config directory.
	add(filepath.Join(config.Dir(), sub))
	if env := os.Getenv(envKey); env != "" {
		for _, p := range filepath.SplitList(env) {
			add(p)
		}
	}
	for _, p := range cfgDirs {
		add(p)
	}
	for _, p := range optDirs {
		for _, q := range filepath.SplitList(p) {
			add(q)
		}
	}
	// Deduplicate preserving order.
	seen := map[string]bool{}
	var out []string
	for _, d := range dirs {
		abs := d
		if a, err := filepath.Abs(d); err == nil {
			abs = a
		}
		if seen[abs] {
			continue
		}
		seen[abs] = true
		out = append(out, d)
	}
	return out
}

// newCore builds the non-terminal part of the application, shared by the TUI,
// --once and --json modes. Caller must set now/intro and channels as needed.
func newCore(opts Options, cfg config.Config, cfgPath string) *App {
	a := &App{
		opts: opts, cfg: cfg, cfgPath: cfgPath, noSave: opts.NoSave,
		width: 120, height: 36,
		loadCh:   make(chan loadResult, 4),
		pluginCh: make(chan pluginEvent, 32),
		view:     viewSystem,
		hidden:   map[string]bool{},
	}
	// Apply CLI overrides.
	if opts.Theme != "" {
		a.cfg.Theme = opts.Theme
	}
	if opts.FPS > 0 {
		a.cfg.FPS = opts.FPS
	}
	if opts.Speed > 0 {
		a.cfg.Speed = opts.Speed
	}
	if opts.Logo != "" {
		a.cfg.Logo = opts.Logo
	}
	if opts.Border != "" {
		a.cfg.Border = opts.Border
	}
	if opts.Zen {
		a.cfg.Zen = true
	}
	if opts.Compact {
		a.cfg.Compact = true
	}
	if opts.NoAnimations {
		a.cfg.Animations = false
		a.cfg.Intro = false
	}
	if opts.NoIntro {
		a.cfg.Intro = false
	}
	if opts.NoParticles {
		a.cfg.Particles = false
	}
	if opts.NoPlugins {
		a.cfg.PluginsEnabled = false
	}
	a.cfg.Normalize()
	if a.cfg.Speed < 0.25 {
		a.cfg.Speed = 0.25
	}

	a.speed = a.cfg.Speed
	a.zen = a.cfg.Zen
	a.compact = a.cfg.Compact
	a.border = render.BoxStyleFromKey(a.cfg.Border)
	a.cube = a.cfg.MediaCube
	if opts.Accent == "" && a.cfg.Accent != "" {
		a.opts.Accent = a.cfg.Accent
	}

	// Hidden info fields.
	for _, f := range a.cfg.HiddenFields {
		a.hidden[strings.ToLower(strings.TrimSpace(f))] = true
	}
	for _, f := range opts.HideFields {
		a.hidden[strings.ToLower(strings.TrimSpace(f))] = true
	}
	if opts.Hide != "" {
		for _, f := range strings.FieldsFunc(opts.Hide, func(r rune) bool { return r == ',' || r == ' ' }) {
			if f != "" {
				a.hidden[strings.ToLower(f)] = true
			}
		}
	}

	// System snapshot.
	a.info = sysinfo.Collect()
	a.cpuSampler = sysinfo.NewCPUSampler()

	// Themes: built-in + user JSON palettes (custom files may override built-ins).
	builtin := theme.All()
	a.themes = append(a.themes, builtin...)
	themeDirs := resolveDirs("themes", "OPENFETCH_THEME_DIRS", a.cfg.ThemeDirs, opts.ThemeDirs)
	if custom, errs := theme.LoadCustomDirs(themeDirs); len(custom) > 0 || len(errs) > 0 {
		for _, ct := range custom {
			if pos := theme.IndexOf(a.themes, ct.Key); pos >= 0 && pos < len(builtin) {
				a.themes[pos] = ct
			} else if pos < 0 {
				a.themes = append(a.themes, ct)
			}
		}
		for _, e := range errs {
			a.initialErrors = append(a.initialErrors, "Theme: "+e.Error())
		}
	}
	idx := theme.IndexOf(a.themes, a.cfg.Theme)
	if idx < 0 {
		a.initialErrors = append(a.initialErrors, fmt.Sprintf("Theme %q not found — using Aurora", a.cfg.Theme))
		idx = 0
	}
	a.themeIdx = idx
	a.th = a.themes[idx]
	if opts.Accent != "" || a.cfg.Accent != "" {
		a.th = theme.ApplyAccent(a.th, a.opts.Accent)
	}

	// 3D renderer and logo.
	a.scene = logo3d.New(a.th, 64, 64)
	a.setupLogo(a.cfg.Logo)

	// Plugins.
	a.loadPlugins()

	// Startup media.
	mediaPath := ""
	if opts.Image != "" {
		mediaPath = opts.Image
	}
	if opts.Video != "" {
		mediaPath = opts.Video
	}
	if opts.Media != "" {
		mediaPath = opts.Media
	}
	if mediaPath == "" {
		mediaPath = opts.Positional
	}
	a.startupMedia = mediaPath
	return a
}

func (a *App) loadPlugins() {
	disabled := map[string]bool{}
	for _, n := range a.cfg.DisabledPlugins {
		disabled[strings.ToLower(strings.TrimSpace(n))] = true
	}
	dirs := resolveDirs("plugins", "OPENFETCH_PLUGIN_DIRS", a.cfg.PluginDirs, a.opts.PluginsDirs)
	manifests, errs := plugin.Discover(dirs)
	for _, e := range errs {
		a.pluginLoadErrors = append(a.pluginLoadErrors, e.Error())
	}
	a.plugins = nil
	for _, m := range manifests {
		ps := &PluginState{Manifest: m}
		offByManifest := !m.IsEnabled()
		ps.Disabled = offByManifest || disabled[strings.ToLower(m.Name)] || !a.cfg.PluginsEnabled
		a.plugins = append(a.plugins, ps)
	}
	if len(a.pluginLoadErrors) > 0 {
		a.initialErrors = append(a.initialErrors, "Plugin: "+a.pluginLoadErrors[0])
	}
}

// initTerminal switches the TTY into raw mode, enters the alternate screen and
// prepares the screen buffer.
func (a *App) initTerminal() error {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return errors.New("OpenFetch needs an interactive terminal (use --once or --json for non-interactive output)")
	}
	raw, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		return fmt.Errorf("cannot switch terminal to raw mode: %w", err)
	}
	a.raw = raw
	a.out = os.Stdout
	w, h := term.Size()
	if w < 10 {
		w = 10
	}
	if h < 4 {
		h = 4
	}
	a.width, a.height = w, h
	a.screen = render.NewScreen(w, h)
	a.screen.Sync = true
	a.buf = render.NewBuffer(w, h, a.th.Bg)
	a.headless = false
	a.keyChunks = make(chan []byte, 64)
	a.readErr = make(chan error, 1)
	a.winch = make(chan os.Signal, 2)
	a.termSig = make(chan os.Signal, 2)
	signal.Notify(a.winch, syscall.SIGWINCH)
	signal.Notify(a.termSig, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	// Alternate screen, hidden cursor, bracketed paste, clear and title.
	_, _ = a.out.WriteString("\x1b[?1049h\x1b[?25l\x1b[?2004h\x1b[2J\x1b[H\x1b]0;OpenFetch — 3D System Dashboard\x07")
	return nil
}

func (a *App) cleanup() {
	if a.ms != nil {
		a.ms.Close()
		a.ms = nil
	}
	if a.out != nil {
		_, _ = a.out.WriteString("\x1b[0m\x1b[?2004l\x1b[?25h\x1b[?1049l")
	}
	if a.raw != nil {
		a.raw.Restore()
		a.raw = nil
	}
}

func readInputLoop(chunks chan<- []byte, errs chan<- error) {
	buf := make([]byte, 2048)
	for {
		n, err := os.Stdin.Read(buf)
		if n > 0 {
			b := make([]byte, n)
			copy(b, buf[:n])
			chunks <- b
		}
		if err != nil {
			errs <- err
			return
		}
	}
}

// RunInteractive starts the full-screen TUI event loop.
func RunInteractive(opts Options, cfg config.Config, cfgPath string) error {
	a := newCore(opts, cfg, cfgPath)
	if err := a.initTerminal(); err != nil {
		return err
	}
	defer a.cleanup()

	now := time.Now()
	a.now = now
	a.introStart = now
	a.introDur = 950 * time.Millisecond
	a.introActive = a.cfg.Animations && a.cfg.Intro
	a.lastTick = now
	a.lastRefresh = now
	a.fpsWindowStart = now

	// Startup diagnostics as slightly longer-lived toasts.
	for _, e := range a.initialErrors {
		a.toasts = append(a.toasts, toastItem{text: e, kind: 2, expires: now.Add(7 * time.Second)})
	}
	if a.cfg.PluginsEnabled {
		a.startDuePlugins(now)
	}
	if a.startupMedia != "" {
		if err := a.startMediaLoad(a.startupMedia); err != nil {
			a.pushToast("Media error: "+shortErr(err.Error()), 2)
		}
	}

	go readInputLoop(a.keyChunks, a.readErr)
	a.tick(now, true)

	interval := time.Second / time.Duration(a.cfg.FPS)
	if interval <= 0 {
		interval = time.Second / 30
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for !a.quit {
		select {
		case chunk := <-a.keyChunks:
			keys := a.parser.Feed(chunk, time.Now())
			for _, k := range keys {
				if a.quit {
					break
				}
				a.handleKey(k)
			}
			if !a.quit {
				a.tick(time.Now(), false)
			}
		case <-ticker.C:
			a.tick(time.Now(), true)
		case res := <-a.loadCh:
			a.handleLoadResult(res)
			if !a.quit {
				a.tick(time.Now(), false)
			}
		case ev := <-a.pluginCh:
			a.handlePluginEvent(ev)
			if !a.quit {
				a.tick(time.Now(), false)
			}
		case <-a.readErr:
			a.quit = true
		case <-a.winch:
			a.handleResize()
			if !a.quit {
				a.tick(time.Now(), false)
			}
		case <-a.termSig:
			a.quit = true
		}
	}
	return nil
}

func (a *App) handleResize() {
	w, h := term.Size()
	if w < 10 {
		w = 10
	}
	if h < 4 {
		h = 4
	}
	a.width, a.height = w, h
	if a.screen != nil {
		a.screen.Resize(w, h)
		a.screen.Invalidate()
	}
	a.buf = render.NewBuffer(w, h, a.th.Bg)
	a.scenePixW, a.scenePixH = 0, 0
	a.customLogoPix = nil
	a.playerPix = nil
	if a.out != nil {
		_, _ = a.out.WriteString("\x1b[2J\x1b[H")
	}
}

// tick advances animation time, refreshes dynamic data and renders a frame.
func (a *App) tick(now time.Time, countFrame bool) {
	dt := now.Sub(a.lastTick).Seconds()
	if dt < 0 {
		dt = 0
	}
	if dt > 0.25 {
		dt = 0.25
	}
	a.lastTick = now
	a.now = now
	if !a.paused {
		a.simTime += dt * a.speed
	}
	if a.introActive && now.Sub(a.introStart) >= a.introDur+80*time.Millisecond {
		a.introActive = false
	}

	// Flush a pending Escape key.
	for _, k := range a.parser.Flush(now) {
		if a.quit {
			break
		}
		a.handleKey(k)
	}
	if a.quit {
		return
	}

	// Drain media frames.
	if a.ms != nil && a.ms.Player != nil {
		if !a.ms.Player.Paused() {
			a.ms.Player.Drain()
		}
		select {
		case err := <-a.ms.Player.Errors():
			a.pushToast("Video error: "+shortErr(err.Error()), 2)
		default:
		}
	}

	// Refresh dynamic system info about once a second.
	if now.Sub(a.lastRefresh) >= time.Second {
		a.info.RefreshDynamic(a.cpuSampler)
		a.lastRefresh = now
	}
	if a.cfg.PluginsEnabled {
		a.startDuePlugins(now)
	}

	// Expire old toasts.
	if len(a.toasts) > 0 {
		kept := a.toasts[:0]
		for _, t := range a.toasts {
			if now.Before(t.expires) {
				kept = append(kept, t)
			}
		}
		a.toasts = kept
	}

	a.render(now, countFrame)
}

func (a *App) displayFPS() string {
	f := a.cfg.FPS
	if a.fpsEMA >= 1 {
		f = int(math.Round(a.fpsEMA))
	}
	if f < 1 {
		f = a.cfg.FPS
	}
	return strconv.Itoa(f)
}

// render composes the frame and writes the screen diff.
func (a *App) render(now time.Time, countFrame bool) {
	if a.buf == nil || a.screen == nil {
		return
	}
	W, H := a.width, a.height
	a.buf.Clear(a.th.Bg)
	if W < 36 || H < 9 {
		msg := "OpenFetch needs at least 36x9 cells — please resize the terminal"
		a.buf.TextMax(0, 0, maxInt(8, W-1), msg, a.th.Text, a.th.Bg, 0)
	} else {
		L := a.computeLayout(W, H)
		switch {
		case a.zen:
			a.drawZenView(a.buf, L)
		case a.view == viewMedia && a.ms != nil:
			a.drawMediaView(a.buf, L)
		default:
			a.drawSystemView(a.buf, L)
		}
		switch a.modalKind {
		case ModalInput:
			a.drawInputModal(a.buf)
		case ModalHelp:
			a.drawHelpModal(a.buf)
		case ModalPlugins:
			a.drawPluginsModal(a.buf)
		case ModalLoading:
			a.drawLoadingModal(a.buf)
		}
		// Draw toasts using the layout's footer position.
		a.drawToasts(a.buf, L)
	}
	a.outBuf.Reset()
	a.screen.Draw(a.buf, &a.outBuf)
	if a.outBuf.Len() > 0 && a.out != nil {
		_, _ = a.out.Write(a.outBuf.Bytes())
	}
	if countFrame {
		a.fpsFrames++
		elapsed := now.Sub(a.fpsWindowStart).Seconds()
		if elapsed >= 0.5 {
			inst := float64(a.fpsFrames) / elapsed
			if a.fpsEMA <= 0 {
				a.fpsEMA = inst
			} else {
				a.fpsEMA = a.fpsEMA*0.45 + inst*0.55
			}
			a.fpsFrames = 0
			a.fpsWindowStart = now
		}
	}
}

// ---------------------------------------------------------------------------
// Key handling

func (a *App) handleKey(k term.Key) {
	if a.modalKind != ModalNone {
		a.handleModalKey(k)
		return
	}
	switch k.Type {
	case term.KeyCtrlC:
		a.quit = true
	case term.KeyEsc:
		if a.zen {
			a.zen = false
			a.pushToast("Focus mode off", 0)
		}
	case term.KeyTab, term.KeyShiftTab:
		a.toggleView()
	case term.KeyLeft, term.KeyRight:
		delta := -5.0
		if k.Type == term.KeyRight {
			delta = 5.0
		}
		if a.ms != nil && a.ms.Player != nil && (a.view == viewMedia || a.cube) {
			a.ms.Player.SeekBy(delta)
			if a.cube && a.view != viewMedia {
				a.pushToast(fmt.Sprintf("Seek %+ds", int(delta)), 0)
			}
		} else if a.paused {
			// While paused, arrows scrub the 3D rotation.
			a.simTime += (delta / 5.0) * 0.22
		}
	case term.KeyBackspace, term.KeyDelete:
		if a.ms != nil {
			a.closeMedia()
		}
	case term.KeyRune:
		switch k.Rune {
		case 'q', 'Q':
			a.quit = true
		case 'p', 'P':
			a.openInputModal()
		case '?':
			a.modalKind = ModalHelp
		case 'g', 'G':
			a.modalKind = ModalPlugins
		case 't':
			a.nextTheme(1)
		case 'T':
			a.nextTheme(-1)
		case 'l', 'L':
			if k.Rune == 'l' {
				a.cycleLogo(1)
			} else {
				a.cycleLogo(-1)
			}
		case 'm', 'M':
			a.toggleCube()
		case ' ':
			a.togglePause()
		case 'x', 'X':
			a.closeMedia()
		case 'f', 'F':
			a.zen = !a.zen
			if a.zen {
				a.pushToast("Focus mode — press F or Esc to exit", 0)
			} else {
				a.pushToast("Focus mode off", 0)
			}
		case 'b', 'B':
			a.border = a.border.Next()
			a.cfg.Border = a.border.Key()
			a.saveConfig()
			a.pushToast("Border → "+strings.ToUpper(a.border.Key()[:1])+a.border.Key()[1:], 0)
		case 's', 'S':
			a.cfg.Particles = !a.cfg.Particles
			a.saveConfig()
			if a.cfg.Particles {
				a.pushToast("Particles ON", 0)
			} else {
				a.pushToast("Particles OFF", 0)
			}
		case 'i', 'I':
			a.compact = !a.compact
			a.cfg.Compact = a.compact
			a.saveConfig()
			if a.compact {
				a.pushToast("Info density → Compact", 0)
			} else {
				a.pushToast("Info density → Full", 0)
			}
		case '+', '=':
			a.changeSpeed(1.25)
		case '-', '_':
			a.changeSpeed(1 / 1.25)
		case 'r', 'R':
			if a.ms != nil && a.ms.Player != nil {
				a.ms.Player.Restart()
				a.pushToast("Video restarted", 0)
			}
		}
	}
}

func (a *App) toggleView() {
	if a.ms == nil {
		if a.view == viewMedia {
			a.view = viewSystem
			return
		}
		a.openInputModal()
		return
	}
	if a.view == viewMedia {
		a.view = viewSystem
	} else {
		a.view = viewMedia
	}
}

func (a *App) toggleCube() {
	if a.ms == nil {
		a.openInputModal()
		return
	}
	a.cube = !a.cube
	a.saveConfig()
	if a.cube {
		a.pushToast("3D HoloCube ON — press M to return to the logo", 0)
	} else {
		a.pushToast("Logo restored", 0)
	}
}

func (a *App) togglePause() {
	if a.ms != nil && a.ms.Player != nil && (a.view == viewMedia || a.cube) {
		a.ms.Player.TogglePause()
		if a.ms.Player.Paused() {
			a.pushToast("Playback paused", 0)
		} else {
			a.pushToast("Playback resumed", 0)
		}
		return
	}
	a.paused = !a.paused
	if a.paused {
		a.pushToast("Animation paused — ←/→ scrubs rotation", 0)
	} else {
		a.pushToast("Animation resumed", 0)
	}
}

func (a *App) changeSpeed(factor float64) {
	s := a.speed * factor
	if s > 4 {
		s = 4
	}
	if s < 0.25 {
		s = 0.25
	}
	a.speed = math.Round(s*100) / 100
	a.cfg.Speed = a.speed
	a.saveConfig()
	a.pushToast("Animation speed → "+formatSpeed(a.speed), 0)
}

func (a *App) handleModalKey(k term.Key) {
	switch a.modalKind {
	case ModalLoading:
		if k.Type == term.KeyEsc || k.Type == term.KeyCtrlC {
			a.loadSeq++
			a.modalKind = ModalNone
			a.loading = nil
			a.pushToast("Loading cancelled", 0)
		}
		return
	case ModalHelp:
		if k.Type == term.KeyEsc || k.Type == term.KeyCtrlC || k.Type == term.KeyEnter {
			a.modalKind = ModalNone
			return
		}
		if k.Type == term.KeyRune && (k.Rune == 'q' || k.Rune == 'Q' || k.Rune == '?') {
			a.modalKind = ModalNone
		}
		return
	case ModalPlugins:
		if k.Type == term.KeyEsc || k.Type == term.KeyCtrlC || k.Type == term.KeyEnter {
			a.modalKind = ModalNone
			return
		}
		if k.Type == term.KeyRune {
			switch k.Rune {
			case 'q', 'Q', 'g', 'G':
				a.modalKind = ModalNone
			case 'r', 'R':
				a.refreshPluginsNow()
				a.startDuePlugins(a.now)
				a.pushToast("Refreshing plugins…", 0)
			}
		}
		return
	case ModalInput:
		a.handleInputKey(k)
		return
	}
}

func (a *App) handleInputKey(k term.Key) {
	editing := false
	switch k.Type {
	case term.KeyEnter:
		a.submitInput()
		return
	case term.KeyEsc, term.KeyCtrlC:
		a.modalKind = ModalNone
		return
	case term.KeyTab:
		a.completeInputPath()
		return
	case term.KeyBackspace:
		if a.input.Cursor > 0 {
			i := a.input.Cursor
			a.input.Text = append(a.input.Text[:i-1], a.input.Text[i:]...)
			a.input.Cursor--
			editing = true
		}
	case term.KeyDelete:
		if a.input.Cursor < len(a.input.Text) {
			i := a.input.Cursor
			a.input.Text = append(a.input.Text[:i], a.input.Text[i+1:]...)
			editing = true
		}
	case term.KeyLeft:
		if a.input.Cursor > 0 {
			a.input.Cursor--
		}
	case term.KeyRight:
		if a.input.Cursor < len(a.input.Text) {
			a.input.Cursor++
		}
	case term.KeyHome:
		a.input.Cursor = 0
	case term.KeyEnd:
		a.input.Cursor = len(a.input.Text)
	case term.KeyCtrlU:
		a.input.Text = a.input.Text[:0]
		a.input.Cursor = 0
		editing = true
	case term.KeyCtrlW:
		i := a.input.Cursor
		for i > 0 && a.input.Text[i-1] == ' ' {
			i--
		}
		for i > 0 && a.input.Text[i-1] != ' ' {
			i--
		}
		a.input.Text = append(a.input.Text[:i], a.input.Text[a.input.Cursor:]...)
		a.input.Cursor = i
		editing = true
	case term.KeyPaste:
		text := k.Text
		if idx := strings.IndexAny(text, "\r\n"); idx >= 0 {
			text = text[:idx]
		}
		text = strings.TrimSpace(text)
		if text != "" {
			a.inputInsert([]rune(text))
			editing = true
		}
	case term.KeyRune:
		if k.Rune >= 0x20 {
			a.inputInsert([]rune{k.Rune})
			editing = true
		}
	}
	if editing {
		a.input.Err = ""
	}
}

func (a *App) inputInsert(rs []rune) {
	i := a.input.Cursor
	if i < 0 {
		i = 0
	}
	if i > len(a.input.Text) {
		i = len(a.input.Text)
	}
	out := make([]rune, 0, len(a.input.Text)+len(rs))
	out = append(out, a.input.Text[:i]...)
	out = append(out, rs...)
	out = append(out, a.input.Text[i:]...)
	a.input.Text = out
	a.input.Cursor = i + len(rs)
}
