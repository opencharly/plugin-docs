package docs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// generate renders every generated page for the opencharly.ai site.
//
// The generator owns the home page (`index.md`, projected from README.md), one page per root
// document of the narrative directory (`soul.md`, `hive.md`, …), `reference/` and `recipes/`, and
// rewrites them wholesale each run. What remains hand-authored is the teaching narrative the repository has no equivalent of:
// the getting-started pages, the concepts curriculum, and the guides.
//
// Everything the site shows that already exists in this repo is GENERATED rather than transcribed.
// A copy drifts; a projection cannot. The home page moved into this list precisely because it was
// the counter-example — two thirds of it was README prose maintained twice, across a submodule
// boundary, under a footnote claiming nothing on the site was a hand-maintained copy.
//
// root is the charly checkout (the catalog walk: candy/, box/, the doc node) AND the landing
// source (the doc node's landing, README.md by default). narrativeDir holds the root documents (the umbrella checkout);
// the catalog and the landing come from root, so the two are usually different checkouts, and the
// generator reads the documents from narrativeDir only.
func generate(root, out, pluginsDir, narrativeDir string) error {
	rel, err := newReleaseLock("", false, liveLatestTag)
	if err != nil {
		return err
	}
	return generateWithReleases(root, out, pluginsDir, narrativeDir, rel)
}

// generateWithReleases is generate with the release lock the run documents repositories at: a
// normal run reads it, a refresh run resolves the newest releases and rewrites it once the pages
// are written.
func generateWithReleases(root, out, pluginsDir, narrativeDir string, rel *releaseLock) error {
	if _, err := os.Stat(filepath.Join(root, unifiedFileName)); err != nil {
		return fmt.Errorf("--root %s does not look like an charly project (no %s): %w", root, unifiedFileName, err)
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return fmt.Errorf("create --out: %w", err)
	}

	roots, err := repoRoots(root)
	if err != nil {
		return err
	}
	namespaces := make([]string, 0, len(roots))
	for _, r := range roots {
		if r.Namespace == "" {
			namespaces = append(namespaces, "superproject")
			continue
		}
		namespaces = append(namespaces, r.Namespace)
	}
	fmt.Printf("charly docs: walking %d repo root(s): %s\n", len(roots), strings.Join(namespaces, ", "))

	// ONE config-driven catalog assembly feeds both projections (C4): the doc node from
	// <root>/charly.yml (decoded into spec.Doc) and the product corpus drive the unioned
	// entity set — the compiled-in corpus (compiled_plugins list + go.mod pins, fetched via the
	// same DownloadRepo seam the closure walk uses), the release/extra repos, and the
	// discovered/@github local closure. Placement (compiled) comes back from the SAME assembly.
	cfg, err := readDocConfig(root)
	if err != nil {
		return err
	}
	rootDocs, err := rootDocuments(narrativeDir)
	if err != nil {
		return err
	}
	if err := checkHandAuthored(cfg.handAuthored, rootDocs); err != nil {
		return err
	}
	rawEnts, compiled, err := assembleCatalog(root, cfg, defaultRepoResolver(rel))
	if err != nil {
		return err
	}
	entities, err := collectEntitiesFrom(rawEnts)
	if err != nil {
		return err
	}
	plugins, err := collectPlugins(root, entities, compiled)
	if err != nil {
		return err
	}
	pluginNames := make(map[string]bool, len(plugins))
	for _, p := range plugins {
		pluginNames[p.Name] = true
	}

	market, err := readMarketplace(pluginsDir)
	if err != nil {
		return err
	}
	// The corpus's retirement list is read from the SAME checkout: a retired repo's entities
	// are never contributed by the candy walk (plugin-docs#27).
	retired, err := loadRetired(pluginsDir)
	if err != nil {
		return err
	}
	skills, err := collectSkills(pluginsDir, market)
	if err != nil {
		return err
	}
	// The ref-driven complement: project the candy `skill:` entities from the SAME
	// remote-aware walk (the marketplace corpus the docs generator also reads is stale until
	// `charly marketplace generate` regenerates it — without this a moved candy's skill
	// reference dangles, the divergence the RDD surfaced). The projection mirrors
	// plugin-marketplace's emit_skills.go.
	//
	// DEDUPE (C4): the corpus read and the candy walk project the SAME skill entities once the
	// marketplace has been regenerated, and the walk itself visits a candy more than once (the
	// superproject plus each box/<distro> closure that references it). Appending without a key
	// check therefore fed the SAME card to generateSkills and generateRecipesIndex many times —
	// writing one page per key (idempotent) but LISTING it once per duplicate in recipes/index.md
	// (2–3 bullets for one card). The corpus is authoritative for a skill it already carries
	// (it is the published projection); the walk only contributes skills the corpus lacks (a
	// moved candy whose regeneration has not landed), which is exactly its stated purpose.
	candySkills, err := collectCandySkills(rawEnts, retired, root)
	if err != nil {
		// Loud, not silent (plugin-docs#18): a candy `skill:` entity that fails to decode means the
		// complement is incomplete, and an incomplete complement is what let a 215-file pin lag go
		// unnoticed. Failing here is separate from the cross-reference gate below, which stays as
		// strict as it is.
		return err
	}
	skills = dedupeSkills(skills, candySkills)
	resolver := buildResolver(skills, market)

	// The cross-reference gate runs BEFORE the prune: a refused run (an unresolvable
	// `/charly-<plugin>:<skill>` reference) must leave the output tree intact. The gate only
	// needs the collected skills, never the emitted tree — collectDangling is the pure
	// rewrite pass without the page writes, so a dangling reference fails here, before
	// pruneGeneratedPages deletes anything.
	if err := danglingError(collectDangling(skills, market, resolver)); err != nil {
		return err
	}

	// Clear the previous run's output before emitting this one, so a page the generator no longer
	// produces cannot survive as a stale file that every gate above reads as a pass. See prune.go.
	pruned, err := pruneGeneratedPages(out)
	if err != nil {
		return err
	}

	// Emit. The skill pass collects unresolvable cross-references rather than failing on the
	// first one, so a contributor sees every broken reference in a single run. The gate above
	// already validated the same inputs, so this second check is a redundant safety net.
	var skillPages int
	if cfg.emits("recipe") {
		var dangling []danglingRef
		skillPages, dangling, err = generateSkills(out, skills, market, resolver)
		if err != nil {
			return err
		}
		if err := danglingError(dangling); err != nil {
			return err
		}
	}

	var pluginPages, providerWords, cliPages, candyPages, boxPages int
	if cfg.emits("plugin") {
		if pluginPages, err = generatePlugins(out, plugins); err != nil {
			return err
		}
	}
	if cfg.emits("registry") {
		if providerWords, err = generateProviderIndex(out, plugins); err != nil {
			return err
		}
	}
	if cfg.emits("cli") {
		if cliPages, err = generateCLI(out, plugins); err != nil {
			return err
		}
	}
	if cfg.emits("candy") || cfg.emits("box") {
		if candyPages, boxPages, err = generateEntities(out, entities, pluginNames, retired, newEntityExistence(rel), cfg.emits("candy"), cfg.emits("box")); err != nil {
			return err
		}
	}
	if cfg.emits("recipe") {
		if err := generateRecipesIndex(out, skills, market); err != nil {
			return err
		}
	}
	// Count the landing page in the recipes tally: it is a page like any other, so leaving it out
	// under-reports by one, and a tally nobody can reconcile against the tree is worse than no tally.
	skillPages++
	documentPages, err := generateRootDocuments(narrativeDir, out, rootDocs)
	if err != nil {
		return err
	}
	// The home page is a projection of README.md — see gen_landing.go for why it stopped being
	// hand-authored. It must be emitted BEFORE the link gates, which check it like any other page.
	if cfg.emits("landing") {
		if err := generateLanding(filepath.Join(root, cfg.landing), out); err != nil {
			return err
		}
	}

	if err := unlinkUnemitted(out, cfg.emits); err != nil {
		return err
	}

	// The whole-site link gate runs LAST, over generated and hand-authored pages alike — the
	// harness cross-reference gate above only ever covered `/charly-<plugin>:<skill>` references
	// inside skill bodies, which is why a dead `/recipes/` link once shipped on a green build.
	if err := verifySiteLinks(out); err != nil {
		return err
	}
	// The sidebar lives outside the content tree, so the walk above cannot reach it. See
	// links_sidebar.go for the measured hole this closes.
	if err := verifySidebarLinks(out); err != nil {
		return err
	}
	// A refresh run moves the pins only after every gate above passed on the pages it wrote.
	if err := rel.save(); err != nil {
		return err
	}

	// Report the prune count alongside the emit counts, and say plainly what it counts: every
	// page carrying the generated header, cleared before this run rewrote the ones it still
	// emits. Almost all of them come straight back, so they are not "stale" — on a healthy run
	// the number is simply the previous run's output.
	//
	// It is deliberately NOT presented as a cleared-vs-written comparison. The counts printed
	// here cover six page families; two further generated pages (reference/providers.md and
	// the landing page) are not among them, so cleared always
	// exceeds the printed sum by two even when nothing is wrong. A generator that stops emitting
	// something is caught by the docs repo's drift gate — prune-first means the page simply does not
	// come back, and git reports it as a deletion.
	fmt.Printf("charly docs: %d recipe pages, %d plugin pages (%d provider words), %d cli pages, %d candy pages, %d box pages, %d root documents (%d generated pages cleared before regeneration)\n",
		skillPages, pluginPages, providerWords, cliPages, candyPages, boxPages, documentPages, pruned)
	return nil
}

// gate-before-prune: see generate.go
// gate-before-prune: see generate.go (collectDangling before the prune)

// generatedTrees are the top-level entries of the content tree the generator always owns and
// rewrites; every root document adds its own page (generatedEntries).
var generatedTrees = []string{"index.md", "reference", "recipes"}

// generatedEntries is generatedTrees plus the page of every root document.
func generatedEntries(docs []rootDoc) []string {
	entries := append([]string{}, generatedTrees...)
	for _, d := range docs {
		entries = append(entries, d.Slug)
	}
	return entries
}

// checkHandAuthored refuses a doc node that names a generated tree as hand-written: the
// generator rewrites those trees whole, so a tree cannot be both.
func checkHandAuthored(trees []string, docs []rootDoc) error {
	for _, t := range trees {
		top := strings.SplitN(strings.Trim(filepath.ToSlash(t), "/"), "/", 2)[0]
		for _, g := range generatedEntries(docs) {
			if top == g {
				return fmt.Errorf("doc: hand_authored %q is a tree the generator writes (%s)", t, g)
			}
		}
	}
	return nil
}
