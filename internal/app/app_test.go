package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"openfetch/internal/config"
)

func baseOpts() Options {
	return Options{NoPlugins: true, NoSave: true, NoAnimations: true}
}

// isolateConfig keeps tests independent from themes/plugins installed in the
// real user profile (~/.config/openfetch).
func isolateConfig(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
}

func TestRenderOncePlainAndColour(t *testing.T) {
	isolateConfig(t)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	plain, err := RenderOnce(baseOpts(), config.Default(), cfgPath, 130, 40, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(plain, "\x1b[") {
		t.Errorf("plain output must not contain ANSI escapes")
	}
	for _, want := range []string{"OPENFETCH", "SYSTEM", "HARDWARE", "NETWORK", "OS", "Kernel", "CPU", "Memory", "Disk"} {
		if !strings.Contains(plain, want) {
			t.Errorf("plain --once output missing %q", want)
		}
	}
	if !hasQuadrantGlyph(plain) {
		t.Errorf("expected quadrant-rendered logo in --once output")
	}
	colored, err := RenderOnce(baseOpts(), config.Default(), cfgPath, 110, 34, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(colored, "\x1b[") || !strings.Contains(colored, "38;2;") {
		t.Errorf("coloured output should contain truecolor SGR sequences")
	}
}

func TestRenderOnceThemesAndOptions(t *testing.T) {
	isolateConfig(t)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	opts := baseOpts()
	opts.Theme = "sunset"
	opts.Logo = "arch"
	opts.Zen = true
	out, err := RenderOnce(opts, config.Default(), cfgPath, 120, 36, false)
	if err != nil {
		t.Fatal(err)
	}
	if !hasQuadrantGlyph(out) {
		t.Errorf("expected quadrant-rendered logo in zen output")
	}
	if strings.Contains(out, "eaz6e@") && strings.Contains(out, "SYSTEM") {
		t.Errorf("zen mode should hide the info panel")
	}
}

func TestHiddenFieldsAndSections(t *testing.T) {
	isolateConfig(t)
	cfg := config.Default()
	cfg.HiddenFields = []string{"locale", "swap", "gpu", "plugins"}
	opts := baseOpts()
	opts.Hide = "locale"
	a := newCore(opts, cfg, filepath.Join(t.TempDir(), "config.json"))
	sections := a.buildInfoSections()
	for _, sec := range sections {
		for _, row := range sec.rows {
			switch row.key {
			case "locale", "swap", "gpu", "plugins":
				t.Errorf("hidden field %q still present", row.key)
			}
		}
	}
}

func TestExpandPath(t *testing.T) {
	cases := map[string]string{
		"file:///tmp/a%20b.png":  "/tmp/a b.png",
		`"/tmp/with space.png"`:  "/tmp/with space.png",
		`/tmp/with\ space.png`:   "/tmp/with space.png",
		"  /tmp/plain.png\n":     "/tmp/plain.png",
		"'/tmp/quoted file.png'": "/tmp/quoted file.png",
		`/tmp/back\\slash.png`:   `/tmp/back\slash.png`,
	}
	for in, want := range cases {
		if got := expandPath(in); got != want {
			t.Errorf("expandPath(%q) = %q, want %q", in, got, want)
		}
	}
	home, _ := os.UserHomeDir()
	if got := expandPath("~/pic.png"); got != filepath.Join(home, "pic.png") {
		t.Errorf("tilde expansion failed: %q", got)
	}
}

func TestCustomLogoAndCustomTheme(t *testing.T) {
	isolateConfig(t)
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "logo.png")
	f, err := os.Create(imgPath)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 24, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 24; x++ {
			img.Set(x, y, color.RGBA{R: 255, G: uint8(x * 10), B: 120, A: 255})
		}
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()
	themeDir := filepath.Join(dir, "themes")
	if err := os.MkdirAll(themeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "neon.json"), []byte(`{"name":"Neon","bg":"#050510","panel":"#0d0d20","accent":"#00ffcc","accent2":"#ff00cc","text":"#f0f0ff"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := baseOpts()
	opts.Logo = imgPath
	opts.Theme = "neon"
	opts.ThemeDirs = []string{themeDir}
	a := newCore(opts, config.Default(), filepath.Join(dir, "config.json"))
	if a.currentLogoKey() != "custom" || a.customLogo == nil {
		t.Fatalf("custom logo was not loaded; key=%q", a.currentLogoKey())
	}
	if a.th.Key != "neon" || a.th.Name != "Neon" {
		t.Fatalf("custom theme not selected: %+v", a.th)
	}
	out, err := RenderOnce(opts, config.Default(), filepath.Join(dir, "config.json"), 120, 36, false)
	if err != nil {
		t.Fatal(err)
	}
	if !hasQuadrantGlyph(out) {
		t.Errorf("custom logo was not rendered to the stage")
	}
}

func TestPluginsSectionRows(t *testing.T) {
	isolateConfig(t)
	dir := t.TempDir()
	pdir := filepath.Join(dir, "hello")
	if err := os.MkdirAll(pdir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(pdir, "plugin.json"), []byte(`{"name":"hello","description":"test","command":["sh","run.sh"]}`), 0o644)
	_ = os.WriteFile(filepath.Join(pdir, "run.sh"), []byte("#!/bin/sh\necho 'Greeting: hi there'\n"), 0o644)
	opts := baseOpts()
	opts.NoPlugins = false
	opts.PluginsDirs = []string{dir}
	cfg := config.Default()
	cfg.PluginsEnabled = true
	a := newCore(opts, cfg, filepath.Join(t.TempDir(), "config.json"))
	if len(a.plugins) != 1 {
		t.Fatalf("expected 1 discovered plugin, got %d", len(a.plugins))
	}
	a.runPluginsSync()
	found := false
	for _, sec := range a.buildInfoSections() {
		for _, row := range sec.rows {
			if row.label == "Greeting" && row.value == "hi there" {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("plugin output did not appear in info sections")
	}
	// Disabling plugins in config must mark them disabled.
	cfg.PluginsEnabled = false
	a2 := newCore(opts, cfg, filepath.Join(t.TempDir(), "config.json"))
	if len(a2.plugins) != 1 || !a2.plugins[0].Disabled {
		t.Errorf("plugins should be disabled when plugins_enabled=false")
	}
}

func TestPathCompletion(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "aurora-loop.mp4"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "aurora.jpg"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644)
	a := &App{width: 100, height: 30}
	a.openInputModal()
	a.input.Text = []rune(filepath.Join(dir, "notes."))
	a.input.Cursor = len(a.input.Text)
	a.completeInputPath()
	if got := string(a.input.Text); got != filepath.Join(dir, "notes.txt") {
		t.Errorf("completion = %q", got)
	}
	// Ambiguous prefix extends only by the common prefix ("aurora" vs "aurora-").
	a.input.Text = []rune(filepath.Join(dir, "aur"))
	a.input.Cursor = len(a.input.Text)
	a.completeInputPath()
	if got := string(a.input.Text); got != filepath.Join(dir, "aurora") {
		t.Errorf("common-prefix completion = %q", got)
	}
}

func TestFormatSpeed(t *testing.T) {
	if formatSpeed(1) != "1×" || formatSpeed(1.25) != "1.25×" || formatSpeed(0.5) != "0.5×" {
		t.Errorf("formatSpeed unexpected: %s %s %s", formatSpeed(1), formatSpeed(1.25), formatSpeed(0.5))
	}
}

func hasQuadrantGlyph(s string) bool {
	for _, r := range s {
		switch r {
		case '▘', '▝', '▖', '▗', '▀', '▄', '▌', '▐', '▚', '▞', '▙', '▟', '▛', '▜', '█':
			return true
		}
	}
	return false
}
