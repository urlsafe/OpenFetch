// Command openfetch is a modern fastfetch alternative with a live 3D stage,
// photo/video playback, custom themes and an external plugin system.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"openfetch/internal/app"
	"openfetch/internal/config"
	"openfetch/internal/term"
)

type listFlag []string

func (l *listFlag) String() string { return strings.Join(*l, ":") }
func (l *listFlag) Set(v string) error {
	for _, p := range filepath.SplitList(v) {
		p = strings.TrimSpace(p)
		if p != "" {
			*l = append(*l, p)
		}
	}
	return nil
}

const helpText = `OpenFetch — fastfetch, reimagined with a live 3D stage, photos, videos and plugins.

USAGE
  openfetch [options] [photo-or-video]

MODES
  -1, --once              Print a single static frame (like fastfetch) and exit
      --json              Print system info, plugins and settings as JSON
      --list-themes       List built-in and custom themes
      --list-logos        List available 3D logos and custom image usage
      --list-plugins      List discovered plugins without running them
      --init-config       Create ~/.config/openfetch with config, theme and plugin samples
  -v, --version           Show version
  -h, --help              Show this help

MEDIA
      --image PATH        Open with a photo (PNG, JPG, WebP, AVIF, HEIC, GIF…)
      --video PATH        Open with a video (MP4, WebM, MKV, MOV, GIF…) played in-terminal
      --media PATH        Open with any photo, video or animated image
  (A positional argument works too: openfetch ~/Pictures/wall.jpg)

APPEARANCE
      --theme NAME        Theme key: aurora, sunset, ocean, matrix, violet, mono,
                          + any JSON file in ~/.config/openfetch/themes/
      --logo NAME|PATH    "openfetch", "arch", "debian", "ubuntu", "mint",
                          "fedora", "manjaro", "nixos" or a custom image path
      --accent #rrggbb    Override the theme accent and logo gradient
      --border STYLE      rounded | single | double | heavy
      --fps N             Animation frame rate (5–60, default 30)
      --speed N           Animation speed multiplier (0.25–4, default 1)
      --zen               Start in focus (distraction-free) mode
      --compact           Start with compact system info density
      --no-animations     Disable intro and animations (still renders one frame)
      --no-intro          Disable only the intro reveal animation
      --no-particles      Hide stars and ring particles
      --hide FIELDS       Comma-separated info keys to hide (e.g. gpu,swap,locale)
      --no-save           Do not persist changes to config.json

PLUGINS & CUSTOMISATION
      --plugins-dir DIR   Extra plugin directory (repeatable, colon-separated allowed)
      --themes-dir DIR    Extra theme directory (repeatable)
      --no-plugins        Disable all plugins for this run

OTHER
      --once-size WxH     Canvas size for --once (default: terminal size or 132x42)
      --color MODE        auto | always | never (for --once / lists)
      --config PATH       Use an alternative config.json

INSIDE OPENFETCH
  P photo/video · Tab Info/Media · M 3D HoloCube · T theme · L logo · S particles
  B border · I density · + / - speed · 0 reset view · Space pause · ←/→ seek
  R restart · X close media · F focus mode · G plugins · ? help · Q quit

MOUSE
  Click footer buttons, stage or player to pause, drag stage to rotate,
  wheel to zoom, drag the progress bar to seek


FILES
  ~/.config/openfetch/config.json    preferences
  ~/.config/openfetch/themes/*.json  custom palettes
  ~/.config/openfetch/plugins/*/     plugin.json + commands
`

func main() {
	os.Exit(run())
}

func run() int {
	fs := flag.NewFlagSet("openfetch", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { fmt.Fprint(os.Stderr, helpText) }

	var (
		once, jsonOut, listThemes, listLogos, listPlugins, initCfg bool
		showVersion, help                                          bool
		opts                                                       app.Options
		onceSize, colorMode, configPath                            string
		pluginsDirs, themesDirs                                    listFlag
	)
	fs.BoolVar(&once, "once", false, "")
	fs.BoolVar(&once, "1", false, "")
	fs.BoolVar(&jsonOut, "json", false, "")
	fs.BoolVar(&listThemes, "list-themes", false, "")
	fs.BoolVar(&listLogos, "list-logos", false, "")
	fs.BoolVar(&listPlugins, "list-plugins", false, "")
	fs.BoolVar(&initCfg, "init-config", false, "")
	fs.BoolVar(&showVersion, "version", false, "")
	fs.BoolVar(&showVersion, "v", false, "")
	fs.BoolVar(&help, "help", false, "")
	fs.BoolVar(&help, "h", false, "")

	fs.StringVar(&opts.Image, "image", "", "")
	fs.StringVar(&opts.Video, "video", "", "")
	fs.StringVar(&opts.Media, "media", "", "")
	fs.StringVar(&opts.Logo, "logo", "", "")
	fs.StringVar(&opts.Theme, "theme", "", "")
	fs.StringVar(&opts.Accent, "accent", "", "")
	fs.IntVar(&opts.FPS, "fps", 0, "")
	fs.Float64Var(&opts.Speed, "speed", 0, "")
	fs.BoolVar(&opts.Zen, "zen", false, "")
	fs.BoolVar(&opts.Compact, "compact", false, "")
	fs.StringVar(&opts.Border, "border", "", "")
	fs.StringVar(&opts.Hide, "hide", "", "")
	fs.BoolVar(&opts.NoAnimations, "no-animations", false, "")
	fs.BoolVar(&opts.NoAnimations, "no-animation", false, "")
	fs.BoolVar(&opts.NoParticles, "no-particles", false, "")
	fs.BoolVar(&opts.NoIntro, "no-intro", false, "")
	fs.BoolVar(&opts.NoPlugins, "no-plugins", false, "")
	fs.BoolVar(&opts.NoSave, "no-save", false, "")
	fs.Var(&pluginsDirs, "plugins-dir", "")
	fs.Var(&themesDirs, "themes-dir", "")
	fs.StringVar(&onceSize, "once-size", "", "")
	fs.StringVar(&colorMode, "color", "auto", "")
	fs.StringVar(&configPath, "config", "", "")

	if err := fs.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(os.Stdout, helpText)
			return 0
		}
		return 2
	}
	if help {
		fmt.Fprint(os.Stdout, helpText)
		return 0
	}
	if showVersion {
		fmt.Printf("OpenFetch %s\n", app.Version())
		return 0
	}
	if fs.NArg() > 0 {
		opts.Positional = fs.Arg(0)
	}
	opts.PluginsDirs = pluginsDirs
	opts.ThemeDirs = themesDirs
	if configPath == "" {
		configPath = config.Path()
	}
	cfg, cfgErr := config.Load(configPath)
	if cfgErr != nil {
		fmt.Fprintf(os.Stderr, "openfetch: warning: %v — using defaults\n", cfgErr)
		cfg = config.Default()
	}
	if opts.Accent != "" {
		// Keep the accent in runtime options; config is not modified until the
		// user changes something interactively.
	}

	colorAuto := isTTY(os.Stdout) && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
	useColor := false
	switch strings.ToLower(colorMode) {
	case "always", "yes", "true", "on":
		useColor = true
	case "never", "no", "false", "off":
		useColor = false
	default:
		useColor = colorAuto
	}

	// Non-interactive info modes.
	if listThemes || listLogos || listPlugins || initCfg {
		if listThemes {
			fmt.Print(app.ListThemes(opts, cfg, useColor))
		}
		if listLogos {
			fmt.Print(app.ListLogos())
		}
		if listPlugins {
			fmt.Print(app.ListPlugins(opts, cfg))
		}
		if initCfg {
			out, err := app.InitConfig(cfg)
			if err != nil {
				fmt.Fprintf(os.Stderr, "openfetch: %v\n", err)
				return 1
			}
			fmt.Print(out)
		}
		return 0
	}
	if jsonOut {
		out, err := app.BuildJSON(opts, cfg, configPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "openfetch: %v\n", err)
			return 1
		}
		fmt.Print(out)
		return 0
	}
	if once {
		w, h := 132, 42
		if sz := os.Getenv("COLUMNS"); sz != "" {
			if v, err := strconv.Atoi(sz); err == nil && v > 0 {
				w = v
			}
		}
		if tw, th := term.Size(); tw >= 40 && th >= 12 {
			w, h = tw, th
		}
		if strings.TrimSpace(onceSize) != "" {
			var ww, hh int
			if _, err := fmt.Sscanf(strings.ToLower(onceSize), "%dx%d", &ww, &hh); err == nil && ww >= 40 && hh >= 12 {
				w, h = ww, hh
			} else {
				fmt.Fprintf(os.Stderr, "openfetch: invalid --once-size %q (expected WxH, e.g. 140x42)\n", onceSize)
				return 2
			}
		}
		out, err := app.RenderOnce(opts, cfg, configPath, w, h, useColor)
		if err != nil {
			fmt.Fprintf(os.Stderr, "openfetch: %v\n", err)
			return 1
		}
		fmt.Print(out)
		return 0
	}
	if err := app.RunInteractive(opts, cfg, configPath); err != nil {
		fmt.Fprintf(os.Stderr, "openfetch: %v\n", err)
		return 1
	}
	return 0
}

func isTTY(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}
