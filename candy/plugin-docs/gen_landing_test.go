package docs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRewriteLandingLinks locks in the README→site link projection. The README is written for a
// GitHub reader, so it carries absolute opencharly.ai URLs and repo-relative file paths; neither
// resolves correctly once the same prose IS the site's home page.
func TestRewriteLandingLinks(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			// The dominant case: an absolute deep link must become site-relative, or every
			// internal navigation leaves and re-enters over the network.
			name: "absolute site deep link becomes site-relative",
			in:   "See the [recipe cards](https://opencharly.ai/recipes/).",
			want: "See the [recipe cards](/recipes/).",
		},
		{
			name: "nested deep link keeps its whole path",
			in:   "[install](https://opencharly.ai/start/install/)",
			want: "[install](/start/install/)",
		},
		{
			// The bare homepage link is rewritten LAST and separately; doing it first would
			// corrupt every deeper URL into `](/)/recipes/`.
			name: "bare site root becomes /",
			in:   "the [site](https://opencharly.ai) explains it",
			want: "the [site](/) explains it",
		},
		{
			name: "deep link and site root in one body both rewrite",
			in:   "[a](https://opencharly.ai/vision/) and [b](https://opencharly.ai)",
			want: "[a](/vision/) and [b](/)",
		},
		{
			name: "repo-relative AGENTS.md points at GitHub",
			in:   "the [rulebook](AGENTS.md)",
			want: "the [rulebook](https://github.com/opencharly/charly/blob/main/AGENTS.md)",
		},
		{
			name: "plugins README maps onto the recipes index",
			in:   "the [skill index](plugins/README.md)",
			want: "the [skill index](/recipes/)",
		},
		{
			name: "changelog points at the GitHub tree",
			in:   "the [history](CHANGELOG/README.md)",
			want: "the [history](https://github.com/opencharly/charly/tree/main/CHANGELOG)",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := rewriteLandingLinks(tc.in); got != tc.want {
				t.Errorf("rewriteLandingLinks:\n got: %q\nwant: %q", got, tc.want)
			}
		})
	}
}

// TestRewriteLandingLinksLeavesForeignLinksAlone is the negative half: the rewriter is keyed on
// opencharly.ai and on the exact repo-relative targets the README uses. Anything else is somebody
// else's URL and must survive untouched — a mangled external link is a worse defect than an
// unrewritten internal one, because nothing on the site can detect it.
func TestRewriteLandingLinksLeavesForeignLinksAlone(t *testing.T) {
	cases := []struct {
		name string
		in   string
	}{
		{
			name: "external project link",
			in:   "built on [podman](https://podman.io/docs/).",
		},
		{
			name: "github repo link",
			in:   "[the repo](https://github.com/opencharly/charly)",
		},
		{
			// A host that merely CONTAINS the site name is a different host.
			name: "lookalike host",
			in:   "[not us](https://docs.opencharly.ai.example.com/recipes/)",
		},
		{
			name: "already site-relative link",
			in:   "[start](/start/install/)",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := rewriteLandingLinks(tc.in); got != tc.in {
				t.Errorf("input was rewritten but should have been left alone:\n got: %q\nwant: %q", got, tc.in)
			}
		})
	}
}

// TestLiftLandingTaglineSkipsBadges is the charly#750 regression: the README's hero may carry badge
// images between the H1 and the tagline, and the projection must find the tagline anyway. The
// fixture is the shape charly#750 measured: two linked badges, a blank line, the tagline.
func TestLiftLandingTaglineSkipsBadges(t *testing.T) {
	body := strings.Join([]string{
		"[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](https://example.com/LICENSE)",
		"[![Docs](https://img.shields.io/badge/docs-opencharly.ai-blue)](https://opencharly.ai)",
		"",
		"**A deliberately unusual tagline.**",
		"",
		"**A bold-opening paragraph.** It follows the tagline.",
		"",
	}, "\n")

	tagline, rest, err := liftLandingTagline(body)
	if err != nil {
		t.Fatalf("liftLandingTagline with badge lines above the tagline: %v", err)
	}
	if tagline != "A deliberately unusual tagline." {
		t.Errorf("tagline = %q, want the line after the badges", tagline)
	}
	// The badges are README content, not chrome: the projection drops ONLY the tagline.
	if !strings.Contains(rest, "![License]") || !strings.Contains(rest, "![Docs]") {
		t.Errorf("the badge lines were dropped from the body: %q", rest)
	}
	if strings.Contains(rest, "A deliberately unusual tagline.") {
		t.Errorf("the tagline must be lifted OUT of the body: %q", rest)
	}
	if !strings.Contains(rest, "**A bold-opening paragraph.**") {
		t.Errorf("the paragraph after the tagline was lost: %q", rest)
	}
}

// TestLiftLandingTaglineStillRefusesALaterBoldLine keeps the position-anchoring the badge scan
// could have weakened: stepping over badges must NOT become a search for the first bold run in the
// document. Here a badge is followed by prose and only THEN by a bold-only line — hoisting that
// line into the hero would delete real prose from the home page, so it stays an error.
func TestLiftLandingTaglineStillRefusesALaterBoldLine(t *testing.T) {
	body := "[![badge](https://example.com/b.svg)](https://example.com)\n\n" +
		"Straight into prose.\n\n**Not the tagline.**\n\nMore prose.\n"

	if _, _, err := liftLandingTagline(body); err == nil {
		t.Fatal("a bold-only line BELOW the hero's first content line must not be lifted into the hero, got no error")
	}
}

// TestGenerateLandingProjectsReadmeWithBadges is the end-to-end half: with badges in the hero the
// page is emitted, the hero carries the README's tagline, and the README's decoration survives.
func TestGenerateLandingProjectsReadmeWithBadges(t *testing.T) {
	root := writeTree(t, map[string]string{
		"README.md": strings.Join([]string{
			"# OpenCharly",
			"",
			"[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](https://example.com/LICENSE)",
			"",
			"**A deliberately unusual tagline.**",
			"",
			"Compose boxes from candies.",
			"",
		}, "\n"),
	})
	out := t.TempDir()

	if err := generateLanding(root, out); err != nil {
		t.Fatalf("generateLanding with a badge in the hero: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(out, "index.md"))
	if err != nil {
		t.Fatalf("read emitted index.md: %v", err)
	}
	got := string(raw)

	if !strings.Contains(got, `tagline: "A deliberately unusual tagline."`) {
		t.Errorf("the tagline was not lifted into the hero:\n%s", got)
	}
	if !strings.Contains(got, "![License]") {
		t.Errorf("the README's badge was dropped from the page:\n%s", got)
	}
	if !strings.Contains(got, "Compose boxes from candies.") {
		t.Errorf("the README body was not projected:\n%s", got)
	}
}

// TestGenerateLandingProjectsReadme covers the whole projection: the README's H1 and tagline are
// dropped (Starlight renders the frontmatter title, and the hero already prints the tagline), the
// site frontmatter is prepended, the generated-file header is emitted so the page is prunable, and
// the body's links are rewritten.
func TestGenerateLandingProjectsReadme(t *testing.T) {
	root := writeTree(t, map[string]string{
		"README.md": strings.Join([]string{
			"# OpenCharly",
			"",
			"**A deliberately unusual tagline.**",
			"",
			"**A bold-opening paragraph.** It follows the tagline and must survive into the body.",
			"",
			"Compose boxes from candies. See the [recipe cards](https://opencharly.ai/recipes/)",
			"and the [rulebook](AGENTS.md); built on [podman](https://podman.io/).",
			"",
		}, "\n"),
	})
	out := t.TempDir()

	if err := generateLanding(root, out); err != nil {
		t.Fatalf("generateLanding: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(out, "index.md"))
	if err != nil {
		t.Fatalf("read emitted index.md: %v", err)
	}
	got := string(raw)

	if !strings.HasPrefix(got, landingFrontmatter("A deliberately unusual tagline.")) {
		t.Errorf("emitted page does not open with the site frontmatter:\n%s", got)
	}
	// The tagline is DERIVED from the README rather than restated in Go, so an arbitrary wording
	// must reach the hero. Keying this to a real tagline would pass against a hardcoded generator.
	if !strings.Contains(got, `tagline: "A deliberately unusual tagline."`) {
		t.Errorf("the README tagline was not lifted into the hero:\n%s", got)
	}
	if !strings.Contains(got, `content: "OpenCharly — A deliberately unusual tagline"`) {
		t.Errorf("the <title> override was not derived from the tagline:\n%s", got)
	}
	// The header is the whole safety boundary for prune.go — without it the landing page becomes
	// an unprunable orphan the moment the generator stops emitting it.
	if !strings.Contains(got, generatedHeader) {
		t.Errorf("emitted page is missing the generated header:\n%s", got)
	}
	if strings.Contains(got, "# OpenCharly\n") {
		t.Errorf("the README H1 should be dropped, Starlight renders the frontmatter title:\n%s", got)
	}
	if strings.Contains(got, "**A deliberately unusual tagline.**") {
		t.Errorf("the tagline should be dropped from the body, the hero already renders it:\n%s", got)
	}
	// The strip is position-anchored, not a first-bold-run search: the paragraph after the tagline
	// also opens in bold, and hoisting IT into the hero would delete real prose from the page.
	if !strings.Contains(got, "**A bold-opening paragraph.** It follows the tagline") {
		t.Errorf("the bold-opening paragraph after the tagline was wrongly stripped:\n%s", got)
	}
	if !strings.Contains(got, "[recipe cards](/recipes/)") {
		t.Errorf("the absolute site link was not rewritten:\n%s", got)
	}
	if !strings.Contains(got, "[rulebook](https://github.com/opencharly/charly/blob/main/AGENTS.md)") {
		t.Errorf("the repo-relative link was not rewritten:\n%s", got)
	}
	if !strings.Contains(got, "[podman](https://podman.io/)") {
		t.Errorf("an external link was mangled:\n%s", got)
	}
	if !strings.Contains(got, "Compose boxes from candies.") {
		t.Errorf("the README body was not projected:\n%s", got)
	}
	// The hero's Get-started actions land on the site's Loading dock camera (opencharly/docs
	// STYLE.md, "The camera model"); the routes must match the pages the docs repo serves.
	for _, link := range []string{"link: /dock/install/", "link: /dock/quickstart/"} {
		if !strings.Contains(got, link) {
			t.Errorf("the hero actions do not carry %q:\n%s", link, got)
		}
	}
}

// TestGenerateLandingMissingReadme keeps the generator from silently emitting an empty home page
// when its single source is absent.
func TestGenerateLandingMissingReadme(t *testing.T) {
	err := generateLanding(t.TempDir(), t.TempDir())
	if err == nil {
		t.Fatal("expected an error when README.md is absent, got nil")
	}
	if !strings.Contains(err.Error(), "README.md") {
		t.Errorf("error should name the missing source, got: %v", err)
	}
}

// TestGenerateLandingMissingTagline covers the other half of the same guarantee. The tagline is the
// product's positioning line and the generator derives the hero from it, so a README that has lost
// it must fail loudly rather than ship a home page with an empty hero.
func TestGenerateLandingMissingTagline(t *testing.T) {
	root := writeTree(t, map[string]string{
		"README.md": "# OpenCharly\n\nStraight into prose with no tagline line.\n",
	})

	err := generateLanding(root, t.TempDir())
	if err == nil {
		t.Fatal("expected an error when the README has no tagline, got nil")
	}
	if !strings.Contains(err.Error(), "tagline") {
		t.Errorf("error should name the missing tagline, got: %v", err)
	}
}
