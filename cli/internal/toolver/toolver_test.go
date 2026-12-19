package toolver

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The parsing, against the shapes these tools really print. The strings are
// what they produced on a machine, not what documentation says they produce.
func TestParsesRealOutputShapes(t *testing.T) {
	cases := []struct {
		name   string
		script string
		want   string
	}{
		{"git", `echo "git version 2.55.0"`, "2.55.0"},
		{"tree-sitter", `echo "tree-sitter 0.26.9"`, "0.26.9"},
		{"kubectl", "echo 'Client Version: v1.36.3'; echo 'Kustomize Version: v5.8.1'", "1.36.3"},
		{"helm", `echo 'v4.2.2+gd8a5d54'`, "4.2.2"},
		{"ansible", `echo "ansible [core 2.21.2]"`, "2.21.2"},
		// A warning from the interpreter comes first, and has a version-shaped
		// number of its own in the path.
		{"ansible-playbook", "echo '/usr/lib/python3.14/site-packages/ansible/_ssh_agent.py:17: CryptographyDeprecationWarning: DSA is deprecated' >&2; echo 'ansible-playbook [core 2.22.1]'", "2.22.1"},
		{"ansible-inventory", "echo '/usr/lib/python3.14/site-packages/x.py:1: SomeWarning' >&2; echo 'ansible-inventory [core 2.22.1]'", "2.22.1"},
		{"ansible-doc", "echo '/usr/lib/python3.14/site-packages/x.py:1: SomeWarning' >&2; echo 'ansible-doc [core 2.22.1]'", "2.22.1"},
		{"unzip", "echo 'caution: both -n and -o specified'; echo 'UnZip 6.00 of 20 April 2009, by Info-ZIP.'", "6.00"},
		// The first line is the tool's own; several print their dependencies next.
		{"fd", "echo 'fd 10.4.2'; echo 'built with 1.2.3'", "10.4.2"},
	}

	for _, one := range cases {
		t.Run(one.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, one.name)
			if err := os.WriteFile(path, []byte("#!/bin/sh\n"+one.script+"\n"), 0o700); err != nil {
				t.Fatalf("writing the fake: %v", err)
			}

			t.Setenv("PATH", dir)
			if got := Of(one.name); got != one.want {
				t.Errorf("Of(%q) = %q, want %q", one.name, got, one.want)
			}
		})
	}
}

// A tool that is not there, and one that answers with nothing useful, both come
// back as unknown rather than as a plausible number.
func TestUnknownVersions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "silent")
	if err := os.WriteFile(path, []byte("#!/bin/sh\necho 'no numbers here'\n"), 0o700); err != nil {
		t.Fatalf("writing the fake: %v", err)
	}
	t.Setenv("PATH", dir)

	if got := Of("silent"); got != "" {
		t.Errorf("Of(silent) = %q, want empty", got)
	}
	if got := Of("definitely-not-installed"); got != "" {
		t.Errorf("Of(missing) = %q, want empty", got)
	}
}

// Regression: from Neovim 0.13 `nvim --version` opens the editor's log, which
// lives in its state directory. Asking the question before a takeover created
// `~/.local/state/nvim`, and the takeover then borrowed it as the user's own.
// Asking what a tool is must leave the machine as it was.
func TestAskingNeovimItsVersionWritesNothing(t *testing.T) {
	if _, err := exec.LookPath("nvim"); err != nil {
		t.Skip("no nvim on this machine")
	}

	root := t.TempDir()
	t.Setenv("HOME", root)
	for name, dir := range map[string]string{
		"XDG_CONFIG_HOME": "config", "XDG_DATA_HOME": "data",
		"XDG_STATE_HOME": "state", "XDG_CACHE_HOME": "cache",
	} {
		t.Setenv(name, filepath.Join(root, dir))
	}
	// Somebody's own setting would hide the defect this is about.
	t.Setenv("NVIM_LOG_FILE", "")
	os.Unsetenv("NVIM_LOG_FILE")

	if got := Of("nvim"); got == "" {
		t.Fatal("nvim would not say what version it is")
	}

	left, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range left {
		t.Errorf("asking for a version created %s", filepath.Join(root, entry.Name()))
	}
}
