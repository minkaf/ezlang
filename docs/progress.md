# Progress

What's built and what comes next. The language itself is described in
`docs/design.md`; this file only tracks the work.

## v1 slices

Each slice works end to end before the next starts: one slice per commit, with
its tests.

| #   | Slice                                                                                       | Status |
| --- | ------------------------------------------------------------------------------------------- | ------ |
| 1   | numbers, strings, `cmd_print`, comments                                                     | done   |
| 2   | variables, arithmetic, comparisons, `${}` interpolation, error format                       | done   |
| 3   | `if` / `else if` / `else`, booleans, `null`                                                 | done   |
| 4   | `repeat` (all forms), `stop` / `skip`                                                       | done   |
| 5   | `define` / `output`, arrow form, calls with and without parens, the unused-variable warning | done   |
| 6   | named arguments, `aka`, `@alias`, `with`                                                    | done   |
| 7   | lists and dictionaries                                                                      | done   |
| 8   | `data_group` and `make ... with`                                                            | done   |
| 9   | stacks and queues                                                                           | done   |
| 10  | `keep` / `transform` / `sort` / `find` / `max of` / `min of` / `sum of`                     | done   |
| 11  | error handling: `can_fail`, `fail`, `attempt`, `handle`, `attempt ... else`                 | done   |
| 12  | the full `cmd_` ANSI family, `cmd_ask`                                                      | done   |
| 13  | `help` and the REPL                                                                         | done   |

Small tasks for the user: `docs/your_turn.md`.

## After v1 (rough order)

Each step should be something actually useful that week.

1. ~~`ezlang build` (standalone executables)~~ done, also for other OSes
2. ~~`file_` and `program_`~~ done
3. ~~`ezlang fmt`~~ done
4. ~~modules (`use`)~~ done
5. ~~`web_` and `json_`~~ done (client, JSON, a small server)
6. media: ~~`image_`~~ done (load, save, pixels, resize, crop, rotate, flip, shapes, show);
   `audio_` and `video_` set aside for now (they would need ffmpeg)
7. editor support: ~~Neovim/Vim highlighting~~ done (editors/nvim); tree-sitter, LSP
8. making the families we have more complete (now): ~~`file_` metadata and
   paths~~, ~~`cmd_` interactive scripts (menus, tables, progress)~~,
   ~~`cmd_` full-screen apps (a screen to draw on, boxes, the mouse)~~
9. GUI (`window_` for games, `form_` for apps): on hold, see design.md §15
10. everything else

## Decisions to review

Made by Claude while the user was busy (since 2026-12-24). Each one is written
into design.md; overturn any of them by editing design.md and saying so.

- Decimals print rounded to 15 significant digits (`0.1 + 0.2` shows `0.3`).
  design.md §3.
- `cmd_print (1 + 2) * 3` stays an error with a hint (`name(` is always a
  call, spaces don't matter). design.md §7 rule 4.
- `else` may start the line after `}`, and `{` may go on the line after an
  `if` condition (both brace styles work). design.md §6.
- `not` binds looser than comparisons (`not a == b` is `not (a == b)`), like
  Python. design.md §3.
- Keywords are a token type each (`IF`, `ELSE`, ...), as in the book.
- Loops: `from 10 to 1` runs zero times instead of being an error; `by` must be
  positive (`down to` gives the direction); from/to/by are worked out once;
  `round` can't be assigned in a loop and is restored after it. design.md §6.
- Functions can be called above their define (defines are made first);
  defaults are worked out at each call; a bare `output` gives null; a call
  without parens is also allowed after `output` and `->`. design.md §7.
- The unused-variable warning: set somewhere, read nowhere in the program;
  loop counters and parameters are exempt; `--no-warnings` hides it. design.md §5.
- Every `aka` name of a parameter is also a variable inside the body; after
  `with`, all values must be named. design.md §7.
- `name [` with a space (at the start of a line or after `=`) is a call that
  gets a list (`cmd_print [1, 2]`), `name[` is a position. This makes `[`
  space-sensitive while `(` isn't: without it, a list could never be given to
  a call without parens. design.md §8.
- No negative positions; dictionaries keep insertion order; keys are text,
  numbers or true/false; `copy_of` is deep; `+` joins lists; `list_slice` includes
  both ends; for each goes through a snapshot. design.md §8.
- The math_ and string_ basics, with the names in design.md §10 (`math_round`
  rounds halves away from zero; `string_split` without `at` cuts at spaces).
- Data groups: fields can't be added after make; defaults per make; the type
  in errors is the group name; data groups are made before the code runs. design.md §8.
- Pseudocode expressions: `max of`/`min of` an empty list is an error; the
  short forms bind tightly (`sum of xs + 1`); `sort` + a value is always the
  pseudocode sort; they also work on text and dictionaries. design.md §9.
- Failures: `attempt` needs a call with parens; with `handle`, nothing is stored
  on failure (so handle is a whole line or after `=`); `problem` has message,
  line, function; `number_from` is the first builtin that can fail. design.md §12.
- Terminal: no styles or control codes when the output isn't a terminal;
  `cmd_move_cursor` counts from 0; `cmd_ask` at the end of input is an error
  (not a failure); `cmd_size()` gives `Size { width, height }`. design.md §10.
- `help` is contextual and also explains keywords and your own functions; the
  REPL shows the value of a value-only line and hides warnings. design.md §10, §13.
- web_: `web_get`/`web_post`/`web_download` fail on error answers; `web_request`
  doesn't (it gives the status); dictionaries are sent as JSON; 30 s timeout.
  `json_read` keeps key order; bad JSON is a failure. design.md §10.
- `attempt f() then { ... } handle problem { ... }`: `then` (a contextual word)
  runs only on success; chosen by the user over leaving it to a `can_fail`
  function. `cmd_print (1 + 2) * 3` stays an error, now with the exact fix
  (`write cmd_print((1 + 2) * 3)`). design.md §7, §12.
- image_: an image is shared like a list and its verbs change it in place
  (`copy_of` keeps the original); positions from 0; `image_get_pixel` gives hex
  text; `image_show` draws it in the terminal. design.md §10.
- The web server handles one request at a time (requests wait their turn: no
  concurrency yet); a mistake in the handler answers 500 and the server keeps
  going. design.md §10.
- Keys: `cmd_read_key()` (null if none, doesn't wait) and `cmd_wait_key()`; keys
  are text names (`"up"`, `"space"`, `"a"`); after the first, `cmd_ask` can't be
  used at a terminal (ask first, then play). design.md §10.
- Modules: `use "path.ez"` gives a name from the file name, and its things are
  reached with a dot (`my_tools.draw_board`), chosen by the user over a prefix
  because of names with `_`. Paths are from the file with the use; a module runs
  once; it can't be changed from outside; `ezlang build` packs modules in.
  design.md §7.
- `ezlang fmt`: no settings; semicolons removed; one-line blocks kept if written
  so; lists written over several lines get one item per line and a comma after
  the last; refuses (and leaves the file) unless the result parses to the same
  program. design.md §2.
- file_ and program_: everything that touches the outside world needs `attempt`;
  no shell (words split at spaces, quotes group them; or a list); a non-zero
  exit code is a failure; `program_args()`, `program_env(name)`. Also changed:
  a call without parens is now allowed after `attempt` (it was parens only).
  design.md §10, §12.
- `ezlang build`: a script attached to the end of the ezlang program; other
  OSes need `make runtimes` once (a `runtimes/` folder next to ezlang); built
  programs show no warnings; a script with errors isn't built. design.md §2.
- file_ metadata and paths: `file_info` gives `FileInfo { name, path, is_folder,
  size, modified, extension }`, with `modified` as local time text
  (`"2026-12-24 18:30:05"`, which sorts and compares in time order; no time
  type yet) and `size` 0 for folders; `file_find(folder, pattern)` searches the
  folders inside too and gives only files; path helpers (`file_name`,
  `file_extension`, `file_folder_of`, `file_join`, `file_full_path`,
  `file_current_folder`) never fail and give `/` on every OS; `.gitignore` has
  no extension; `file_delete ..., with_contents = true` for full folders.
  design.md §10.
- Angles (asked for by a user): radians, like maths books and other languages,
  with `math_radians`/`math_degrees`; `math_pi()` is a call (ezlang has no
  constants); atan2 is called `math_angle_of(x, y)`; sin, cos, tan and degrees
  round to 15 significant digits so `math_sin(math_radians(30)) == 0.5`.
  `image_draw_line` (`thickness`) and `image_draw_circle` (`filled`); shapes
  off the edge are clipped, not an error. design.md §10.
- Interactive scripts (TUI part A): `cmd_choose` gives the option (not its
  position) and collapses to "question answer"; `cmd_confirm` takes one key;
  `cmd_ask_secret` shows `*`; `cmd_ask ..., default =`. They switch to key by
  key only while they wait, and read lines when the input isn't a terminal.
  `cmd_ask` now also works after `cmd_read_key` (it was an error: "ask first,
  then play"). `cmd_show_table` takes lists of dictionaries, data or lists
  (first is the header) or a dictionary; `cmd_progress` writes only its last
  line to a file. Text width counts CJK and emoji as two columns, with a short
  built-in table (no library). design.md §10.
- Full-screen apps (TUI part B): `cmd_screen_start(mouse = false)` uses the
  alternate screen; drawing goes into a frame and `cmd_screen_show()` writes
  only the cells that changed; `cmd_clear()` empties the frame while a screen
  is on. Mouse presses are keys (`"click"`, `"right_click"`, `"middle_click"`,
  `"scroll_up"`, `"scroll_down"`; releases are skipped) and `cmd_mouse()` gives
  `Mouse { x, y }`; the mouse is off unless asked for (it stops text selection).
  Not at a terminal, `cmd_screen_show()` writes the frame as plain text, for
  tests. design.md §10.
- Scope stays as it is (functions share the program's variables), chosen by
  the user over making them local; a warning catches the accidents instead. It
  fires only when a function sets a top-level name first and then reads it
  (also for loop counters), so counters (`score = score + 1`) and flags
  (`game_over = true`) don't warn. It found real cases in class_grades.ez and
  ezsnake. design.md §5.

## Notes

- `ezlang build` works on Windows and macOS (Apple Silicon): the GitHub
  Actions workflow builds and runs a program on each. Not tested yet: a Mac
  program built on Linux and then run on a Mac.
