package syntax

import "bytes"

// Hurl is the request format of hurl.dev: a method and URL, headers,
// [Sections], bodies and asserts. It is lexed line by line, so that URLs and
// ``` bodies aren't taken for numbers and comments.
var Hurl = &Lang{Name: "hurl", lex: lexHurl}

var hurlWords = words(`status version url header cookie body bytes xpath jsonpath regex variable
	duration sha256 md5 certificate ip redirects
	not contains startsWith endsWith matches exists includes isBoolean isCollection isDate isEmpty
	isFloat isInteger isIsoDate isNumber isString isIpv4 isIpv6 isUuid
	count nth split replace toInt toFloat toDate format decode urlEncode urlDecode htmlEscape
	htmlUnescape base64Encode base64Decode daysAfterNow daysBeforeNow
	base64 hex file true false null`)

var hurlFence = []byte("```")

// lexHurl marks ``` bodies, [Sections] and the method that opens a request
// (or HTTP that opens a response) by line, then the rest within the line.
func lexHurl(src []byte) []Span {
	var out []Span
	fenced := false
	for i := 0; i < len(src); {
		end := lineEnd(src, i)
		line := bytes.TrimLeft(src[i:end], " \t")
		ind := end - len(line)
		switch {
		case fenced:
			out = append(out, Span{i, end, String})
			fenced = !bytes.HasPrefix(line, hurlFence)
		case bytes.HasPrefix(line, hurlFence):
			out = append(out, Span{ind, end, String})
			fenced = !bytes.Contains(line[3:], hurlFence) // ```one line``` closes at once
		case hurlSection(line) > 0:
			n := hurlSection(line)
			out = append(out, Span{ind, ind + n, Heading})
			if k := bytes.IndexByte(src[ind+n:end], '#'); k >= 0 {
				out = append(out, Span{ind + n + k, end, Comment})
			}
		default:
			n, url := hurlStart(line)
			if n > 0 {
				out = append(out, Span{ind, ind + n, Keyword})
			}
			out = lexHurlInline(src, ind+n, end, url, out)
		}
		i = end + 1
	}
	return out
}

// hurlSection returns the length of "[Asserts]" at the start of a section
// line, which may end with spaces and a # comment, as in hurl; 0 for other
// lines.
func hurlSection(line []byte) int {
	n := 1
	for n < len(line) && (line[n] >= 'A' && line[n] <= 'Z' || line[n] >= 'a' && line[n] <= 'z') {
		n++
	}
	if len(line) == 0 || line[0] != '[' || n == 1 || n == len(line) || line[n] != ']' {
		return 0
	}
	n++
	rest := bytes.TrimLeft(line[n:], " \t\r")
	if len(rest) > 0 && rest[0] != '#' {
		return 0
	}
	return n
}

// hurlStart returns the length of a request's method ("GET", "PURGE") or a
// response's "HTTP/1.1", and whether a URL follows it.
func hurlStart(line []byte) (n int, url bool) {
	for n < len(line) && line[n] >= 'A' && line[n] <= 'Z' {
		n++
	}
	next := byte(' ')
	if n < len(line) {
		next = line[n]
	}
	switch {
	case string(line[:n]) == "HTTP" && (next == '/' || next == ' ' || next == '\r'):
		for n < len(line) && line[n] != ' ' {
			n++
		}
		return n, false
	case n >= 3 && (next == ' ' || next == '\t'):
		return n, true
	}
	return 0, false
}

// lexHurlInline appends the spans of src[i:end], a single line: comments,
// strings, {{templates}} (as numbers, being values) and, unless the line is a
// URL, numbers and query, predicate and filter names.
func lexHurlInline(src []byte, i, end int, url bool, out []Span) []Span {
	for i < end {
		c := src[i]
		j := i + 1
		switch {
		case c == '#' && (i == 0 || src[i-1] == ' ' || src[i-1] == '\t' || src[i-1] == '\n'):
			return append(out, Span{i, end, Comment})
		case c == '{' && j < end && src[j] == '{':
			j = end
			if k := bytes.Index(src[i+2:end], []byte("}}")); k >= 0 {
				j = i + 2 + k + 2
			}
			out = append(out, Span{i, j, Number})
		case url:
		case c == '"' || c == '`':
			for j < end && src[j] != c {
				if src[j] == '\\' && c == '"' {
					j++
				}
				j++
			}
			j = min(j+1, end)
			out = append(out, Span{i, j, String})
		case isDigit(c) && (i == 0 || !isIdent(src[i-1])):
			for j < end && (isIdent(src[j]) || src[j] == '.') {
				j++
			}
			out = append(out, Span{i, j, Number})
		case isIdent(c):
			for j < end && isIdent(src[j]) {
				j++
			}
			if hurlWords[string(src[i:j])] {
				out = append(out, Span{i, j, Keyword})
			}
		}
		i = j
	}
	return out
}
