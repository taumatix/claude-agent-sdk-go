package agent_test

// The snippets on https://claude-agent-sdk-go.taumatix.dev are the regions of
// this file between "site:begin" and "site:end". The tests below run them
// against the stub CLI, so a page cannot show code that does not work. After
// changing a region, run `go generate ./...`.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/taumatix/claude-agent-sdk-go/domains/agent"
	sdkerrors "github.com/taumatix/claude-agent-sdk-go/domains/errors"
	"github.com/taumatix/claude-agent-sdk-go/domains/messages"
	"github.com/taumatix/claude-agent-sdk-go/domains/sessions"
)

func siteSwitch(ctx context.Context, opts agent.Options, prompt string) error {
	// site:begin messages
	for msg, err := range agent.Query(ctx, prompt, opts) {
		if err != nil {
			return err
		}
		switch {
		case msg.Assistant != nil:
			for _, block := range msg.Assistant.Content {
				switch {
				case block.Text != nil:
					fmt.Println(block.Text.Text)
				case block.ToolUse != nil:
					fmt.Printf("[tool %s %s]\n", block.ToolUse.Name, block.ToolUse.Input)
				}
			}
		case msg.PermissionDenied != nil: // before System: both are set
			fmt.Println("[denied]", msg.PermissionDenied.ToolName)
		case msg.System != nil:
			fmt.Println("[system]", msg.System.Subtype)
		case msg.Result != nil:
			if cost := msg.Result.TotalCostUSD; cost != nil {
				fmt.Printf("[done] turns=%d cost=$%.4f\n", msg.Result.NumTurns, *cost)
			}
		}
	}
	// site:end messages
	return nil
}

func siteClient(ctx context.Context, opts agent.Options) error {
	// site:begin client
	client := agent.NewClient(opts)
	if err := client.Connect(ctx); err != nil {
		return err
	}
	defer client.Disconnect()

	for _, prompt := range []string{
		"List the Go files in this directory.",
		"Which of them is the largest?",
	} {
		for msg, err := range client.Query(ctx, prompt) {
			if err != nil {
				return err
			}
			if msg.Result != nil {
				fmt.Println(msg.Result.Result)
			}
		}
	}
	// site:end client
	return nil
}

func sitePermissionOptions() agent.Options {
	// site:begin permissions
	opts := agent.DefaultOptions()
	// Required: without it the CLI never asks, and the function never runs.
	opts.PermissionPromptTool = "stdio"
	opts.ToolPermissionFunc = func(ctx context.Context, req agent.ToolPermissionRequest) agent.PermissionResult {
		var in struct {
			Command string `json:"command"`
		}
		if req.ToolName == "Bash" && json.Unmarshal(req.Input, &in) == nil &&
			strings.HasPrefix(in.Command, "go test") {
			return agent.PermissionResult{Allow: true}
		}
		return agent.PermissionResult{Message: "only go test may run"}
	}
	// site:end permissions
	return opts
}

func siteHookOptions() agent.Options {
	// site:begin hooks
	opts := agent.DefaultOptions()
	opts.HookHandlers = map[string][]agent.HookMatcher{
		"PreToolUse": {{
			Matcher:    "Bash", // "" matches every tool
			FailClosed: true,   // deny if this handler errors or panics
			TypedHandler: func(ctx context.Context, in agent.HookInput) (agent.HookJSONOutput, error) {
				pre, ok := in.(*agent.PreToolUseHookInput)
				if !ok || !strings.Contains(string(pre.ToolInput), "git push") {
					return nil, nil // no opinion
				}
				return agent.SyncHookJSONOutput{
					HookSpecificOutput: agent.PreToolUseHookSpecificOutput{
						PermissionDecision:       "deny",
						PermissionDecisionReason: "pushing is not allowed here",
					},
				}, nil
			},
		}},
	}
	// site:end hooks
	return opts
}

func siteToolOptions() agent.Options {
	// site:begin tool
	type addArgs struct {
		A    float64 `json:"a" description:"first addend"`
		B    float64 `json:"b"`
		Mode string  `json:"mode,omitempty" enum:"fast,exact"`
	}
	add := agent.NewTypedMCPTool("add", "Adds two numbers",
		func(ctx context.Context, in addArgs) (agent.MCPToolResult, error) {
			sum := fmt.Sprint(in.A + in.B)
			return agent.MCPToolResult{Content: []agent.MCPContent{agent.TextContent(sum)}}, nil
		})

	opts := agent.DefaultOptions()
	opts.MCPServers = []agent.MCPServerConfig{
		agent.SDKMCPServerConfig(agent.NewSDKMCPServer("calc", "1.0.0", add)),
	}
	opts.AllowedTools = []string{"mcp__calc__add"} // mcp__<server>__<tool>
	// site:end tool
	return opts
}

func siteExternalMCPOptions() agent.Options {
	// site:begin external-mcp
	opts := agent.DefaultOptions()
	opts.MCPServers = []agent.MCPServerConfig{
		{Name: "files", Type: "stdio", Command: "my-mcp-server", Args: []string{"--root", "/srv/data"}},
		{Name: "docs", Type: "http", URL: "https://mcp.example.com/mcp"},
	}
	// site:end external-mcp
	return opts
}

func siteMirrorOptions(dir string) agent.Options {
	// site:begin mirror
	opts := agent.DefaultOptions()
	opts.SessionStore = sessions.NewFileSessionStore(dir)
	// site:end mirror
	return opts
}

func siteHistory(ctx context.Context, sessionID, projectDir string) error {
	// site:begin history
	store := sessions.NewMemorySessionStore()
	// Reads ~/.claude/projects (or $CLAUDE_CONFIG_DIR/projects).
	if err := sessions.ImportSessionToStore(ctx, sessionID, store, sessions.ImportOptions{}); err != nil {
		return err
	}

	key := sessions.ProjectKeyForDirectory(projectDir)
	list, err := sessions.ListSessionsFromStore(ctx, store, key, projectDir, 0, 0) // 0, 0: no limit, no offset
	if err != nil {
		return err
	}
	for _, s := range list {
		msgs, err := sessions.GetSessionMessagesFromStore(ctx, store, key, s.SessionID, 0, 0)
		if err != nil {
			return err
		}
		fmt.Printf("%s %q: %d messages\n", s.SessionID, s.Summary, len(msgs))
	}
	// site:end history
	return nil
}

func siteErrors(ctx context.Context, opts agent.Options) error {
	// site:begin errors
	finished := false
	for msg, err := range agent.Query(ctx, "Review the open diff.", opts) {
		if err != nil {
			var notFound *sdkerrors.CLINotFoundError
			var tooOld *sdkerrors.CLIVersionError
			var handshake *sdkerrors.InitializeError
			switch {
			case errors.As(err, &notFound):
				return fmt.Errorf("install Claude Code first: %w", err)
			case errors.As(err, &tooOld):
				return fmt.Errorf("upgrade Claude Code: %w", err)
			case errors.As(err, &handshake):
				return fmt.Errorf("claude did not start (run the same options by hand): %w", err)
			}
			return err // includes ctx.Err() when your deadline passes
		}
		if msg.Result != nil {
			finished = true
			if err := msg.Result.Err(); err != nil {
				var failed *messages.ResultError
				if errors.As(err, &failed) && failed.Result.APIErrorStatus != nil {
					log.Printf("API status %d", *failed.Result.APIErrorStatus)
				}
				return err
			}
		}
	}
	// A cancelled context can also end the loop without an error.
	if err := ctx.Err(); err != nil {
		return err
	}
	if !finished {
		return errors.New("claude exited before sending a result")
	}
	// site:end errors
	return nil
}

// site:begin transport
// replay is a transport.Transport that plays back canned CLI output: no
// process, no network. It answers the SDK's handshake, then sends your lines.
type replay struct {
	lines []string
	out   chan []byte
	done  chan struct{}
	once  sync.Once
}

func newReplay(lines ...string) *replay {
	return &replay{lines: lines, out: make(chan []byte, len(lines)+1), done: make(chan struct{})}
}

func (r *replay) Send(_ context.Context, data []byte) error {
	var in struct {
		Type      string `json:"type"`
		RequestID string `json:"request_id"`
	}
	if err := json.Unmarshal(data, &in); err != nil {
		return err
	}
	switch in.Type {
	case "control_request":
		r.out <- fmt.Appendf(nil,
			`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{}}}`,
			in.RequestID)
	case "user":
		for _, line := range r.lines {
			r.out <- []byte(line)
		}
	}
	return nil
}

func (r *replay) Receive(ctx context.Context) ([]byte, error) {
	select {
	case line := <-r.out:
		return line, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-r.done:
		return nil, io.EOF
	}
}

func (r *replay) Close() error {
	r.once.Do(func() { close(r.done) })
	return nil
}

// site:end transport

func siteContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// siteRun points opts at the stub CLI and collects one Query's messages.
func siteRun(t *testing.T, opts agent.Options, env map[string]string) []messages.Message {
	t.Helper()
	opts.CLIPath = fakeCLIPath
	opts.Env = env
	var got []messages.Message
	for msg, err := range agent.Query(siteContext(t), "go", opts) {
		require.NoError(t, err)
		got = append(got, msg)
	}
	return got
}

func TestSite_MessageLoopClientAndErrorsRun(t *testing.T) {
	opts := agent.Options{CLIPath: fakeCLIPath}
	ctx := siteContext(t)
	assert.NoError(t, siteSwitch(ctx, opts, "go"))
	assert.NoError(t, siteClient(ctx, opts))
	assert.NoError(t, siteErrors(ctx, opts))
}

func TestSite_ErrorsReportsAFailedResultAndAMissingCLI(t *testing.T) {
	ctx := siteContext(t)

	failed := siteErrors(ctx, agent.Options{CLIPath: fakeCLIPath, Env: map[string]string{"FAKECLI_SCENARIO": "old-cli-error-result"}})
	var resultErr *messages.ResultError
	assert.ErrorAs(t, failed, &resultErr)

	var notFound *sdkerrors.CLINotFoundError
	assert.ErrorAs(t, siteErrors(ctx, agent.Options{CLIPath: "/no/such/claude"}), &notFound)
}

func TestSite_PermissionFunctionAnswersTheRequest(t *testing.T) {
	var answer string
	for _, msg := range siteRun(t, sitePermissionOptions(), map[string]string{"FAKECLI_SCENARIO": "old-cli-permission-request"}) {
		if msg.Assistant != nil && len(msg.Assistant.Content) == 1 && msg.Assistant.Content[0].Text != nil {
			answer = msg.Assistant.Content[0].Text.Text
		}
	}
	assert.Contains(t, answer, "only go test may run")
	assert.Contains(t, agent.BuildCLIArgs(sitePermissionOptions()), "--permission-prompt-tool")
}

func TestSite_HookDeniesAPushAndIgnoresTheRest(t *testing.T) {
	handler := siteHookOptions().HookHandlers["PreToolUse"][0].TypedHandler
	ctx := siteContext(t)

	out, err := handler(ctx, &agent.PreToolUseHookInput{ToolInput: json.RawMessage(`{"command":"git push"}`)})
	require.NoError(t, err)
	assert.Equal(t, "deny", out.Map()["hookSpecificOutput"].(map[string]interface{})["permissionDecision"])

	out, err = handler(ctx, &agent.PreToolUseHookInput{ToolInput: json.RawMessage(`{"command":"ls"}`)})
	require.NoError(t, err)
	assert.Nil(t, out)
}

func TestSite_ToolAndMCPOptionsStartASession(t *testing.T) {
	assert.NotEmpty(t, siteRun(t, siteToolOptions(), nil))
	assert.NotEmpty(t, siteRun(t, siteExternalMCPOptions(), nil))
}

func TestSite_MirroredAndImportedSessionsCanBeRead(t *testing.T) {
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	store := t.TempDir()
	siteRun(t, siteMirrorOptions(store), map[string]string{"FAKECLI_SCENARIO": "mirror", "CLAUDE_CONFIG_DIR": config})

	ctx := siteContext(t)
	got, err := sessions.NewFileSessionStore(store).Load(ctx, sessions.SessionKey{ProjectKey: "-work-app", SessionID: "sess-1"})
	require.NoError(t, err)
	assert.NotEmpty(t, got)

	// Nothing on disk to import is an error, not an empty listing.
	err = siteHistory(ctx, "00000000-0000-4000-8000-000000000000", t.TempDir())
	assert.ErrorIs(t, err, sessions.ErrSessionFileNotFound)
}

func TestSite_ReplayTransportDrivesAQuery(t *testing.T) {
	opts := agent.DefaultOptions()
	opts.Transport = newReplay(
		`{"type":"assistant","session_id":"s","message":{"role":"assistant","content":[{"type":"text","text":"hi"}]}}`,
		`{"type":"result","subtype":"success","session_id":"s","is_error":false,"num_turns":1,"result":"hi"}`,
	)
	var results []string
	for msg, err := range agent.Query(siteContext(t), "hello", opts) {
		require.NoError(t, err)
		if msg.Result != nil {
			results = append(results, msg.Result.Result)
		}
	}
	assert.Equal(t, []string{"hi"}, results)
}
