package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"openfetch/internal/config"
	"openfetch/internal/logo3d"
	"openfetch/internal/media"
	"openfetch/internal/plugin"
	"openfetch/internal/render"
	"openfetch/internal/theme"
)

// Version returns the OpenFetch version string.
func Version() string { return version }

// loadMediaSync loads media for non-interactive output. Videos are reduced to
// their first frame so no decoder process lingers.
func (a *App) loadMediaSync(raw string) (*MediaState, error) {
	path := expandPath(raw)
	meta, err := media.Probe(path)
	if err != nil {
		return nil, err
	}
	if meta.IsVideo {
		pl, err := media.NewVideoPlayer(meta)
		if err != nil {
			return nil, err
		}
		if err := pl.WaitReady(8 * time.Second); err != nil {
			pl.Close()
			return nil, err
		}
		fr := pl.CurrentFrame()
		var cp *media.Frame
		if fr != nil {
			cp = &media.Frame{W: fr.W, H: fr.H, RGB: append([]byte(nil), fr.RGB...)}
		}
		pl.Close()
		if cp == nil {
			return nil, fmt.Errorf("no frame decoded")
		}
		meta.IsVideo = false
		return &MediaState{Meta: meta, Photo: cp}, nil
	}
	fr, err := media.DecodeImage(meta)
	if err != nil {
		return nil, err
	}
	return &MediaState{Meta: meta, Photo: fr}, nil
}

func (a *App) runPluginsSync() {
	if !a.cfg.PluginsEnabled {
		return
	}
	for _, ps := range a.plugins {
		if ps.Disabled || ps.Running {
			continue
		}
		stdin := plugin.BuildContext(a.info, a.th.Key)
		ps.Result = plugin.Run(ps.Manifest, stdin, a.th.Key)
		ps.LastRun = ps.Result.Updated
		ps.RunCount = 1
	}
}

// RenderOnce builds one static frame, similar to fastfetch's output.
func RenderOnce(opts Options, cfg config.Config, cfgPath string, w, h int, color bool) (string, error) {
	a := newCore(opts, cfg, cfgPath)
	a.headless = true
	a.width, a.height = w, h
	now := time.Now()
	a.now = now
	a.introStart = now.Add(-2 * time.Second)
	a.introActive = false
	a.simTime = 0.9
	a.runPluginsSync()
	if a.startupMedia != "" {
		ms, err := a.loadMediaSync(a.startupMedia)
		if err != nil {
			return "", fmt.Errorf("media: %v", err)
		}
		a.ms = ms
		a.view = viewMedia
	}
	a.buf = render.NewBuffer(w, h, a.th.Bg)
	L := a.computeLayout(w, h)
	switch {
	case a.zen:
		a.drawZenView(a.buf, L)
	case a.view == viewMedia && a.ms != nil:
		a.drawMediaView(a.buf, L)
	default:
		a.drawSystemView(a.buf, L)
	}
	if a.ms != nil {
		a.ms.Close()
	}
	return render.Snapshot(a.buf, color), nil
}

type jsonPlugin struct {
	Name        string        `json:"name"`
	Version     string        `json:"version"`
	Description string        `json:"description,omitempty"`
	Enabled     bool          `json:"enabled"`
	Interval    int           `json:"interval"`
	Path        string        `json:"path,omitempty"`
	Items       []plugin.Item `json:"items"`
	Error       string        `json:"error,omitempty"`
	DurationMS  int64         `json:"duration_ms"`
}

type jsonOutput struct {
	OpenFetch struct {
		Version string `json:"version"`
		Theme   string `json:"theme"`
		Logo    string `json:"logo"`
	} `json:"openfetch"`
	System struct {
		User       string  `json:"user"`
		Hostname   string  `json:"hostname"`
		OS         string  `json:"os"`
		Arch       string  `json:"arch"`
		Kernel     string  `json:"kernel"`
		UptimeSec  float64 `json:"uptime_sec"`
		Packages   string  `json:"packages,omitempty"`
		Shell      string  `json:"shell"`
		Terminal   string  `json:"terminal"`
		Desktop    string  `json:"desktop,omitempty"`
		Resolution string  `json:"resolution,omitempty"`
		CPU        string  `json:"cpu"`
		CPULoadPct float64 `json:"cpu_load_pct"`
		CPUThreads int     `json:"cpu_threads"`
		CPUCores   int     `json:"cpu_cores"`
		GPU        string  `json:"gpu,omitempty"`
		Memory     struct {
			Used  uint64 `json:"used_bytes"`
			Total uint64 `json:"total_bytes"`
		} `json:"memory"`
		Swap struct {
			Used  uint64 `json:"used_bytes"`
			Total uint64 `json:"total_bytes"`
		} `json:"swap"`
		Disk struct {
			Used  uint64 `json:"used_bytes"`
			Total uint64 `json:"total_bytes"`
			Mount string `json:"mount"`
		} `json:"disk"`
		Battery *struct {
			Percent int    `json:"percent"`
			State   string `json:"state"`
		} `json:"battery,omitempty"`
		LocalIP string `json:"local_ip,omitempty"`
		Iface   string `json:"interface,omitempty"`
		Locale  string `json:"locale"`
	} `json:"system"`
	Plugins []jsonPlugin `json:"plugins"`
}

// BuildJSON produces the machine-readable --json document.
func BuildJSON(opts Options, cfg config.Config, cfgPath string) (string, error) {
	a := newCore(opts, cfg, cfgPath)
	a.runPluginsSync()
	var out jsonOutput
	out.OpenFetch.Version = version
	out.OpenFetch.Theme = a.th.Key
	out.OpenFetch.Logo = a.currentLogoKey()
	inf := a.info
	s := &out.System
	s.User, s.Hostname, s.OS, s.Arch, s.Kernel = inf.User, inf.Hostname, inf.Distro, inf.Arch, inf.Kernel
	s.UptimeSec, s.Packages, s.Shell, s.Terminal = inf.UptimeSec, inf.Packages, inf.Shell, inf.Terminal
	s.Desktop, s.Resolution = inf.Desktop, inf.Resolution
	s.CPU, s.CPULoadPct, s.CPUThreads, s.CPUCores, s.GPU = inf.CPUModel, inf.CPULoadPct, inf.CPUThreads, inf.CPUCores, inf.GPU
	s.Memory.Used, s.Memory.Total = inf.MemUsed, inf.MemTotal
	s.Swap.Used, s.Swap.Total = inf.SwapUsed, inf.SwapTotal
	s.Disk.Used, s.Disk.Total, s.Disk.Mount = inf.DiskUsed, inf.DiskTotal, inf.DiskMount
	if inf.HasBattery {
		s.Battery = &struct {
			Percent int    `json:"percent"`
			State   string `json:"state"`
		}{Percent: inf.BatteryPct, State: inf.BatteryState}
	}
	s.LocalIP, s.Iface, s.Locale = inf.LocalIP, inf.Iface, inf.Locale
	out.Plugins = []jsonPlugin{}
	for _, ps := range a.plugins {
		jp := jsonPlugin{
			Name: ps.Manifest.Name, Version: ps.Manifest.Version, Description: ps.Manifest.Description,
			Enabled: !ps.Disabled, Interval: ps.Manifest.Interval, Path: ps.Manifest.Dir,
			Items: ps.Result.Items, DurationMS: ps.Result.Duration.Milliseconds(),
		}
		if jp.Items == nil {
			jp.Items = []plugin.Item{}
		}
		if ps.Result.Err != nil {
			jp.Error = ps.Result.Err.Error()
		}
		out.Plugins = append(out.Plugins, jp)
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b) + "\n", nil
}

// ListThemes returns a formatted list of built-in and custom themes.
func ListThemes(opts Options, cfg config.Config, color bool) string {
	dirs := resolveDirs("themes", "OPENFETCH_THEME_DIRS", cfg.ThemeDirs, opts.ThemeDirs)
	builtin := theme.All()
	list := append([]theme.Theme{}, builtin...)
	overridden := map[string]bool{}
	custom, _ := theme.LoadCustomDirs(dirs)
	for _, ct := range custom {
		if pos := theme.IndexOf(list, ct.Key); pos >= 0 && pos < len(builtin) {
			list[pos] = ct
			overridden[ct.Key] = true
		} else if pos < 0 {
			list = append(list, ct)
		}
	}
	var sb strings.Builder
	sb.WriteString("Available themes (use --theme <key> or press T inside OpenFetch):\n\n")
	for i, th := range list {
		origin := "built-in"
		if i >= len(builtin) {
			origin = "custom"
		} else if overridden[th.Key] {
			origin = "custom"
		}
		sb.WriteString("  ")
		if color {
			stops := []render.Color{th.Accent, th.Accent2, th.Accent3, th.Glow}
			for k := 0; k < 4; k++ {
				c := stops[k]
				fmt.Fprintf(&sb, "\x1b[48;2;%d;%d;%dm  ", c.R, c.G, c.B)
			}
			sb.WriteString("\x1b[0m  ")
		}
		fmt.Fprintf(&sb, "%-14s %-16s %s\n", th.Key, th.Name, origin)
	}
	sb.WriteString("\nCustom theme files: " + filepath.Join(config.Dir(), "themes") + "/*.json\n")
	return sb.String()
}

// ListLogos returns available logo choices.
func ListLogos() string {
	var sb strings.Builder
	sb.WriteString("Available 3D logos (use --logo <key> or press L inside OpenFetch):\n\n")
	for _, k := range logo3d.BuiltinLogos {
		fmt.Fprintf(&sb, "  %-10s %s\n", k, logoLabel(k))
	}
	sb.WriteString("\nYou can also pass any still image as a custom logo:\n\n")
	sb.WriteString("  openfetch --logo ~/Pictures/avatar.png\n\n")
	sb.WriteString("Custom logos are cycled together with the built-ins using L.\n")
	return sb.String()
}

// ListPlugins inspects plugin directories and lists every manifest without
// executing anything.
func ListPlugins(opts Options, cfg config.Config) string {
	dirs := resolveDirs("plugins", "OPENFETCH_PLUGIN_DIRS", cfg.PluginDirs, opts.PluginsDirs)
	manifests, errs := plugin.Discover(dirs)
	var sb strings.Builder
	sb.WriteString("Plugins discovered in:\n")
	for _, d := range dirs {
		sb.WriteString("  · " + d + "\n")
	}
	sb.WriteString("\n")
	if len(manifests) == 0 {
		sb.WriteString("  No plugins installed. Run `openfetch --init-config` to scaffold an example plugin.\n")
	} else {
		fmt.Fprintf(&sb, "  %-16s %-8s %-8s %-10s %s\n", "NAME", "VERSION", "ENABLED", "INTERVAL", "DESCRIPTION")
		disabled := map[string]bool{}
		for _, n := range cfg.DisabledPlugins {
			disabled[strings.ToLower(strings.TrimSpace(n))] = true
		}
		for _, m := range manifests {
			en := m.IsEnabled() && !disabled[strings.ToLower(m.Name)]
			enabled := "yes"
			if !en {
				enabled = "no"
			}
			iv := "once"
			if m.Interval > 0 {
				iv = fmt.Sprintf("%ds", m.Interval)
			}
			fmt.Fprintf(&sb, "  %-16s %-8s %-8s %-10s %s\n", m.Name, m.Version, enabled, iv, m.Description)
		}
	}
	for _, e := range errs {
		sb.WriteString("\n  ! " + e.Error() + "\n")
	}
	return sb.String()
}

const sampleThemeJSON = `{
  "name": "Midnight Bloom",
  "bg": "#080b14",
  "bg_alt": "#0a0e1a",
  "panel": "#0f1526",
  "panel_hi": "#16203a",
  "field": "#111a2e",
  "border": "#233355",
  "border_hi": "#385082",
  "text": "#e9efff",
  "dim": "#98a8cc",
  "muted": "#62749b",
  "accent": "#7c9cff",
  "accent2": "#c084fc",
  "accent3": "#ff7eb6",
  "good": "#5ee6a8",
  "warn": "#ffcf66",
  "bad": "#ff6b81",
  "glow": "#6b8cff",
  "glow2": "#d06bff",
  "logo": ["#7c9cff", "#8f8cff", "#b07cff", "#e07cff", "#ff7eb6"]
}
`

const samplePluginJSON = `{
  "name": "hello",
  "description": "Example plugin: greets you with a random tip",
  "version": "1.0.0",
  "command": ["./run.sh"],
  "interval": 60,
  "timeout_ms": 3000,
  "enabled": true,
  "accent": "#8f7dff"
}
`

const samplePluginScript = `#!/bin/sh
# OpenFetch example plugin.
# System info arrives as JSON on stdin; environment variables include
# OPENFETCH_PLUGIN_NAME, OPENFETCH_THEME and OPENFETCH_CWD.
# Print "Label: Value" lines, or JSON such as {"items":[{"label":"X","value":"Y"}]}.
tips="Press P to insert a photo or video|Press M to project media onto the 3D HoloCube|Run openfetch --init-config to scaffold config and plugins|Drop custom palettes into ~/.config/openfetch/themes|Press F for distraction-free focus mode"
pick=$(( $(date +%s) / 60 % 5 + 1 ))
tip=$(printf '%s\n' "$tips" | cut -d'|' -f"$pick")
echo "Tip: $tip"
`

// InitConfig scaffolds the config directory with a config, a custom theme and
// an example plugin. Existing files are never overwritten.
func InitConfig(cfg config.Config) (string, error) {
	dir := config.Dir()
	for _, sub := range []string{"", "themes", "plugins", "plugins/hello"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return "", err
		}
	}
	var created []string
	writeIfMissing := func(path, content string, mode os.FileMode) error {
		if _, err := os.Stat(path); err == nil {
			return nil
		}
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			return err
		}
		created = append(created, path)
		return nil
	}
	cfgPath := config.Path()
	cfgData, _ := json.MarshalIndent(cfg, "", "  ")
	cfgData = append(cfgData, '\n')
	if err := writeIfMissing(cfgPath, string(cfgData), 0o644); err != nil {
		return "", err
	}
	if err := writeIfMissing(filepath.Join(dir, "themes", "midnight-bloom.json"), sampleThemeJSON, 0o644); err != nil {
		return "", err
	}
	if err := writeIfMissing(filepath.Join(dir, "plugins", "hello", "plugin.json"), samplePluginJSON, 0o644); err != nil {
		return "", err
	}
	if err := writeIfMissing(filepath.Join(dir, "plugins", "hello", "run.sh"), samplePluginScript, 0o755); err != nil {
		return "", err
	}
	sort.Strings(created)
	var sb strings.Builder
	sb.WriteString("OpenFetch config directory: " + dir + "\n")
	if len(created) == 0 {
		sb.WriteString("Everything already exists — nothing was overwritten.\n")
	} else {
		sb.WriteString("Created:\n")
		for _, p := range created {
			sb.WriteString("  + " + p + "\n")
		}
	}
	return sb.String(), nil
}
