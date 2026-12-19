package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestParseOutputLines(t *testing.T) {
	items, err := ParseOutput("# comment\nGit: main (clean)\nWeather = +3C\nplain note\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("want 3 items, got %d: %+v", len(items), items)
	}
	if items[0].Label != "Git" || items[0].Value != "main (clean)" {
		t.Errorf("bad first item: %+v", items[0])
	}
	if items[1].Label != "Weather" || items[1].Value != "+3C" {
		t.Errorf("bad second item: %+v", items[1])
	}
	if items[2].Label != "" || items[2].Value != "plain note" {
		t.Errorf("bad third item: %+v", items[2])
	}
}

func TestParseOutputJSON(t *testing.T) {
	items, err := ParseOutput(`{"items":[{"label":"Systemd","value":"0 failed","accent":"#fff"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Label != "Systemd" || items[0].Value != "0 failed" {
		t.Fatalf("unexpected items: %+v", items)
	}
	items, err = ParseOutput(`[{"label":"A","value":"1"},{"label":"B","value":"2"}]`)
	if err != nil || len(items) != 2 {
		t.Fatalf("array parse failed: %v %+v", err, items)
	}
	if _, err := ParseOutput(`{not json`); err == nil {
		t.Fatalf("expected error for malformed JSON")
	}
}

func TestParseOutputStripsANSI(t *testing.T) {
	items, err := ParseOutput("\x1b[31mRed\x1b[0m: \x1b[1mvalue\x1b[0m")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Label != "Red" || items[0].Value != "value" {
		t.Fatalf("ANSI not stripped: %+v", items)
	}
}

func TestDiscoverAndRun(t *testing.T) {
	dir := t.TempDir()
	pdir := filepath.Join(dir, "hello")
	if err := os.MkdirAll(pdir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"hello","description":"test","command":["sh","run.sh"],"interval":0,"timeout_ms":2000}`
	if err := os.WriteFile(filepath.Join(pdir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
read line
echo "Greeting: hello from plugin"
`
	if err := os.WriteFile(filepath.Join(pdir, "run.sh"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	// A broken manifest must be reported, not crash discovery.
	bad := filepath.Join(dir, "broken")
	if err := os.MkdirAll(bad, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bad, "plugin.json"), []byte(`{"name":`), 0o644); err != nil {
		t.Fatal(err)
	}
	list, errs := Discover([]string{dir})
	if len(errs) != 1 {
		t.Fatalf("want 1 manifest error, got %v", errs)
	}
	if len(list) != 1 || list[0].Name != "hello" {
		t.Fatalf("unexpected discovery: %+v", list)
	}
	res := Run(list[0], []byte(`{"user":"tester"}`), "aurora")
	if res.Err != nil {
		t.Fatalf("plugin run failed: %v", res.Err)
	}
	if len(res.Items) != 1 || res.Items[0].Label != "Greeting" || res.Items[0].Value != "hello from plugin" {
		t.Fatalf("unexpected items: %+v", res.Items)
	}
}

func TestCommandSpecUnmarshal(t *testing.T) {
	var m Manifest
	if err := json.Unmarshal([]byte(`{"name":"x","command":"sh -c 'echo hi'","description":"d"}`), &m); err != nil {
		t.Fatal(err)
	}
	if len(m.Command) != 3 || m.Command[0] != "sh" || m.Command[2] != "echo hi" {
		t.Fatalf("bad split: %#v", m.Command)
	}
}
