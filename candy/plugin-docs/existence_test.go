package docs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseNamespace(t *testing.T) {
	cases := []struct {
		ns   string
		repo string
		tag  string
		ok   bool
	}{
		{"github.com/opencharly/distro-cachyos:v2026.330.1852", "github.com/opencharly/distro-cachyos", "v2026.330.1852", true},
		{"", "", "", false},
		{"cachyos", "", "", false},
		{"box/cachyos", "", "", false},
		{"github.com/opencharly/layer-x", "", "", false},
	}
	for _, c := range cases {
		repo, tag, ok := parseNamespace(c.ns)
		if repo != c.repo || tag != c.tag || ok != c.ok {
			t.Errorf("parseNamespace(%q) = (%q, %q, %v), want (%q, %q, %v)", c.ns, repo, tag, ok, c.repo, c.tag, c.ok)
		}
	}
}

// TestEntityStillDefinedGoneAtNewestTag is the FAILS-WITHOUT-THE-CHANGE arm: a versioned entity
// whose manifest is absent at its repo's newest tag (a box the repo deleted) is not kept, while
// one still defined there is; the newest-tag lookup and the download are each done once.
func TestEntityStillDefinedGoneAtNewestTag(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "box", "present"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "box", "present", "charly.yml"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	tagCalls, downloads := 0, 0
	x := &entityExistence{
		latestTag: func(repo string) (string, error) { tagCalls++; return "v2", nil },
		download:  func(repo, tag string) (string, error) { downloads++; return root, nil },
		newest:    map[string]string{},
		roots:     map[string]string{},
		exists:    map[string]bool{},
	}
	const repo = "github.com/opencharly/distro-cachyos"

	present := entity{Namespace: repo + ":v1", Dir: "box/present"}
	keep, reason, err := entityStillDefined(present, retiredSet{repos: map[string]bool{}}, x)
	if err != nil || !keep {
		t.Fatalf("a box still defined at the newest tag must be kept, got keep=%v reason=%q err=%v", keep, reason, err)
	}

	gone := entity{Namespace: repo + ":v1", Dir: "box/jupyter-ml-cdi"}
	keep, reason, err = entityStillDefined(gone, retiredSet{repos: map[string]bool{}}, x)
	if err != nil {
		t.Fatal(err)
	}
	if keep {
		t.Fatalf("a box absent at the newest tag must be skipped, got %q", reason)
	}
	if reason == "" {
		t.Error("a skipped entity must carry a reason")
	}

	if tagCalls != 1 {
		t.Errorf("newest-tag lookups = %d, want 1 (cached per repo)", tagCalls)
	}
	if downloads != 1 {
		t.Errorf("downloads = %d, want 1 (the fetched root is cached per repo+tag)", downloads)
	}
}

// TestEntityStillDefinedRetiredRepo: a retired repo contributes no entity page, even when its
// own newest tag still defines it (the repo is not deleted — only its corpus presence is).
func TestEntityStillDefinedRetiredRepo(t *testing.T) {
	x := &entityExistence{newest: map[string]string{}, roots: map[string]string{}, exists: map[string]bool{}}
	retired := retiredSet{repos: map[string]bool{"github.com/opencharly/layer-unsloth": true}}
	e := entity{Namespace: "github.com/opencharly/layer-unsloth:v2026.272.0419", Dir: "candy/unsloth"}
	keep, _, err := entityStillDefined(e, retired, x)
	if err != nil {
		t.Fatal(err)
	}
	if keep {
		t.Fatal("a retired repo must not contribute an entity page")
	}
}

// TestEntityExistencePerRepoWithSharedTagString is the arm the #33 review demanded: two repos
// whose newest tags are the SAME CalVer string and whose entities share a Dir, with divergent
// presence. The cache must not leak one repo's answer into the other's.
func TestEntityExistencePerRepoWithSharedTagString(t *testing.T) {
	presentRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(presentRoot, "box", "shared-name"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(presentRoot, "box", "shared-name", "charly.yml"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	goneRoot := t.TempDir()

	x := &entityExistence{
		latestTag: func(repo string) (string, error) { return "v2026.335.1200", nil },
		download: func(repo, tag string) (string, error) {
			if repo == "github.com/opencharly/distro-cachyos" {
				return presentRoot, nil
			}
			return goneRoot, nil
		},
		newest: map[string]string{}, roots: map[string]string{}, exists: map[string]bool{},
	}
	const dir = "box/shared-name"
	keepA, _, err := entityStillDefined(entity{Namespace: "github.com/opencharly/distro-cachyos:v2026.331.0903", Dir: dir}, retiredSet{repos: map[string]bool{}}, x)
	if err != nil || !keepA {
		t.Fatalf("repo A defines %s at its newest tag and must be kept: keep=%v err=%v", dir, keepA, err)
	}
	keepB, reason, err := entityStillDefined(entity{Namespace: "github.com/opencharly/pod-moved:v2026.331.0903", Dir: dir}, retiredSet{repos: map[string]bool{}}, x)
	if err != nil {
		t.Fatal(err)
	}
	if keepB {
		t.Fatalf("repo B does not define %s at its newest tag (%s) but the cache kept it — the answer leaked across repos", dir, reason)
	}
}
