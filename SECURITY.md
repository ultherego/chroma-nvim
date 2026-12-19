# Security

Chroma Neovim handles Ansible Vault secrets, runs infrastructure commands and
ships an installer that moves directories in your home. A defect in any of
those is worth reporting privately before it is public.

## Reporting a vulnerability

Use GitHub's private reporting for this repository:
**Security → Report a vulnerability**
(<https://github.com/ultherego/chroma-nvim/security/advisories/new>).

Please do not open a public issue for something that could expose a secret,
run a command nobody asked for, or delete or overwrite somebody's files.

Useful in a report:

- the release (`chroma version`, or the tag) and the Neovim version;
- what was done, what happened, and what should have happened;
- the smallest set of files that reproduces it, with invented names — no real
  hostnames, inventories, vault contents or passwords.

This is a project maintained by one person. A report is read and answered, a
confirmed defect is fixed in a new release, and the release notes say what was
wrong.

## Supported versions

Only the latest release is supported. Fixes are not backported; `chroma update`
moves an installation to the release that has them.

## What counts

- Plaintext of a vault reaching anything but the buffer it was opened in — a
  swap, undo or backup file, a language server, the clipboard, a log.
- A file in a project causing a command to run without the question Chroma
  promises to ask first (`:help chroma-nvim-vault-trust`, the Tasks trust
  prompt).
- The installer writing, moving or removing something outside what its plan
  showed, or accepting a release archive it should have refused.
- A release asset that does not match its `SHA256SUMS`.

Behaviour of the tools Chroma drives — Ansible, Terraform, kubectl, the plugins
it installs — belongs with those projects, unless Chroma is what makes it
unsafe.
