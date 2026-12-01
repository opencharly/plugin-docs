package docs

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/opencharly/spec/refs"
)

// existence.go — the CATALOG-side retirement policy: an entity page is emitted only when the
// entity is still DEFINED at its repo's NEWEST tag.
//
// THE DEFECT THIS CLOSES (opencharly/opencharly#1364). The generator documents the DEFINED
// pinned closure, so a historical tag keeps defining an entity its repo has since deleted:
// box/jupyter-ml-cdi and box/unsloth-studio-cdi survived in distro-cachyos:v2026.330.1852
// (reached transitively through old pod pins) after the deletion release v2026.332.1008, and
// every regeneration kept publishing their pages. `retired.cue` (retired.go) covers whole
// REPOS; this policy covers a SINGLE ENTITY a live repo deleted, with no schema change.
//
// The rule is one sentence: a page for a versioned entity is emitted only when that entity's
// manifest exists at the newest tag of the repo the entity came from. A namespace-less entity
// (the superproject, an in-repo box) always passes; so does an entity whose pinned tag IS the
// newest tag. A resolution failure is FATAL rather than a silent skip: hiding a page because a
// lookup failed is the stale-page defect wearing the opposite mask.

// parseNamespace splits "github.com/org/repo:tag" into repo and tag. ok is false for a
// namespace that carries no remote coordinate (the superproject or an in-repo box name).
func parseNamespace(ns string) (repo, tag string, ok bool) {
	i := strings.LastIndex(ns, ":")
	if i < 0 {
		return "", "", false
	}
	repo, tag = ns[:i], ns[i+1:]
	if !strings.HasPrefix(repo, "github.com/") || tag == "" {
		return "", "", false
	}
	return repo, tag, true
}

// entityExistence answers "is this entity's manifest still defined at the repo's newest tag?"
// with one newest-tag lookup per repo and one download per (repo, newest tag).
type entityExistence struct {
	latestTag func(repo string) (string, error)
	download  func(repo, tag string) (string, error)
	newest    map[string]string // repo -> newest tag
	roots     map[string]string // repo + "\x00" + tag -> fetched repo root
	exists    map[string]bool   // newest tag + "\x00" + dir -> manifest defined
}

func newEntityExistence() *entityExistence {
	return &entityExistence{
		latestTag: func(repo string) (string, error) {
			return refs.GitLatestTag(refs.RepoGitURL(repo))
		},
		download: refs.DownloadRepo,
		newest:   map[string]string{},
		roots:    map[string]string{},
		exists:   map[string]bool{},
	}
}

// existsAtNewest reports whether dir/charly.yml exists at the repo's newest tag.
func (x *entityExistence) existsAtNewest(repo, dir string) (bool, error) {
	if dir == "" {
		return true, nil
	}
	newest, ok := x.newest[repo]
	if !ok {
		var err error
		newest, err = x.latestTag(repo)
		if err != nil {
			return false, err
		}
		x.newest[repo] = newest
	}
	// The key carries the REPO: two repos can share a newest-tag string (a batched CalVer
	// release stamps several repos at once) and an entity Dir (a box that moved from a distro
	// repo to its own pod repo), and their presence diverges — the cached answer must not leak
	// from one to the other (opencharly/plugin-docs#33 review).
	key := repo + "\x00" + newest + "\x00" + dir
	if v, ok := x.exists[key]; ok {
		return v, nil
	}
	rootKey := repo + "\x00" + newest
	root, ok := x.roots[rootKey]
	if !ok {
		var err error
		root, err = x.download(repo, newest)
		if err != nil {
			return false, err
		}
		x.roots[rootKey] = root
	}
	_, statErr := os.Stat(filepath.Join(root, dir, "charly.yml"))
	v := statErr == nil
	x.exists[key] = v
	return v, nil
}

// entityStillDefined applies the two catalog retirements: a retired repo is never documented,
// and a versioned entity its repo no longer defines at the newest tag is not documented either.
// The returned reason is used only by tests and log lines.
func entityStillDefined(e entity, retired retiredSet, x *entityExistence) (bool, string, error) {
	if repo, _, ok := parseNamespace(e.Namespace); ok {
		if retired.repos[repo] {
			return false, "retired repo " + repo, nil
		}
		defined, err := x.existsAtNewest(repo, e.Dir)
		if err != nil {
			return false, "", err
		}
		if !defined {
			return false, "not defined at the newest tag of " + repo, nil
		}
	}
	return true, "", nil
}
