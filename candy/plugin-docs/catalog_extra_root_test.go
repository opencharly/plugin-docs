package docs

import (
	"os"
	"path/filepath"
	"testing"
)

// TestAssembleCatalogReadsAnExtraRepositoryRootDocument proves an extra_repo is documented
// whatever its layout: a pod keeps its entities in its root charly.yml (no candy/ or box/
// directory), and the catalog still holds them. A release repository of the same layout
// stays out, since only extra_repo names a repository documented as a whole.
func TestAssembleCatalogReadsAnExtraRepositoryRootDocument(t *testing.T) {
	base := t.TempDir()
	fake := &fakeRepoResolver{repos: map[string]string{}}
	pod := filepath.Join(base, "pod-x")
	rel := filepath.Join(base, "pod-y")
	for _, d := range []string{pod, rel} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeRoot(t, pod,
		"pod-session:"+"\n"+"    candy:"+"\n"+"        version: 2026.300.1000"+"\n"+"        description: A pod's own candy."+"\n"+
			"version: 2026.300.1000"+"\n", "", "", "none")
	writeRoot(t, rel,
		"other-session:"+"\n"+"    candy:"+"\n"+"        version: 2026.300.1000"+"\n"+"        description: A release repository's root candy."+"\n", "", "", "none")
	fake.repos["github.com/opencharly/pod-x"] = pod
	fake.repos["github.com/opencharly/pod-y"] = rel
	fake.latest = map[string]string{
		"github.com/opencharly/pod-x": "v2026.300.1000",
		"github.com/opencharly/pod-y": "v2026.300.1000",
	}

	root := filepath.Join(base, "root")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	writeRoot(t, root,
		"site:"+"\n"+
			"    doc:"+"\n"+
			"        description: The fixture site."+"\n"+
			"        release_repo: [opencharly/pod-y]"+"\n"+
			"        extra_repo: [opencharly/pod-x]"+"\n",
		"", "module github.com/opencharly/fixture"+"\n", "none")
	cfg, err := readDocConfig(root)
	if err != nil {
		t.Fatalf("readDocConfig: %v", err)
	}
	raw, _, err := assembleCatalog(root, cfg, repoResolver{download: fake.download, latestTag: fake.latestTag})
	if err != nil {
		t.Fatalf("assembleCatalog: %v", err)
	}
	var gotPod, gotRelease bool
	for _, e := range raw {
		switch e.Name {
		case "pod-session":
			gotPod = e.Kind == "candy" && e.SourceRoot == pod
		case "other-session":
			gotRelease = true
		}
	}
	if !gotPod {
		t.Error("the extra repository's root-document candy is missing from the catalog")
	}
	if gotRelease {
		t.Error("a release repository's root document was read; only extra_repo is documented as a whole")
	}
}
