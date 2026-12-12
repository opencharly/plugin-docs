package docs

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/alecthomas/kong"
)

// docsCLI is the `charly docs …` grammar. Kong parses the pass-through args charly forwards
// (out-of-process: the syscall.Exec'd argv tail; compiled-in: the decoded params args).
type docsCLI struct {
	Generate generateCmd `cmd:"" help:"Regenerate the reference half of the opencharly.ai docs site"`
}

// generateCmd renders every generated page into --out. It never touches the hand-authored
// narrative pages: it owns exactly the generated entries (the root documents, reference, recipes)
// and rewrites them wholesale, so a deleted source entity disappears from the site instead of
// lingering as an orphan page.
type generateCmd struct {
	Out  string `name:"out" required:"" help:"Docs content root to write into (e.g. docs/src/content/docs)"`
	Root string `name:"root" help:"Repo root holding charly.yml, candy/, box/ (default: cwd)"`
	// Plugins is the marketplace checkout the plugin corpus is read from. Since the marketplace
	// de-submodule cutover the plugins tree is no longer INSIDE the charly checkout — it lives in
	// the standalone opencharly/marketplace repo — so the docs workflow passes its marketplace
	// submodule here. Default: <root>/plugins (the pre-cutover location).
	Plugins string `name:"plugins" help:"Marketplace checkout holding the plugin corpus (default: <root>/plugins)"`
	// Narrative is the directory whose root `*.md` documents are published, one page each. They live
	// at the umbrella repo root (where every agent session roots), while the catalog and the landing
	// page stay on the charly checkout — so the docs workflow passes its umbrella checkout here
	// and keeps --root on charly. Default: <root>.
	Narrative string `name:"narrative" help:"Directory whose root *.md documents are published, one page each (default: <root>)"`
	// Releases is the release lock: the release of each documented repository, committed beside
	// the site so a regeneration is a function of its inputs. A normal run reads it and resolves
	// nothing from the network; --refresh-releases resolves the newest releases and rewrites it.
	Releases        string `name:"releases" help:"Release lock: one '<repository path><TAB><tag>' row per documented repository"`
	RefreshReleases bool   `name:"refresh-releases" help:"Resolve the newest release of each documented repository and rewrite --releases with them"`
}

// dispatchDocsCLI is the single entry point both placements use (CliMain out-of-process,
// Invoke(OpRun) compiled-in), so the command behaves identically either way.
func dispatchDocsCLI(args []string) int {
	var cli docsCLI
	parser, err := kong.New(&cli,
		kong.Name("docs"),
		kong.Description("Generate the opencharly.ai documentation site from this repo's canonical sources"),
		kong.UsageOnError(),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "charly docs: build parser: %v\n", err)
		return 1
	}
	ctx, err := parser.Parse(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "charly docs: %v\n", err)
		return 1
	}
	if err := ctx.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "charly docs: %v\n", err)
		return 1
	}
	return 0
}

func (c *generateCmd) Run() error {
	root := c.Root
	if root == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("resolve cwd: %w", err)
		}
		root = cwd
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("resolve --root: %w", err)
	}
	out, err := filepath.Abs(c.Out)
	if err != nil {
		return fmt.Errorf("resolve --out: %w", err)
	}
	pluginsDir := c.Plugins
	if pluginsDir == "" {
		pluginsDir = filepath.Join(root, "plugins")
	}
	pluginsDir, err = filepath.Abs(pluginsDir)
	if err != nil {
		return fmt.Errorf("resolve --plugins: %w", err)
	}
	narrativeDir := c.Narrative
	if narrativeDir == "" {
		narrativeDir = root
	}
	narrativeDir, err = filepath.Abs(narrativeDir)
	if err != nil {
		return fmt.Errorf("resolve --narrative: %w", err)
	}
	if c.RefreshReleases && c.Releases == "" {
		return fmt.Errorf("--refresh-releases rewrites the release lock: pass --releases <file>")
	}
	releases := c.Releases
	if releases != "" {
		if releases, err = filepath.Abs(releases); err != nil {
			return fmt.Errorf("resolve --releases: %w", err)
		}
	}
	rel, err := newReleaseLock(releases, c.RefreshReleases, liveLatestTag)
	if err != nil {
		return err
	}
	return generateWithReleases(root, out, pluginsDir, narrativeDir, rel)
}
