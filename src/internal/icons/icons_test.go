package icons

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	iconGetCalls = regexp.MustCompile(`icons\.Get\("([^"]+)"\)`)
	iconFields   = regexp.MustCompile(`\bicon:\s*"([^"]+)"`)
)

// TestUsedIconsExist statically scans the application sources for icon names
// and fails when a referenced vector is missing, catching typos before they
// become a runtime panic in Get. Dynamic lookups are not covered.
func TestUsedIconsExist(t *testing.T) {
	root := filepath.Clean("../..")
	var missing []string
	found := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "build", "resources", "scripts", ".git", "icons":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, pattern := range []*regexp.Regexp{iconGetCalls, iconFields} {
			for _, m := range pattern.FindAllStringSubmatch(string(data), -1) {
				found++
				if vectors[m[1]] == nil {
					missing = append(missing, path+": "+m[1])
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if found == 0 {
		t.Fatal("no icon references found; the scanner is stale")
	}
	if len(missing) > 0 {
		t.Errorf("unknown icons: %s", strings.Join(missing, ", "))
	}
}
