package theme

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"openfetch/internal/render"
)

type customThemeJSON struct {
	Name     string   `json:"name"`
	Bg       string   `json:"bg"`
	BgAlt    string   `json:"bg_alt"`
	Panel    string   `json:"panel"`
	PanelHi  string   `json:"panel_hi"`
	Field    string   `json:"field"`
	Border   string   `json:"border"`
	BorderHi string   `json:"border_hi"`
	Text     string   `json:"text"`
	Dim      string   `json:"dim"`
	Muted    string   `json:"muted"`
	Accent   string   `json:"accent"`
	Accent2  string   `json:"accent2"`
	Accent3  string   `json:"accent3"`
	Good     string   `json:"good"`
	Warn     string   `json:"warn"`
	Bad      string   `json:"bad"`
	Glow     string   `json:"glow"`
	Glow2    string   `json:"glow2"`
	Track    string   `json:"track"`
	Logo     []string `json:"logo"`
}

// LoadCustomDirs loads user theme JSON files from the given directories.
// Each *.json file becomes a theme whose key is its filename (without .json).
func LoadCustomDirs(dirs []string) ([]Theme, []error) {
	var out []Theme
	var errs []error
	idxByKey := map[string]int{}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		dir = expandHome(dir)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
				continue
			}
			key := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
			key = strings.ToLower(strings.TrimSpace(key))
			if key == "" {
				continue
			}
			th, err := loadThemeFile(filepath.Join(dir, e.Name()), key)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %v", e.Name(), err))
				continue
			}
			// Later directories override earlier ones (user themes win over
			// bundled examples with the same filename).
			if pos, exists := idxByKey[key]; exists {
				out[pos] = th
			} else {
				idxByKey[key] = len(out)
				out = append(out, th)
			}
		}
	}
	return out, errs
}

func loadThemeFile(path, key string) (Theme, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Theme{}, err
	}
	var cj customThemeJSON
	if err := json.Unmarshal(data, &cj); err != nil {
		return Theme{}, fmt.Errorf("invalid JSON: %v", err)
	}
	base := themes[0] // Aurora supplies defaults for omitted fields.
	th := base
	th.Key = key
	if cj.Name != "" {
		th.Name = cj.Name
	} else {
		th.Name = titleCase(key)
	}
	hexField := func(dst *render.Color, v string, field string) error {
		if v == "" {
			return nil
		}
		if !validHex(v) {
			return fmt.Errorf("%s: invalid colour %q (expected #rrggbb)", field, v)
		}
		*dst = render.Hex(v)
		return nil
	}
	fields := []struct {
		val  string
		dst  *render.Color
		name string
	}{
		{cj.Bg, &th.Bg, "bg"}, {cj.BgAlt, &th.BgAlt, "bg_alt"}, {cj.Panel, &th.Panel, "panel"},
		{cj.PanelHi, &th.PanelHi, "panel_hi"}, {cj.Field, &th.Field, "field"},
		{cj.Border, &th.Border, "border"}, {cj.BorderHi, &th.BorderHi, "border_hi"},
		{cj.Text, &th.Text, "text"}, {cj.Dim, &th.Dim, "dim"}, {cj.Muted, &th.Muted, "muted"},
		{cj.Accent, &th.Accent, "accent"}, {cj.Accent2, &th.Accent2, "accent2"}, {cj.Accent3, &th.Accent3, "accent3"},
		{cj.Good, &th.Good, "good"}, {cj.Warn, &th.Warn, "warn"}, {cj.Bad, &th.Bad, "bad"},
		{cj.Glow, &th.Glow, "glow"}, {cj.Glow2, &th.Glow2, "glow2"}, {cj.Track, &th.Track, "track"},
	}
	for _, f := range fields {
		if err := hexField(f.dst, f.val, f.name); err != nil {
			return Theme{}, err
		}
	}
	// If the palette changed but glow/track were omitted, derive sensible ones.
	if cj.Glow == "" && cj.Accent != "" {
		th.Glow = th.Accent2
	}
	if cj.Glow2 == "" && cj.Accent3 != "" {
		th.Glow2 = th.Accent3
	}
	if cj.Track == "" && cj.Border != "" {
		th.Track = render.Mix(th.Border, th.Panel, 0.35)
	}
	if len(cj.Logo) > 0 {
		var stops []render.Color
		for i, s := range cj.Logo {
			if !validHex(s) {
				return Theme{}, fmt.Errorf("logo[%d]: invalid colour %q (expected #rrggbb)", i, s)
			}
			stops = append(stops, render.Hex(s))
		}
		// Resample the supplied stops to exactly five logo gradient stops.
		for i := range th.Logo {
			t := float64(i) / float64(len(th.Logo)-1)
			th.Logo[i] = render.Gradient(stops, t)
		}
	} else if cj.Accent != "" || cj.Accent2 != "" || cj.Accent3 != "" {
		th.Logo = [5]render.Color{
			render.Mix(th.Accent, render.Color{R: 255, G: 255, B: 255}, 0.28),
			th.Accent,
			render.Mix(th.Accent, th.Accent2, 0.55),
			th.Accent2,
			th.Accent3,
		}
	}
	return th, nil
}

func validHex(s string) bool {
	if len(s) > 0 && s[0] == '#' {
		s = s[1:]
	}
	if len(s) != 6 {
		return false
	}
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func titleCase(key string) string {
	parts := strings.FieldsFunc(key, func(r rune) bool { return r == '-' || r == '_' || r == ' ' })
	for i, p := range parts {
		if p == "" {
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, " ")
}

func expandHome(p string) string {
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

// Find locates a theme by key in a list.
func Find(list []Theme, key string) (Theme, bool) {
	key = strings.ToLower(strings.TrimSpace(key))
	for _, t := range list {
		if strings.ToLower(t.Key) == key {
			return t, true
		}
	}
	return Theme{}, false
}

// IndexOf returns the index of key in list, or -1.
func IndexOf(list []Theme, key string) int {
	key = strings.ToLower(strings.TrimSpace(key))
	for i, t := range list {
		if strings.ToLower(t.Key) == key {
			return i
		}
	}
	return -1
}

// ApplyAccent overrides a theme's primary accent colours and logo gradient
// with a user-supplied base colour.
func ApplyAccent(th Theme, hexColor string) Theme {
	if !validHex(hexColor) {
		return th
	}
	acc := render.Hex(hexColor)
	th.Accent = acc
	th.Accent2 = render.Mix(acc, render.RGB(0x8f, 0x7d, 0xff), 0.45)
	th.Accent3 = render.Mix(acc, render.RGB(0xff, 0x6f, 0xd8), 0.55)
	th.Glow = render.Mix(acc, render.RGB(0x4f, 0x7d, 0xff), 0.35)
	th.Glow2 = render.Mix(th.Accent3, render.RGB(0xff, 0x4f, 0xc8), 0.35)
	th.Logo = [5]render.Color{
		render.Mix(acc, render.Color{R: 255, G: 255, B: 255}, 0.35),
		acc,
		render.Mix(acc, th.Accent2, 0.55),
		th.Accent2,
		th.Accent3,
	}
	return th
}
