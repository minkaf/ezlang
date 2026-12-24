package interpreter

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"ezlang/ast"
	"ezlang/check"
	"ezlang/parser"
	"ezlang/report"
)

// Modules: `use "tools/my_tools.ez"` (design.md §7).

// use makes the module of a use statement (loading it the first time) and
// gives it its name here.
func (in *Interpreter) use(s *ast.UseStatement) *report.Error {
	module, err := in.loadModule(s)
	if err != nil {
		return err
	}
	if _, isBuiltin := in.builtins[s.Name]; isBuiltin {
		return errorAt(s, fmt.Sprintf("the module would be called %s, but that's a builtin's name", s.Name),
			"rename the file")
	}
	if value, found := in.variables.GetLocal(s.Name); found && value != Value(module) {
		return errorAt(s, fmt.Sprintf("%s is already a name in this file, so the module can't be called that", s.Name),
			"rename the file, or the other "+s.Name)
	}
	in.variables.SetLocal(s.Name, module)
	return nil
}

// loadModule finds, reads, checks and runs a module, once: the next use of
// the same file gets the same module.
func (in *Interpreter) loadModule(s *ast.UseStatement) (*Module, *report.Error) {
	path := in.modulePath(s.Path)
	if module, done := in.modules[path]; done {
		return module, nil
	}
	if in.loading[path] {
		return nil, errorAt(s, fmt.Sprintf("%s is already being loaded: two files use each other", path),
			"files can't use each other; move what they share into a third file that both use")
	}

	content, readErr := in.ReadModule(path)
	if readErr != nil {
		return nil, errorAt(s, fmt.Sprintf("can't find the module %s", path),
			"the path is from the folder of the file that has the use")
	}
	source := string(content)
	in.Sources[path] = source

	program, problems := parser.Parse(source)
	if len(problems) > 0 {
		problems[0].InFile(path)
		return nil, problems[0]
	}
	if problems, _ := check.Program(program, in.CanFailBuiltins()); len(problems) > 0 {
		problems[0].InFile(path) // warnings only show for the file being run
		return nil, problems[0]
	}

	// The module runs in its own environment: it sees builtins, but not the
	// variables of the file that uses it.
	module := &Module{Name: s.Name, Path: path, Env: NewEnvironment()}
	in.loading[path] = true
	savedVariables, savedFile, savedLoopDepth := in.variables, in.currentFile, in.loopDepth
	in.variables, in.currentFile, in.loopDepth = module.Env, path, 0
	_, err := in.executeBody(program.Statements)
	in.variables, in.currentFile, in.loopDepth = savedVariables, savedFile, savedLoopDepth
	delete(in.loading, path)

	if err != nil {
		if err.Failure {
			err = unhandled(err) // nothing in the module attempted it
		}
		err.InFile(path)
		return nil, err
	}
	in.modules[path] = module
	return module, nil
}

// modulePath is where a module is: its path from the folder of the file that
// has the use, written with / on every OS.
func (in *Interpreter) modulePath(path string) string {
	from := in.currentFile
	if from == "" {
		from = in.MainFile
	}
	return filepath.ToSlash(filepath.Clean(filepath.Join(filepath.Dir(from), filepath.FromSlash(path))))
}

// readModuleFile is how modules are read, unless ReadModule says otherwise
// (a built program reads them from itself).
func readModuleFile(path string) ([]byte, error) {
	return os.ReadFile(filepath.FromSlash(path))
}

// SourceOf gives the code of a module, for showing an error in it.
func (in *Interpreter) SourceOf(path string) (string, bool) {
	source, found := in.Sources[path]
	return source, found
}

// moduleMember is `my_tools.draw_board`: something at a module's top level.
func moduleMember(module *Module, e *ast.FieldExpression) (Value, *report.Error) {
	if value, found := module.Env.GetLocal(e.Field.Name); found {
		return value, nil
	}
	hint := fmt.Sprintf("help %s shows what it has", module.Name)
	if suggestion := closest(e.Field.Name, module.Env.Names()); suggestion != "" {
		hint = fmt.Sprintf("did you mean '%s'?", suggestion)
	}
	return nil, errorAt(e.Field, fmt.Sprintf("the module %s has no '%s'", module.Name, e.Field.Name), hint)
}

// helpModule lists what a module has.
func helpModule(module *Module) string {
	names := module.Env.Names()
	sort.Strings(names)
	var functions, groups, variables []string
	for _, name := range names {
		value, _ := module.Env.GetLocal(name)
		switch v := value.(type) {
		case *Function:
			functions = append(functions, "  "+signatureOf(v))
		case *DataGroup:
			groups = append(groups, "  "+name)
		case *Module:
			// a module it uses itself: not part of what it offers
		default:
			variables = append(variables, fmt.Sprintf("  %s = %s", name, ShowQuoted(value)))
		}
	}
	text := fmt.Sprintf("The module %s (%s). Use what it has with a dot: %s.name\n", module.Name, module.Path, module.Name)
	for _, part := range []struct {
		title string
		lines []string
	}{{"Functions", functions}, {"Data groups", groups}, {"Variables", variables}} {
		if len(part.lines) > 0 {
			text += "\n" + part.title + ":\n"
			for _, line := range part.lines {
				text += line + "\n"
			}
		}
	}
	return text
}
