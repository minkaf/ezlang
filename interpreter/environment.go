package interpreter

// Environment holds variables. The script has one; each function call gets a
// new one whose outer is the environment the function was defined in. So a
// function sees the variables around its define (a closure), and its own
// variables disappear when it ends.
type Environment struct {
	values map[string]Value
	outer  *Environment // nil for the script's own environment
}

func NewEnvironment() *Environment {
	return &Environment{values: map[string]Value{}}
}

// NewInnerEnvironment makes the environment for a function call.
func NewInnerEnvironment(outer *Environment) *Environment {
	return &Environment{values: map[string]Value{}, outer: outer}
}

// Get finds a variable here or in any outer environment. It returns false if
// there is no such variable.
func (e *Environment) Get(name string) (Value, bool) {
	for env := e; env != nil; env = env.outer {
		if value, found := env.values[name]; found {
			return value, true
		}
	}
	return nil, false
}

// Set is what `name = value` does (design.md §5): if the variable already
// exists here or in an outer environment, that one is changed. Otherwise a
// new variable is made here.
func (e *Environment) Set(name string, value Value) {
	for env := e; env != nil; env = env.outer {
		if _, found := env.values[name]; found {
			env.values[name] = value
			return
		}
	}
	e.values[name] = value
}

// GetLocal and SetLocal only look at this environment, not the outer ones.
// Used for parameters (always the function's own) and for `round`.
func (e *Environment) GetLocal(name string) (Value, bool) {
	value, found := e.values[name]
	return value, found
}

func (e *Environment) SetLocal(name string, value Value) {
	e.values[name] = value
}

// Delete removes a variable from this environment only.
func (e *Environment) Delete(name string) {
	delete(e.values, name)
}

// Names lists every variable visible from here, for "did you mean" suggestions.
func (e *Environment) Names() []string {
	var names []string
	for env := e; env != nil; env = env.outer {
		for name := range env.values {
			names = append(names, name)
		}
	}
	return names
}
