package text

import (
	"bytes"
	"testing"
)

func TestEdits(t *testing.T) {
	a := New([]byte("hello world\n"))
	b := a.Replace(6, 11, []byte("there")) // hello there\n
	c := b.Insert(0, []byte("oh, "))       // oh, hello there\n

	if got := a.String(); got != "hello world\n" {
		t.Errorf("old snapshot changed: %q", got)
	}
	if got := c.String(); got != "oh, hello there\n" {
		t.Fatalf("got %q", got)
	}
	if got := c.Delete(0, 4).String(); got != "hello there\n" {
		t.Errorf("delete: %q", got)
	}
}

func TestTypingCoalesces(t *testing.T) {
	x := New([]byte("ab"))
	for i, c := range []byte("xyz") {
		x = x.Insert(1+i, []byte{c})
	}
	if got := x.String(); got != "axyzb" {
		t.Fatalf("got %q", got)
	}
	if n := len(x.pieces); n != 3 {
		t.Errorf("want 3 pieces after typing a run, got %d", n)
	}
}

func TestLines(t *testing.T) {
	x := New([]byte("one\ntwo\n")).Insert(4, []byte("1.5\n"))
	// one\n1.5\ntwo\n
	if n := x.LineCount(); n != 4 {
		t.Errorf("LineCount = %d, want 4", n)
	}
	for line, off := range []int{0, 4, 8, 12} {
		if got := x.LineStart(line); got != off {
			t.Errorf("LineStart(%d) = %d, want %d", line, got, off)
		}
		if got := x.LineOf(off); got != line {
			t.Errorf("LineOf(%d) = %d, want %d", off, got, line)
		}
	}
	if got := x.LineOf(3); got != 0 {
		t.Errorf("LineOf(newline) = %d, want 0", got)
	}
	for line, want := range []string{"one", "1.5", "two", ""} {
		if got := string(x.Line(line)); got != want {
			t.Errorf("Line(%d) = %q, want %q", line, got, want)
		}
	}
	if got := x.LineEnd(3); got != x.Len() {
		t.Errorf("LineEnd(last) = %d, want Len() %d", got, x.Len())
	}
}

func TestZeroValue(t *testing.T) {
	var x Text
	x = x.Insert(0, []byte("hi"))
	if x.String() != "hi" || x.LineCount() != 1 {
		t.Errorf("got %q lines=%d", x.String(), x.LineCount())
	}
}

func TestEditMap(t *testing.T) {
	e := Edit{Start: 4, End: 6, Len: 5} // replace 2 bytes with 5
	cases := []struct {
		off   int
		after bool
		want  int
	}{
		{3, false, 3}, {4, false, 4}, {4, true, 9}, {5, false, 4},
		{6, true, 9}, {6, false, 4}, {7, false, 10},
	}
	for _, c := range cases {
		if got := e.Map(c.off, c.after); got != c.want {
			t.Errorf("Map(%d, %v) = %d, want %d", c.off, c.after, got, c.want)
		}
	}
	ins := Edit{Start: 2, End: 2, Len: 3}
	if ins.Map(2, false) != 2 || ins.Map(2, true) != 5 {
		t.Error("insertion bias wrong")
	}
}

// model is a byte-per-byte reference implementation.
type model struct{ b []byte }

func (m model) replace(start, end int, s []byte) model {
	return model{append(append(append([]byte{}, m.b[:start]...), s...), m.b[end:]...)}
}

func FuzzReplace(f *testing.F) {
	f.Add([]byte("hello\nworld\n"), []byte{0, 3, 1, 'x', 5, 0, 2, 9, 9, 1, 'y', 1, 4, 4, 2})
	f.Add([]byte(""), []byte{2, 0, 0, 0, '\n'})
	f.Fuzz(func(t *testing.T, init, ops []byte) {
		type version struct {
			t Text
			m model
		}
		m0 := model{b: append([]byte{}, init...)}
		vs := []version{{New(append([]byte{}, init...)), m0}}
		for len(ops) >= 5 {
			v := vs[int(ops[0])%len(vs)] // edit any version, not just the latest
			n := v.m.b
			start := int(ops[1]) % (len(n) + 1)
			end := start + int(ops[2])%(len(n)-start+1)
			s := bytes.Repeat([]byte{ops[3]}, int(ops[4])%4)
			ops = ops[5:]
			vs = append(vs, version{v.t.Replace(start, end, s), v.m.replace(start, end, s)})
		}
		for i, v := range vs {
			checkAgainst(t, i, v.t, v.m)
		}
	})
}

// BenchmarkLinesAtEnd looks up the last screenful of a 100k-line file with a
// few edits in it, as drawing at the end of a long file does.
func BenchmarkLinesAtEnd(b *testing.B) {
	x := New(bytes.Repeat([]byte("some line of text\n"), 100_000))
	for i := range 10 {
		x = x.Insert(x.LineStart(i*10_000), []byte("typed\n"))
	}
	n := x.LineCount()
	for b.Loop() {
		for l := n - 50; l < n; l++ {
			x.LineOf(x.LineStart(l))
		}
	}
}

func checkAgainst(t *testing.T, i int, x Text, m model) {
	t.Helper()
	if !bytes.Equal(x.Bytes(), m.b) {
		t.Fatalf("v%d: text %q, want %q", i, x.Bytes(), m.b)
	}
	nls := bytes.Count(m.b, nl)
	if x.LineCount() != nls+1 {
		t.Fatalf("v%d: LineCount %d, want %d", i, x.LineCount(), nls+1)
	}
	line := 0
	for off := 0; off <= len(m.b); off++ {
		if x.LineOf(off) != line {
			t.Fatalf("v%d: LineOf(%d) = %d, want %d", i, off, x.LineOf(off), line)
		}
		if off == 0 || m.b[off-1] == '\n' {
			if x.LineStart(line) != off {
				t.Fatalf("v%d: LineStart(%d) = %d, want %d", i, line, x.LineStart(line), off)
			}
		}
		if off < len(m.b) && m.b[off] == '\n' {
			line++
		}
	}
}
