package mobiledoc

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"strings"
	"unicode"
	"unicode/utf8"
)

// HardBreak is Markdown for a hard line break. An AtomFunc for an atom that
// stands for a line break can return it.
const HardBreak = "\\\n"

// CardFunc renders a card to a Markdown block. The output is inserted as is:
// it is not escaped, and only blank lines at its start and whitespace at its
// end are removed. Returning "" omits the card.
type CardFunc func(c *CardSection) (string, error)

// AtomFunc renders an atom to inline Markdown. The output is inserted as is,
// without escaping.
type AtomFunc func(a *Atom) (string, error)

var (
	// ErrUnknownCard is returned by ErrorOnUnknownCard.
	ErrUnknownCard = errors.New("mobiledoc: no handler for card")

	// ErrUnknownAtom is returned by ErrorOnUnknownAtom.
	ErrUnknownAtom = errors.New("mobiledoc: no handler for atom")
)

// ErrorOnUnknownCard is a CardFunc that fails with ErrUnknownCard. Set it as
// Markdown.UnknownCard to make cards without a handler an error.
func ErrorOnUnknownCard(*CardSection) (string, error) { return "", ErrUnknownCard }

// ErrorOnUnknownAtom is an AtomFunc that fails with ErrUnknownAtom. Set it as
// Markdown.UnknownAtom to make atoms without a handler an error.
func ErrorOnUnknownAtom(*Atom) (string, error) { return "", ErrUnknownAtom }

// Markdown renders a Document as CommonMark. The zero value is ready to use;
// it skips every card and renders every atom as its text.
type Markdown struct {
	// Cards maps card names to their handlers.
	Cards map[string]CardFunc

	// Atoms maps atom names to their handlers.
	Atoms map[string]AtomFunc

	// UnknownCard renders cards that have no entry in Cards. If nil, such
	// cards are omitted.
	UnknownCard CardFunc

	// UnknownAtom renders atoms that have no entry in Atoms. If nil, such
	// atoms are rendered as their text value, as the spec prescribes.
	UnknownAtom AtomFunc

	// InlineHTML renders the u, sub and sup markups, which have no Markdown
	// syntax, as HTML tags. If false, their content is kept and the
	// formatting is dropped.
	InlineHTML bool

	// Escape escapes document text for use in Markdown. If nil, EscapeText is
	// used. Set it to add escaping for a particular Markdown processor (for
	// example, Hugo shortcode delimiters) on top of EscapeText.
	Escape func(string) string
}

// Render writes d to w as Markdown. Blocks are separated by a blank line and
// the output ends with a newline; an empty document renders as nothing.
// Nothing is written if an error occurs.
func (m *Markdown) Render(w io.Writer, d *Document) error {
	r := renderer{m: m, escape: m.Escape}
	if r.escape == nil {
		r.escape = EscapeText
	}
	var blocks []string
	for i, s := range d.Sections {
		b, err := r.section(s)
		if err != nil {
			return fmt.Errorf("mobiledoc: section %d: %w", i, err)
		}
		if b != "" {
			blocks = append(blocks, b)
		}
	}
	if len(blocks) == 0 {
		return nil
	}
	_, err := io.WriteString(w, strings.Join(blocks, "\n\n")+"\n")
	return err
}

type renderer struct {
	m      *Markdown
	escape func(string) string

	// prevList is the list marker character of the previous block if it was
	// a list, or "" otherwise. Consecutive lists alternate marker characters
	// so that Markdown does not merge them into one list.
	prevList string
}

func (r *renderer) section(s Section) (string, error) {
	var (
		out  string
		list string
		err  error
	)
	switch s := s.(type) {
	case *MarkupSection:
		out, err = r.markupSection(s)
	case *ListSection:
		out, list, err = r.listSection(s)
	case *ImageSection:
		out = "![](" + escapeURL(s.Src) + ")"
	case *CardSection:
		out, err = r.card(s)
	}
	if err != nil || out == "" {
		return "", err
	}
	r.prevList = list
	return out, nil
}

func (r *renderer) markupSection(s *MarkupSection) (string, error) {
	content, err := r.inlines(s.Content)
	if err != nil {
		return "", err
	}
	if content = trimBlock(content); content == "" {
		return "", nil
	}

	switch s.Tag {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		return strings.Repeat("#", int(s.Tag[1]-'0')) + " " + headingText(content), nil
	case "blockquote", "aside", "pull-quote":
		return prefixLines(blockLines(content), "> ", "> "), nil
	default:
		return strings.Join(blockLines(content), "\n"), nil
	}
}

func (r *renderer) listSection(s *ListSection) (out, marker string, err error) {
	marker = "*"
	if r.prevList == marker {
		marker = "-"
	}
	if s.Ordered() {
		marker = "."
		if r.prevList == marker {
			marker = ")"
		}
	}

	var items []string
	for _, item := range s.Items {
		content, err := r.inlines(item)
		if err != nil {
			return "", "", err
		}
		if content = trimBlock(content); content == "" {
			continue
		}
		prefix := marker + " "
		if s.Ordered() {
			prefix = fmt.Sprintf("%d%s ", len(items)+1, marker)
		}
		items = append(items, prefixLines(blockLines(content), prefix, strings.Repeat(" ", len(prefix))))
	}
	if len(items) == 0 {
		return "", "", nil
	}
	return strings.Join(items, "\n"), marker, nil
}

func (r *renderer) card(c *CardSection) (string, error) {
	h := r.m.Cards[c.Name]
	if h == nil {
		h = r.m.UnknownCard
	}
	if h == nil {
		return "", nil
	}
	out, err := h(c)
	if err != nil {
		return "", fmt.Errorf("card %q: %w", c.Name, err)
	}
	return trimBlankEdges(out), nil
}

func (r *renderer) inlines(ns []Inline) (string, error) {
	var b strings.Builder
	for _, n := range mergeAdjacent(ns) {
		s, err := r.inline(n)
		if err != nil {
			return "", err
		}
		b.WriteString(s)
	}
	return b.String(), nil
}

func (r *renderer) inline(n Inline) (string, error) {
	switch n := n.(type) {
	case *Text:
		return r.escape(flattenNewlines(n.Value)), nil
	case *Atom:
		h := r.m.Atoms[n.Name]
		if h == nil {
			h = r.m.UnknownAtom
		}
		if h == nil {
			return r.escape(flattenNewlines(n.Text)), nil
		}
		out, err := h(n)
		if err != nil {
			return "", fmt.Errorf("atom %q: %w", n.Name, err)
		}
		return out, nil
	case *Markup:
		return r.markup(n)
	}
	return "", nil
}

func (r *renderer) markup(m *Markup) (string, error) {
	if m.Tag == "code" {
		lead, core, trail := splitSpace(plainText(m.Children))
		if core == "" {
			return lead + trail, nil
		}
		return lead + codeSpan(core) + trail, nil
	}

	inner, err := r.inlines(m.Children)
	if err != nil {
		return "", err
	}
	// Delimiters must hug the text, so surrounding whitespace (and hard
	// breaks) is moved outside them: "** bold **" would not be bold.
	lead, core, trail := splitSpace(inner)
	if core == "" {
		return inner, nil
	}

	var open, close string
	switch m.Tag {
	case "b", "strong":
		open, close = "**", "**"
	case "i", "em":
		open, close = "*", "*"
	case "s":
		open, close = "~~", "~~"
	case "u", "sub", "sup":
		if r.m.InlineHTML {
			open, close = "<"+m.Tag+">", "</"+m.Tag+">"
		}
	case "a":
		if href := strings.TrimSpace(m.Attrs["href"]); href != "" {
			open, close = "[", "]("+escapeURL(href)+")"
		}
	}
	return lead + open + core + close + trail, nil
}

// mergeAdjacent joins consecutive markups that have the same tag and
// attributes, so that "**a****b**" is rendered as "**ab**".
func mergeAdjacent(ns []Inline) []Inline {
	var out []Inline
	for _, n := range ns {
		m, ok := n.(*Markup)
		if ok && len(out) > 0 {
			if prev, ok := out[len(out)-1].(*Markup); ok && prev.Tag == m.Tag && maps.Equal(prev.Attrs, m.Attrs) {
				children := append(append([]Inline(nil), prev.Children...), m.Children...)
				out[len(out)-1] = &Markup{Tag: m.Tag, Attrs: m.Attrs, Children: children}
				continue
			}
		}
		out = append(out, n)
	}
	return out
}

// plainText returns the unformatted text of ns, for code spans.
func plainText(ns []Inline) string {
	var b strings.Builder
	for _, n := range ns {
		switch n := n.(type) {
		case *Text:
			b.WriteString(flattenNewlines(n.Value))
		case *Atom:
			b.WriteString(flattenNewlines(n.Text))
		case *Markup:
			b.WriteString(plainText(n.Children))
		}
	}
	return b.String()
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

// trimBlock removes whitespace and hard breaks from both ends of block
// content: a hard break at the end of a block renders as a literal backslash.
func trimBlock(content string) string {
	_, core, _ := splitSpace(content)
	return core
}

func backslashRun(s string) int {
	n := 0
	for n < len(s) && s[len(s)-1-n] == '\\' {
		n++
	}
	return n
}

// blockLines splits block content into lines and escapes the start of each
// line so that document text cannot begin a heading, list, quote or rule.
func blockLines(content string) []string {
	lines := strings.Split(content, "\n")
	for i, l := range lines {
		if i > 0 {
			l = strings.TrimLeft(l, " \t")
		}
		lines[i] = escapeLineStart(l)
	}
	return lines
}

func prefixLines(lines []string, first, rest string) string {
	var b strings.Builder
	for i, l := range lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		p := rest
		if i == 0 {
			p = first
		}
		if l == "" {
			p = strings.TrimRight(p, " ")
		}
		b.WriteString(p + l)
	}
	return b.String()
}

// headingText joins multi-line content onto one line, since an ATX heading
// cannot span lines, dropping the backslash of any hard break.
func headingText(content string) string {
	var parts []string
	for _, l := range strings.Split(content, "\n") {
		l = strings.TrimRight(l, " \t")
		if backslashRun(l)%2 == 1 {
			l = l[:len(l)-1]
		}
		if l = strings.TrimSpace(l); l != "" {
			parts = append(parts, l)
		}
	}
	text := escapeLineStart(strings.Join(parts, " "))
	// A trailing run of '#' after a space would be read as a closing sequence.
	if strings.HasSuffix(text, "#") {
		text = text[:len(text)-1] + "\\#"
	}
	return text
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

// trimBlankEdges removes blank lines from the start of s and whitespace from
// its end, keeping the indentation of its first non-blank line.
func trimBlankEdges(s string) string {
	s = strings.TrimRightFunc(s, unicode.IsSpace)
	first := strings.IndexFunc(s, func(r rune) bool { return !unicode.IsSpace(r) })
	if first < 0 {
		return ""
	}
	return s[strings.LastIndexByte(s[:first], '\n')+1:]
}

func flattenNewlines(s string) string {
	if !strings.ContainsAny(s, "\r\n") {
		return s
	}
	return strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s)
}

// escapeURL makes a link destination safe to place in Markdown "(...)".
// Like the reference Mobiledoc DOM renderer, it neutralizes javascript: and
// vbscript: URLs.
func escapeURL(u string) string {
	u = strings.TrimSpace(u)
	lower := strings.ToLower(u)
	if strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "vbscript:") {
		u = "unsafe:" + u
	}
	return urlReplacer.Replace(u)
}

var urlReplacer = strings.NewReplacer(
	" ", "%20", "(", "%28", ")", "%29", "<", "%3C", ">", "%3E",
	"\n", "", "\r", "",
)

// EscapeText escapes s so that CommonMark renders it as literal text. It
// escapes characters that could start inline syntax: backslash, backtick,
// asterisk, tilde, brackets, '<', '_' unless inside a word, and '&' when it
// could start an entity. Line-start syntax such as '#' or '1.' is escaped
// separately by the renderer, since only it knows where lines begin.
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
