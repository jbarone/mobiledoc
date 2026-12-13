package mobiledoc_test

import (
	"encoding/json"
	"log"
	"os"

	"github.com/jbarone/mobiledoc"
)

func Example() {
	src := []byte(`{
		"version": "0.3.2",
		"markups": [["strong"], ["a", ["href", "https://example.com"]]],
		"atoms": [["mention", "@bob", {"id": 42}]],
		"cards": [["note", {"text": "Remember to hydrate."}]],
		"sections": [
			[1, "h2", [[0, [], 0, "Hello"]]],
			[1, "p", [
				[0, [0], 1, "Welcome"],
				[0, [], 0, " back, "],
				[1, [], 0, 0],
				[0, [], 0, ". See "],
				[0, [1], 1, "the docs"],
				[0, [], 0, "."]
			]],
			[10, 0],
			[3, "ul", [[[0, [], 0, "one"]], [[0, [], 0, "two"]]]]
		]
	}`)

	doc, err := mobiledoc.Parse(src)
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
	}
	if err := md.Render(os.Stdout, doc); err != nil {
		log.Fatal(err)
	}
	// Output:
	// ## Hello
	//
	// **Welcome** back, @bob. See [the docs](https://example.com).
	//
	// > **Note:** Remember to hydrate.
	//
	// * one
	// * two
}
