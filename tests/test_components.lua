-- The component contract: the one interface the Lua configuration and the Go
-- CLI share. These cases guard both the files this repository ships and the
-- reader that both sides model.

local new_set = MiniTest.new_set
local eq = MiniTest.expect.equality

local components = require("chroma.components")

local T = new_set()

-- ---------------------------------------------------------------------------
-- What this repository actually ships

T["shipped"] = new_set()

T["shipped"]["every file is valid and unique"] = function()
  local loaded, problems = components.load()
  eq(problems, {})
  -- A contract with nothing in it would satisfy every other case here.
  eq(vim.tbl_count(loaded) > 0, true)
  eq(loaded.core ~= nil, true)
end

T["shipped"]["resolves: no unknown dependency, no cycle"] = function()
  local loaded = components.load()
  eq(components.resolve_problems(loaded), {})
end

-- Everything a component claims on the Neovim side has to exist somewhere, or
-- enabling the component installs a name and nothing happens.
T["shipped"]["names modules that can be required"] = function()
  local loaded = components.load()
  local missing = {}

  for id, component in pairs(loaded) do
    for _, module in ipairs(component.nvim.modules or {}) do
      if not pcall(require, module) then
        table.insert(missing, ("%s: %s"):format(id, module))
      end
    end
  end

  eq(missing, {})
end

T["shipped"]["names plugins the lockfile pins"] = function()
  local root = vim.fn.fnamemodify(vim.fn.resolve(debug.getinfo(1, "S").source:sub(2)), ":p:h:h")
  local lockfile = vim.json.decode(table.concat(vim.fn.readfile(vim.fs.joinpath(root, "lazy-lock.json")), "\n"))

  local missing = {}
  for id, component in pairs(components.load()) do
    for _, plugin in ipairs(component.nvim.plugins or {}) do
      if lockfile[plugin] == nil then
        table.insert(missing, ("%s: %s"):format(id, plugin))
      end
    end
  end

  eq(missing, {})
end

-- And the wider question, which the case above cannot ask: every plugin any
-- spec names, whoever contributes it, is pinned. A lockfile written by an
-- editor running a narrow selection leaves out what that selection disabled —
-- reproduced once, it dropped a pin and nothing noticed. The release gate runs
-- this suite, so an incomplete lockfile cannot be released even when committed.
T["shipped"]["every plugin a spec names is pinned by the lockfile"] = function()
  local root = vim.fn.fnamemodify(vim.fn.resolve(debug.getinfo(1, "S").source:sub(2)), ":p:h:h")
  local lockfile = vim.json.decode(table.concat(vim.fn.readfile(vim.fs.joinpath(root, "lazy-lock.json")), "\n"))

  ---What lazy.nvim calls a spec: its `name`, or the repository part of its source.
  local function called(spec)
    if type(spec) == "string" then
      return spec:match("([^/]+)$")
    end
    return spec.name or (type(spec[1]) == "string" and spec[1]:match("([^/]+)$")) or nil
  end

  local named, files = {}, 0
  local function collect(spec)
    local name = called(spec)
    if name then
      named[name] = true
    end
    if type(spec) == "table" then
      local dependencies = spec.dependencies
      if type(dependencies) == "string" then
        dependencies = { dependencies }
      end
      for _, dependency in ipairs(dependencies or {}) do
        collect(dependency)
      end
    end
  end

  for _, path in ipairs(vim.fn.glob(vim.fs.joinpath(root, "lua", "plugins", "*.lua"), false, true)) do
    files = files + 1
    local module = "plugins." .. vim.fn.fnamemodify(path, ":t:r")
    for _, spec in ipairs(require(module)) do
      collect(spec)
    end
  end

  -- Found something to check, or this passes for nothing.
  eq(files > 5, true)
  eq(vim.tbl_count(named) > 25, true)

  local missing = {}
  for name in pairs(named) do
    if lockfile[name] == nil then
      table.insert(missing, name)
    end
  end
  table.sort(missing)

  eq(missing, {})
end

-- A server or Mason package a component asks for, that nothing pins, would be
-- enabled and never installed.
--
-- This reads what the specs produce rather than how they are written. The
-- earlier version scraped `"name@version"` out of the source text, which made
-- it a test of spelling: when the tool installer's pins had to become
-- `{ name, version = ... }` — because that plugin does not parse the string
-- form, and had therefore never installed anything — the scrape stopped
-- finding them and the layer looked broken while it was being fixed.
T["shipped"]["names servers and packages the LSP layer pins"] = function()
  -- Everything enabled, so every pin is in the lists: an empty XDG means no
  -- selection, which means legacy.
  local saved = vim.env.XDG_CONFIG_HOME
  vim.env.XDG_CONFIG_HOME = vim.fn.tempname()
  require("chroma.state").forget()
  package.loaded["plugins.lsp"] = nil

  local pinned = {}
  local ok, err = pcall(function()
    for _, entry in ipairs(require("plugins.lsp")) do
      if type(entry.opts) == "function" then
        for _, item in ipairs(entry.opts().ensure_installed or {}) do
          -- mason-lspconfig takes "name@version"; mason-tool-installer takes
          -- { name, version = "..." }. Both are pins, in the form each plugin
          -- documents.
          if type(item) == "table" then
            pinned[item[1]] = true
          else
            pinned[item:match("^([^@]+)")] = true
          end
        end
      end
    end
  end)

  vim.env.XDG_CONFIG_HOME = saved
  require("chroma.state").forget()
  package.loaded["plugins.lsp"] = nil
  assert(ok, err)

  local missing = {}
  for id, component in pairs(components.load()) do
    for _, kind in ipairs({ "servers", "mason" }) do
      for _, name in ipairs(component.nvim[kind] or {}) do
        if not pinned[name] then
          table.insert(missing, ("%s: %s (%s)"):format(id, name, kind))
        end
      end
    end
  end

  eq(missing, {})
end

-- A formatter a component contributes that the formatting layer never mentions
-- is a component paying for something nothing switches on — and, the other way
-- round, the layer gates on these names, so a typo here silently formats
-- nothing while every stubbed case still passes.
T["shipped"]["names formatters the formatting layer gates on"] = function()
  local root = vim.fn.fnamemodify(vim.fn.resolve(debug.getinfo(1, "S").source:sub(2)), ":p:h:h")
  local source = table.concat(vim.fn.readfile(vim.fs.joinpath(root, "lua", "plugins", "formatting.lua")), "\n")

  local missing = {}
  for id, component in pairs(components.load()) do
    for _, formatter in ipairs(component.nvim.formatters or {}) do
      if not source:find(('"%s"'):format(formatter), 1, true) then
        table.insert(missing, ("%s: %s"):format(id, formatter))
      end
    end
  end

  eq(missing, {})
end

-- The contract carries logical names; the registry owns what they mean. A name
-- with no entry is dropped at runtime, which is the quietest possible failure:
-- a component switched on, a schema never applied, and nothing said.
T["shipped"]["names schemas the registry can resolve"] = function()
  local known = require("chroma.schemas").KNOWN

  local missing = {}
  for id, component in pairs(components.load()) do
    for _, schema in ipairs(component.nvim.schemas or {}) do
      if known[schema] == nil then
        table.insert(missing, ("%s: %s"):format(id, schema))
      end
    end
  end

  eq(missing, {})
end

-- And the registry resolves to something usable rather than to a name that only
-- looks right: a URL, and at least one pattern to apply it to.
T["shipped"]["every registered schema resolves to a url and patterns"] = function()
  for name, resolve in pairs(require("chroma.schemas").KNOWN) do
    local schema = resolve()
    eq({ name, type(schema.url) }, { name, "string" })
    eq({ name, schema.url:find("^https://") ~= nil }, { name, true })
    eq({ name, #schema.files > 0 }, { name, true })
  end
end

-- Every tool is a name the installer will look for, so a typo is a tool that
-- can never be satisfied and a component that can never be complete.
T["shipped"]["every tool names something to look for"] = function()
  local loaded = components.load()
  local broken = {}

  for id, component in pairs(loaded) do
    for _, level in ipairs({ "required", "recommended", "optional" }) do
      for _, tool in ipairs(component.tools[level]) do
        local names = tool.any or (tool.id and { tool.id })
        if not names or #names == 0 then
          table.insert(broken, ("%s: a %s tool has neither id nor any"):format(id, level))
        elseif not tool.reason or tool.reason == "" then
          table.insert(broken, ("%s: %s has no reason"):format(id, table.concat(names, "|")))
        end
      end
    end
  end

  eq(broken, {})
end

-- ---------------------------------------------------------------------------
-- The reader, against contracts this repository does not ship

T["reader"] = new_set()

---Runs `fn` with `components/` pointed at a throwaway directory holding `files`.
---@param files table<string, string>
---@param fn function
local function with_contract(files, fn)
  local dir = vim.fn.tempname()
  vim.fn.mkdir(vim.fs.joinpath(dir, "components"), "p")
  for name, contents in pairs(files) do
    vim.fn.writefile(vim.split(contents, "\n"), vim.fs.joinpath(dir, "components", name))
  end

  -- The module resolves its directory from its own path, so a copy of it in the
  -- throwaway tree reads that tree's components.
  vim.fn.mkdir(vim.fs.joinpath(dir, "lua", "chroma"), "p")
  local source =
    vim.fn.fnamemodify(vim.fn.resolve(vim.api.nvim_get_runtime_file("lua/chroma/components.lua", false)[1]), ":p")
  vim.fn.writefile(vim.fn.readfile(source), vim.fs.joinpath(dir, "lua", "chroma", "components.lua"))

  local loaded = loadfile(vim.fs.joinpath(dir, "lua", "chroma", "components.lua"))()
  local ok, err = pcall(fn, loaded)
  vim.fn.delete(dir, "rf")
  assert(ok, err)
end

-- ---------------------------------------------------------------------------
-- The corpus both readers are held to
--
-- The state document has had one of these since it was introduced, and the
-- component contract — the older and more load-bearing of the two — did not.
-- Every file under fixtures/component-contract is read by this and by
-- cli/internal/component's TestCorpus, so "Go refuses, Lua raises" is a failing
-- test rather than something found on somebody's machine.

---@param kind string
---@return table<string, string> contents by file name
local function contract_corpus(kind)
  local here = vim.fn.fnamemodify(vim.fn.resolve(debug.getinfo(1, "S").source:sub(2)), ":p:h")
  local dir = vim.fs.joinpath(here, "fixtures", "component-contract", kind)

  local files = {}
  for name, filetype in vim.fs.dir(dir) do
    if filetype == "file" then
      files[name] = table.concat(vim.fn.readfile(vim.fs.joinpath(dir, name)), "\n")
    end
  end
  return files
end

T["reader"]["refuses every invalid fixture, and raises on none of them"] = function()
  local files = contract_corpus("invalid")
  eq(vim.tbl_count(files) > 0, true)

  for name, contents in pairs(files) do
    -- One at a time: a reader that gave up on the first bad file would look
    -- perfectly correct against a directory holding all of them.
    with_contract({ [name] = contents }, function(module)
      -- The load itself must return rather than raise. pcall is the assertion.
      local ok, loaded, problems = pcall(module.load)
      eq({ name, ok }, { name, true })
      eq({ name, vim.tbl_count(loaded) }, { name, 0 })
      eq({ name, #problems }, { name, 1 })
    end)
  end
end

T["reader"]["accepts every valid fixture"] = function()
  local files = contract_corpus("valid")
  eq(vim.tbl_count(files) > 0, true)

  with_contract(files, function(module)
    local loaded, problems = module.load()
    eq(problems, {})
    eq(vim.tbl_count(loaded), vim.tbl_count(files))
    eq(module.resolve_problems(loaded), {})
  end)
end

T["reader"]["reports a file that is not JSON"] = function()
  with_contract({ ["broken.json"] = "{ not json" }, function(module)
    local loaded, problems = module.load()
    eq(loaded, {})
    eq(#problems, 1)
    eq(problems[1]:find("is not valid JSON") ~= nil, true)
  end)
end

-- The version exists to make a mismatch loud. Reading a newer component as
-- though the difference did not matter is the failure it is there to prevent.
T["reader"]["refuses a contract version it does not understand"] = function()
  with_contract({
    ["future.json"] = '{ "contract": 99, "id": "future", "requires": [] }',
  }, function(module)
    local loaded, problems = module.load()
    eq(loaded, {})
    eq(#problems, 1)
    eq(problems[1]:find("declares contract 99") ~= nil, true)
  end)
end

-- `require` for `requires` decodes cleanly and leaves the component with no
-- dependencies at all. A contract that decides what gets installed cannot have
-- a typo that means "install less than asked".
T["reader"]["refuses a field it does not know"] = function()
  with_contract({
    ["typo.json"] = '{ "contract": 5, "id": "typo", "require": ["core"] }',
  }, function(module)
    local loaded, problems = module.load()
    eq(loaded, {})
    eq(#problems, 1)
    eq(problems[1]:find("unknown field") ~= nil, true)
  end)
end

T["reader"]["refuses an unknown field inside a tool"] = function()
  with_contract({
    ["deep.json"] = '{ "contract": 5, "id": "deep", "tools": { "required": [ { "id": "x", "reason": "y", "min": "1.0" } ] } }',
  }, function(module)
    local _, problems = module.load()
    eq(#problems, 1)
    eq(problems[1]:find("unknown field") ~= nil, true)
  end)
end

-- With both set the reader picks one and drops the other in silence.
T["reader"]["refuses a tool with both id and any"] = function()
  with_contract({
    ["both.json"] = '{ "contract": 5, "id": "both", "tools": { "required": [ { "id": "x", "any": ["y"], "reason": "z" } ] } }',
  }, function(module)
    local _, problems = module.load()
    eq(#problems, 1)
    eq(problems[1]:find("both id and any") ~= nil, true)
  end)
end

T["reader"]["refuses a tool with neither, and one with no reason"] = function()
  with_contract({
    ["neither.json"] = '{ "contract": 5, "id": "neither", "tools": { "required": [ { "reason": "z" } ] } }',
  }, function(module)
    local _, problems = module.load()
    eq(#problems, 1)
    eq(problems[1]:find("neither id nor any") ~= nil, true)
  end)

  with_contract({
    ["silent.json"] = '{ "contract": 5, "id": "silent", "tools": { "required": [ { "id": "x" } ] } }',
  }, function(module)
    local _, problems = module.load()
    eq(#problems, 1)
    eq(problems[1]:find("no reason") ~= nil, true)
  end)
end

-- Refused in both directions, and this is the direction that matters for a
-- strict contract: contract 3 knew no `formatters`, so a reader that accepted
-- a 3 would read a Terraform component as one that contributes no formatter and
-- silently format nothing. Older is not "compatible, minus the new bits".
T["reader"]["refuses a document written for an older contract"] = function()
  with_contract({
    ["old.json"] = '{ "contract": 3, "id": "old" }',
  }, function(module)
    local _, problems = module.load()
    eq(#problems, 1)
    eq(problems[1]:find("declares contract 3") ~= nil, true)
  end)
end

T["reader"]["refuses a version that says two things or nothing"] = function()
  local cases = {
    -- Contract 5 has no `exact`: the schema cannot express "pin the
    -- user's tool to one release", which is the point of removing it.
    { json = '{ "exact": "1.2" }', expect = "unknown field" },
    { json = "{}", expect = "says nothing" },
    { json = '{ "min": "2.0", "max": "1.0" }', expect = "above max" },
    { json = '{ "min": "latest" }', expect = "not a version" },
    { json = '{ "minimum": "1.0" }', expect = "unknown field" },
  }

  for _, case in ipairs(cases) do
    with_contract({
      ["v.json"] = ('{ "contract": 5, "id": "v", "tools": { "required": [ { "id": "x", "reason": "y", "version": %s } ] } }'):format(
        case.json
      ),
    }, function(module)
      local _, problems = module.load()
      eq({ case.json, #problems }, { case.json, 1 })
      eq({ case.json, problems[1]:find(case.expect, 1, true) ~= nil }, { case.json, true })
    end)
  end
end

T["reader"]["compares versions the way the Go reader does"] = function()
  local c = require("chroma.components")
  eq(c.compare_versions("1.2.3", "1.2.3"), 0)
  eq(c.compare_versions("1.2", "1.2.0"), 0)
  eq(c.compare_versions("v2.19", "2.19"), 0)
  eq(c.compare_versions("0.26.1", "0.26.9"), -1)
  eq(c.compare_versions("1.10", "1.9"), 1)
  eq(c.compare_versions("2.0.0-rc1", "2.0.0"), 0)

  eq(c.looks_like_version("0.26.1"), true)
  eq(c.looks_like_version("v1.14.3"), true)
  eq(c.looks_like_version("latest"), false)
  eq(c.looks_like_version(""), false)
end

T["reader"]["reports two components claiming one id"] = function()
  local one = '{ "contract": 5, "id": "same", "requires": [] }'
  with_contract({ ["a.json"] = one, ["b.json"] = one }, function(module)
    local loaded, problems = module.load()
    eq(vim.tbl_count(loaded), 1)
    eq(#problems, 1)
    eq(problems[1]:find("already declared") ~= nil, true)
  end)
end

T["reader"]["reports a dependency that is not declared"] = function()
  with_contract({
    ["orphan.json"] = '{ "contract": 5, "id": "orphan", "requires": ["nothing"] }',
  }, function(module)
    local problems = module.resolve_problems(module.load())
    eq(#problems, 1)
    eq(problems[1]:find('requires "nothing"') ~= nil, true)
  end)
end

-- A cycle is an installation plan with no first step, and nothing else in the
-- resolver would notice: every dependency in one exists.
T["reader"]["reports a dependency cycle"] = function()
  with_contract({
    ["a.json"] = '{ "contract": 5, "id": "a", "requires": ["b"] }',
    ["b.json"] = '{ "contract": 5, "id": "b", "requires": ["a"] }',
  }, function(module)
    local problems = module.resolve_problems(module.load())
    eq(#problems > 0, true)
    eq(problems[1]:find("cycle") ~= nil, true)
  end)
end

T["reader"]["accepts a component that reaches core through another"] = function()
  with_contract({
    ["core.json"] = '{ "contract": 5, "id": "core", "requires": [] }',
    ["mid.json"] = '{ "contract": 5, "id": "mid", "requires": ["core"] }',
    ["leaf.json"] = '{ "contract": 5, "id": "leaf", "requires": ["mid", "core"] }',
  }, function(module)
    -- A diamond is not a cycle, and a resolver that cannot tell them apart
    -- refuses perfectly ordinary contracts.
    eq(module.resolve_problems(module.load()), {})
  end)
end

-- ---------------------------------------------------------------------------
-- Tools

T["tools"] = new_set()

T["tools"]["flattens the levels in order"] = function()
  local loaded = components.load()
  local tools = components.tools(loaded.core)
  eq(#tools > 0, true)
  eq(tools[1].level, "required")

  local seen = {}
  for _, tool in ipairs(tools) do
    seen[tool.level] = true
  end
  eq(seen.required, true)
end

T["tools"]["an alternative is satisfied by either name"] = function()
  eq(components.satisfied({ names = { "definitely-not-a-real-binary", "sh" } }), true)
  eq(components.satisfied({ names = { "definitely-not-a-real-binary" } }), false)
end

return T
