// Package emailrendertest provides a fake React Email renderer for tests.
// The returned HTML holds the template name and every prop as JSON, so tests
// can assert what was sent to the renderer without running Node.
package emailrendertest

import (
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// Renderer is a running fake renderer; URL is its EMAIL_RENDERER_URL.
type Renderer struct {
	URL    string
	mu     sync.Mutex
	calls  []Call
	status int
}

// Call is one render request.
type Call struct {
	Type  string         `json:"type"`
	Props map[string]any `json:"props"`
}

// New starts a fake renderer that is stopped when the test ends.
func New(t testing.TB) *Renderer {
	t.Helper()
	r := &Renderer{status: http.StatusOK}
	server := httptest.NewServer(http.HandlerFunc(r.serve))
	t.Cleanup(server.Close)
	r.URL = server.URL
	return r
}

func (r *Renderer) serve(w http.ResponseWriter, req *http.Request) {
	if req.URL.Path != "/render" || req.Method != http.MethodPost {
		http.NotFound(w, req)
		return
	}
	var call Call
	if err := json.NewDecoder(req.Body).Decode(&call); err != nil {
		http.Error(w, "bad json", http.StatusUnprocessableEntity)
		return
	}
	r.mu.Lock()
	r.calls = append(r.calls, call)
	status := r.status
	r.mu.Unlock()
	if status != http.StatusOK {
		w.WriteHeader(status)
		return
	}
	subject, _ := call.Props["subjectOverride"].(string)
	if subject == "" {
		subject = "Subjek " + call.Type
	}
	props, _ := json.Marshal(call.Props)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"subject": subject,
		"html":    "<p>" + call.Type + "</p><pre>" + html.EscapeString(string(props)) + "</pre>",
		"text":    "teks " + call.Type,
	})
}

// SetStatus makes later requests answer with an HTTP error status (or 200).
func (r *Renderer) SetStatus(status int) {
	r.mu.Lock()
	r.status = status
	r.mu.Unlock()
}

// Last returns the most recent request.
func (r *Renderer) Last(t testing.TB) Call {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.calls) == 0 {
		t.Fatal("renderer was not called")
	}
	return r.calls[len(r.calls)-1]
}

// Calls returns every request so far.
func (r *Renderer) Calls() []Call {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Call(nil), r.calls...)
}
