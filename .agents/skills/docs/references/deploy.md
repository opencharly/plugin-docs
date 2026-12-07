# deploy — the drift-proof recipe, the editing chains, the tests

## Deployment

Generation, the drift gate, the Astro build and the publish are the sole domain of the
opencharly/docs repo's `deploy.yml` (Cloudflare Pages, project `opencharly-docs`). A
local regeneration only ever mirrors it. The recipe that keeps the drift gate — a
byte-no-op regeneration diff on `src/content/docs` — green:

1. **charly is pinned by a CI-time commit in `deploy.yml`** (the `checkout <sha>` in its
   charly-clone step), never by a submodule — the docs checkout's `.gitmodules` carries
   ONLY the marketplace.
2. **The marketplace submodule sits at the gitlink the docs repo records, not at `main`
   HEAD.** `.gitmodules` names the branch (`main`); the gitlink records the exact corpus
   commit the committed pages were generated against. The corpus moves independently of
   the site, so `main` HEAD is wherever the corpus PRs happened to land. Checking out
   `main`'s moving tip and the drift gate disagree by construction.
3. **The corpus wiring candy is written BEFORE generate.** The deploy runs
   `python3 .github/docs-corpus/build_wiring.py .github/docs-corpus/pins.tsv` into
   `candy/docs-corpus/charly.yml` inside the charly checkout (`--root`). The pins file is
   the release/extra-repo list in tag form (`plugin-name<TAB>v<YYYY>.<DDD>.<HHMM>`); the wiring
   candy turns it into the `@github.com/opencharly/<name>/candy/<name>:<tag>` refs and
   supplies them to the `docs:` node's release/extra lists (`pod-*` repos carry the ref at
   their repo root). A run that skips this step leaves those lists undeclared, so the
   repos are missing from the catalog and the run drifts.
4. **`--out` sits under the docs checkout with the Astro config present** — the sidebar
   gate (`verifySidebarLinks`) resolves every sidebar `link:` target against the emitted
   routes and walks UP from the content root (`src/content/docs`) to find
   `astro.config.mjs`; an absent config is a HARD error, never a skipped check.
5. **The refs cache is fresh, CI-equivalent.** A named release/extra repo resolves at its
   go.mod pin when the compiled corpus requires it, else to its newest CalVer tag
   (`refs.GitLatestTag`), and that revision's tree is fetched through `refs.DownloadRepo`,
   whose fetched trees are cached under `refs.RepoCacheDir()` — `$CHARLY_REPO_CACHE` when
   set (a kept override naming the repos directory itself), else the `repos` entry of the
   cache root from `storeroot` (`$XDG_CACHE_HOME/charly/repos`; `CHARLY_CACHE_HOME`, or the
   compatibility `CHARLY_CACHE_DIR`, override the root; D-STORE-1). CI's fresh cache
   resolves newer tags/content than a stale local one, so a stale local cache regenerates
   a site that differs from both the committed pages and CI's, and the drift gate stays
   red locally despite a correct `pins.tsv` and correct sources. When the gate is red,
   regenerate from a warm, CI-equivalent cache and confirm the diff is exactly the
   intended projection change.

The deploy invokes generation DIRECTLY — `/tmp/plugin-docs-bin generate --root <charly>
--plugins <marketplace> --out <docs>/src/content/docs` with the CLI binary built at the
pinned plugin tag — so the drift gate never depends on a local `charly` install or its
out-of-process word resolution. The docs landing is therefore: bump the charly CI-time
commit when the pin must advance, carry the regenerated pages, and let the drift gate
prove the two agree.

## The chains that reach the site

**Candy and box prose — one hop.** `reference/candy/` and `reference/box/` are read
straight off disk, walking each repo as its own project root. Editing a
`candy/<name>/charly.yml` `description:` or `plan:` re-projects
`reference/candy/<name>.md` in the same tree, immediately. The docs PR (regenerating at
the pinned charly) belongs to the same cutover as the candy edit.

**Skill prose — through the corpus, with a direct complement.** `recipes/` is not read from
`candy/*/charly.yml`, and the generator also projects candy `skill:` entities directly
from its own remote-aware walk (`collectCandySkills`), which keeps a moved candy's recipe
references resolving before the marketplace regeneration lands (the stale-marketplace gap
`/charly-tools:crabbox-cli` measures). The page body the site shows is the marketplace
projection's, so a skill edit's visible text reaches readers only through the corpus: the
body is `.agents/skills/<name>/SKILL.md` at the owning repo's root, its candy's `skill:`
entity carries the routing, `charly marketplace generate` projects the body into
opencharly/marketplace (`<family>/skills/<name>/SKILL.md`), and the generator reads that
projection via `--plugins`. The docs repo records the marketplace as a submodule, so the
change reaches readers once marketplace `main` advances and a docs PR moves its gitlink
and regenerates the site at the moved corpus. **Advancing the corpus without regenerating `docs` in the same change
leaves the published site stale**, and only the docs repo's drift gate says so.

## Tests: hermetic by construction

The generator-wiring tests are HERMETIC: they run against self-contained fixtures, never
against the live corpus or the network. `testdata/project` is a minimal charly project
whose `docs:` node DISABLES the compiled corpus and declares no release/extra repos — so
the catalog assembly never fetches — plus the README/VISION/GRIEVANCES/LIBERATION
narratives the root pages project; `testdata/marketplace` is a one-plugin corpus that is
internally consistent BY CONSTRUCTION; `testdata/site` seeds the hand-authored pages the
generated landing links to, and the fixture writes the `astro.config.mjs` the sidebar gate
reads. The fetch seams — the `repoResolver` pair, `download` (`refs.DownloadRepo`) and
`latestTag` (`refs.GitLatestTag`) — are INJECTABLE into `assembleCatalog`, so the
assembly and the bare-clone path run on fixtures with zero network fetches. A test that
fetched the real corpus would instead depend on whatever the pinned marketplace checkout
holds, so the fixtures pin the input. The `CHARLY_DOCS_MARKETPLACE` environment override
wins over the fixture corpus when set — the seam the RDD bed uses to pass a freshly
regenerated corpus. The ONE deliberate network test is
`TestCollectEntitiesRemote_ResolvesMovedCandy`, which fetches the real `layer-ripgrep`
pilot repo at its newest tag to prove the actual `refs.DownloadRepo` fetch path — the
live-fetch gate — as one test rather than a suite.
