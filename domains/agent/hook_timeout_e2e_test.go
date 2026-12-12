package agent_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/taumatix/claude-agent-sdk-go/domains/agent"
)

// What the CLI does with a tool call when its PreToolUse hook outlives HookMatcher.Timeout: it stops
// waiting and does not run the call. Seen on claude 2.1.332 and 2.1.341. The handler here would
// let the call through if it ever returned, so a command that did not run was stopped by the CLI.
func TestStubAPI_AHookPastItsTimeoutBlocksTheCall(t *testing.T) {
	start := time.Now()
	stuck := func(ctx context.Context, _ string, _ json.RawMessage) (map[string]interface{}, error) {
		select {
		case <-ctx.Done():
		case <-time.After(15 * time.Second):
		}
		return nil, nil
	}
	if bashRanWith(t, agent.HookMatcher{FailClosed: true, Timeout: 2 * time.Second, Handler: stuck}) {
		t.Fatal("the guarded command ran although its hook outlived the timeout")
	}
	if elapsed := time.Since(start); elapsed > 12*time.Second {
		t.Fatalf("the query waited %s for a hook with a 2 s timeout", elapsed)
	}
}
