-- Optional bridge to KING OF FOUNTAINS. Add integrations/neovim to runtimepath.
local M = {}
local timer, job, pending, last, generation = nil, nil, nil, nil, 0
local enabled = true
local executable, delay = "kof", 80

local function location()
  local buffer = vim.api.nvim_get_current_buf()
  local path = vim.api.nvim_buf_get_name(buffer)
  if path == "" or vim.bo[buffer].buftype ~= "" or vim.bo[buffer].modified then return nil end
  if vim.bo[buffer].filetype ~= "fountain" and not path:lower():match("%.fountain$") then return nil end
  if vim.fn.filereadable(path) ~= 1 then return nil end
  return { path = path, line = vim.api.nvim_win_get_cursor(0)[1] }
end

local function notify(text)
  vim.notify("KING OF FOUNTAINS: " .. text, vim.log.levels.WARN)
end

local send
send = function()
  if not enabled or job or not pending then return end
  local item = pending
  pending = nil
  local current = location()
  if not current or current.path ~= item.path or current.line ~= item.line then return end
  local key = item.path .. "\0" .. item.line
  if key == last and not item.report then return end
  local serial, errors = generation, {}
  local started, id = pcall(vim.fn.jobstart, { executable, "--follow", "--line", tostring(item.line), "--", item.path }, {
    stderr_buffered = true,
    on_stderr = function(_, lines)
      for _, line in ipairs(lines) do if line ~= "" then errors[#errors + 1] = line end end
    end,
    on_exit = function(_, code)
      vim.schedule(function()
        if serial ~= generation then return end
        job = nil
        if code == 0 then last = key
        elseif item.report then notify(#errors > 0 and table.concat(errors, " ") or "could not send the cursor location (exit " .. code .. ")") end
        send()
      end)
    end,
  })
  if started and id > 0 then job = id
  elseif item.report then notify("could not start kof; set executable in setup() to its full path") end
end

local function schedule(report)
  if not enabled then return end
  pending = location()
  if not pending then return end
  pending.report = report or false
  timer:stop()
  timer:start(delay, 0, vim.schedule_wrap(send))
end

function M.stop()
  enabled, pending, last = false, nil, nil
  generation = generation + 1
  if timer then timer:stop() end
  if job then vim.fn.jobstop(job); job = nil end
end

function M.follow()
  enabled = true
  if not location() then
    notify("save the current Fountain buffer before following its scene")
    return
  end
  schedule(true)
end

function M.open()
  local current = location()
  if not current then notify("save the current Fountain buffer before opening it"); return end
  local started, id = pcall(vim.fn.jobstart, { executable, "--", current.path })
  if not started or id <= 0 then notify("could not start kof; set executable in setup() to its full path") end
end

function M.setup(opts)
  opts = opts or {}
  M.stop()
  if timer then timer:close() end
  executable = opts.executable or "kof"
  delay = math.max(20, tonumber(opts.debounce_ms) or 80)
  enabled = opts.enabled ~= false
  timer = (vim.uv or vim.loop).new_timer()
  local group = vim.api.nvim_create_augroup("KingOfFountains", { clear = true })
  vim.api.nvim_create_autocmd({ "CursorMoved", "CursorMovedI", "BufEnter", "BufWritePost" }, {
    group = group, callback = function() schedule(false) end,
  })
  vim.api.nvim_create_autocmd("BufLeave", {
    group = group, callback = function() timer:stop(); pending = nil; last = nil end,
  })
  vim.api.nvim_create_autocmd("VimLeavePre", { group = group, callback = M.stop })
  vim.api.nvim_create_user_command("KofOpen", M.open, { desc = "Open the saved Fountain file in KING OF FOUNTAINS", force = true })
  vim.api.nvim_create_user_command("KofFollow", M.follow, { desc = "Follow the current saved Fountain scene", force = true })
  vim.api.nvim_create_user_command("KofFollowStop", M.stop, { desc = "Stop sending Fountain cursor positions", force = true })
  schedule(false)
end

return M
