package agent_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/taumatix/claude-agent-sdk-go/domains/agent"
)

// The system prompt the real CLI sends to the API when both fields are set:
// the caller's prompt and the appended text, without Claude Code's own.
func TestStubAPI_SystemPromptAndAppendSystemPromptAreBothSent(t *testing.T) {
	cli := stubCLI(t)
	reply := stubMessagesAPI(t, "true")
	var (
		mu   sync.Mutex
		sent []string
	)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.HasSuffix(r.URL.Path, "/v1/messages") {
			mu.Lock()
			sent = append(sent, string(body))
			mu.Unlock()
		}
		r.Body = io.NopCloser(strings.NewReader(string(body)))
		reply.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(api.Close)

	opts := stubOptions(t, cli, api.URL, t.TempDir(), nil)
	opts.SystemPrompt = "OWN-PROMPT-MARKER"
	opts.AppendSystemPrompt = "APPENDED-MARKER"

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	for _, err := range agent.Query(ctx, "hello", opts) {
		if err != nil {
			t.Fatalf("query: %v", err)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	var main string
	for _, body := range sent {
		if strings.Contains(body, `"name":"Bash"`) {
			main = body
			break
		}
	}
	if main == "" {
		t.Fatalf("no request with tools among %d", len(sent))
	}
	for _, marker := range []string{"OWN-PROMPT-MARKER", "APPENDED-MARKER"} {
		if !strings.Contains(main, marker) {
			t.Errorf("the request does not carry %s", marker)
		}
	}
}

// The real CLI takes Options.AskWhenAutoModeCannotCheck in its initialize request: the query runs.
// (It asks only in auto mode; what it asks about is not driven here.)
func TestStubAPI_AskWhenAutoModeCannotCheckIsAccepted(t *testing.T) {
	cli := stubCLI(t)
	api := stubMessagesAPI(t, "true")
	opts := stubOptions(t, cli, api.URL, t.TempDir(), nil)
	opts.AskWhenAutoModeCannotCheck = true
	opts.ToolPermissionFunc = func(context.Context, agent.ToolPermissionRequest) agent.PermissionResult {
		return agent.PermissionResult{Allow: true}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	var sawResult bool
	for msg, err := range agent.Query(ctx, "hello", opts) {
		if err != nil {
			t.Fatalf("query: %v", err)
		}
		if msg.Result != nil {
			sawResult = true
		}
	}
	if !sawResult {
		t.Fatal("no result")
	}
}
