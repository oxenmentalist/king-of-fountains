# Follow a scene from Neovim

KING OF FOUNTAINS can follow the scene containing Neovim's cursor while you keep
editing in your terminal. Cursor updates move an already-open screenplay and
never activate the viewer or open another window. The viewer's **View → Follow
Neovim** toggle pauses or resumes following for that document.

Build or install `kof`, then add the repository's integration directory to your
Neovim runtime path in `init.lua`:

```lua
vim.opt.runtimepath:append("/absolute/path/to/king-of-fountains/integrations/neovim")
require("king_of_fountains").setup({
  executable = vim.fn.expand("~/.local/bin/kof"),
  debounce_ms = 80,
})
```

Use the full path to `build/kof` instead if you have not run `make install`. You
can also copy `integrations/neovim/lua/king_of_fountains.lua` into your Neovim
configuration's `lua/` directory and omit the runtime-path line. There are no
plugin-manager or third-party Lua dependencies. The module uses Neovim's built-in
asynchronous job API and supports Neovim 0.9 or newer.

1. Save a `.fountain` file, or a file with Neovim's `fountain` filetype.
2. Run `:KofOpen` once to open the saved screenplay in the viewer.
3. Move the cursor between scenes. Following begins with the next cursor event;
   `:KofFollow` sends the current location immediately after the debounce delay
   and reports connection errors.

`:KofFollowStop` stops sending cursor positions. `:KofFollow` resumes. Set
`enabled = false` in `setup()` to start with automatic following disabled.

The viewer renders saved files. The integration therefore pauses updates while
the current buffer has unsaved changes; saving resumes following at the current
cursor line. Cursor movement inside one scene keeps the reading position stable.
The integration does not send buffer contents, rewrite files, or connect to a
network service. Use the outline in the viewer to browse independently, or turn
off **Follow Neovim** while comparing another scene.

## Command-line bridge

Other editor integrations can use:

```sh
kof --follow --line 42 -- "/absolute/path/to/My Draft.fountain"
```

The line is one-based and must be between 1 and 150,000. The command returns an
error if the viewer is not running or the document is not open. It does not
launch the app; `kof path.fountain` remains the command for opening a document.
Paths containing spaces, Unicode, punctuation, or leading dashes are passed as
arguments without shell interpolation.

The bridge is a bounded local Unix socket in a directory accessible only to the
current user: `/tmp/king-of-fountains-UID/`. One viewer process owns the listener;
additional instances cannot replace it. The socket is removed on orderly exit;
a later launch recovers a stale socket after a crash. The private directory and
small lock file remain for safe coordination. If a manually launched second
viewer cannot receive updates, quit the other instance and relaunch the viewer
you intend to use.

## Integration checks

```sh
go test ./internal/follow ./internal/app ./cmd/kof
NVIM_LOG_FILE=/dev/null nvim --headless -u NONE -i NONE -l integrations/neovim/test.lua
```

The headless check runs against a temporary saved buffer and replaces job
launching with an argument recorder, verifying debounce, saved-file gating,
pause/resume, and exact argument passing. Native scene navigation is exercised by
`make check`.
