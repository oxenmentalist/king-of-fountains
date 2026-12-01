-- Run from the repository root: NVIM_LOG_FILE=/dev/null nvim --headless -u NONE -i NONE -l integrations/neovim/test.lua
vim.opt.runtimepath:append(vim.fn.getcwd() .. "/integrations/neovim")
local calls, notices = {}, {}
local original_jobstart, original_notify = vim.fn.jobstart, vim.notify
local path = vim.fn.tempname() .. " draft 日本語;$(literal).fountain"
local bridge
local function expect(value, message) assert(value, message) end
local function settle() vim.wait(160, function() return false end, 10) end
local function move(line)
  vim.api.nvim_win_set_cursor(0, { line, 0 })
  vim.api.nvim_exec_autocmds("CursorMoved", {})
end
local ok, failure = pcall(function()
  vim.fn.writefile({ "INT. ROOM - DAY", "", "A room.", "", "EXT. STREET - NIGHT", "", "A street." }, path)
  vim.cmd("edit " .. vim.fn.fnameescape(path))
  path = vim.api.nvim_buf_get_name(0)
  vim.fn.jobstart = function(args, opts)
    calls[#calls + 1] = args
    if opts and opts.on_exit then vim.schedule(function() opts.on_exit(100, 0) end) end
    return 100
  end
  vim.notify = function(text) if text:match("^KING OF FOUNTAINS:") then notices[#notices + 1] = text end end
  bridge = require("king_of_fountains")
  bridge.setup({ executable = "/tmp/kof with spaces", debounce_ms = 50 })
  settle()
  expect(#calls == 1, "saved Fountain buffer was not followed")
  expect(vim.deep_equal(calls[1], { "/tmp/kof with spaces", "--follow", "--line", "1", "--", path }), "arguments were not preserved: " .. vim.inspect({ calls[1], path }))

  move(3); move(5); move(7)
  settle()
  expect(#calls == 2 and calls[2][4] == "7", "cursor movement was not debounced to the latest line")
  move(7); settle()
  expect(#calls == 2, "identical cursor location was resent")

  vim.api.nvim_buf_set_lines(0, 0, 0, false, { "A new line." })
  move(2); settle()
  expect(#calls == 2, "unsaved buffer sent inaccurate source coordinates")
  vim.cmd("silent write")
  settle()
  expect(#calls == 3 and calls[3][4] == "2", "saving did not resume cursor following")

  bridge.stop(); move(5); settle()
  expect(#calls == 3, "paused integration sent a cursor update")
  bridge.follow(); settle()
  expect(#calls == 4 and calls[4][4] == "5", "explicit resume failed")
  bridge.open()
  expect(vim.deep_equal(calls[5], { "/tmp/kof with spaces", "--", path }), "open interpolated the file path")

  bridge.setup({ enabled = false }); move(3); settle()
  expect(#calls == 5, "disabled setup sent an update")
  bridge.follow(); settle()
  expect(#calls == 6, "disabled setup could not resume")

  vim.fn.jobstart = function() error("executable unavailable") end
  bridge.setup({ executable = "/missing/kof" }); settle()
  expect(#notices == 0, "automatic updates interrupted editing when kof was unavailable")
  bridge.follow(); settle()
  expect(#notices == 1 and notices[1]:match("could not start kof"), "explicit follow did not explain a missing executable")

  vim.cmd("enew")
  vim.api.nvim_buf_set_lines(0, 0, -1, false, { "An unsaved buffer" })
  bridge.follow(); settle()
  expect(#calls == 6 and #notices == 2, "unsaved buffer was not explained: " .. vim.inspect({ calls = calls, notices = notices }))
end)
if bridge then bridge.stop() end
vim.fn.jobstart, vim.notify = original_jobstart, original_notify
vim.fn.delete(path)
if not ok then
  io.stderr:write(tostring(failure) .. "\n")
  vim.cmd("cquit 1")
else
  print("Neovim bridge checks passed")
  vim.cmd("qa!")
end
