package protocol

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	examples := []struct {
		raw   string
		value any
	}{
		{`{"protocolVersion":0,"host":{"name":"creative-ink","version":"1.1.0"},"extension":{"id":"git","version":"0.1.0","dir":"/ext"},"workspace":{"root":"/project","trust":"trusted"},"granted":{"workspace":"write","exec":["git"],"network":true},"binaries":{"git":"/bin/git"},"config":{"plugin.git.autoRefresh":true},"locale":"es"}`, &InitializeParams{}},
		{`{"title":"Control de código","description":"main ↑1 ↓0","items":[{"id":"staged","label":"Cambios preparados","description":"2","icon":"folder","collapsible":"expanded","actions":["git.unstageAll"]},{"id":"f:informe.tex","parentId":"staged","label":"informe.tex","description":"capitulos","tooltip":"capitulos/informe.tex — Modificado","icon":"file","badge":"M","tone":"modified","command":"git.openDiff","actions":["git.unstage"],"data":{"path":"capitulos/informe.tex","area":"index"}}],"message":null}`, &GetChildrenResult{}},
		{`{"decorationId":"git-history.blame","path":"capitulos/informe.tex","version":17,"text":"texto","lines":[41]}`, &LineDecorationParams{}},
		{`{"items":[{"line":41,"text":"Ana, hace 3 días • corrige tabla","tooltip":"detalle","command":"git-history.openCommit","data":{"commit":"sha"}}]}`, &LineDecorationResult{}},
	}
	for _, tt := range examples {
		if e := json.Unmarshal([]byte(tt.raw), tt.value); e != nil {
			t.Fatal(e)
		}
		b, e := json.Marshal(tt.value)
		if e != nil {
			t.Fatal(e)
		}
		var a, c any
		if e = json.Unmarshal([]byte(tt.raw), &a); e != nil {
			t.Fatal(e)
		}
		if e = json.Unmarshal(b, &c); e != nil {
			t.Fatal(e)
		}
		if !reflect.DeepEqual(a, c) {
			t.Fatalf("round trip: %s", b)
		}
	}
}
func TestValidNames(t *testing.T) {
	for _, s := range []string{"file", "folder", "source-control", "check", "sync", "refresh", "add", "remove", "diff", "history", "commit", "branch", "tag", "warning", "error", "info", "terminal", "eye"} {
		if !ValidIcon(s) {
			t.Fatal(s)
		}
	}
	if ValidIcon("html") {
		t.Fatal("icon")
	}
	for _, s := range []string{"added", "modified", "deleted", "renamed", "untracked", "conflict", "ignored", "default"} {
		if !ValidTone(s) {
			t.Fatal(s)
		}
	}
	if ValidTone("red") {
		t.Fatal("tone")
	}
}
