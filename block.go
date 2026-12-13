package mobiledoc

import (
	"fmt"
	"strings"
	"unicode"
)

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
		if dest := linkDestination(s.Src); dest != "" {
			out = "![](" + dest + ")"
		}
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
	content, err := r.inlineContent(s.Content)
	if err != nil || content == "" {
		return "", err
	}

	switch s.Tag {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		return strings.Repeat("#", int(s.Tag[1]-'0')) + " " + headingText(content), nil
	case "blockquote", "aside", "pull-quote":
		return blockLines(content, "> ", "> "), nil
	default:
		return blockLines(content, "", ""), nil
	}
}

func (r *renderer) listSection(s *ListSection) (out, marker string, err error) {
	marker, alternate := "*", "-"
	if s.Ordered() {
		marker, alternate = ".", ")"
	}
	if marker == r.prevList {
		marker = alternate
	}

	var items []string
	for _, item := range s.Items {
		content, err := r.inlineContent(item)
		if err != nil {
			return "", "", err
		}
		if content == "" {
			continue
		}
		prefix := marker + " "
		if s.Ordered() {
			prefix = fmt.Sprintf("%d%s ", len(items)+1, marker)
		}
		items = append(items, blockLines(content, prefix, strings.Repeat(" ", len(prefix))))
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

// Escape block syntax on each line, then add any list or quote prefix.
func blockLines(content, first, rest string) string {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		prefix := first
		if i > 0 {
			prefix = rest
			line = strings.TrimLeft(line, " \t")
		}
		if line == "" {
			prefix = strings.TrimRight(prefix, " ")
		}
		lines[i] = prefix + escapeLineStart(line)
	}
	return strings.Join(lines, "\n")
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
