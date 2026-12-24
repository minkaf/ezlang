package interpreter

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// The file_ family: files and folders on disk (design.md §10). Anything that
// reads or changes the disk can fail (the file may be missing, or not
// allowed), so it needs attempt. Paths are relative to the folder ezlang was
// started in.
func fileBuiltins() []*Builtin {
	pathParam := Param{Name: "path", Doc: `where the file is, like "notes.txt" or "data/scores.txt"`}
	textParam := Param{Name: "text", Doc: "the text to put in it"}

	// onePath makes a builtin that takes a path.
	onePath := func(name, doc, example string, canFail bool, do func(path string) (Value, error)) *Builtin {
		return &Builtin{
			Name: name, Doc: doc, Params: []Param{pathParam}, Example: example, CanFail: canFail,
			Run: func(in *Interpreter, args []Value) (Value, error) {
				path, err := asText(name, "path", args[0])
				if err != nil {
					return nil, err
				}
				return do(path)
			},
		}
	}
	// twoPaths makes a builtin that takes a path to copy or move from, and one to put it at.
	twoPaths := func(name, doc, example string, do func(from, to string) error) *Builtin {
		return &Builtin{
			Name: name, Doc: doc, CanFail: true, Example: example,
			Params: []Param{
				{Name: "from", Doc: "the file it is now"},
				{Name: "to", Doc: "where it goes"},
			},
			Run: func(in *Interpreter, args []Value) (Value, error) {
				from, err := asText(name, "from", args[0])
				if err != nil {
					return nil, err
				}
				to, err := asText(name, "to", args[1])
				if err != nil {
					return nil, err
				}
				if err := do(from, to); err != nil {
					return nil, fileProblem(err, from)
				}
				return Null{}, nil
			},
		}
	}
	// writeText makes file_write and file_append.
	writeText := func(name, doc, example string, flags int) *Builtin {
		return &Builtin{
			Name: name, Doc: doc, CanFail: true, Params: []Param{pathParam, textParam}, Example: example,
			Run: func(in *Interpreter, args []Value) (Value, error) {
				path, err := asText(name, "path", args[0])
				if err != nil {
					return nil, err
				}
				text, err := asText(name, "text", args[1])
				if err != nil {
					return nil, err
				}
				file, err := os.OpenFile(path, flags, 0o644)
				if err != nil {
					return nil, fileProblem(err, path)
				}
				_, err = io.WriteString(file, text)
				if closeErr := file.Close(); err == nil {
					err = closeErr
				}
				if err != nil {
					return nil, fileProblem(err, path)
				}
				return Null{}, nil
			},
		}
	}

	return []*Builtin{
		onePath("file_read", "Reads a whole file, as text.",
			"text = attempt file_read(\"notes.txt\") else \"(no notes yet)\"\ncmd_print text", true,
			func(path string) (Value, error) {
				content, err := os.ReadFile(path)
				if err != nil {
					return nil, fileProblem(err, path)
				}
				return String{Text: string(content)}, nil
			}),
		onePath("file_lines", "Reads a file as a list of lines (without their line endings).",
			"lines = attempt file_lines(\"notes.txt\") else []\ncmd_print list_size(lines)", true,
			func(path string) (Value, error) {
				content, err := os.ReadFile(path)
				if err != nil {
					return nil, fileProblem(err, path)
				}
				text := strings.TrimSuffix(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")
				lines := &List{}
				if text != "" {
					for _, line := range strings.Split(text, "\n") {
						lines.Items = append(lines.Items, String{Text: line})
					}
				}
				return lines, nil
			}),
		writeText("file_write", "Puts text in a file. It makes the file, or replaces what was in it.",
			"attempt file_write \"hello.txt\", \"hi\\n\" else null\nattempt file_delete \"hello.txt\" else null",
			os.O_WRONLY|os.O_CREATE|os.O_TRUNC),
		writeText("file_append", "Adds text at the end of a file (making the file if it isn't there).",
			"attempt file_append \"log.txt\", \"one more line\\n\" else null\nattempt file_delete \"log.txt\" else null",
			os.O_WRONLY|os.O_CREATE|os.O_APPEND),
		onePath("file_exists", "Whether there's a file or folder at the path: true or false.",
			"cmd_print file_exists(\"notes.txt\")", false,
			func(path string) (Value, error) {
				_, err := os.Stat(path)
				return Boolean{Value: err == nil}, nil
			}),
		onePath("file_is_folder", "Whether the path is a folder: true or false (false if there's nothing there).",
			"cmd_print file_is_folder(\".\")", false,
			func(path string) (Value, error) {
				info, err := os.Stat(path)
				return Boolean{Value: err == nil && info.IsDir()}, nil
			}),
		onePath("file_list", "The names of what's in a folder (files and folders), sorted.",
			"names = attempt file_list(\".\") else []\ncmd_print list_size(names) > 0", true,
			func(path string) (Value, error) {
				entries, err := os.ReadDir(path)
				if err != nil {
					return nil, fileProblem(err, path)
				}
				var names []string
				for _, entry := range entries {
					names = append(names, entry.Name())
				}
				sort.Strings(names)
				list := &List{}
				for _, name := range names {
					list.Items = append(list.Items, String{Text: name})
				}
				return list, nil
			}),
		onePath("file_make_folder", "Makes a folder, and the folders above it if they're missing. Fine if it's already there.",
			"attempt file_make_folder \"saves/slot1\" else null\nattempt file_delete \"saves/slot1\" else null\nattempt file_delete \"saves\" else null", true,
			func(path string) (Value, error) {
				if err := os.MkdirAll(path, 0o755); err != nil {
					return nil, fileProblem(err, path)
				}
				return Null{}, nil
			}),
		onePath("file_delete", "Deletes a file, or an empty folder.",
			"attempt file_write \"old.txt\", \"x\" else null\nattempt file_delete \"old.txt\" else null", true,
			func(path string) (Value, error) {
				if err := os.Remove(path); err != nil {
					return nil, fileProblem(err, path)
				}
				return Null{}, nil
			}),
		onePath("file_size", "How big a file is, in bytes.",
			"size = attempt file_size(\"notes.txt\") else 0\ncmd_print size", true,
			func(path string) (Value, error) {
				info, err := os.Stat(path)
				if err != nil {
					return nil, fileProblem(err, path)
				}
				return Number{Int: info.Size()}, nil
			}),
		twoPaths("file_copy", "Copies a file. The copy replaces what's at to, if anything.",
			"attempt file_write \"a.txt\", \"x\" else null\nattempt file_copy \"a.txt\", \"b.txt\" else null\n"+
				"attempt file_delete \"a.txt\" else null\nattempt file_delete \"b.txt\" else null",
			func(from, to string) error {
				content, err := os.ReadFile(from)
				if err != nil {
					return err
				}
				return os.WriteFile(to, content, 0o644)
			}),
		twoPaths("file_move", "Moves (or renames) a file or folder.",
			"attempt file_write \"a.txt\", \"x\" else null\nattempt file_move \"a.txt\", \"b.txt\" else null\n"+
				"attempt file_delete \"b.txt\" else null",
			func(from, to string) error {
				if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
					return err
				}
				return os.Rename(from, to)
			}),
	}
}

// fileProblem turns what Go says about a file into a failure in plain words.
func fileProblem(err error, path string) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return failed("there's no file or folder at %q", path)
	case errors.Is(err, fs.ErrPermission):
		return failed("not allowed to use %q (check who may read or change it)", path)
	}
	if info, statErr := os.Stat(path); statErr == nil && info.IsDir() {
		return failed("%q is a folder, so it can't be used as a file (or the folder isn't empty)", path)
	}
	// Go's message ("open x: ...") is still clear enough for anything else.
	return failed("%v", err)
}
