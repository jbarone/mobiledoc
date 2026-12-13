package mobiledoc

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// HardBreak is Markdown for a hard line break. An AtomFunc for an atom that
// stands for a line break can return it.
const HardBreak = "\\\n"

// CardFunc renders a card to a Markdown block. The output is inserted as is:
// it is not escaped, and only blank lines at its start and whitespace at its
// end are removed. Returning "" omits the card.
type CardFunc func(c *CardSection) (string, error)

// AtomFunc renders an atom to inline Markdown. The output is inserted as is,
// without escaping. Inside a code span, the output is used as the code text,
// with hard breaks and newlines turned into spaces.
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
//
// The s markup is rendered as ~~strikethrough~~, which is a GitHub Flavored
// Markdown extension rather than CommonMark: processors without it (Goldmark
// needs extension.Strikethrough; Hugo enables it by default) show the tildes
// literally.
//
// Bold, italic and strikethrough are dropped, keeping their text, wherever
// CommonMark could not parse them: for example "go" followed by a bold "!"
// renders as "go!", since "go**!**" would show the asterisks. Nested
// formatting that repeats an enclosing one (bold inside bold) and links
// inside links are flattened the same way.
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
	// example, Hugo shortcode delimiters) on top of EscapeText. It is not
	// applied to code spans, whose content Markdown never interprets.
	Escape func(string) string
}

// Render writes d to w as Markdown. Blocks are separated by a blank line and
// the output ends with a newline; an empty document renders as nothing.
// Handler errors occur before writing begins. A writer error can leave
// partial output. Render does not modify d.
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

// renderer holds the state of one Render call. Blocks are rendered in
// block.go, inline content in inline.go.
type renderer struct {
	m      *Markdown
	escape func(string) string

	// prevList is the list marker character of the previous block if it was
	// a list, or "" otherwise. Consecutive lists alternate marker characters
	// so that Markdown does not merge them into one list.
	prevList string

	// Scratch space reused between blocks.
	toks  []token
	pairs []pair
	open  []string
}
