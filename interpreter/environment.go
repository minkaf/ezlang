package interpreter

// Environment holds the variables. For now there is one, for the whole
// script. Functions (slice 5) will give each call its own, pointing back to
// the one it was made in.
type Environment struct {
	values map[string]Value
}

func NewEnvironment() *Environment {
	return &Environment{values: map[string]Value{}}
}

// Get returns the variable's value, and false if there is no such variable.
func (e *Environment) Get(name string) (Value, bool) {
	value, found := e.values[name]
	return value, found
}

func (e *Environment) Set(name string, value Value) {
	e.values[name] = value
}

// Names lists every variable, for "did you mean" suggestions.
func (e *Environment) Names() []string {
	names := make([]string, 0, len(e.values))
	for name := range e.values {
		names = append(names, name)
	}
	return names
}

func (e *Environment) Delete(name string) {
	delete(e.values, name)
}
