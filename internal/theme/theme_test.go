package theme

import (
	"os"
	"path/filepath"
	"testing"

	"openfetch/internal/render"
)

func TestBuiltinThemes(t *testing.T) {
	all := All()
	if len(all) < 6 {
		t.Fatalf("expected at least 6 built-in themes, got %d", len(all))
	}
	for _, key := range []string{"aurora", "sunset", "ocean", "matrix", "violet", "mono"} {
		th, ok := Get(key)
		if !ok {
			t.Errorf("missing built-in theme %q", key)
			continue
		}
		if th.Bg == th.Text {
			t.Errorf("%s: text and background must differ", key)
		}
		if th.Accent == th.Bg {
			t.Errorf("%s: accent and background must differ", key)
		}
	}
}

func TestLoadCustomDirs(t *testing.T) {
	dir := t.TempDir()
	good := `{"name":"My Theme","bg":"#101010","panel":"#181818","accent":"#ff8800","accent2":"#ff44aa","text":"#ffffff"}`
	if err := os.WriteFile(filepath.Join(dir, "my-theme.json"), []byte(good), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte(`{"bg":"nope"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.json"), []byte(`{`), 0o644); err != nil {
		t.Fatal(err)
	}
	list, errs := LoadCustomDirs([]string{dir})
	if len(list) != 1 {
		t.Fatalf("want 1 good theme, got %d (%v)", len(list), errs)
	}
	if len(errs) != 2 {
		t.Fatalf("want 2 errors for invalid/broken files, got %v", errs)
	}
	th := list[0]
	if th.Key != "my-theme" || th.Name != "My Theme" || th.Accent != render.Hex("#ff8800") {
		t.Fatalf("unexpected theme: %+v", th)
	}
	if th.Logo[1] != th.Accent || th.Glow != th.Accent2 {
		t.Errorf("derived colours not filled in: logo=%+v glow=%+v", th.Logo, th.Glow)
	}
	// Omitted fields fall back to Aurora defaults.
	aurora, _ := Get("aurora")
	if th.PanelHi != aurora.PanelHi {
		t.Errorf("omitted PanelHi should default to Aurora's")
	}
	if _, ok := Find(list, "my-theme"); !ok {
		t.Errorf("Find failed")
	}
	if _, ok := Find(list, "MY-THEME"); !ok {
		t.Errorf("Find should be case-insensitive")
	}
	if IndexOf(list, "nope") != -1 {
		t.Errorf("IndexOf should return -1")
	}
}

func TestApplyAccent(t *testing.T) {
	base, _ := Get("aurora")
	got := ApplyAccent(base, "#ff0000")
	if got.Accent != render.Hex("#ff0000") {
		t.Errorf("accent not applied: %+v", got.Accent)
	}
	if got.Logo[1] != got.Accent {
		t.Errorf("logo gradient should follow the accent")
	}
	if got2 := ApplyAccent(base, "invalid"); got2.Accent != base.Accent {
		t.Errorf("invalid accent must be ignored")
	}
}

func TestThemeJSONValidation(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "x.json"), []byte(`{"bg":"#12345"}`), 0o644)
	_, errs := LoadCustomDirs([]string{dir})
	if len(errs) != 1 {
		t.Fatalf("short hex should be rejected, errs=%v", errs)
	}
}
