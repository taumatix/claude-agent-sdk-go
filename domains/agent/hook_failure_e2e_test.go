package agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/taumatix/claude-agent-sdk-go/domains/agent"
)

// These tests run a real `claude` against a local stand-in for the Messages API,
// so they need no credential and cost nothing. The stand-in asks for one Bash
// call and then ends the turn; what the CLI does with that call is the real CLI's
// own behaviour.
//
//	CLAUDE_SDK_STUB_API_CLI=$(which claude) go test ./domains/agent/ -run TestStubAPI -v

func stubCLI(t *testing.T) string {
	t.Helper()
	cli := os.Getenv("CLAUDE_SDK_STUB_API_CLI")
	if cli == "" {
		t.Skip("set CLAUDE_SDK_STUB_API_CLI to a `claude` binary")
	}
	return cli
}

// stubMessagesAPI answers the first request that offers Bash with a call running
// command, and every other request with the text "done".
func stubMessagesAPI(t *testing.T, command string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.HasSuffix(r.URL.Path, "/v1/messages") {
			w.Header().Set("content-type", "application/json")
			_, _ = io.WriteString(w, `{"input_tokens":1}`)
			return
		}
		callBash := strings.Contains(string(body), `"name":"Bash"`) &&
			!strings.Contains(string(body), `"type":"tool_result"`)
		w.Header().Set("content-type", "text/event-stream")
		send := func(event string, data any) {
			b, _ := json.Marshal(data)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
		}
		type m = map[string]any
		send("message_start", m{"type": "message_start", "message": m{
			"id": "msg_stub", "type": "message", "role": "assistant", "model": "claude-sonnet-5-5",
			"content": []any{}, "stop_reason": nil, "usage": m{"input_tokens": 1, "output_tokens": 1}}})
		stop := "end_turn"
		if callBash {
			stop = "tool_use"
			input, _ := json.Marshal(m{"command": command})
			send("content_block_start", m{"type": "content_block_start", "index": 0,
				"content_block": m{"type": "tool_use", "id": "toolu_stub", "name": "Bash", "input": m{}}})
			send("content_block_delta", m{"type": "content_block_delta", "index": 0,
				"delta": m{"type": "input_json_delta", "partial_json": string(input)}})
		} else {
			send("content_block_start", m{"type": "content_block_start", "index": 0,
				"content_block": m{"type": "text", "text": ""}})
			send("content_block_delta", m{"type": "content_block_delta", "index": 0,
				"delta": m{"type": "text_delta", "text": "done"}})
		}
		send("content_block_stop", m{"type": "content_block_stop", "index": 0})
		send("message_delta", m{"type": "message_delta", "delta": m{"stop_reason": stop}, "usage": m{"output_tokens": 1}})
		send("message_stop", m{"type": "message_stop"})
	}))
	t.Cleanup(srv.Close)
	return srv
}

// stubOptions points the CLI at the stand-in with a configuration directory of
// its own, so no sign-in on the machine is read.
func stubOptions(t *testing.T, cli, apiURL, dir string, hooks map[string][]agent.HookMatcher) agent.Options {
	t.Helper()
	maxTurns := 3
	return agent.Options{
		CLIPath:          cli,
		Model:            "claude-sonnet-5-5",
		MaxTurns:         &maxTurns,
		WorkingDirectory: dir,
		AllowedTools:     []string{"Bash"},
		HookHandlers:     hooks,
		Env: map[string]string{
			"ANTHROPIC_BASE_URL": apiURL,
			"ANTHROPIC_API_KEY":  "stub-key",
			"CLAUDE_CONFIG_DIR":  t.TempDir(),
		},
	}
}

// bashRanWith runs one query in which the model asks Bash to create a file, with
// the given PreToolUse handler, and reports whether the file was created.
func bashRanWith(t *testing.T, hook agent.HookMatcher) bool {
	t.Helper()
	cli := stubCLI(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "created")
	api := stubMessagesAPI(t, "touch "+target)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	hook.Matcher = "Bash"
	called := false
	inner := hook.Handler
	hook.Handler = func(ctx context.Context, id string, in json.RawMessage) (map[string]interface{}, error) {
		called = true
		return inner(ctx, id, in)
	}
	for _, err := range agent.Query(ctx, "create the file", stubOptions(t, cli, api.URL, dir,
		map[string][]agent.HookMatcher{"PreToolUse": {hook}})) {
		if err != nil {
			t.Fatalf("query: %v", err)
		}
	}
	if !called {
		t.Fatal("the PreToolUse hook was never called, so this run proves nothing")
	}
	_, err := os.Stat(target)
	return err == nil
}

func TestStubAPI_APreToolUseHookWithNoOpinionLetsTheCallRun(t *testing.T) {
	ran := bashRanWith(t, agent.HookMatcher{Handler: func(context.Context, string, json.RawMessage) (map[string]interface{}, error) {
		return nil, nil
	}})
	if !ran {
		t.Fatal("the command did not run, so the failure tests below would pass for nothing")
	}
}

func failing(context.Context, string, json.RawMessage) (map[string]interface{}, error) {
	return nil, errors.New("policy service down")
}

// Pins today's behaviour without FailClosed, which the documentation states.
func TestStubAPI_WithoutFailClosedAFailedHookLetsTheCallRun(t *testing.T) {
	if !bashRanWith(t, agent.HookMatcher{Handler: failing}) {
		t.Fatal("the CLI now refuses on a failed hook: update HookMatcher.FailClosed's documentation")
	}
}

func TestStubAPI_AFailClosedHookThatErrorsBlocksTheCall(t *testing.T) {
	if bashRanWith(t, agent.HookMatcher{FailClosed: true, Handler: failing}) {
		t.Fatal("the guarded command ran although the hook failed")
	}
}

func TestStubAPI_AFailClosedHookThatPanicsBlocksTheCall(t *testing.T) {
	panicking := func(context.Context, string, json.RawMessage) (map[string]interface{}, error) {
		panic("guard bug")
	}
	if bashRanWith(t, agent.HookMatcher{FailClosed: true, Handler: panicking}) {
		t.Fatal("the guarded command ran although the hook panicked")
	}
}

func TestStubAPI_AFailClosedTypedHookThatErrorsBlocksTheCall(t *testing.T) {
	cli := stubCLI(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "created")
	api := stubMessagesAPI(t, "touch "+target)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	called := false
	for _, err := range agent.Query(ctx, "create the file", stubOptions(t, cli, api.URL, dir, map[string][]agent.HookMatcher{
		"UserPromptSubmit": {{FailClosed: true, TypedHandler: func(context.Context, agent.HookInput) (agent.HookJSONOutput, error) {
			called = true
			return nil, errors.New("policy service down")
		}}},
	})) {
		if err != nil {
			t.Fatalf("query: %v", err)
		}
	}
	if !called {
		t.Fatal("the UserPromptSubmit hook was never called")
	}
	if _, err := os.Stat(target); err == nil {
		t.Fatal("the prompt went through: the model was reached and its command ran")
	}
}
