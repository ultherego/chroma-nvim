#!/usr/bin/env bash
# The installer, end to end, against a real Neovim: install from a tree, look
# at what came up, change the components, and uninstall.
#
# Everything else that exercises `chroma` hands it a runner that pretends to be
# an editor. That is how a takeover that could not be undone, and a second
# update that locked the installation, passed every test there was: the
# pretending runner creates no files. This one does not pretend.
#
# It writes only under a directory it makes, with all four XDG directories
# pointed into it, so it can be run on a machine that has a Neovim of its own —
# though the place it belongs is a container or a CI runner.
#
#   tests/installer_e2e.sh <chroma binary> <source tree>
set -euo pipefail

chroma=$(realpath "$1")
tree=$(realpath "$2")

root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT

export XDG_CONFIG_HOME="$root/config"
export XDG_DATA_HOME="$root/data"
export XDG_STATE_HOME="$root/state"
export XDG_CACHE_HOME="$root/cache"
mkdir -p "$XDG_CONFIG_HOME" "$XDG_DATA_HOME" "$XDG_STATE_HOME" "$XDG_CACHE_HOME"

# A runtime directory of its own, as a logged-in session has. The lock lives
# there; without one it falls back to `$XDG_STATE_HOME/chroma/lock`, which is
# kept on purpose and would read below as something an uninstall left behind.
export XDG_RUNTIME_DIR="$root/run"
mkdir -m 700 "$XDG_RUNTIME_DIR"

# Somebody's own, if they have one. The installer sets it for the child itself.
unset NVIM_APPNAME

step() { printf '\n== %s\n' "$*"; }
fail() {
  printf 'FAILED: %s\n' "$*" >&2
  exit 1
}

# What the editor says it is, asked of the installed editor rather than of the
# files the installer wrote.
came_up_as() {
  NVIM_APPNAME=chroma-nvim nvim --headless -c 'lua
    local state = require("chroma.state")
    local ids, mode = state.enabled_ids()
    io.stdout:write(("%s|%s|%s\n"):format(mode, table.concat(ids, ","), require("chroma.theme").chosen()))
  ' -c 'qa!' 2>&1 | tail -n 1
}

step "install core alone, from the tree, answering nothing"
"$chroma" install --source-tree "$tree" --non-interactive --yes --components '' --theme cyberdream

[ -f "$XDG_CONFIG_HOME/chroma-nvim/init.lua" ] || fail "no configuration was placed"
[ -f "$XDG_STATE_HOME/chroma-nvim/install.json" ] || fail "nothing was recorded"

step "the editor that was installed is the one that was asked for"
got=$(came_up_as)
echo "$got"
[ "$got" = "selected|core|cyberdream" ] || fail "the editor came up as '$got'"

step "doctor reads that installation"
"$chroma" doctor

step "a second installation is refused"
if "$chroma" install --source-tree "$tree" --non-interactive --yes --components '' >/dev/null 2>&1; then
  fail "a second installation was accepted"
fi

step "changing components reaches the editor"
"$chroma" components --set vault --non-interactive --yes
got=$(came_up_as)
echo "$got"
[ "$got" = "selected|core,vault|cyberdream" ] || fail "after --set vault the editor came up as '$got'"

step "a stray argument changes nothing"
if "$chroma" uninstall stray --yes >/dev/null 2>&1; then
  fail "uninstall accepted an argument it does not take"
fi
[ -f "$XDG_STATE_HOME/chroma-nvim/install.json" ] || fail "the refused uninstall removed the record"

step "uninstall leaves nothing of Chroma's"
"$chroma" uninstall --non-interactive --yes

left=$(find "$XDG_CONFIG_HOME" "$XDG_DATA_HOME" "$XDG_STATE_HOME" "$XDG_CACHE_HOME" \
  -mindepth 1 -maxdepth 1 \( -name 'chroma-nvim*' -o -name 'chroma' \) | sort)
if [ -n "$left" ]; then
  printf '%s\n' "$left"
  fail "the uninstall left those behind"
fi

step "and it can be installed again"
"$chroma" install --source-tree "$tree" --non-interactive --yes --components '' --dry-run >/dev/null

printf '\nThe installer installed, reconfigured and removed a real editor.\n'
