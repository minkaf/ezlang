package interpreter

import (
	"errors"
	"fmt"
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
		{
			Name: "file_delete", CanFail: true,
			Doc: "Deletes a file, or an empty folder. With with_contents = true, also a folder with everything inside it.",
			Params: []Param{
				pathParam,
				{Name: "with_contents", Doc: "true: also delete a folder that isn't empty, with everything in it", Default: Boolean{Value: false}},
			},
			Example: "attempt file_write \"old.txt\", \"x\" else null\nattempt file_delete \"old.txt\" else null",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				path, err := asText("file_delete", "path", args[0])
				if err != nil {
					return nil, err
				}
				withContents, isBoolean := args[1].(Boolean)
				if !isBoolean {
					return nil, wrongType("file_delete", "with_contents", "true or false", args[1])
				}
				if !withContents.Value {
					if err := os.Remove(path); err != nil {
						return nil, fileProblem(err, path)
					}
					return Null{}, nil
				}
				// os.RemoveAll is fine with nothing there; deleting what's
				// missing is still a failure, like without with_contents.
				if _, err := os.Lstat(path); err != nil {
					return nil, fileProblem(err, path)
				}
				if err := os.RemoveAll(path); err != nil {
					return nil, fileProblem(err, path)
				}
				return Null{}, nil
			},
		},
		{
			Name: "file_info", CanFail: true,
			Doc: "What there is to know about a file or folder: FileInfo { name, path (the full path), is_folder, size " +
				"(in bytes; 0 for a folder), modified (like \"2026-12-24 18:30:05\", so later times sort later), extension }.",
			Params:  []Param{pathParam},
			Example: "info = attempt file_info(\".\")\ncmd_print info.is_folder",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				path, err := asText("file_info", "path", args[0])
				if err != nil {
					return nil, err
				}
				info, err := os.Stat(path)
				if err != nil {
					return nil, fileProblem(err, path)
				}
				full, err := filepath.Abs(path)
				if err != nil {
					return nil, fileProblem(err, path)
				}
				// A folder's own size is a detail of the disk (often 4096),
				// not what's inside it, so it says 0.
				size := info.Size()
				if info.IsDir() {
					size = 0
				}
				return &Data{Group: in.fileInfoGroup, Values: []Value{
					String{Text: filepath.Base(full)},
					String{Text: filepath.ToSlash(full)},
					Boolean{Value: info.IsDir()},
					Number{Int: size},
					String{Text: info.ModTime().Format("2006-01-02 15:04:05")},
					String{Text: extension(path)},
				}}, nil
			},
		},
		{
			Name: "file_find", CanFail: true,
			Doc: "Every file in a folder and the folders inside it, whose name fits the pattern: * is any letters, " +
				"? is one letter (\"*.txt\", \"photo_??.jpg\"). Gives their paths, sorted.",
			Params: []Param{
				{Name: "folder", Doc: "where to look; \".\" is the folder ezlang was started in"},
				{Name: "pattern", Doc: "which names: \"*.txt\"; \"*\" is every file", Default: String{Text: "*"}},
			},
			Example: "scripts = attempt file_find(\".\", \"*.ez\") else []\ncmd_print list_size(scripts) >= 0",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				folder, err := asText("file_find", "folder", args[0])
				if err != nil {
					return nil, err
				}
				pattern, err := asText("file_find", "pattern", args[1])
				if err != nil {
					return nil, err
				}
				if _, err := filepath.Match(pattern, ""); err != nil {
					return nil, fmt.Errorf("file_find can't use the pattern %q (a [ without its ]?)", pattern)
				}
				if info, err := os.Stat(folder); err != nil {
					return nil, fileProblem(err, folder)
				} else if !info.IsDir() {
					return nil, failed("%q is a file, not a folder to look in", folder)
				}
				var paths []string
				err = filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
					if err != nil {
						// A folder inside that can't be read is left out, so
						// one locked folder doesn't spoil the whole search.
						if path != folder && entry != nil && entry.IsDir() {
							return filepath.SkipDir
						}
						return err
					}
					if matched, _ := filepath.Match(pattern, entry.Name()); matched && !entry.IsDir() {
						paths = append(paths, filepath.ToSlash(path))
					}
					return nil
				})
				if err != nil {
					return nil, fileProblem(err, folder)
				}
				sort.Strings(paths)
				list := &List{}
				for _, path := range paths {
					list.Items = append(list.Items, String{Text: path})
				}
				return list, nil
			},
		},

		// Paths: these only work with the text of a path, so they don't
		// touch the disk and can't fail.
		{
			Name: "file_name", Doc: "The last part of a path: file_name(\"photos/cat.jpg\") is \"cat.jpg\".",
			Params: []Param{
				pathParam,
				{Name: "extension", Doc: "false: without the extension (\"cat\")", Default: Boolean{Value: true}},
			},
			Example: "cmd_print file_name(\"photos/cat.jpg\")\ncmd_print file_name(\"photos/cat.jpg\", extension = false)",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				path, err := asText("file_name", "path", args[0])
				if err != nil {
					return nil, err
				}
				withExtension, isBoolean := args[1].(Boolean)
				if !isBoolean {
					return nil, wrongType("file_name", "extension", "true or false", args[1])
				}
				if path == "" {
					return String{Text: ""}, nil
				}
				name := filepath.Base(filepath.FromSlash(path))
				if !withExtension.Value {
					name = strings.TrimSuffix(name, extension(name))
				}
				return String{Text: name}, nil
			},
		},
		onePath("file_extension", "The end of a file's name from the last dot: \".jpg\" for \"photos/cat.jpg\" (\"\" if there's none).",
			"cmd_print file_extension(\"photos/cat.jpg\")", false,
			func(path string) (Value, error) {
				return String{Text: extension(path)}, nil
			}),
		onePath("file_folder_of", "The folder a path is in: file_folder_of(\"photos/2024/cat.jpg\") is \"photos/2024\" (\".\" if it's here).",
			"cmd_print file_folder_of(\"photos/2024/cat.jpg\")", false,
			func(path string) (Value, error) {
				return String{Text: filepath.ToSlash(filepath.Dir(filepath.FromSlash(path)))}, nil
			}),
		{
			Name: "file_join", Doc: "Puts a folder and a name together into a path, with one / between them.",
			Params: []Param{
				{Name: "folder", Doc: "the folder, like \"photos\" or \"photos/\""},
				{Name: "name", Doc: "what's in it, like \"cat.jpg\" (or more of a path: \"2024/cat.jpg\")"},
			},
			Example: "cmd_print file_join(\"photos\", \"cat.jpg\")",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				folder, err := asText("file_join", "folder", args[0])
				if err != nil {
					return nil, err
				}
				name, err := asText("file_join", "name", args[1])
				if err != nil {
					return nil, err
				}
				return String{Text: filepath.ToSlash(filepath.Join(filepath.FromSlash(folder), filepath.FromSlash(name)))}, nil
			},
		},
		onePath("file_full_path", "The whole path, from the top of the disk: \"notes.txt\" becomes like \"/home/ana/notes.txt\".",
			"cmd_print string_ends_with(file_full_path(\"notes.txt\"), \"/notes.txt\")", false,
			func(path string) (Value, error) {
				full, err := filepath.Abs(filepath.FromSlash(path))
				if err != nil {
					return nil, fmt.Errorf("file_full_path couldn't find the current folder: %v", err)
				}
				return String{Text: filepath.ToSlash(full)}, nil
			}),
		{
			Name: "file_current_folder", Doc: "The full path of the folder ezlang was started in: where paths like \"notes.txt\" are.",
			Example: "cmd_print string_size(file_current_folder()) > 0",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				folder, err := os.Getwd()
				if err != nil {
					return nil, fmt.Errorf("file_current_folder couldn't find the current folder (was it deleted?): %v", err)
				}
				return String{Text: filepath.ToSlash(folder)}, nil
			},
		},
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
		return failed("%q is a folder, so it can't be used as a file (or the folder isn't empty: file_delete path, with_contents = true deletes it with everything in it)", path)
	}
	// Go's message ("open x: ...") is still clear enough for anything else.
	return failed("%v", err)
}

// extension is the end of a file's name from its last dot: ".jpg". A name
// that only starts with a dot (".gitignore") has none: the dot marks a
// hidden file there, not an extension.
func extension(path string) string {
	name := filepath.Base(filepath.FromSlash(path))
	ext := filepath.Ext(name)
	if ext == name {
		return ""
	}
	return ext
}
