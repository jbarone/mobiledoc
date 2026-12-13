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

## Installation

```
$ go get github.com/jbarone/mobiledoc
```

## API Reference

[pkg.go.dev](https://pkg.go.dev/github.com/jbarone/mobiledoc)

## Tests

```
$ go test ./...
$ go test -fuzz=FuzzParse -fuzztime=30s .
```

Golden files are under `testdata/markdown`; regenerate them with
`go test -run '^TestRender' -update .` and review the diff.

## Credits

Much credit is given to
[mobiledoc-markdown-renderer](https://github.com/yuloh/mobiledoc-markdown-renderer),
from which much inspiration for this code was taken.

## License

Released under the [MIT](./LICENSE) license.
