# Claude Agent SDK for Go

A Go port of the official [Python SDK](https://github.com/anthropics/claude-agent-sdk) for [Claude Code](https://claude.ai/code). It starts the `claude` CLI as a subprocess, talks to it over newline-delimited JSON, and hands you the messages as a Go 1.23 range iterator.

Documentation: https://claude-agent-sdk-go.taumatix.dev

> **Upstream: ported from `claude-agent-sdk-python` at [`566e41f`](https://github.com/anthropics/claude-agent-sdk-python/commit/566e41f7a59377885693082d0e8436d8964a0491) (2026-03-30), which is 585 commits behind upstream as of 2026-12-06 — a six-month gap that is still widening.**
> The feature surface is the Python SDK as it stood in March 2026, and a test cannot fail for a
> feature that was never ported. Version 0.2.0 also shipped a bug the green suite could not
> see: every server-side tool result was discarded, because the SDK matched a wire type the CLI
> does not send. **Fixed in v0.3.0. Upgrade if you are on 0.2.0.** See [UPSTREAM.md](UPSTREAM.md)
> for what the gap means for you, and [ROADMAP.md](ROADMAP.md) for how it is being closed.

## Requirements

- Go 1.23+
- [Claude Code CLI](https://claude.ai/code) installed and on your `PATH`

## Installation

```bash
go get github.com/taumatix/claude-agent-sdk-go
```

## Quick start

```go
package main

import (
    "context"
    "fmt"
    "log"

    "github.com/taumatix/claude-agent-sdk-go/domains/agent"
    "github.com/taumatix/claude-agent-sdk-go/domains/messages"
)

func main() {
    ctx := context.Background()

    for msg, err := range agent.Query(ctx, "What is 2+2?", agent.DefaultOptions()) {
        if err != nil {
            log.Fatal(err)
        }
        if msg.Assistant != nil {
            for _, block := range msg.Assistant.Content {
                if block.Text != nil {
                    fmt.Print(block.Text.Text)
                }
            }
        }
        if msg.Result != nil {
            fmt.Printf("\nDone in %dms\n", msg.Result.DurationMS)
        }
    }
}
```

Run the bundled example:

```bash
go run ./cmd/example "Explain Go interfaces in one sentence."
```

## Usage

### One-shot queries

`agent.Query` spawns a `claude` subprocess, sends the prompt, streams the response messages and cleans up when the iteration ends.

```go
opts := agent.DefaultOptions()
opts.Model = "claude-opus-4-6"
opts.MaxTurns = intPtr(3)
opts.PermissionMode = agent.PermissionModeAcceptEdits

for msg, err := range agent.Query(ctx, "Refactor this function to be more idiomatic", opts) {
    if err != nil {
        log.Fatal(err)
    }
    switch {
    case msg.Assistant != nil:
        printBlocks(msg.Assistant.Content)
    case msg.Result != nil:
        fmt.Printf("Cost: $%.6f\n", *msg.Result.TotalCostUSD)
    }
}
```

Check `err` on every iteration, and also require a `Result` message. A failed turn (not logged in, API error, turn
limit) is a `Result` with `IsError` set, not an error; `msg.Result.Err()` returns it as one. The loop can also end with
neither, if `claude` exits part way or the context is cancelled.

### Stateful multi-turn sessions

`agent.Client` keeps one connection open across several prompts:

```go
client := agent.NewClient(agent.DefaultOptions())
if err := client.Connect(ctx); err != nil {
    log.Fatal(err)
}
defer client.Disconnect()

for _, prompt := range []string{
    "What files are in the current directory?",
    "Which of those are Go source files?",
    "Summarise what the largest one does.",
} {
    for msg, err := range client.Query(ctx, prompt) {
        if err != nil {
            log.Fatal(err)
        }
        if msg.Assistant != nil {
            printBlocks(msg.Assistant.Content)
        }
    }
}
```

### Handling message types

Every `messages.Message` has exactly one non-nil *transport* field — `User`, `Assistant`,
`System`, `Result`, `StreamEvent`, `RateLimit` or `ConvReset`:

```go
for msg, err := range agent.Query(ctx, prompt, opts) {
    if err != nil { log.Fatal(err) }

    switch {
    case msg.User != nil:
        fmt.Println("[user]", textContent(msg.User.Content))

    case msg.Assistant != nil:
        for _, block := range msg.Assistant.Content {
            switch {
            case block.Text != nil:
                fmt.Print(block.Text.Text)
            case block.ToolUse != nil:
                fmt.Printf("[tool: %s]\n", block.ToolUse.Name)
            case block.Thinking != nil:
                fmt.Println("[thinking]", block.Thinking.Thinking)
            }
        }

    case msg.System != nil:
        fmt.Printf("[system: %s]\n", msg.System.Subtype)

    case msg.Result != nil:
        fmt.Printf("[done] turns=%d cost=$%.4f\n",
            msg.Result.NumTurns, *msg.Result.TotalCostUSD)

    case msg.RateLimit != nil:
        fmt.Println("[rate limit]", msg.RateLimit.RateLimitInfo.Status)
    }
}
```

### Following a subagent

Some `system` messages also arrive decoded. `task_started`, `task_progress`, `task_updated`,
`task_notification` and the three hook phases populate a typed field **in addition to** `System`,
so the switch above keeps working unchanged. Put the typed cases first if you want them:

```go
for msg, err := range agent.Query(ctx, prompt, opts) {
    if err != nil { log.Fatal(err) }

    switch {
    case msg.TaskStarted != nil:
        fmt.Printf("[task %s started: %s]\n",
            msg.TaskStarted.TaskID, msg.TaskStarted.SubagentType)

    case msg.TaskProgress != nil:
        fmt.Printf("[task %s: %s, %d tokens]\n", msg.TaskProgress.TaskID,
            msg.TaskProgress.LastToolName, msg.TaskProgress.Usage.TotalTokens)

    case msg.TaskUpdated != nil && msg.TaskUpdated.Status.IsTerminal():
        fmt.Printf("[task %s finished: %s]\n",
            msg.TaskUpdated.TaskID, msg.TaskUpdated.Status)

    case msg.HookEvent != nil:
        fmt.Printf("[hook %s %s]\n",
            msg.HookEvent.HookEventName, msg.HookEvent.Phase)

    case msg.ThinkingTokens != nil:
        // Progress while the model thinks, before any reply text: an
        // estimate for a spinner, not the billed count.
        fmt.Printf("[thinking: ~%d tokens]\n", msg.ThinkingTokens.EstimatedTokens)

    case msg.CompactBoundary != nil:
        // The conversation was compacted: the context just shrank.
        fmt.Printf("[compacted %d -> %d tokens]\n",
            msg.CompactBoundary.PreTokens, msg.CompactBoundary.PostTokens)

    case msg.APIRetry != nil:
        // The API failed and the CLI is retrying: a run stalled here is
        // otherwise invisible until it finishes late or fails.
        fmt.Printf("[retry %d/%d in %s: %s]\n", msg.APIRetry.Attempt,
            msg.APIRetry.MaxRetries, msg.APIRetry.RetryDelay, msg.APIRetry.Error)

    case msg.PermissionDenied != nil:
        // A tool call refused without asking: a deny rule, dontAsk, the
        // auto-mode classifier, or an ask with no CanUseTool to answer it.
        fmt.Printf("[denied %s: %s]\n",
            msg.PermissionDenied.ToolName, msg.PermissionDenied.Message)

    case msg.System != nil:
        // Every other subtype, with its payload in Raw.
        fmt.Printf("[system: %s]\n", msg.System.Subtype)
    }
}
```

Two things to know before you track tasks:

- **A terminal state can arrive only as `task_updated`.** A task stopped by the host reports
  `TaskStatusKilled` in its patch and the matching `task_notification` is sometimes suppressed.
  Clear active-task state on `Status.IsTerminal()` from *either* message — the two spell the same
  transition differently (`killed` versus `stopped`), which is what `IsTerminal` is for.
- **`SystemMessage.Data` is deprecated and always nil.** It is bound to a `data` key that no
  `claude` release up to 2.1.267 emits; every subtype puts its fields at the top level. Read
  `SystemMessage.Raw`, which carries the whole message, for any subtype this SDK does not model.

### "Is anything still running?"

Pairing `TaskStarted` with terminal statuses works until one bookend goes missing, and then an
indicator is stuck on "running". Two level signals answer the question directly:

```go
opts := agent.DefaultOptions()
// session_state_changed is opt-in; the CLI sends none without this.
opts.Env = map[string]string{"CLAUDE_CODE_EMIT_SESSION_STATE_EVENTS": "1"}

var background []messages.BackgroundTask // reset whenever the CLI process starts
for msg, err := range agent.Query(ctx, prompt, opts) {
    if err != nil { log.Fatal(err) }

    switch {
    case msg.BackgroundTasksChanged != nil:
        // The full set, every time: replace, never merge.
        background = msg.BackgroundTasksChanged.Tasks

    case msg.SessionStateChanged != nil:
        fmt.Println("[session]", msg.SessionStateChanged.State) // idle, running, requires_action
    }
}
```

`background_tasks_changed` lists **background** tasks only: a subagent running in the foreground
is absent until it is backgrounded. `idle` is the CLI's authoritative "no further turn is owed",
and it arrives *after* the `Result`.

### When a `Query` ends

At the first `Result` only if the CLI has nothing else to say. A background task that finishes
after that result wakes the session for a follow-up turn, and its hooks and permission requests
need the CLI's stdin. So the SDK asks the CLI for session state
(`CLAUDE_CODE_SDK_READS_SESSION_STATE`, frames it keeps from you) and a `Query` runs until the CLI
reports `idle`. You may therefore see more than one `Result` in one `Query`, the follow-up turn's
included. If you opted in to session state yourself, `idle` is the `Query`'s last message.

- A CLI that reports no state (2.1.283 does not honour the SDK's request) gives the SDK only the
  task frames to go on. A `Query` stays open while a **background agent** it saw start
  (`task_type` `local_agent` or `local_workflow`) has not reported finishing, and ends at the
  `Result` that follows. Background shells and monitors are not waited for, because they can run
  for ever. With your own `CLAUDE_CODE_EMIT_SESSION_STATE_EVENTS` opt-in, 2.1.283 reports state
  anyway, and the `Query` also waits for `idle`.
- The wait after a `Result` is bounded by `CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS` (default 600000,
  ten minutes), the same variable that bounds the CLI's own wait for background work. A tracked
  agent still running is not cut off by it, so bound a `Query` that may launch agents with your
  own context deadline. That is a decision, not a gap: a cut-off agent loses stdin for its hooks,
  and upstream's Python SDK makes the same choice. An agent counts as finished when the CLI says
  so, either by its `task_notification` or by a `background_tasks_changed` that no longer lists
  it. So one lost frame does not hold a `Query`; only a CLI that reports neither would.
- Stopping the iteration early (`break`) still ends the `Query` at once.

### Tool permission callbacks

Approve or deny tool calls that need permission:

```go
opts := agent.DefaultOptions()
// Required: without it the CLI never asks, and the function never runs.
opts.PermissionPromptTool = "stdio"
opts.ToolPermissionFunc = func(ctx context.Context, req agent.ToolPermissionRequest) agent.PermissionResult {
    var in struct{ Command string `json:"command"` }
    if req.ToolName == "Bash" && json.Unmarshal(req.Input, &in) == nil && strings.HasPrefix(in.Command, "go test") {
        return agent.PermissionResult{Allow: true}
    }
    return agent.PermissionResult{Message: "only go test may run"}
}
```

Calls that `AllowedTools` or the permission mode already approve do not reach the function.

### Hook handlers

Register callbacks for lifecycle events such as `PreToolUse`, `PostToolUse` and `Stop`:

```go
opts := agent.DefaultOptions()
opts.HookHandlers = map[string][]agent.HookMatcher{
    "PreToolUse": {
        {
            Matcher: "Bash",   // only fire for Bash tool; "" matches all
            Handler: func(ctx context.Context, callbackID string, input json.RawMessage) (map[string]interface{}, error) {
                fmt.Println("about to run Bash tool")
                return map[string]interface{}{"continue_": true}, nil
            },
        },
    },
    "Stop": {
        {
            Handler: func(ctx context.Context, callbackID string, input json.RawMessage) (map[string]interface{}, error) {
                fmt.Println("session ended")
                return nil, nil
            },
        },
    },
}
```

The map key is any [Claude Code hook event name](https://docs.anthropic.com/en/docs/claude-code/hooks). The `continue_` key in the response map is renamed to `continue` before it is sent to the CLI, because `continue` is a Go keyword.

**A hook that guards should set `FailClosed: true`.** By default an error returned by a handler is dropped and the call proceeds. With `FailClosed`, an error or a panic denies the call on `PreToolUse` and `PermissionRequest`, and blocks the prompt on `UserPromptSubmit`. A handler that never returns is bounded by `Timeout`: past it the CLI stops waiting and does not run the call, and a guard with no `Timeout` gets `DefaultFailClosedTimeout` (60 seconds). A hook with no `FailClosed` and no `Timeout` holds the call for as long as its handler takes.

### MCP servers

Attach external MCP servers to a session:

```go
opts := agent.DefaultOptions()
opts.MCPServers = []agent.MCPServerConfig{
    {
        Name:    "my-tools",
        Type:    "stdio",
        Command: "my-mcp-server",
        Args:    []string{"--port", "8080"},
        Env:     map[string]string{"API_KEY": os.Getenv("API_KEY")},
    },
}
```

HTTP/SSE servers are also supported (`Type: "http"` or `Type: "sse"` with a `URL`).

#### In-process tools

A Go function can be a tool with no subprocess and no port. The CLI sends the server's MCP traffic over the control
channel and the SDK answers from your process:

```go
add := agent.MCPTool{
    Name:        "add",
    Description: "Adds two numbers",
    InputSchema: json.RawMessage(`{"type":"object","properties":{"a":{"type":"number"},"b":{"type":"number"}}}`),
    Handler: func(ctx context.Context, args json.RawMessage) (agent.MCPToolResult, error) {
        var in struct{ A, B float64 }
        if err := json.Unmarshal(args, &in); err != nil {
            return agent.MCPToolResult{}, err
        }
        return agent.MCPToolResult{Content: []agent.MCPContent{agent.TextContent(fmt.Sprint(in.A + in.B))}}, nil
    },
}
opts.MCPServers = append(opts.MCPServers, agent.SDKMCPServerConfig(agent.NewSDKMCPServer("calc", "1.0.0", add)))
```

To skip the hand-written schema, `agent.NewTypedMCPTool` derives it from a Go struct and decodes the arguments for you:

```go
type addArgs struct {
    A float64 `json:"a" description:"first addend"`
    B float64 `json:"b"`
    Mode string `json:"mode,omitempty" enum:"fast,exact"`
}

add := agent.NewTypedMCPTool("add", "Adds two numbers",
    func(ctx context.Context, in addArgs) (agent.MCPToolResult, error) {
        return agent.MCPToolResult{Content: []agent.MCPContent{agent.TextContent(fmt.Sprint(in.A + in.B))}}, nil
    })
```

A field is required unless it is a pointer or tagged `omitempty`/`omitzero`; `description` and `enum` tags fill those schema keywords.
A type it cannot describe (a func, a channel, a recursive struct) panics when the tool is built.

The model sees the tool as `mcp__calc__add`. An error returned by the handler, or a panic in it, fails that one call
(`isError` on the result) and nothing else. Only tools are served: not resources or prompts, and the server cannot
send requests or notifications to the CLI. Tested against the stub CLI only, not yet a live one.

### Session management

```go
import "github.com/taumatix/claude-agent-sdk-go/domains/sessions"

// Read a session the CLI wrote: import it from ~/.claude/projects into a store.
store := sessions.NewMemorySessionStore()
err := sessions.ImportSessionToStore(ctx, sessionID, store, sessions.ImportOptions{})

key := sessions.ProjectKeyForDirectory(projectDir) // the directory the session ran in
list, err := sessions.ListSessionsFromStore(ctx, store, key, projectDir, 0, 0)
msgs, err := sessions.GetSessionMessagesFromStore(ctx, store, key, sessionID, 0, 0)
```

`RenameSessionViaStore`, `TagSessionViaStore`, `ForkSessionViaStore` and `DeleteSessionViaStore` change a session held
in a store. The older functions on `FilesystemStore` (`GetSession`, `RenameSession`, `TagSession`) are deprecated; they find
sessions in every project directory, the CLI's included, after v1.1.0.

#### Mirroring the transcript to your own store

```go
opts := agent.Options{
    SessionStore: sessions.NewFileSessionStore("/var/lib/myapp/transcripts"),
    // SessionStoreFlush: agent.SessionStoreFlushEager, // append every frame, not per result
}
for msg, err := range agent.Query(ctx, "hello", opts) {
    if msg.System != nil && msg.System.Subtype == "mirror_error" {
        log.Printf("transcript not stored: %s", msg.System.Raw) // the session carries on
    }
}
```

Any `sessions.SessionStore` works. The CLI still writes its own transcript; the store gets a copy. Make `Append` skip an
entry whose `uuid` it already holds, since a retried batch can overlap one that partly landed. `Append` runs on the
message-reading goroutine, so a slow store slows reading.

### Error handling

```go
import (
    sdkerrors "github.com/taumatix/claude-agent-sdk-go/domains/errors"
    "errors"
)

for msg, err := range agent.Query(ctx, prompt, opts) {
    if err != nil {
        var notFound *sdkerrors.CLINotFoundError
        var initErr  *sdkerrors.InitializeError

        switch {
        case errors.As(err, &notFound):
            fmt.Println("claude CLI not found — install with: npm install -g @anthropic-ai/claude-code")
        case errors.As(err, &initErr):
            fmt.Println("handshake failed:", initErr.Msg)
        default:
            log.Fatal(err)
        }
        return
    }
}
```

The CLI's exit code and stderr are not reported, so run `claude` by hand to see why a handshake failed.

### Custom transport (testing)

To test code that drives the SDK without spawning a process, set `Options.Transport`. A fake has to answer the
`initialize` control request with the same `request_id`, and its `Receive` has to return when the context or `Close`
says so; otherwise the query hangs. [`domains/agent/site_example_test.go`](domains/agent/site_example_test.go) has a
working one (`replay`).

### Runtime controls

```go
client := agent.NewClient(opts)
client.Connect(ctx)

// Interrupt the currently running generation
client.Interrupt(ctx)

// Change permission mode mid-session
client.SetPermissionMode(ctx, agent.PermissionModeAcceptEdits)

// ...or ask for the mode the CLI says is now in effect
mode, err := client.ChangePermissionMode(ctx, agent.PermissionModePlan)

// Swap models mid-session
client.SetModel(ctx, "claude-haiku-4-5")
```

## Configuration reference

The API reference is [docs/api.md](docs/api.md). Architecture and internals are in [docs/architecture.md](docs/architecture.md).

## Project structure

```
domains/
  agent/           # Public API — Query(), Client, Options, callbacks
  messages/        # Message and ContentBlock types
  transport/       # Transport interface
    subprocess/    # Real CLI subprocess transport
  sessions/        # Session management (list, rename, tag, fork, delete)
  errors/          # Typed error hierarchy
shared/
  jsonlines/       # Newline-delimited JSON I/O
  reqid/           # Unique request ID generation
cmd/
  example/         # Runnable example
```

## Versioning and stability

From v1.0.0 this module follows [Semantic Versioning](https://semver.org/) and Go's compatibility promise:
code that compiles against v1.x keeps compiling against every later v1.y.

- New functions, option fields, constants and optional interfaces land in minor releases.
- Deprecated symbols keep working for the whole of v1.
- Every pull request runs `apidiff` against its base and fails on an incompatible public API change.
- What is promised, and what can still grow (struct fields, open string sets, new message kinds), is in
  [API.md](API.md). What this module was checked against, including the Claude CLI, is in [UPSTREAM.md](UPSTREAM.md).

## License

Apache-2.0 — see [LICENSE](LICENSE). The upstream Python SDK is MIT; its notice is retained in [NOTICE](NOTICE).

This project is a Go port of the official [Claude Agent SDK for Python](https://github.com/anthropics/claude-agent-sdk) by Anthropic, PBC.
