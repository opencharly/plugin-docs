---
name: docs
description: |-
  The `charly docs generate` verb — the generator rendering the reference half of opencharly.ai from a project's canonical sources. The site lives in the standalone opencharly/docs repo; regeneration is a docs PR that regenerates at its pinned charly. Use before any `charly docs` work, the site's generated trees, or the candy/plugin-docs runtime plugin.
---

# docs — generate the opencharly.ai site

`charly docs generate` emits the generated half of the documentation site published at
**opencharly.ai** from the sources that already exist in a project. It is served
out-of-process by `candy/plugin-docs`.

## When to load

Before running or modifying `charly docs`, editing `candy/plugin-docs`, touching the
generated trees in the opencharly/docs repo, or changing anything the generator reads: a
candy's `description:`, a plugin's `providers:` or CUE schema, a skill's frontmatter or
cross-references.

## Rules that never bend

1. **Documentation never routes around a defect (C7).** When documented behaviour and the
   code disagree, establish which side holds the intent, then fix the code before the
   prose. The tells of a routed-around defect — a `git clone` or `cd` standing in for a
   flag, an "except on…" caveat, a "known limitation" note — make a defect permanent by
   making it look intended.
2. **Write for a binary-only reader.** Every command a page tells a reader to run works
   with nothing but the `charly` binary installed: no checkout, no `cd`, no pre-existing
   project, no unnamed companion tool. The charly CLI's `--repo <owner>/<repo>` reads a
   published project without a clone; `charly box new project <dir>` starts a local one.
   The one exception is the INSTALL page, where the reader obtains charly: it leads with
   the native package and scopes the checkout to working ON charly. Anywhere else,
   needing more than the binary is a product defect — the missing capability belongs in
   `charly`, and a page that cannot say anything true says nothing.
3. **Never hand-edit a generated page.** Every emitted file carries a `DO-NOT-EDIT`
   header; edit its source and regenerate. The prune pass removes exactly the pages
   carrying the header, so a hand edit is lost on the next run.
4. **A reference in a skill body must resolve.** The rewrite gate fails closed, so a
   well-formed but unreal reference fails the docs build. Write harness references with
   angle-bracket placeholders in prose; `references/emission.md` carries the forms.

## The procedure

1. **Point the verb at a project.**

   ```bash
   charly docs generate \
     --out /absolute/path/to/site-content \
     --root /absolute/path/to/project \
     --releases /absolute/path/to/releases.tsv
   ```

   `--out` is the docs content root to write into (required); `--root` is the repo root
   holding `charly.yml`, `candy/` and `box/` (default: cwd); `--plugins` names the
   marketplace checkout the skill corpus is read from (default: `<root>/plugins`);
   `--releases` is the release lock, the release of each documented repository, which a normal
   run reads and `--refresh-releases` rewrites (`references/deploy.md`). Each
   flag's full contract is the verb's `--help`.

2. **Know what the generator owns.** It rewrites these top-level entries wholesale on
   every run, so a deleted source entity disappears from the site rather than lingering:

   | Tree | Source |
   |---|---|
   | `index.md` | `README.md` — edit the README, not the page — with its H1 and tagline dropped for the frontmatter title and hero, and its links rewritten for a web reader |
   | one page per root document: `soul.md`, `hive.md`, `hop.md`, `agents.md`, … | each `*.md` at the umbrella root (`--narrative`), by one projection: H1 dropped for the frontmatter title, relative links resolved to a site page or GitHub, an unresolvable link refused |
   | `reference/cli/` | one page per `command:` provider word |
   | `reference/candy/`, `reference/box/` | every defined candy (packages, services, `plan:`) and box |
   | `reference/plugin/` | providers, placement, rendered `schema/*.cue` |
   | `reference/providers.md` | the inverted index: every reserved word → its owning plugin |
   | `recipes/` | every skill plus its `references/*.md` detail pages |

   The hand-authored trees stay outside this set: the ones the `doc:` node's `hand_authored`
   names. Generation never writes those pages, but it reads them — the link gate
   fails on a dead site-absolute link in them, exactly as in a generated page.

3. **Declare the site in ONE `doc:` node** in the project's top-level `charly.yml`:
   DESIGN's `doc` kind, `#Doc` in spec's `schema/doc.cue`, decoded into `spec.Doc`. It names
   the repositories documented beside the product (`release_repo`, `extra_repo`, as
   `owner/name`, each at its newest release), the projections the site emits (`projection`,
   all by default; a generated link into a page set left out is plain text, while a
   hand-written one fails the link gate), the hand-written trees (`hand_authored`) and the landing source
   (`landing`, `README.md` by default). The product's own plugins need no listing: the
   compiled list and `charly/plugin_corpus.txt` of the charly checkout are read directly.
   More than one node is a configuration error; a project without one generates with the
   defaults.

4. **Land a source change producer-first.** Every page is a projection: a candy
   `description:`, a plan step or a skill's prose re-projects its page, so the committed
   site drifts from its sources until a docs PR lands the regenerated pages. A skill
   reaches the site through the marketplace corpus, so the order is: edit the source and
   let its tag mint, regenerate the marketplace, then regenerate the docs site at the
   moved corpus and charly pin. `references/deploy.md` carries the deploy recipe and both
   chains.

5. **Confirm the catalog is the defined set.** The pages enumerate what is defined, never
   what happens to be switched on; `references/catalog.md` carries the assembly and why
   the sources are declarative.

## When it goes wrong

| Symptom | Cause | The ONE action |
|---|---|---|
| Generation refuses a site link | A page links a route that does not exist | Fix the link — the gate reads hand-authored pages too |
| Generation refuses a harness reference in a skill body | A fake or typo'd reference | Write the placeholder form in `references/emission.md` |
| The local drift gate is red while CI is green | A stale refs cache, or the marketplace checkout is not the recorded gitlink | Regenerate from a CI-equivalent cache at the recorded gitlink; confirm the diff is exactly the intended projection |
| A skill edit never reaches the site | The marketplace projection or the docs regeneration has not landed | Land in order: source tag → marketplace → docs |
| Some boxes or candies are missing from the site | The catalog was built from an enabled-only surface | It is the defined set; see `references/catalog.md` |

## References

- `references/emission.md` — steps 2 and 4: the prune and link gates, the one path
  sanitizer, cross-reference rewriting, and the forms a skill body may write.
- `references/catalog.md` — steps 2 and 5: the defined set versus the enabled set, the
  source assembly, and why the sources are declarative.
- `references/deploy.md` — step 4: the drift-proof deploy recipe, the two editing chains,
  and the hermetic test seams.

Other skills that own part of this moment: `/charly-tools:docs-site` (the candy and
`check-docs` bed that builds and proves the site), `/charly-internals:plugin` (placement,
the provider model, the CUE-schema contract), `/charly-internals:marketplace` (the skill
corpus this site publishes) and `/charly-internals:guidance` (the shape a skill body must
hold).
