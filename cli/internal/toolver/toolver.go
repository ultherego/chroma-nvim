// Package toolver knows how to ask a tool what version it is. Deliberately not
// in the component contract: a manifest says *what* is required, which is a fact
// about the product, while how to get a version out of an executable is a fact
// about that executable and changes when it does.
package toolver

import (
	"context"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// timeout bounds one version query. These are local, fast commands; a tool that
// does not answer in a second is a tool something is wrong with, and the answer
// "unknown" is better than a hung installer. The same reasoning the rest of this
// project applies to every subprocess it waits on.
const timeout = 2 * time.Second

// Query is how to ask one tool. Args defaults to --version; Pattern defaults to
// the first dotted number in the output. Env is added to the environment the
// question is asked in, for a tool that does more than answer.
type Query struct {
	Args    []string
	Pattern *regexp.Regexp
	Env     []string
}

var dotted = regexp.MustCompile(`\d+\.\d+(\.\d+)?`)

// ansibleCore is the version every Ansible command prints as `[core X.Y.Z]`,
// wherever in its output that turns out to be.
var ansibleCore = regexp.MustCompile(`core\s+(\d+\.\d+(\.\d+)?)`)

// registry holds the tools that do not answer to a plain --version, or whose
// output needs more than the first number in it. Everything else takes the
// default, which is most things.
var registry = map[string]Query{
	// Asking Neovim its version is not free of side effects. From 0.13 every
	// start, `--version` included, opens its log, and the log lives under
	// `stdpath("state")/logs` — so the question created `~/.local/state/nvim`
	// on a machine that had none. A takeover then found a state directory,
	// took it for the user's own, moved it aside and recorded a promise to
	// give back a directory holding nothing but that log. $NVIM_LOG_FILE is
	// the documented way to say where the log goes; nowhere is the answer for
	// a process that is only asked what it is.
	"nvim": {Args: []string{"--version"}, Env: []string{"NVIM_LOG_FILE=" + os.DevNull}},
	// Prints "Client Version: v1.36.3" and then Kustomize's, which the
	// first-line rule below already handles. Without --client it tries to reach
	// a cluster, which is neither fast nor the question being asked.
	"kubectl": {Args: []string{"version", "--client"}},
	// `terraform --version` works, but `version` is the documented spelling and
	// prints the same first line.
	"terraform": {Args: []string{"version"}},
	"tofu":      {Args: []string{"version"}},
	// Prints `version.BuildInfo{Version:"v3.16.2", ...}`.
	"helm": {Args: []string{"version", "--short"}},
	// The first number in `ansible [core 2.21.1]` is the one that matters, and
	// it is not first on the line in every build, so it is matched explicitly.
	"ansible":       {Args: []string{"--version"}, Pattern: ansibleCore},
	"ansible-vault": {Args: []string{"--version"}, Pattern: ansibleCore},
	// The same program under three more names, and they need the same care for
	// a second reason. A Python warning can come before anything of Ansible's
	// — seen on a real machine: `…/python3.14/site-packages/…: Cryptography
	// DeprecationWarning` — and "the first number on the first line" then
	// reported all three as version 3.14, which is the interpreter's.
	"ansible-playbook":  {Args: []string{"--version"}, Pattern: ansibleCore},
	"ansible-inventory": {Args: []string{"--version"}, Pattern: ansibleCore},
	"ansible-doc":       {Args: []string{"--version"}, Pattern: ansibleCore},
	// Info-ZIP has no --version: it prints usage, warns about the flags it was
	// given, and puts its version on the second line of that. Measured on
	// UnZip 6.00.
	"unzip": {Args: []string{"-v"}, Pattern: regexp.MustCompile(`UnZip\s+(\d+\.\d+(\.\d+)?)`)},
}

// Of returns the version of a command on PATH, or "" when it cannot be
// established. Unknown is not an error: a tool that will not say what it is can
// still be reported as present, and a constraint on it will simply not be met.
func Of(name string) string {
	query, known := registry[name]
	if !known || len(query.Args) == 0 {
		query.Args = []string{"--version"}
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	asked := exec.CommandContext(ctx, name, query.Args...)
	if len(query.Env) > 0 {
		asked.Env = append(os.Environ(), query.Env...)
	}
	output, err := asked.CombinedOutput()
	if err != nil && len(output) == 0 {
		return ""
	}

	text := string(output)

	if query.Pattern != nil {
		if match := query.Pattern.FindStringSubmatch(text); len(match) > 1 {
			return match[1]
		}
		return ""
	}

	// The first line only: several tools print their own version and then their
	// dependencies', and the first one is theirs.
	if line, _, found := strings.Cut(text, "\n"); found {
		text = line
	}

	return dotted.FindString(text)
}
