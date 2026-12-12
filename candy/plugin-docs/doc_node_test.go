package docs

// doc_node_test.go — the doc node's fields drive the run: projection selects the page sets the
// site emits, landing names the document the home page is projected from, and hand_authored
// may not name a tree the generator writes.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// docNodeRoot copies the hermetic fixture project into a fresh root and gives it the doc node.
func docNodeRoot(t *testing.T, node string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(fixtureProjectRoot(t))); err != nil {
		t.Fatalf("copy the fixture project: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, unifiedFileName), []byte(node), 0o644); err != nil {
		t.Fatalf("write the doc node: %v", err)
	}
	return root
}

// runGenerate generates root into a fresh content tree beside an Astro config, with the
// fixture's hand-authored pages seeded, and returns the content root.
func runGenerate(t *testing.T, root string) (string, error) {
	t.Helper()
	base := t.TempDir()
	out := filepath.Join(base, "src", "content", "docs")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "astro.config.mjs"), []byte(astroConfig()), 0o644); err != nil {
		t.Fatal(err)
	}
	seedHandAuthoredPages(t, out)
	return out, generate(root, out, fixtureMarketplaceDir(t), root)
}

func TestDocProjectionSelectsPageSets(t *testing.T) {
	root := docNodeRoot(t, "site:\n    doc:\n        description: The fixture site.\n        projection: [registry, landing]\n")
	out, err := runGenerate(t, root)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	for _, p := range []string{"reference/providers.md", "index.md"} {
		if !fileExists(filepath.Join(out, p)) {
			t.Errorf("%s is missing although its projection is selected", p)
		}
	}
	for _, p := range []string{"recipes", "reference/plugin", "reference/cli", "reference/candy", "reference/box"} {
		if fileExists(filepath.Join(out, p)) {
			t.Errorf("%s was emitted although its projection is not selected", p)
		}
	}
}

func TestDocLandingNamesTheSource(t *testing.T) {
	root := docNodeRoot(t, "site:\n    doc:\n        description: The fixture site.\n        landing: SITE.md\n")
	if err := os.WriteFile(filepath.Join(root, "SITE.md"), []byte("# Fixture Site\n\n**The fixture tagline.**\n\nThe SITE landing body.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runGenerate(t, root)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(out, "index.md"))
	if err != nil {
		t.Fatalf("read index.md: %v", err)
	}
	if !strings.Contains(string(raw), "The SITE landing body.") {
		t.Errorf("index.md is not projected from SITE.md:\n%s", raw)
	}
}

func TestCheckHandAuthoredRefusesGeneratedTrees(t *testing.T) {
	docs := []rootDoc{{File: "SOUL.md", Slug: "soul.md"}}
	if err := checkHandAuthored([]string{"dock", "forge/one-recipe.md", "drawing-office"}, docs); err != nil {
		t.Fatalf("hand-written trees refused: %v", err)
	}
	for _, tree := range []string{"reference", "recipes/build", "/index.md", "soul.md"} {
		if err := checkHandAuthored([]string{tree}, docs); err == nil {
			t.Errorf("hand_authored %q accepted, although the generator writes it", tree)
		}
	}
}
