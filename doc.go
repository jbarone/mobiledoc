// Package mobiledoc parses Mobiledoc documents and renders them as Markdown.
//
// Mobiledoc (https://github.com/bustle/mobiledoc-kit/blob/master/MOBILEDOC.md)
// is a JSON format for rich text. Versions 0.3.0, 0.3.1 and 0.3.2 are
// supported; 0.3.2 is the latest version of the format.
//
// Parsing and rendering are separate steps. Parse turns JSON into a Document,
// a tree of sections and inline content that holds no rendering behaviour.
// Markdown renders a Document as CommonMark:
//
//	doc, err := mobiledoc.Parse(data)
//	if err != nil {
//		return err
//	}
//	md := &mobiledoc.Markdown{
//		Cards: map[string]mobiledoc.CardFunc{"hr": renderRule},
//		Atoms: map[string]mobiledoc.AtomFunc{"mention": renderMention},
//	}
//	err = md.Render(w, doc)
//
// Cards and atoms are defined by the application that wrote the document, so
// this package does not render any of them itself. Register a CardFunc or
// AtomFunc for each one you need; it receives the raw JSON payload to decode
// into its own type. By default, cards without a handler are omitted and
// atoms without one are rendered as their text. Set Markdown.UnknownCard or
// Markdown.UnknownAtom to change that, for example to ErrorOnUnknownCard.
//
// The output is CommonMark, plus the GitHub Flavored Markdown strikethrough
// extension for the s markup. Link and image URLs are normalized rather than
// sanitized: javascript: and vbscript: URLs are neutralized, but other schemes
// pass through. If documents are untrusted, sanitize the HTML that your
// Markdown processor produces.
//
// To produce a format other than Markdown, walk the Document with a type
// switch over its Section and Inline types.
package mobiledoc
