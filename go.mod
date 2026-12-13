module github.com/jbarone/mobiledoc

go 1.22

// Goldmark is used only by tests (commonmark_test.go), to check the rendered
// Markdown with the CommonMark processor Hugo uses. The package itself has
// no dependencies.
require github.com/yuin/goldmark v1.5.3
