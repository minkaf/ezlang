package interpreter

import "fmt"

// The stack_ and queue_ families (design.md §8). The verbs match a pile of
// plates (put, take, peek) and a line at a shop (join, next).
func stackBuiltins() []*Builtin {
	stackParam := Param{Name: "stack", Doc: "the stack"}
	queueParam := Param{Name: "queue", Doc: "the queue"}
	itemParam := Param{Name: "item", Aliases: []string{"value"}, Doc: "the item"}

	asStack := func(builtin string, value Value) (*Stack, error) {
		if stack, isStack := value.(*Stack); isStack {
			return stack, nil
		}
		return nil, wrongType(builtin, "stack", "a stack (made with stack_new())", value)
	}
	asQueue := func(builtin string, value Value) (*Queue, error) {
		if queue, isQueue := value.(*Queue); isQueue {
			return queue, nil
		}
		return nil, wrongType(builtin, "queue", "a queue (made with queue_new())", value)
	}

	return []*Builtin{
		{
			Name:    "stack_new",
			Doc:     "Makes a new, empty stack: a pile where the last item put on is the first taken off.",
			Example: "plates = stack_new()\ncmd_print plates",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				return &Stack{}, nil
			},
		},
		{
			Name:    "stack_put",
			Aliases: []string{"stack_push"},
			Doc:     "Puts an item on top of the stack.",
			Params:  []Param{stackParam, itemParam},
			Example: "plates = stack_new()\nstack_put plates, \"red\"\nstack_put plates, \"blue\"\ncmd_print plates",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				stack, err := asStack("stack_put", args[0])
				if err != nil {
					return nil, err
				}
				stack.Items = append(stack.Items, args[1])
				return Null{}, nil
			},
		},
		{
			Name:    "stack_take",
			Aliases: []string{"stack_pop"},
			Doc:     "Takes the top item off the stack and gives it back. It's a mistake to take from an empty stack.",
			Params:  []Param{stackParam},
			Example: "plates = stack_new()\nstack_put plates, \"red\"\ntop = stack_take(plates)\ncmd_print top",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				stack, err := asStack("stack_take", args[0])
				if err != nil {
					return nil, err
				}
				if len(stack.Items) == 0 {
					return nil, fmt.Errorf("the stack is empty, nothing to take (check with stack_is_empty first)")
				}
				top := stack.Items[len(stack.Items)-1]
				stack.Items = stack.Items[:len(stack.Items)-1]
				return top, nil
			},
		},
		{
			Name:    "stack_peek",
			Aliases: []string{"stack_top"},
			Doc:     "The top item, without taking it off. It's a mistake to peek at an empty stack.",
			Params:  []Param{stackParam},
			Example: "plates = stack_new()\nstack_put plates, \"red\"\ncmd_print stack_peek(plates)",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				stack, err := asStack("stack_peek", args[0])
				if err != nil {
					return nil, err
				}
				if len(stack.Items) == 0 {
					return nil, fmt.Errorf("the stack is empty, nothing to peek at")
				}
				return stack.Items[len(stack.Items)-1], nil
			},
		},
		{
			Name:    "stack_size",
			Doc:     "How many items are on the stack.",
			Params:  []Param{stackParam},
			Example: "cmd_print stack_size(stack_new())",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				stack, err := asStack("stack_size", args[0])
				if err != nil {
					return nil, err
				}
				return Number{Int: int64(len(stack.Items))}, nil
			},
		},
		{
			Name:    "stack_is_empty",
			Doc:     "Whether the stack has no items: true or false.",
			Params:  []Param{stackParam},
			Example: "cmd_print stack_is_empty(stack_new())",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				stack, err := asStack("stack_is_empty", args[0])
				if err != nil {
					return nil, err
				}
				return Boolean{Value: len(stack.Items) == 0}, nil
			},
		},
		{
			Name:    "queue_new",
			Doc:     "Makes a new, empty queue: a line where the first to join is the first out.",
			Example: "line = queue_new()\ncmd_print line",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				return &Queue{}, nil
			},
		},
		{
			Name:    "queue_join",
			Aliases: []string{"queue_push", "enqueue"},
			Doc:     "Adds an item at the back of the queue.",
			Params:  []Param{queueParam, itemParam},
			Example: "line = queue_new()\nqueue_join line, \"Ana\"\nqueue_join line, \"Bo\"\ncmd_print line",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				queue, err := asQueue("queue_join", args[0])
				if err != nil {
					return nil, err
				}
				queue.Items = append(queue.Items, args[1])
				return Null{}, nil
			},
		},
		{
			Name:    "queue_next",
			Aliases: []string{"queue_pop", "dequeue"},
			Doc:     "Takes the item at the front of the queue and gives it back. It's a mistake to take from an empty queue.",
			Params:  []Param{queueParam},
			Example: "line = queue_new()\nqueue_join line, \"Ana\"\ncmd_print queue_next(line)",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				queue, err := asQueue("queue_next", args[0])
				if err != nil {
					return nil, err
				}
				if len(queue.Items) == 0 {
					return nil, fmt.Errorf("the queue is empty, nobody is next (check with queue_is_empty first)")
				}
				next := queue.Items[0]
				queue.Items = queue.Items[1:]
				return next, nil
			},
		},
		{
			Name:    "queue_peek",
			Aliases: []string{"queue_front"},
			Doc:     "The item at the front, without taking it out. It's a mistake to peek at an empty queue.",
			Params:  []Param{queueParam},
			Example: "line = queue_new()\nqueue_join line, \"Ana\"\ncmd_print queue_peek(line)",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				queue, err := asQueue("queue_peek", args[0])
				if err != nil {
					return nil, err
				}
				if len(queue.Items) == 0 {
					return nil, fmt.Errorf("the queue is empty, nothing to peek at")
				}
				return queue.Items[0], nil
			},
		},
		{
			Name:    "queue_size",
			Doc:     "How many items are in the queue.",
			Params:  []Param{queueParam},
			Example: "cmd_print queue_size(queue_new())",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				queue, err := asQueue("queue_size", args[0])
				if err != nil {
					return nil, err
				}
				return Number{Int: int64(len(queue.Items))}, nil
			},
		},
		{
			Name:    "queue_is_empty",
			Doc:     "Whether the queue has no items: true or false.",
			Params:  []Param{queueParam},
			Example: "cmd_print queue_is_empty(queue_new())",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				queue, err := asQueue("queue_is_empty", args[0])
				if err != nil {
					return nil, err
				}
				return Boolean{Value: len(queue.Items) == 0}, nil
			},
		},
	}
}
