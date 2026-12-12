package docs

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// umbrellaRepoURL is the repository whose root holds the documents this file projects. A link from
// one of them to a file that is not itself a page (a schema, the licence) points there.
const umbrellaRepoURL = "https://github.com/opencharly/opencharly"

// rootDoc is one markdown document at the root of the narrative directory (the umbrella
// checkout): the page it becomes and the text it holds.
type rootDoc struct {
	File  string // the file name, e.g. "HIVE.md"
	Slug  string // the page it is published as: "hive.md" at the content root, "/hive/" on the site
	Title string
	Raw   string
}

// reservedSlugs are content-root entries another projection owns.
var reservedSlugs = map[string]bool{"index": true, "reference": true, "recipes": true}

// rootDocuments lists every `*.md` at the root of dir, in name order. Each one is canonical text
// that already exists; the site publishes it by projection, because a second, "web-friendly"
// retelling drifts away from the original and quietly starts lying. A new root document therefore
// needs no code: it is published by being there.
func rootDocuments(dir string) ([]rootDoc, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read the narrative directory: %w", err)
	}
	var docs []rootDoc
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.ToLower(filepath.Ext(name)) != ".md" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		slug := strings.ToLower(strings.ReplaceAll(stem, "_", "-"))
		if reservedSlugs[slug] {
			return nil, fmt.Errorf("%s would be published as %s.md, a content-root entry another projection owns", name, slug)
		}
		docs = append(docs, rootDoc{File: name, Slug: slug + ".md", Title: documentTitle(string(raw), stem), Raw: string(raw)})
	}
	if len(docs) == 0 {
		return nil, fmt.Errorf("no *.md document at the root of %s", dir)
	}
	sort.Slice(docs, func(i, j int) bool { return docs[i].File < docs[j].File })
	return docs, nil
}

// documentTitle is the first H1 of the text, without the file name a title may lead with
// ("HIVE.md — the hives: …" is titled "the hives: …", first letter raised); a document with no
// H1, or an H1 that is only the file name, is titled by its stem.
func documentTitle(raw, stem string) string {
	for line := range strings.SplitSeq(raw, "\n") {
		if !strings.HasPrefix(line, "# ") {
			continue
		}
		t := strings.TrimSpace(line[2:])
		if i := strings.Index(t, ".md — "); i >= 0 && !strings.ContainsAny(t[:i], " ") {
			t = strings.TrimSpace(t[i+len(".md — "):])
		}
		t = strings.TrimSuffix(t, ".md")
		if t == "" {
			break
		}
		return strings.ToUpper(t[:1]) + t[1:]
	}
	return stem
}

// generateRootDocuments publishes every root document as a page of the same name: the H1 is
// dropped (Starlight renders the frontmatter title as the page heading), and each repo-relative
// link is rewritten for a web reader — to the page of another root document, or to GitHub. A link
// that names nothing is an error, never a dead link on the site.
func generateRootDocuments(dir, out string, docs []rootDoc) (int, error) {
	links, err := newDocumentLinker(dir, docs)
	if err != nil {
		return 0, err
	}
	for _, d := range docs {
		body := d.Raw
		if strings.HasPrefix(body, "# ") {
			if i := strings.Index(body, "\n"); i >= 0 {
				body = strings.TrimLeft(body[i+1:], "\n")
			}
		}
		body, err = links.rewrite(d.File, body)
		if err != nil {
			return 0, err
		}
		body = rewriteSiteAbsoluteDeepLinks(escapePlaceholders(body))
		if err := (page{Path: d.Slug, Title: d.Title, Description: documentDescription(body), Body: body}).write(out); err != nil {
			return 0, err
		}
	}
	return len(docs), nil
}

var (
	paragraphStrip = regexp.MustCompile("[_*`]|\\[([^\\]]*)\\]\\([^)]*\\)")
	// markdownLinkTarget matches the target of an inline link or image: `](target)`.
	markdownLinkTarget = regexp.MustCompile(`\]\(([^)\s]+)\)`)
)

// documentDescription is the opening sentence of the first prose paragraph of body, as plain text.
func documentDescription(body string) string {
	for para := range strings.SplitSeq(body, "\n\n") {
		para = strings.TrimSpace(para)
		if para == "" || strings.HasPrefix(para, "#") || strings.HasPrefix(para, "|") || strings.HasPrefix(para, "```") ||
			strings.HasPrefix(para, "-") || strings.HasPrefix(para, ">") || strings.HasPrefix(para, "<") || strings.HasPrefix(para, "---") {
			continue
		}
		return firstLine(paragraphStrip.ReplaceAllString(para, "$1"))
	}
	return ""
}

// documentLinker rewrites the repo-relative links of root documents.
type documentLinker struct {
	dir        string
	pages      map[string]string // file name → site route
	submodules map[string]string // umbrella path → repository URL, from .gitmodules
}

func newDocumentLinker(dir string, docs []rootDoc) (*documentLinker, error) {
	l := &documentLinker{dir: dir, pages: map[string]string{}, submodules: map[string]string{}}
	for _, d := range docs {
		l.pages[d.File] = "/" + strings.TrimSuffix(d.Slug, ".md") + "/"
	}
	raw, err := os.ReadFile(filepath.Join(dir, ".gitmodules"))
	if os.IsNotExist(err) {
		return l, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read .gitmodules: %w", err)
	}
	var path string
	for line := range strings.SplitSeq(string(raw), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "path":
			path = strings.TrimSpace(v)
		case "url":
			if path != "" {
				l.submodules[path] = strings.TrimSuffix(strings.TrimSpace(v), ".git")
			}
		}
	}
	return l, nil
}

// rewrite returns body with every relative link target mapped onto a destination that resolves
// for a website reader: the page of a root document, a file of a pinned repository, or a file of
// the umbrella. It names the document and the link when the target does not exist.
func (l *documentLinker) rewrite(file, body string) (string, error) {
	var bad []string
	lines := strings.Split(body, "\n")
	fenced := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		lines[i] = markdownLinkTarget.ReplaceAllStringFunc(line, func(m string) string {
			dest, err := l.destination(m[2 : len(m)-1])
			if err != nil {
				bad = append(bad, fmt.Sprintf("%s: %v", file, err))
				return m
			}
			return "](" + dest + ")"
		})
	}
	if len(bad) > 0 {
		return "", fmt.Errorf("root documents with unresolvable links:\n  %s", strings.Join(bad, "\n  "))
	}
	return strings.Join(lines, "\n"), nil
}

// destination maps one link target onto its web destination, or returns it unchanged when it is
// already absolute or an on-page anchor.
func (l *documentLinker) destination(target string) (string, error) {
	if strings.Contains(target, "://") || strings.HasPrefix(target, "#") || strings.HasPrefix(target, "/") || strings.HasPrefix(target, "mailto:") {
		return target, nil
	}
	path, frag, _ := strings.Cut(target, "#")
	if frag != "" {
		frag = "#" + frag
	}
	path = strings.TrimPrefix(path, "./")
	if route, ok := l.pages[path]; ok {
		return route + frag, nil
	}
	first, rest, nested := strings.Cut(path, "/")
	if repo, ok := l.submodules[first]; ok && nested {
		return repo + "/blob/main/" + rest + frag, nil
	}
	info, err := os.Stat(filepath.Join(l.dir, filepath.FromSlash(path)))
	if err != nil {
		return "", fmt.Errorf("link %q names no file at the umbrella root", target)
	}
	kind := "blob"
	if info.IsDir() {
		kind = "tree"
	}
	u := url.URL{Path: path}
	return umbrellaRepoURL + "/" + kind + "/main/" + u.EscapedPath() + frag, nil
}

// placeholderTag matches a bare `<word>` — the form a document uses for a placeholder such as
// `<slug>` or `<n>`. A markdown page is read as HTML where it is not code, so an unescaped
// placeholder would be swallowed as an unknown element and vanish from the page.
var placeholderTag = regexp.MustCompile(`<([A-Za-z][A-Za-z0-9_-]*)>`)

// htmlElements are the bare elements a document may intend as markup; any other `<word>` is a
// placeholder.
var htmlElements = map[string]bool{
	"br": true, "hr": true, "p": true, "b": true, "i": true, "em": true, "strong": true, "code": true,
	"sup": true, "sub": true, "kbd": true, "details": true, "summary": true, "div": true, "span": true,
	"ul": true, "ol": true, "li": true, "table": true, "tr": true, "td": true, "th": true,
}

// escapePlaceholders shows every placeholder `<word>` outside a code fence or an inline code span
// as text.
func escapePlaceholders(body string) string {
	lines := strings.Split(body, "\n")
	fenced := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		parts := strings.Split(line, "`")
		for j := 0; j < len(parts); j += 2 { // even parts are outside an inline code span
			parts[j] = placeholderTag.ReplaceAllStringFunc(parts[j], func(m string) string {
				if htmlElements[strings.ToLower(m[1:len(m)-1])] {
					return m
				}
				return "&lt;" + m[1:len(m)-1] + "&gt;"
			})
		}
		lines[i] = strings.Join(parts, "`")
	}
	return strings.Join(lines, "\n")
}
