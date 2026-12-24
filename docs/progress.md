# Progress

What's built and what comes next. The language itself is described in
`docs/design.md`; this file only tracks the work.

## v1 slices

Each slice works end to end before the next starts: one slice per commit, with
its tests.

| #   | Slice                                                                 | Status |
| --- | --------------------------------------------------------------------- | ------ |
| 1   | numbers, strings, `cmd_print`, comments                               | done   |
| 2   | variables, arithmetic, comparisons, `${}` interpolation, error format | next   |
| 3   | `if` / `else if` / `else`, booleans, `null`                           |        |
| 4   | `repeat` (all forms), `stop` / `skip`                                 |        |
| 5   | `define` / `output`, arrow form, calls with and without parens        |        |
| 6   | named arguments, `aka`, `@alias`, `with`                              |        |
| 7   | lists and dictionaries                                                |        |
| 8   | `data_group` and `make ... with`                                      |        |
| 9   | stacks and queues                                                     |        |
| 10  | `keep` / `transform` / `sort` / `find` / `max of` / `min of` / `sum of` |        |
| 11  | error handling: `can_fail`, `fail`, `attempt`, `handle`, `attempt ... else` |   |
| 12  | the full `cmd_` ANSI family, `cmd_ask`                                |        |
| 13  | `help` and the REPL                                                   |        |

Small tasks for the user: `docs/your_turn.md`.

## After v1 (rough order)

Each step should be something actually useful that week.

1. `ezlang build` (standalone executables)
2. `file_` and `program_`
3. `ezlang fmt`
4. modules (`use`)
5. `web_`
6. editor support (highlighting, LSP)
7. GUI (`window_`)
8. everything else
