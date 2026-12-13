package mobiledoc

import "encoding/json"

// Document is a parsed Mobiledoc document.
//
// Markers, markups and the atom and card lookup tables of the JSON format
// are resolved during parsing, so the document is a plain tree: sections
// containing inline content. The tree holds no rendering behaviour; use
// Markdown to render it, or walk it with a type switch to produce any other
// format.
type Document struct {
	// Version is the Mobiledoc version the document declared, e.g. "0.3.2".
	Version string

	// Sections are the top-level blocks of the document, in order.
	Sections []Section
}

// Section is a top-level block of a Document. It is one of *MarkupSection,
// *ListSection, *ImageSection or *CardSection.
type Section interface {
	isSection()
}

// MarkupSection is a block of text such as a paragraph, heading or quote
// (section type 1).
type MarkupSection struct {
	// Tag is the lowercased section tag name. The spec allows p, h1–h6,
	// blockquote and aside; older documents may contain pull-quote. Other
	// values are kept as found.
	Tag string

	// Attrs holds the optional section attributes added in Mobiledoc 0.3.2,
	// such as data-md-text-align. It is nil when there are none.
	Attrs map[string]string

	// Content is the inline content of the section.
	Content []Inline
}

// ListSection is an ordered or unordered list (section type 3).
type ListSection struct {
	// Tag is the lowercased list tag name: "ul" or "ol".
	Tag string

	// Attrs holds the optional section attributes added in Mobiledoc 0.3.2.
	// It is nil when there are none.
	Attrs map[string]string

	// Items holds the inline content of each list item.
	Items [][]Inline
}

// Ordered reports whether the list is an ordered (numbered) list.
func (l *ListSection) Ordered() bool { return l.Tag == "ol" }

// ImageSection is a standalone image (section type 2).
type ImageSection struct {
	Src string
}

// CardSection is a card: a named block whose content is defined by the
// application that wrote the document (section type 10).
type CardSection struct {
	Name string

	// Payload is the card's payload exactly as it appeared in the JSON.
	// Card handlers decode it into whatever type they expect.
	Payload json.RawMessage
}

func (*MarkupSection) isSection() {}
func (*ListSection) isSection()   {}
func (*ImageSection) isSection()  {}
func (*CardSection) isSection()   {}

// Inline is a piece of inline content. It is one of *Text, *Markup or *Atom.
type Inline interface {
	isInline()
}

// Text is a run of plain text.
type Text struct {
	Value string
}

// Markup is inline formatting, such as bold or a link, applied to its
// children.
type Markup struct {
	// Tag is the lowercased markup tag name. The spec allows a, b, code, em,
	// i, s, strong, sub, sup and u. Other values are kept as found.
	Tag string

	// Attrs holds the markup's attributes, such as href for a link. It is nil
	// when there are none. Markups that share an entry in the document's
	// markup table share this map, so treat it as read-only.
	Attrs map[string]string

	Children []Inline
}

// Atom is a named inline element whose rendering is defined by the
// application that wrote the document.
type Atom struct {
	Name string

	// Text is the atom's text value. The spec says to render it as plain text
	// when no handler for the atom is available.
	Text string

	// Payload is the atom's payload exactly as it appeared in the JSON.
	Payload json.RawMessage
}

func (*Text) isInline()   {}
func (*Markup) isInline() {}
func (*Atom) isInline()   {}
