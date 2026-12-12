package docs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func lockFile(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "releases.tsv")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func neverLive(t *testing.T) func(string) (string, error) {
	return func(repo string) (string, error) {
		t.Errorf("a normal run asked the network for %s", repo)
		return "", nil
	}
}

// TestReleaseLockAnswersFromTheFile: a normal run documents the pinned release and resolves
// nothing live, so the output cannot depend on the day the run happens.
func TestReleaseLockAnswersFromTheFile(t *testing.T) {
	p := lockFile(t, "# a comment\n\ngithub.com/opencharly/plugin-a\tv2026.100.0001\n")
	l, err := newReleaseLock(p, false, neverLive(t))
	if err != nil {
		t.Fatal(err)
	}
	got, err := l.latest("github.com/opencharly/plugin-a")
	if err != nil || got != "v2026.100.0001" {
		t.Fatalf("latest = %q, %v; want the pinned v2026.100.0001", got, err)
	}
}

// TestReleaseLockRefusesAnUnpinnedRepository names the repository and the remedy.
func TestReleaseLockRefusesAnUnpinnedRepository(t *testing.T) {
	l, err := newReleaseLock(lockFile(t, ""), false, neverLive(t))
	if err != nil {
		t.Fatal(err)
	}
	_, err = l.latest("github.com/opencharly/plugin-b")
	if err == nil || !strings.Contains(err.Error(), "plugin-b") || !strings.Contains(err.Error(), "--refresh-releases") {
		t.Fatalf("want an error naming plugin-b and --refresh-releases, got: %v", err)
	}
	none, _ := newReleaseLock("", false, neverLive(t))
	if _, err := none.latest("github.com/opencharly/plugin-b"); err == nil || !strings.Contains(err.Error(), "--releases") {
		t.Fatalf("with no lock the error should ask for --releases, got: %v", err)
	}
}

// TestReleaseLockRefreshRewritesExactlyTheRepositoriesUsed: a refresh resolves live once per
// repository, ignores the old rows, and writes only what the run needed, in name order.
func TestReleaseLockRefreshRewritesExactlyTheRepositoriesUsed(t *testing.T) {
	p := lockFile(t, "github.com/opencharly/stale\tv2026.001.0001\ngithub.com/opencharly/plugin-a\tv2026.100.0001\n")
	calls := map[string]int{}
	live := func(repo string) (string, error) {
		calls[repo]++
		return "v2026.200.0002", nil
	}
	l, err := newReleaseLock(p, true, live)
	if err != nil {
		t.Fatal(err)
	}
	for _, repo := range []string{"github.com/opencharly/plugin-b", "github.com/opencharly/plugin-a", "github.com/opencharly/plugin-a"} {
		if got, err := l.latest(repo); err != nil || got != "v2026.200.0002" {
			t.Fatalf("latest(%s) = %q, %v", repo, got, err)
		}
	}
	if calls["github.com/opencharly/plugin-a"] != 1 {
		t.Errorf("plugin-a resolved %d times, want once", calls["github.com/opencharly/plugin-a"])
	}
	if err := l.save(); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(p)
	got := string(raw)
	if strings.Contains(got, "stale") {
		t.Errorf("a repository the run did not need survived the refresh:\n%s", got)
	}
	a, b := strings.Index(got, "plugin-a"), strings.Index(got, "plugin-b")
	if a < 0 || b < 0 || a > b || !strings.Contains(got, "plugin-a\tv2026.200.0002\n") {
		t.Errorf("rows missing or out of order:\n%s", got)
	}
}

func TestReleaseLockRefusesAMalformedRow(t *testing.T) {
	if _, err := newReleaseLock(lockFile(t, "github.com/opencharly/plugin-a v2026.1\n"), false, nil); err == nil {
		t.Fatal("a row without a tab should be refused")
	}
}
