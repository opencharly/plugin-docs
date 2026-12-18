package docs

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/opencharly/sdk/candywalk"
	"github.com/opencharly/spec/refs"
	"github.com/opencharly/spec/spec"
	"go.yaml.in/yaml/v4"
)

// docKind is the kind discriminator of a repository's documentation-site node: DESIGN's `doc`
// kind, the #Doc contract (spec's schema/doc.cue), discovered by the same name-first walk as the
// skill:, hook: and marketplace: entities.
const docKind = "doc"

// The paths, below the generation root (a charly checkout), of what the site derives from the
// product rather than from the doc node: the compiled-in plugin list, the go.mod that pins it, and
// the corpus of every out-of-process plugin the product resolves by word. A missing file is an
// empty set, so a root that is not a charly checkout (a test fixture, the plugin's own repo)
// documents only its own tree.
const (
	compiledPluginsPath = "charly/charly.yml"
	goModPath           = "charly/go.mod"
	productCorpusPath   = "charly/plugin_corpus.txt"
)

// docProjections is every reference projection #Doc lists, each with the site path its
// pages live under (the landing page is the site root, which no projection path holds);
// a doc node that names none emits all of them.
var docProjections = map[string]string{
	"recipe":   "/recipes/",
	"cli":      "/reference/cli/",
	"registry": "/reference/providers/",
	"candy":    "/reference/candy/",
	"box":      "/reference/box/",
	"plugin":   "/reference/plugin/",
	"landing":  "",
}

// siteConfig is the generation config: the doc node decoded into spec.Doc, with #Doc's
// defaults applied (spec types carry no CUE default), plus the product corpus.
type siteConfig struct {
	// releaseRepos / extraRepos are bare repository names in the opencharly organization: the
	// product's out-of-process plugin corpus and the node's release_repo, then the node's
	// extra_repo. Each resolves at its go.mod pin when the product's go.mod requires it, else at
	// its newest release.
	releaseRepos []string
	extraRepos   []string
	// projection is the set of reference projections to emit.
	projection map[string]bool
	// landing is the document, below the generation root, the landing page is projected from.
	landing string
	// handAuthored are the hand-written trees of the site, which the generator never writes.
	handAuthored []string
}

// emits reports whether the site emits the named projection.
func (c siteConfig) emits(projection string) bool { return c.projection[projection] }

// defaultSiteConfig is what a root without a doc node generates: every projection, the README
// landing, and no repositories beyond the product's own.
func defaultSiteConfig() siteConfig {
	all := make(map[string]bool, len(docProjections))
	for w := range docProjections {
		all[w] = true
	}
	return siteConfig{projection: all, landing: "README.md"}
}

// readProductCorpus returns the bare repository names of the product's out-of-process plugin
// corpus — charly's own index of every plugin it resolves by word, one github.com/opencharly/<repo>
// path per line. An absent file is an empty corpus.
func readProductCorpus(root string) ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(root, productCorpusPath))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, ok := strings.CutPrefix(line, "github.com/opencharly/")
		if !ok {
			return nil, fmt.Errorf("%s: entry %q is outside the opencharly organization", productCorpusPath, line)
		}
		out = append(out, name)
	}
	return out, nil
}

// orgRepoName returns the bare name of a #Repo in the opencharly organization on GitHub.
func orgRepoName(r string) (string, error) {
	name, ok := strings.CutPrefix(r, "opencharly/")
	if !ok || name == "" || strings.Contains(name, "/") {
		return "", fmt.Errorf("doc: repository %q is not an opencharly repository on GitHub", r)
	}
	return name, nil
}

// readDocConfig reads the doc node from <root>/charly.yml into spec.Doc and resolves it, with
// the product corpus, onto a siteConfig. The node is name-first (<name>: {doc: <body>}), as the
// shared walk discovers it: the name is irrelevant, the kind discriminator decides, and a
// repository has one documentation site, so a second doc node is an error.
func readDocConfig(root string) (siteConfig, error) {
	raw, err := os.ReadFile(filepath.Join(root, unifiedFileName))
	if err != nil {
		return siteConfig{}, fmt.Errorf("read %s: %w", filepath.Join(root, unifiedFileName), err)
	}
	var doc map[string]yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return siteConfig{}, fmt.Errorf("parse %s: %w", filepath.Join(root, unifiedFileName), err)
	}
	var d spec.Doc
	found := 0
	for _, node := range doc {
		if node.Kind != yaml.MappingNode {
			continue // a directive, not an entity
		}
		for i := 0; i+1 < len(node.Content); i += 2 {
			if node.Content[i].Value != docKind {
				continue
			}
			found++
			if err := node.Content[i+1].Decode(&d); err != nil {
				return siteConfig{}, fmt.Errorf("decode doc: node: %w", err)
			}
		}
	}
	if found > 1 {
		return siteConfig{}, fmt.Errorf("%s declares %d doc: nodes; a repository has one documentation site", filepath.Join(root, unifiedFileName), found)
	}
	cfg := defaultSiteConfig()
	corpus, err := readProductCorpus(root)
	if err != nil {
		return siteConfig{}, err
	}
	cfg.releaseRepos = append(cfg.releaseRepos, corpus...)
	for _, set := range []struct {
		in  []string
		out *[]string
	}{{d.ReleaseRepo, &cfg.releaseRepos}, {d.ExtraRepo, &cfg.extraRepos}} {
		for _, r := range set.in {
			name, err := orgRepoName(r)
			if err != nil {
				return siteConfig{}, err
			}
			*set.out = append(*set.out, name)
		}
	}
	if len(d.Projection) > 0 {
		cfg.projection = make(map[string]bool, len(d.Projection))
		for _, w := range d.Projection {
			cfg.projection[w] = true
		}
	}
	if d.Landing != "" {
		cfg.landing = string(d.Landing)
	}
	cfg.handAuthored = append(cfg.handAuthored, d.HandAuthored...)
	return cfg, nil
}

// compiledPluginRef maps a go.mod require version for a compiled plugin module - the Go-tag
// form v0.YYYYDDD.C (github.com/opencharly/<name>/candy/<name> pins) - onto the repo CALVER
// TAG, v2026.DDD.CCCC. The two formats differ in the major-version prefix and the counter
// width: Go canonicalizes the numeric counter to its minimal form (a release the repo tags
// v2026.254.0005 is pinned in go.mod as v0.2026254.5), while the repo tags publish it
// zero-padded to four digits. The padding is therefore RE-DERIVED here, never trusted from the
// input, so a padded and an unpadded pin of the same release converge on the same tag.
func compiledPluginRef(v string) (string, error) {
	rest, ok := strings.CutPrefix(v, "v0.")
	if !ok {
		return "", fmt.Errorf("version %q is not a v0.YYYYDDD.C Go tag", v)
	}
	cal, cstr, ok := strings.Cut(rest, ".")
	if !ok {
		return "", fmt.Errorf("version %q is not a v0.YYYYDDD.C Go tag", v)
	}
	if len(cal) != 7 {
		return "", fmt.Errorf("version %q: %q is not a 7-digit YYYYDDD CalVer day", v, cal)
	}
	year, doy := cal[:4], cal[4:]
	if _, err := strconv.Atoi(year); err != nil {
		return "", fmt.Errorf("version %q: %q is not a numeric year", v, year)
	}
	if _, err := strconv.Atoi(doy); err != nil {
		return "", fmt.Errorf("version %q: %q is not a numeric day-of-year", v, doy)
	}
	c, err := strconv.Atoi(cstr)
	if err != nil {
		return "", fmt.Errorf("version %q: %q is not a numeric counter", v, cstr)
	}
	if c < 0 || c > 9999 {
		return "", fmt.Errorf("version %q: counter %d out of the 4-digit 0-9999 range", v, c)
	}
	return fmt.Sprintf("v%s.%s.%04d", year, doy, c), nil
}

// readCompiledPluginNames reads ONLY the compiled_plugins: list from a charly.yml that
// declares the compiled-in corpus (the same one-field decode pluginsgen uses - one canonical
// read of the list, C4).
//
// An ABSENT manifest is the EMPTY compiled corpus: a minimal run root whose charly/charly.yml
// does not exist (the standalone plugin-docs repo, say - its root has no compiled-corpus
// manifest) must generate exactly like the pre-config generator, which ran with no compiled
// set there. An empty list then needs no go.mod pins, so the lazily-read go.mod is never
// required either. The discrimination is file PRESENCE: a manifest that is present but
// malformed stays a configuration error - a real root with a broken corpus declaration must
// not silently read as the empty set.
func readCompiledPluginNames(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read compiled corpus manifest %s: %w", path, err)
	}
	var doc struct {
		CompiledPlugins []string "yaml:\"compiled_plugins\""
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse compiled corpus manifest %s: %w", path, err)
	}
	var out []string
	for _, n := range doc.CompiledPlugins {
		if n = strings.TrimSpace(n); n != "" {
			out = append(out, n)
		}
	}
	return out, nil
}

// readGoModVersions reads every github.com/opencharly/... require: pin from a go.mod - the
// module-path -> version map the compiled corpus and the release-repo resolution share.
func readGoModVersions(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("read go.mod %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	versions := make(map[string]string)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		if strings.HasPrefix(fields[0], "github.com/opencharly/") {
			versions[fields[0]] = fields[1]
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("scan go.mod %s: %w", path, err)
	}
	return versions, nil
}

// requiredModuleVersion returns the require: pin for a bare repo name when the compiled
// corpus go.mod requires a module of it (the module paths live under the repo:
// github.com/opencharly/<repo>/candy/<repo>). Keys are scanned in sorted order so the match
// is deterministic when one repo carries several modules.
func requiredModuleVersion(versions map[string]string, repo string) (string, bool) {
	prefix := "github.com/opencharly/" + repo + "/"
	mods := make([]string, 0, len(versions))
	for mod := range versions {
		mods = append(mods, mod)
	}
	sort.Strings(mods)
	for _, mod := range mods {
		if strings.HasPrefix(mod, prefix) {
			return versions[mod], true
		}
	}
	return "", false
}

// repoResolver is the pair of fetch seams the catalog assembly needs: the DownloadRepo seam
// candywalk remote walk already uses, plus the newest-CalVer-tag resolution for repos the
// go.mod does not require. Both are injectable so the assembly runs on fixtures without
// network; generate() supplies refs.DownloadRepo + refs.GitLatestTag.
type repoResolver struct {
	download  func(repoPath, version string) (string, error)
	latestTag func(repoPath string) (string, error)
}

// defaultRepoResolver is the production seam pair: the SAME standalone fetch the runtime and
// the closure walk use (refs.DownloadRepo), plus the release of a repository the run documents,
// which comes from the release lock and never from the network on a normal run.
func defaultRepoResolver(rel *releaseLock) repoResolver {
	return repoResolver{download: refs.DownloadRepo, latestTag: rel.latest}
}

// assembleCatalog is the generator ONE catalog assembly (C4). It unions
//
//   - the discovered/@github local closure - CollectEntitiesRemote over the superproject plus
//     every box/<distro> submodule (the pre-existing remote-aware walk, kept as-is),
//   - the COMPILED corpus - the compiled_plugins list from <root>/<compiled.plugins.path>,
//     each name pinned by <root>/<go.mod path> (module github.com/opencharly/<name>/candy/<name>),
//     its v0.YYYYDDD.C pin mapped to the repo tag v2026.DDD.CCCC and the fetched repo
//     candy/<name> walked as a remote entity (SourceRoot = the fetched dir),
//   - the RELEASE and EXTRA repos from the docs: config - each resolved via the same
//     DownloadRepo seam, at the go.mod require pin when the compiled corpus go.mod requires
//     the repo, else its latest CalVer tag resolved at generation time; their candies are
//     walked the same way.
//
// The compiled membership map (name -> true) is returned alongside, so placement is computed
// from the SAME list the assembly feeds on - one source, never transcribed.
func assembleCatalog(root string, cfg siteConfig, r repoResolver) ([]candywalk.Entity, map[string]bool, error) {
	roots := make([]candywalk.Root, 0)
	local, err := repoRoots(root)
	if err != nil {
		return nil, nil, err
	}
	for _, lr := range local {
		roots = append(roots, candywalk.Root{Namespace: lr.Namespace, Dir: lr.Dir})
	}
	compiled := make(map[string]bool)

	// The go.mod is read lazily: only when a compiled name or a release repo actually needs a
	// pin. An ABSENT manifest readCompiledPluginNames resolves to the empty list, so a minimal
	// run root with neither manifest nor go.mod (the standalone plugin-docs repo) assembles the
	// EMPTY compiled set at the schema defaults - generation there is valid, never an error -
	// and an empty corpus with no release/extra repos never requires the go.mod to exist
	// either: the pre-config generator behavior is preserved.
	var versions map[string]string
	ensureVersions := func() error {
		if versions != nil {
			return nil
		}
		v, err := readGoModVersions(filepath.Join(root, goModPath))
		if err != nil {
			return err
		}
		versions = v
		return nil
	}

	// Fetched roots are deduped by repoPath:ref - the same identity key the closure walk uses
	// for its own fetches - so a repo fetched twice at the same ref is walked once.
	fetched := make(map[string]bool)
	resolved := make(map[string]string)
	appendFetchedRoot := func(repoPath, ref string) error {
		resolved[repoPath] = ref
		key := repoPath + ":" + ref
		if fetched[key] {
			return nil
		}
		fetched[key] = true
		dir, err := r.download(repoPath, ref)
		if err != nil {
			return fmt.Errorf("fetch %s@%s: %w", repoPath, ref, err)
		}
		roots = append(roots, candywalk.Root{Namespace: key, Dir: dir})
		return nil
	}

	{
		names, err := readCompiledPluginNames(filepath.Join(root, compiledPluginsPath))
		if err != nil {
			return nil, nil, err
		}
		for _, name := range names {
			compiled[name] = true
			mod := "github.com/opencharly/" + name + "/candy/" + name
			if err := ensureVersions(); err != nil {
				return nil, nil, err
			}
			ver, ok := versions[mod]
			if !ok {
				return nil, nil, fmt.Errorf("compiled plugin %q: no require pin for %s in %s (a compiled plugin must be pinned in the compiled corpus go.mod)", name, mod, goModPath)
			}
			ref, err := compiledPluginRef(ver)
			if err != nil {
				return nil, nil, fmt.Errorf("compiled plugin %q: %w", name, err)
			}
			if err := appendFetchedRoot("github.com/opencharly/"+name, ref); err != nil {
				return nil, nil, err
			}
		}
	}

	repos := append(append([]string(nil), cfg.releaseRepos...), cfg.extraRepos...)
	// The release loop consults the compiled-corpus go.mod for require pins - populate the
	// version map BEFORE it, so a go.mod-pinned release repo is honored even when the compiled
	// corpus is disabled (or its list empty): a nil map would silently fall every repo back to
	// its latest tag. The read stays lazy when no release repo is configured - an extra-only
	// list never touches the go.mod, and a config with neither compiled plugins nor
	// release/extra repos never requires it to exist.
	for _, repo := range cfg.releaseRepos {
		if strings.TrimSpace(repo) != "" {
			if err := ensureVersions(); err != nil {
				return nil, nil, err
			}
			break
		}
	}
	extra := make(map[string]bool, len(cfg.extraRepos))
	for _, repo := range cfg.extraRepos {
		extra[strings.TrimSpace(repo)] = true
	}
	var extraDocs []candywalk.Entity
	seenRepo := make(map[string]bool)
	for _, repo := range repos {
		repo = strings.TrimSpace(repo)
		if repo == "" || seenRepo[repo] {
			continue
		}
		seenRepo[repo] = true
		repoPath := "github.com/opencharly/" + repo

		ref := ""
		if ver, ok := requiredModuleVersion(versions, repo); ok {
			mapped, err := compiledPluginRef(ver)
			if err != nil {
				return nil, nil, fmt.Errorf("release repo %q: %w", repo, err)
			}
			ref = mapped
		} else {
			if r.latestTag == nil {
				return nil, nil, fmt.Errorf("no go.mod require pin for %s and no tag resolver configured", repoPath)
			}
			// Release/extra repos OUTSIDE the compiled corpus have no pin of record - resolve
			// the repo latest CalVer tag at generation time.
			tag, err := r.latestTag(repoPath)
			if err != nil {
				return nil, nil, fmt.Errorf("resolve latest tag for %s: %w", repoPath, err)
			}
			ref = tag
		}
		before := len(roots)
		if err := appendFetchedRoot(repoPath, ref); err != nil {
			return nil, nil, err
		}
		if extra[repo] && len(roots) > before {
			rootDocs, err := rootDocumentEntities(roots[len(roots)-1])
			if err != nil {
				return nil, nil, err
			}
			extraDocs = append(extraDocs, rootDocs...)
		}
	}

	raw, err := candywalk.CollectEntitiesRemote(roots, func(p, v string) (string, error) { return r.download(p, v) })
	if err != nil {
		return nil, nil, err
	}
	return selectOneRelease(dedupeEntities(append(raw, extraDocs...)), resolved), compiled, nil
}

// rootDocumentEntities reads the entities a fetched repository defines in its own root
// document. The candy walk reads a root's candy/ and box/ directories, so a repository that
// declares its entities at its root (a pod) contributes none through it; a repository named in
// the doc: node's extra_repo is documented as a whole, so its root document is read here.
func rootDocumentEntities(r candywalk.Root) ([]candywalk.Entity, error) {
	found, err := candywalk.ReadEntityFile(filepath.Join(r.Dir, candywalk.UnifiedFileName), r, ".")
	if err != nil {
		return nil, err
	}
	for i := range found {
		found[i].SourceRoot = r.Dir
	}
	return found, nil
}

// dedupeEntities collapses identical remote entities. The closure walk fetches every
// @github ref it finds, and a config-fetched root is walked directly, so the SAME repo at the
// SAME ref can surface twice (once per seam) and double-emit its page set - deduped here on
// the entity identity (namespace, name, kind, dir, source root), keeping both a compiled pin
// and a diverging closure ref as the two distinct entities they are.
func dedupeEntities(in []candywalk.Entity) []candywalk.Entity {
	seen := make(map[string]bool)
	out := make([]candywalk.Entity, 0, len(in))
	for _, e := range in {
		key := e.Namespace + "\x00" + e.Name + "\x00" + e.Kind + "\x00" + e.Dir + "\x00" + e.SourceRoot
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, e)
	}
	return out
}
