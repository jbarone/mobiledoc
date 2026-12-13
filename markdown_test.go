package mobiledoc

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// doc builds a 0.3.2 document from JSON fragments for markups, atoms, cards
// and sections.
func doc(markups, atoms, cards, sections string) string {
	or := func(s string) string {
		if s == "" {
			return "[]"
		}
		return s
	}
	return `{"version":"0.3.2","markups":` + or(markups) + `,"atoms":` + or(atoms) +
		`,"cards":` + or(cards) + `,"sections":` + or(sections) + `}`
}

// p is a paragraph section containing plain text markers.
func p(texts ...string) string {
	var ms []string
	for _, t := range texts {
		ms = append(ms, `[0,[],0,"`+t+`"]`)
	}
	return `[1,"p",[` + strings.Join(ms, ",") + `]]`
}

func render(t *testing.T, md *Markdown, src string) (string, error) {
	t.Helper()
	d, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if md == nil {
		md = &Markdown{}
	}
	var buf bytes.Buffer
	err = md.Render(&buf, d)
	return buf.String(), err
}

var softReturn = &Markdown{Atoms: map[string]AtomFunc{
	"soft-return": func(*Atom) (string, error) { return HardBreak, nil },
}}

func TestMarkdown(t *testing.T) {
	const br = `[["soft-return","",{}]]`
	tests := []struct {
		name string
		md   *Markdown
		src  string
		want string
	}{
		{
			name: "empty document",
			src:  doc("", "", "", ""),
			want: "",
		},
		{
			name: "all heading levels",
			src: doc("", "", "", `[[1,"h1",[[0,[],0,"1"]]],[1,"h2",[[0,[],0,"2"]]],[1,"h3",[[0,[],0,"3"]]],
				[1,"h4",[[0,[],0,"4"]]],[1,"h5",[[0,[],0,"5"]]],[1,"H6",[[0,[],0,"6"]]],`+p("after")+`]`),
			want: "# 1\n\n## 2\n\n### 3\n\n#### 4\n\n##### 5\n\n###### 6\n\nafter\n",
		},
		{
			name: "heading ending in #",
			src:  doc("", "", "", `[[1,"h2",[[0,[],0,"Learn C #"]]]]`),
			want: "## Learn C \\#\n",
		},
		{
			name: "quotes",
			src:  doc("", "", "", `[[1,"blockquote",[[0,[],0,"a"]]],[1,"aside",[[0,[],0,"b"]]],[1,"pull-quote",[[0,[],0,"c"]]]]`),
			want: "> a\n\n> b\n\n> c\n",
		},
		{
			name: "image section followed by a paragraph",
			src:  doc("", "", "", `[[2,"x.png"],`+p("after")+`]`),
			want: "![](x.png)\n\nafter\n",
		},
		{
			name: "ordered list",
			src:  doc("", "", "", `[[3,"ol",[[[0,[],0,"a"]],[[0,[],0,"b"]]]]]`),
			want: "1. a\n2. b\n",
		},
		{
			name: "empty list items skipped",
			src:  doc("", "", "", `[[3,"ol",[[[0,[],0,"a"]],[[0,[],0," "]],[[0,[],0,"b"]]]]]`),
			want: "1. a\n2. b\n",
		},
		{
			name: "consecutive lists stay separate",
			src: doc("", "", "", `[[3,"ul",[[[0,[],0,"a"]]]],[3,"ul",[[[0,[],0,"b"]]]],[3,"ul",[[[0,[],0,"c"]]]],
				[3,"ol",[[[0,[],0,"d"]]]],[3,"ol",[[[0,[],0,"e"]]]]]`),
			want: "* a\n\n- b\n\n* c\n\n1. d\n\n1) e\n",
		},
		{
			name: "trailing and inner empty paragraphs dropped",
			src:  doc("", "", "", `[`+p("a")+`,`+p("")+`,`+p("b")+`,`+p("")+`,[1,"p",[]]]`),
			want: "a\n\nb\n",
		},
		{
			name: "soft return in paragraph, list item and quote",
			md:   softReturn,
			src: doc("", br, "", `[[1,"p",[[0,[],0,"a"],[1,[],0,0],[0,[],0,"b"]]],
				[3,"ul",[[[0,[],0,"c"],[1,[],0,0],[0,[],0,"d"]]]],
				[1,"blockquote",[[0,[],0,"e"],[1,[],0,0],[0,[],0,"f"]]]]`),
			want: "a\\\nb\n\n* c\\\n  d\n\n> e\\\n> f\n",
		},
		{
			name: "soft return at the end of bold text",
			md:   softReturn,
			src:  doc(`[["strong"]]`, br, "", `[[1,"p",[[0,[0],0,"Contributors"],[1,[],1,0],[0,[],0,"This is"]]]]`),
			want: "**Contributors**\\\nThis is\n",
		},
		{
			name: "soft returns at the edges of blocks dropped",
			md:   softReturn,
			src: doc("", br, "", `[[1,"p",[[1,[],0,0],[0,[],0,"a"],[1,[],0,0],[1,[],0,0]]],
				[3,"ul",[[[0,[],0,"b"],[1,[],0,0]],[[1,[],0,0]]]]]`),
			want: "a\n\n* b\n",
		},
		{
			name: "soft return in a heading",
			md:   softReturn,
			src:  doc("", br, "", `[[1,"h2",[[0,[],0,"a"],[1,[],0,0],[0,[],0,"b"]]]]`),
			want: "## a b\n",
		},
		{
			name: "text after a soft return cannot start a block",
			md:   softReturn,
			src:  doc("", br, "", `[[1,"p",[[0,[],0,"a"],[1,[],0,0],[0,[],0,"# b"]]]]`),
			want: "a\\\n\\# b\n",
		},
		{
			name: "whitespace moved outside delimiters",
			src:  doc(`[["b"],["i"]]`, "", "", `[[1,"p",[[0,[],0,"x"],[0,[0],1," bold "],[0,[],0,"y"],[0,[1],1,"it\u00a0"],[0,[],0,"z\tw"],[0,[1],1,"\tq"]]]]`),
			want: "x **bold** y*it*\u00a0z\tw\t*q*\n",
		},
		{
			name: "whitespace-only formatted text",
			src:  doc(`[["b"]]`, "", "", `[[1,"p",[[0,[],0,"a"],[0,[0],1," "],[0,[],0,"b"]]]]`),
			want: "a b\n",
		},
		{
			name: "nested formatting",
			src:  doc(`[["b"],["i"]]`, "", "", `[[1,"p",[[0,[0],0,"hello "],[0,[1],0,"brave "],[0,[],1,"new "],[0,[],1,"world"]]]]`),
			want: "**hello *brave new* world**\n",
		},
		{
			name: "intraword emphasis",
			src:  doc(`[["em"]]`, "", "", `[[1,"p",[[0,[],0,"un"],[0,[0],1,"believ"],[0,[],0,"able"]]]]`),
			want: "un*believ*able\n",
		},
		{
			name: "adjacent identical markups merged",
			src:  doc(`[["b"],["b"]]`, "", "", `[[1,"p",[[0,[0],1,"a"],[0,[1],1,"b"]]]]`),
			want: "**ab**\n",
		},
		{
			name: "inline syntax escaped",
			src:  doc("", "", "", `[`+p(`2 * 3, _x_, snake_case, [a](b), <div>, \\n, ~~s~~, AT&T, &amp;, a & b, {{< x >}}`)+`]`),
			want: "2 \\* 3, \\_x\\_, snake_case, \\[a\\](b), \\<div>, \\\\n, \\~\\~s\\~\\~, AT\\&T, \\&amp;, a & b, {{\\< x >}}\n",
		},
		{
			name: "line start syntax escaped",
			src:  doc("", "", "", `[`+p("# a")+`,`+p("1. b")+`,`+p("2) c")+`,`+p("- d")+`,`+p("+ e")+`,`+p("> f")+`,`+p("===")+`,`+p("1999 was")+`,[3,"ul",[[[0,[],0,"# g"]]]]]`),
			want: "\\# a\n\n1\\. b\n\n2\\) c\n\n\\- d\n\n\\+ e\n\n\\> f\n\n\\===\n\n1999 was\n\n* \\# g\n",
		},
		{
			name: "custom escape",
			md: &Markdown{Escape: func(s string) string {
				return strings.ReplaceAll(EscapeText(s), "{{", "{{</*")
			}},
			src:  doc("", "", "", `[`+p("{{ x }}")+`]`),
			want: "{{</* x }}\n",
		},
		{
			name: "newlines in text flattened",
			src:  doc("", "", "", `[`+p(`a\n# b`)+`]`),
			want: "a # b\n",
		},
		{
			name: "links",
			src: doc(`[["a",["href","http://x.com/a b(c)"]],["a"],["a",["href","JavaScript:alert(1)"]]]`, "", "", `[[1,"p",[
				[0,[0],1,"one"],[0,[],0," "],[0,[1],1,"two"],[0,[],0," "],[0,[2],1,"three"]]]]`),
			want: "[one](http://x.com/a%20b%28c%29) two [three](unsafe:JavaScript:alert%281%29)\n",
		},
		{
			name: "code",
			src: doc(`[["code"],["b"]]`, "", "", `[[1,"p",[
				[0,[0],1,"a*b"],[0,[],0," "],[0,[0],1,"x`+"`"+`y"],[0,[],0," "],[0,[0],1,"`+"`"+`z"],[0,[],0," "],[0,[0,1],2,"<b> "]]]]`),
			want: "`a*b` ``x`y`` `` `z `` `<b>`\n",
		},
		{
			name: "s, u, sub and sup",
			src:  doc(`[["s"],["u"],["sub"],["sup"]]`, "", "", `[[1,"p",[[0,[0],1,"s"],[0,[],0," "],[0,[1],1,"u"],[0,[2],1,"sub"],[0,[3],1,"sup"]]]]`),
			want: "~~s~~ usubsup\n",
		},
		{
			name: "s, u, sub and sup as inline HTML",
			md:   &Markdown{InlineHTML: true},
			src:  doc(`[["s"],["u"],["sub"],["sup"]]`, "", "", `[[1,"p",[[0,[0],1,"s"],[0,[],0," "],[0,[1],1,"u"],[0,[2],1,"sub"],[0,[3],1,"sup"]]]]`),
			want: "~~s~~ <u>u</u><sub>sub</sub><sup>sup</sup>\n",
		},
		{
			name: "unknown markup keeps its content",
			src:  doc(`[["span"]]`, "", "", `[[1,"p",[[0,[0],0,"a"],[0,[],1,"b"],[0,[],0,"c"]]]]`),
			want: "abc\n",
		},
		{
			name: "unknown atom rendered as escaped text",
			src:  doc("", `[["mention","@bob_",{}]]`, "", `[[1,"p",[[0,[],0,"hi "],[1,[],0,0]]]]`),
			want: "hi @bob\\_\n",
		},
		{
			name: "unknown card skipped",
			src:  doc("", "", `[["gallery",{}]]`, `[`+p("a")+`,[10,0],`+p("b")+`]`),
			want: "a\n\nb\n",
		},
		{
			name: "unknown card handler",
			md: &Markdown{UnknownCard: func(c *CardSection) (string, error) {
				return "<!-- " + c.Name + " -->", nil
			}},
			src:  doc("", "", `[["gallery",{}]]`, `[[10,0]]`),
			want: "<!-- gallery -->\n",
		},
		{
			name: "card output: leading blank lines and trailing whitespace trimmed, indentation kept",
			md: &Markdown{Cards: map[string]CardFunc{
				"md": func(*CardSection) (string, error) { return "\n  \n    code\n\n", nil },
			}},
			src:  doc("", "", `[["md",{}]]`, `[[10,0],`+p("after")+`]`),
			want: "    code\n\nafter\n",
		},
		{
			name: "card returning nothing omitted",
			md: &Markdown{Cards: map[string]CardFunc{
				"nothing": func(*CardSection) (string, error) { return "", nil },
			}},
			src:  doc("", "", `[["nothing",{}]]`, `[`+p("a")+`,[10,0],`+p("b")+`]`),
			want: "a\n\nb\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := render(t, tt.md, tt.src)
			if err != nil {
				t.Fatalf("Render: %v", err)
			}
			if got != tt.want {
				t.Errorf("got:\n%q\nwant:\n%q", got, tt.want)
			}
		})
	}
}

func TestMarkdown_errors(t *testing.T) {
	errHandler := errors.New("handler failed")
	tests := []struct {
		name string
		md   *Markdown
		src  string
		want error
	}{
		{
			name: "strict unknown card",
			md:   &Markdown{UnknownCard: ErrorOnUnknownCard},
			src:  doc("", "", `[["gallery",{}]]`, `[[10,0]]`),
			want: ErrUnknownCard,
		},
		{
			name: "strict unknown atom",
			md:   &Markdown{UnknownAtom: ErrorOnUnknownAtom},
			src:  doc("", `[["mention","@bob",{}]]`, "", `[[1,"p",[[1,[],0,0]]]]`),
			want: ErrUnknownAtom,
		},
		{
			name: "card handler error",
			md: &Markdown{Cards: map[string]CardFunc{
				"x": func(*CardSection) (string, error) { return "", errHandler },
			}},
			src:  doc("", "", `[["x",{}]]`, `[[10,0]]`),
			want: errHandler,
		},
		{
			name: "atom handler error inside a list",
			md: &Markdown{Atoms: map[string]AtomFunc{
				"x": func(*Atom) (string, error) { return "", errHandler },
			}},
			src:  doc("", `[["x","",{}]]`, "", `[[3,"ul",[[[1,[],0,0]]]]]`),
			want: errHandler,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := render(t, tt.md, tt.src)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if got != "" {
				t.Errorf("wrote %q on error, want nothing", got)
			}
		})
	}
}
