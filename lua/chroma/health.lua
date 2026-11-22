-- Health check for Chroma Neovim: `:checkhealth chroma`.

local M = {}

local health = vim.health
local tools = require("chroma.tools")

---@class devops.Tool
---@field cmd string          executable to look for
---@field what string         what stops working without it
---@field advice? string      how to get it

---@param entries devops.Tool[]
---@param severity fun(msg: string, advice?: string|string[])
local function check_all(entries, severity)
  for _, tool in ipairs(entries) do
    if tools.have(tool.cmd) then
      -- Presence only: version output is noisy and inconsistent between tools.
      health.ok(("`%s` found — %s"):format(tool.cmd, tool.what))
    else
      severity(("`%s` not found — %s"):format(tool.cmd, tool.what), tool.advice)
    end
  end
end

-- The editor APIs this configuration calls, read out of `lua/` rather than
-- taken from a release note.
local editor_api = {
  { path = "lsp.config", what = "declaring every language server" },
  { path = "lsp.enable", what = "starting them, through mason-lspconfig's automatic_enable" },
  { path = "lsp.get_clients", what = "the vault module finding clients to detach from a secret" },
  { path = "lsp.buf_detach_client", what = "and detaching them, so no server sees a decrypted buffer" },
}

---Walks a dotted path under `vim`, nil if any step is absent.
local function resolve(path)
  local at = vim
  for part in path:gmatch("[^.]+") do
    if type(at) ~= "table" then
      return nil
    end
    at = at[part]
  end
  return at
end

local function check_neovim()
  health.start("Neovim")

  -- "Does this editor provide what Chroma calls", not "is this the version
  -- Chroma was written on": the version is in the message, not in the answer.
  local absent = {}
  for _, api in ipairs(editor_api) do
    if resolve(api.path) == nil then
      table.insert(absent, api)
    end
  end

  if #absent == 0 then
    health.ok(("Neovim %s — every editor API this configuration calls is present"):format(vim.version()))
    return
  end

  local lines = {}
  for _, api in ipairs(absent) do
    table.insert(lines, ("vim.%s — %s"):format(api.path, api.what))
  end

  health.error(
    ("Neovim %s is missing %d of the editor APIs this configuration calls"):format(vim.version(), #absent),
    table.concat(lines, "\n")
      .. "\nThe native LSP API arrived in 0.11 and this is built on it, so "
      .. "Neovim 0.12 or newer is the floor. If this is 0.12 or newer, the "
      .. "API was renamed or removed upstream and Chroma has to follow."
  )
end

local function check_project_tasks()
  health.start("Project tasks")

  -- The version and nothing else: no task file is looked for or read here, and
  -- the trust database is not asked. Trust is evaluated on an explicit Run Task
  -- and nowhere else. The floor belongs to availability, which is also what Run
  -- Task refuses on, so the two cannot drift.
  local availability = require("chroma.tasks.availability")

  if availability.available() then
    health.ok(("Neovim %s — project tasks are available"):format(availability.version()))
    return
  end

  -- A warning, not an error: one feature is unavailable, not the editor.
  local summary, advice = availability.reason()
  health.warn(("Project tasks unavailable — %s"):format(summary), advice)
end

local function check_core()
  health.start("Core tooling")

  check_all({
    { cmd = "git", what = "plugin management", advice = "git >= 2.19 is required for partial clones" },
    { cmd = "curl", what = "downloading parsers and prebuilt binaries" },
    { cmd = "tar", what = "unpacking treesitter grammars" },
    { cmd = "unzip", what = "unpacking Mason packages" },
    { cmd = "gzip", what = "unpacking Mason packages" },
    {
      cmd = "tree-sitter",
      what = "compiling treesitter parsers",
      advice = "install tree-sitter-cli >= 0.26.1 from your package manager, not from npm",
    },
    {
      cmd = "npm",
      what = "installing the YAML, JSON and Bash language servers, which are npm packages",
      advice = "Debian, Ubuntu and Arch package npm apart from nodejs, so installing nodejs alone leaves it missing",
    },
    {
      cmd = "node",
      what = "running those three servers once they are installed",
    },
    {
      cmd = "python3",
      what = "the virtualenv Mason builds for its PyPI packages, yamllint among them",
      advice = "Debian and Ubuntu keep the virtualenv support in a separate package, python3-venv",
    },
  }, health.error)

  local compiler = tools.first({ "cc", "gcc", "clang" })
  if compiler then
    health.ok(("A C compiler is available (%s) — treesitter parsers can be built"):format(compiler))
  else
    health.error("No C compiler found — treesitter parsers cannot be built", "install gcc or clang")
  end
end

local function check_lockfile()
  health.start("Plugin lockfile")

  local path = vim.fs.joinpath(vim.fn.stdpath("config"), "lazy-lock.json")
  local contents = vim.uv.fs_stat(path) and table.concat(vim.fn.readfile(path), "\n") or nil

  if not contents then
    health.warn(
      ("No lazy-lock.json at %s"):format(path),
      "plugin versions are not pinned; run :Lazy sync and commit the result"
    )
    return
  end

  -- A corrupted lockfile does not stop Neovim starting; it silently costs the
  -- pins and any chance of :Lazy restore.
  local ok, decoded = pcall(vim.json.decode, contents)
  if not ok or type(decoded) ~= "table" then
    health.error(
      "lazy-lock.json is not valid JSON",
      "plugin versions are no longer pinned and :Lazy restore will not work. "
        .. "Restore it from git, or run :Lazy sync to regenerate it."
    )
    return
  end

  health.ok(("lazy-lock.json pins %d plugins"):format(vim.tbl_count(decoded)))
end

local function check_pickers()
  health.start("Search and navigation")

  check_all({
    { cmd = "fzf", what = "every picker", advice = "fzf 0.36 or newer is required" },
    { cmd = "rg", what = "grep pickers (<leader>fg, <leader>fw)" },
    { cmd = "fd", what = "project detection in project.nvim" },
    { cmd = "bat", what = "file previews in the fzf-native profile" },
  }, health.warn)

  check_all({
    { cmd = "yazi", what = "the file manager (<leader>fy)" },
    { cmd = "lazygit", what = "the git UI (<leader>gg)" },
  }, health.warn)
end

local function check_devops()
  health.start("External tools")

  -- Said the same way as the report `chroma install` and `chroma doctor` print.
  health.info("Chroma does not install or manage these. A feature that needs one says so when you use it.")

  -- Only for what is installed. An editor with no Kubernetes component used to
  -- be warned that `kubectl` was missing, and one with no Terraform had a plan
  -- directory made for it — a report about features nobody had enabled.
  local state = require("chroma.state")
  local wanted = {}
  for _, tool in ipairs({
    { component = "kubernetes", cmd = "kubectl", what = "the Kubernetes views (<leader>kk)" },
    { component = "kubernetes", cmd = "helm", what = "the Helm view inside kubectl.nvim" },
    { component = "ansible", cmd = "ansible-doc", what = "`K` on an Ansible module" },
    { component = "terraform", cmd = "terragrunt", what = "formatting terragrunt.hcl files" },
    { component = "aws", cmd = "aws", what = "the AWS profile and region switcher (<leader>Ap)" },
  }) do
    if state.is_enabled(tool.component) then
      table.insert(wanted, tool)
    end
  end

  if #wanted == 0 and not state.is_enabled("terraform") then
    health.ok("No enabled component uses an external tool")
    return
  end

  check_all(wanted, health.warn)

  if state.is_enabled("terraform") then
    M.check_terraform()
  end

  if state.is_enabled("kubernetes") and tools.have("kubectl") then
    M.check_kubeconfig()
  end
end

---Terraform's two questions: is there anything to format with, and is there
---somewhere private to write a plan.
function M.check_terraform()
  -- Called out separately: its absence has a specific, easily misdiagnosed
  -- symptom.
  local runner = tools.first({ "terraform", "tofu" })
  if runner then
    health.ok(("`%s` found — .tf files can be formatted"):format(runner))
  else
    health.warn(
      "Neither `terraform` nor `tofu` found — .tf files will not be formatted",
      "terraform-ls is not a substitute: it shells out to `terraform fmt` itself "
        .. 'and reports "Terraform (CLI) is required". See :help chroma-nvim-formatting-tf'
    )
  end

  -- A plan quotes variable values, so a directory that is not private is a
  -- refusal rather than a warning.
  local plan_dir, plan_err = require("chroma-terraform.runtime").secure_dir("chroma-terraform.nvim")
  if plan_dir then
    health.ok(("Plan files will be written to %s (private, 0700)"):format(plan_dir))
  else
    health.warn(plan_err, ":TerraformPlan will refuse rather than write a plan outside it")
  end
end

---Whether the cluster views have a kubeconfig to read.
function M.check_kubeconfig()
  do
    -- KUBECONFIG is a path LIST, not a path: kubectl merges every entry.
    local separator = vim.fn.has("win32") == 1 and ";" or ":"
    local entries = vim.env.KUBECONFIG and vim.split(vim.env.KUBECONFIG, separator, { trimempty = true })
      or { vim.fs.joinpath(vim.env.HOME, ".kube", "config") }

    local present, missing = {}, {}
    for _, entry in ipairs(entries) do
      local path = vim.fs.normalize(entry)
      table.insert(vim.uv.fs_stat(path) and present or missing, path)
    end

    if #present > 0 then
      health.ok(("kubeconfig: %s"):format(table.concat(present, ", ")))
      if #missing > 0 then
        health.warn(
          ("KUBECONFIG also lists files that do not exist: %s"):format(table.concat(missing, ", ")),
          "kubectl ignores them, but the list is probably not what you intended"
        )
      end
    else
      health.warn(
        ("No kubeconfig found (looked at %s) — the cluster views will have nothing to show"):format(
          table.concat(missing, ", ")
        ),
        "set KUBECONFIG or create ~/.kube/config"
      )
    end
  end
end

local function check_terminal()
  health.start("Terminal integration")

  if vim.env.ZELLIJ then
    health.ok("Running inside Zellij")
    health.info(
      "Zellij captures Ctrl-g/q/h/o/b/s/t/p/n and most Alt combinations before "
        .. "Neovim sees them. Plugin defaults landing on those keys are remapped "
        .. "by this config; Neovim's own Ctrl-h and Ctrl-o cannot be recovered. "
        .. "See :help chroma-nvim-zellij"
    )
  else
    health.info("Not running inside Zellij — the remaps described in :help chroma-nvim-zellij are harmless here")
  end

  -- Not a claim about the colourscheme any more. It used to say that catppuccin
  -- offsets its blue channel here, which stopped being true of every
  -- installation the moment the colourscheme became a choice.
  if vim.env.KITTY_WINDOW_ID then
    health.ok("Running inside Kitty")
  end
end

--- Which colourscheme is drawing, and whether the two documents that decide it
--- agree. Its own section for the reason safe mode has one: a theme.json that
--- cannot be read is reported once at startup, which is exactly when nobody is
--- reading messages.
local function check_theme()
  health.start("Colourscheme")

  local theme = require("chroma.theme")
  -- From the files, not the session's copy: this repository is also somebody's
  -- configuration directory.
  theme.forget()

  local catalogue, offered, err = theme.load_catalogue()
  if err then
    health.error(err, "reinstall, or restore the file from the release")
  elseif not offered then
    health.info(("No %s — a release from before the colourscheme was a choice"):format(theme.catalogue_path()))
  end

  local _, chose, choice_err = theme.load(nil, catalogue)
  if choice_err then
    health.error(choice_err, ("delete %s to go back to what the release offers by default"):format(theme.path()))
  elseif not chose then
    health.ok(("No choice at %s — the release's own default is drawing"):format(theme.path()))
  else
    health.ok(("Choice at %s"):format(theme.path()))
  end

  local drawing = theme.colorscheme()
  if vim.g.colors_name == drawing then
    health.ok(("Drawing %s (%s)"):format(theme.chosen(), drawing))
  else
    -- The one failure the documents cannot show: everything above agrees, and
    -- the plugin that draws it never loaded.
    health.warn(
      ("%s should be drawing %s, and the colorscheme is %s"):format(
        theme.chosen(),
        drawing,
        vim.g.colors_name or "not set"
      ),
      "check `:Lazy` for the colourscheme plugin, and :messages for what it said"
    )
  end
end

--- One line per component: not "is this tool here" but "is this feature
--- usable", which is what the installer asks too, from the same files.
local function check_components()
  health.start("Components")

  local contract = require("chroma.components")
  -- From the files, not the session's copy: this repository is also somebody's
  -- configuration directory.
  contract.forget()
  require("chroma.state").forget()

  local components, problems = contract.load()

  for _, problem in ipairs(problems) do
    health.error(("component contract: %s"):format(problem))
  end

  -- Safe mode is the one worth finding here: its error is printed once at
  -- startup, which is exactly when nobody is reading messages.
  local state = require("chroma.state")
  local enabled, mode = state.enabled_ids()
  if mode == state.SAFE and (#problems > 0 or components[state.CORE] == nil) then
    -- Two causes, two pieces of advice: naming the selection when the contract
    -- broke sends somebody to edit a file that is fine.
    health.error(
      ("The component contract could not be read in full, so nothing optional is running (%s)"):format(
        #enabled > 0 and table.concat(enabled, ", ") or "not even core"
      ),
      "fix the component files reported above; the selection was not the problem"
    )
  elseif mode == state.SAFE then
    health.error(
      ("%s exists but could not be read, so only core is running"):format(state.path()),
      "fix the file, or delete it to go back to running every component"
    )
  elseif mode == state.LEGACY then
    health.ok(("No selection at %s — every component is running"):format(state.path()))
  else
    health.ok(("Selection at %s — running %s"):format(state.path(), table.concat(enabled, ", ")))
  end

  for _, problem in ipairs(contract.resolve_problems(components)) do
    health.error(("component contract: %s"):format(problem))
  end

  local ids = vim.tbl_keys(components)
  table.sort(ids)

  -- Said once at the end rather than implied nine times: this checks presence,
  -- versions are `chroma doctor`'s.
  local constrained = false

  for _, id in ipairs(ids) do
    local component = components[id]
    local missing = {}

    for _, tool in ipairs(contract.tools(component)) do
      if tool.version then
        constrained = true
      end
      if tool.level == "required" and not contract.satisfied(tool) then
        table.insert(missing, table.concat(tool.names, " or "))
      end
    end

    if #missing == 0 then
      health.ok(("%s — ready"):format(component.name))
    else
      health.warn(
        ("%s — missing %s"):format(component.name, table.concat(missing, ", ")),
        ("nothing else is affected; the rest of the editor works without %s"):format(component.name)
      )
    end
  end

  if constrained then
    health.info("`ready` here means present. `chroma doctor` also checks that versions meet the contract.")
  end
end

function M.check()
  check_neovim()
  -- Its own section: folded into the one above, an editor with every API Chroma
  -- calls read as healthy while one feature refused to run.
  check_project_tasks()
  check_core()
  check_lockfile()
  check_pickers()
  check_devops()
  check_components()
  check_theme()
  check_terminal()
end

return M
