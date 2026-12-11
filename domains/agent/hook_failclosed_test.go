package agent

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestFailClosedRefusalByEvent(t *testing.T) {
	failing := HookMatcher{FailClosed: true, Handler: func(context.Context, string, json.RawMessage) (map[string]interface{}, error) {
		return nil, errors.New("down")
	}}
	for event, want := range map[string]string{
		"PreToolUse":        `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"hook failed: down"}}`,
		"PermissionRequest": `{"hookSpecificOutput":{"decision":{"behavior":"deny","message":"hook failed: down"},"hookEventName":"PermissionRequest"}}`,
		"UserPromptSubmit":  `{"decision":"block","reason":"hook failed: down"}`,
	} {
		out, err := failing.handler()(context.Background(), "id", json.RawMessage(`{"hook_event_name":"`+event+`"}`))
		if err != nil {
			t.Errorf("%s: err = %v, want a refusal", event, err)
		}
		if got, _ := json.Marshal(out); string(got) != want {
			t.Errorf("%s: got %s, want %s", event, got, want)
		}
	}

	// An event with nothing to refuse keeps the error.
	if _, err := failing.handler()(context.Background(), "id", json.RawMessage(`{"hook_event_name":"Stop"}`)); err == nil {
		t.Error("Stop: the error was swallowed")
	}
}

func TestFailClosedKeepsASuccessfulAnswerAndAnEmptyMatcher(t *testing.T) {
	ok := HookMatcher{FailClosed: true, Handler: func(context.Context, string, json.RawMessage) (map[string]interface{}, error) {
		return map[string]interface{}{"continue": true}, nil
	}}
	out, err := ok.handler()(context.Background(), "id", json.RawMessage(`{"hook_event_name":"PreToolUse"}`))
	if err != nil || out["continue"] != true {
		t.Errorf("out = %v, err = %v", out, err)
	}
	if (HookMatcher{FailClosed: true}).handler() != nil {
		t.Error("a matcher with no handler must register none")
	}
}
