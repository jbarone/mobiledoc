package mobiledoc

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A block is a sequence of text, whitespace, code and delimiters. Delay
// writing it until both neighbours of each delimiter are known.
type tokenKind uint8

const (
	textToken  tokenKind = iota
	spaceToken           // includes hard breaks
	codeToken
	delimToken
	flankToken // emphasis or strikethrough
	linkToken  // opening bracket
)

type token struct {
	text string
	kind tokenKind
}

// pair holds the token indexes of the delimiters of one markup.
type pair struct{ open, close int }

// inlineContent renders the inline content of one block.
func (r *renderer) inlineContent(ns []Inline) (string, error) {
	r.toks, r.pairs = r.toks[:0], r.pairs[:0]
	if err := r.inlines(ns); err != nil {
		return "", err
	}
	r.dropUnparsable()
	_, content, _ := splitSpace(r.join())
	return content, nil
}

func (r *renderer) inlines(ns []Inline) error {
	for len(ns) > 0 {
		n := ns[0]
		ns = ns[1:]
		switch n := n.(type) {
		case *Text:
			r.text(r.escape(flattenNewlines(n.Value)), textToken)
		case *Atom:
			out, handled, err := r.atom(n)
			if err != nil {
				return err
			}
			if !handled {
				out = r.escape(out)
			}
			r.text(out, textToken)
		case *Markup:
			n, ns = mergeRun(n, ns)
			if err := r.markup(n); err != nil {
				return err
			}
		}
	}
	return nil
}

// Split whitespace once so enclosing delimiters can move past it.
func (r *renderer) text(s string, kind tokenKind) {
	lead, core, trail := splitSpace(s)
	if lead != "" {
		r.toks = append(r.toks, token{lead, spaceToken})
	}
	if core != "" {
		r.toks = append(r.toks, token{core, kind})
	}
	if trail != "" {
		r.toks = append(r.toks, token{trail, spaceToken})
	}
}

// atom renders a with its handler. If there is none, it returns the atom's
// text with newlines flattened, and false.
func (r *renderer) atom(a *Atom) (out string, handled bool, err error) {
	h := r.m.Atoms[a.Name]
	if h == nil {
		h = r.m.UnknownAtom
	}
	if h == nil {
		return flattenNewlines(a.Text), false, nil
	}
	if out, err = h(a); err != nil {
		return "", true, fmt.Errorf("atom %q: %w", a.Name, err)
	}
	return out, true, nil
}

func (r *renderer) markup(m *Markup) error {
	if m.Tag == "code" {
		var b strings.Builder
		if err := r.codeText(&b, m.Children); err != nil {
			return err
		}
		r.text(b.String(), codeToken)
		return nil
	}
	open, close, kind := r.delimiters(m)
	// Flatten repeated emphasis and nested links. HTML tags can nest.
	if open == "" || (kind != delimToken && slices.Contains(r.open, open)) {
		return r.inlines(m.Children)
	}

	// Reserve a place for the opener so nested pairs keep stable indexes.
	start := len(r.toks)
	r.toks = append(r.toks, token{kind: spaceToken})
	r.open = append(r.open, open)
	err := r.inlines(m.Children)
	r.open = r.open[:len(r.open)-1]
	if err != nil {
		return err
	}

	// Move delimiters inside any surrounding whitespace. An empty or
	// whitespace-only run needs no delimiters.
	left, right := start, len(r.toks)
	for left+1 < right && r.toks[left+1].kind == spaceToken {
		r.toks[left] = r.toks[left+1]
		left++
	}
	if left+1 == right {
		r.toks = r.toks[:left]
		return nil
	}
	for r.toks[right-1].kind == spaceToken {
		right--
	}
	r.toks[left] = token{open, kind}
	if kind == flankToken {
		r.pairs = append(r.pairs, pair{left, right})
	} else {
		kind = delimToken
	}
	r.toks = slices.Insert(r.toks, right, token{close, kind})
	return nil
}

// delimiters returns the Markdown delimiters for m and the kind of its
// opening delimiter, or "" if m is rendered as its content alone.
func (r *renderer) delimiters(m *Markup) (open, close string, kind tokenKind) {
	switch canonicalTag(m.Tag) {
	case "b":
		return "**", "**", flankToken
	case "i":
		return "*", "*", flankToken
	case "s":
		return "~~", "~~", flankToken
	case "u", "sub", "sup":
		if r.m.InlineHTML {
			return "<" + m.Tag + ">", "</" + m.Tag + ">", delimToken
		}
	case "a":
		if dest := linkDestination(m.Attrs["href"]); dest != "" {
			return "[", "](" + dest + ")", linkToken
		}
	}
	return "", "", textToken
}

// codeText writes the text of a code span's content to b. Formatting inside a
// code span cannot be expressed in Markdown and is dropped; atoms are
// rendered by their handlers, as elsewhere.
func (r *renderer) codeText(b *strings.Builder, ns []Inline) error {
	for _, n := range ns {
		switch n := n.(type) {
		case *Text:
			b.WriteString(flattenNewlines(n.Value))
		case *Atom:
			out, handled, err := r.atom(n)
			if err != nil {
				return err
			}
			if handled {
				out = flattenNewlines(strings.ReplaceAll(out, HardBreak, " "))
			}
			b.WriteString(out)
		case *Markup:
			if err := r.codeText(b, n.Children); err != nil {
				return err
			}
		}
	}
	return nil
}

// Discard emphasis that would render as literal punctuation. Check inner
// pairs first and repeat if removing delimiters changed any neighbours.
func (r *renderer) dropUnparsable() {
	for changed := true; changed; {
		changed = false
		for _, p := range r.pairs {
			if r.toks[p.open].text == "" {
				continue
			}
			if !r.flanks(p.open, 1) || !r.flanks(p.close, -1) {
				r.toks[p.open], r.toks[p.close] = token{}, token{}
				changed = true
			}
		}
	}
}

// flanks checks an opening delimiter looking right (+1) or a closing
// delimiter looking left (-1). Punctuation on the inside needs whitespace
// or punctuation on the outside.
func (r *renderer) flanks(i, dir int) bool {
	inside := r.neighbour(i, dir)
	if isSpaceOrEdge(inside) {
		return false
	}
	if !mayBePunct(inside) {
		return true
	}
	outside := r.neighbour(i, -dir)
	return isSpaceOrEdge(outside) || isPunct(outside)
}

// Look past dropped tokens and the rest of the same delimiter run.
func (r *renderer) neighbour(i, step int) rune {
	c := r.toks[i].text[0]
	for j := i + step; j >= 0 && j < len(r.toks); j += step {
		t := r.toks[j]
		if t.text == "" || t.kind == flankToken && t.text[0] == c {
			continue
		}
		if t.kind == codeToken {
			return '`'
		}
		if step > 0 {
			first, _ := utf8.DecodeRuneInString(t.text)
			return first
		}
		last, _ := utf8.DecodeLastRuneInString(t.text)
		return last
	}
	return -1
}

// join concatenates the tokens left after dropUnparsable. Where tokens meet,
// it escapes characters that would combine with the next token into syntax
// that was not intended: "!" before a link would make it an image, and "&"
// before a name would make a character reference. Adjacent code spans are
// merged, since their backtick fences would run together.
func (r *renderer) join() string {
	var b []byte
	var code strings.Builder
	flushCode := func() {
		if code.Len() > 0 {
			b = append(b, codeSpan(code.String())...)
			code.Reset()
		}
	}
	for _, t := range r.toks {
		if t.text == "" {
			continue
		}
		if t.kind == codeToken {
			code.WriteString(t.text)
			continue
		}
		flushCode()
		if n := len(b); n > 0 && (b[n-1] == '!' || b[n-1] == '&') && !escaped(b, n-1) {
			next, _ := utf8.DecodeRuneInString(t.text)
			if b[n-1] == '!' && t.kind == linkToken || b[n-1] == '&' && (next == '#' || unicode.IsLetter(next)) {
				b = append(b[:n-1], '\\', b[n-1])
			}
		}
		b = append(b, t.text...)
	}
	flushCode()
	return string(b)
}

func isSpaceOrEdge(c rune) bool { return c < 0 || unicode.IsSpace(c) }

// isPunct reports whether every CommonMark implementation treats c as
// punctuation; mayBePunct whether some do (some count symbols too). The
// flanking checks use whichever is stricter, so they never accept a
// delimiter that a parser would reject.
func isPunct(c rune) bool {
	return c < utf8.RuneSelf && strings.ContainsRune("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", c) || unicode.IsPunct(c)
}

func mayBePunct(c rune) bool { return isPunct(c) || unicode.IsSymbol(c) }

// mergeRun combines adjacent equivalent markups without modifying the
// document. Copy the children only when a second markup actually matches.
func mergeRun(first *Markup, rest []Inline) (*Markup, []Inline) {
	m := first
	for len(rest) > 0 {
		next, ok := rest[0].(*Markup)
		if !ok || canonicalTag(first.Tag) != canonicalTag(next.Tag) || !maps.Equal(first.Attrs, next.Attrs) {
			break
		}
		if m == first {
			m = &Markup{Tag: first.Tag, Attrs: first.Attrs, Children: slices.Clone(first.Children)}
		}
		m.Children = append(m.Children, next.Children...)
		rest = rest[1:]
	}
	return m, rest
}

// canonicalTag maps tags that render alike to one name.
func canonicalTag(tag string) string {
	switch tag {
	case "strong":
		return "b"
	case "em":
		return "i"
	}
	return tag
}

// splitSpace splits s into leading whitespace, core and trailing whitespace.
// A hard break (a backslash before a newline) counts as whitespace.
func splitSpace(s string) (lead, core, trail string) {
	start := 0
	for start < len(s) {
		c, size := utf8.DecodeRuneInString(s[start:])
		if unicode.IsSpace(c) {
			start += size
		} else if c == '\\' && start+1 < len(s) && s[start+1] == '\n' {
			start++
		} else {
			break
		}
	}
	end := len(s)
	for end > start {
		c, size := utf8.DecodeLastRuneInString(s[start:end])
		if unicode.IsSpace(c) {
			end -= size
		} else if c == '\\' && end < len(s) && s[end] == '\n' && backslashRun(s[start:end])%2 == 1 {
			end--
		} else {
			break
		}
	}
	return s[:start], s[start:end], s[end:]
}

func backslashRun(s string) int {
	return len(s) - len(strings.TrimRight(s, "\\"))
}
