package main

import (
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"ezlang/format"
)

// fmtCommand is `ezlang fmt [--check] file.ez folder ...` (design.md §2). A
// folder means every .ez file in it, and in the folders inside it.
func fmtCommand(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("ezlang fmt", flag.ContinueOnError)
	flags.SetOutput(errOut)
	check := flags.Bool("check", false, "only list the files that aren't formatted (exit code 1 if any)")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "usage: ezlang fmt [--check] file.ez folder ...")
		flags.PrintDefaults()
	}
	if err := flags.Parse(moveFlagsFirst(args)); err != nil {
		return 2
	}
	if flags.NArg() == 0 {
		flags.Usage()
		return 2
	}

	files, err := ezFiles(flags.Args())
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	exitCode := 0
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			fmt.Fprintf(errOut, "can't read %s: %v\n", file, err)
			exitCode = 1
			continue
		}
		source := string(content)
		formatted, problems, err := format.Source(source)
		switch {
		case len(problems) > 0:
			fmt.Fprintf(errOut, "%s isn't formatted, because of these errors:\n", file)
			printErrors(source, problems, errOut)
			exitCode = 1
		case err != nil:
			fmt.Fprintf(errOut, "%s: %v\n", file, err)
			exitCode = 1
		case formatted == source:
			// already formatted
		case *check:
			fmt.Fprintln(out, file)
			exitCode = 1
		default:
			if err := os.WriteFile(file, []byte(formatted), 0o644); err != nil {
				fmt.Fprintf(errOut, "can't write %s: %v\n", file, err)
				exitCode = 1
				continue
			}
			fmt.Fprintf(out, "formatted %s\n", file)
		}
	}
	return exitCode
}

// ezFiles turns the paths given to ezlang fmt into files: a folder gives
// every .ez file in it, and in the folders inside it.
func ezFiles(paths []string) ([]string, error) {
	var files []string
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("there's no file or folder at %s", path)
		}
		if !info.IsDir() {
			files = append(files, path)
			continue
		}
		err = filepath.WalkDir(path, func(file string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() && strings.HasSuffix(file, ".ez") {
				files = append(files, file)
			}
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}
