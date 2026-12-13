package mobiledoc

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestParse_invalid(t *testing.T) {
	tests := []struct{ name, json string }{
		{"not json", `{`},
		{"not an object", `[]`},
		{"version missing", `{"sections":[]}`},
		{"version not a string", `{"version":3,"sections":[]}`},
		{"sections missing", `{"version":"0.3.1"}`},
		{"sections not an array", `{"version":"0.3.1","sections":{}}`},
		{"markup empty", `{"version":"0.3.1","markups":[[]],"sections":[]}`},
		{"markup tag not a string", `{"version":"0.3.1","markups":[[1]],"sections":[]}`},
		{"markup odd attributes", `{"version":"0.3.1","markups":[["a",["href"]]],"sections":[]}`},
		{"atom short", `{"version":"0.3.1","atoms":[["x","y"]],"sections":[]}`},
		{"card short", `{"version":"0.3.1","cards":[["x"]],"sections":[]}`},
		{"section empty", `{"version":"0.3.1","sections":[[]]}`},
		{"section type not a number", `{"version":"0.3.1","sections":[["1","p",[]]]}`},
		{"markup section short", `{"version":"0.3.1","sections":[[1,"p"]]}`},
		{"markup section long", `{"version":"0.3.2","sections":[[1,"p",[],[],[]]]}`},
		{"markup section odd attributes", `{"version":"0.3.2","sections":[[1,"p",[],["data-md-text-align"]]]}`},
		{"list section items not arrays", `{"version":"0.3.1","sections":[[3,"ul",[1]]]}`},
		{"image section src not a string", `{"version":"0.3.1","sections":[[2,1]]}`},
		{"card index out of range", `{"version":"0.3.1","sections":[[10,5]]}`},
		{"card index negative", `{"version":"0.3.1","cards":[["x",{}]],"sections":[[10,-1]]}`},
		{"marker short", `{"version":"0.3.1","sections":[[1,"p",[[0]]]]}`},
		{"marker type unknown", `{"version":"0.3.1","sections":[[1,"p",[[7,[],0,"x"]]]]}`},
		{"markup index equal to length", `{"version":"0.3.1","markups":[],"sections":[[1,"p",[[0,[0],1,"x"]]]]}`},
		{"markup index negative", `{"version":"0.3.1","markups":[["b"]],"sections":[[1,"p",[[0,[-1],1,"x"]]]]}`},
		{"closes more markups than open", `{"version":"0.3.1","sections":[[1,"p",[[0,[],2,"x"]]]]}`},
		{"closes negative count", `{"version":"0.3.1","sections":[[1,"p",[[0,[],-1,"x"]]]]}`},
		{"text value not a string", `{"version":"0.3.1","sections":[[1,"p",[[0,[],0,5]]]]}`},
		{"atom value not a number", `{"version":"0.3.1","atoms":[["x","y",{}]],"sections":[[1,"p",[[1,[],0,"0"]]]]}`},
		{"atom index out of range", `{"version":"0.3.1","sections":[[1,"p",[[1,[],0,0]]]]}`},
		{
			// The old renderer compensated for an unknown markup tag by
			// decrementing the opening marker's close count, so the later
			// marker that closed it over-popped the stack and panicked.
			"unknown markup closed later, too many closes",
			`{"version":"0.3.1","markups":[["span"]],"sections":[[1,"p",[[0,[0],0,"a"],[0,[],2,"b"]]]]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := Parse([]byte(tt.json))
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("Parse() = %v, %v; want error wrapping ErrInvalid", doc, err)
			}
		})
	}
}

func TestParse_unsupportedVersion(t *testing.T) {
	for _, v := range []string{"0.2.0", "0.4.0", ""} {
		_, err := Parse([]byte(`{"version":"` + v + `","sections":[]}`))
		if !errors.Is(err, ErrUnsupportedVersion) {
			t.Errorf("version %q: err = %v, want ErrUnsupportedVersion", v, err)
		}
	}
}

func TestParseReader(t *testing.T) {
	doc, err := ParseReader(strings.NewReader(`{"version":"0.3.2","sections":[[2,"x.png"]]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := &Document{Version: "0.3.2", Sections: []Section{&ImageSection{Src: "x.png"}}}
	if !reflect.DeepEqual(doc, want) {
		t.Errorf("got %#v, want %#v", doc, want)
	}
}

func TestParse_tree(t *testing.T) {
	text := func(s string) *Text { return &Text{Value: s} }

	tests := []struct {
		name string
		json string
		want []Section
	}{
		{
			name: "markups spanning markers, tags lowercased",
			json: `{"version":"0.3.1","markups":[["B"],["I"]],"sections":[[1,"P",[
				[0,[0],0,"hello "],[0,[1],0,"brave "],[0,[],1,"new "],[0,[],1,"world"]]]]}`,
			want: []Section{&MarkupSection{Tag: "p", Content: []Inline{
				&Markup{Tag: "b", Children: []Inline{
					text("hello "),
					&Markup{Tag: "i", Children: []Inline{text("brave "), text("new ")}},
					text("world"),
				}},
			}}},
		},
		{
			name: "markup attributes",
			json: `{"version":"0.3.1","markups":[["a",["href","http://x","rel","nofollow"]]],
				"sections":[[1,"p",[[0,[0],1,"x"]]]]}`,
			want: []Section{&MarkupSection{Tag: "p", Content: []Inline{
				&Markup{Tag: "a", Attrs: map[string]string{"href": "http://x", "rel": "nofollow"}, Children: []Inline{text("x")}},
			}}},
		},
		{
			name: "unknown markup kept, closed by a later marker",
			json: `{"version":"0.3.1","markups":[["span"]],"sections":[[1,"p",[[0,[0],0,"a"],[0,[],1,"b"],[0,[],0,"c"]]]]}`,
			want: []Section{&MarkupSection{Tag: "p", Content: []Inline{
				&Markup{Tag: "span", Children: []Inline{text("a"), text("b")}},
				text("c"),
			}}},
		},
		{
			name: "section attributes, 3 and 4 element sections, ghostVersion ignored",
			json: `{"version":"0.3.2","ghostVersion":"4.0","sections":[
				[1,"p",[[0,[],0,"a"]],["data-md-text-align","center"]],
				[1,"p",[[0,[],0,"b"]],[]],
				[3,"OL",[[[0,[],0,"c"]]],["data-md-text-align","right"]],
				[3,"ul",[[[0,[],0,"d"]]]]]}`,
			want: []Section{
				&MarkupSection{Tag: "p", Attrs: map[string]string{"data-md-text-align": "center"}, Content: []Inline{text("a")}},
				&MarkupSection{Tag: "p", Content: []Inline{text("b")}},
				&ListSection{Tag: "ol", Attrs: map[string]string{"data-md-text-align": "right"}, Items: [][]Inline{{text("c")}}},
				&ListSection{Tag: "ul", Items: [][]Inline{{text("d")}}},
			},
		},
		{
			name: "atoms and cards resolved",
			json: `{"version":"0.3.1","atoms":[["mention","@bob",{"id":42}]],"cards":[["hr",{}]],
				"sections":[[1,"p",[[1,[],0,0]]],[10,0]]}`,
			want: []Section{
				&MarkupSection{Tag: "p", Content: []Inline{&Atom{Name: "mention", Text: "@bob", Payload: json.RawMessage(`{"id":42}`)}}},
				&CardSection{Name: "hr", Payload: json.RawMessage(`{}`)},
			},
		},
		{
			name: "unknown section type skipped",
			json: `{"version":"0.3.1","sections":[[7,"future"],[2,"x.png"]]}`,
			want: []Section{&ImageSection{Src: "x.png"}},
		},
		{
			name: "markups left open at the end of a section",
			json: `{"version":"0.3.1","markups":[["b"]],"sections":[[1,"p",[[0,[0],0,"a"]]]]}`,
			want: []Section{&MarkupSection{Tag: "p", Content: []Inline{&Markup{Tag: "b", Children: []Inline{text("a")}}}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := Parse([]byte(tt.json))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(doc.Sections, tt.want) {
				got, _ := json.MarshalIndent(doc.Sections, "", "  ")
				want, _ := json.MarshalIndent(tt.want, "", "  ")
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}
