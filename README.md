# ezlang

A scripting language that reads like pseudocode. For prototyping algorithms,
quick scripts, small terminal games, and for learning to program.

> [!IMPORTANT]
> LLM is used during writing this project. Why am I writing this note? To
> justify my ego and protect my pride. So, I have some basics knowledge in
> language writing. But not completely. So obviously, I wanted to learn. But i
> wanted to learn by making hedious thing that I can potentially learn some
> pattern from, and rewrite some other part myself. I do want to make this
> programming language somewhat reliable and stable though. Because I do love
> the idea of this programming language. But then again, I should probably call
> it scripting language.

## What it looks like

```
data_group Person {
    name
    age
}

people = [
    make Person with name = "Ana", age = 20,
    make Person with name = "Bo", age = 15,
]

adults = keep each person in people where person.age >= 18
cmd_print "Adults: ${list_join(transform each p in adults into p.name, between = ", ")}"

repeat for each person in people {
    if person.age < 18 {
        cmd_print "${person.name} is too young", color = "yellow"
    }
}

age = attempt number_from(cmd_ask("How old are you?")) else 0
cmd_print "Next year you'll be ${age + 1}"
```

Errors point at the code and say how to fix it:

```
error on line 2:
    cmd_print "Age: " + age
              ^^^^^^^^^^^^^
+ needs two numbers or two strings, but got a string and a number
hint: to put it into the text, write "Age: ${age}"
```

## Install

Download `ezlang` for your system from the
[Releases](https://github.com/minkaf/ezlang/releases) page, rename it to
`ezlang` (`ezlang.exe` on Windows), and put it somewhere on your `PATH`.

Or build it from source (needs Go 1.27):

```
go build -o ezlang .
```

## Use

```
ezlang game.ez                    run a script
ezlang                            the REPL: type code, see what it does
ezlang build game.ez              make a program that runs without ezlang
ezlang build game.ez --for windows
ezlang fmt game.ez                write it in the one ezlang style
ezlang --trace game.ez            show each line as it runs
ezlang --version
```

Inside ezlang, `help` explains everything, with examples that run:

```
help                 what there is
help cmd_print       one builtin
help list            a family of builtins (list_add, list_size, ...)
help repeat          a keyword
```

## Editor support

Neovim: [editors/nvim](editors/nvim) has syntax highlighting, `--` comments,
the 4-space style, and `:EzlangFmt` (runs `ezlang fmt` on the file). Add the
folder to Neovim, for example with lazy.nvim:

```lua
{ dir = "/path/to/ezlang/editors/nvim" }
```

or without a plugin manager, in `init.lua`:

```lua
vim.opt.runtimepath:append("/path/to/ezlang/editors/nvim")
```

It also works in Vim (only `:EzlangFmt` and the settings need Neovim).

## Learn more

- [examples/](examples/): small complete programs (fizzbuzz, a guessing game,
  a maze solver, a word counter, ...). `examples/shapes.ez`
  shows how to split code over files with `use`, and
  `examples/picture.ez` draws a picture pixel by pixel (and saves it),
  `examples/photo_tools.ez` makes versions of a picture side by side, and
  `examples/web/` has a small web app (`notes.ez`), a link checker and a GitHub
  repository viewer
- [docs/design.md](docs/design.md): the whole language, every decision with
  its reason
- [docs/progress.md](docs/progress.md): what's done and what comes next

## Working on ezlang

The code is a tree-walking interpreter in Go, built like the one in the book
_Writing An Interpreter In Go_: `lexer/` (text to tokens), `parser/` (tokens
to a tree), `check/` (checks before running), and `interpreter/` (runs the
tree; builtins are in `interpreter/builtin_*.go`).
[CLAUDE.md](CLAUDE.md) describes the layout and how changes are made.

```
nix-shell        the tools (go, linters), on Nix
make check       format, vet, lint and test; run before every commit
make runtimes    ezlang for every OS, for ezlang build --for ...
```

## License

[MIT](LICENSE)
