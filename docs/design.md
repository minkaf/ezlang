# ezlang design

The language spec. Every decision lives here with a short reason.
Change this file first, then the code.

This file says what the language **is**, not how far the code has got.
What's built and what comes next lives in `docs/progress.md`.

---

## 1. Goals

- **Pseudocode that runs.** Think of the logic, write it close to how you'd say
  it out loud, and it works.
- **Two kinds of user, one language:**
  - _Beginners_ (learning to program): explicit names, words instead of
    symbols, errors that explain themselves and suggest a fix.
  - _Experienced programmers prototyping_ (quick thought dumps, algorithms,
    scripts, small games): short forms, aliases, and nothing in the way.
  - Rule of thumb: the **explicit form is the default**, the **short form is optional**.
- **No hunting for docs.** `help <name>` explains what a builtin is for and shows
  an example that runs.
- **Reliable.** No silent conversions, clear errors, no crashes from the interpreter.

Non-goals: performance, large codebases, production use.

---

## 2. Running

- Files use the `.ez` extension.
- `ezlang file.ez` runs a file. `ezlang` with no arguments starts the REPL.
- Debug flags: `--tokens`, `--ast`, `--trace` (see `CLAUDE.md`).
- `ezlang run file.ez` is the same as `ezlang file.ez`.

### Formatting: ezlang fmt

`ezlang fmt game.ez` rewrites the file in the one ezlang style. There are no
settings: every ezlang file looks the same, so any file is easy to read.
`ezlang fmt --check game.ez` only says which files would change (exit code 1),
for tests.

- 4 spaces per level. `{` on the line it belongs to; `} else {` on one line.
- One statement per line, no semicolons (they're removed).
- Spaces around operators and `=`, one space after a comma.
- Parens only where they change the meaning: `(1 + 2) * 3` keeps them,
  `x = (a + b)` loses them.
- At most one blank line in a row; comments stay where they are. Comments at
  the ends of lines that follow each other are lined up (like gofmt).
- A block stays on one line if it was written on one line and has one simple
  statement: `if done { stop }`.
- A list, dictionary, call or `make ... with` written over several lines gets
  one item per line (lists, dictionaries and calls with parens also get a comma
  after the last item, so adding one is a one-line change).
- Calls keep their parens, or no parens, as written. Text is written back with
  the same escapes; numbers as written.
- Safe: the formatted code must parse to the same program, with every comment,
  or the file isn't changed (and it's reported as a bug in ezlang fmt). A file
  with syntax errors isn't formatted.

### Building a program

`ezlang build game.ez` makes `game`: a program that runs the script by
itself, so others don't need ezlang installed.

```
ezlang build game.ez                    for this computer
ezlang build game.ez --for windows      makes game.exe, from any OS
ezlang build game.ez --for mac --arch arm64 -o my_game
```

- It's the ezlang program with the script attached at the end. When it starts
  and finds a script attached, it runs that script instead of acting as ezlang.
- `--for` is `windows`, `linux` or `mac`; `--arch` is `amd64` or `arm64` (both
  default to this computer's). For another OS, ezlang needs its version of
  itself: a `runtimes/` folder next to the ezlang program, with files like
  `ezlang-windows-amd64.exe`. `make runtimes` builds all of them (it only works
  because ezlang has no cgo: Go builds for any OS from any OS).
- The script is checked first: a program with syntax errors isn't built.
- A built program shows no warnings (they're for the writer, not the user).
- Built programs are tested on Linux, Windows and macOS (Apple Silicon) by the
  GitHub Actions workflow. If macOS ever refuses to run one, signing it again
  fixes that: `codesign -s - game`.

---

## 3. Basic syntax

### Comments

```
-- a comment runs to the end of the line
```

### Statements and semicolons

A newline ends a statement. A `;` is allowed but never required.
Reason: semicolons can be practiced without being punished for a missing one.

A statement continues onto the next line when the line ends inside `( )` or
`[ ]` or `{ }` (data), or after `,`, `with`, or a binary operator.

### Variables

```
age = 10
name = "Ana"
```

No declaration keyword.

Builtin names can't be used as variable names (`cmd_print = 5` is an error),
so a builtin can't be lost by accident.

A line must do something. A line that works out a value and throws it away
(`count + 1`, `x - 5`) is an error with a hint: store it (`result = ...`) or
show it (`cmd_print ...`).

### Strings

```
greeting = "hello"
message = "age = ${age}"          -- any expression inside ${ }
```

- Indexed from 0, counted in characters (so `"héllo"` has length 5).
- Escapes: `\n`, `\t`, `\"`, `\\`, `\$`.
- `${ }` holds any expression, even another string (`"${"a" + "b"}"`). Text is
  inserted as is; other values as they'd be printed. A string can't continue
  onto the next line, not even inside `${ }`.
- Strings can't be changed in place.
- Multi-line strings: later.

### Numbers

- One number type for the user. `7 / 2` is `3.5`. Whole numbers print without `.0`.
- Decimals print rounded to 15 significant digits, so `0.1 + 0.2` shows `0.3`
  (not `0.30000000000000004`). `==` still compares the exact value, so
  `0.1 + 0.2 == 0.3` is `false`: compare decimals with a tolerance
  (`math_abs(a - b) < 0.000001`). Very big or tiny decimals print like `1e+21`.
- Underneath, integers and decimals are kept separate, so big integers stay exact
  (important for algorithms).
- Dividing by zero is an error.
- `/` of two whole numbers stays whole when it divides exactly (`6 / 2` is `3`),
  so whole-number maths stays exact. The user never sees the difference.
- A whole number that gets too big (past 9223372036854775807) is an error, not
  a silent switch to a less exact decimal. A decimal that gets too big, or a
  result that isn't a real number (`(-8) ^ 0.5`), is an error too.
- `//` rounds down and `%` takes the sign of the right side, so `-7 // 2` is
  `-4` and `-1 % 3` is `2` (like Python). Reason: wrap-around maths for games
  (`(position - 1) % width`) just works.
- `^` groups from the right (`2 ^ 3 ^ 2` is `2 ^ 9`) and binds tighter than a
  leading minus (`-2 ^ 2` is `-4`), as in maths. A negative power gives a decimal.

### Booleans and null

- `true`, `false`.
- `null` means "no value". Missing values are `null`.

### Operators

| Kind       | Operators                                                          |
| ---------- | ------------------------------------------------------------------ |
| arithmetic | `+  -  *  /`, `%` remainder, `//` whole-number division, `^` power |
| comparison | `==  !=  <  >  <=  >=`                                             |
| logic      | `and  or  not`                                                     |

- Logic uses words because they read like pseudocode.
- `and` / `or` only work out the right side when needed: `false and x` never
  looks at `x`. Both sides must be `true` or `false`.
- `x == 1 or 2` is an error (the `2` isn't true or false) with the hint
  `write x == 1 or x == 2`.
- `//` is free for division because comments use `--`.
- `+` joins two strings. `"age " + 5` is an error with the hint
  `write "age ${5}"`. No silent conversions.
- Precedence, tightest first: calls, `^`, leading `-`, `* / // %`, `+ -`,
  comparisons, `not`, `and`, `or`. Parens group as usual. So
  `not age > 18` is `not (age > 18)`, and `a or b and c` is `a or (b and c)`.
- Comparisons can't be chained: `1 < x < 10` is an error that says to compare
  one pair at a time.
- A line can continue after a binary operator (`total = a +` then `b` on the
  next line).

---

## 4. Types and values

- **No silent conversions.** Mixing types in an operation is an error that
  explains what went wrong.
- **Conditions must be `true` or `false`.** `if numbers { }` is an error
  ("expected true or false, got a list").
- **Equality:** `==` compares contents (`[1, 2] == [1, 2]` is `true`).
  Values of different types are simply not equal (`1 == "1"` is `false`).
  `<`, `>`, `<=`, `>=` between different types are an error.
  `1 == 1.0` is `true` (one number type). `<` works on two numbers or two
  strings (alphabetical order).
- **Shared, not copied:** lists, dictionaries, stacks, queues and data groups are
  shared. After `b = a`, changing `b` changes `a`. Use `copy_of a` for an
  independent copy. Reason: `list_add numbers, 10` must work inside a function.
- **Functions are values** and remember where they were made (closures).

### Display format

One canonical way to print every value (tests depend on it):

```
42        3.5        true        null
[1, 2, "three"]
{"Ana": 20, "Bo": 17}
Player { name: "Ana", health: 90 }
```

Strings inside lists, dictionaries and data groups are shown with quotes.
`cmd_print "hi"` on its own prints `hi` without quotes.

---

## 5. Scope

- `if` and `repeat` blocks do **not** create a new scope. Functions do.
- Assigning to a name that already exists in an enclosing scope **updates** it.
  Otherwise it creates a new variable in the current function.
- Reason: closest to how people think ("I set `found` inside the loop, so it's set
  after the loop").
- Cost: a typo creates a new variable silently. Softened by a warning, **on by
  default**, when a variable is assigned but never used.
- The warning is for a variable that is set somewhere but read nowhere in the
  program. Loop counters and parameters are left out (unused ones are often on
  purpose). `ezlang --no-warnings` hides warnings.
- A second warning, for the other side of the same rule: a function that sets a
  variable of the whole program and then reads it, as if it were the
  function's own (`names = file_list(...)` in a helper, while the program has a
  `names` too). A loop counter counts as setting it. Reading it first
  (`score = score + 1`) or only setting it (`game_over = true`) looks meant, so
  those don't warn. Parameters are the function's own, so they never do.

---

## 6. Control flow

### if

```
if age > 18 {
    cmd_print "pass"
} else if age == 18 {
    cmd_print "just made it"
} else {
    cmd_print "not yet"
}
```

- The condition must be `true` or `false`. `if x = 5` is an error that says to
  use `==`.
- `else` may also start the line after the `}`, and the `{` may go on the line
  after the condition, so both common brace styles work.
- A one-line block is fine: `if age < 10 { cmd_print "child" }`.

### repeat

Every loop starts with `repeat`, so a loop is easy to spot.

```
repeat 20 times { ... }
repeat forever { ... }
repeat while health > 0 { ... }
repeat until health == 0 { ... }
repeat for count from 1 to 10 { ... }          -- 1, 2, ... 10 (inclusive)
repeat for count from 10 down to 1 { ... }
repeat for count from 0 to 100 by 5 { ... }
repeat for each enemy in enemies { ... }
repeat for each name, score in scores { ... }  -- dictionaries: key, value
```

- `stop` exits the loop. `skip` jumps to the next round.
- Inside any loop, `round` holds the current round number, starting at 0
  (matching list indexing). In nested loops, `round` is the innermost loop's.
- `round` can't be assigned inside a loop. When the loop ends, `round` goes back
  to what it was before, so a variable of your own called `round` survives.
- `repeat N times` needs a whole number, 0 or more (`3.0` counts as whole).
- `from`, `to` and `by` are worked out once, before the first round. `to` is
  included. If the start is already past the end, the loop runs zero times
  (no error), so `from 0 to size - 1` just works when `size` is 0.
- `by` must be bigger than 0; `down to` says the direction. With decimals, the
  end is still included despite rounding (`from 0 to 0.3 by 0.1` gives 4 rounds).
- The counter keeps its last value after the loop (blocks don't make a scope).
- `repeat for each letter in "text"` goes through the letters.
- `stop` or `skip` outside a loop is an error when parsing.

---

## 7. Functions

### Defining

```
define add(a, b) {
    output a + b
}

define add(a, b) -> a + b              -- one-line form

define greet(name aka person_name, times aka how_many_times = 1) {
    repeat times times { cmd_print "hi ${name}" }
}
```

- `output` returns a value. A function that never outputs gives `null`.
- Parameters can have defaults (`= 1`) and aliases (`aka`).
- A bare `output` ends the function early; it gives `null`.
- Defaults are worked out at each call, inside the call, so a default can use
  the parameters before it (`define area(w, h = w)`) and is never shared
  between calls. Parameters with defaults come last.
- A function can be called on a line above its `define`: the defines of the
  script (and of each function body) are made before anything runs. So the
  main idea can come first and the helpers below. Defining the same name
  twice in the same place is an error.
- Like after `=`, a call without parens is fine after `output` and `->`:
  `output list_size numbers`.
- An error inside a function also says which call it came from
  (`this happened inside greet, called on line 4`).

### Function name aliases (attributes)

Lines starting with `@` above a definition:

```
@alias greet_person, say_hi
@alias say_hello
define greet(name aka person_name) { ... }
```

Builtins use the same feature: the main name is beginner-friendly, and familiar
names are aliases (`list_keep` also answers to `list_filter`). `help` and error
messages always use the main name.

Keywords never have aliases: one keyword, one spelling. Otherwise code written by
different people would look like different languages.

### Calling

```
add(10, 10)                        -- parens
add 10, 10                         -- without parens
add a=10, b=10                     -- named, any order
add with a=10, b=10                -- optional `with` before named arguments
window_open with
    title = "Game",
    width = 800
```

Rules:

1. **Named arguments can come in any order.** You only need to remember names, not order.
2. Positional arguments come before named ones.
3. **Calls without parens are allowed only at the start of a statement or right
   after `=`.** Nested calls need parens: `cmd_print list_size(numbers)`.
   `cmd_print list_size numbers` is an error with a hint. Reason: no ambiguity
   about which arguments belong to which function.
4. `name(` always means a call with parens.
   `name -5` means `name` minus 5, not a call with -5 (otherwise `y = x - 5`
   would break). To pass a negative number: `cmd_print(-5)`. The error for
   `cmd_print -5` says so.
   Spaces don't matter: `cmd_print ("hi")` is `cmd_print("hi")`. So
   `cmd_print (1 + 2) * 3` is `cmd_print(1 + 2)` with `* 3` left over: that's an
   error, which shows the fix with the same code: `cmd_print((1 + 2) * 3)`.
5. **Calls with no arguments always need `()`:** `stack_new()`, `cmd_clear()`.
   Reason: a bare name is the function itself, so `where = is_adult` can pass a
   function without calling it.
6. Giving the same parameter twice (e.g. `x=1, pixel_x_coordinate=2`) is an error.
7. Unknown argument names suggest the closest match.
8. Error messages use the long, explicit parameter name:
   `window_draw_pixel needs pixel_x_coordinate (or x)`.
- Every name of a parameter (`name aka person_name`) works in a call and as a
  variable inside the body. They start with the same value; changing one inside
  the body doesn't change the other.
- After `with`, every value must have a name. `with` and the values may be
  split over lines.
- `@alias` lines go directly above a `define`; `@alias` is the only attribute
  so far.

### Recursion

Supported. After 10,000 nested calls, a friendly error instead of a crash:
"'f' called itself too many times", with the hint "is a stopping condition missing?"

### Modules: use

Code can be split over several files. `use` brings in another file, and its
functions, data groups and variables are reached with a dot:

```
-- tools/my_tools.ez
size = 8
define draw_board(n) { ... }
data_group Point { x = 0; y = 0 }

-- game.ez
use "tools/my_tools.ez"
my_tools.draw_board(my_tools.size)
my_tools.draw_board my_tools.size        -- without parens works too
start = make my_tools.Point with x = 1
help my_tools
```

Reason for the dot (not a `my_tools_` prefix like builtins): it says "this comes
from another file", not from a builtin and not from this file; and names with
`_` stay clear (`my_tools.draw_board`, where `my_tools_draw_board` couldn't say
where the module's name ends).

- The name is the file's name without `.ez`, so it must be a valid name:
  `my-tools.ez` is an error that suggests `my_tools.ez`.
- The path is relative to the file that has the `use`, not to the folder
  ezlang was started in, so a project works wherever it's run from. `/` works
  as the separator on every OS.
- `use` goes at the top level of a file (not inside a block or a function).
  Like defines, uses are done before the rest of the file runs.
- A module's code runs once, the first time it's used, even when several files
  use it. It sees builtins, but not the variables of the file that uses it.
  Two files that use each other are an error.
- Everything at the top level of a module can be read from outside. It can't
  be changed from outside (`my_tools.size = 9` is an error): change it in the
  module, with a function.
- Errors in a module say which file: `error in tools/my_tools.ez on line 3`.
  Warnings are only shown for the file being run.
- `ezlang build` packs every module a program uses into the built program.

---

## 8. Data structures

Each has its own prefix family, so `help list` shows everything for lists.
Verbs in a prefix family **change the thing in place**.

### List

```
numbers = [5, 3, 8]
numbers[0]                   -- 5 (indexes start at 0)
list_add numbers, 10
list_size(numbers)
list_has(numbers, 8)         -- true
list_remove numbers, at=2
list_first(numbers)
list_last(numbers)
list_sort numbers            -- in place
```

Also: `list_new(size, filled_with)`, `list_insert list, at, item`,
`list_remove_item list, item`, `list_position_of(list, item)` (or `null`),
`list_reverse`, `list_join(list, between)`, `list_slice(list, from, to)` (both
included, like `repeat for`; a new list).

- Positions are whole numbers from 0 to size - 1. A position outside that, or a
  negative one, is an error (no `numbers[-1]`: use `list_last`). Text has
  positions too: `"hello"[1]` is `"e"`; text can't be changed in place.
- `numbers[3] = 4` on a 3-item list is an error that suggests `list_add`.
- `name[` (no space) is always a position. `name [` with a space, at the start
  of a line or right after `=`, is a call without parens that gets a list:
  `cmd_print [1, 2]`. Same for `name {` with a dictionary.
- `+` joins two lists into a new one.
- `repeat for each` goes through the items as they were when the loop started.
- `copy_of` copies all the way down: lists inside lists are copied too.

### Dictionary (hashmap)

Named after a real dictionary: look up a word, get its meaning.

```
ages = {"Ana": 20, "Bo": 17}
ages["Cy"] = 30
dict_has(ages, "Ana")
dict_keys(ages)
```

Reading a missing key gives `null` (`ages["Zed"]` is `null`). Use `dict_has`
to tell "missing" apart from a key whose value is `null`.

Also: `dict_values`, `dict_remove dict, key` (gives the value or `null`), `dict_size`.

- Keys are text, numbers or `true`/`false`. `1` and `1.0` are the same key.
- A dictionary keeps the order its keys were added in, for printing and loops.
- `repeat for each key in dict` goes through the keys; `repeat for each key,
  value in dict` through both.

### Stack and queue

Separate types, with verbs that match a pile of plates and a line at a shop.

```
plates = stack_new()
stack_put plates, "red"        -- alias: stack_push
top = stack_take(plates)       -- alias: stack_pop
stack_peek(plates)

line = queue_new()
queue_join line, "Ana"         -- aliases: queue_push, enqueue
next = queue_next(line)        -- aliases: queue_pop, dequeue
```

Taking from (or peeking at) an empty stack or queue is an error: "the stack is
empty, nothing to take" (the call is underlined, so the name shows).
Also: `stack_size`, `stack_is_empty`, `queue_peek`, `queue_size`,
`queue_is_empty` (`repeat until queue_is_empty(line) { ... }`).
Shown as `stack ["red", "blue"]` (the top last) and `queue ["Ana", "Bo"]` (the
next one first).

### data_group (struct)

The keyword describes what you're doing: grouping some data and naming the group.
`make ... with` creates one, which teaches the template idea without explaining it first.

```
data_group Player {
    name
    health = 100
    position_x aka x = 0
}

hero = make Player with name="Ana"
enemy = make Player with name="Goblin", health=30
hero.health = hero.health - 10
```

- Fields without a default must be given to `make`.
- Errors: "Player has no data called 'helth'. Did you mean 'health'?"
- `make` follows the same rules as named arguments: any order, `aka` names,
  defaults (worked out at each `make`, so two Players never share a default
  list). `make Point` without `with` works when every field has a default.
- Only the fields the group lists exist: `hero.score = 10` is an error, so a
  typo can't quietly add a new field.
- Data is shared like lists (`copy_of` copies it) and compared by contents.
- In errors, its type is the group's name: "got a Player".
- After a comma, `make ... with` goes on only if a `name =` (or a new line)
  follows, so `[make P with a = 1, make P with a = 2]` is a list of two.
- Data groups, like defines, are made before the code runs.

---

## 9. Pseudocode expressions

Use the same `each X in Y` phrase as loops. The item is named by the writer, so
nothing is hidden. They **return a new list** and leave the original alone.

```
adults  = keep each person in people where person.age >= 18
doubled = transform each number in numbers into number * 2
oldest  = max of each person in people by person.age
youngest = min of each person in people by person.age
total   = sum of each item in cart by item.price
sorted  = sort each person in people by person.name
found   = find each person in people where person.name == "Ana"   -- null if none

biggest = max of numbers          -- simple forms without an item
total   = sum of numbers
sorted  = sort numbers
```

Function forms, for experienced programmers:

```
adults = list_keep people, where = is_adult              -- alias: list_filter
adults = list_keep people, where = (p) -> p.age >= 18    -- inline arrow function
doubled = list_transform numbers, into = double          -- alias: list_map
```

Two numbers: `math_max 3, 7`, `math_min 3, 7`.

Kept to a small set on purpose: `keep`, `transform`, `max of`, `min of`, `sum of`,
`sort`, `find`. Everything else lives in prefix families.

- They work on lists, text (its letters) and dictionaries (their keys), like
  `repeat for each`.
- `max of each p in people by p.age` gives the person (the first one on a tie).
  `max of` / `min of` an empty list is an error; `sum of` an empty list is 0;
  `find` gives `null` when nothing matches.
- `sort` is stable: items with the same key keep their order. It makes a new
  list; `list_sort` sorts in place. `sort numbers` alone on a line is an error
  that says so.
- The short forms bind tightly: `sum of numbers + 1` is `(sum of numbers) + 1`.
  The `where` / `into` / `by` part goes to the end.
- The item's name only exists inside the expression.
- `sort` followed by a value is the pseudocode `sort`, so a function you named
  `sort` needs parens to be called.
- A function without a name: `(a, b) -> a + b`, or `() -> 5`. It's a value
  like any other and remembers where it was made.

---

## 10. Builtins

### Prefix families

The first word says what the builtin works on. Learn one rule, guess names you've
never seen.

| Prefix    | Works on           | v1?          |
| --------- | ------------------ | ------------ |
| `cmd_`    | the terminal (cmd) | yes          |
| `list_`   | lists              | yes          |
| `dict_`   | dictionaries       | yes          |
| `stack_`  | stacks             | yes          |
| `queue_`  | queues             | yes          |
| `math_`   | numbers            | yes          |
| `string_` | text               | yes (basics) |
| `file_`    | files and folders on disk     | yes (after v1) |
| `program_` | other programs, this program's arguments | yes (after v1) |
| `web_`     | the web: pages, APIs, a small server | yes (after v1) |
| `json_`    | JSON text <-> lists and dictionaries | yes (after v1) |
| `window_`  | graphics windows              | later        |
| `image_`   | pictures                      | yes (after v1) |
| `audio_`   | sound                         | later        |
| `video_`   | video                         | later        |

`cmd_` was chosen over `terminal_` / `console_` because beginners have at least
heard of cmd. `print` alone was rejected because nothing in the word says where the text goes.

`cmd_` means the terminal you print to, **not** "run a command". Running other
programs is the `program_` family (`program_run "git status"`).

### cmd_ family (v1)

| Function                                                 | What it does                              |
| -------------------------------------------------------- | ----------------------------------------- |
| `cmd_print text, color=, background=, bold=, underline=, new_line=` | print styled text (`new_line = false`: stay on the line) |
| `cmd_print_rainbow text`                                 | print in rainbow colors                   |
| `cmd_ask question, default=`                             | read a line of input                      |
| `cmd_ask_number question`                                | keep asking until a valid number is typed |
| `cmd_clear()`                                            | clear the screen                          |
| `cmd_move_cursor x=, y=`                                 | move the cursor (for terminal games)      |
| `cmd_hide_cursor()` / `cmd_show_cursor()`                | stop cursor flicker in games              |
| `cmd_wait seconds`                                       | pause                                     |
| `cmd_size()`                                             | terminal width and height                 |
| `cmd_beep()`                                             | beep                                      |
| `cmd_read_key()`                                         | the key pressed since the last look, or `null` (doesn't wait) |
| `cmd_wait_key()`                                         | wait for a key                            |

- Colors: names (`"red"`) or hex (`"#ff8800"`). Hex uses 24-bit color, with a
  fallback for terminals that only support basic colors.
- On Windows, enable virtual terminal mode at startup so ANSI works in real `cmd.exe`.
- Color names: black, white, gray (grey), red, green, blue, yellow, orange,
  purple, magenta, pink, cyan, brown. Hex can be short: `#f80`. 24-bit color is
  used when the terminal says it supports it (`COLORTERM`); otherwise the nearest
  of the 16 basic colors. `NO_COLOR` turns colors off.
- When the output isn't a real terminal (a file, a pipe), there are no colors,
  and clearing, cursor moves and beeps do nothing, so the file gets just the text.
- `cmd_move_cursor` counts from 0, like list positions: `x = 0, y = 0` is the
  top left. `cmd_size()` gives `Size { width, height }` (80 by 24 when it's not
  a terminal).
- `cmd_ask` adds a space after the question. When the input has ended (a file
  ran out, or Ctrl+D), it's an error, not a failure, so asking doesn't need
  `attempt`. `cmd_ask_number` asks again until a number is typed.
- When the program ends (also by an error or Ctrl+C), a hidden cursor is shown
  again and colors are reset.
- Keys, for real-time terminal games: `cmd_read_key()` gives the key pressed
  since the last look (or `null` if none: it doesn't wait, so a game loop keeps
  going), `cmd_wait_key()` waits for one. Keys are text: `"a"`, `"A"`, `"7"`,
  `"space"`, `"enter"`, `"escape"`, `"tab"`, `"backspace"`, `"up"`, `"down"`,
  `"left"`, `"right"`, `"ctrl+a"`. The first of them switches the keyboard to
  key-by-key reading (until the program ends); Ctrl+C still ends the program
  cleanly. `cmd_ask` still works after that: it puts the line together from
  the keys, showing them as they're typed (Backspace works).
- When the input isn't a terminal (a file, a test), keys are read from it in
  order, and `cmd_read_key` gives `null` only when it has ended.

**Interactive scripts.** Questions beyond a line of text, and tidy output.
They read top to bottom like `cmd_ask`: no screen to manage.

```
name = cmd_ask("Name?", default = "Ana")          -- Enter alone gives "Ana"
file = cmd_choose("Which file?", files)           -- a menu: arrows and Enter
if cmd_confirm("Delete ${file}?") { ... }          -- y or n: true or false
password = cmd_ask_secret("Password:")            -- typing shows as *
cmd_show_table [{"name": "Ana", "age": 20}, {"name": "Bo", "age": 7}]
cmd_progress done, total, label = "Copying"       -- a bar that redraws in place
```

- `cmd_ask question, default = null`: with a default, the question shows it
  (`Name? (Ana) `) and an empty answer gives it.
- `cmd_choose question, options`: a menu of the options under the question.
  Up and down (or `k` and `j`) move, Enter (or space) chooses, a digit jumps to
  that option. It gives the option itself, not its position. A list longer than
  the window scrolls. After the choice, the menu is replaced by the question
  and the answer, so the output stays short.
- `cmd_confirm question`: `y` or `n` gives true or false. At a terminal one key
  is enough; any other key is ignored.
- `cmd_ask_secret question`: like `cmd_ask`, but every letter typed shows as
  `*` (nothing at all would look like the program isn't listening).
- These work at a terminal by switching the keyboard to key by key only while
  they wait, so `cmd_ask` still works after them. After `cmd_read_key` they read
  from the same keys.
- When the input isn't a terminal (a file, a pipe, a test), they read lines
  instead: `cmd_choose` numbers the options and reads a number (or an option's
  text), `cmd_confirm` reads `y`, `yes`, `n` or `no`; both ask again until the
  answer fits. `cmd_ask_secret` reads a line.
- `cmd_show_table rows` shows a table with lined-up columns. `rows` is a list
  of dictionaries or of data (the columns are their keys or fields, in the order
  they first appear; a missing one is empty), a list of lists (the first is the
  header, unless `header = false`), or a dictionary (two columns, keys and
  values, no header). Numbers are lined up on the right. The header is bold,
  with a line under it.
- `cmd_progress done, total, label = ""`: a bar on one line,
  `Copying [████████░░░░░░░░] 50%`, redrawn in place at each call. When `done`
  reaches `total` it moves on to the next line. When the output isn't a
  terminal, only that last line is written, so a log file gets one line.
- Letters that take two columns in a terminal (Chinese, Japanese, Korean, most
  emoji) count as two, so tables and menus line up.

**Full-screen apps.** A program can own the whole terminal, like a file
manager or htop: draw a frame, show it, read a key, repeat. It's the same
"draw, then show" as the `window_` family planned for later (§15).

```
cmd_screen_start(mouse = true)             -- the whole screen; keys one by one
selected = 0
repeat forever {
    size = cmd_size()
    cmd_clear()                              -- an empty frame
    cmd_draw_box 0, 0, size.width, size.height, title = "Files"
    repeat for each name in names {
        cmd_draw_text 2, 1 + round, name, bold = (round == selected)
    }
    cmd_screen_show()                        -- only what changed is redrawn
    key = cmd_wait_key()
    if key == "q" { stop }
    if key == "click" { selected = cmd_mouse().y - 1 }
}
cmd_screen_stop()
```

- `cmd_screen_start(mouse = false)` switches to a screen of its own (the
  terminal's "alternate screen": what was there before comes back afterwards),
  hides the cursor and reads keys one by one. `cmd_screen_stop()` goes back.
  When the program ends (also by an error or Ctrl+C), the terminal is put back
  as it was.
- Drawing goes into a frame that isn't visible yet; `cmd_screen_show()` puts
  it on the screen, writing only the letters that changed since the last show,
  so nothing flickers. `cmd_clear()` empties the frame.
- `cmd_draw_text x, y, text, color=, background=, bold=, underline=` writes text
  at a position (from 0, 0 at the top left, like `cmd_move_cursor`); a `\n` in
  the text goes on at the same x one row down. What's off the screen is left
  out.
- `cmd_draw_box x, y, width, height, title=, color=, background=` draws a box
  with lines (`┌─┐`), the title in its top line; `background` also fills it.
- Drawing before `cmd_screen_start` is a mistake (it says to start first).
  `cmd_print` still writes straight to the terminal, over the frame: inside a
  screen, use `cmd_draw_text`.
- The mouse, with `mouse = true` (off by default: while it's on, the terminal
  can't select text). Mouse presses arrive as keys from `cmd_read_key` and
  `cmd_wait_key`: `"click"`, `"right_click"`, `"middle_click"`, `"scroll_up"`,
  `"scroll_down"`. `cmd_mouse()` gives where the last one was:
  `Mouse { x, y }`, in letters from 0, 0.
- When the output isn't a terminal (a file, a test), `cmd_screen_show()` writes
  the whole frame as plain text (without spaces at the ends of lines, or empty
  lines at the bottom), so a test can check what was drawn.

### math_ and string_ (v1)

- `math_abs`, `math_round(x, decimals = 0)` (halves away from zero; it rounds the
  number as it's shown, so `1.005` gives `1.01`), `math_floor`, `math_ceil`,
  `math_sqrt`, `math_max a, b`, `math_min a, b`, `math_random(from, to)` (a whole
  number, both ends included, like a dice).
- Angles: `math_pi()`, `math_sin`, `math_cos`, `math_tan`, `math_angle_of(x, y)`
  (the direction of x, y from 0, 0, like atan2), `math_radians(degrees)`,
  `math_degrees(radians)`. Angles are in radians, like in maths books and other
  languages, so formulas copy over as they are: `math_sin(math_radians(30))`.
  sin, cos, tan and math_degrees round to 15 significant digits (and next to
  nothing to 0), so `math_sin(math_radians(30)) == 0.5` is true and
  `math_sin(math_pi())` is 0. Radians aren't rounded: they go on into sin and
  cos.
- `string_size`, `string_upper`, `string_lower`, `string_trim`,
  `string_is_number`, `string_has`, `string_starts_with`, `string_ends_with`,
  `string_position_of` (or `null`), `string_split(text, at)` (no `at`: at
  spaces), `string_replace(text, find, replace_with)`, `string_repeat`,
  `string_slice(text, from, to)` (both included). Text never changes in place:
  these give new text.
- `string_from_number(number, decimals)` gives text with exactly that many
  decimals (`2.5` gives `"2.50"`), for money and tables. Without decimals, the
  number as `cmd_print` shows it.

### web_ and json_

```
page = attempt web_get("https://example.com") else ""
reply = attempt web_post("https://api.example.com/scores", {"name": "Ana", "score": 12})
attempt web_download "https://example.com/cat.png", "cat.png"
answer = attempt web_request("https://example.com/maybe", method = "GET")
if answer.status == 404 { ... }                 -- answer.body, answer.headers too

data = attempt json_read(page)                    -- dictionaries and lists
text = json_write({"name": "Ana"}, pretty = true)
```

- `web_get`, `web_post` and `web_download` fail when there's no answer (no
  network, a wrong address) and when the answer is an error (404, 500, ...), so
  they need `attempt`. The failure says which, like `example.com answered 404
  Not Found`.
- `web_request` only fails when there's no answer: it gives back a Response
  (`status`, `body`, `headers`), for code that wants to look at the status.
- `web_post` sends a dictionary or list as JSON, and text as it is.
- `headers` (a dictionary) can be given to all of them. Requests give up after
  30 seconds. They say they're from `ezlang/0.1.0` (the version).
- A small web server: `web_serve 8080, answer` calls `answer(request)` for every
  request (`request.method`, `.path`, `.query` (a dictionary), `.body`,
  `.headers`). What it gives back is the answer: text (sent as a web page if it
  starts with `<`, else as plain text), a dictionary or list (sent as JSON), or
  `web_response(body, status = 404)` for a status of your choice. Each request
  is shown in the terminal (`GET /hello -> 200`); Ctrl+C stops the server.
- The server handles one request at a time: requests arrive in parallel, but
  ezlang runs the handler for one after another (ezlang has no concurrency yet,
  design.md §15). Fine for prototypes and learning. A mistake in the handler
  answers that request with 500 and shows the error; the server keeps going.
  `web_serve` fails if the port is in use.
- `json_read` keeps the order of the keys as in the text, and whole numbers
  stay whole. Text that isn't JSON is a failure (it often comes from outside).
- `json_write` writes numbers, text, true/false, null, lists, dictionaries and
  data (as an object of its fields); anything else (a function) is a mistake.
  `pretty = true` puts it on several lines.

### image_

```
picture = attempt image_load("cat.jpg")
size = image_size(picture)                 -- size.width, size.height
image_resize picture, width = 200          -- the height follows, to keep its shape
image_resize sprite, width = 64, smooth = false   -- sharp: for pixel art
image_grayscale picture
attempt image_save picture, "cat_small.png"
image_show picture                         -- draw it in the terminal

canvas = image_new(100, 60, color = "white")
image_set_pixel canvas, x = 10, y = 5, color = "red"
cmd_print image_get_pixel(canvas, x = 10, y = 5)   -- "#dc322f"
```

- An image is shared like a list. Like every family, its verbs change it in
  place (`image_resize`, `image_crop`, `image_rotate`, `image_flip`,
  `image_grayscale`, `image_fill`, `image_draw_rectangle`, `image_draw_line`,
  `image_draw_circle`, `image_paste`); use `copy_of(picture)` to keep the
  original.
- Shapes: `image_draw_rectangle` (x, y, width, height, `filled = true`),
  `image_draw_line` (`from_x`, `from_y`, `to_x`, `to_y`, or `x1`..`y2`; both ends
  included; `thickness = 1`), `image_draw_circle` (center `x`, `y`, `radius`,
  `filled = true`). Parts off the edge of the image are left out, not an error.
- Positions start at 0 at the top left, like lists and `cmd_move_cursor`.
- Colors are written like `cmd_print`'s: names or hex. `image_get_pixel` gives
  hex text (`"#ff8800"`, or `"#ff880080"` when not fully opaque).
- `image_load` and `image_save` can fail. They understand PNG, JPEG and GIF
  (the first frame), by the file's name; JPEG takes `quality` (1 to 100).
- `image_resize` blends pixels (`smooth = true`, the default): shrinking
  averages, growing blends neighbours, which looks right for photos.
  `smooth = false` copies the nearest pixel instead, which keeps pixel art sharp.
- `image_show` draws the image in the terminal, two pixels per character,
  shrunk to fit (`width` in characters, at most the terminal's width).
- Only Go's standard library is used, so there's nothing extra to install.

### file_ and program_

Anything that touches the world outside the program can fail (design.md §12),
so it needs `attempt`: the file may be missing, the program not installed.
Checks that just answer a question (`file_exists`) don't fail.

```
text = attempt file_read("notes.txt") else ""
attempt file_write "out.txt", text          -- makes the file, or replaces it
attempt file_append "log.txt", "one more line\n"
lines = attempt file_lines("notes.txt") else []
if file_exists("notes.txt") { ... }
names = attempt file_list(".") else []        -- what's in a folder, sorted
texts = attempt file_find("notes", "*.txt") else []  -- also in the folders inside
info = attempt file_info("notes.txt")         -- info.size, info.modified, ...
name = file_name("photos/cat.jpg")            -- "cat.jpg"; paths never fail

attempt program_run "git status"             -- its output shows as it runs
branch = attempt program_output("git branch --show-current") else "?"
attempt program_run ["git", "commit", "-m", message]   -- exact words
words = program_args()                       -- ezlang tool.ez a b gives ["a", "b"]
home = program_env("HOME")                   -- or null
```

- file_: `file_read`, `file_write`, `file_append`, `file_lines`, `file_exists`,
  `file_is_folder`, `file_list`, `file_make_folder` (with the folders above it),
  `file_copy`, `file_move`, `file_delete` (a file, or an empty folder),
  `file_size` (in bytes). Paths are relative to the folder ezlang was started
  in; `/` works as the separator on every OS.
- `file_delete path, with_contents = true` also deletes a folder that isn't
  empty, with everything in it (without it, a full folder is a failure, so
  nothing is deleted by accident). Deleting what isn't there is a failure.
- `file_info(path)` gives `FileInfo { name, path, is_folder, size, modified,
  extension }`. `path` is the full path; `size` is 0 for a folder (for what's
  inside it, add up `file_find`); `modified` is local time as text,
  `"2026-12-24 18:30:05"`, so comparing two of them (`<`) tells which is later.
  There's no time type yet.
- `file_find(folder, pattern = "*")` gives the files (not folders) in the
  folder and every folder inside it whose name fits the pattern (`*` any
  letters, `?` one letter: `"*.txt"`), as sorted paths starting with the
  folder. A folder inside that can't be read is left out.
- Paths, as text (they don't touch the disk, so they never fail):
  `file_name(path, extension = true)` (`"cat.jpg"`, or `"cat"`),
  `file_extension(path)` (`".jpg"`; `""` for `Makefile` and `.gitignore`),
  `file_folder_of(path)` (`"photos/2024"`, or `"."`), `file_join(folder, name)`,
  `file_full_path(path)`, `file_current_folder()`. They give `/` on every OS
  (Windows accepts it).
- program_run and program_output don't use a shell: the text is split into
  words at spaces, and quotes group words (`"commit -m \"hi there\""`). So there
  are no pipes or `>`: use program_output and file_write. This works the same on
  every OS. A list gives the exact words, which is safer for text from users.
- A program that ends with an exit code other than 0 has failed; the problem's
  message has the code (and, for program_output, what it said on stderr).
  program_output gives back what the program printed, without the last newline.

### Other builtins

- `copy_of value` makes an independent copy.
- `help name` / `help family` (e.g. `help cmd`) shows explanation, every parameter
  name with its aliases and meaning, and a runnable example.
- `help` alone shows the overview. `help` also explains keywords (`help repeat`),
  your own functions and data groups (`help greet`), and suggests a name for a
  typo. `help` is a contextual word: a variable called `help` still works.

### Every builtin has

- a main name + optional aliases
- parameters: short name + `aka` aliases + default + one-line explanation
- doc text and an example that runs as a test

---

## 11. Keywords

**Reserved** (can't be used as names):

```
if else repeat for each in while until forever stop skip
define output data_group make with aka
and or not true false null
attempt handle fail
use                        -- reserved for later features
```

**Contextual** (keywords only where the grammar expects them, usable as names
elsewhere): `times from to down by of where into max min sum sort find keep transform can_fail`.
Reason: people want variables called `max`, `from`, `to`, `sum`.

Adding a reserved word later breaks existing programs, so this list should be
settled early.

---

## 12. Errors

```
error on line 4:
    cmd_print helth
              ^^^^^
'helth' isn't defined. Did you mean 'health'?
```

- Every error has a line, the source line, a marker, and a hint when possible.
- The parser reports several syntax errors at once.
- Bugs in the interpreter itself print
  `internal error: this is a bug in ezlang, not your code`.

### Two kinds of error

|              | Mistakes (bugs in your code)                                              | Failures (the world didn't cooperate)                     |
| ------------ | ------------------------------------------------------------------------- | --------------------------------------------------------- |
| Examples     | undefined variable, `"a" + 5`, index out of range, wrong argument name    | file missing, network down, text that isn't a number      |
| What happens | always stops the program with a good error                                | can be handled with `attempt`                             |
| Catchable?   | no                                                                        | yes                                                       |

Reason: a program that quietly carries on after a typo is worse than one that
stops and points at it. (Same split as Rust's `panic` vs `Result`.)

### Failures: `can_fail`, `fail`, `attempt`, `handle`

The model follows Swift: a function that can fail says so where it's defined,
every call to it says so where it's called, and failure travels upward
automatically without boilerplate.

```
define read_age(text) can_fail {
    if not string_is_number(text) {
        fail "'${text}' is not a number"
    }
    output number_from(text)
}

-- 1. handle it with a block
age = attempt read_age(answer) handle problem {
    cmd_print "Oops: ${problem.message}"
    age = 0
}

-- 2. short form: a fallback value
age = attempt read_age(answer) else 0

-- 3. plain attempt: on failure, pass it up to the caller
--    (at the top level of a script, it stops the program with a clear message)
age = attempt read_age(answer)
```

Rules:

1. **Calling a `can_fail` function without `attempt` is an error, even if it
   wouldn't have failed this time.** Error:
   `read_age can fail. Write: attempt read_age(...)`. You find out on the first
   run, not the day the file goes missing.
2. **`fail` is only allowed inside a `can_fail` function.** Checked when parsing.
3. **Plain `attempt` passes the failure up, so the enclosing function must be
   `can_fail` too.** The top level of a script is the exception: an unhandled
   failure there stops the program. Every function in the chain admits it can fail.
4. **Builtins follow the same rules.** `help` shows `can fail` for those that can,
   and their failure messages must say clearly what went wrong and what to try.
5. **`problem` is a value** named by the writer (like `each person`), with
   `problem.message`, `problem.line`, `problem.function`.
6. `can_fail` goes in the signature, not in an attribute: it changes how the
   function must be called, so it should be hard to miss.

Checking: calls by name are checked at parse time. Calls through a function
value (e.g. passed as an argument) are checked when the call happens. Either
way, rule 1 holds on every call, not only when something fails.

Details:

- `attempt` goes right before a call: `attempt read_age(x)`. Like after `=`, a
  call without parens works too (`attempt program_run "ls" else null`); it
  stops at `else` or `handle`. It binds tightly: `attempt f() + 1` is
  `(attempt f()) + 1`.
- `then { ... }` runs only when the call worked, so code that depends on it
  doesn't also run after a failure:
  ```
  attempt file_write path, text then {
      cmd_print "Saved!"
  } handle problem {
      cmd_print "Couldn't save: ${problem.message}"
  }
  ```
  `then` comes before `handle`. Without `handle`, a failure is passed on (like a
  plain `attempt`). With `x = attempt ...`, the value is stored before `then`
  runs. Like `handle`, it's a whole line or right after `=`. `then` is a
  contextual word: a keyword only right after an `attempt`.
- With `handle`, nothing is stored when the call fails: `age = attempt f()
  handle problem { age = 0 }` leaves `age` as the block set it. So the handle
  form is a whole line, or right after `=`; inside other code, use `else`.
- A handle block runs like any block: `skip` and `stop` in it work in loops.
- `problem` is a Problem: `problem.message`, `problem.line` (where it failed),
  `problem.function` (which function failed).
- `fail` needs text. A failure nothing handles stops the program with
  "read_age failed: ..." and a hint showing both ways to handle it.
- A `(p) -> ...` function can't be `can_fail`, so a plain `attempt` isn't allowed
  in it. A builtin like `list_transform` can't call a function that can fail.
- The first builtin that can fail is `number_from(text)`.

---

### The REPL

`ezlang` with no file starts the REPL: type code, see what it does.

- A line that works out a value shows it (`1 + 2` shows `3`; text with quotes).
  A call that gives nothing (like `cmd_print`) shows nothing extra.
- `cmd_print (3 + 2) * 3` (a space before the `(`, and more after the `)`) is the
  same error as in a file, and nothing runs; `math_abs(-2) * 3` (no space) shows
  its value.
- Code with an open `(`, `[` or `{`, or a line ending in a comma or an operator,
  goes on to the next line (prompt `...`).
- An error shows and the REPL carries on. Warnings aren't shown there.
- Commands: `:vars`, `:tokens code`, `:ast code`, `:help`, `:quit` (also `exit`,
  `quit`, Ctrl+D). At a terminal, lines can be edited, with history (arrow keys).

## 13. Platform

- Source files are UTF-8. The lexer accepts Windows `\r\n` line endings.
- Ctrl+C exits cleanly and restores the terminal (shows the cursor, resets colors).

---

## 14. v1 scope

In v1: everything in §3–§12, the v1 prefix families in §10, `help`, and the REPL.

Not in v1: `file_`, `program_`, `window_` (graphics), `cmd_read_key`, imports
(`use`), multi-line strings.

---

## 15. Future vision

Not v1, but v1 must not make these hard.

### Goals

- GUI apps are easy to make.
- Multiple files, modules, packaging and build scripts, all written in ezlang
  (no separate build language or DSL).
- Quick tools for anything a scripting language should handle: network, HTTP,
  parsing HTML, quick fullstack prototypes, TUIs, testing an idea.
- Media manipulation for prototyping and scripting tools: images first
  (resize, crop, convert, pixels), then audio and video. Images can use Go's
  standard library (`image/png`, `image/jpeg`, `image/gif`). Audio and video
  formats mostly need outside tools or libraries; with "no cgo", likely by
  running ffmpeg through `program_`, or pure-Go libraries (ask first).
- An environment to **learn and play with** low-level things: OS concepts,
  kernels, VMs, x11 / wayland / win api, external C libraries, ML basics.
- Embeddable in other programs.
- `ezlang build` produces a standalone executable, so others don't need ezlang installed.
- Editor support: syntax highlighting, a formatter, a quiet LSP.

ezlang is the friendly layer; the heavy lifting comes from existing Go libraries
(`net/http`, `x/net/html`, ...). We don't rebuild what already exists.

### Architecture rules that follow (apply from slice 1)

1. **No global state in `interpreter/`.** Everything hangs off `interpreter.New(...)`,
   so ezlang can be embedded and, later, run things concurrently.
2. **The builtin description struct is the public extension API.** Our builtins,
   Go-written packages and embedders all register functions the same way.
3. **Parser output is tool-friendly:** every node has a start and end position
   (a range, not just line:col); the parser recovers from errors and builds a
   partial tree; comments are kept as tokens. Needed for the formatter and LSP.
4. **No cgo.** Keeps single-binary builds and easy cross-compiling. C libraries,
   if needed, go through `purego`.
5. **One binary for everything:** `ezlang run`, `ezlang build`, `ezlang fmt`,
   `ezlang lsp` (like Go and Deno). Tools reuse the real parser.

The GUI library choice must respect "no cgo" where possible.

### Ideas not decided yet

- **Concurrency** for web servers and GUIs: not designed yet. Closures already
  allow callbacks (`window_on_click handle_click`).
- **Editor support:** formatter first (`ezlang fmt`, one style, no config, like
  gofmt; parse → format → parse must give the same tree, which also tests the
  parser). Then a quick Vim syntax file, then tree-sitter once the syntax is
  stable. The LSP stays quiet: it only reports what `ezlang run` would report;
  hover shows `help` text; completion and signature help come from builtin metadata.
  The formatter is done: see §2 (`ezlang fmt`). A Neovim/Vim syntax file is in
  `editors/nvim`; tree-sitter and the LSP are still to come.

### On hold: GUI (window_ and form_)

Discussed and put on hold (2026-12-24): first the families we have get more
complete. When we come back to it, this is where the discussion ended.

- **Two families**, because games and widget apps are programmed in opposite
  ways. Games redraw everything in a loop; widget apps show things once and
  wait for a click.
  - `window_` for games and drawing, in a game loop (like the terminal games
    with `cmd_read_key`):
    ```
    window = window_open(width = 320, height = 240, title = "Snake", scale = 2)
    repeat until window_closed(window) {
        key = window_read_key(window)
        window_clear window, "black"
        window_draw_rectangle window, x = 10, y = 10, width = 8, height = 8, color = "green"
        window_draw_image window, sprite, x = 50, y = 50     -- any image_ value
        window_show window                                    -- the frame; waits for the next
    }
    ```
    Maybe later: a few widgets drawn every frame, like
    `if window_button(window, "Start", x = 100, y = 80) { ... }`.
  - `form_` for widget apps: show a form, wait, get the answers (like
    `cmd_ask`). An app that stays open is a loop: each round, the form is
    shown again with the new state, and `answer.button` says what was pressed.
    The window stays open between rounds.
    ```
    todos = []
    repeat forever {
        answer = form_ask("To-do", [
            form_list("todos", todos),
            form_text("new", label = "New item"),
            form_button("Add"),
            form_button("Quit"),
        ])
        if answer.button == "Quit" {
            stop
        }
        list_add todos, answer["new"]
    }
    ```
- **No callbacks** (`on_click`): they need concurrency, which isn't designed.
  So these are out of reach for now: a window that changes while it waits
  (a clock, a progress bar, a message arriving) and free layouts.
- **Where it runs:** a native window needs cgo on Linux (and maybe more), which
  breaks rule 4 and building for other OSes, and could make the Linux ezlang
  need X11 libraries even for scripts without a window. The likely start: a
  browser tab served by ezlang itself (pure Go, works on every OS, builds for
  any OS), with the same `window_` and `form_` names, so a native window can
  come later behind them.
- Order when we come back: `window_`, then `form_`, then maybe `window_button`.

### Learning low-level things: three tiers

From safe and predictable to real and risky.

1. **Simulate** (predictable, safe, the core). Kernel and VM ideas are mostly
   algorithms (scheduling, paging, allocation, instruction decoding), which ezlang
   is built for. You write the simulation in ezlang; ezlang helps you see it.
   Needs: visualization helpers (`cmd_show_table`, `cmd_show_list ... highlight=`,
   `cmd_show_hex`, `cmd_show_bits`), a `bits_` family, a `bytes` type, hex/binary
   literals (`0x1F`, `0b1010`). Ready-made "labs" (tiny VM, page replacement,
   scheduler, allocator, mini filesystem) ship as ezlang modules, so reading
   them is part of the lesson.
   ```
   repeat until cpu.halted {
       -- ... run one instruction ...
       cmd_clear()
       cmd_show_table cpu.registers
       cmd_show_list program, highlight=cpu.program_counter
       cmd_wait 0.5
   }
   ```
2. **Observe** (real, read-only). An `os_` family to look at what the real OS is
   doing: `os_process_info()` (own memory map), `os_process_list()`.
   Linux reads `/proc`; Windows uses its equivalent API.
3. **Touch** (real, risky, clearly labeled). A `native_` family to call C
   libraries and syscalls through `purego`
   (`x11 = attempt native_load("libX11.so.6")`). `--trace-native` prints every
   call with arguments and result. A wrong call can crash the process and can't
   be caught, so `help` labels it unsafe and the first use warns.

Order: tier 1 first (most of the learning value), tier 3 last and optional.

---

## 16. Open questions

None right now. Add new ones here.

Settled (kept for history): decimals print rounded to 15 digits (beginners
expect `0.3`, and Python-style `0.30000000000000004` explains nothing);
`cmd_print (1 + 2) * 3` stays a call on `(1 + 2)`, with a hint, because
space-sensitive parsing would make `f (x)` and `f(x)` differ; `round` starts at 0; a missing dictionary key
gives `null`; the keyword is `data_group`; the unused-variable warning is on by default.
