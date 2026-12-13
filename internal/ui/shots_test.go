//go:build shots

package ui

// The README's screenshots: each scene drives a real editor over a small
// fixture project and draws it, and the cells are written out as an HTML
// terminal window that docs/screenshots/shoot.sh turns into PNGs.
//
//	go test -tags shots -run TestShots ./internal/ui -args -out DIR -theme dark

import (
	"flag"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
	"github.com/synthlike/hiss/internal/core"
)

var (
	shotsOut   = flag.String("out", "", "directory for the HTML scenes")
	shotsTheme = flag.String("theme", "dark", "dark or light")
)

const shotW, shotH = 104, 32

// palette is a terminal's colours: its default foreground and background,
// then the 16 ANSI colours.
type palette struct {
	fg, bg, bar string
	ansi        [16]string
}

var palettes = map[string]palette{
	"dark": {fg: "#d5d8de", bg: "#1e2128", bar: "#2a2d35", ansi: [16]string{
		"#3b4048", "#be5046", "#98c379", "#e5c07b", "#2c4a7a", "#c678dd", "#56b6c2", "#abb2bf",
		"#7f848e", "#e06c75", "#b5e890", "#e5c07b", "#61afef", "#d58ce8", "#7fd8e0", "#ffffff"}},
	"light": {fg: "#24292f", bg: "#fafaf8", bar: "#ebebea", ansi: [16]string{
		"#24292f", "#a1260d", "#1a7f37", "#8a6100", "#0b3d91", "#8250df", "#0e7c86", "#6e7781",
		"#8c959f", "#cf222e", "#2da44e", "#9a6700", "#0550ae", "#bf3989", "#1b7c83", "#ffffff"}},
}

const greetGo = `package server

import (
	"net/http"
)

// greet welcomes a visitor by name.
func greet(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		name = "world"
	}
	w.Write([]byte("Hello, " + name + "!"))
}

// Routes maps paths to handlers.
func Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /hello", greet)
	return mux
}
`

const greetTestGo = `package server

import (
	"net/http/httptest"
	"testing"
)

func TestGreet(t *testing.T) {
	rec := httptest.NewRecorder()
	Routes().ServeHTTP(rec, httptest.NewRequest("GET", "/hello?name=Ada", nil))
	if got := rec.Body.String(); got != "Hello, Ada!" {
		t.Errorf("body = %q", got)
	}
}

func TestGreetDefault(t *testing.T) {
	rec := httptest.NewRecorder()
	Routes().ServeHTTP(rec, httptest.NewRequest("GET", "/hello", nil))
	if got := rec.Body.String(); got != "Hello, world!" {
		t.Errorf("body = %q", got)
	}
}
`

const mainGo = `package main

import (
	"log"
	"net/http"

	"example.com/greet/server"
)

func main() {
	log.Println("listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", server.Routes()))
}
`

const readme = "# greet\n\nA tiny HTTP service that says hello.\n\n    curl localhost:8080/hello?name=Ada\n\nIt answers in plain text.\n"

// scene is one screenshot: set up the editor, then it's drawn.
type scene struct {
	name  string
	setup func(t *testing.T, s *studio)
}

// studio is a fixture project and the editor open on it.
type studio struct {
	root string
	ed   *core.Editor
}

func (s *studio) path(rel string) string { return filepath.Join(s.root, rel) }

func (s *studio) keys(ks ...string) {
	for _, k := range ks {
		s.ed.HandleKey(k)
	}
}

// typeText types s, as into the command line or a picker.
func (s *studio) typeText(text string) {
	for _, r := range text {
		k := string(r)
		if r == ' ' {
			k = "space"
		}
		s.ed.HandleKey(k)
	}
}

func (s *studio) open(t *testing.T, rel string) {
	t.Helper()
	b, err := s.ed.OpenBuffer(s.path(rel))
	if err != nil {
		t.Fatal(err)
	}
	s.ed.SwitchTo(b)
}

// change replaces old with new in a fixture file on disk, as an agent's own
// edit tool would, and lets the editor reread it.
func (s *studio) change(t *testing.T, rel, old, new string) {
	t.Helper()
	data, err := os.ReadFile(s.path(rel))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), old) {
		t.Fatalf("%s lacks %q", rel, old)
	}
	if err := os.WriteFile(s.path(rel), []byte(strings.Replace(string(data), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	s.ed.RefreshVisible()
}

// git runs git in the fixture project.
func (s *studio) git(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = s.root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %s", args, out)
	}
}

// write writes files into the fixture project.
func (s *studio) write(t *testing.T, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		if err := os.MkdirAll(filepath.Dir(s.path(rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(s.path(rel), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// runKeys presses keys that start a run, and any after it (such as y at a
// confirm prompt), then waits for the run to finish.
func (s *studio) runKeys(t *testing.T, keys ...string) {
	t.Helper()
	ch := make(chan func(*core.Editor), 64)
	s.ed.Post = func(f func(*core.Editor)) { ch <- f }
	s.keys(keys...)
	timeout := time.After(60 * time.Second)
	for s.ed.Running() != "" {
		select {
		case f := <-ch:
			f(s.ed)
		case <-timeout:
			t.Fatal("run timed out")
		}
	}
}

// runRules is the fixture's .hissrun: two environments, staging asking first,
// and rules for SQL and HTTP.
const runRules = `[env]
name   = dev
source = .hiss/env/dev.sh

[env]
name    = staging
source  = .hiss/env/staging.sh
confirm = true

[sql]
match = *.sql
cmd   = sqlite3 -init /dev/null -header -column "$DB"

[http]
match = *.http
cmd   = sh
`

const helloHTTP = `# Requests against the greet service. $BASE_URL and $TOKEN come from the
# active env: :env staging, or :env dev for localhost.

# Is it up?
curl -sS "$BASE_URL/healthz"

# Greet Ada, with the response headers.
curl -sS -i "$BASE_URL/hello?name=Ada" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Accept: application/json"

# Without a name, the default greeting.
curl -sS "$BASE_URL/hello" \
  -H "Authorization: Bearer $TOKEN"

# Record a visit.
curl -sS -X POST "$BASE_URL/visits" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name": "Ada"}'
`

// jsonChange switches the greeting to JSON on disk: three hunks in two
// files, after committing the fixture so git sees them as a change.
func (s *studio) jsonChange(t *testing.T) {
	s.git(t, "init", "-q")
	s.git(t, "add", "-A")
	s.git(t, "commit", "-qm", "greet")
	s.change(t, "server/hello.go", "\t\"net/http\"\n", "\t\"encoding/json\"\n\t\"net/http\"\n")
	s.change(t, "server/hello.go", "\tw.Write([]byte(\"Hello, \" + name + \"!\"))\n",
		"\tw.Header().Set(\"Content-Type\", \"application/json\")\n"+
			"\tjson.NewEncoder(w).Encode(map[string]string{\n"+
			"\t\t\"message\": \"Hello, \" + name + \"!\",\n"+
			"\t})\n")
	s.change(t, "server/hello_test.go", "got != \"Hello, Ada!\"", "got != `{\"message\":\"Hello, Ada!\"}`+\"\\n\"")
}

var scenes = []scene{
	{"map", func(t *testing.T, s *studio) {
		handler := s.path("server/hello.go")
		tests := s.path("server/hello_test.go")
		err := s.ed.ShowTrail("agent", "How GET /hello works", []core.StepInput{
			{Path: s.path("cmd/greet/main.go"), Line: 11, ID: "main", Title: "main()", Subtitle: "Listen on :8080"},
			{Path: handler, Line: 17, End: 21, ID: "routes", Parent: "main", Title: "Routes()", Subtitle: "Build the router"},
			{Path: handler, Line: 19, ID: "get", Parent: "routes", Title: "GET /hello", Subtitle: "Match the request"},
			{Path: handler, Line: 9, End: 12, ID: "name", Parent: "get", Title: "greet()", Subtitle: "Choose a name",
				Note: "Get returns an empty string for both /hello and /hello?name=. Both requests get the same greeting."},
			{Path: handler, Line: 13, ID: "named", Parent: "name", Title: "With a name", Subtitle: "Hello, Ada!"},
			{Path: tests, Line: 8, End: 14, Parent: "named", Title: "TestGreet", Subtitle: "Check the supplied name"},
			{Path: handler, Line: 10, End: 12, ID: "default", Parent: "name", Title: "Without a name", Subtitle: "Hello, world!"},
			{Path: tests, Line: 16, End: 22, Parent: "default", Title: "TestGreetDefault", Subtitle: "Check the fallback"},
		})
		if err != nil {
			t.Fatal(err)
		}
		s.keys("space", "m", "j", "j", "j")
	}},
	{"review-map", func(t *testing.T, s *studio) {
		s.open(t, "server/hello.go")
		s.jsonChange(t)
		handler := s.path("server/hello.go")
		tests := s.path("server/hello_test.go")
		_, _, err := s.ed.ShowReview("agent", "JSON greetings", "", nil, []core.StepInput{
			{Path: handler, Line: 21, End: 25, Group: "Request", Context: true, Title: "Route GET /hello", Note: "The endpoint stays the same."},
			{Path: handler, Line: 4, Group: "Response", Title: "Import encoding/json"},
			{Path: handler, Line: 14, End: 17, Group: "Response", Title: "Encode the greeting", Note: "The response now wraps the greeting in a message field. Clients that read plain text will need to change."},
			{Path: tests, Line: 11, Group: "Tests", Title: "Check the JSON body", Note: "The encoder appends a newline."},
			{Path: tests, Line: 16, End: 22, Group: "Tests", Context: true, Title: "Check the fallback", Note: "This test still expects plain text."},
		})
		if err != nil {
			t.Fatal(err)
		}
		s.keys("space", "m", "j", "+", "#")
		s.typeText("What about clients that still expect plain text?")
		s.keys("enter")
		s.ed.TakeNews()
		if err := s.ed.ReplyStep("agent", 3, "They would break. We can check the Accept header and keep plain text as the default."); err != nil {
			t.Fatal(err)
		}
		s.keys("k", "j")
		if s.ed.Picker.MapStep() != s.ed.Trail().Steps[2] || s.ed.Picker.ReviewProgress() != "1/3 reviewed" {
			t.Fatal("expected to preview the JSON response")
		}
	}},
	{"review", func(t *testing.T, s *studio) {
		s.open(t, "server/hello.go")
		s.jsonChange(t)
		_, _, err := s.ed.ShowReview("agent", "JSON greetings", "", nil, []core.StepInput{
			{Path: s.path("server/hello.go"), Line: 14, End: 17, Note: "The body is JSON now; clients that read plain text break."},
			{Path: s.path("server/hello_test.go"), Line: 11, Note: "The test expects the encoder's trailing newline."},
		})
		if err != nil {
			t.Fatal(err)
		}
		s.keys("+") // accept the import; the cursor moves on to the body
		s.keys("#")
		s.typeText("Should errors be JSON too?")
		s.keys("enter")
		s.ed.TakeNews()
		if err := s.ed.ReplyStep("agent", 2, "Yes: I'll add a small helper so every response has the same shape."); err != nil {
			t.Fatal(err)
		}
	}},
	{"code-tour", func(t *testing.T, s *studio) {
		s.open(t, "server/hello.go")
		err := s.ed.ShowTrail("agent", "How a request becomes a response", []core.StepInput{
			{Path: s.path("cmd/greet/main.go"), Line: 11, Note: "main serves the routes on :8080."},
			{Path: s.path("server/hello.go"), Line: 19, Note: "The router matches GET /hello and calls greet."},
			{Path: s.path("server/hello.go"), Line: 9, End: 12, Note: "Read the visitor's name; fall back to a friendly default."},
			{Path: s.path("server/hello.go"), Line: 13, Note: "Write the greeting as plain text."},
		})
		if err != nil {
			t.Fatal(err)
		}
		comment := func(text string) {
			s.keys("#")
			s.typeText(text)
			s.keys("enter")
		}
		reply := func(n int, text string) {
			s.ed.TakeNews()
			if err := s.ed.ReplyStep("agent", n, text); err != nil {
				t.Fatal(err)
			}
		}
		s.keys("]", "s", "]", "s") // show_trail opened step 1
		comment("What if the name has HTML in it?")
		reply(3, "It's sent as text/plain, so browsers show it as text. Worth escaping once we answer in JSON or HTML.")
		s.keys("]", "s")
		comment("Could this be JSON?")
		reply(4, "Yes, two lines:\nw.Header().Set(\"Content-Type\", \"application/json\")\njson.NewEncoder(w).Encode(map[string]string{\"message\": ...})\nShall I make it, with the test?")
		comment("Yes, but keep plain text for curl users")
		reply(4, "Will do: JSON by default, text/plain when Accept asks for it.")
		s.keys("[", "s", "]", "s")
	}},
	{"run-http", func(t *testing.T, s *studio) {
		// A stand-in for the staging server: the JSON greeting, without a
		// Date header so the shot stays the same.
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			name := r.URL.Query().Get("name")
			if name == "" {
				name = "world"
			}
			w.Header()["Date"] = nil
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, "{\"message\":\"Hello, %s!\"}\n", name)
		}))
		t.Cleanup(srv.Close)
		s.write(t, map[string]string{
			".hissrun":              runRules,
			".hiss/env/dev.sh":      "BASE_URL=http://localhost:8080\nTOKEN=dev\n",
			".hiss/env/staging.sh":  "BASE_URL=" + srv.URL + "\nTOKEN=$(cat ~/.config/greet/staging-token 2>/dev/null)\n",
			".hiss/runs/hello.http": helloHTTP,
		})
		t.Setenv("HOME", t.TempDir()) // no ~/.curlrc
		s.open(t, ".hiss/runs/hello.http")
		s.ed.HandleKey(":")
		s.typeText("env staging")
		s.keys("enter")
		s.ed.HandleKey(":")
		s.typeText("8")
		s.keys("enter")
		s.runKeys(t, "enter", "y") // staging asks first
	}},
}

func TestShots(t *testing.T) {
	if *shotsOut == "" {
		t.Skip("no -out")
	}
	pal, ok := palettes[*shotsTheme]
	if !ok {
		t.Fatalf("unknown theme %q", *shotsTheme)
	}
	if *shotsTheme == "light" {
		UseLightTheme()
	}
	for _, sc := range scenes {
		t.Run(sc.name, func(t *testing.T) {
			root := t.TempDir()
			for rel, content := range map[string]string{
				"go.mod":               "module example.com/greet\n\ngo 1.27\n",
				"server/hello.go":      greetGo,
				"server/hello_test.go": greetTestGo,
				"cmd/greet/main.go":    mainGo,
				"README.md":            readme,
			} {
				p := filepath.Join(root, rel)
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			ed := core.New(core.Scratch())
			ed.Root = root
			height := shotH
			if sc.name == "review-map" {
				height = 18
			}
			ed.Resize(shotW, height)
			s := &studio{root: root, ed: ed}
			sc.setup(t, s)
			ed.Toast = core.Toast{}
			g := newGrid(shotW, height)
			Draw(g, ed)
			title := "hiss — " + ed.Buf.Name
			file := filepath.Join(*shotsOut, fmt.Sprintf("%s-%s.html", sc.name, *shotsTheme))
			if err := os.WriteFile(file, []byte(windowHTML(g, pal, title)), 0o644); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func (p palette) colour(c color.Color, def string) string {
	switch {
	case c == color.Default:
		return def
	case c >= color.XTerm0 && c <= color.XTerm15:
		return p.ansi[c-color.XTerm0]
	}
	return fmt.Sprintf("#%06x", c.Hex())
}

// css renders a cell's style.
func (p palette) css(st tcell.Style) string {
	fg, bg := p.colour(st.GetForeground(), p.fg), p.colour(st.GetBackground(), "")
	if st.HasReverse() {
		if bg == "" {
			bg = p.bg
		}
		fg, bg = bg, fg
	}
	var b strings.Builder
	if st.HasDim() {
		fmt.Fprintf(&b, "color:color-mix(in srgb,%s 55%%,%s);", fg, p.bg)
	} else {
		fmt.Fprintf(&b, "color:%s;", fg)
	}
	if bg != "" {
		fmt.Fprintf(&b, "background:%s;", bg)
	}
	if st.HasBold() {
		b.WriteString("font-weight:700;")
	}
	if st.HasItalic() {
		b.WriteString("font-style:italic;")
	}
	if u := st.GetUnderlineStyle(); u != tcell.UnderlineStyleNone {
		kind := "solid"
		switch u {
		case tcell.UnderlineStyleCurly:
			kind = "wavy"
		case tcell.UnderlineStyleDotted:
			kind = "dotted"
		}
		fmt.Fprintf(&b, "text-decoration:underline %s %s;", kind, p.colour(st.GetUnderlineColor(), fg))
	}
	return b.String()
}

func windowHTML(g *grid, p palette, title string) string {
	var rows strings.Builder
	for y := range g.h {
		rows.WriteString(`<div class="r">`)
		for x := 0; x < g.w; {
			css := p.css(g.styles[y][x])
			end := x
			for end < g.w && p.css(g.styles[y][end]) == css {
				end++
			}
			fmt.Fprintf(&rows, `<span style="%s">%s</span>`, css, html.EscapeString(string(g.cells[y][x:end])))
			x = end
		}
		rows.WriteString("</div>\n")
	}
	return fmt.Sprintf(`<!doctype html>
<meta charset="utf-8">
<style>
:root { --cw: 9.6px; --lh: 22px; }
html, body { margin: 0; background: %[2]s; }
.win { width: calc(%[4]d * var(--cw) + 40px); background: %[2]s; }
.bar { height: 40px; background: %[3]s; position: relative; font: 500 13px -apple-system, "Helvetica Neue", sans-serif; color: color-mix(in srgb, %[1]s 70%%, %[3]s); display: flex; align-items: center; justify-content: center; }
.dots { position: absolute; left: 16px; top: 14px; display: flex; gap: 8px; }
.dots i { width: 12px; height: 12px; border-radius: 50%%; display: block; }
.term { padding: 14px 20px 16px; font: 16px Menlo, monospace; }
.r { height: var(--lh); white-space: pre; }
.r span { display: inline-block; height: var(--lh); line-height: var(--lh); vertical-align: top; }
</style>
<div class="win">
<div class="bar"><div class="dots"><i style="background:#ff5f57"></i><i style="background:#febc2e"></i><i style="background:#28c840"></i></div>%[5]s</div>
<div class="term">
%[6]s</div>
</div>
`, p.fg, p.bg, p.bar, g.w, html.EscapeString(title), rows.String())
}
