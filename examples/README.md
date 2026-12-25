# Examples

Run any of them with `ezlang`, for example `ezlang examples/families/list.ez`.

## One builtin family each: `families/`

Every builtin of the family, with a comment saying what it does. Use them to
look up how something is used.

| File | Family | |
| --- | --- | --- |
| [cmd.ez](families/cmd.ez) | `cmd_` | printing, colors, tables, progress bars, the cursor, the window |
| [cmd_input.ez](families/cmd_input.ez) | `cmd_` | questions, menus, passwords, reading keys (needs someone typing) |
| [cmd_screen.ez](families/cmd_screen.ez) | `cmd_` | a full-screen app: drawing, showing, keys, the mouse (needs someone typing) |
| [list.ez](families/list.ez) | `list_` | lists |
| [dict.ez](families/dict.ez) | `dict_` | dictionaries |
| [stack.ez](families/stack.ez) | `stack_` | stacks: last in, first out |
| [queue.ez](families/queue.ez) | `queue_` | queues: first in, first out |
| [math.ez](families/math.ez) | `math_` | numbers |
| [string.ez](families/string.ez) | `string_` | text |
| [file.ez](families/file.ez) | `file_` | files and folders |
| [program.ez](families/program.ez) | `program_` | other programs, arguments, environment |
| [json.ez](families/json.ez) | `json_` | JSON |
| [web.ez](families/web.ez) | `web_` | web pages and APIs (needs the network) |
| [image.ez](families/image.ez) | `image_` | pictures |
| [general.ez](families/general.ez) | | `copy_of`, `number_from`, `help` |

## Small programs: `programs/`

| File | What it is | Shows |
| --- | --- | --- |
| [fizzbuzz.ez](programs/fizzbuzz.ez) | FizzBuzz | loops, `if`, colors |
| [guess_the_number.ez](programs/guess_the_number.ez) | a guessing game | `cmd_ask_number`, `math_random` |
| [todo.ez](programs/todo.ez) | a to-do list, saved in a file | `cmd_choose`, `cmd_show_table`, `json_` |
| [file_browser.ez](programs/file_browser.ez) | a full-screen file browser | `cmd_screen_start`, `cmd_draw_box`, the mouse, `file_info` |
| [class_grades.ez](programs/class_grades.ez) | grades from text | data groups, `keep`/`sort`/`max of`, `attempt ... handle` |
| [count_words.ez](programs/count_words.ez) | a word counter | `program_args`, `file_read` |
| [maze.ez](programs/maze.ez) | the shortest way through a maze | a queue, a dictionary |
| [bouncing_ball.ez](programs/bouncing_ball.ez) | a ball bouncing in the terminal | cursor and colors |
| [shapes.ez](programs/shapes.ez) | text shapes | a module: `use "lib/shapes.ez"` |
| [picture.ez](programs/picture.ez) | a picture drawn pixel by pixel | `image_` |
| [clock.ez](programs/clock.ez) | a clock face | `image_draw_line`, `image_draw_circle`, `math_sin`/`math_cos` |
| [photo_tools.ez](programs/photo_tools.ez) | versions of a picture side by side | `image_`, `copy_of`, a module |

`programs/lib/` has the modules they use.

## The web: `web/`

These need the network, or run a server until Ctrl+C.

| File | What it is |
| --- | --- |
| [notes.ez](web/notes.ez) | a small web app: a page and a JSON API (`web_serve`) |
| [repo_info.ez](web/repo_info.ez) | a GitHub repository's details (`web_request`, `json_read`) |
| [link_checker.ez](web/link_checker.ez) | which links work (`web_request`, `then`/`handle`) |

A first line like `-- needs: the network` marks an example the tests can't
run on their own.
