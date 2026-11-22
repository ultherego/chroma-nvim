-- Whether a project's ansible.cfg has been trusted, asked of Neovim's own trust
-- database: the one `:trust` writes and `'exrc'` reads.
--
-- An ansible.cfg is not data. `vault_password_file` may name a program, and
-- ansible runs it; so a repository that ships one decides what runs on the
-- machine of whoever opens a file in it. Ansible itself only reads the one in
-- the directory it is started from — it is this plugin that looks upward for
-- it, on opening a file, which is why the question is asked here.

local M = {}

---Where Neovim keeps its decisions. Measured on 0.12: one entry per line, a
---token, a space and the path; the token is the `sha256` of the contents a
---decision was taken for, or `!` for a denial.
---@return string
local function database()
  return vim.fs.joinpath(vim.fn.stdpath("state"), "trust")
end

---The decision recorded for a path, if the database can be read.
---@param path string a real path
---@return string|nil token
local function recorded(path)
  local file = io.open(database(), "r")
  if not file then
    return nil
  end
  local blob = file:read("*a")
  file:close()

  for line in vim.gsplit(blob or "", "\n") do
    local token, decided = line:match("^(%S+) (.+)$")
    if decided == path then
      return token
    end
  end
  return nil
end

---What Neovim's trust database says about a file.
---
---`unknown` covers everything that is not a clear yes or a clear no, a database
---that cannot be read included: the caller asks, which is the safe reading of
---not knowing.
---@param path string
---@return "trusted"|"denied"|"unknown"
function M.state(path)
  local real = vim.uv.fs_realpath(path)
  if not real then
    return "unknown"
  end

  local token = recorded(real)
  if token == "!" then
    return "denied"
  end
  if token == nil then
    return "unknown"
  end

  local file = io.open(real, "rb")
  if not file then
    return "unknown"
  end
  local bytes = file:read("*a")
  file:close()

  -- A decision is about contents. An ansible.cfg edited since it was trusted
  -- is a different ansible.cfg.
  return token == vim.fn.sha256(bytes or "") and "trusted" or "unknown"
end

---Records that a file is trusted, the way `:trust` does.
---@param path string
---@return boolean ok, string|nil problem
function M.allow(path)
  local ok, done, said = pcall(vim.secure.trust, { action = "allow", path = path })
  if not ok then
    return false, tostring(done)
  end
  if not done then
    return false, said
  end
  return true, nil
end

return M
