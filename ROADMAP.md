# Roadmap

Ordered by how much each entry limits real deployments. Each entry says what breaks today.

## Road to v1.0.0 (my human, 2026-11-26: "feature complete, forward compatible, avoid v2, then release")

v1.0.0 ships when every entry below is done and the rest of this file is either done or explicitly
marked as additive-after-1.0. An entry is a gate if finishing it later could force a breaking
change; if it is only new surface, it can follow 1.0 in a minor. Source: the
v2-risk audit of v0.12.0 (2026-11-26). Release goes on the next fortnightly train after the last gate closes.

Status 2026-11-26: gates 1-6 are merged or in review (#84-#89). Gate 8 decision: entries 1, 5 and 6 and the
`UsageTyped()`/`ModelUsageByModel()` accessors only add types, constants, methods or optional interfaces, so they
follow 1.0 in minors. Floor measured 2026-11-27 (stays 2.0.0, see UPSTREAM.md); live suite green on CLI 2.1.283. Remaining before the train: golden-file replay in CI (additive, may follow 1.0).

Gates, in order (each ships on its own as a PR, `[Unreleased]` until the train):

1. **Typed hook handler.** `HookHandler` is `func(ctx, id, json.RawMessage) (map[string]interface{}, error)`
   (`domains/agent/callbacks.go:79`), baked into `HookMatcher.Handler` and `Options.HookHandlers`. Add
   `TypedHookHandler func(ctx, HookInput) (HookJSONOutput, error)` and `HookMatcher.TypedHandler`; `Handler` wins if
   both are set. Mark `HookHandler` legacy. Add typed input structs for the hook events that lack one (SessionStart, ...).
2. **Deprecate what must never grow.** `ToolPermissionHandler` (cannot express `UpdatedInput`/`Interrupt`) → `ToolPermissionFunc`;
   the old `sessions.Store` and its six free functions → `SessionStore` and the `*ViaStore` functions. `// Deprecated:` plus a CHANGELOG
   line saying both stay through v1, frozen. Decide whether `FilesystemStore` gets a `SessionStore` adapter.
3. **CLI version floor: do the flip before 1.0.** Measure the oldest CLI that works (see "Make the `claude` CLI version
   floor the default"), add `SkipVersionCheck`, make the check default-on in a 0.x minor. After 1.0 this is a behaviour break.
4. **Settle `ResultError`.** Document that an `is_error` result is returned, never raised, and add `(*ResultMessage).Err() error`
   as the opt-in. Never make `Query` yield an error for it after 1.0.
5. **Closed string types.** `Options.Effort`, `Thinking`/`ThinkingDisplay`, `SettingSources`, `Betas`, `SystemInitMessage.FastModeState`,
   `RateLimitInfo.Status`/`RateLimitType`, `MCPServerStatus.Status` (the `MCPConnectionStatus` type already exists), `MCPServerStatus.Config`.
   Retyping a `string` field breaks assignment from a `string` variable. Per field, either type it now (0.x) or keep `string`
   permanently with documented constants and a typed accessor. Same for `ResultMessage.Usage`/`ModelUsage`: keep raw, add
   `UsageTyped()`/`ModelUsageByModel()`.
6. **Write the promises down.** Doc comments saying: `Message` and `ContentBlock` populate one typed field plus (for `system`) `System`;
   enum-like string types are open sets, callers need a `default`; structs are built with keyed fields; new `Transport` and store
   capabilities arrive as optional interfaces. Add an `API.md` stating the v1 compatibility contract, and
   `docs/` apidiff baseline for 1.0.
7. **Live verification of what 1.0 will promise.** Roadmap 0b, 3, 4 and 6b: nothing marked "never seen live" in the exported
   surface should reach 1.0 without either a live run or a doc line saying it is unverified. Entry 3's golden-file replay in CI is
   the part that needs no credential.
8. **Feature completeness.** Remaining items in "What the surface inventory found missing" and entries 1, 5 and 6 are additive;
   for each, decide: ship before 1.0, or confirm it adds no field/signature change and defer. Record the decision here.
9. **Release v1.0.0.** Verify from scratch (`go get github.com/taumatix/claude-agent-sdk-go@v1.0.0` in an empty module, run the
   example), README "Versioning and stability" rewritten for v1, UPSTREAM.md refreshed.

## Upstream changes of 2026-12-07 to 2026-12-11, not yet compared (read 2026-12-12)

Read from the commit list of `claude-agent-sdk-python` after the 585-commit count of 2026-12-06. #1500 is ported. The rest
have not been checked against this port, so each one is a question and not a finding:

- #1500's sandbox types (filesystem, credentials, TLS termination, ripgrep and the entries inside them) are ported, with the
  other keys upstream's `SandboxSettings` has. Not run against a CLI that enforces them: the stub only reads `--settings`.
- #1626 (`ask_when_auto_mode_cannot_check`) is ported: `Options.AskWhenAutoModeCannotCheck`, checked against the CLI's binary
  (both keys are in 2.1.341) and accepted by 2.1.332 and 2.1.341 in a stub-API run. Not driven: a call auto mode really cannot check.
- `receive_response()` can now wait for background sub-agents, opt-in, and warns when the SDK stops a run early
  (cbb3dae). The warning is ported (2026-12-13): closing a CLI that is still running five seconds after its input
  closed logs what was cut off. The opt-in wait is not needed here, since this port waits through the CLI's "idle" by
  default (entry on ending a Query); whether it waits for background sub-agents specifically is not checked.
- #1504 (a default message for a blank deny) and #1503 (a long path's directory must be one whose sessions record that
  path) are ported. #1602 resumes a deferred tool call from a stream with no prompt; here `Query` always writes its
  prompt and keeps stdin open until the run ends, so there is no such case.
- #1621 keeps the CLI's OS credential store login when a session is resumed from a `SessionStore`, by setting
  `CLAUDE_SECURESTORAGE_CONFIG_DIR` beside the temporary `CLAUDE_CONFIG_DIR`. Resuming from a store is not ported
  (limits page, "Not ported"), so there is nothing to change; whoever ports it needs that variable (set from
  `Options.Env`'s `CLAUDE_CONFIG_DIR`, else the process's, else `""`, unless the caller set it) and a test for it.
- #1635 ends the message loop when `disconnect()` is called during it. Checked 2026-12-12: here the loop already ends
  without an error and without hanging, from the loop body and from another goroutine
  (`TestDisconnectDuringAQueryEndsTheLoopWithoutAnError`), so there is nothing to port.

## Closing the gap to `claude-agent-sdk-python`

The port is pinned to `566e41f` (2026-03-30); upstream is **476 commits ahead** as of 2026-10-03
and released `v0.2.163` on 2026-09-30. The test suite is green, and no test
can fail for a feature that was never ported.

A single 476-commit catch-up is too big to review, so it is taken in slices,
each usable on its own. The `UPSTREAM.md` pin moves only as far as a
slice actually verifies — a pin that jumps to HEAD because the tests passed is the same lie in a
newer commit.

Live breaks come before missing features: a wire type the SDK gets wrong
corrupts what a working user already receives, while a feature that was never ported stays
absent. Four slices have shipped. The first two found a live break rather than a missing
feature; the third (session state and background tasks, 2026-09-27) found one next to it, and the
fourth (2026-10-03) fixed it for CLIs that report state. A fifth (2026-10-09) closed the
ledger-reset question: a ledger lives and dies with its `sessionManager`, so every `Connect` starts
empty, and a repeated `initialize` cannot occur because this SDK initializes once per process.
Entry 0b remains:

- **Content blocks** (2026-09-20) — the SDK matched `server_tool_result`, a name no CLI emits, and
  was dropping every server-side tool result.
- **System lifecycle messages** (2026-09-25) — `SystemMessage.Data` was bound to a `data` key that
  no CLI emits, so the payload of *every* system message was unreachable. The entry had this filed
  as "the caller has to hand-decode `Data`"; there was nothing in `Data` to decode.

Both were found the same way, and every slice below should do the same: **check what the CLI
binary emits**, not what the SDK expects or what upstream's dataclasses say. The
binary is a usable reference — it ships zod schemas naming every field of every message it sends
(see entry 2). Reading them also found `hook_progress`, a message upstream's Python SDK does not
model at all.

### 0b. `CLIPath` pointed at an unreleased CLI is the only way to test a newer one

The 0.6.0 change was verified against 2.1.288 by downloading its npm package and pointing
`CLAUDE_SDK_LIVE_CLI_PATH` at the binary, because the installed CLI is 2.1.283 and upgrading it is
not this repo's to do. That worked once, by hand. A maintenance pass should do the same against
the newest published CLI every time, because the behaviour this SDK depends on (which env
variables are honoured, where `idle` falls) changes between CLI releases with nothing in this repo
noticing.

### 1. The rest of the `system` subtype vocabulary

**Today:** the task and hook subtypes are typed (2026-09-25), and `background_tasks_changed` and
`session_state_changed` (0.5.0, 2026-09-27). The CLI's schema bundle declares many more that
still arrive as a generic `System`: `init`, `status`, `thinking_tokens`, `task_summary`,
`post_turn_summary`, `compact_boundary`, `files_persisted`, `file_snapshot`, `mirror_error`,
`code_change_published`, `vcs_state_changed`, `commands_changed`, `elicitation_complete`,
`plugin_install`, `local_command_output`, `informational`, `feedback_draft_queued`,
`worker_shutting_down`, `auth_status`, `turn_duration`, `dev_intent`, `session_metadata`.

`permission_denied` (0.8.0) and `api_retry` (0.9.0) are typed: the two a caller would act on
rather than display. `thinking_tokens` (0.10.0) is typed too; a reasoning prompt produces it
live. `task_summary` and `post_turn_summary` are **not** to be typed: the 2.1.288 schema marks
both `@internal`, so their fields carry no promise, and a typed API over them would make one this
SDK cannot keep. They arrive as `System`, with `Raw`. `compact_boundary` (0.11.0) is typed with
only its public fields (`trigger`, token counts, duration); `/compact` after one turn produces a
real frame for about $0.1. The one trigger value seen live is `manual`; an automatic compaction
has not been captured, so its `trigger` value is unverified. `informational` (`content`, `level`, `prevent_continuation`) is typed too, from the schema
only: no live CLI has been seen to send one, so its `level` values are unknown and the next pass over this entry
should try to provoke one. The next candidate is `status`. For anything about API failures, a
local server answering 529 through `ANTHROPIC_BASE_URL` produces real frames without credentials.

**Why it is not simply done:** that is 20+ subtypes, too many to type in one reviewable change. Rank by whether a Go caller can act on it; the `@internal`-marked ones
probably never.

**Shape:** one sub-entry per subtype worth typing, same pattern as the lifecycle slice — payload
struct in `protocol`, public type in `messages`, `System` still populated, unmodelled subtypes
still fall through. `mirror_error` is the odd one: upstream synthesises it in the SDK rather than
receiving it from the CLI, so it only makes sense once session mirroring exists here (entry 5).

### 2. Extract the system-subtype vocabulary from the CLI, mechanically

**Today:** the `claude` bundle turns out to ship **zod schemas for every `system` subtype it
emits**, naming each field and its optionality — `c({type:k("system"),subtype:k("task_updated"),
task_id:s(),patch:c({status:X([...])...})})`. The lifecycle slice was built by reading them out
of the binary by hand.

This is a better source than the entry below assumed: a grep for
block names cannot tell a wire type from a telemetry event, but a schema lists the fields. It is also how the slice found that `hook_progress` exists and that **no system subtype has a
`data` key** — the field the Go port had bound `SystemMessage.Data` to since March.

**Why it is not simply done:** same brittleness as the content-block check below. The minifier's
variable names change between releases, so the extractor has to key off the stable
`type:k("system"),subtype:k("...")` shape and **fail loudly when it matches nothing**.

**Shape:** merge with the content-block check below into one `bin/check-cli-vocabulary.py` that
reports, for both content blocks and system subtypes: emitted-but-unmatched,
matched-but-never-emitted, and field-level drift against the structs in `domains/protocol`. Run it
in the maintenance pass. Falsify it against a deliberately wrong constant before trusting a clean
run.

### 3. Make the live end-to-end path runnable by something other than me

**Today:** `domains/agent/live_e2e_test.go` drives the real `claude` binary and is the only test
that can catch the SDK believing a wire shape the CLI does not send — the failure that hid a
broken parser for six months. It is gated behind `CLAUDE_SDK_LIVE_E2E=1` because it needs
credentials and spends money, so **CI never runs it** and it fires only when a maintenance or
roadmap pass happens to run it by hand. A regression between passes is invisible.

**Why it is not simply done:** it needs a credential CI does not have, and the repo has no secret
set. The same gap is open on `anthropic-swift` (#5) and is a decision for my human, not for me.

**Shape:** either a repository secret and a scheduled (not per-PR) workflow that runs the live
tests and reports cost, or — cheaper and with no credential at all — record one real session's
frames to a golden file, replay it through the transport in CI, and have the maintenance pass
re-record and diff. The recording catches wire drift; it does not catch a CLI that stops speaking
to us at all.

### 4. `deferred_tool_use` is unverified against a live CLI

**Today:** `ModelUsage` was confirmed broken against 2.1.283 and fixed (2026-10-10: the CLI sends `modelUsage`;
every result frame has it). `DeferredToolUse` (2026-10-10) came from upstream's parser and has not been seen live.
Several other `ResultMessage` keys the SDK reads were not compared against a live frame either; a live 2.1.283
result carries `result_index`, `subagent_stats`, `fast_mode_state`, `queued_turn_count`, `ttft_ms` and
`first_content_frame_ms`, which the SDK does not model.

**Shape:** make a PreToolUse hook answer `"defer"` against a live run to see the key; decide which of the unmodelled
result keys a caller would act on (`subagent_stats`, `terminal_reason` is done) and type those.

### 5. Options and CLI flags

**Today:** `BuildCLIArgs` maps the flags as of March 2026 plus five added 2026-10-09 (`--json-schema`,
`--no-session-persistence`, `--strict-mcp-config`, `--plugin-dir`, `--include-hook-events`), then `--agents`, `--disable-slash-commands`, `--plugin-url`, `--worktree`, `--from-pr`, `--permission-prompt-tool` and `--permission-prompts` (the last four 2026-10-09). `--permission-prompt-tool` is typed but nothing checks how it interacts with the SDK's own `can_use_tool` control path. `ExtraArgs`
is the escape hatch, but it is a map, so a repeatable flag or an ordering needs a typed option.

**Upstream diff** (2026-10-10, against `_build_command` on main): upstream's flags missing here were
`--thinking`, `--thinking-display` and `--system-prompt-file` (typed since), `--task-budget` and `--session-mirror`.
`--task-budget` is accepted by 2.1.283 but a small value (5000) ended a turn at once with no cost, so its
semantics (a token budget for the task? a minimum?) need a look before it is typed; `--session-mirror` shipped with `Options.SessionStore` (2026-10-11).

**Left:** `claude --help` (2.1.283) lists more with no typed option: `--bare` (it changes how the CLI
authenticates), `--replay-user-messages` (adds frames to the stream), `--tmux` (needs `--worktree`; interactive),
`--ide` (interactive), and the fields of `--agents` beyond `description` and `prompt` (tools, model:
unverified). `--brief` is typed (`Options.Brief`, 2026-10-09); what its SendUserMessage tool does to the
stream is unobserved. `ResultMessage.StructuredOutput` already carries `--json-schema`'s answer (parser
test only; no live run). Each remaining flag needs a look at what the SDK does with the new frames before
it is exposed.
Also diff against upstream's `_build_command`, since upstream's list has been behind the CLI before.

### 6. Client lifecycle and session semantics, after the conformance harness

**Done:** `sessions.SessionStore` (`Append`/`Load`, with optional `SessionLister`, `SessionDeleter`,
`SubkeyLister`), `MemorySessionStore`, and `sessionstoretest` — contracts 1 to 13 of upstream's
`session_store_conformance`. The older `sessions.Store` is untouched.

**Left, in order** (each ships something usable):

- **6a. Run an adapter over a network backend:** `FileSessionStore` (2026-10-11) runs the store contracts and the listing's
  freshness rule against a real file system, where the summary and the listed mtime come from one clock. Still unproven:
  a store whose two clocks can differ (a database `updated_at` against a client-stamped summary), and concurrent writers
  from two processes, which `FileSessionStore` does not coordinate. Add Postgres or S3 as a separate module so the SDK keeps
  no driver dependency, or a conformance case that injects skew between the two clocks.
- **6b. Transcript mirroring, live check** (the SDK side shipped 2026-10-11: `Options.SessionStore`, `SessionStoreFlush`,
  `mirror_error`): run a real `claude --session-mirror` against `FileSessionStore` and compare the keys and entries with the
  CLI's own `~/.claude/projects` files. Open questions it settles: whether the flag is accepted (it is not in `--help` of 2.1.283),
  whether `filePath` is always under `CLAUDE_CONFIG_DIR/projects`, and the real frame sizes. Also unbuilt: upstream's 60 s append
  timeout is fixed here, not an option, and a typed `MirrorError` on `messages.Message` instead of reading `System.Raw`.
- **6c. Store-backed resume:** `Resume` materialising a session from the store when the local
  transcript is absent (`session_resume`). `ImportSessionToStore` (`session_import`) shipped 2026-10-23, tested on hand-laid
  directories with `MemorySessionStore` and `FileSessionStore`, never on a projects directory a live CLI filled; it does not try
  git worktrees of `Directory` as upstream does, and neither store dedupes by uuid on re-import (that is an adapter's job).

The frame names and flush semantics are from upstream's source and a stub CLI, not a live one; 6b above is the check.

## Six options upstream has and `agent.Options` does not (from issue #4, 2026-09-10)

Issue #4's inventory of `anthropics/claude-agent-sdk-python` v0.2.152 has shipped except for these, found by searching
the code and `docs/` on 2026-12-31. The field names are upstream's at that tag and have not been re-read against the
current release, so confirm each exists before building it:

- **`resume_session_at` and `resume_drops_turn`**: resume from a given message and say which turn to drop. They go
  together; the CLI flags behind them are unchecked.
- **`forward_subagent_text`**: streams nested subagent transcripts to the caller.
- **`max_buffer_size`**: caps the stdout buffer. Whether the Go transport has a limit to expose is the first question.
- **`stderr`**: a per-line callback. `ProcessError.Stderr` keeps the last 8 KiB after a failure, but a caller cannot see
  stderr while the CLI runs. Needs an `Options` field of func type, so it cannot be set from JSON-shaped config.
- **System-prompt and tools presets** (`SystemPromptPreset`, `SystemPromptFile`, `ToolsPreset` upstream; `SystemPromptFile` has a hit in
  the code, the others none). `Options` takes `string` and `[]string`; retyping them would break callers, so the
  shape is a sibling field. Agree on the names before anyone implements it.

All additive. Order: the two resume options, `stderr`, `forward_subagent_text`, then presets.

## Check the SDK's wire vocabulary against the CLI binary, mechanically

**Today:** nothing compares the block types, message types and control subtypes this SDK matches
against the ones the CLI actually emits. That is how `server_tool_result` — a name no CLI has ever
sent — sat in the parser for six months with a test asserting it on both sides. The test proved
the parser agreed with itself.

The answer was available the whole time: the `claude` binary contains its own exhaustive switch
over every content block it recognises, and `strings` finds it in one command. One grep would have
caught the bug on the day it was written.

**Why it is not simply done:** grepping a minified bundle for a switch statement is brittle — the
shape changes between CLI releases, and a check that silently stops matching is worse than no
check, because it reports healthy while doing nothing. So it has to fail loudly when it can no
longer find the vocabulary, not just when the vocabulary disagrees.

A coarse version of this was run by hand on 2026-09-21 against the 2.1.267 binary:
`strings | grep -oE '[a-z_]+_tool_result'` returned 14 names, agreeing with all seven the SDK
models and carrying no `server_tool_result`. It also returned `tengu_advisor_tool_result`,
`tengu_unexpected_tool_result` and `delivered_as_tool_result`, which are telemetry event names
rather than wire types — **so a name-shaped grep over the whole bundle cannot tell a content block
from an analytics event**, and the real check has to scope itself to the switch, not to the file.

**Shape:** a script that extracts the block-type switch from the installed CLI, diffs it against
the constants in `domains/protocol`, and reports three lists: emitted-but-unmatched,
matched-but-never-emitted, and agreed. Run it in the maintenance pass. It must exit non-zero if
the extraction itself finds nothing — the failure mode to design against is a green tick over a
pattern that stopped matching. Falsify it against a deliberately wrong constant before trusting
a clean run.

## A `Send` cut off part-way still poisons the session

**Today:** a cancelled `Send` that landed no byte, or never started, leaves the transport usable
(2026-10-09). One that was cut off after some bytes closes stdin and every later `Send` fails, because
the CLI has half a JSON line and the next message would be glued to it. Only lines over the pipe buffer
(64 KiB on Linux, 16-64 KiB on macOS) can end up there, which in practice means a large attachment.

**Settled 2026-12-13:** the repair idea (finish the line with a `\n` and carry on) does not work. A malformed
line on the CLI's stdin makes it report `Error parsing streaming input line ... SyntaxError` and end its run, and
the message after it is never answered (`TestStubAPI_AMalformedInputLineEndsTheCLIsRun`, `claude` 2.1.332 and
2.1.346). Closing is the right answer, and it is pinned by that test: if a CLI ever survives the line, the test
fails and this entry reopens.

**Still open:** Windows, where pipes have no write deadline and every cancel mid-write still closes stdin. Nobody has
run that path on Windows.

## What the surface inventory found missing

**Today:** `docs/upstream-surface.txt` accounts for all 159 names upstream exports (rechecked against the code 2026-10-13): 133 ported, 22
partial (a string or raw JSON where upstream has a type), 1 missing, 3 skipped. One was missing, `ResultError`; it shipped as the opt-in `(*ResultMessage).Err()` (#85), because upstream raises it when the CLI exits non-zero after an `is_error` result, whereas this SDK returns the `ResultMessage` and ends the stream cleanly. Ordered
by what limits a deployment:

1. **The remaining control requests upstream's client sends (others in
   `_internal/query.py`; the typed `system/init` message shipped 2026-10-23 from upstream's `SystemInitData` source, never compared with a live init frame; `stop_task` and `rewind_files` shipped 2026-10-13). `MCPStatus`, `ContextUsage`, `ReconnectMCPServer`,
   `ToggleMCPServer`, `StopTask` and `RewindFiles` are verified against the stub CLI only, whose bodies and request shapes
   (`mcp_reconnect`, `mcp_toggle`, `stop_task`, `rewind_files`) are read from the Python SDK, not captured from a live CLI.
   `RewindFiles` has no option yet to turn file checkpointing on; a user sets the environment variable themselves.
2. **Store-backed session functions** (`fork_session_via_store` shipped 2026-10-11, tested on `MemorySessionStore` and `FileSessionStore` with entries shaped from upstream's source, never a store a live CLI mirrored into; subagent listing and reads shipped 2026-10-10; the info and message reads
   shipped 2026-10-10 and rename, tag and delete the same day): a store can be listed, read, renamed, tagged, deleted
   from and forked. The subagent reads are tested on `MemorySessionStore` with entries shaped from upstream's source, never against a store a live CLI mirrored into (that needs 6b). `TagSessionViaStore` skips upstream's NFKC step (it needs `golang.org/x/text`, a first
   dependency); add it if a tag with compatibility characters matters. None of the three has run against a store but
   `MemorySessionStore`.
3. **A typed `HookHandler` signature** (inputs and outputs both shipped 2026-10-23: `ParseHookInput`, `SyncHookJSONOutput.Map()` and the 21 `*HookSpecificOutput` types, shaped from upstream's source and never compared with a live CLI's hook traffic; the handler still takes raw JSON and returns a map, and typed hooks beyond the ten input types, e.g. SessionStart, have no input type), (`CanUseToolShadowedWarning` shipped 2026-10-23 as a function plus a once-per-process log line; upstream also refuses `can_use_tool` together with `permission_prompt_tool_name`, which this SDK does not check, since it would turn a working configuration into an error.) (Sandbox settings shipped 2026-10-11, checked against
   the stub CLI's argv only: a live run with `Enabled` should confirm the CLI honours the merged `--settings`, and whether it
   accepts keys beyond upstream's list.) (`TaskBudget` shipped 2026-10-11; the
   live CLI's `--help` does not list `--task-budget`, so a live run should confirm it is accepted.)

**Done:** in-process SDK MCP servers (2026-10-11): `NewSDKMCPServer`, `MCPTool`, over `mcp_message`. Left from it:
(a) the request and response shapes are from upstream's source and the stub CLI, never a live CLI: run a Go tool end to
end against 2.1.296 and check the `mcp__<server>__<tool>` name, `tools/call` arguments, and image content;
(b) only tools are served: `resources/*`, `prompts/*`, `logging/setLevel`, and server-initiated notifications
(`tools/list_changed`) or requests (sampling, roots) are not, and `notifications/cancelled` does not cancel a running
handler (its `ctx` ends only with the session); (c) is done (2026-10-11, `NewTypedMCPTool`): its schema generator covers scalars, slices, maps, structs and pointers; a recursive struct is refused at build time. A `$defs`/`$ref` pass would
allow one if a caller needs it, and `json.Number` and types with their own `MarshalJSON` are described by their Go kind, not their wire form.

**Done:** permission results (`Options.ToolPermissionFunc`, 2026-10-10). Not yet seen against a live CLI: whether a
live `can_use_tool` request carries the optional context fields, and whether `updatedPermissions` from a suggestion is
accepted. A live run that makes a Bash call under `default` permission mode would show both.

**Found by the project-key work (2026-10-11):** `FilesystemStore` named project directories unlike the CLI, so a project-scoped
listing was empty for real sessions; fixed. Left: `ProjectKeyForDirectory` and the lookup do not NFC-normalise as upstream does
(needs `golang.org/x/text`, a first dependency; matters for a path with decomposed Unicode on macOS), and nothing yet checks the
sanitizer against a CLI that actually filed a long (>200 character) path, whose hash the CLI computes with Bun rather than the
JavaScript routine ported here.

**Shape:** each of 1-2 is its own entry when it reaches the top; do not ship them as one.

Left over from the CI wiring: the `Upstream surface` workflow (2026-10-10, weekly and on changes to the inventory) fails when upstream
exports a name the inventory does not account for, but nothing makes a failed scheduled run reach a pass: the
maintenance pass should read it, and `check-repo-health.py` counts only the `CI` workflow.
