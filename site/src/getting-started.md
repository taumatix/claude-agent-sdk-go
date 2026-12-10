## Prerequisites

- **Go 1.23** or later.
- **Claude Code** 2.0.0 or later:

  ```sh
  npm install -g @anthropic-ai/claude-code
  claude -v
  ```

  Some features need a much newer CLI than 2.0.0, so install a current one.
- **Authentication.** The CLI uses its own: either log in by running `claude` once, or set
  `ANTHROPIC_API_KEY`. The SDK passes your environment to the subprocess and has no credential
  setting of its own. Queries are billed to that account.

The SDK finds `claude` on your `PATH`, then in the usual npm and `~/.claude/local` locations. Set
`Options.CLIPath` to use another binary.

## Install

```sh
go mod init example.com/quickstart
go get github.com/taumatix/claude-agent-sdk-go
```

## First query

Save this as `main.go`:

```go include=examples/quickstart/main.go
```

```sh
go run .
```

The program prints Claude's reply. `agent.Query` starts a `claude` process, sends the prompt,
yields each message and stops the process when the loop ends.

## Check for failure in two places

An error from the iterator means the SDK could not run or follow the CLI. It does **not** cover
these:

- **The turn failed.** A missing login, an API error or a turn limit arrives as a normal
  `Result` message with `IsError` set. `Result.Err()` turns it into a Go error.
- **The run was cut short.** If `claude` dies after the handshake, or sometimes when your context
  is cancelled, the loop ends with no error and no `Result`. Treat a loop without a `Result` as a
  failure, as `finished` does above.

## If it does not start

| Error | Cause and fix |
|---|---|
| `CLINotFoundError` | No `claude` on `PATH` or in the known locations. Install it or set `CLIPath`. |
| `CLIVersionError` | The CLI is older than 2.0.0. Upgrade it, or set `SkipVersionCheck`. |
| `initialize request cancelled` | The CLI exited at once, for example on a flag it does not know. Its stderr is discarded, so run `claude` by hand with the same settings to see why. |
| `initialize timeout` | The CLI did not answer within 60 seconds, or your context ended first. |
| A result saying `Not logged in` | The CLI has no credentials. Log in, or set `ANTHROPIC_API_KEY`. |

## Read the messages

Each `messages.Message` has one main field set. This loop handles the common ones:

```go include=domains/agent/site_example_test.go#messages
```

Some `system` messages also fill a typed field next to `System`, such as `PermissionDenied` here,
so put typed cases first. The [reference](/reference/#messages) lists them.

## Next

- Claude's tool calls are denied if they need approval and nothing grants it. Read
  [Tools and permissions](/tools/) before asking it to change anything.
- By default the model does **not** get Claude Code's system prompt. See
  [system prompt](/reference/#system-prompt).
