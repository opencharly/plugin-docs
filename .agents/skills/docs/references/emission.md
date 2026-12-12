# emission — how the generated pages are bounded and linked

## Hand-authored pages are never written — but they are read

The boundary is the `DO-NOT-EDIT` header, not the path: the prune pass reads every
`.md`/`.mdx` under `--out` and removes only those carrying it, so a page is matched by
its content, never inferred from where it sits. The whole-site link gate then reads
hand-authored pages too, deliberately — **a dead site-absolute link in a `concepts/` or
`guides/` page fails generation**, exactly as it would in a generated one. Treating
"hand-authored" as "the generator ignores it" is the trap: it will not overwrite your
page, and it will refuse to build when a site-absolute link points at a page that does
not exist.

## One sanitizer: page path == served URL == link target

Every emitted page path and every link target run through one sanitizer
(`sanitizeSegment`): lowercase ASCII letters and digits survive, every other byte renders
as `-`. Astro strips `.` and `:` when it derives a route slug from a file name, so a
segment built from an entity identity (a repo path, a CalVer tag, a namespaced name)
would be served only at a mangled URL while every generated natural link to it 404s.
Entity pages are additionally namespaced by DIRECTORY (a slash, not a dot — a dotted
filename would also be slug-mangled), so `fedora/check-pod` survives where
`fedora.check-pod` would not. Because the sanitizer is the one transform behind both file
names and link targets, the page path, the served route and the link target are the same
string by construction: a raw identity can never leak a dot or a colon into a page name
while its links disagree.

The guards that keep real content from being mangled into links:

1. the skill part must start with a letter — else `redis://charly-redis:6379` matches;
2. the reference must not follow `/` — URL authorities;
3. it must not follow a word character — image tags like `localhost/charly-selkies-kde:latest`.

`references/<file>.md` pointers (backticked paths, never markdown links) resolve to the
skill's own child page.

## Cross-reference rewriting

The skill corpus is densely self-linked in harness syntax — references across many
distinct targets in the skill files the generator reads. (Candy, box and root-document
sources carry references too; those go through other emitters and are not rewritten
here.)

**Every reference in a skill BODY is rewritten** into a site link. The references in
`SKILL.md` frontmatter `description:` fields never reach the published page at all:
`splitFrontmatter` removes the frontmatter before the body is rewritten, and `firstLine`
truncates the description to its first sentence for the page subtitle. An unresolvable
reference **in a body** fails generation rather than emitting a dead link; a reference in
a `description:` is never gated, because it is never published.

## Authoring consequence: you cannot write a fake reference

A well-formed reference in a skill BODY must resolve: there is no escape syntax. A skill
therefore cannot write `/charly-` followed by two real-looking lowercase words as a
throwaway example: that shape matches, resolves to nothing, and fails the docs build.

Write generic forms with angle-bracket placeholders instead — `<` is not a letter, so the
pattern never matches:

```
/charly-<plugin>:<skill>     ✅ safe in prose
```

Spelling it with real words instead of the placeholders does not make it an example: the
gate cannot tell it from a typo, and fails both. Failing closed is the right behaviour — a
typo'd real reference is far likelier than a deliberate fake one — so describe the bad
shape rather than spelling it.
