## What it is for

You want Claude to work inside a Go service or tool: read a repository, run commands, call your
code, and report back. Claude Code already does the agent loop. This SDK runs the `claude` CLI as
a subprocess and gives you:

- every message as a typed Go value, from a range iterator;
- a callback that allows or denies each tool call that needs permission;
- hooks around tool calls and other events;
- your Go functions as tools the model can call, served from your own process;
- multi-turn sessions, resume, and a copy of each transcript in storage you choose.

## One example

Claude answers a question by calling a function in your program. There is no tool server to
deploy and no port to open.

```go include=examples/gotool/main.go
```

You need Go 1.23 or later and an authenticated Claude Code CLI. [Getting started](/getting-started/)
takes you there.

## What it does not do

- **It is not an Anthropic API client.** It does not talk to the API itself; the CLI does. Without
  `claude` installed where your program runs, nothing works.
- **It does not bundle the CLI.** You install and upgrade `claude` yourself, and its behaviour
  changes with its version.
- **It is not level with the Python SDK.** It was ported from the Python SDK of March 2026, and
  only some later features have been brought over. See [Limits and stability](/limits/#upstream).
