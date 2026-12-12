package docs

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"

	"github.com/opencharly/spec/refs"
)

// releaseLock is the one answer to "which release of this repository does the site document?".
//
// A regeneration is a function of its stated inputs: the charly checkout, the umbrella checkout, the
// marketplace corpus — and this lock, the repository→tag table the docs repository commits. Without
// it the generator would ask GitHub for each repository's newest tag when it runs, so the same
// inputs produce different pages on different days and the drift gate goes red whenever a plugin
// is released.
//
// The file holds one `<repository path><TAB><tag>` row per line (`#` starts a comment). A normal run
// reads it and never resolves a tag itself: a repository with no row is an error that names it.
// A refresh run resolves each repository it needs from GitHub, records the answer and rewrites the
// file with exactly the repositories this run needed; that is the one act that moves the pins, and
// it lands as a pull request that carries the pages it changes.
type releaseLock struct {
	path    string
	refresh bool
	live    func(repo string) (string, error)

	mu   sync.Mutex
	tags map[string]string
	used map[string]bool
}

// liveLatestTag asks the repository's remote for its newest CalVer tag.
func liveLatestTag(repo string) (string, error) {
	return refs.GitLatestTag(refs.RepoGitURL(repo))
}

// newReleaseLock reads the lock at path ("" for none) and prepares a run: refresh resolves through
// live and rewrites the file, otherwise every answer comes from the file.
func newReleaseLock(path string, refresh bool, live func(string) (string, error)) (*releaseLock, error) {
	l := &releaseLock{path: path, refresh: refresh, live: live, tags: map[string]string{}, used: map[string]bool{}}
	if path == "" || refresh {
		return l, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read the release lock: %w", err)
	}
	for i, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		repo, tag, ok := strings.Cut(line, "\t")
		repo, tag = strings.TrimSpace(repo), strings.TrimSpace(tag)
		if !ok || repo == "" || tag == "" {
			return nil, fmt.Errorf("%s:%d: want `<repository path><TAB><tag>`, got %q", path, i+1, line)
		}
		l.tags[repo] = tag
	}
	return l, nil
}

// latest is the release the site documents for repo.
func (l *releaseLock) latest(repo string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if tag, ok := l.tags[repo]; ok && (!l.refresh || l.used[repo]) {
		l.used[repo] = true
		return tag, nil
	}
	if !l.refresh {
		if l.path == "" {
			return "", fmt.Errorf("the site documents a release of %s, and no release lock was given: pass --releases <file>", repo)
		}
		return "", fmt.Errorf("no release of %s is pinned in %s: refresh the pins with --refresh-releases", repo, l.path)
	}
	tag, err := l.live(repo)
	if err != nil {
		return "", fmt.Errorf("resolve the newest release of %s: %w", repo, err)
	}
	l.tags[repo] = tag
	l.used[repo] = true
	return tag, nil
}

// save rewrites the lock with the repositories this run needed, in name order. A normal run has
// nothing to save.
func (l *releaseLock) save() error {
	if !l.refresh || l.path == "" {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	repos := make([]string, 0, len(l.used))
	for repo := range l.used {
		repos = append(repos, repo)
	}
	sort.Strings(repos)
	var b strings.Builder
	b.WriteString("# The release of each repository the site documents (see release_lock.go).\n")
	b.WriteString("# Rewritten by `charly docs generate --refresh-releases`; never edited by hand.\n")
	for _, repo := range repos {
		fmt.Fprintf(&b, "%s\t%s\n", repo, l.tags[repo])
	}
	if err := os.WriteFile(l.path, []byte(b.String()), 0o644); err != nil {
		return fmt.Errorf("write the release lock: %w", err)
	}
	return nil
}
