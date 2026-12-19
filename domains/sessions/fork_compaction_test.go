package sessions

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	kcUser     = "bbbbbbbb-0000-4000-8000-000000000001"
	kcKept     = "bbbbbbbb-0000-4000-8000-000000000002"
	kcBoundary = "bbbbbbbb-0000-4000-8000-000000000003"
	kcSummary  = "bbbbbbbb-0000-4000-8000-000000000004"
	kcAfter    = "bbbbbbbb-0000-4000-8000-000000000005"
)

// compactMetadata as the CLI writes it on a compact_boundary entry: two lists of the messages it
// kept, each anchored on the summary that follows the boundary.
func keptMetadata(kept, anchor string) map[string]any {
	return map[string]any{
		"trigger": "manual",
		"preservedMessages": map[string]any{
			"anchorUuid": anchor, "uuids": []any{kept}, "allUuids": []any{kept},
		},
		"preservedSegment": map[string]any{
			"headUuid": kept, "anchorUuid": anchor, "tailUuid": kept,
		},
	}
}

// Upstream's #1663 (claude-agent-sdk-python). A fork copies every message under a new UUID, so a
// compaction's lists of kept messages must name the new ones, or the CLI cannot find them when it
// resumes the fork and puts nothing after the summary. A fork that stops at or before the summary
// has no place for them and keeps the lists as they were; the CLI skips a list it cannot find.
func TestForkRemapsTheMessagesACompactionKept(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name     string
		upTo     string
		remapped bool
	}{
		{"the whole session", "", true},
		{"a message after the summary", kcAfter, true},
		{"the summary itself", kcSummary, false},
		{"the boundary", kcBoundary, false},
	} {
		for storeName, st := range forkStores(t) {
			t.Run(tc.name+" in the "+storeName+" store", func(t *testing.T) {
				require.NoError(t, st.Append(ctx, SessionKey{ProjectKey: "p", SessionID: mutID}, []SessionStoreEntry{
					{"type": "user", "uuid": kcUser, "sessionId": mutID, "timestamp": "2026-12-01T00:00:00.000Z",
						"message": map[string]any{"role": "user", "content": "hello"}},
					{"type": "assistant", "uuid": kcKept, "parentUuid": kcUser, "sessionId": mutID, "timestamp": "2026-12-01T00:00:01.000Z",
						"message": map[string]any{"role": "assistant", "content": "hi"}},
					{"type": "system", "subtype": "compact_boundary", "uuid": kcBoundary, "parentUuid": nil, "sessionId": mutID,
						"timestamp": "2026-12-01T00:00:02.000Z", "compactMetadata": keptMetadata(kcKept, kcSummary)},
					{"type": "user", "uuid": kcSummary, "parentUuid": kcBoundary, "sessionId": mutID, "timestamp": "2026-12-01T00:00:03.000Z"},
					{"type": "user", "uuid": kcAfter, "parentUuid": kcSummary, "sessionId": mutID, "timestamp": "2026-12-01T00:00:04.000Z"},
				}))

				id, err := ForkSessionViaStore(ctx, st, "p", mutID, ForkOptions{UpToMessageID: tc.upTo})
				require.NoError(t, err)
				forked, err := st.Load(ctx, SessionKey{ProjectKey: "p", SessionID: id})
				require.NoError(t, err)

				boundary := forked[2]
				require.Equal(t, "compact_boundary", boundary["subtype"])
				if tc.remapped {
					keptNow, summaryNow := forked[1]["uuid"].(string), forked[3]["uuid"].(string)
					assert.Equal(t, keptMetadata(keptNow, summaryNow), boundary["compactMetadata"])
				} else {
					assert.Equal(t, keptMetadata(kcKept, kcSummary), boundary["compactMetadata"])
				}
				// The source session's metadata is not touched by the fork.
				src, err := st.Load(ctx, SessionKey{ProjectKey: "p", SessionID: mutID})
				require.NoError(t, err)
				assert.Equal(t, keptMetadata(kcKept, kcSummary), src[2]["compactMetadata"])
			})
		}
	}
}

// Upstream's #1633: Python's splitlines() also splits at U+2028, U+2029 and U+0085, which the CLI
// can write unescaped inside a message, and a fork lost the messages cut in two. This package reads
// transcripts by "\n" only, so it was never affected; the test keeps it that way.
func TestAMessageHoldingALineSeparatorSurvivesImportAndFork(t *testing.T) {
	ctx := context.Background()
	projects := t.TempDir()
	project := filepath.Join(projects, "-work-app")
	require.NoError(t, os.MkdirAll(project, 0o755))
	text := "one two three\u0085four"
	lines := []string{
		// Built by hand: %q would escape the separators, and the point is a raw one.
		fmt.Sprintf(`{"type":"user","uuid":%q,"sessionId":%q,"timestamp":"2026-12-01T00:00:00.000Z","message":{"role":"user","content":"`, kcUser, mutID) + text + `"}}`,
		fmt.Sprintf(`{"type":"assistant","uuid":%q,"parentUuid":%q,"sessionId":%q,"timestamp":"2026-12-01T00:00:01.000Z","message":{"role":"assistant","content":"ok"}}`, kcKept, kcUser, mutID),
	}
	// A raw separator in the file, as the CLI writes it, not the   escape.
	body := strings.Join(lines, "\n") + "\n"
	require.Contains(t, body, " ")
	require.NoError(t, os.WriteFile(filepath.Join(project, mutID+".jsonl"), []byte(body), 0o644))

	st := NewMemorySessionStore()
	require.NoError(t, ImportSessionToStore(ctx, mutID, st, ImportOptions{ProjectsDir: projects}))
	id, err := ForkSessionViaStore(ctx, st, "-work-app", mutID, ForkOptions{})
	require.NoError(t, err)
	forked, err := st.Load(ctx, SessionKey{ProjectKey: "-work-app", SessionID: id})
	require.NoError(t, err)
	require.Len(t, forked, 3, "both messages and the fork's title")
	msg := forked[0]["message"].(map[string]any)
	assert.Equal(t, text, msg["content"])
}
