// Package config handles OpenFetch's JSON configuration file.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Config holds user preferences persisted between runs. Defaults are applied
// before unmarshalling so older or partial config files keep working.
type Config struct {
	Theme           string   `json:"theme"`
	FPS             int      `json:"fps"`
	Speed           float64  `json:"speed"`
	Logo            string   `json:"logo"`
	Accent          string   `json:"accent,omitempty"`
	Particles       bool     `json:"particles"`
	Animations      bool     `json:"animations"`
	Intro           bool     `json:"intro"`
	Compact         bool     `json:"compact"`
	Zen             bool     `json:"zen"`
	MediaCube       bool     `json:"media_cube"`
	Border          string   `json:"border"`
	HiddenFields    []string `json:"hidden_fields,omitempty"`
	PluginDirs      []string `json:"plugin_dirs,omitempty"`
	ThemeDirs       []string `json:"theme_dirs,omitempty"`
	PluginsEnabled  bool     `json:"plugins_enabled"`
	DisabledPlugins []string `json:"disabled_plugins,omitempty"`
}

// Default returns the built-in preferences.
func Default() Config {
	return Config{
		Theme:          "aurora",
		FPS:            30,
		Speed:          1.0,
		Logo:           "openfetch",
		Particles:      true,
		Animations:     true,
		Intro:          true,
		Border:         "rounded",
		PluginsEnabled: true,
	}
}

// Dir returns the OpenFetch config directory (~/.config/openfetch).
func Dir() string {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "openfetch")
	}
	h, err := os.UserHomeDir()
	if err != nil || h == "" {
		h = "."
	}
	return filepath.Join(h, ".config", "openfetch")
}

// Path returns the config file path.
func Path() string { return filepath.Join(Dir(), "config.json") }

// Load reads a config file over the defaults. A missing file is not an error.
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Default(), err
	}
	cfg.Normalize()
	return cfg, nil
}

// Normalize clamps values to sane ranges.
func (c *Config) Normalize() {
	if c.FPS < 5 {
		c.FPS = 5
	}
	if c.FPS > 60 {
		c.FPS = 60
	}
	if c.Speed <= 0 {
		c.Speed = 1
	}
	if c.Speed > 4 {
		c.Speed = 4
	}
	if c.FPS == 0 {
		c.FPS = 30
	}
	switch c.Border {
	case "rounded", "single", "double", "heavy":
	default:
		c.Border = "rounded"
	}
	if c.Theme == "" {
		c.Theme = "aurora"
	}
	if c.Logo == "" {
		c.Logo = "openfetch"
	}
}

// Save atomically writes the config as pretty JSON.
func (c Config) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
