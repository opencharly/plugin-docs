# plugin-docs

The `charly docs` generator for OpenCharly — renders the reference half of the
[opencharly.ai](https://opencharly.ai) documentation site from a project's
canonical sources, served out-of-process (`subcommand:docs`).

The plugin is a standalone Go module the host `syscall.Exec`s in CLI mode on the
first `charly docs …` invocation. It is deliberately NOT compiled into the charly
binary: it is a DEV-TIME documentation generator, run on a contributor's machine
to regenerate the site.

## What it provides

| Capability | Surface |
|---|---|
| `subcommand:docs` | `charly docs generate` |

## What it generates

- one page per skill (plus each `references/*.md` split file, with every
  `/charly-<plugin>:<skill>` cross-reference rewritten to a site link — and any
  unresolvable one failing the build);
- one page per plugin candy carrying its providers, its placement COMPUTED from
  `compiled_plugins` membership, and its rendered CUE parameter schema;
- a provider cross-index mapping every reserved word to the plugin that serves it;
- one page per defined candy and box;
- one page per root document of the umbrella (`SOUL.md`, `HIVE.md`, `HOP.md`, …), its H1 dropped and
  its relative links resolved for the web.

The generator reads DECLARATIVE sources rather than charly's assembled CLI model:
every fact the site needs is already declared (`plugin.providers`, the per-plugin
`schema/*.cue`, and each candy's `description:`).

## How to use it

Compose the plugin candy in a project's `candy:` list:

```yaml
- '@github.com/opencharly/plugin-docs/candy/plugin-docs:<tag>'
```

Then run the generator:

```bash
charly docs generate
```

## Layout

- `candy/plugin-docs/` — the plugin module: `plugin.go` (the subcommand server — the
  `run` row — plus `NewServer()` / `NewMeta()` / `CliMain`), `command.go` (the CLI dispatch),
  `generate.go` (the top-level generator), the per-page emitters (`gen_skills.go`,
  `gen_plugins.go`, `gen_entities.go`, `gen_cli.go`, `gen_documents.go`, …),
  `catalog.go` (the repo walk + resolution), `links.go` (the cross-reference
  rewriter), `schema/docs.cue` (the self-contained `#DocsPlugin`), the Go tests,
  `cmd/serve/main.go`.
- `charly.yml` — the root project manifest (`discover: candy`) plus the
  `docs-resolve` disposable local bed (the extra_repo resolution witness).
- `.github/workflows/tag-on-merge.yml` — the CalVer tag at the squash commit on merge.

## Related

- Owning skill: `/charly-build:docs` — the `charly docs generate` verb and the
  site's generated trees. The candy's `docs-skill:` entity carries only the routing; the prose lives in that skill.
- `/charly-internals:plugin` — the plugin/provider model, including the `command`
  provider class.
- [`opencharly/docs`](https://github.com/opencharly/docs) — the standalone
  documentation site repo.
- [`opencharly/charly`](https://github.com/opencharly/charly) — the charly CLI.
