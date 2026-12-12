package docs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// rootDocFixture is an umbrella root: three documents, a licence, a schema file, a directory and a
// pinned repository named in .gitmodules.
func rootDocFixture(t *testing.T) string {
	t.Helper()
	return writeTree(t, map[string]string{
		".gitmodules":  "[submodule \"charly\"]\n\tpath = charly\n\turl = https://github.com/opencharly/charly.git\n",
		"LICENSE":      "licence\n",
		"DESIGN.cue":   "package design\n",
		"design/x.cue": "package design\n",
		"HIVE.md": strings.Join([]string{
			"# HIVE.md — the hives: which part of the work a session joins",
			"",
			"_All the sessions form *the* hive_, and the work is shared. A second sentence.",
			"",
			"See [the protocol](HOP.md#the-path), [the rulebook](./AGENTS.md), [the schema](DESIGN.cue),",
			"[the shapes](design/), [the licence](LICENSE), [the product](charly/README.md#vocabulary),",
			"[the org](https://example.org/x) and [below](#there).",
			"",
			"```md",
			"[an example link in a fence](nothing-here.md)",
			"```",
			"",
			"A <slug> is shown, `<slug>` in code and <kbd>Enter</kbd> markup are kept.",
			"",
		}, "\n"),
		"HOP.md":    "# HOP: The Hive Optimization Protocol\n\nThe protocol.\n",
		"AGENTS.md": "# AGENTS.md — the rulebook\n\nThe rules.\n",
		"K3S.md":    "# K3S.md\n\nThe host reference.\n",
	})
}

// TestGenerateRootDocumentsPublishesEveryRootDocument is the coverage witness: a `*.md` at the
// root is published by being there, with its title, description, header and rewritten links.
func TestGenerateRootDocumentsPublishesEveryRootDocument(t *testing.T) {
	root := rootDocFixture(t)
	docs, err := rootDocuments(root)
	if err != nil {
		t.Fatalf("rootDocuments: %v", err)
	}
	out := t.TempDir()
	n, err := generateRootDocuments(root, out, docs)
	if err != nil {
		t.Fatalf("generateRootDocuments: %v", err)
	}
	if n != 4 {
		t.Fatalf("published %d documents, want 4", n)
	}
	for _, f := range []string{"hive.md", "hop.md", "agents.md", "k3s.md"} {
		raw, err := os.ReadFile(filepath.Join(out, f))
		if err != nil {
			t.Fatalf("root document not published as %s: %v", f, err)
		}
		if !strings.Contains(string(raw), generatedHeader) {
			t.Errorf("%s carries no generated header", f)
		}
	}
	raw, _ := os.ReadFile(filepath.Join(out, "hive.md"))
	got := string(raw)
	for _, want := range []string{
		`title: "The hives: which part of the work a session joins"`,
		`description: "All the sessions form the hive, and the work is shared."`,
		"[the protocol](/hop/#the-path)",
		"[the rulebook](/agents/)",
		"[the schema](https://github.com/opencharly/opencharly/blob/main/DESIGN.cue)",
		"[the shapes](https://github.com/opencharly/opencharly/tree/main/design/)",
		"[the licence](https://github.com/opencharly/opencharly/blob/main/LICENSE)",
		"[the product](https://github.com/opencharly/charly/blob/main/README.md#vocabulary)",
		"[the org](https://example.org/x) and [below](#there)",
		"[an example link in a fence](nothing-here.md)",
		"A &lt;slug&gt; is shown, `<slug>` in code and <kbd>Enter</kbd> markup are kept.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("hive.md lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "# HIVE.md") {
		t.Errorf("the source H1 should be dropped:\n%s", got)
	}
	k3s, _ := os.ReadFile(filepath.Join(out, "k3s.md"))
	if !strings.Contains(string(k3s), `title: "K3S"`) {
		t.Errorf("a file-name-only H1 should title the page by its stem:\n%s", k3s)
	}
}

// TestGenerateRootDocumentsRefusesADeadLink keeps a link to nothing from becoming a dead link on
// the site: the run fails naming the document and the link.
func TestGenerateRootDocumentsRefusesADeadLink(t *testing.T) {
	root := writeTree(t, map[string]string{"A.md": "# A\n\nSee [gone](GONE.md).\n"})
	docs, err := rootDocuments(root)
	if err != nil {
		t.Fatalf("rootDocuments: %v", err)
	}
	_, err = generateRootDocuments(root, t.TempDir(), docs)
	if err == nil || !strings.Contains(err.Error(), "A.md") || !strings.Contains(err.Error(), "GONE.md") {
		t.Fatalf("want an error naming A.md and GONE.md, got: %v", err)
	}
}

func TestRootDocumentsRefusesReservedSlugAndEmptyDir(t *testing.T) {
	if _, err := rootDocuments(t.TempDir()); err == nil {
		t.Error("an empty directory should be an error")
	}
	if _, err := rootDocuments(writeTree(t, map[string]string{"INDEX.md": "# I\n"})); err == nil {
		t.Error("INDEX.md would collide with the landing page and should be refused")
	}
}
