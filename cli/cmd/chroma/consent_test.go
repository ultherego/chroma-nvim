package main

import (
	"os"
	"strings"
	"testing"
)

// `--non-interactive` promises that nothing will be asked. It used to be read
// as a yes as well, so a script that only wanted silence removed or replaced an
// editor without anything having agreed to the plan. A question that may not be
// asked and has not been answered is misuse, as it is for every other flag.
func TestSilenceIsNotConsent(t *testing.T) {
	t.Run("uninstall", func(t *testing.T) {
		paths := standing(t)
		before := world(t, under(paths))

		printed, code := say(t, func(out, errOut *os.File) int {
			return cmdUninstall([]string{"--non-interactive"}, out, errOut)
		})

		if code != exitMisuse {
			t.Errorf("exit = %d, want %d:\n%s", code, exitMisuse, printed)
		}
		if !strings.Contains(printed, "--yes") {
			t.Errorf("the refusal does not name the flag that answers it:\n%s", printed)
		}
		// The lock is taken before the question, and its file stays: that is
		// how a lock file works and says nothing about the installation.
		var changed []string
		for _, one := range differences(before, world(t, under(paths))) {
			if !strings.Contains(one, " run/") {
				changed = append(changed, one)
			}
		}
		if len(changed) > 0 {
			t.Errorf("a run nothing agreed to changed the machine:\n  %s", strings.Join(changed, "\n  "))
		}
	})

	t.Run("install", func(t *testing.T) {
		paths := empty(t)

		printed, code := say(t, func(out, errOut *os.File) int {
			return cmdInstall([]string{"--source-tree", bare(t), "--components", "", "--non-interactive"}, out, errOut)
		})

		// A machine without the editor stops earlier, at the preflight, and
		// that is a refusal too; what must not happen is an installation.
		if code != exitMisuse && code != exitPreflight {
			t.Errorf("exit = %d, want a refusal:\n%s", code, printed)
		}
		if code == exitMisuse && !strings.Contains(printed, "--yes") {
			t.Errorf("the refusal does not name the flag that answers it:\n%s", printed)
		}
		if _, err := os.Stat(paths.InstallState); err == nil {
			t.Errorf("an installation was recorded:\n%s", printed)
		}
		if _, err := os.Stat(paths.ConfigDir); err == nil {
			t.Errorf("a configuration was placed:\n%s", printed)
		}
	})

	// A dry run changes nothing, so there is nothing to agree to.
	t.Run("a dry run asks for no consent", func(t *testing.T) {
		standing(t)

		printed, code := say(t, func(out, errOut *os.File) int {
			return cmdUninstall([]string{"--non-interactive", "--dry-run"}, out, errOut)
		})
		if code != exitOK {
			t.Errorf("exit = %d, want %d:\n%s", code, exitOK, printed)
		}
	})
}
