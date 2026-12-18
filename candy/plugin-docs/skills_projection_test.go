package docs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCollectCandySkills_ProjectsCandySkill is the witness for the candy-skill projection
// (collectCandySkills + the generate() append): a candy's `skill:` node — its name the node's own
// name, its family and routing typed, its body and references the repository file
// `.agents/skills/<name>/SKILL.md` DESIGN derives from that name — must project into the skill set
// from the walk. FAILS without the projection: a generator that reads skills ONLY from the
// marketplace corpus misses a candy's skill, whose reference then dangles. The fetched-repository
// half of the walk is TestCollectEntitiesRemote_ResolvesMovedCandy's.
func TestCollectCandySkills_ProjectsCandySkill(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "candy", "ripgrep"), 0o755); err != nil {
		t.Fatal(err)
	}
	const doc = "ripgrep:\n" +
		"    candy:\n" +
		"        version: 2026.200.1000\n" +
		"        description: Fast recursive text search.\n" +
		"ripgrep-skill:\n" +
		"    skill:\n" +
		"        family: tools\n" +
		"        owner: ripgrep\n" +
		"        description: Fast recursive text search (rg).\n"
	if err := os.WriteFile(filepath.Join(root, "candy", "ripgrep", "charly.yml"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	writeSkillFile(t, root, "ripgrep-skill", "Use rg for recursive search.", true)

	ents, err := walkRemote([]repoRoot{{Namespace: "", Dir: root}})
	if err != nil {
		t.Fatalf("walkRemote: %v", err)
	}
	skills, err := collectCandySkills(ents, retiredSet{}, root)
	if err != nil {
		t.Fatalf("collectCandySkills: %v", err)
	}
	var found bool
	for _, s := range skills {
		if s.Name != "ripgrep-skill" {
			continue
		}
		found = true
		if s.PluginDir != "tools" {
			t.Fatalf("ripgrep-skill family = %q, want tools", s.PluginDir)
		}
		if strings.TrimSpace(s.Body) != "Use rg for recursive search." {
			t.Fatalf("ripgrep-skill body = %q, want the file's body", s.Body)
		}
		if len(s.References) != 1 || s.References[0].Stem != "detail" {
			t.Fatalf("ripgrep-skill references = %+v, want the file's reference `detail`", s.References)
		}
	}
	if !found {
		t.Fatalf("candy skill ripgrep-skill not projected from the walk; got %d skills", len(skills))
	}
}

// TestDedupeSkills_CorpusWinsAndWalkFillsGaps is the witness for the recipes-index dedupe.
// The corpus read and the candy walk project the SAME skill entities once the marketplace has
// been regenerated, and the walk visits a candy more than once; appending them unfiltered made
// recipes/index.md list one card 2-3 times. FAILS without dedupeSkills: the merged slice carries
// one entry per source occurrence instead of one per skillKey.
func TestDedupeSkills_CorpusWinsAndWalkFillsGaps(t *testing.T) {
	corpus := []skill{
		{PluginDir: "tools", Name: "ripgrep", Body: "corpus-body"},
		{PluginDir: "tools", Name: "yay", Body: "corpus-yay"},
	}
	walked := []skill{
		{PluginDir: "tools", Name: "ripgrep", Body: "walked-body"},       // duplicate of corpus
		{PluginDir: "tools", Name: "ripgrep", Body: "walked-body-again"}, // duplicate of the duplicate
		{PluginDir: "tools", Name: "goplaces", Body: "walked-only"},      // gap the walk fills
	}
	got := dedupeSkills(corpus, walked)

	// One entry per skillKey.
	seen := map[string]int{}
	for _, s := range got {
		seen[skillKey(s)]++
	}
	for k, n := range seen {
		if n != 1 {
			t.Errorf("skillKey %q appears %d times, want 1", k, n)
		}
	}
	if len(got) != 3 {
		t.Fatalf("want 3 distinct skills (ripgrep, yay, goplaces), got %d", len(got))
	}
	// The corpus copy wins over the walked copy.
	for _, s := range got {
		if s.Name == "ripgrep" && s.Body != "corpus-body" {
			t.Errorf("corpus must win for a duplicate skill; got body %q", s.Body)
		}
	}
	// The walk's unique contribution survives.
	found := false
	for _, s := range got {
		if s.Name == "goplaces" {
			found = true
		}
	}
	if !found {
		t.Error("the walk's corpus-absent skill (goplaces) must survive the merge")
	}
}
