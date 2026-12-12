## Packages

All under `github.com/taumatix/claude-agent-sdk-go/domains/`. Full signatures are on
[pkg.go.dev](https://pkg.go.dev/github.com/taumatix/claude-agent-sdk-go).

| Package | Holds |
|---|---|
| `agent` | `Query`, `Client`, `Options`, permissions, hooks, in-process tools |
| `messages` | `Message` and content blocks |
| `sessions` | Session stores and transcript functions |
| `errors` | Error types |
| `transport` | The `Transport` interface; `transport/subprocess` runs the CLI |

## Options

An empty field sends no flag, apart from the system prompt.

### System prompt

| Fields set | The model gets |
|---|---|
| none | A one-line agent prompt, not Claude Code's. The SDK sends `--system-prompt ""`. |
| `SystemPrompt` | Your prompt in its place. |
| `AppendSystemPrompt` | Claude Code's prompt, then your text. |
| both | Your prompt, then your text. In 1.1.0 and earlier `SystemPrompt` is dropped. |
| `SystemPromptFile` | The file's contents, plus `AppendSystemPrompt`. `SystemPrompt` is not sent. |

### Model and limits

| Field | CLI flag |
|---|---|
| `Model`, `FallbackModel` | `--model`, `--fallback-model` |
| `MaxTurns` | `--max-turns` |
| `MaxBudgetUSD` | `--max-budget-usd` |
| `TaskBudget` | `--task-budget` |
| `Effort` | `--effort` |
| `Thinking`, `ThinkingDisplay` | `--thinking`, `--thinking-display` |
| `MaxThinkingTokens` | `--max-thinking-tokens` (ignored when `Thinking` is set) |
| `Betas` | `--betas` |

`Effort`, `Thinking`, `ThinkingDisplay`, `SettingSources` and `Betas` are strings with constants
such as `agent.EffortHigh` and `agent.ThinkingAdaptive`, so a newer CLI's values work too.

### Tools and permissions

| Field | Effect or flag |
|---|---|
| `Tools` | `--tools`: which built-in tools exist |
| `AllowedTools`, `DisallowedTools` | `--allowedTools`, `--disallowedTools` |
| `PermissionMode` | `--permission-mode`: `default`, `acceptEdits`, `plan`, `bypassPermissions` |
| `PermissionPromptTool` | `--permission-prompt-tool`; `"stdio"` for the callback |
| `PermissionPrompts` | `--permission-prompts`: `host` or `none` |
| `ToolPermissionFunc` | [Your callback](/tools/#decide-each-call-in-go) |
| `AskWhenAutoModeCannotCheck` | In auto mode, asks `ToolPermissionFunc` about a call the CLI cannot check instead of refusing it; the request has `AutoModeUnchecked` set. Needs the next release. |
| `HookHandlers` | [Your hooks](/tools/#hooks) |
| `IncludeHookEvents` | `--include-hook-events` |
| `Sandbox` | Merged into `--settings` under `sandbox`. After 1.1.0 it is merged with a `sandbox` already in `Settings`; before, it replaced it. |
| `MCPServers`, `StrictMCPConfig` | `--mcp-config`, `--strict-mcp-config` |

### Session and environment

| Field | Effect or flag |
|---|---|
| `SessionID`, `ResumeSessionID` | `--session-id`, `--resume` |
| `ContinueSession`, `ForkSession` | `--continue`, `--fork-session` |
| `NoSessionPersistence` | `--no-session-persistence` |
| `SessionStore`, `SessionStoreFlush` | [Transcript mirroring](/sessions/#copy-transcripts-to-your-own-storage) |
| `FromPR` | `--from-pr` |
| `WorkingDirectory`, `AddDirs` | The process directory; `--add-dir` |
| `Worktree`, `WorktreeName` | `--worktree` |
| `Settings`, `SettingSources` | `--settings`, `--setting-sources` |
| `Agents` | `--agents`: subagents with a description and prompt |
| `PluginDirs`, `PluginURLs` | `--plugin-dir`, `--plugin-url` |
| `DisableSlashCommands`, `Brief` | `--disable-slash-commands`, `--brief` |
| `JSONSchema` | `--json-schema`; the answer is in `Result.StructuredOutput` |
| `IncludePartialMessages` | `--include-partial-messages`; fills `StreamEvent` |
| `ExtraArgs` | Any other flag; an empty value sends the bare flag |
| `Env` | Added to the inherited environment |
| `CLIPath`, `SkipVersionCheck` | Which binary, and whether to check its version |
| `Transport` | Replaces the subprocess |

## Messages

Main fields of `messages.Message`:

| Field | Meaning |
|---|---|
| `Assistant` | Model output, as content blocks |
| `User` | User turns, including tool results |
| `System` | CLI events; `Subtype` says which, `Raw` has the whole message |
| `Result` | End of a turn: `NumTurns`, `TotalCostUSD`, `IsError`, `Result`, `Usage` and more |
| `StreamEvent` | Partial output, with `IncludePartialMessages` |
| `RateLimit` | Rate limit status changed |
| `ConvReset` | The conversation was replaced; running totals restart |

`TotalCostUSD` is a pointer; check it before dereferencing.

Typed fields set together with `System`: `Init`, `TaskStarted`, `TaskProgress`, `TaskUpdated`,
`TaskNotification`, `HookEvent`, `BackgroundTasksChanged`, `SessionStateChanged`,
`PermissionDenied`, `APIRetry`, `ThinkingTokens`, `CompactBoundary`, `Informational`.
`SessionStateChanged` is sent only if you set `CLAUDE_CODE_EMIT_SESSION_STATE_EVENTS=1`.
`SystemMessage.Data` is deprecated and always nil.

Content blocks: `Text`, `Thinking`, `ToolUse`, `ToolResult`, `ServerToolUse`, `ServerToolResult`,
and `Unknown` for a type this version does not model, with its raw JSON.

New message kinds and values can appear in minor releases, so give every switch a `default` or
ignore what you do not match.

## Errors

Match with `errors.As`:

```go include=domains/agent/site_example_test.go#errors
```

| Type | Returned when |
|---|---|
| `CLINotFoundError` | No CLI at `CLIPath` or in the search locations |
| `CLIVersionError` | CLI older than 2.0.0. If `claude -v` fails or takes over 2 seconds, the CLI is started anyway. After 1.1.0 the limit is 10 seconds. |
| `CLIConnectionError` | The process could not be started |
| `InitializeError` | The handshake failed or timed out; also a control request cut off by the CLI |
| `ProcessError` | Reading from the CLI failed, or it reported a fatal error. `ExitCode` and `Stderr` are not filled in. |
| `CLIJSONDecodeError` | A line from the CLI was not valid JSON for its type |
| `ResultError` | In `messages`: what `Result.Err()` returns for a failed turn |

## Environment variables

Set these in `Options.Env` or in your own environment.

| Variable | Effect |
|---|---|
| `ANTHROPIC_API_KEY` | Read by the CLI to authenticate |
| `CLAUDE_CONFIG_DIR` | Where the CLI and the session functions keep files |
| `CLAUDE_AGENT_SDK_SKIP_VERSION_CHECK=1` | Skip the version check (your own environment only) |
| `CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS` | Longest wait for the CLI after a result; default 600000 |
| `CLAUDE_CODE_EMIT_SESSION_STATE_EVENTS=1` | Deliver `idle`, `running`, `requires_action` messages |
| `CLAUDE_CODE_ENABLE_SDK_FILE_CHECKPOINTING` | Needed for `Client.RewindFiles` |

The SDK also sets `CLAUDE_CODE_ENTRYPOINT=sdk-go` and `CLAUDE_CODE_SDK_READS_SESSION_STATE`, and
removes `CLAUDECODE` from the inherited environment.
