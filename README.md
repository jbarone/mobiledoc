## Mobiledoc Renderer

[![MIT License](https://img.shields.io/badge/license-MIT-brightgreen.svg)](/LICENSE)
[![Go Reference](https://pkg.go.dev/badge/github.com/jbarone/mobiledoc.svg)](https://pkg.go.dev/github.com/jbarone/mobiledoc)
[![Go Report Card](https://goreportcard.com/badge/github.com/jbarone/mobiledoc)](https://goreportcard.com/report/github.com/jbarone/mobiledoc)

A Go library for parsing the [Mobiledoc
format](https://github.com/bustle/mobiledoc-kit/blob/master/MOBILEDOC.md) used
by [Mobiledoc-Kit](https://github.com/bustle/mobiledoc-kit) and rendering it as
Markdown (CommonMark).

Mobiledoc versions 0.3.0, 0.3.1 and 0.3.2 are supported. 0.3.2 is the latest
version of the format, which has not changed since 2019.

## Motivation

This project was created to help with the conversion of Ghost Blog exports to
Hugo Blog format, using the tool
[ghostToHugo](http://github.com/jbarone/ghostToHugo). Starting in version 2.0.0
Ghost switched from using Markdown to using Mobiledoc as the underlying format
of the post content.

The library itself knows nothing about Ghost. Cards and atoms are defined by the
application that wrote a document, so the application using this library
supplies the handlers for them.

Note that Ghost has since moved from Mobiledoc to its Lexical format (Ghost 5.68
and later). In a Ghost export, only posts that have not been edited since then
still carry their content in the `mobiledoc` field.

## Example

```go
doc, err := mobiledoc.Parse(data)
if err != nil {
	log.Fatal(err)
}

md := &mobiledoc.Markdown{
	Cards: map[string]mobiledoc.CardFunc{
		"note": func(c *mobiledoc.CardSection) (string, error) {
			var p struct{ Text string }
			if err := json.Unmarshal(c.Payload, &p); err != nil {
				return "", err
			}
			return "> **Note:** " + p.Text, nil
		},
	},
	Atoms: map[string]mobiledoc.AtomFunc{
		"soft-return": func(*mobiledoc.Atom) (string, error) {
			return mobiledoc.HardBreak, nil
		},
	},
}
if err := md.Render(os.Stdout, doc); err != nil {
	log.Fatal(err)
}
```

By default, cards without a handler are omitted and atoms without one render
as their text value. Set `UnknownCard` or `UnknownAtom` to change that; for
example, `mobiledoc.ErrorOnUnknownCard` makes an unhandled card an error.

`Parse` returns a plain `Document` tree, so another output format only needs a
type switch over its sections and inline content.

## Upgrading from v0.2.0

- `Parse` now returns an error wrapping `ErrInvalid` for null required values,
  null indexes or attribute entries, and markup left open at the end of a
  section or list item. Optional attribute lists and lookup tables can still
  be missing or null. Card and atom payloads can contain any JSON value.
- Atom handlers now run inside code spans. This includes `UnknownAtom`, so
  strict mode can report previously missed atoms. Handler output inside a
  code span becomes literal code text.
- Markdown output can change at formatting boundaries and in link and image
  destinations. Review saved output when upgrading.

## Migrating to the v0.2.0 API

Parsing and rendering are separate steps. Handlers receive typed values and
can return errors.

| Previous API | Since v0.2.0 |
| --- | --- |
| `mobiledoc.NewMobiledoc(r)` | `doc, err := mobiledoc.ParseReader(r)` (or `Parse(data)`) |
| `.WithCard(name, card)` | `md := &mobiledoc.Markdown{Cards: map[string]mobiledoc.CardFunc{name: f}}` |
| `.WithAtom(name, atom)` | `Markdown.Atoms: map[string]mobiledoc.AtomFunc{name: f}` |
| `.Render(w)` | `md.Render(w, doc)` |
| `type Card func(payload interface{}) string` | `type CardFunc func(c *CardSection) (string, error)`. Decode `c.Payload` (`json.RawMessage`) into your own struct |
| `type Atom func(value string, payload interface{}) string` | `type AtomFunc func(a *Atom) (string, error)`. The value is `a.Text`, the payload `a.Payload` |
| Built-in `image-card` handler | Removed. The package ships no application-specific cards, so register your own. (Ghost's image card is named `image`.) |
| A `soft-return` handler returning `"\n"` | Return `mobiledoc.HardBreak`. A bare newline in a paragraph is only a soft break. |

For conversions where missing content is an error, set `UnknownCard` to
`mobiledoc.ErrorOnUnknownCard` and `UnknownAtom` to `mobiledoc.ErrorOnUnknownAtom`.
By default the renderer omits unhandled cards and uses the text of unhandled
atoms. Handler errors stop rendering before any output is written.

## Output notes and limitations

- **Strikethrough** uses the GitHub Flavored Markdown extension `~~text~~`.
  Enable `extension.Strikethrough` in Goldmark to render it.
- **Formatting** can fall back to plain text when Markdown would display
  literal delimiters. For example, `go` followed by a bold `!` renders as
  `go!`. Nested links and repeated formatting are flattened. Set `InlineHTML`
  to preserve `u`, `sub` and `sup` as HTML tags.
- **URLs** lose tabs, newlines and surrounding control characters before
  the renderer prefixes `javascript:` and `vbscript:` with `unsafe:`.
  Other schemes, including `data:`, are allowed. The renderer escapes
  characters that Markdown would interpret inside destinations.
- **Handler output** can contain raw Markdown. Sanitize the resulting HTML
  when processing untrusted documents.

## Installation

```
$ go get github.com/jbarone/mobiledoc
```

## API Reference

[pkg.go.dev](https://pkg.go.dev/github.com/jbarone/mobiledoc)

## Tests

```
$ go test ./...
$ go test -run '^$' -fuzz=FuzzParse -fuzztime=30s .
$ go test -run '^$' -bench . .
```

`commonmark_test.go` parses the rendered Markdown with
[Goldmark](https://github.com/yuin/goldmark) and checks what a reader would
see. Only the tests import Goldmark.

Golden files are under `testdata/markdown`; regenerate them with
`go test -run '^TestRender' -update .` and review the diff.

## Credits

Much credit is given to
[mobiledoc-markdown-renderer](https://github.com/yuloh/mobiledoc-markdown-renderer),
from which much inspiration for this code was taken.

## License

Released under the [MIT](./LICENSE) license.
