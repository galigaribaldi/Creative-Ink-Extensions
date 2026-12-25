// Package manifest loads and validates extension manifests.
package manifest

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/galigaribaldi/Creative-Ink-Extensions/sdk/protocol"
)

var Reserved = []string{"help", "compile", "clean", "config", "trust", "guide", "status", "terminal", "templates", "plugins", "ci", "creative-ink", "core", "system"}
var idPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)
var execPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
var ciNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
var mainKeyPattern = regexp.MustCompile(`^(darwin|linux|windows)/(amd64|arm64)$`)

type Manifest struct {
	ManifestVersion int                   `json:"manifestVersion"`
	ID              string                `json:"id"`
	Name            string                `json:"name"`
	Version         string                `json:"version"`
	Publisher       string                `json:"publisher"`
	Description     string                `json:"description"`
	ProtocolVersion int                   `json:"protocolVersion"`
	Requires        Requires              `json:"requires"`
	Main            map[string]string     `json:"main"`
	Capabilities    protocol.Capabilities `json:"capabilities"`
	Activation      []string              `json:"activation"`
	Contributes     Contributions         `json:"contributes"`
}
type Requires struct {
	CreativeInk string `json:"creativeInk"`
}
type Contributions struct {
	Views         []View          `json:"views"`
	Commands      []Command       `json:"commands"`
	Decorations   []Decoration    `json:"decorations"`
	Configuration []Configuration `json:"configuration"`
}
type View struct {
	ID           string     `json:"id"`
	Title        string     `json:"title"`
	Icon         string     `json:"icon"`
	Kind         string     `json:"kind"`
	Location     string     `json:"location"`
	Input        *ViewInput `json:"input,omitempty"`
	TitleActions []string   `json:"titleActions,omitempty"`
}
type ViewInput struct {
	Placeholder   string `json:"placeholder"`
	SubmitCommand string `json:"submitCommand"`
}
type Command struct {
	ID    string     `json:"id"`
	Title string     `json:"title"`
	Icon  string     `json:"icon,omitempty"`
	CI    *CICommand `json:"ci,omitempty"`
}
type CICommand struct {
	Name        string `json:"name"`
	Usage       string `json:"usage"`
	Description string `json:"description"`
}
type Decoration struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}
type Configuration struct {
	Key         string   `json:"key"`
	Type        string   `json:"type"`
	Default     any      `json:"default"`
	Values      []string `json:"values,omitempty"`
	Scopes      []string `json:"scopes"`
	Description string   `json:"description"`
}

func Load(dir string) (*Manifest, error) {
	f, err := os.Open(filepath.Join(dir, "extension.json"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > 1<<20 {
		return nil, errors.New("manifiesto mayor de 1 MiB")
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	var m Manifest
	if err = dec.Decode(&m); err != nil {
		return nil, err
	}
	var extra any
	if err = dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, errors.New("contenido adicional en el manifiesto")
		}
		return nil, err
	}
	return &m, nil
}
func validPath(p string) bool {
	if p == "" || strings.ContainsRune(p, 0) || filepath.IsAbs(p) || filepath.VolumeName(p) != "" || strings.HasPrefix(p, "\\") || strings.Contains(p, "\\") || strings.Contains(p, ":") {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}
func (m *Manifest) Validate() error {
	var problems []string
	add := func(s string) { problems = append(problems, s) }
	if m.ManifestVersion != 0 || m.ProtocolVersion != protocol.ProtocolVersion {
		add("versión de manifiesto o protocolo inválida")
	}
	if !idPattern.MatchString(m.ID) {
		add("id inválido")
	}
	for _, id := range Reserved {
		if m.ID == id {
			add("id reservado")
		}
	}
	for field, value := range map[string]string{"name": m.Name, "version": m.Version, "publisher": m.Publisher} {
		if value == "" {
			add("campo obligatorio vacío: " + field)
		}
	}
	if len(m.Main) == 0 {
		add("main vacío")
	}
	for k, p := range m.Main {
		if k != "darwin/universal" && !mainKeyPattern.MatchString(k) {
			add("clave main inválida: " + k)
		}
		if !validPath(p) {
			add("ruta main inválida: " + k)
		}
	}
	executables := map[string]bool{}
	for _, name := range m.Capabilities.Exec {
		if !execPattern.MatchString(name) || strings.Contains(name, "..") {
			add("capabilities.exec inválido: " + name)
		}
		if executables[name] {
			add("capabilities.exec repetido: " + name)
		}
		executables[name] = true
	}
	switch m.Capabilities.Workspace {
	case "none", "read", "write":
	default:
		add("capacidad workspace inválida")
	}
	commands := map[string]bool{}
	names := map[string]bool{}
	for _, c := range m.Contributes.Commands {
		if !strings.HasPrefix(c.ID, m.ID+".") || len(c.ID) <= len(m.ID)+1 {
			add("id de comando inválido: " + c.ID)
		}
		if commands[c.ID] {
			add("id de comando repetido: " + c.ID)
		}
		commands[c.ID] = true
		if c.Title == "" {
			add("title de comando vacío: " + c.ID)
		}
		if c.Icon != "" && !protocol.ValidIcon(c.Icon) {
			add("icono inválido: " + c.Icon)
		}
		if c.CI != nil {
			if !ciNamePattern.MatchString(c.CI.Name) {
				add("ci.name inválido: " + c.CI.Name)
			}
			if names[c.CI.Name] {
				add("ci.name repetido: " + c.CI.Name)
			}
			names[c.CI.Name] = true
		}
	}
	views := map[string]bool{}
	for _, v := range m.Contributes.Views {
		if !strings.HasPrefix(v.ID, m.ID+".") || len(v.ID) <= len(m.ID)+1 {
			add("id de vista inválido: " + v.ID)
		}
		if views[v.ID] {
			add("id de vista repetido: " + v.ID)
		}
		views[v.ID] = true
		if v.Title == "" {
			add("title de vista vacío: " + v.ID)
		}
		if v.Kind != "list" && v.Kind != "tree" {
			add("kind de vista inválido: " + v.ID)
		}
		if v.Location != "sidebar" {
			add("location de vista inválida: " + v.ID)
		}
		if !protocol.ValidIcon(v.Icon) {
			add("icono de vista inválido: " + v.ID)
		}
		if v.Input != nil && !commands[v.Input.SubmitCommand] {
			add("comando no declarado: " + v.Input.SubmitCommand)
		}
		for _, action := range v.TitleActions {
			if !commands[action] {
				add("comando no declarado: " + action)
			}
		}
	}
	decorations := map[string]bool{}
	for _, d := range m.Contributes.Decorations {
		if !strings.HasPrefix(d.ID, m.ID+".") || len(d.ID) <= len(m.ID)+1 {
			add("id de decoración inválido: " + d.ID)
		}
		if decorations[d.ID] {
			add("id de decoración repetido: " + d.ID)
		}
		decorations[d.ID] = true
		if d.Kind != "line" {
			add("kind de decoración inválido: " + d.ID)
		}
	}
	configuration := map[string]bool{}
	for _, c := range m.Contributes.Configuration {
		if configuration[c.Key] {
			add("clave de configuración repetida: " + c.Key)
		}
		configuration[c.Key] = true
		if !strings.HasPrefix(c.Key, "plugin."+m.ID+".") || len(c.Key) <= len("plugin."+m.ID+".") {
			add("clave de configuración inválida: " + c.Key)
		}
		switch c.Type {
		case "bool", "string", "list":
		case "enum":
			if len(c.Values) == 0 {
				add("enum sin valores: " + c.Key)
			}
		default:
			add("tipo de configuración inválido: " + c.Key)
		}
		for _, s := range c.Scopes {
			if s != "user" && s != "project" {
				add("scope inválido: " + s)
			}
		}
	}
	for _, a := range m.Activation {
		if a == "onStartup" {
			continue
		}
		ok := strings.HasPrefix(a, "workspaceContains:") && len(a) > len("workspaceContains:") ||
			strings.HasPrefix(a, "onCommand:") && strings.TrimPrefix(a, "onCommand:") == m.ID ||
			strings.HasPrefix(a, "onView:") && views[strings.TrimPrefix(a, "onView:")] ||
			strings.HasPrefix(a, "onDecoration:") && decorations[strings.TrimPrefix(a, "onDecoration:")]
		if !ok {
			add("activación inválida: " + a)
		}
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}
func (m *Manifest) Executable(dir, goos, goarch string) (string, error) {
	p, ok := m.Main[goos+"/"+goarch]
	if !ok && goos == "darwin" {
		p, ok = m.Main["darwin/universal"]
	}
	if !ok || !validPath(p) {
		return "", fmt.Errorf("ejecutable no disponible o ruta inválida para %s/%s", goos, goarch)
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	target, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(p)))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", errors.New("el ejecutable está fuera de la carpeta de la extensión")
	}
	info, err := os.Stat(target)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("el ejecutable no es un archivo regular")
	}
	return target, nil
}
