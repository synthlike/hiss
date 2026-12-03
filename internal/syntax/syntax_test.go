package syntax

import (
	"fmt"
	"strings"
	"testing"
)

// marks renders spans as "kind:text" for readable comparisons.
func marks(src string, spans []Span) string {
	names := []string{"plain", "comment", "string", "number", "keyword", "heading", "strong", "emphasis", "good", "bad"}
	var out []string
	for _, s := range spans {
		out = append(out, fmt.Sprintf("%s:%s", names[s.Kind], src[s.Start:s.End]))
	}
	return strings.Join(out, " | ")
}

func TestLex(t *testing.T) {
	cases := []struct {
		lang      *Lang
		src, want string
	}{
		{Go, `func f() int { return 42 } // done`,
			"keyword:func | keyword:return | number:42 | comment:// done"},
		{Go, `s := "a \"q\" b" + 'x'`, `string:"a \"q\" b" | string:'x'`},
		{Go, "r := `one\ntwo` /* c\nd */ x2 := 0x1F",
			"string:`one\ntwo` | comment:/* c\nd */ | number:0x1F"},
		{Go, `"unterminated` + "\nreturn", `string:"unterminated | keyword:return`},
		{Go, `formatted iffy elsewhere`, ""}, // keywords only as whole words
		{CLike, `const x = 'a'; // js`, "keyword:const | string:'a' | comment:// js"},
		{Hash, `def f(): # py` + "\n" + `  return None`, "keyword:def | comment:# py | keyword:return | keyword:None"},
		{JSON, `{"a": [1, true, null]}`, `string:"a" | number:1 | keyword:true | keyword:null`},
		{SQL, "SELECT id -- x\nfrom notes where body = 'hi' /* c */", "keyword:SELECT | comment:-- x | keyword:from | keyword:where | string:'hi' | comment:/* c */"},
		{HTTP, `# get` + "\n" + `curl -sS -X POST "$U/a" | jq .`, `comment:# get | keyword:curl | keyword:POST | string:"$U/a" | keyword:jq`},
		{HCL, `resource "aws_s3_bucket" "b" { count = 2 } # x`, `keyword:resource | string:"aws_s3_bucket" | string:"b" | keyword:count | number:2 | comment:# x`},
		{Docker, "FROM golang:1.25 AS build\nrun go build # bin", "keyword:FROM | number:1.25 | keyword:AS | keyword:run | comment:# bin"},
		{Markdown, "# Title\n#hashtag\nSub\n===", "heading:# Title | heading:==="},
		{Markdown, "- a **b** and *c*, not snake_case_name", "number:- | strong:**b** | emphasis:*c*"},
		{Markdown, "1. see [docs](https://x.y) and `a*b*`", "number:1. | keyword:[docs] | comment:(https://x.y) | string:`a*b*`"},
		{Markdown, "```go\n# not a heading\n```\n> quote\n---", "string:```go | string:# not a heading | string:``` | comment:> quote | comment:---"},
		{Markdown, "<!-- a\nb --> after\n2 * 3 * 4", "comment:<!-- a\nb -->"},
		{Solidity, "contract C { uint256 x = 0xff; bytes32 y; uint7 z; } // c", "keyword:contract | keyword:uint256 | number:0xff | keyword:bytes32 | comment:// c"},
		{Solidity, `string s = 'it' ; emit Log(unicode"a\"b", 1 ether);` + "\n/// @notice x\n/* y */",
			`keyword:string | string:'it' | keyword:emit | string:"a\"b" | number:1 | keyword:ether | comment:/// @notice x | comment:/* y */`},
		{Lisp, "(defn add-one? [x] ; c\n  (let [s \"a\\\"b\" c \\( k :key] (+ x 1/2 -3.5e2 .5)))",
			`keyword:defn | comment:; c | keyword:let | string:"a\"b" | string:\( | number::key | number:1/2 | number:-3.5e2 | number:.5`},
		{Lisp, "#| block\n|# (define-syntax my-let #\\space 'if #t \"two\nlines\")",
			"comment:#| block\n|# | keyword:define-syntax | string:#\\space | keyword:if | keyword:#t | string:\"two\nlines\""},
		{Hurl, "# login\nPOST https://x.io:8080/v1/{{id}}#frag\nAuthorization: Bearer {{token}}\n```json\n{\"n\": 1} # body\n```\nHTTP/1.1 200\n[Asserts]\njsonpath \"$.n\" == 1 # one\nheader \"Etag\" not exists",
			"comment:# login | keyword:POST | number:{{id}} | number:{{token}} | string:```json | string:{\"n\": 1} # body | string:``` | " +
				"keyword:HTTP/1.1 | number:200 | heading:[Asserts] | keyword:jsonpath | string:\"$.n\" | number:1 | comment:# one | keyword:header | string:\"Etag\" | keyword:not | keyword:exists"},
		// Section lines can end with a comment, as in hurl; anything else
		// after the bracket isn't a section.
		{Hurl, "[Captures] # for later\n[Asserts]#c\n[Asserts] x\n[A1]\nid: header \"Location\" regex \"/(\\d+)\"",
			`heading:[Captures] | comment:# for later | heading:[Asserts] | comment:#c | keyword:header | string:"Location" | keyword:regex | string:"/(\d+)"`},
	}
	for _, c := range cases {
		if got := marks(c.src, c.lang.Lex([]byte(c.src))); got != c.want {
			t.Errorf("%s %q:\n got %s\nwant %s", c.lang.Name, c.src, got, c.want)
		}
	}
}

func TestForPath(t *testing.T) {
	for path, want := range map[string]*Lang{
		"/x/main.go": Go, "a.TS": CLike, "run.sh": Hash, "go.mod": nil, "p.json": JSON, "README.md": Markdown, "q.SQL": SQL, "gh.http": HTTP, "api.hurl": Hurl, "Makefile": nil,
		"main.tf": HCL, "Dockerfile": Docker, "x/Dockerfile.dev": Docker, "app.dockerfile": Docker, "/h/.zshrc": Hash,
		"Counter.t.sol": Solidity, "init.el": Lisp, "core.CLJ": Lisp, "x.scm": Lisp,
	} {
		if got := ForPath(path); got != want {
			t.Errorf("ForPath(%q) = %v", path, got)
		}
	}
}

func TestForShebang(t *testing.T) {
	for src, want := range map[string]*Lang{
		"#!/bin/sh\necho": Hash, "#!/usr/bin/env node\nx()": CLike, "echo hi": nil, "": nil,
	} {
		if got := ForShebang([]byte(src)); got != want {
			t.Errorf("ForShebang(%q) = %v", src, got)
		}
	}
}
