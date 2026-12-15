// Package loader holds the asar-loader bootstrap tooling logic:
// generating specs/loader.spec.json from the readable snippet sources
// in snippets/. It is a Go port of asar-loader/tools/
// generate_loader_spec.py and must reproduce that file's output
// byte-for-byte (JSON indent 2, ensure_ascii=False semantics).
package loader

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Anchor is one bootstrap injection point: the stock chunk path and
// its exact head anchor, plus the snippet file to prepend.
type Anchor struct {
	Path        string
	Find        string
	SnippetFile string
	Label       string
}

// DefaultAnchors are the M1 main-process and R1 renderer anchors
// (design doc docs/history/audits/v2-asar-loader.md sections 4.2/4.3).
var DefaultAnchors = []Anchor{
	{
		Path:        "background.js",
		Find:        "(()=>{var __webpack_modules__={199:(e,t,n)=>{",
		SnippetFile: "snippets/main-loader.js",
		Label:       "M1 main-process head",
	},
	{
		Path:        "name:editorview",
		Find:        "(()=>{var e={106:(e,t,a)=>{",
		SnippetFile: "snippets/renderer-loader.js",
		Label:       "R1 editorview entry head",
	},
	{
		Path:        "name:gameview",
		Find:        "(()=>{var e={363:(e,t,i)=>{",
		SnippetFile: "snippets/renderer-loader.js",
		Label:       "R1 gameview entry head",
	},
	{
		Path:        "name:index",
		Find:        "(()=>{var e={196:(e,t,a)=>{",
		SnippetFile: "snippets/renderer-loader.js",
		Label:       "R1 index entry head",
	},
}

type specReplacement struct {
	Find    string `json:"find"`
	Replace string `json:"replace"`
	Count   int    `json:"count"`
}

type specFile struct {
	Path         string            `json:"path"`
	Replacements []specReplacement `json:"replacements"`
}

type loaderSpec struct {
	ID    string     `json:"id"`
	Title string     `json:"title"`
	Risk  string     `json:"risk"`
	Files []specFile `json:"files"`
}

// GenerateSpec renders specs/loader.spec.json content from the
// snippet files under loaderDir (e.g. asar-loader/). Snippets are
// whitespace-stripped like the Python generator; each replacement
// prepends the snippet and keeps the anchor verbatim.
func GenerateSpec(loaderDir string, anchors []Anchor, log func(string)) ([]byte, error) {
	if log == nil {
		log = func(string) {}
	}
	spec := loaderSpec{
		ID:    "loader",
		Title: "v2 asar-loader bootstrap (M1 background head + R1 editorview/gameview/index heads, fail-safe)",
		Risk:  "medium",
	}
	for _, a := range anchors {
		snippetPath := filepath.Join(loaderDir, filepath.FromSlash(a.SnippetFile))
		raw, err := os.ReadFile(snippetPath)
		if err != nil {
			return nil, fmt.Errorf("ERROR: snippet not found: %s", snippetPath)
		}
		snippet := strings.TrimSpace(string(raw))
		if snippet == "" {
			return nil, fmt.Errorf("ERROR: empty snippet: %s", snippetPath)
		}
		log(fmt.Sprintf("%s: %s <- %s (%d chars)", a.Label, a.Path, a.SnippetFile, len(snippet)))
		spec.Files = append(spec.Files, specFile{
			Path: a.Path,
			Replacements: []specReplacement{{
				Find:    a.Find,
				Replace: snippet + ";" + a.Find,
				Count:   1,
			}},
		})
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(spec); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
