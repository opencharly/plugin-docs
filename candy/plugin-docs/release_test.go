package docs

// release_test.go — one release of every fetched repository, so the site publishes each entity
// once: the release the catalog resolved for a repository it fetched directly wins, and a
// repository met only through the closure keeps the newest release it referenced.

import (
	"sort"
	"strings"
	"testing"

	"github.com/opencharly/sdk/candywalk"
)

func TestSelectOneRelease(t *testing.T) {
	in := []candywalk.Entity{
		{Name: "local-keeper", Namespace: ""},
		{Name: "web", Namespace: "fedora"},
		// plugin-a: compiled, resolved at its go.mod pin; the closure also met an older and a newer release.
		{Name: "plugin-a", Namespace: "github.com/opencharly/plugin-a:v2026.200.0001"},
		{Name: "plugin-a", Namespace: "github.com/opencharly/plugin-a:v2026.250.0005"},
		{Name: "plugin-a", Namespace: "github.com/opencharly/plugin-a:v2026.300.0001"},
		// layer-x: met only through the closure, at a CalVer and a newer Go-tag release.
		{Name: "x", Namespace: "github.com/opencharly/layer-x:v2026.100.0001"},
		{Name: "x", Namespace: "github.com/opencharly/layer-x:v0.2026120.7"},
	}
	resolved := map[string]string{"github.com/opencharly/plugin-a": "v2026.250.0005"}
	var got []string
	for _, e := range selectOneRelease(in, resolved) {
		got = append(got, e.Name+"@"+e.Namespace)
	}
	sort.Strings(got)
	want := []string{
		"local-keeper@",
		"plugin-a@github.com/opencharly/plugin-a:v2026.250.0005",
		"web@fedora",
		"x@github.com/opencharly/layer-x:v0.2026120.7",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("selectOneRelease =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestSplitRemoteNamespace(t *testing.T) {
	for _, tc := range []struct{ ns, repo, release string }{
		{"github.com/opencharly/plugin-a:v2026.250.0005", "github.com/opencharly/plugin-a", "v2026.250.0005"},
		{"fedora", "fedora", ""},
		{"", "", ""},
	} {
		repo, release := splitRemoteNamespace(tc.ns)
		if repo != tc.repo || release != tc.release {
			t.Errorf("splitRemoteNamespace(%q) = (%q, %q), want (%q, %q)", tc.ns, repo, release, tc.repo, tc.release)
		}
	}
}
