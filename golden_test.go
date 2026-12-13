package mobiledoc

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var updateFlag = flag.Bool("update", false, "update the expected output of golden file tests")

// golden compares got with the contents of file, or rewrites file with got
// when -update is set.
func golden(t *testing.T, got []byte, file string) {
	t.Helper()
	if *updateFlag {
		if err := os.WriteFile(file, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("output differs from %s\ngot:\n%s\nwant:\n%s", file, got, want)
	}
}

func renderFile(t *testing.T, md *Markdown, file string) []byte {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	var buf bytes.Buffer
	if err := md.Render(&buf, doc); err != nil {
		t.Fatalf("Render: %v", err)
	}
	return buf.Bytes()
}

// TestRender renders the spec-level fixtures in testdata/<name>.json and
// compares them with testdata/markdown/<name>.golden.
func TestRender(t *testing.T) {
	tests := []string{
		"empty_0.3.0",
		"empty_0.3.1",
		"empty_0.3.2",
		"image_section_0.3.0",
		"image_section_0.3.1",
		"without_markup_0.3.0",
		"without_markup_0.3.1",
		"simple_markup_0.3.0",
		"simple_markup_0.3.1",
		"attribute_markup_0.3.0",
		"attribute_markup_0.3.1",
		"multi_marker_section_0.3.1",
		"list_section_0.3.1",
		"image_card_0.3.1",
		"section_attributes_0.3.2",
		"atom_0.3.1",
	}
	md := &Markdown{
		Cards: map[string]CardFunc{
			"image-card": func(c *CardSection) (string, error) {
				var p struct{ Src string }
				if err := json.Unmarshal(c.Payload, &p); err != nil {
					return "", err
				}
				return "![](" + p.Src + ")", nil
			},
		},
		Atoms: map[string]AtomFunc{
			"hello-atom": func(a *Atom) (string, error) { return "Hello " + a.Text, nil },
		},
	}
	for _, name := range tests {
		t.Run(name, func(t *testing.T) {
			got := renderFile(t, md, filepath.Join("testdata", name+".json"))
			golden(t, got, filepath.Join("testdata", "markdown", name+".golden"))
		})
	}
}

// Ghost-style card and atom handlers. They live in the test because this
// package is independent of Ghost: an application such as ghostToHugo brings
// its own handlers. They show what such handlers look like.
var ghostMarkdown = &Markdown{
	Atoms: map[string]AtomFunc{
		"soft-return": ghostSoftReturn,
		"soft-break":  ghostSoftReturn,
	},
	Cards: map[string]CardFunc{
		"card-markdown": ghostMarkdownCard,
		"markdown":      ghostMarkdownCard,
		"hr":            func(*CardSection) (string, error) { return "---", nil },
		"image":         ghostImageCard,
		"code":          ghostCodeCard,
	},
}

func ghostSoftReturn(*Atom) (string, error) { return HardBreak, nil }

func ghostMarkdownCard(c *CardSection) (string, error) {
	var p struct{ Markdown string }
	err := json.Unmarshal(c.Payload, &p)
	return p.Markdown, err
}

func ghostImageCard(c *CardSection) (string, error) {
	var p struct{ Src, Caption string }
	if err := json.Unmarshal(c.Payload, &p); err != nil {
		return "", err
	}
	if p.Caption != "" {
		return fmt.Sprintf("{{< figure src=%q caption=%q >}}", p.Src, p.Caption), nil
	}
	return fmt.Sprintf("{{< figure src=%q >}}", p.Src), nil
}

func ghostCodeCard(c *CardSection) (string, error) {
	var p struct{ Code, Language string }
	if err := json.Unmarshal(c.Payload, &p); err != nil {
		return "", err
	}
	return "```" + p.Language + "\n" + p.Code + "\n```", nil
}

// TestRender_ghost renders real Ghost posts, testdata/ghost_*.json, and
// compares them with testdata/markdown/ghost_*.md.
func TestRender_ghost(t *testing.T) {
	files, err := filepath.Glob("testdata/ghost_*.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".json")
		t.Run(name, func(t *testing.T) {
			got := renderFile(t, ghostMarkdown, file)
			golden(t, got, filepath.Join("testdata", "markdown", name+".md"))
		})
	}
}
