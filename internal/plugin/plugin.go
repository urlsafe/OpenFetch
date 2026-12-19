// Package plugin implements OpenFetch's external plugin system.
//
// A plugin lives in its own directory with a plugin.json manifest and an
// executable command. The command receives a JSON system snapshot on stdin and
// prints either JSON items or simple "Label: Value" lines.
package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"openfetch/internal/sysinfo"
)

// CommandSpec accepts either a JSON string or an array of strings.
type CommandSpec []string

// UnmarshalJSON implements string-or-array decoding.
func (c *CommandSpec) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		fields := splitCommand(s)
		*c = fields
		return nil
	}
	var arr []string
	if err := json.Unmarshal(data, &arr); err != nil {
		return errors.New("command must be a string or an array of strings")
	}
	*c = arr
	return nil
}

// splitCommand splits a shell-like command string, honouring simple quotes.
func splitCommand(s string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	inTok := false
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
			inTok = true
		case r == ' ' || r == '\t':
			if inTok {
				out = append(out, cur.String())
				cur.Reset()
				inTok = false
			}
		default:
			cur.WriteRune(r)
			inTok = true
		}
	}
	if inTok {
		out = append(out, cur.String())
	}
	return out
}

// Manifest describes a plugin.
type Manifest struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Version     string      `json:"version"`
	Author      string      `json:"author"`
	Command     CommandSpec `json:"command"`
	Interval    int         `json:"interval"` // seconds; 0 runs once at startup
	TimeoutMS   int         `json:"timeout_ms"`
	Enabled     *bool       `json:"enabled"`
	Accent      string      `json:"accent"`

	Dir    string `json:"-"`
	Path   string `json:"-"`
	Source string `json:"-"`
}

// IsEnabled reports whether the plugin should run (default true).
func (m Manifest) IsEnabled() bool { return m.Enabled == nil || *m.Enabled }

// Item is one row emitted by a plugin.
type Item struct {
	Label  string `json:"label"`
	Value  string `json:"value"`
	Accent string `json:"accent,omitempty"`
}

// Result is the outcome of a plugin run.
type Result struct {
	Plugin   string
	Items    []Item
	Err      error
	Updated  time.Time
	Duration time.Duration
}

// Context is the JSON document sent to plugins on stdin.
type Context struct {
	User       string  `json:"user"`
	Hostname   string  `json:"hostname"`
	Distro     string  `json:"distro"`
	Kernel     string  `json:"kernel"`
	Arch       string  `json:"arch"`
	UptimeSec  float64 `json:"uptime_sec"`
	CPULoadPct float64 `json:"cpu_load_pct"`
	MemUsed    uint64  `json:"mem_used"`
	MemTotal   uint64  `json:"mem_total"`
	DiskUsed   uint64  `json:"disk_used"`
	DiskTotal  uint64  `json:"disk_total"`
	LocalIP    string  `json:"local_ip"`
	Theme      string  `json:"theme"`
	Cwd        string  `json:"cwd"`
	Timestamp  int64   `json:"timestamp"`
}

// BuildContext creates the stdin snapshot for plugins.
func BuildContext(info sysinfo.Info, themeName string) []byte {
	cwd, _ := os.Getwd()
	ctx := Context{
		User: info.User, Hostname: info.Hostname, Distro: info.Distro, Kernel: info.Kernel,
		Arch: info.Arch, UptimeSec: info.UptimeSec, CPULoadPct: info.CPULoadPct,
		MemUsed: info.MemUsed, MemTotal: info.MemTotal, DiskUsed: info.DiskUsed, DiskTotal: info.DiskTotal,
		LocalIP: info.LocalIP, Theme: themeName, Cwd: cwd, Timestamp: time.Now().Unix(),
	}
	b, _ := json.Marshal(ctx)
	return b
}

// Discover searches the given directories for plugins. Each directory may
// contain plugin subdirectories with plugin.json or standalone JSON manifests.
// When two plugins share a name, the one from the later directory wins.
func Discover(dirs []string) ([]Manifest, []error) {
	byName := map[string]Manifest{}
	var order []string
	var errs []error
	seenDirs := map[string]bool{}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		expanded := expandHome(dir)
		abs, err := filepath.Abs(expanded)
		if err == nil {
			dir = abs
		}
		if seenDirs[dir] {
			continue
		}
		seenDirs[dir] = true
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".") {
				continue
			}
			var manifestPath, pluginDir string
			if e.IsDir() {
				cand := filepath.Join(dir, e.Name(), "plugin.json")
				if _, err := os.Stat(cand); err != nil {
					continue
				}
				manifestPath = cand
				pluginDir = filepath.Join(dir, e.Name())
			} else if strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
				manifestPath = filepath.Join(dir, e.Name())
				pluginDir = dir
			} else {
				continue
			}
			m, err := loadManifest(manifestPath, pluginDir)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %v", manifestPath, err))
				continue
			}
			if _, exists := byName[m.Name]; !exists {
				order = append(order, m.Name)
			}
			byName[m.Name] = m
		}
	}
	out := make([]Manifest, 0, len(order))
	for _, n := range order {
		out = append(out, byName[n])
	}
	return out, errs
}

func loadManifest(path, dir string) (Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("invalid JSON: %v", err)
	}
	m.Dir = dir
	m.Path = path
	if m.Name == "" {
		m.Name = filepath.Base(dir)
	}
	if len(m.Command) == 0 {
		return Manifest{}, errors.New("manifest has no command")
	}
	if m.Version == "" {
		m.Version = "1.0"
	}
	if m.TimeoutMS <= 0 {
		m.TimeoutMS = 4000
	}
	if m.TimeoutMS > 60000 {
		m.TimeoutMS = 60000
	}
	return m, nil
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

// Run executes a plugin synchronously with a timeout.
func Run(m Manifest, stdin []byte, themeName string) Result {
	start := time.Now()
	res := Result{Plugin: m.Name, Updated: start}
	timeout := time.Duration(m.TimeoutMS) * time.Millisecond
	if timeout <= 0 {
		timeout = 4 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmdArgs := append([]string(nil), m.Command...)
	if len(cmdArgs) == 0 {
		res.Err = errors.New("empty command")
		return res
	}
	exe := cmdArgs[0]
	// Resolve relative executables inside the plugin directory.
	if strings.Contains(exe, "/") && !filepath.IsAbs(exe) {
		exe = filepath.Join(m.Dir, exe)
	} else if !strings.Contains(exe, "/") {
		// Allow scripts in the plugin directory to be executed directly by name.
		cand := filepath.Join(m.Dir, exe)
		if st, err := os.Stat(cand); err == nil && !st.IsDir() && st.Mode()&0111 != 0 {
			if _, lerr := exec.LookPath(exe); lerr != nil {
				exe = cand
			}
		}
	}
	cmd := exec.CommandContext(ctx, exe, cmdArgs[1:]...)
	cmd.Dir = m.Dir
	cmd.Stdin = bytes.NewReader(stdin)
	env := append(os.Environ(),
		"OPENFETCH_PLUGIN=1",
		"OPENFETCH_PLUGIN_NAME="+m.Name,
		"OPENFETCH_THEME="+themeName,
	)
	if wd, err := os.Getwd(); err == nil {
		env = append(env, "OPENFETCH_CWD="+wd)
	}
	cmd.Env = env
	var stdout, stderr limitedBuffer
	stdout.max = 64 * 1024
	stderr.max = 4 * 1024
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.WaitDelay = 300 * time.Millisecond
	err := cmd.Run()
	res.Duration = time.Since(start)
	res.Updated = time.Now()
	if ctx.Err() == context.DeadlineExceeded {
		res.Err = fmt.Errorf("timed out after %s", timeout)
		return res
	}
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if i := strings.IndexByte(msg, '\n'); i >= 0 {
			msg = msg[:i]
		}
		if msg == "" {
			msg = err.Error()
		}
		res.Err = errors.New(stripANSI(msg))
		return res
	}
	items, perr := ParseOutput(stdout.String())
	if perr != nil {
		res.Err = perr
		return res
	}
	res.Items = items
	return res
}

// ParseOutput understands JSON and line-oriented plugin output.
func ParseOutput(out string) ([]Item, error) {
	trimmed := strings.TrimSpace(out)
	if trimmed == "" {
		return nil, nil
	}
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		var obj struct {
			Items []Item `json:"items"`
		}
		if err := json.Unmarshal([]byte(trimmed), &obj); err == nil && obj.Items != nil {
			return sanitizeItems(obj.Items), nil
		}
		var arr []Item
		if err := json.Unmarshal([]byte(trimmed), &arr); err == nil {
			return sanitizeItems(arr), nil
		}
		// JSON object of label -> value pairs.
		var m map[string]any
		if err := json.Unmarshal([]byte(trimmed), &m); err == nil {
			keys := make([]string, 0, len(m))
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			var items []Item
			for _, k := range keys {
				items = append(items, Item{Label: k, Value: fmt.Sprint(m[k])})
			}
			return sanitizeItems(items), nil
		}
		return nil, errors.New("plugin produced invalid JSON")
	}
	var items []Item
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(stripANSI(line))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		label, value := "", line
		if i := strings.IndexAny(line, ":="); i > 0 {
			label = strings.TrimSpace(line[:i])
			value = strings.TrimSpace(line[i+1:])
		}
		items = append(items, Item{Label: label, Value: value})
		if len(items) >= 12 {
			break
		}
	}
	return sanitizeItems(items), nil
}

func sanitizeItems(in []Item) []Item {
	out := make([]Item, 0, len(in))
	for _, it := range in {
		it.Label = strings.TrimSpace(stripANSI(it.Label))
		it.Value = strings.TrimSpace(stripANSI(it.Value))
		if it.Value == "" && it.Label == "" {
			continue
		}
		if it.Label == "" {
			it.Label = ""
		}
		if len([]rune(it.Label)) > 28 {
			it.Label = string([]rune(it.Label)[:27]) + "…"
		}
		if len([]rune(it.Value)) > 160 {
			it.Value = string([]rune(it.Value)[:159]) + "…"
		}
		out = append(out, it)
		if len(out) >= 12 {
			break
		}
	}
	return out
}

// stripANSI removes ANSI escape sequences from plugin output.
func stripANSI(s string) string {
	var b strings.Builder
	inEsc := false
	for _, r := range s {
		if inEsc {
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				inEsc = false
			}
			continue
		}
		if r == 0x1b {
			inEsc = true
			continue
		}
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

type limitedBuffer struct {
	buf bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(b []byte) (int, error) {
	if l.max == 0 {
		l.max = 64 * 1024
	}
	if l.buf.Len() < l.max {
		remain := l.max - l.buf.Len()
		if len(b) > remain {
			b = b[:remain]
		}
		l.buf.Write(b)
	}
	return len(b), nil
}

func (l *limitedBuffer) String() string { return l.buf.String() }
