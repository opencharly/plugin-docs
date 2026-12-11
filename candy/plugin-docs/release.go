package docs

import (
	"strings"

	"github.com/opencharly/sdk/candywalk"
)

// splitRemoteNamespace splits a fetched entity's namespace — the closure walk's
// `<repo path>:<release>` key — into the repository path and the release. A local namespace
// (the superproject's "", or a box/<distro> submodule's name) has no release.
func splitRemoteNamespace(ns string) (repo, release string) {
	i := strings.LastIndex(ns, ":")
	if i < 0 || !strings.Contains(ns[:i], "/") {
		return ns, ""
	}
	return ns[:i], ns[i+1:]
}

// calverKey orders releases: a CalVer tag (v2026.DDD.CCCC) as it is, a Go module tag
// (v0.YYYYDDD.C) mapped onto the CalVer tag it was published as. Fixed-width CalVer tags
// order lexically; a release that is neither form orders before every CalVer tag.
func calverKey(release string) string {
	if strings.HasPrefix(release, "v0.") {
		if mapped, err := compiledPluginRef(release); err == nil {
			return mapped
		}
		return ""
	}
	return release
}

// selectOneRelease keeps one release of every fetched repository, so the site publishes each
// entity once, at a path that does not move with the release. The release the catalog
// resolved for a repository it fetched directly wins — a compiled plugin's go.mod pin, or a
// documented repository's newest release; a repository met only through the closure keeps
// the newest release the closure referenced. Local entities pass through unchanged.
func selectOneRelease(in []candywalk.Entity, resolved map[string]string) []candywalk.Entity {
	chosen := make(map[string]string)
	for repo, release := range resolved {
		chosen[repo] = release
	}
	for _, e := range in {
		repo, release := splitRemoteNamespace(e.Namespace)
		if release == "" {
			continue
		}
		if _, pinned := resolved[repo]; pinned {
			continue
		}
		if cur, ok := chosen[repo]; !ok || calverKey(release) > calverKey(cur) {
			chosen[repo] = release
		}
	}
	out := make([]candywalk.Entity, 0, len(in))
	for _, e := range in {
		repo, release := splitRemoteNamespace(e.Namespace)
		if release != "" && chosen[repo] != release {
			continue
		}
		out = append(out, e)
	}
	return out
}
