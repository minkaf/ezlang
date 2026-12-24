package interpreter

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"

	"ezlang/report"
)

// The web server: web_serve and web_response (design.md §10).
//
// Go's HTTP server handles every request in its own goroutine, but the
// interpreter can only run one thing at a time. So a lock lets one request
// at a time run the ezlang handler: requests arrive in parallel, and wait
// their turn.

func webServerBuiltins() []*Builtin {
	return []*Builtin{
		{
			Name:    "web_serve",
			CanFail: true,
			Doc: "Runs a small web server. For every request, it calls your function with the request " +
				"(request.method, .path, .query, .body, .headers), and sends back what the function gives: " +
				"text (a page), a dictionary or list (JSON), or a web_response. Ctrl+C stops it. " +
				"It fails if the port is already in use.",
			Params: []Param{
				{Name: "port", Doc: "the port to listen on, like 8080 (then visit http://localhost:8080)"},
				{Name: "handler", Doc: "a function that gets a request and gives the answer"},
			},
			Example: "define page(request) -> \"<h1>Hello from ${request.path}</h1>\"\n" +
				"-- attempt web_serve 8080, page    (it runs until Ctrl+C)\ncmd_print page",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				port, err := asWhole("web_serve", "port", args[0])
				if err != nil {
					return nil, err
				}
				if port < 1 || port > 65535 {
					return nil, fmt.Errorf("web_serve: the port must be from 1 to 65535, but got %d", port)
				}
				if !isFunction(args[1]) {
					return nil, wrongType("web_serve", "handler", "a function", args[1])
				}
				listener, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
				if err != nil {
					return nil, failed("can't serve on port %d: %s", port, plainListenError(err))
				}
				fmt.Fprintf(in.out, "Serving on http://localhost:%d (Ctrl+C to stop)\n", port)
				err = http.Serve(listener, in.webHandler(args[1]))
				return nil, failed("the server stopped: %v", err)
			},
		},
		{
			Name: "web_response",
			Doc: "An answer for a web_serve handler, with a status of your choice (like 404), " +
				"and the type of what's sent, if it's not the usual.",
			Params: []Param{
				{Name: "body", Doc: "what to send: text, or a dictionary or list (as JSON)"},
				{Name: "status", Doc: "the status: 200 is fine, 404 is not found, ...", Default: Number{Int: 200}},
				{Name: "type", Aliases: []string{"content_type"}, Doc: "the type, like \"text/csv\" (if left out: from the body)", Default: Null{}},
			},
			Example: "answer = web_response(\"There's nothing here\", status = 404)\ncmd_print answer.status",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				status, err := asWhole("web_response", "status", args[1])
				if err != nil {
					return nil, err
				}
				if status < 100 || status > 599 {
					return nil, fmt.Errorf("web_response: a status is from 100 to 599, but got %d", status)
				}
				headers := NewDict()
				if _, isNull := args[2].(Null); !isNull {
					kind, err := asText("web_response", "type", args[2])
					if err != nil {
						return nil, err
					}
					headers.Set(String{Text: "Content-Type"}, String{Text: kind})
				}
				return &Data{Group: in.responseGroup, Values: []Value{Number{Int: status}, args[0], headers}}, nil
			},
		},
	}
}

// webHandler is the http.Handler that runs an ezlang function for each request.
func (in *Interpreter) webHandler(handler Value) http.Handler {
	var oneAtATime sync.Mutex
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)

		oneAtATime.Lock()
		defer oneAtATime.Unlock()

		request := in.requestValue(r, body)
		result, err := in.callValue(handler, []Value{request})
		status, kind, content := 500, "text/plain; charset=utf-8", "Something went wrong in the program: see its terminal.\n"
		if err == nil {
			status, kind, content, err = webAnswerFor(result)
		}
		if err != nil {
			in.showServeError(err)
			status, kind, content = 500, "text/plain; charset=utf-8", "Something went wrong in the program: see its terminal.\n"
		}

		w.Header().Set("Content-Type", kind)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, content)
		fmt.Fprintf(in.out, "%s %s -> %d\n", r.Method, r.URL.RequestURI(), status)
	})
}

// requestValue is the `request` a handler gets.
func (in *Interpreter) requestValue(r *http.Request, body []byte) Value {
	query := NewDict()
	var keys []string
	for key := range r.URL.Query() {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		query.Set(String{Text: key}, String{Text: r.URL.Query().Get(key)})
	}
	headers := NewDict()
	var names []string
	for name := range r.Header {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		headers.Set(String{Text: name}, String{Text: strings.Join(r.Header[name], ", ")})
	}
	return &Data{Group: in.requestGroup, Values: []Value{
		String{Text: r.Method}, String{Text: r.URL.Path}, query, String{Text: string(body)}, headers,
	}}
}

// webAnswerFor turns what a handler gave back into a status, a type and the
// content to send.
func webAnswerFor(result Value) (int, string, string, error) {
	status, extraType := 200, ""
	if response, isResponse := result.(*Data); isResponse && response.Group.Name == "Response" {
		status = int(response.Values[0].(Number).Int)
		if headers, isDict := response.Values[2].(*Dict); isDict {
			if kind, found := headers.Get(String{Text: "Content-Type"}); found {
				extraType = Show(kind)
			}
		}
		result = response.Values[1]
	}

	kind, content := "", ""
	switch r := result.(type) {
	case String:
		kind, content = "text/plain; charset=utf-8", r.Text
		if strings.HasPrefix(strings.TrimSpace(r.Text), "<") {
			kind = "text/html; charset=utf-8"
		}
	case *List, *Dict, *Data:
		text, err := writeJSON(r, false)
		if err != nil {
			return 0, "", "", fmt.Errorf("the handler's answer can't be sent: %v", err)
		}
		kind, content = "application/json", text
	case Null:
		kind = "text/plain; charset=utf-8"
	default:
		return 0, "", "", fmt.Errorf("the handler gave back %s; it should give text, a dictionary or list, or a web_response", aType(result))
	}
	if extraType != "" {
		kind = extraType
	}
	return status, kind, content, nil
}

// showServeError shows a mistake made while answering a request. The server
// keeps going: one broken page shouldn't stop all of them.
func (in *Interpreter) showServeError(err error) {
	var problem *report.Error
	if errors.As(err, &problem) && in.ShowError != nil {
		in.ShowError(problem)
		return
	}
	if in.ErrOut != nil {
		fmt.Fprintf(in.ErrOut, "error while answering a request: %v\n", err)
	}
}

func plainListenError(err error) string {
	if strings.Contains(err.Error(), "address already in use") {
		return "something else is already using it"
	}
	if strings.Contains(err.Error(), "permission denied") {
		return "not allowed (ports below 1024 often need special rights; try 8080)"
	}
	return err.Error()
}
