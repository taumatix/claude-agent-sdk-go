## One process, two pipes

The SDK runs `claude` with `--output-format stream-json --input-format stream-json`, turns your
`Options` into flags, and exchanges one JSON object per line over stdin and stdout.

1. The SDK sends an `initialize` request that registers your hooks.
2. It sends your prompt.
3. The CLI streams messages. When it needs your code (a permission, a hook, an in-process tool)
   it sends a request on stdout, and the SDK writes the answer to stdin.
4. A `result` message ends the turn.
5. The SDK closes stdin. If the CLI has not exited after 5 seconds it is interrupted, and after
   5 more it is killed.

The CLI's stderr is discarded.

## When a Query ends

Usually at the first `Result`. A background agent that finishes later wakes the session for
another turn, which may need your hooks, so the loop stays open for it and you can see more than
one `Result`. Background shells and monitors are not waited for.

The SDK learns this from the CLI's session state where the CLI reports it, and otherwise from the
task messages. After a result, the wait for the CLI is capped by
`CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS`, ten minutes by default. A background agent that is still
running is **not** capped. If your prompts can start agents, set a context deadline.

## Deadlines and goroutines

- Cancelling the context passed to `Query` ends the loop and stops the CLI. The loop does not
  always yield the context's error, especially if your loop body was busy at that moment, so check
  `ctx.Err()` after it.
- Breaking out of the loop stops a `Query` at once. For a `Client`, see
  [Sessions](/sessions/#several-turns-in-one-process).
- Hooks, permission callbacks and tool handlers run on their own goroutines, possibly several at
  once. Protect shared state.
- Up to 64 messages are buffered. A loop body that blocks longer than that stalls the reading of
  the CLI, including its requests to your callbacks.

## Test without the CLI

Set `Options.Transport` to drive your code from canned lines, with no process, network or cost. A
fake has to answer the `initialize` request with the same `request_id`, and its `Receive` has to
return when the context or `Close` says so. This one does both:

```go include=domains/agent/site_example_test.go#transport
```

```go
opts := agent.DefaultOptions()
opts.Transport = newReplay(
    `{"type":"assistant","session_id":"s","message":{"role":"assistant","content":[{"type":"text","text":"hi"}]}}`,
    `{"type":"result","subtype":"success","session_id":"s","is_error":false,"num_turns":1,"result":"hi"}`,
)
```

A transport is used once: make a new one for each `Query`.
