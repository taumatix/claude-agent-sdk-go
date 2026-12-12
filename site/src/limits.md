## Known problems in 1.1.0

| Problem | Do instead |
|---|---|
| `ToolPermissionFunc` is never called unless `PermissionPromptTool` is `"stdio"`. Fixed on the main branch, not yet released. | Set both. |
| A CLI that exits after the handshake ends the loop with no error. Fixed on the main branch, not yet released. | Require a `Result`. |
| Cancelling the context can end the loop with no error. Fixed on the main branch, not yet released. | Check `ctx.Err()` after the loop. |
| The CLI's exit code and stderr are not reported. Fixed on the main branch, not yet released. | Run `claude` by hand to see the message. |
| With `AppendSystemPrompt` set, `SystemPrompt` is dropped. Fixed on the main branch, not yet released. | Put both texts in one field. |
| A hook that returns an error lets the call proceed, unless it sets `FailClosed`. | [Set `FailClosed`](/tools/#hooks) on hooks that guard. |
| On a `Client`, a turn you stop reading leaks into the next `Query`. Fixed on the main branch, not yet released. | Reconnect. |
| `sessions.GetSession`, `RenameSession` and `TagSession` (deprecated) do not find CLI-written sessions. | [Import into a store](/sessions/#read-past-sessions). |

## Checked and not checked

CI runs the tests on Linux against a stub of the CLI. The live suite, which calls the real CLI and
API, last passed in full on CLI 2.1.283 (2026-11-27); the newest CLI whose protocol has been
compared is 2.1.288.

These have been written from the Python SDK's source and tested against the stub only, so try them
before you rely on them:

- `Client.ReconnectMCPServer`, `ToggleMCPServer`, `StopTask`, `RewindFiles`
- `Options.Sandbox` and `Options.TaskBudget`
- the typed `Init` message, and most typed hook inputs and outputs
- `ForkSessionViaStore`, subagent transcript functions, and `ImportSessionToStore` on every shape
  of project directory

Windows is not tested.

## Not ported

- Resuming a session from a `SessionStore`.
- Typed values where Python has them but Go keeps a string or raw JSON, such as `Usage` and
  `ModelUsage`.
- Some CLI flags have no field; use `ExtraArgs`.

[docs/upstream-surface.txt](https://github.com/taumatix/claude-agent-sdk-go/blob/main/docs/upstream-surface.txt)
lists every name the Python SDK exports and what this SDK does with it.

## Upstream

Ported from [`claude-agent-sdk-python`](https://github.com/anthropics/claude-agent-sdk-python) at
commit `566e41f` (2026-03-30). On 2026-12-06 upstream was 585 commits ahead. Content blocks, task
and hook messages, session state and the end of a query have since been brought up to date, as have
a number of individual features; behaviour upstream added in other places may be missing.
[UPSTREAM.md](https://github.com/taumatix/claude-agent-sdk-go/blob/main/UPSTREAM.md) has the
current pins and check dates.

## Versioning

From v1.0.0 the module follows [Semantic Versioning](https://semver.org/) and Go's compatibility
promise: code that compiles against v1.x compiles against every later v1.y. CI fails a pull request
that makes an incompatible change to the public API.

Within v1, structs can gain fields (use keyed literals), and new message kinds and string values can
appear. Interfaces do not gain methods. Deprecated symbols keep working. Error message text is not
part of the promise. The CLI's own behaviour is outside it too.
[API.md](https://github.com/taumatix/claude-agent-sdk-go/blob/main/API.md) has the full contract.

Releases before 1.0.0 were under the MIT licence; 1.0.0 is Apache-2.0. The upstream SDK's MIT
notice is in `NOTICE`.
