package manifest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) Manifest {
	t.Helper()
	b, e := os.ReadFile("testdata/valid.json")
	if e != nil {
		t.Fatal(e)
	}
	var m Manifest
	if e = json.Unmarshal(b, &m); e != nil {
		t.Fatal(e)
	}
	return m
}
func TestValidate(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Manifest)
	}{
		{"manifest version", func(m *Manifest) { m.ManifestVersion = 1 }}, {"protocol version", func(m *Manifest) { m.ProtocolVersion = 1 }}, {"id", func(m *Manifest) { m.ID = "A" }}, {"reserved", func(m *Manifest) { m.ID = "help" }}, {"main empty", func(m *Manifest) { m.Main = nil }}, {"main absolute", func(m *Manifest) { m.Main["x"] = "/bin/x" }}, {"main traversal", func(m *Manifest) { m.Main["x"] = "bin/../x" }}, {"workspace", func(m *Manifest) { m.Capabilities.Workspace = "all" }}, {"command id", func(m *Manifest) { m.Contributes.Commands[0].ID = "bad" }}, {"ci duplicate", func(m *Manifest) { m.Contributes.Commands[1].CI = &CICommand{Name: "commit"} }}, {"view kind", func(m *Manifest) { m.Contributes.Views[0].Kind = "html" }}, {"view location", func(m *Manifest) { m.Contributes.Views[0].Location = "editor" }}, {"view icon", func(m *Manifest) { m.Contributes.Views[0].Icon = "html" }}, {"submit", func(m *Manifest) { m.Contributes.Views[0].Input.SubmitCommand = "git.missing" }}, {"actions", func(m *Manifest) { m.Contributes.Views[0].TitleActions = []string{"git.missing"} }}, {"config key", func(m *Manifest) { m.Contributes.Configuration[0].Key = "other" }}, {"config type", func(m *Manifest) { m.Contributes.Configuration[0].Type = "number" }}, {"enum", func(m *Manifest) { m.Contributes.Configuration[0].Type = "enum" }}, {"scope", func(m *Manifest) { m.Contributes.Configuration[0].Scopes = []string{"system"} }}, {"activation", func(m *Manifest) { m.Activation = []string{"unknown:x"} }},
	}
	m := fixture(t)
	if e := m.Validate(); e != nil {
		t.Fatal(e)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := fixture(t)
			tt.change(&m)
			if m.Validate() == nil {
				t.Fatal("expected error")
			}
		})
	}
	b, err := os.ReadFile("testdata/abridged-invalid.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	e := m.Validate()
	if e == nil || !strings.Contains(e.Error(), "git.sync") || !strings.Contains(e.Error(), "git.refresh") {
		t.Fatalf("missing command errors: %v", e)
	}
}
func TestLoad(t *testing.T) {
	d := t.TempDir()
	path := filepath.Join(d, "extension.json")
	b, e := os.ReadFile("testdata/valid.json")
	if e != nil {
		t.Fatal(e)
	}
	for _, tt := range []struct {
		name string
		data string
		ok   bool
	}{{"valid", string(b), true}, {"unknown", `{"capabilities":{"unknown":true}}`, false}, {"trailing", `{} {}`, false}, {"large", strings.Repeat(" ", 1<<20+1), false}} {
		t.Run(tt.name, func(t *testing.T) {
			if e := os.WriteFile(path, []byte(tt.data), 0600); e != nil {
				t.Fatal(e)
			}
			_, e := Load(d)
			if (e == nil) != tt.ok {
				t.Fatalf("error: %v", e)
			}
		})
	}
	if _, e := Load(filepath.Join(d, "missing")); e == nil {
		t.Fatal("missing file")
	}
}
func TestExecutable(t *testing.T) {
	d := t.TempDir()
	outside := t.TempDir()
	if e := os.WriteFile(filepath.Join(d, "exact"), []byte("x"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(outside, "target"), []byte("x"), 0600); e != nil {
		t.Fatal(e)
	}
	m := Manifest{Main: map[string]string{"darwin/arm64": "exact", "darwin/universal": "exact", "linux/amd64": "link"}}
	p, e := m.Executable(d, "darwin", "arm64")
	if e != nil || filepath.Base(p) != "exact" {
		t.Fatalf("%s %v", p, e)
	}
	if _, e = m.Executable(d, "darwin", "amd64"); e != nil {
		t.Fatal(e)
	}
	if _, e = m.Executable(d, "windows", "amd64"); e == nil {
		t.Fatal("missing target")
	}
	if e = os.Symlink(filepath.Join(outside, "target"), filepath.Join(d, "link")); e != nil {
		t.Skip(e)
	}
	if _, e = m.Executable(d, "linux", "amd64"); e == nil {
		t.Fatal("escaped symlink")
	}
}
