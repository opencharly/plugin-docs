# catalog — what the site documents, and from where

## Defined, not default-active

The catalog enumerates what is **defined**, never what happens to be switched on. This is
not a stylistic preference; the obvious surfaces are actively wrong for the purpose:

- `charly box list boxes` lists **enabled** boxes, and resolves through main's `import:`
  closure — which pulls arch, cachyos and fedora but **not** debian or ubuntu. A catalog
  built on it omits every `debian.*` and `ubuntu.*` box — definitions that are checked out
  and have their own skills — while duplicating the arch boxes under transitive
  `cachyos.arch.*` aliases.
- A plugin absent from `compiled_plugins:` loads out-of-process when a plan
  references its word, so "in the binary" is not the same set as "exists".

So discovery is not the walked trees alone: the catalog is one assembly
(`assembleCatalog`) unioning these sets —

1. the **walked closure** — remote-ref-aware (`candywalk.CollectEntitiesRemote`): the
   superproject plus every `box/<distro>` submodule, resolving any
   `@github.com/opencharly/…` ref in a walked `require:`/`candy:` list through the
   standalone fetch (`refs.DownloadRepo`);
2. the **compiled corpus** — every name in the charly checkout's `charly/charly.yml`
   `compiled_plugins:` list, each pinned by a require in `charly/go.mod`
   (module `github.com/opencharly/<name>/candy/<name>`); the Go module tag form
   `v0.<YYYYDDD>.<C>` is mapped onto the repo's CalVer tag `v<YYYY>.<DDD>.<C>` — the same
   four-digit time counter, re-zero-padded (`compiledPluginRef`) — the repo fetched at that
   tag and walked as a remote entity. A compiled-in plugin is therefore documented **by construction**,
   even when no walked tree declares it;
3. the **product corpus and the documented repositories** — every repository in the
   checkout's `charly/plugin_corpus.txt`, then the `doc:` node's `release_repo` and
   `extra_repo` — each resolved through the same `DownloadRepo` seam, at the go.mod require
   pin when `charly/go.mod` requires the repository, else its newest CalVer tag at
   generation time (`refs.GitLatestTag`). A repository named in `extra_repo` is documented as a
   whole, so its own root `charly.yml` is read too: a pod keeps its candies and boxes there,
   and a `release_repo` is read through its `candy/` and `box/` directories only.

The union then keeps **one release of every repository** (`selectOneRelease`): the release
resolved for a repository fetched directly wins, and a repository met only through the closure
keeps the newest release it referenced. A page's path names the repository without the
release, so it does not move when the repository releases again.

The two bullets above are why the enabled surfaces cannot be trusted.

## Why declarative sources, not the CLI's help output

The host renders every dynamic command word with a generic stub description, intercepts
the depth-1 `--help` itself, and plugin-served help arrives in at least three mutually
incompatible formats with no machine-readable dump. Parsing that would be the fragile
shim C5 forbids. Every fact the site needs is already declared: `plugin.providers`, the
per-plugin `schema/*.cue`, and each candy's `description:`.

The trade-off is stated rather than hidden: command PARENTHOOD is a Go method
(`CommandParent()`), not a manifest field, so CLI pages name the word and its owning
plugin without asserting where it nests. The narrative CLI guide covers the nesting and
the core-spine words (`box`, `version`, `reap-orphans`) that are not `command:`
providers.
