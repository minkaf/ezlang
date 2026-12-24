# Your turn

Small tasks for you to implement. Each one copies a pattern that already exists
in the code and has a test that says when you're done.

How to start a task:

1. Open its test in `tests/scripts/your_turn/` and delete the first line
   (`-- your_turn: skip`).
2. Run `make test`. The test now fails. Your job is to make it pass.
3. `make check`, commit, and ask Claude to review it.

Kinds of task:

- **v1 item**: part of v1. If it's still open when v1 is otherwise done,
  Claude will ask whether to take it over.
- **extra**: nice to have, no deadline.

Too busy? Say "take it back" and Claude will do it.

---

## Open

(nothing open right now)

---

## Done

(Tasks 3 and 4: the user was busy and said "take it back", so Claude did them.)

### 3. The `\$` escape (v1 item, lexer, easy)

`"${x}"` puts a value in the text. Sometimes you want the characters `${`
themselves, e.g. to explain ezlang in ezlang: `"write \${price}"` should
print `write ${price}`.

- **Test:** `tests/scripts/your_turn/dollar_escape.ez`
- **Where:** `lexer/lexer.go`, `stringPiece()`, the `switch escaped` block.
  Same pattern as your `\t`.
- **Think about:** why does an escaped `$` not start a `${`? Look at the order
  of the `case`s in the outer `switch` in `stringPiece()`. Which one sees the
  `\` first?
- **Also:** add `\$` to the "Known escapes" message. Two script tests print
  that message, so run `make update` and check with `git diff` that only that
  line changed.
- **Bonus:** a case in `TestTokens` in `lexer/lexer_test.go`.

### 4. A better hint for `5 + " apples"` (v1 item, interpreter, easy)

`"age " + 5` already gets a nice hint: `write "age ${5}"`. The mirror case
gets an ugly one:

```
cmd_print 5 + " apples"
hint: to join them as text, write "${5}${" apples"}"
```

It should say `write "${5} apples"`.

- **Test:** `tests/scripts/your_turn/number_plus_text.ez`
- **Where:** `operatorTypeError` in `interpreter/operators.go`.
- **Copy from:** the `leftIsText` case just above. It checks whether the
  left side is written right there in the code as text
  (`*ast.StringLiteral`). Do the same for the right side.
- **Watch out:** `escapeText` exists for a reason. What should the hint be
  for `5 + " say \"hi\""`?

### 2. "Did you mean...?" for unknown names (v1 item, interpreter, medium)

Right now a typo gives `hint: check the spelling`. Make it suggest the closest
real name instead:

```
error on line 2:
    cmd_prnt "hi"
    ^^^^^^^^
'cmd_prnt' isn't defined
hint: did you mean 'cmd_print'?
```

- **Test:** `tests/scripts/your_turn/did_you_mean.ez`
- **Where:** `lookup` in `interpreter/interpreter.go` builds this error.
- **What to write:** a function that measures how different two words are.
  The classic one is *Levenshtein distance*: the number of single-character
  edits (insert, delete, replace) to turn one word into the other.
  `cmd_prnt` → `cmd_print` is 1 (insert `i`).
- **Then:** compare the unknown name with every name in `in.builtins` and
  suggest the closest one. Only suggest it if it's actually close (e.g.
  distance ≤ 2), otherwise keep `check the spelling`. `xyz` shouldn't suggest
  `cmd_print`.
- **Where to put it:** a new file `interpreter/suggest.go`. Other errors will
  reuse it later (wrong argument names, data group fields).
- **Test it:** add `interpreter/suggest_test.go` with a few word pairs and
  their expected distance.
- **Watch out:** when two names are equally close, always pick the same one
  (e.g. sort the names first). A Go map has no fixed order, and a suggestion
  that changes between runs makes the test flaky.

(You wrote `levenshtein`. Claude finished `closest` after review, so it picks
the nearest name, not the first one within range.)

### 1. The `\t` escape (v1 item, lexer, easy)

`design.md` §3 lists `\t` (tab) as an escape, but only `\n`, `\"` and `\\` exist so far.

- **Test:** `tests/scripts/your_turn/tab_escape.ez`
- **Where:** `lexer/lexer.go`, in `string()`: look at the `switch escaped` block.
- **Copy from:** the `case 'n':` line right there.
- **Also:** the "unknown escape" error message lists the known escapes. Add `\t` to it.
- **Bonus:** add a case to `TestTokens` in `lexer/lexer_test.go`.

(`\$` waits until `${}` interpolation exists in slice 2. It'll be a later task.)
