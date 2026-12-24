package interpreter

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

// The web_ family: pages and APIs over HTTP (design.md §10). Asking the web
// can fail (no network, a wrong address, an error answer), so it needs attempt.
func webBuiltins() []*Builtin {
	urlParam := Param{Name: "url", Aliases: []string{"address"}, Doc: "the full address, like \"https://example.com\""}
	headersParam := Param{Name: "headers", Doc: "extra headers, as a dictionary: {\"Accept\": \"application/json\"}", Default: Null{}}

	return []*Builtin{
		{
			Name:    "web_get",
			CanFail: true,
			Doc:     "Gets a page (or what an API answers) as text. It fails if there's no answer, or the answer is an error like 404.",
			Params:  []Param{urlParam, headersParam},
			Example: "page = attempt web_get(\"https://example.com\") else \"(no network)\"\ncmd_print string_size(page) > 0",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				answer, err := in.webSend("web_get", "GET", args[0], Null{}, args[1])
				if err != nil {
					return nil, err
				}
				if err := answer.problem(); err != nil {
					return nil, err
				}
				return String{Text: string(answer.body)}, nil
			},
		},
		{
			Name:    "web_post",
			CanFail: true,
			Doc: "Sends data, and gives back the answer as text. A dictionary or list is sent as JSON; text is sent as it is. " +
				"It fails like web_get.",
			Params: []Param{
				urlParam,
				{Name: "data", Doc: "what to send: a dictionary or list (as JSON), or text"},
				headersParam,
			},
			Example: "answer = attempt web_post(\"https://example.com\", {\"name\": \"Ana\"}) else \"\"\ncmd_print string_size(answer) >= 0",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				answer, err := in.webSend("web_post", "POST", args[0], args[1], args[2])
				if err != nil {
					return nil, err
				}
				if err := answer.problem(); err != nil {
					return nil, err
				}
				return String{Text: string(answer.body)}, nil
			},
		},
		{
			Name:    "web_download",
			CanFail: true,
			Doc:     "Downloads something (a page, a picture, a file) and saves it in a file. It fails like web_get.",
			Params: []Param{
				urlParam,
				{Name: "path", Doc: "the file to save it in"},
				headersParam,
			},
			Example: "attempt web_download \"https://example.com\", \"page.html\" else null\nattempt file_delete \"page.html\" else null",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				path, err := asText("web_download", "path", args[1])
				if err != nil {
					return nil, err
				}
				answer, err := in.webSend("web_download", "GET", args[0], Null{}, args[2])
				if err != nil {
					return nil, err
				}
				if err := answer.problem(); err != nil {
					return nil, err
				}
				if err := os.WriteFile(path, answer.body, 0o644); err != nil {
					return nil, fileProblem(err, path)
				}
				return Null{}, nil
			},
		},
		{
			Name:    "web_request",
			CanFail: true,
			Doc: "Asks the web, and gives back the whole answer: answer.status (like 200 or 404), answer.body (text) and " +
				"answer.headers (a dictionary). It only fails if there's no answer at all.",
			Params: []Param{
				urlParam,
				{Name: "method", Doc: "GET, POST, PUT, DELETE, ...", Default: String{Text: "GET"}},
				{Name: "data", Doc: "what to send, if anything (a dictionary or list as JSON, or text)", Default: Null{}},
				headersParam,
			},
			Example: "answer = attempt web_request(\"https://example.com\") else null\nif answer != null { cmd_print answer.status }",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				method, err := asText("web_request", "method", args[1])
				if err != nil {
					return nil, err
				}
				answer, err := in.webSend("web_request", strings.ToUpper(method), args[0], args[2], args[3])
				if err != nil {
					return nil, err
				}
				headers := NewDict()
				var names []string
				for name := range answer.headers {
					names = append(names, name)
				}
				sort.Strings(names)
				for _, name := range names {
					headers.Set(String{Text: name}, String{Text: strings.Join(answer.headers[name], ", ")})
				}
				return &Data{Group: in.responseGroup, Values: []Value{
					Number{Int: int64(answer.status)}, String{Text: string(answer.body)}, headers,
				}}, nil
			},
		},
	}
}

// webAnswer is what came back from the web.
type webAnswer struct {
	address    string
	status     int
	statusText string
	body       []byte
	headers    http.Header
}

// problem is the failure for an error answer (400 and up), or nil.
func (a *webAnswer) problem() error {
	if a.status >= 400 {
		return failed("%s answered %s", a.address, a.statusText)
	}
	return nil
}

// webSend sends a request and reads the whole answer. data is Null (nothing
// to send), text, or something to send as JSON.
func (in *Interpreter) webSend(builtin, method string, address, data, headers Value) (*webAnswer, error) {
	text, err := asText(builtin, "url", address)
	if err != nil {
		return nil, err
	}
	parsed, err := url.Parse(text)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("%s needs a full address that starts with http:// or https://, but got %q (like https://example.com)", builtin, text)
	}

	var body io.Reader
	contentType := ""
	switch d := data.(type) {
	case Null:
	case String:
		body, contentType = strings.NewReader(d.Text), "text/plain; charset=utf-8"
	case *List, *Dict, *Data:
		encoded, err := writeJSON(d, false)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", builtin, err)
		}
		body, contentType = strings.NewReader(encoded), "application/json"
	default:
		return nil, wrongType(builtin, "data", "a dictionary, a list, or text", data)
	}

	request, err := http.NewRequest(method, text, body)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", builtin, err)
	}
	request.Header.Set("User-Agent", in.UserAgent)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	if _, isNull := headers.(Null); !isNull {
		extra, err := asDict(builtin, "headers", headers)
		if err != nil {
			return nil, err
		}
		for i, name := range extra.keys {
			request.Header.Set(Show(name), Show(extra.values[i]))
		}
	}

	if in.webClient == nil {
		in.webClient = &http.Client{Timeout: 30 * time.Second}
	}
	response, err := in.webClient.Do(request)
	if err != nil {
		return nil, failed("couldn't reach %s: %s", parsed.Host, plainWebError(err))
	}
	defer func() { _ = response.Body.Close() }()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, failed("the answer from %s broke off: %v", parsed.Host, err)
	}
	return &webAnswer{
		address:    parsed.Host + parsed.Path,
		status:     response.StatusCode,
		statusText: response.Status,
		body:       content,
		headers:    response.Header,
	}, nil
}

// plainWebError says why there was no answer, without Go's long wrapping
// ("Get \"https://...\": dial tcp: lookup ...").
func plainWebError(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
		if urlErr.Timeout() {
			return "no answer within 30 seconds"
		}
	}
	message := err.Error()
	switch {
	case strings.Contains(message, "no such host"):
		return "there's no such address (is it spelled right? is there a network?)"
	case strings.Contains(message, "connection refused"):
		return "nothing answers there (is the server running?)"
	}
	return message
}
