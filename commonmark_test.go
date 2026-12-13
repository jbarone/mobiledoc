package mobiledoc

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	ext "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var commonMark = goldmark.New(goldmark.WithExtensions(extension.Strikethrough))

// Check the actual HTML, including link destinations and block structure.
func TestCommonMark(t *testing.T) {
	const link = `[["a",["href","https://x.com"]]]`
	linkTo := func(href string) string { return `[["a",["href","` + href + `"]]]` }
	linked := `[[1,"p",[[0,[0],1,"x"]]]]`
	tests := []struct {
		name string
		md   *Markdown
		src  string
		want string
	}{
		{
			name: "bold punctuation right after a word",
			src:  doc(`[["b"]]`, "", "", `[[1,"p",[[0,[],0,"go"],[0,[0],1,"!"]]]]`),
			want: `<p>go!</p>`,
		},
		{
			name: "bold ending in punctuation right before a word",
			src:  doc(`[["b"]]`, "", "", `[[1,"p",[[0,[0],1,"go!"],[0,[],0,"x"]]]]`),
			want: `<p>go!x</p>`,
		},
		{
			name: "bold punctuation between spaces",
			src:  doc(`[["b"]]`, "", "", `[[1,"p",[[0,[],0,"a "],[0,[0],1,"!"],[0,[],0," c"]]]]`),
			want: `<p>a <strong>!</strong> c</p>`,
		},
		{
			name: "intraword bold",
			src:  doc(`[["b"]]`, "", "", `[[1,"p",[[0,[],0,"a"],[0,[0],1,"b"],[0,[],0,"c"]]]]`),
			want: `<p>a<strong>b</strong>c</p>`,
		},
		{
			name: "nested emphasis",
			src:  doc(`[["b"],["i"]]`, "", "", `[[1,"p",[[0,[0],0,"hello "],[0,[1],0,"brave "],[0,[],1,"new"],[0,[],1," world"]]]]`),
			want: `<p><strong>hello <em>brave new</em> world</strong></p>`,
		},
		{
			name: "intraword nested emphasis",
			src:  doc(`[["i"],["b"]]`, "", "", `[[1,"p",[[0,[],0,"go"],[0,[0,1],2,"x"],[0,[],0,"y"]]]]`),
			want: `<p>go<em><strong>x</strong></em>y</p>`,
		},
		{
			name: "adjacent emphasis sharing a delimiter character",
			src:  doc(`[["i"],["b"]]`, "", "", `[[1,"p",[[0,[0],1,"a"],[0,[1],1,"b"]]]]`),
			want: `<p><em>a</em><strong>b</strong></p>`,
		},
		{
			name: "bold followed by italic",
			src:  doc(`[["b"],["i"]]`, "", "", `[[1,"p",[[0,[0],1,"a"],[0,[1],1,"b"]]]]`),
			want: `<p><strong>a</strong><em>b</em></p>`,
		},
		{
			name: "bold inside bold",
			src:  doc(`[["b"],["strong"]]`, "", "", `[[1,"p",[[0,[0],0,"a"],[0,[1],2,"b"]]]]`),
			want: `<p><strong>ab</strong></p>`,
		},
		{
			name: "strikethrough",
			src:  doc(`[["s"]]`, "", "", `[[1,"p",[[0,[],0,"a "],[0,[0],1,"gone"]]]]`),
			want: `<p>a <del>gone</del></p>`,
		},
		{
			name: "link right after an exclamation mark",
			src:  doc(link, "", "", `[[1,"p",[[0,[],0,"Wow!"],[0,[0],1,"site"]]]]`),
			want: `<p>Wow!<a href="https://x.com">site</a></p>`,
		},
		{
			name: "link after an exclamation mark left by dropped bold",
			src:  doc(`[["b"],["a",["href","https://x.com"]]]`, "", "", `[[1,"p",[[0,[],0,"Wow"],[0,[0],1,"!"],[0,[1],1,"site"]]]]`),
			want: `<p>Wow!<a href="https://x.com">site</a></p>`,
		},
		{
			name: "link inside bold right after a word",
			src:  doc(`[["b"],["a",["href","https://x.com"]]]`, "", "", `[[1,"p",[[0,[],0,"go"],[0,[0,1],2,"x"]]]]`),
			want: `<p>go<a href="https://x.com">x</a></p>`,
		},
		{
			name: "character references in text",
			src:  doc("", "", "", `[`+p(`&copy; &#169; &amp; AT&T a & b`)+`]`),
			want: `<p>&amp;copy; &amp;#169; &amp;amp; AT&amp;T a &amp; b</p>`,
		},
		{
			name: "character reference split across text markers",
			src:  doc("", "", "", `[`+p("AT&", "copy;")+`]`),
			want: `<p>AT&amp;copy;</p>`,
		},
		{
			name: "backslashes in text",
			src:  doc("", "", "", `[`+p(`a\\*b\\`)+`]`),
			want: `<p>a\*b\</p>`,
		},
		{
			name: "link destination keeps a literal character reference",
			src:  doc(linkTo("https://x.com/?a=1&copy;=2"), "", "", linked),
			want: `<p><a href="https://x.com/?a=1&amp;copy;=2">x</a></p>`,
		},
		{
			name: "link destination keeps a literal backslash",
			src:  doc(linkTo(`https://x.com/a\\*b`), "", "", linked),
			want: `<p><a href="https://x.com/a%5C*b">x</a></p>`,
		},
		{
			name: "numeric reference cannot spell a scheme",
			src:  doc(linkTo("&#106;avascript:alert(1)"), "", "", linked),
			want: `<p><a href="&amp;#106;avascript:alert%281%29">x</a></p>`,
		},
		{
			name: "controls removed before the scheme check",
			src:  doc(linkTo(`java\tscript:alert(1)`), "", "", linked),
			want: `<p><a href="unsafe:javascript:alert%281%29">x</a></p>`,
		},
		{
			name: "parentheses and spaces in a link destination",
			src:  doc(linkTo("https://x.com/a b(c)"), "", "", linked),
			want: `<p><a href="https://x.com/a%20b%28c%29">x</a></p>`,
		},
		{
			name: "image section URL normalized",
			src:  doc("", "", "", `[[2," java\nscript:alert(1)"]]`),
			want: `<p><img src="unsafe:javascript:alert%281%29" alt=""></p>`,
		},
		{
			name: "soft return",
			md:   softReturn,
			src:  doc("", `[["soft-return","",{}]]`, "", `[[1,"p",[[0,[],0,"a"],[1,[],0,0],[0,[],0,"b"]]]]`),
			want: `<p>a<br>
b</p>`,
		},
		{
			name: "atom handler inside code",
			md: &Markdown{Atoms: map[string]AtomFunc{
				"x": func(*Atom) (string, error) { return "X", nil },
			}},
			src:  doc(`[["code"]]`, `[["x","",{}]]`, "", `[[1,"p",[[0,[0],0,"a"],[1,[],1,0]]]]`),
			want: `<p><code>aX</code></p>`,
		},
		{
			name: "block syntax in text",
			src:  doc("", "", "", `[[1,"h2",[[0,[],0,"# x"]]],[1,"blockquote",[[0,[],0,"1. y"]]],[3,"ol",[[[0,[],0,"- z"]]]]]`),
			want: `<h2># x</h2>
<blockquote>
<p>1. y</p>
</blockquote>
<ol>
<li>- z</li>
</ol>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			md, err := render(t, tt.md, tt.src)
			if err != nil {
				t.Fatalf("Render: %v", err)
			}
			var html bytes.Buffer
			if err := commonMark.Convert([]byte(md), &html); err != nil {
				t.Fatal(err)
			}
			if got := strings.TrimSuffix(html.String(), "\n"); got != tt.want {
				t.Errorf("Markdown %q rendered as %q, want %q", md, got, tt.want)
			}
		})
	}
}

// Check every combination of up to three siblings, plus wrapped pairs
// with optional surrounding text. Markdown may lose formatting, but it
// must preserve non-space text and must never add formatting.
func TestCommonMark_generated(t *testing.T) {
	var units []Inline
	for _, s := range []string{"a", "!", " b ", "(x)"} {
		node := &Text{Value: s}
		units = append(units, node)
		for _, tag := range generatedTags {
			units = append(units, testMarkup(tag, node))
		}
	}
	affixes := [][]Inline{nil, {&Text{Value: "a"}}, {&Text{Value: "!"}}}
	for _, a := range units {
		checkInlines(t, []Inline{a})
		for _, b := range units {
			checkInlines(t, []Inline{a, b})
			for _, c := range units {
				checkInlines(t, []Inline{a, b, c})
			}
			for _, tag := range generatedTags {
				pair := testMarkup(tag, a, b)
				for _, pre := range affixes {
					for _, post := range affixes {
						checkInlines(t, slices.Concat(pre, []Inline{pair}, post))
					}
				}
			}
		}
	}
}

var generatedTags = []string{"b", "i", "s", "a", "code"}

func testMarkup(tag string, children ...Inline) *Markup {
	m := &Markup{Tag: tag, Children: children}
	if tag == "a" {
		m.Attrs = map[string]string{"href": "https://x.com"}
	}
	return m
}

type styledRune struct {
	char rune
	tags []string
}

// sourceRunes records the formatting allowed on each non-space character.
func sourceRunes(content []Inline) []styledRune {
	var want []styledRune
	var source func([]Inline, []string)
	source = func(nodes []Inline, tags []string) {
		for _, node := range nodes {
			switch n := node.(type) {
			case *Text:
				for _, c := range n.Value {
					if !unicode.IsSpace(c) {
						want = append(want, styledRune{c, tags})
					}
				}
			case *Markup:
				source(n.Children, append(slices.Clone(tags), n.Tag))
			}
		}
	}
	source(content, nil)
	return want
}

func checkInlines(t *testing.T, content []Inline) {
	t.Helper()
	d := &Document{Version: "0.3.2", Sections: []Section{&MarkupSection{Tag: "p", Content: content}}}
	var buf bytes.Buffer
	if err := (&Markdown{}).Render(&buf, d); err != nil {
		t.Fatal(err)
	}
	md := buf.Bytes()
	root := commonMark.Parser().Parse(text.NewReader(md))

	want := sourceRunes(content)
	pos := 0
	var visit func(ast.Node, []string)
	visit = func(node ast.Node, tags []string) {
		switch n := node.(type) {
		case *ast.Document, *ast.Paragraph:
		case *ast.Emphasis:
			if n.Level == 2 {
				tags = append(tags, "b")
			} else {
				tags = append(tags, "i")
			}
		case *ext.Strikethrough:
			tags = append(tags, "s")
		case *ast.CodeSpan:
			tags = append(tags, "code")
		case *ast.Link:
			if string(n.Destination) != "https://x.com" {
				t.Fatalf("%q changed link destination to %q", md, n.Destination)
			}
			tags = append(tags, "a")
		case *ast.Text:
			value := n.Text(md)
			if !slices.Contains(tags, "code") {
				value = util.UnescapePunctuations(value)
			}
			for _, c := range string(value) {
				if unicode.IsSpace(c) {
					continue
				}
				if pos >= len(want) || want[pos].char != c {
					t.Fatalf("%q: unexpected %q at character %d, expected %v", md, c, pos, want)
				}
				for _, tag := range tags {
					if !slices.Contains(want[pos].tags, tag) {
						t.Fatalf("%q: character %d (%q) gained %s", md, pos, c, tag)
					}
				}
				pos++
			}
		default:
			t.Fatalf("%q: unexpected Markdown node %T", md, node)
		}
		for child := node.FirstChild(); child != nil; child = child.NextSibling() {
			visit(child, tags)
		}
	}
	visit(root, nil)
	if pos != len(want) {
		t.Fatalf("%q: lost %d characters", md, len(want)-pos)
	}
}
