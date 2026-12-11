package docs

import (
	"os"
	"path/filepath"
	"testing"
)

// A generated page keeps no link into a projection the site does not emit; a link into an
// emitted one stays, and a hand-written page is not rewritten.
func TestUnlinkUnemitted(t *testing.T) {
	out := t.TempDir()
	links := "see the [candy reference](/reference/candy/r/x/) and [x](/reference/plugin/r/x/)\n"
	for name, body := range map[string]string{"generated.md": generatedHeader + "\n" + links, "hand.md": links} {
		if err := os.WriteFile(filepath.Join(out, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := unlinkUnemitted(out, func(p string) bool { return p == "plugin" }); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"generated.md": generatedHeader + "\nsee the candy reference and [x](/reference/plugin/r/x/)\n",
		"hand.md":      links,
	} {
		got, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s: got %q want %q", name, got, want)
		}
	}
}
