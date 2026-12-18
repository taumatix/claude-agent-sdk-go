## Several turns in one process

`agent.Query` starts a new CLI for each prompt. `agent.Client` keeps one running, so later prompts
see earlier ones:

```go include=domains/agent/site_example_test.go#client
```

Two rules:

- **The context you pass to `Connect` bounds the whole connection.** When it ends, the CLI is
  killed. Put per-turn deadlines on `Query`.
- **Read each `Query` to the end.** If you `break` or its context ends, the rest of that turn
  stays queued and is delivered to your next `Query`. `Disconnect` and connect again instead.

While connected you can also call `Interrupt`, `SetModel`, `SetPermissionMode` (or `ChangePermissionMode`, which also returns the mode in effect), `ContextUsage`,
`StopTask` and `RewindFiles`. Apart from `Interrupt`, these wait for a reply; call them between
queries or from another goroutine, with a deadline.

## Resume a conversation

The CLI saves each session. `Result.SessionID` names it.

| Option | Effect |
|---|---|
| `ResumeSessionID` | Continue that session. |
| `ContinueSession` | Continue the most recent session in the working directory. |
| `ForkSession` | With either of the above, branch into a new session ID. |
| `SessionID` | Choose the ID of a new session (a UUID). |
| `NoSessionPersistence` | Do not save the session; it cannot be resumed. |

## Read past sessions

Import a session the CLI wrote into a store, then list and read it:

```go include=domains/agent/site_example_test.go#history
```

Pass the working directory the session ran in as `projectDir`.

The deprecated `sessions.GetSession`, `RenameSession` and `TagSession` work on a `FilesystemStore`
over `~/.claude/projects` after v1.1.0 and find sessions in every project directory. Before that they
looked only at the top of the directory and reported a session the CLI wrote as not found. New code
should use the `*ViaStore` and `*FromStore` functions.

## Copy transcripts to your own storage

Set `Options.SessionStore` and the CLI mirrors the transcript to it while it runs:

```go include=domains/agent/site_example_test.go#mirror
```

The CLI still writes its own copy. `FileSessionStore` keeps JSON-lines files and
`MemorySessionStore` keeps them in memory. A failed append is retried twice, then reported as a
`system` message with subtype `mirror_error`; read `msg.System.Raw`. The session carries on.

Entries are batched and appended when a result arrives. Set
`SessionStoreFlush: agent.SessionStoreFlushEager` to append each one as it comes.

## Write a store

A store needs `Append` and `Load`. Add `SessionLister`, `SessionDeleter` and `SubkeyLister` to
support listing, deletion and subagent transcripts. Skip an entry whose `uuid` you already hold,
because a retried batch can overlap one that partly landed. `Append` runs on the goroutine that
reads the CLI, so a slow store slows the run.

Check your implementation with the conformance suite:

```go
func TestMyStore(t *testing.T) {
    sessionstoretest.Run(t, func(t *testing.T) sessions.SessionStore {
        return newMyStore(t)
    })
}
```

On any store you can then use `RenameSessionViaStore`, `TagSessionViaStore`,
`DeleteSessionViaStore`, `ForkSessionViaStore`, `ListSubagentsFromStore` and
`GetSubagentMessagesFromStore`. Resuming a session **from** a store is not implemented: the CLI
resumes from its local files.
