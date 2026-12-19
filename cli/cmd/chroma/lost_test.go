package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ultherego/chroma-nvim/cli/internal/install"
	"github.com/ultherego/chroma-nvim/cli/internal/installstate"
)

// standing is an installation the commands will accept as Chroma's: a record,
// and a configuration that has the one file a Chroma tree is known by.
func standing(t *testing.T) install.Paths {
	t.Helper()

	paths := empty(t)
	recordAt(t, paths)

	marker := filepath.Join(paths.ConfigDir, "lua", "chroma", "bootstrap.lua")
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("return {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return paths
}

// Regression, at the level somebody meets it: the directory with the kept
// generation was gone, and every command answered that an earlier operation had
// not finished. Nothing had been interrupted. A rollback now says the true
// thing — there is nothing to go back to — and the record stops naming it.
func TestALostGenerationIsNotReportedAsAnInterruption(t *testing.T) {
	paths := standing(t)

	record, found, err := installstate.Load(paths.InstallState)
	if err != nil || !found {
		t.Fatalf("Load: %v (found %v)", err, found)
	}
	record.Previous = &installstate.Generation{
		Version: "v0.9.0",
		Path:    paths.ConfigDir + ".chroma-backup-20260101T000000Z",
		Source:  installstate.Source{Type: installstate.FromRelease, Ref: "v0.9.0"},
	}
	if _, err := installstate.Write(paths.InstallState, record); err != nil {
		t.Fatal(err)
	}

	printed, code := say(t, func(out, errOut *os.File) int {
		return cmdRollback([]string{"--yes"}, out, errOut)
	})

	if strings.Contains(printed, "did not finish") {
		t.Errorf("a lost directory was reported as an interrupted operation:\n%s", printed)
	}
	if code != exitMisuse || !strings.Contains(printed, "no previous generation") {
		t.Errorf("exit = %d, want %d and a plain statement that there is nothing to go back to:\n%s", code, exitMisuse, printed)
	}
	if !strings.Contains(printed, record.Previous.Path) {
		t.Errorf("what was lost is not named:\n%s", printed)
	}

	after, _, err := installstate.Load(paths.InstallState)
	if err != nil {
		t.Fatal(err)
	}
	if after.Previous != nil {
		t.Errorf("the record still names %s", after.Previous.Path)
	}
}

// Regression, from the same machine: with the takeover's record gone, a plain
// `chroma install` made a second, isolated installation without a word, and
// `nvim` went on starting the old tree that nothing updated any more.
func TestASecondInstallationBesideAnUnrecordedOneIsAnnounced(t *testing.T) {
	isolated, takeover := blank(t)

	marker := filepath.Join(takeover.ConfigDir, "lua", "chroma", "bootstrap.lua")
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("return {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	args := []string{"--source-tree", bare(t), "--components", "", "--non-interactive", "--dry-run"}

	printed, _ := say(t, func(out, errOut *os.File) int { return cmdInstall(args, out, errOut) })
	if !strings.Contains(printed, takeover.ConfigDir) || !strings.Contains(printed, "second one") {
		t.Errorf("the plan does not say there is a Chroma configuration at %s already:\n%s", takeover.ConfigDir, printed)
	}
	if !strings.Contains(printed, "NVIM_APPNAME="+isolated.AppName) {
		t.Errorf("the note does not say how each of the two is started:\n%s", printed)
	}

	// Asked to take that path over, there is no second installation to warn of.
	printed, _ = say(t, func(out, errOut *os.File) int {
		return cmdInstall(append([]string{"--default"}, args...), out, errOut)
	})
	if strings.Contains(printed, "second one") {
		t.Errorf("a takeover was described as a second installation:\n%s", printed)
	}

	// And an ordinary configuration there is nobody's business.
	if err := os.RemoveAll(filepath.Join(takeover.ConfigDir, "lua")); err != nil {
		t.Fatal(err)
	}
	printed, _ = say(t, func(out, errOut *os.File) int { return cmdInstall(args, out, errOut) })
	if strings.Contains(printed, "second one") {
		t.Errorf("somebody's own configuration was described as Chroma's:\n%s", printed)
	}
}
