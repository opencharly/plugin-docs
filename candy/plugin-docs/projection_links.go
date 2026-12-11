package docs

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var markdownLink = regexp.MustCompile(`\[([^\]]*)\]\((/[^)\s]*)\)`)

// unlinkUnemitted turns every link of a generated page into a projection the doc node does
// not select into its plain text, since the site has no such page. Hand-written pages keep
// their links, so the link gate refuses theirs.
func unlinkUnemitted(outRoot string, emits func(string) bool) error {
	var off []string
	for projection, prefix := range docProjections {
		if prefix != "" && !emits(projection) {
			off = append(off, prefix)
		}
	}
	if len(off) == 0 {
		return nil
	}
	return filepath.WalkDir(outRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".md" {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil || !bytes.Contains(data, []byte(generatedHeader)) {
			return err
		}
		out := markdownLink.ReplaceAllFunc(data, func(link []byte) []byte {
			m := markdownLink.FindSubmatch(link)
			for _, prefix := range off {
				if strings.HasPrefix(string(m[2]), prefix) {
					return m[1]
				}
			}
			return link
		})
		if bytes.Equal(out, data) {
			return nil
		}
		return os.WriteFile(path, out, 0o644)
	})
}
