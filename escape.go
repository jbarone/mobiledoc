package mobiledoc

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// EscapeText escapes s so that CommonMark renders it as literal text. It
// escapes characters that could start inline syntax: backslash, backtick,
// asterisk, tilde, brackets, '<', '_' unless inside a word, and '&' when it
// could start a character reference. Line-start syntax such as '#' or '1.'
// is escaped separately by the renderer, since only it knows where lines
// begin, and so are a "!" or "&" at the end of s that the following content
// would combine with.
func EscapeText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	prev := rune(-1)
	for i, c := range s {
		switch c {
		case '\\', '`', '*', '~', '[', ']', '<':
			b.WriteByte('\\')
		case '_':
			next, _ := utf8.DecodeRuneInString(s[i+1:])
			if !isWordRune(prev) || !isWordRune(next) {
				b.WriteByte('\\')
			}
		case '&':
			next, _ := utf8.DecodeRuneInString(s[i+1:])
			if next == '#' || unicode.IsLetter(next) {
				b.WriteByte('\\')
			}
		}
		b.WriteRune(c)
		prev = c
	}
	return b.String()
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func escapeLineStart(l string) string {
	if l == "" {
		return l
	}
	switch l[0] {
	case '#', '>', '+', '-', '=':
		return "\\" + l
	}
	i := 0
	for i < len(l) && i < 10 && l[i] >= '0' && l[i] <= '9' {
		i++
	}
	if i > 0 && i < len(l) && (l[i] == '.' || l[i] == ')') {
		return l[:i] + "\\" + l[i:]
	}
	return l
}

// escaped reports whether the byte at i is preceded by an odd number of
// backslashes.
func escaped(b []byte, i int) bool {
	n := 0
	for i-n-1 >= 0 && b[i-n-1] == '\\' {
		n++
	}
	return n%2 == 1
}

var newlines = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")

func flattenNewlines(s string) string {
	if !strings.ContainsAny(s, "\r\n") {
		return s
	}
	return newlines.Replace(s)
}

// codeSpan wraps s in a backtick fence longer than any backtick run inside it.
func codeSpan(s string) string {
	longest, run := 0, 0
	for _, c := range s {
		if c == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", longest+1)
	pad := ""
	if s[0] == '`' || s[len(s)-1] == '`' {
		pad = " "
	}
	return fence + pad + s + pad + fence
}

// Protect literal backslashes and character references in Markdown destinations.
// Some processors resolve backslash escapes before character references.
var destinationReplacer = strings.NewReplacer(`\`, `\\`, "&", "&amp;")

func linkDestination(u string) string {
	return destinationReplacer.Replace(normalizeURL(u))
}

// Remove tabs and newlines before checking the scheme, then percent-encode
// characters that cannot appear in a Markdown destination. Other schemes
// pass through, so callers still need to sanitize untrusted output.
func normalizeURL(u string) string {
	u = strings.Map(func(c rune) rune {
		if c == '\t' || c == '\n' || c == '\r' {
			return -1
		}
		return c
	}, u)
	u = strings.TrimFunc(u, func(c rune) bool { return c <= ' ' || c == 0x7f || unicode.IsSpace(c) })
	if hasScheme(u, "javascript") || hasScheme(u, "vbscript") {
		u = "unsafe:" + u
	}
	var b strings.Builder
	for i := 0; i < len(u); i++ {
		if c := u[i]; c <= ' ' || c == 0x7f || strings.IndexByte("()<>", c) >= 0 {
			fmt.Fprintf(&b, "%%%02X", c)
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

func hasScheme(u, scheme string) bool {
	return len(u) > len(scheme) && u[len(scheme)] == ':' && strings.EqualFold(u[:len(scheme)], scheme)
}
