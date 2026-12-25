# ezlang

A scripting language that reads like pseudocode. For prototyping algorithms,
quick scripts, small games, and for teaching beginners. Not for serious
production software, but the interpreter itself must be reliable and stable.

The goal: think of some logic, write it close to how you'd say it, and it runs.

## Read this first, every session

1. **Read `docs/design.md` before writing or changing interpreter code.**
   It is the source of truth for the language. The user edits it directly,
   so it may have changed since the last session.
2. **Check what changed:** run `git log --oneline -10 -- docs/design.md` and
   `git diff HEAD -- docs/design.md`. If the design changed in a way that
   conflicts with existing code or with what you were about to do, point it out
   before writing code.
3. If the code and `docs/design.md` disagree, ask. Don't silently pick one.

## How we work

This is a shared project, not a vibecoded one. The user writes code too, and
must be able to maintain it alone. So:

- **Discuss before big changes.** When the user says "no edit yet", only discuss.
- **Simple code.** If it can be written plainly, write it plainly.
- **No premature abstraction.** No interfaces, generics, or helper layers until
  there is a second real use. A long, clear `switch` beats a clever pattern.
- **Comments explain why, not what.**
- **Design first.** A language change is written into `docs/design.md`, then coded.
- **Small slices.** One feature per commit, with its tests, small enough to
  read in one sitting.
- **Standard library only**, except `golang.org/x/term` (and `golang.org/x/sys`
  for Windows console setup). Ask before adding any other dependency.

## Commands

```
nix-shell              enter the dev environment (go, gopls, delve, linters)
make build             build ./ezlang
make runtimes          build ezlang for every OS into runtimes/ (for ezlang build --for ...)
make test              go test ./...
make check             gofmt + go vet + golangci-lint + tests (run before every commit)
make run FILE=x.ez     run a script
make update            regenerate expected .out files of script tests, then review the diff in git

ezlang file.ez         run a script
ezlang                 start the REPL
ezlang --tokens f.ez   print tokens with line:col
ezlang --ast f.ez      print the parsed tree
ezlang --trace f.ez    print each statement as it runs, with changed variables
ezlang --no-warnings f.ez  run without showing warnings
ezlang build f.ez      make a standalone program (--for windows|linux|mac, --arch, -o)
ezlang fmt f.ez        write a file (or every .ez file in a folder) in the one style; --check only reports
EZ_DEBUG=1             show Go stack traces on internal errors
```

REPL commands: `:tokens <code>`, `:ast <code>`, `:vars`, `:help`, `:quit`.

## Architecture

A tree-walking interpreter: text → **lexer** → tokens → **parser** → AST →
**interpreter** → output. The structure follows the book
_Writing An Interpreter In Go_ (Thorsten Ball), so the book can explain the code.

```
main.go                 CLI: run a file, debug flags, or start the REPL
repl.go                 the REPL
build.go                ezlang build: a script attached to the end of the ezlang program
fmt.go                  ezlang fmt: which files, --check
terminal*.go            terminal set-up: what it can do, Ctrl+C, Windows colors
lexer/                  tokens; every token carries line and column
ast/                    node types; every node has String() with explicit parens
parser/                 Pratt parser; collects many errors, doesn't stop at the first
  loops.go              the repeat forms
  functions.go          define, parameters, output
  data.go               list and dictionary literals, positions x[i]
  pseudocode.go         the pseudocode expressions and (p) -> functions
  failures.go           fail and attempt, and where they're allowed
  modules.go            use, and the name a module gets
  keywords.go           what each keyword is for, for the error when one is used as a name
report/                 the one error type (parser + interpreter) and its formatting
format/                 ezlang fmt: prints the tree back in the one style, checked by parsing again
check/                  checks before running: unused variables (warning), functions defined
                        twice, calls that need attempt, where attempt ... handle may go
interpreter/
  interpreter.go        eval(node, env) for each node kind
  values.go             all runtime value types
  builtin.go            the Builtin/Param structs (the public extension API) and Register
  environment.go        variables and scopes
  arguments.go          the ONE place that matches call arguments to parameters
                        (positional, named, aka aliases, defaults, duplicates, hints).
                        Used by both builtins and user functions.
  operators.go          - + * / // % ^ and comparisons: the maths and type rules
  loops.go              the repeat loops; runRounds handles round, stop and skip for all of them
  functions.go          calls (builtins and define), closures, the recursion limit
  data.go               lists and dictionaries in code: [1, 2], {"a": 1}, x[i], x[i] = v
  pseudocode.go         keep, transform, find, sort, max of, min of, sum of; (p) -> functions
  failures.go           can_fail, fail, attempt (else / handle), problem values
  modules.go            use: finding, loading (once) and reading modules
  suggest.go            "did you mean ...?" (closest name)
  builtin_<family>.go   one file per prefix family (cmd, list, dict, stack, ...)
  color.go              color names and hex for cmd_print, 24-bit or the 16 basic colors
  prompts.go            cmd_choose, cmd_confirm, cmd_ask_secret, cmd_show_table, cmd_progress
  screen.go             full-screen apps: cmd_screen_start, cmd_draw_text/box, cmd_screen_show (only what changed), the mouse
  textwidth.go          how many columns text takes in a terminal (CJK, emoji), to line things up
  keys.go               cmd_read_key and cmd_wait_key: key names, raw mode, reading in the background
  builtin_general.go    builtins without a family (copy_of, number_from)
  builtin_stack.go      stack_ and queue_ (two small families, one file)
  builtin_file.go       file_: files and folders (everything can fail)
  builtin_program.go    program_: run other programs (no shell), program_args, program_env
  builtin_web.go        web_: get, post, download, request
  web_server.go         web_serve and web_response: a small server, one request at a time
  builtin_json.go       json_: read (keeping key order) and write
  builtin_image.go      image_: the Image value, load/save, pixels, resize, shapes, image_show
  help.go               help: builtins, families, keywords, your own functions
tests/scripts/          .ez programs with expected output (the main test suite)
tests/modules/          files that tests/scripts use as modules (not run on their own)
examples/               families/ (one per builtin family), programs/, web/; see examples/README.md
editors/nvim/            Neovim (and Vim) syntax highlighting, settings, :EzlangFmt
docs/design.md          the language spec (what the language is; no progress tracking)
docs/progress.md        which slices are done, what's next, the rough plan after v1
docs/your_turn.md       small tasks for the user
```

- Builtins live inside `interpreter/` on purpose: a separate package would need
  the interpreter's value types while the interpreter imports it back, and Go
  doesn't allow import cycles.
- Output and input go through an `io.Writer` / `io.Reader` given to the
  interpreter, so tests can capture them.
- A Go panic is caught at the top level and reported as
  `internal error: this is a bug in ezlang, not your code`.

## Testing

1. Unit tests per stage: lexer (text → tokens), parser (text → `String()` of the AST).
2. Script tests: `tests/scripts/name.ez` + `name.out` (expected output, or the
   expected error message). Adding a test = writing ezlang code, then
   `make update` and reading the new `.out` to check it. Scripts whose first
   line is `-- your_turn: skip` are skipped.
3. Every builtin's help example runs as a test.
   A `name.in` file next to a script test is its typed input (for `cmd_ask`).

## Checklist: adding a builtin

1. Check `docs/design.md`: is the name, prefix family, and behavior decided?
   If not, add it there first.
2. Write it in `interpreter/builtin_<family>.go` with metadata: name, aliases,
   parameters (short name + `aka` aliases + defaults + a one-line explanation each),
   doc text, and a runnable example.
3. Verbs in prefix families change things in place (`list_add`, `list_sort`).
4. Error messages use the long, explicit parameter names and suggest a fix.
5. Add a script test in `tests/scripts/`.
6. `make check`.

## "Your turn" tasks (for the user)

The user is learning to build a language. At the end of each slice, propose 1–3
small tasks for them in `docs/your_turn.md`. A good task:

- is **the second of its kind**: Claude built the first instance of the pattern,
  the user copies and adapts it;
- has **a test that says when it's done**, written up front in
  `tests/scripts/your_turn/` (skipped until the user enables it);
- **blocks nothing** else;
- over time, **covers every stage** (lexer, parser, interpreter, builtins);
- is **small**: about 10–60 lines.

Rules:

- **The v1 core is always complete without the user.** Tasks are either
  *extras* (no deadline) or *v1 items* (deadline: end of v1; anything unclaimed
  by then, ask the user whether to implement it).
- **Never implement a task listed in `docs/your_turn.md` yourself.** If a later
  slice needs it, ask first. The user can say "take it back" anytime.
- When the user finishes a task, review it like a pull request: Go idioms,
  edge cases, and explain the why.

## Commits

One slice per commit, `make check` passing, with the slice marked done in
`docs/progress.md`. End commit messages with the
Co-Authored-By line for Claude.

## Releases

The repository is https://github.com/minkaf/ezlang (public, MIT). The test
workflow (`.github/workflows/test.yml`) runs on Linux, Windows and macOS on
every push. To make a release:

1. Set `version` in `main.go` (e.g. `0.2.0`), commit, push, and wait for the
   tests to pass on all three systems.
2. `rm -rf runtimes && make runtimes`, then
   `(cd runtimes && sha256sum ezlang-* > SHA256SUMS.txt)`.
3. `gh release create v0.2.0 runtimes/ezlang-* runtimes/SHA256SUMS.txt
   --title "ezlang 0.2.0" --notes-file notes.md`. Notes: plain text, no
   emojis; what changed, and the download table from the last release.
