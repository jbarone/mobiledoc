package mobiledoc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

var (
	// ErrInvalid is wrapped by every error Parse returns for a document that
	// is not well-formed Mobiledoc.
	ErrInvalid = errors.New("mobiledoc: invalid document")

	// ErrUnsupportedVersion is wrapped by the error Parse returns for a
	// well-formed document whose version this package cannot read.
	ErrUnsupportedVersion = errors.New("mobiledoc: unsupported version")
)

// Section type identifiers.
const (
	sectionMarkup = 1
	sectionImage  = 2
	sectionList   = 3
	sectionCard   = 10
)

// Marker type identifiers.
const (
	markerText = 0
	markerAtom = 1
)

// ParseReader reads a JSON Mobiledoc document from r and parses it.
// See Parse.
func ParseReader(r io.Reader) (*Document, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("mobiledoc: reading document: %w", err)
	}
	return Parse(data)
}

// Parse parses a JSON Mobiledoc document. Versions 0.3.0, 0.3.1 and 0.3.2
// are supported.
//
// Parsing is strict about structure and lenient about vocabulary. A document
// with missing or null required fields, out-of-range or null indexes, values
// of the wrong type, or markups left open at the end of a section is rejected
// with an error wrapping ErrInvalid. The markups, atoms and cards tables may
// be missing or null, attributes may be null, and card and atom payloads may
// be any JSON value, null included. Tag names outside the spec's lists are
// kept (lowercased), and sections of an unknown type are skipped, since the
// spec reserves those identifiers for future use.
func Parse(data []byte) (*Document, error) {
	var top struct {
		Version  *string           `json:"version"`
		Markups  []json.RawMessage `json:"markups"`
		Atoms    []json.RawMessage `json:"atoms"`
		Cards    []json.RawMessage `json:"cards"`
		Sections []json.RawMessage `json:"sections"`
	}
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, invalidf("%v", err)
	}
	if top.Version == nil {
		return nil, invalidf("version missing")
	}
	switch *top.Version {
	case "0.3.0", "0.3.1", "0.3.2":
	default:
		return nil, fmt.Errorf("%w %q", ErrUnsupportedVersion, *top.Version)
	}
	if top.Sections == nil {
		return nil, invalidf("sections missing")
	}

	p := parser{}
	var err error
	if p.markups, err = parseTable(top.Markups, "markup", parseMarkupDef); err != nil {
		return nil, err
	}
	if p.atoms, err = parseTable(top.Atoms, "atom", parseAtomDef); err != nil {
		return nil, err
	}
	if p.cards, err = parseTable(top.Cards, "card", parseCardDef); err != nil {
		return nil, err
	}

	doc := &Document{Version: *top.Version}
	for i, raw := range top.Sections {
		s, err := p.section(raw)
		if err != nil {
			return nil, fmt.Errorf("section %d: %w", i, err)
		}
		if s != nil {
			doc.Sections = append(doc.Sections, s)
		}
	}
	return doc, nil
}

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, args...)...)
}

type markupDef struct {
	tag   string
	attrs map[string]string
}

type parser struct {
	markups []markupDef
	atoms   []Atom
	cards   []CardSection
}

func parseTable[T any](raws []json.RawMessage, what string, parse func([]json.RawMessage) (T, error)) ([]T, error) {
	out := make([]T, 0, len(raws))
	for i, raw := range raws {
		var fields []json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			return nil, invalidf("%s %d: not an array", what, i)
		}
		v, err := parse(fields)
		if err != nil {
			return nil, fmt.Errorf("%s %d: %w", what, i, err)
		}
		out = append(out, v)
	}
	return out, nil
}

// parseMarkupDef parses [tagName, optionalAttributes].
func parseMarkupDef(f []json.RawMessage) (markupDef, error) {
	if len(f) < 1 || len(f) > 2 {
		return markupDef{}, invalidf("want 1 or 2 elements, got %d", len(f))
	}
	var m markupDef
	if err := decode(f[0], &m.tag, "tag name"); err != nil {
		return markupDef{}, err
	}
	m.tag = strings.ToLower(m.tag)
	if len(f) == 2 {
		attrs, err := parseAttrs(f[1])
		if err != nil {
			return markupDef{}, err
		}
		m.attrs = attrs
	}
	return m, nil
}

// parseAtomDef parses [atomName, atomText, atomPayload].
func parseAtomDef(f []json.RawMessage) (Atom, error) {
	if len(f) != 3 {
		return Atom{}, invalidf("want 3 elements, got %d", len(f))
	}
	var a Atom
	if err := decode(f[0], &a.Name, "name"); err != nil {
		return Atom{}, err
	}
	if err := decode(f[1], &a.Text, "text"); err != nil {
		return Atom{}, err
	}
	a.Payload = f[2]
	return a, nil
}

// parseCardDef parses [cardName, cardPayload].
func parseCardDef(f []json.RawMessage) (CardSection, error) {
	if len(f) != 2 {
		return CardSection{}, invalidf("want 2 elements, got %d", len(f))
	}
	var c CardSection
	if err := decode(f[0], &c.Name, "name"); err != nil {
		return CardSection{}, err
	}
	c.Payload = f[1]
	return c, nil
}

// parseAttrs parses an optional flat [key, value, key, value, ...] array of
// strings. A null or empty array yields nil; a null key or value is invalid.
func parseAttrs(raw json.RawMessage) (map[string]string, error) {
	if isNull(raw) {
		return nil, nil
	}
	var kv []*string
	if err := decode(raw, &kv, "attributes"); err != nil {
		return nil, err
	}
	if len(kv)%2 != 0 {
		return nil, invalidf("attributes must be key/value pairs")
	}
	if len(kv) == 0 {
		return nil, nil
	}
	attrs := make(map[string]string, len(kv)/2)
	for i := 0; i < len(kv); i += 2 {
		if kv[i] == nil || kv[i+1] == nil {
			return nil, invalidf("attribute %d: null", i/2)
		}
		attrs[*kv[i]] = *kv[i+1]
	}
	return attrs, nil
}

// decode unmarshals a required value. Unlike json.Unmarshal, which leaves
// the target untouched for null, it rejects null.
func decode(raw json.RawMessage, v any, what string) error {
	if isNull(raw) {
		return invalidf("%s: null", what)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return invalidf("%s: %v", what, err)
	}
	return nil
}

func isNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

// section parses one entry of the sections array. It returns nil, nil for a
// section of an unknown type.
func (p *parser) section(raw json.RawMessage) (Section, error) {
	var f []json.RawMessage
	if err := decode(raw, &f, "section"); err != nil {
		return nil, err
	}
	if len(f) < 2 {
		return nil, invalidf("want at least 2 elements, got %d", len(f))
	}
	var typ int
	if err := decode(f[0], &typ, "section type"); err != nil {
		return nil, err
	}

	switch typ {
	case sectionMarkup:
		// [1, tagName, markers, optionalSectionAttributes]
		if len(f) < 3 || len(f) > 4 {
			return nil, invalidf("markup section: want 3 or 4 elements, got %d", len(f))
		}
		s := &MarkupSection{}
		if err := decode(f[1], &s.Tag, "tag name"); err != nil {
			return nil, err
		}
		s.Tag = strings.ToLower(s.Tag)
		var err error
		if s.Content, err = p.markers(f[2]); err != nil {
			return nil, err
		}
		if len(f) == 4 {
			if s.Attrs, err = parseAttrs(f[3]); err != nil {
				return nil, err
			}
		}
		return s, nil

	case sectionList:
		// [3, tagName, [markers, markers, ...], optionalSectionAttributes]
		if len(f) < 3 || len(f) > 4 {
			return nil, invalidf("list section: want 3 or 4 elements, got %d", len(f))
		}
		s := &ListSection{}
		if err := decode(f[1], &s.Tag, "tag name"); err != nil {
			return nil, err
		}
		s.Tag = strings.ToLower(s.Tag)
		var items []json.RawMessage
		if err := decode(f[2], &items, "list items"); err != nil {
			return nil, err
		}
		for i, item := range items {
			content, err := p.markers(item)
			if err != nil {
				return nil, fmt.Errorf("item %d: %w", i, err)
			}
			s.Items = append(s.Items, content)
		}
		if len(f) == 4 {
			var err error
			if s.Attrs, err = parseAttrs(f[3]); err != nil {
				return nil, err
			}
		}
		return s, nil

	case sectionImage:
		// [2, src]
		if len(f) != 2 {
			return nil, invalidf("image section: want 2 elements, got %d", len(f))
		}
		s := &ImageSection{}
		if err := decode(f[1], &s.Src, "image src"); err != nil {
			return nil, err
		}
		return s, nil

	case sectionCard:
		// [10, cardIndex]
		if len(f) != 2 {
			return nil, invalidf("card section: want 2 elements, got %d", len(f))
		}
		var idx int
		if err := decode(f[1], &idx, "card index"); err != nil {
			return nil, err
		}
		if idx < 0 || idx >= len(p.cards) {
			return nil, invalidf("card index %d out of range (%d cards)", idx, len(p.cards))
		}
		c := p.cards[idx]
		return &c, nil
	}
	return nil, nil
}

// markers parses a markers array into an inline tree.
//
// Each marker is [type, openMarkupIndexes, numberOfClosedMarkups, value].
// Markups are opened onto a stack and closed in LIFO order; content is
// appended to the innermost open markup.
func (p *parser) markers(raw json.RawMessage) ([]Inline, error) {
	var markers []json.RawMessage
	if err := decode(raw, &markers, "markers"); err != nil {
		return nil, err
	}

	var root []Inline
	var stack []*Markup
	add := func(in Inline) {
		if n := len(stack); n > 0 {
			stack[n-1].Children = append(stack[n-1].Children, in)
		} else {
			root = append(root, in)
		}
	}

	for i, rawMarker := range markers {
		if err := p.marker(rawMarker, add, &stack); err != nil {
			return nil, fmt.Errorf("marker %d: %w", i, err)
		}
	}
	if len(stack) > 0 {
		return nil, invalidf("%d markups left open", len(stack))
	}
	return root, nil
}

func (p *parser) marker(raw json.RawMessage, add func(Inline), stack *[]*Markup) error {
	var f []json.RawMessage
	if err := decode(raw, &f, "marker"); err != nil {
		return err
	}
	if len(f) != 4 {
		return invalidf("want 4 elements, got %d", len(f))
	}
	var (
		typ   int
		opens []*int
		close int
	)
	if err := decode(f[0], &typ, "marker type"); err != nil {
		return err
	}
	if err := decode(f[1], &opens, "open markups"); err != nil {
		return err
	}
	if err := decode(f[2], &close, "closed markup count"); err != nil {
		return err
	}

	for i, idx := range opens {
		if idx == nil {
			return invalidf("open markup %d: null", i)
		}
		if *idx < 0 || *idx >= len(p.markups) {
			return invalidf("markup index %d out of range (%d markups)", *idx, len(p.markups))
		}
		def := p.markups[*idx]
		m := &Markup{Tag: def.tag, Attrs: def.attrs}
		add(m)
		*stack = append(*stack, m)
	}

	switch typ {
	case markerText:
		var s string
		if err := decode(f[3], &s, "text value"); err != nil {
			return err
		}
		add(&Text{Value: s})
	case markerAtom:
		var idx int
		if err := decode(f[3], &idx, "atom index"); err != nil {
			return err
		}
		if idx < 0 || idx >= len(p.atoms) {
			return invalidf("atom index %d out of range (%d atoms)", idx, len(p.atoms))
		}
		a := p.atoms[idx]
		add(&a)
	default:
		return invalidf("unknown marker type %d", typ)
	}

	if close < 0 || close > len(*stack) {
		return invalidf("closes %d markups but %d are open", close, len(*stack))
	}
	*stack = (*stack)[:len(*stack)-close]
	return nil
}
