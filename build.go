package main

import (
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"ezlang/ast"
	"ezlang/check"
	"ezlang/interpreter"
	"ezlang/parser"
)

// `ezlang build` (design.md §2): a built program is the ezlang program with
// a script attached at its end:
//
//	[the ezlang program][the bundle][the bundle's length: 8 bytes][builtMark: 8 bytes]
//
// The end is fixed in size, so a program can check whether it carries a
// script by reading only its last 16 bytes. Every OS ignores data after the
// program itself, so the attached script doesn't get in the way.

// builtMark ends every built program. The 2 is a version: 1 carried only the
// script; 2 carries a bundle (the script and its modules, as JSON).
const builtMark = "EZBUILT2"

const footerSize = 8 + len(builtMark)

// attachScript gives a built program: program with script attached.
func attachScript(program, script []byte) []byte {
	built := append(append([]byte(nil), withoutScript(program)...), script...)
	built = binary.LittleEndian.AppendUint64(built, uint64(len(script)))
	return append(built, builtMark...)
}

// attachedScript finds the script attached to a built program, if any.
func attachedScript(program []byte) ([]byte, bool) {
	if len(program) < footerSize || string(program[len(program)-len(builtMark):]) != builtMark {
		return nil, false
	}
	length := binary.LittleEndian.Uint64(program[len(program)-footerSize:])
	if length > uint64(len(program)-footerSize) {
		return nil, false
	}
	end := len(program) - footerSize
	return program[end-int(length) : end], true
}

// withoutScript is the program without an attached script, so building from
// a built program doesn't pile scripts up.
func withoutScript(program []byte) []byte {
	if script, found := attachedScript(program); found {
		return program[:len(program)-footerSize-len(script)]
	}
	return program
}

// embeddedScript is the script attached to this very program, if it was made
// with ezlang build. It reads only the end of the file, so plain ezlang
// starts just as fast.
func embeddedScript() (string, bool) {
	path, err := os.Executable()
	if err != nil {
		return "", false
	}
	file, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer func() { _ = file.Close() }() // only read from, so closing can't lose anything
	info, err := file.Stat()
	if err != nil || info.Size() < int64(footerSize) {
		return "", false
	}

	footer := make([]byte, footerSize)
	if _, err := file.ReadAt(footer, info.Size()-int64(footerSize)); err != nil || string(footer[8:]) != builtMark {
		return "", false
	}
	length := int64(binary.LittleEndian.Uint64(footer))
	if length > info.Size()-int64(footerSize) {
		return "", false
	}
	script := make([]byte, length)
	if _, err := file.ReadAt(script, info.Size()-int64(footerSize)-length); err != nil {
		return "", false
	}
	return string(script), true
}

// bundle is what a built program carries: the script, and every module it
// uses (by the path the interpreter looks them up with, relative to the
// script's folder).
type bundle struct {
	Main    string            `json:"main"`
	Modules map[string]string `json:"modules"`
}

// runBuilt runs the script of a built program, with its modules read from
// the program itself. Warnings aren't shown: they're for whoever wrote the
// script, not for whoever runs the program.
func runBuilt(payload string, out, errOut io.Writer) int {
	var carried bundle
	if err := json.Unmarshal([]byte(payload), &carried); err != nil {
		fmt.Fprintln(errOut, "internal error: this program's script is damaged:", err)
		return 1
	}
	options := runOptions{input: os.Stdin, args: os.Args[1:], path: "main.ez"}
	options.terminal = terminalOf(out)
	options.readModule = func(path string) ([]byte, error) {
		if source, found := carried.Modules[path]; found {
			return []byte(source), nil
		}
		return nil, fmt.Errorf("%s isn't in this program", path)
	}
	return runSource(carried.Main, out, errOut, options)
}

// collectModules finds every module a script uses (and the modules they
// use), for ezlang build. The paths are worked out like the interpreter
// does, so the built program finds them under the same names.
func collectModules(scriptPath string, errOut io.Writer) (map[string]string, bool) {
	modules := map[string]string{}
	folder := filepath.Dir(scriptPath)

	var visit func(from, source string) bool
	visit = func(from, source string) bool {
		program, problems := parser.Parse(source)
		if len(problems) > 0 {
			if from != "main.ez" { // main.ez is only the script's name inside the built program
				for _, problem := range problems {
					problem.InFile(from)
				}
			}
			printErrors(source, problems, errOut)
			return false
		}
		for _, statement := range program.Statements {
			use, isUse := statement.(*ast.UseStatement)
			if !isUse {
				continue
			}
			path := filepath.ToSlash(filepath.Clean(filepath.Join(filepath.Dir(from), filepath.FromSlash(use.Path))))
			if _, seen := modules[path]; seen {
				continue
			}
			content, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(path)))
			if err != nil {
				usedIn := from
				if from == "main.ez" {
					usedIn = scriptPath // main.ez is only the name inside the built program
				}
				fmt.Fprintf(errOut, "can't find the module %s (used on line %d of %s)\n", path, use.Start.Line, usedIn)
				return false
			}
			modules[path] = string(content)
			if !visit(path, string(content)) {
				return false
			}
		}
		return true
	}
	ok := visit("main.ez", readOrEmpty(scriptPath))
	return modules, ok
}

func readOrEmpty(path string) string {
	content, _ := os.ReadFile(path)
	return string(content)
}

// The OS and processor names people use, and Go's names for them.
var osNames = map[string]string{
	"windows": "windows", "linux": "linux", "mac": "darwin", "macos": "darwin", "darwin": "darwin",
}
var archNames = map[string]string{
	"amd64": "amd64", "x64": "amd64", "x86_64": "amd64", "arm64": "arm64", "aarch64": "arm64",
}

// buildCommand is `ezlang build [--for os] [--arch arch] [-o output] file.ez`.
func buildCommand(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("ezlang build", flag.ContinueOnError)
	flags.SetOutput(errOut)
	forOS := flags.String("for", "", "the OS to build for: windows, linux or mac (default: this one)")
	forArch := flags.String("arch", "", "the processor: amd64 or arm64 (default: this one)")
	output := flags.String("o", "", "the name of the program to make (default: the script's name)")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "usage: ezlang build [--for windows|linux|mac] [--arch amd64|arm64] [-o name] file.ez")
		flags.PrintDefaults()
	}
	// Flags may also come after the file: ezlang build game.ez --for windows.
	if err := flags.Parse(moveFlagsFirst(args)); err != nil {
		return 2
	}
	if flags.NArg() != 1 {
		flags.Usage()
		return 2
	}

	goos, goarch := runtime.GOOS, runtime.GOARCH
	if *forOS != "" {
		if goos = osNames[strings.ToLower(*forOS)]; goos == "" {
			fmt.Fprintf(errOut, "ezlang build can't build for %q: use windows, linux or mac\n", *forOS)
			return 2
		}
	}
	if *forArch != "" {
		if goarch = archNames[strings.ToLower(*forArch)]; goarch == "" {
			fmt.Fprintf(errOut, "ezlang build doesn't know the processor %q: use amd64 or arm64\n", *forArch)
			return 2
		}
	}

	path := flags.Arg(0)
	script, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(errOut, "can't read %s: %v\n", path, err)
		return 1
	}
	modules, modulesOK := collectModules(path, errOut)
	if !modulesOK || !scriptIsSound(string(script), errOut) {
		fmt.Fprintf(errOut, "\nnot built: fix the errors in %s first\n", path)
		return 1
	}
	payload, err := json.Marshal(bundle{Main: string(script), Modules: modules})
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}

	program, err := runtimeFor(goos, goarch)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}

	name := *output
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	if goos == "windows" && !strings.HasSuffix(strings.ToLower(name), ".exe") {
		name += ".exe"
	}
	if err := os.WriteFile(name, attachScript(program, payload), 0o755); err != nil {
		fmt.Fprintf(errOut, "can't write %s: %v\n", name, err)
		return 1
	}
	fmt.Fprintf(out, "built %s (for %s, %s)\n", name, userOSName(goos), goarch)
	return 0
}

// scriptIsSound parses and checks a script before it's built, so a broken
// program never gets made. Warnings are shown, but don't stop the build.
func scriptIsSound(source string, errOut io.Writer) bool {
	program, errors := parser.Parse(source)
	if len(errors) > 0 {
		printErrors(source, errors, errOut)
		return false
	}
	problems, warnings := check.Program(program, interpreter.New(io.Discard).CanFailBuiltins())
	if len(warnings) > 0 {
		printErrors(source, warnings, errOut)
		fmt.Fprintln(errOut)
	}
	if len(problems) > 0 {
		printErrors(source, problems, errOut)
		return false
	}
	return true
}

// runtimeFor gives the ezlang program for an OS and processor: this very
// program, or one from the runtimes folder next to it.
func runtimeFor(goos, goarch string) ([]byte, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("ezlang build can't find its own program: %v", err)
	}
	if goos == runtime.GOOS && goarch == runtime.GOARCH {
		return os.ReadFile(self)
	}

	name := fmt.Sprintf("ezlang-%s-%s", userOSName(goos), goarch)
	if goos == "windows" {
		name += ".exe"
	}
	path := filepath.Join(filepath.Dir(self), "runtimes", name)
	program, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("to build for %s, ezlang needs its own %s version: %s\n"+
			"make it (and the ones for every other OS) with: make runtimes", userOSName(goos), userOSName(goos), path)
	}
	return program, nil
}

// userOSName is the name people use: mac, not darwin.
func userOSName(goos string) string {
	if goos == "darwin" {
		return "mac"
	}
	return goos
}

// moveFlagsFirst lets flags come after the file name: Go's flag package
// stops at the first argument that isn't a flag.
func moveFlagsFirst(args []string) []string {
	var flags, rest []string
	for i := 0; i < len(args); i++ {
		if strings.HasPrefix(args[i], "-") {
			flags = append(flags, args[i])
			if !strings.Contains(args[i], "=") && i+1 < len(args) {
				flags = append(flags, args[i+1]) // the flag's value
				i++
			}
			continue
		}
		rest = append(rest, args[i])
	}
	return append(flags, rest...)
}

// terminalOf gives out as a terminal, or nil if it isn't one.
func terminalOf(out io.Writer) *os.File {
	if file, isFile := out.(*os.File); isFile && isTerminal(file) {
		enableTerminalColors(file)
		return file
	}
	return nil
}
