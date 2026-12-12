package agent_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/taumatix/claude-agent-sdk-go/domains/agent"
)

func initializeRequestSentBy(t *testing.T, opts agent.Options) string {
	t.Helper()
	ft := autoInitTransport(nil)
	opts.Transport = ft
	c := agent.NewClient(opts)
	require.NoError(t, c.Connect(context.Background()))
	defer c.Disconnect()
	ft.mu.Lock()
	defer ft.mu.Unlock()
	for _, sent := range ft.SendCalls {
		if strings.Contains(string(sent), `"subtype":"initialize"`) {
			return string(sent)
		}
	}
	t.Fatal("no initialize request was sent")
	return ""
}

// Options.AskWhenAutoModeCannotCheck is sent in the initialize request, as
// claude-agent-sdk-python's option of the same name is (#1626); unset it sends nothing.
func TestAskWhenAutoModeCannotCheckIsSentInInitialize(t *testing.T) {
	assert.Contains(t, initializeRequestSentBy(t, agent.Options{AskWhenAutoModeCannotCheck: true}),
		`"askWhenAutoModeCannotCheck":true`)
	assert.NotContains(t, initializeRequestSentBy(t, agent.Options{}), "askWhenAutoModeCannotCheck")
}

// A can_use_tool request the CLI raised because auto mode could not check the call says so.
func TestToolPermissionRequestSaysWhenAutoModeCouldNotCheck(t *testing.T) {
	ask := func(unchecked bool) bool {
		request := map[string]any{
			"subtype": "can_use_tool", "tool_name": "Bash", "input": map[string]any{"command": "ls"},
			"tool_use_id": "toolu_01",
		}
		if unchecked {
			request["auto_mode_unchecked"] = true
		}
		frame, _ := json.Marshal(map[string]any{"type": "control_request", "request_id": "req_cli_1", "request": request})
		var (
			mu   sync.Mutex
			seen agent.ToolPermissionRequest
		)
		opts := agent.DefaultOptions()
		opts.Transport = autoInitTransport([][]byte{frame, makeAssistantMsg("done"), makeResultMsg()})
		opts.ToolPermissionFunc = func(_ context.Context, req agent.ToolPermissionRequest) agent.PermissionResult {
			mu.Lock()
			seen = req
			mu.Unlock()
			return agent.PermissionResult{Allow: true}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, err := range agent.Query(ctx, "hi", opts) {
			require.NoError(t, err)
		}
		mu.Lock()
		defer mu.Unlock()
		require.Equal(t, "Bash", seen.ToolName)
		return seen.AutoModeUnchecked
	}
	assert.True(t, ask(true))
	assert.False(t, ask(false))
}
