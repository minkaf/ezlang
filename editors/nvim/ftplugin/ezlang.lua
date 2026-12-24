-- Settings for ezlang files: the style that ezlang fmt uses.
vim.bo.commentstring = "-- %s"
vim.bo.comments = ":--"
vim.bo.expandtab = true
vim.bo.shiftwidth = 4
vim.bo.tabstop = 4
vim.bo.softtabstop = 4
vim.bo.smartindent = true -- indent after {, back on }

-- :EzlangFmt writes the file in the one ezlang style (ezlang fmt), then
-- reloads it. It needs ezlang on the PATH.
vim.api.nvim_buf_create_user_command(0, "EzlangFmt", function()
  vim.cmd("silent write")
  local file = vim.api.nvim_buf_get_name(0)
  local result = vim.system({ "ezlang", "fmt", file }, { text = true }):wait()
  if result.code ~= 0 then
    vim.notify(result.stderr ~= "" and result.stderr or result.stdout, vim.log.levels.ERROR)
    return
  end
  vim.cmd("silent edit!")
end, { desc = "Format this file with ezlang fmt" })

vim.b.undo_ftplugin = "setlocal commentstring< comments< expandtab< shiftwidth< tabstop< softtabstop< smartindent<"
  .. " | delcommand -buffer EzlangFmt"

-- A new colorscheme clears every highlight color, including the gray of
-- ezlang comments (syntax/ezlang.vim), so it's set again after each one.
-- "default" keeps a color you chose yourself.
vim.api.nvim_create_autocmd("ColorScheme", {
  group = vim.api.nvim_create_augroup("ezlang_comment_color", { clear = true }),
  callback = function()
    vim.api.nvim_set_hl(0, "ezlangComment", { fg = "#7f848e", ctermfg = 244, default = true })
  end,
})
