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
3. **The `doc` node is the one source of documented repositories.** The generator reads the
   product's compiled list and `charly/plugin_corpus.txt`, walks the closure, and adds the
   node's `release_repo` and `extra_repo`. The deploy writes nothing into the checkout
   before it generates.
4. **`--out` sits under the docs checkout with the Astro config present** — the sidebar
   gate (`verifySidebarLinks`) resolves every sidebar `link:` target against the emitted
   routes and walks UP from the content root (`src/content/docs`) to find
   `astro.config.mjs`; an absent config is a HARD error, never a skipped check.
5. **The release lock is committed beside the site.** A documented repository resolves at
   its go.mod pin when the product's go.mod requires it, else at the release the lock
   names (`--releases <file>`, one `<repository path><TAB><tag>` row each); a normal run
   resolves no tag from the network and refuses a repository with no row. The pins move in
   one act, `generate --releases <file> --refresh-releases`, which resolves the newest
   releases, rewrites the lock with exactly the repositories the run needed and lands in a
   pull request that carries the pages it changed. That revision's tree is fetched through `refs.DownloadRepo`,
   whose fetched trees are cached under `refs.RepoCacheDir()` — `$CHARLY_REPO_CACHE` when
   set (an override naming the repos directory itself), else the `repos` entry of the cache
   root from `storeroot` (`$XDG_CACHE_HOME/charly/repos`; `CHARLY_CACHE_HOME` or
   `CHARLY_CACHE_DIR` name the root instead; D-STORE-1). A stale local cache holds
   older content for a branch ref than CI's fresh one, so a regeneration from it can differ
   from the committed pages while the sources are correct. When the gate is red, regenerate
   from a fresh cache at the recorded pins and the lock, and confirm the diff is exactly the
   intended projection change.
6. **A corpus advance lands apart from a generator change.** Each moves many pages, and a
   pull request carrying both can exceed what one review reads.

The deploy invokes generation DIRECTLY — the CLI binary built at the pinned plugin tag,
`generate --root <charly> --narrative <umbrella> --plugins <marketplace> --releases
<docs>/.github/docs-corpus/releases.tsv --out <docs>/src/content/docs` — so the drift gate never depends on a local `charly` install or
its out-of-process word resolution. A docs landing is therefore: move the pins
`deploy.yml` records when they must advance, carry the regenerated pages, and let the
drift gate prove the two agree.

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

The generator-wiring tests run against self-contained fixtures, never against the live
corpus or the network. `testdata/project` is a minimal charly project with one `doc` node,
no compiled list and no plugin corpus — so the catalog assembly never fetches — plus the
narratives the root pages project; `testdata/marketplace` is a one-plugin corpus that is
internally consistent by construction; `testdata/site` seeds the hand-authored pages the
generated landing links to. The fetch seams — the `repoResolver` pair, `download`
(`refs.DownloadRepo`) and `latestTag` (`refs.GitLatestTag`) — are injectable into
`assembleCatalog`, so the assembly runs on fixtures with no network fetch. A test that
fetched the real corpus would depend on whatever the pinned marketplace checkout holds,
so the fixtures pin the input. The `CHARLY_DOCS_MARKETPLACE` environment override wins
over the fixture corpus when set, which lets a check bed pass a freshly regenerated
corpus. The ONE deliberate network test is
`TestCollectEntitiesRemote_ResolvesMovedCandy`, which fetches the real `layer-ripgrep`
pilot repo at its newest tag to prove the actual `refs.DownloadRepo` fetch path.
