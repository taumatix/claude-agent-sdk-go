package agent

import (
	"context"
	"fmt"
	"iter"
	"sync"

	"github.com/taumatix/claude-agent-sdk-go/domains/messages"
	"github.com/taumatix/claude-agent-sdk-go/domains/transport"
	subprocess "github.com/taumatix/claude-agent-sdk-go/domains/transport/subprocess"
)

// Client is a stateful agent client. Connect once, then call Query multiple times.
type Client struct {
	opts      Options
	sm        *sessionManager
	transport transport.Transport
	mu        sync.Mutex
}

// NewClient creates a new Client with the given options.
func NewClient(opts Options) *Client {
	return &Client{opts: opts}
}

// Connect starts the subprocess and performs the initialization handshake.
//
// Each Connect starts a new CLI process and a new record of its background
// agents: the CLI reports none at start-up, so nothing the previous process
// left running carries over.
func (c *Client) Connect(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sm != nil {
		return fmt.Errorf("already connected")
	}
	if err := validateOptions(c.opts); err != nil {
		return err
	}
	t := c.opts.Transport
	if t == nil {
		st, err := subprocess.New(ctx, subprocess.Config{
			CLIPath:          c.opts.CLIPath,
			Args:             BuildCLIArgs(c.opts),
			Env:              subprocessEnv(c.opts.Env),
			WorkingDirectory: c.opts.WorkingDirectory,
			SkipVersionCheck: c.opts.SkipVersionCheck,
		})
		if err != nil {
			return err
		}
		t = st
	}
	c.transport = t
	c.sm = newSessionManager(ctx, t, c.opts)
	return c.sm.initialize()
}

// Disconnect shuts down the session and transport.
func (c *Client) Disconnect() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sm == nil {
		return nil
	}
	err := c.sm.Close()
	c.sm = nil
	c.transport = nil
	return err
}

// Query sends a prompt and returns a range iterator over the response messages.
// Connect must be called before Query.
//
// It ends as the package-level [Query] does, including waiting for background
// agents with ctx as the only bound. The Client remembers an agent across
// Queries, until the CLI reports it finished or sends a background_tasks_changed
// that no longer lists it. A later Query therefore waits for an agent still
// running from an earlier one. Disconnect and Connect again to start a new
// session without any.
//
// A Query can be left before its turn's Result, by a break or by ctx ending.
// The turn goes on in the CLI, and the next Query first reads and drops what is
// left of it up to its Result, so it waits for that turn to finish.
// [Client.Interrupt] ends it sooner.
func (c *Client) Query(ctx context.Context, prompt string) iter.Seq2[messages.Message, error] {
	return func(yield func(messages.Message, error) bool) {
		c.mu.Lock()
		sm := c.sm
		c.mu.Unlock()
		if sm == nil {
			yield(messages.Message{}, fmt.Errorf("not connected: call Connect() first"))
			return
		}
		if sm.unfinished.Load() {
			// An earlier Query was left before its turn's Result. What is left
			// of that turn is read and dropped first, or it would come back as
			// this one's. Background agents are not waited for: a prompt is what
			// wakes the CLI for them.
			if !sm.resultSeen {
				var failed error
				sm.runTurn(ctx, func(_ messages.Message, err error) bool {
					failed = err
					return err == nil
				}, true)
				if failed != nil {
					yield(messages.Message{}, failed)
					return
				}
			}
			sm.resultSeen = false
			sm.unfinished.Store(false)
		}
		if err := sm.sendUserMessage(prompt); err != nil {
			yield(messages.Message{}, err)
			return
		}
		sm.unfinished.Store(true)
		if sm.run(ctx, yield) {
			sm.unfinished.Store(false)
		}
	}
}

// Interrupt sends an interrupt request to the running session.
func (c *Client) Interrupt(ctx context.Context) error {
	c.mu.Lock()
	sm := c.sm
	c.mu.Unlock()
	if sm == nil {
		return fmt.Errorf("not connected")
	}
	return sm.Interrupt(ctx)
}

// SetPermissionMode changes the permission mode for the current session.
func (c *Client) SetPermissionMode(ctx context.Context, mode PermissionMode) error {
	c.mu.Lock()
	sm := c.sm
	c.mu.Unlock()
	if sm == nil {
		return fmt.Errorf("not connected")
	}
	return sm.SetPermissionMode(ctx, mode)
}

// ChangePermissionMode is SetPermissionMode that also returns the mode the CLI says is now in effect.
// It returns "" when the CLI reports no mode, or one this SDK does not know ("manual", Claude Code's
// name for "default", is read as "default"). A mode the CLI refuses (bypassPermissions in a session
// not started with the option to skip permission checks, or a name it does not know) is an error, as
// it is for SetPermissionMode. Tried against Claude Code 2.1.352 with a local stand-in for the API.
func (c *Client) ChangePermissionMode(ctx context.Context, mode PermissionMode) (PermissionMode, error) {
	c.mu.Lock()
	sm := c.sm
	c.mu.Unlock()
	if sm == nil {
		return "", fmt.Errorf("not connected")
	}
	return sm.ChangePermissionMode(ctx, mode)
}

// SetModel changes the model for the current session.
func (c *Client) SetModel(ctx context.Context, model string) error {
	c.mu.Lock()
	sm := c.sm
	c.mu.Unlock()
	if sm == nil {
		return fmt.Errorf("not connected")
	}
	return sm.SetModel(ctx, model)
}

// MCPStatus reports the connection state of each MCP server the session uses.
func (c *Client) MCPStatus(ctx context.Context) (*MCPStatusResponse, error) {
	c.mu.Lock()
	sm := c.sm
	c.mu.Unlock()
	if sm == nil {
		return nil, fmt.Errorf("not connected")
	}
	return sm.MCPStatus(ctx)
}

// ContextUsage reports how the session's context window is being used.
func (c *Client) ContextUsage(ctx context.Context) (*ContextUsageResponse, error) {
	c.mu.Lock()
	sm := c.sm
	c.mu.Unlock()
	if sm == nil {
		return nil, fmt.Errorf("not connected")
	}
	return sm.ContextUsage(ctx)
}

// ReconnectMCPServer asks the CLI to reconnect a disconnected or failed MCP
// server; MCPStatus shows which are. It returns the CLI's error if the server
// is unknown or the reconnect fails.
func (c *Client) ReconnectMCPServer(ctx context.Context, server string) error {
	c.mu.Lock()
	sm := c.sm
	c.mu.Unlock()
	if sm == nil {
		return fmt.Errorf("not connected")
	}
	return sm.MCPReconnect(ctx, server)
}

// ToggleMCPServer enables or disables an MCP server for the rest of the session.
func (c *Client) ToggleMCPServer(ctx context.Context, server string, enabled bool) error {
	c.mu.Lock()
	sm := c.sm
	c.mu.Unlock()
	if sm == nil {
		return fmt.Errorf("not connected")
	}
	return sm.MCPToggle(ctx, server, enabled)
}

// StopTask stops a running background task (a subagent or background command) by the
// task id its task_started message carried. The CLI's refusal, such as an unknown or
// finished task, is returned as the error.
func (c *Client) StopTask(ctx context.Context, taskID string) error {
	c.mu.Lock()
	sm := c.sm
	c.mu.Unlock()
	if sm == nil {
		return fmt.Errorf("not connected")
	}
	return sm.StopTask(ctx, taskID)
}

// RewindFiles restores the files the session edited to their state at the user message
// with this uuid. The CLI refuses unless file checkpointing is on for the session (the
// CLAUDE_CODE_ENABLE_SDK_FILE_CHECKPOINTING environment variable) and the message has a
// checkpoint; its reason is returned as the error.
func (c *Client) RewindFiles(ctx context.Context, userMessageID string) error {
	c.mu.Lock()
	sm := c.sm
	c.mu.Unlock()
	if sm == nil {
		return fmt.Errorf("not connected")
	}
	return sm.RewindFiles(ctx, userMessageID)
}
