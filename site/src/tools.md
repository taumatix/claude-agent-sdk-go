## What runs without asking

The CLI decides this, from its permission mode, its allow and deny rules and its settings files.
Under `--print`, which is how the SDK runs it, a call that would need approval is **denied** if
nothing can answer. You see it as a `PermissionDenied` message and in `Result.PermissionDenials`.

Three ways to let a call through:

```go
opts := agent.DefaultOptions()
opts.AllowedTools = []string{"Read", "Bash(go test:*)"} // allow rules
opts.PermissionMode = agent.PermissionModeAcceptEdits   // allow file edits
opts.WorkingDirectory = "/srv/repo"                     // where it works
```

`DisallowedTools` adds deny rules. `PermissionModeBypass` approves everything except explicit deny
rules; use it only in a sandbox you can throw away.

## Decide each call in Go

Set `ToolPermissionFunc` **and** `PermissionPromptTool: "stdio"`:

```go include=domains/agent/site_example_test.go#permissions
```

`"stdio"` tells the CLI to send permission questions to the SDK. Up to v1.1.0, without it the
function is never called and those calls are denied. On the main branch the SDK sets it for you when
a callback is given; that is not yet released.

The function is asked only about calls that need approval. An `AllowedTools` entry for a whole tool,
or `PermissionModeBypass`, approves calls before it runs, and the SDK logs a warning when your
options do that.

A `PermissionResult` can also:

- change the input the tool receives (`UpdatedInput`);
- accept the CLI's "always allow" suggestion (`UpdatedPermissions: req.Suggestions`);
- stop the whole turn when refusing (`Interrupt: true`).

The older `ToolPermissionHandler` is deprecated.

## Hooks

A hook runs in your process on a CLI event, whether or not the call needs permission. Use one to
see or block **every** call:

```go include=domains/agent/site_example_test.go#hooks
```

The map key is a Claude Code
[hook event name](https://docs.anthropic.com/en/docs/claude-code/hooks).
`PreToolUse`, `PostToolUse`, `PostToolUseFailure`, `UserPromptSubmit`, `Stop`, `SubagentStop`,
`SubagentStart`, `PreCompact`, `Notification` and `PermissionRequest` have typed inputs; any other
event arrives as `*agent.UnknownHookInput`.

**Set `FailClosed: true` on a hook that guards,** as above. By default an error returned by a hook
is dropped and the call goes ahead. With `FailClosed`, an error or a panic denies the call on
`PreToolUse` and `PermissionRequest`, and blocks the prompt on `UserPromptSubmit`. A handler that
never returns is bounded by `Timeout`: past it the CLI stops waiting and does not run the call, and a
guard with no `Timeout` gets `DefaultFailClosedTimeout` (60 seconds). A hook with no `FailClosed` and no
`Timeout` holds the call for as long as its handler takes.

## Go functions as tools

`agent.NewTypedMCPTool` derives the input schema from a struct and decodes the arguments:

```go include=domains/agent/site_example_test.go#tool
```

- The model sees the tool as `mcp__calc__add`. Allow that name, or approve it in
  `ToolPermissionFunc`, or the call is denied.
- A field is required unless it is a pointer or tagged `omitempty` or `omitzero`. The
  `description` and `enum` tags fill those schema keywords.
- A type that cannot be described (a func, a channel, a recursive struct) panics when you build
  the tool.
- A handler error or panic fails that one call; the session carries on.

To write the schema yourself, fill in an `agent.MCPTool`. Only tools are served, not MCP resources
or prompts.

## External MCP servers

```go include=domains/agent/site_example_test.go#external-mcp
```

`Type` is `stdio` (with `Command`, `Args`, `Env`), `http` or `sse` (with `URL`).
`StrictMCPConfig` makes the CLI ignore every MCP server except these. On a connected `Client`,
`MCPStatus`, `ReconnectMCPServer` and `ToggleMCPServer` inspect and control them.
