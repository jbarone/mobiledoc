package mobiledoc

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

// FuzzParse checks that no input makes Parse or Render panic.
//
//	go test -fuzz=FuzzParse -fuzztime=30s .
func FuzzParse(f *testing.F) {
	files, err := filepath.Glob("testdata/*.json")
	if err != nil {
		f.Fatal(err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	md := &Markdown{
		InlineHTML:  true,
		Atoms:       map[string]AtomFunc{"soft-return": func(*Atom) (string, error) { return HardBreak, nil }},
		UnknownCard: func(c *CardSection) (string, error) { return string(c.Payload), nil },
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := Parse(data)
		if err != nil {
			return
		}
		if err := md.Render(io.Discard, d); err != nil {
			t.Fatalf("Render of a parsed document failed: %v", err)
		}
	})
}
