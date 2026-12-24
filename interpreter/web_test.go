package interpreter

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ezlang/parser"
)

// runWith runs ezlang code (with WEB standing for the test server's address)
// and gives what it printed, or the error.
func runWith(t *testing.T, server *httptest.Server, code string) string {
	t.Helper()
	code = strings.ReplaceAll(code, "WEB", server.URL)
	program, errors := parser.Parse(code)
	if len(errors) > 0 {
		t.Fatalf("doesn't parse: %s\n%s", errors[0].Message, code)
	}
	var out bytes.Buffer
	in := New(&out)
	if err := in.Run(program); err != nil {
		return out.String() + "error: " + err.Message
	}
	return out.String()
}

func testServer(t *testing.T) *httptest.Server {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/hello":
			_, _ = io.WriteString(w, "hello from the web")
		case "/echo":
			body, _ := io.ReadAll(r.Body)
			w.Header().Set("X-Got-Type", r.Header.Get("Content-Type"))
			_, _ = io.WriteString(w, r.Method+" "+string(body)+" "+r.Header.Get("X-Token")+" "+r.Header.Get("User-Agent"))
		case "/json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"name": "Ana", "scores": [3, 1.5], "ok": true, "none": null}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestWebGet(t *testing.T) {
	server := testServer(t)
	got := runWith(t, server, `cmd_print attempt web_get("WEB/hello")`)
	if got != "hello from the web\n" {
		t.Errorf("got %q", got)
	}

	// An error answer is a failure, which attempt can handle.
	got = runWith(t, server, `attempt web_get("WEB/missing") handle problem { cmd_print problem.message }`)
	if !strings.Contains(got, "/missing answered 404 Not Found") {
		t.Errorf("got %q", got)
	}
}

func TestWebPost(t *testing.T) {
	server := testServer(t)
	got := runWith(t, server, `cmd_print attempt web_post("WEB/echo", {"a": 1}, headers = {"X-Token": "secret"})`)
	if got != "POST {\"a\":1} secret ezlang\n" {
		t.Errorf("a dictionary is sent as JSON, with the headers: got %q", got)
	}
	got = runWith(t, server, `answer = attempt web_request("WEB/echo", method = "put", data = "plain")
cmd_print answer.body
cmd_print answer.headers["X-Got-Type"]`)
	if got != "PUT plain  ezlang\ntext/plain; charset=utf-8\n" {
		t.Errorf("text is sent as it is: got %q", got)
	}
}

func TestWebRequest(t *testing.T) {
	server := testServer(t)
	// web_request doesn't fail on an error answer: the status says what happened.
	got := runWith(t, server, `answer = attempt web_request("WEB/missing")
cmd_print answer.status`)
	if got != "404\n" {
		t.Errorf("got %q", got)
	}
	got = runWith(t, server, `answer = attempt web_request("WEB/json")
cmd_print answer.status
data = attempt json_read(answer.body)
cmd_print data["scores"][1]`)
	if got != "200\n1.5\n" {
		t.Errorf("got %q", got)
	}
}

func TestWebDownload(t *testing.T) {
	server := testServer(t)
	path := filepath.ToSlash(filepath.Join(t.TempDir(), "page.txt"))
	got := runWith(t, server, `attempt web_download "WEB/hello", "`+path+`"`)
	saved, _ := os.ReadFile(path)
	if got != "" || string(saved) != "hello from the web" {
		t.Errorf("printed %q, saved %q", got, saved)
	}
}

func TestWebProblems(t *testing.T) {
	server := testServer(t)
	got := runWith(t, server, `cmd_print attempt web_get("example.com") else "no"`)
	if !strings.Contains(got, "needs a full address that starts with http:// or https://") {
		t.Errorf("an address without http:// is a mistake: got %q", got)
	}

	server.Close() // now nothing answers there
	got = runWith(t, server, `attempt web_get("WEB/hello") handle problem { cmd_print problem.message }`)
	if !strings.Contains(got, "couldn't reach") {
		t.Errorf("got %q", got)
	}
}
