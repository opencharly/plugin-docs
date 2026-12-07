package docs

import (
	"fmt"
	"sort"
	"strings"

	"github.com/opencharly/sdk/candywalk"
	"github.com/opencharly/spec/refs"
)

// unifiedFileName is the one entity filename (the project rulebook's "one filename charly.yml").
const unifiedFileName = candywalk.UnifiedFileName

// entity is one DEFINED candy or box, read straight off disk.
//
// Definedness is the whole point. The resolver's own surfaces cannot be trusted for a catalog:
// `charly box list boxes` lists ENABLED boxes only, and it resolves through main's `import:`
// closure — which pulls arch, cachyos and fedora but NOT debian or ubuntu, so ten checked-out
// box definitions (every debian.* and ubuntu.*) are invisible to it, while ten more appear as
// transitive namespace aliases (cachyos.arch.X duplicating arch.X). A catalog built on that
// surface would silently omit the entire Debian and Ubuntu families. So this walks each repo as
// its own root and unions the results — the defined set, never the default-active one.
type entity struct {
	Name       string // entity name as authored (the top-level charly.yml key)
	Namespace  string // "" for the superproject, else the box/<distro> submodule name
	Dir        string // directory holding this entity's charly.yml, relative to the repo root
	SourceRoot string // absolute repo root ("" = the local project root; else a fetched remote repo dir)
	IsBox      bool   // a candy: node carrying base:/from: is an IMAGE; otherwise a layer
	Candy      *candyView
	Box        *boxView
}

// sanitizeSegment renders one path segment ASTRO-SAFE: keep lowercase ASCII letters and
// digits, replace every other byte (a dot, a colon, an uppercase letter, …) with `-`.
//
// Astro strips `.` and `:` when deriving a route slug from a file name, so a segment built from
// an entity identity — the github.com repo path of a fetched remote candy, a CalVer tag, a
// namespaced name — would be served only at a mangled URL
// (`githubcom/…/plugin-checkv20262422127/`) while every generated link that points at the
// natural name 404s: 851 published URLs, measured on the live site. Making the sanitizer the
// ONE transform behind every emitted page path AND every link target means the file name, the
// served route and the link target are the same string by construction.
//
// The function is by design not idempotent-safe in the sense of a hash: a segment that already
// contains only lowercase alphanumerics is returned byte-for-byte unchanged, so the safe
// namespaces (arch, cachyos, fedora, plugin-check, …) are untouched. A hyphen is itself
// replaced with a hyphen, which is the identity, so every already-safe segment survives.
func sanitizeSegment(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			b.WriteByte(c)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}

// PathSegment is the entity's stable page path — namespaced by DIRECTORY so a submodule box
// cannot collide with a superproject candy of the same name.
//
// The separator is a slash rather than a dot because Astro strips dots when deriving a route
// slug: a `fedora.check-pod.md` file would be served at `/fedoracheck-pod/`, which is both ugly
// and a collision waiting to happen. A directory keeps `fedora/check-pod` intact.
//
// Both parts pass through sanitizeSegment, so the returned segment is what the file system
// sees AND what every link points at — a raw identity (a repo path, a CalVer tag) can never
// leak a dot or a colon into a page's directory or file name. The unsanitized identity stays
// available for display and sorting (Namespace/Name/Slug are untouched).
// PathSegment is the entity's page path below its tree. A fetched entity's namespace is its
// repository without the release, so the path stays the same across releases.
func (e entity) PathSegment() string {
	if e.Namespace == "" {
		return sanitizeSegment(e.Name)
	}
	repo, _ := splitRemoteNamespace(e.Namespace)
	return sanitizeSegment(repo) + "/" + sanitizeSegment(e.Name)
}

// Slug is the entity's display name, namespace-qualified.
func (e entity) Slug() string {
	if e.Namespace == "" {
		return e.Name
	}
	return e.Namespace + "." + e.Name
}

// Description returns the entity's authored prose (ADE mandates a non-empty one).
func (e entity) Description() string {
	if e.IsBox && e.Box != nil {
		return e.Box.Description
	}
	if e.Candy != nil {
		return e.Candy.Description
	}
	return ""
}

// Version returns the entity's authored CalVer identity.
func (e entity) Version() string {
	if e.IsBox && e.Box != nil {
		return string(e.Box.Version)
	}
	if e.Candy != nil {
		return string(e.Candy.Version)
	}
	return ""
}

// repoRoot is one project tree to walk: the superproject, or a box/<distro> submodule.
type repoRoot struct {
	Namespace string // "" for the superproject
	Dir       string // absolute path
}

// repoRoots enumerates the superproject plus every box/<distro> submodule that is actually
// checked out (delegates the walk to the shared sdk/candywalk kit — C4, the ONE discovery
// abstraction the docs + marketplace generators share).
func repoRoots(root string) ([]repoRoot, error) {
	cr, err := candywalk.RepoRoots(root)
	if err != nil {
		return nil, err
	}
	out := make([]repoRoot, 0, len(cr))
	for _, r := range cr {
		out = append(out, repoRoot{Namespace: r.Namespace, Dir: r.Dir})
	}
	return out, nil
}

// collectEntities reads every DEFINED candy and box across every repo root, via the shared
// sdk/candywalk kit, and projects the `candy:` kind nodes onto this generator's entity/candyView/
// boxView (routing base:/from: exactly as the loader does).
//
// REMOTE-REF-AWARE (the candy de-submodule cutover Phase 3): the walk is CollectEntitiesRemote,
// so every @github.com/opencharly/... ref in the walked files' require:/candy: lists is resolved
// through spec/refs.DownloadRepo (the standalone fetch the out-of-process generator can reach —
// same cache the runtime uses) and the fetched repo's own candies are unioned in, transitively.
// After Phase 4 deletes the in-repo candy/ dirs this is what keeps every moved candy's page
// emitting. Entity.SourceRoot carries the fetched repo dir so schema reads (collectPlugins)
// resolve against the fetched tree.

// walkRemote is the ONE remote-aware candywalk walk (CollectEntitiesRemote with the standalone
// fetch) shared by the candy projection (collectEntities) and the candy-skill projection
// (collectCandySkills) — C4, no duplicate walk.
func walkRemote(roots []repoRoot) ([]candywalk.Entity, error) {
	cr := make([]candywalk.Root, 0, len(roots))
	for _, r := range roots {
		cr = append(cr, candywalk.Root{Namespace: r.Namespace, Dir: r.Dir})
	}
	return candywalk.CollectEntitiesRemote(cr, refs.DownloadRepo)
}

func collectEntities(roots []repoRoot) ([]entity, error) {
	ents, err := walkRemote(roots)
	if err != nil {
		return nil, err
	}
	return collectEntitiesFrom(ents)
}

// collectEntitiesFrom projects an ALREADY-walked entity set onto this generator's entity/
// candyView/boxView — the single-walk shape: generate() walks ONCE (walkRemote) and feeds
// both the candy projection (here) and the candy-skill projection (collectCandySkills) from
// the same slice, never re-walking.
func collectEntitiesFrom(ents []candywalk.Entity) ([]entity, error) {
	var out []entity
	for _, e := range ents {
		if e.Kind != "candy" {
			continue // this generator documents the `candy:` kind only
		}
		// Route on base:/from: exactly as the loader does.
		var router struct {
			Base string `yaml:"base"`
			From string `yaml:"from"`
		}
		if err := e.Value.Decode(&router); err != nil {
			continue
		}
		ent := entity{Name: e.Name, Namespace: e.Namespace, Dir: e.Dir, SourceRoot: e.SourceRoot}
		if router.Base != "" || router.From != "" {
			var b boxView
			if err := e.Value.Decode(&b); err != nil {
				return nil, fmt.Errorf("decode box %q in %s: %w", e.Name, e.Dir, err)
			}
			ent.IsBox, ent.Box = true, &b
		} else {
			var c candyView
			if err := e.Value.Decode(&c); err != nil {
				return nil, fmt.Errorf("decode candy %q in %s: %w", e.Name, e.Dir, err)
			}
			ent.Candy = &c
		}
		out = append(out, ent)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug() < out[j].Slug() })
	return out, nil
}
