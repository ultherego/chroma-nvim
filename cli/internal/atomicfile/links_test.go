package atomicfile

import (
	"os"
	"path/filepath"
	"testing"
)

// Regression: the readers follow a link to a real file, and the writer renamed
// over it — the link became a file and what it pointed at kept the old
// contents, so a selection kept in a dotfiles repository silently stopped being
// the one in force.
func TestAWriteThroughALinkReachesWhatItPointsAt(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "dotfiles", "components.json")
	link := filepath.Join(dir, "config", "components.json")

	for _, parent := range []string{filepath.Dir(real), filepath.Dir(link)} {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(real, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}

	if _, err := Replace(link, []byte("new"), 0o644); err != nil {
		t.Fatalf("Replace: %v", err)
	}

	info, err := os.Lstat(link)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link is no longer a link (%v, %v)", info, err)
	}
	if got, _ := os.ReadFile(real); string(got) != "new" {
		t.Errorf("what the link points at holds %q, want the new contents", got)
	}
}

// A link to nothing has no far end to write to, and is replaced.
func TestAWriteOverADanglingLinkReplacesIt(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "components.json")
	if err := os.Symlink(filepath.Join(dir, "nowhere"), link); err != nil {
		t.Fatal(err)
	}

	if _, err := Replace(link, []byte("new"), 0o644); err != nil {
		t.Fatalf("Replace: %v", err)
	}
	if got, _ := os.ReadFile(link); string(got) != "new" {
		t.Errorf("the file holds %q", got)
	}
}
