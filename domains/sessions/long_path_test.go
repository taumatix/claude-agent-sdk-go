package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writeSessionFrom writes a session the way the CLI does: its entries record the directory it ran in.
func writeSessionFrom(t *testing.T, dir, id, cwd string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o755))
	line := `{"type":"user","cwd":"` + cwd + `","message":{"role":"user","content":"hello"},"sessionId":"` + id + `"}` + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, id+".jsonl"), []byte(line), 0o644))
}

// Two paths over 200 characters can share the first 200 of their sanitized names. When the CLI's hash
// differs from ours, a project's directory is found by that prefix, and the directory has to be the
// project's own: taking the first one listed put another project's sessions under it (and let
// RenameSession and TagSession change them). The CLI's own hash was never the issue; the check is
// what the directory's sessions say they ran in (claude-agent-sdk-python #1503).
func TestALongPathIsNotGivenAnotherProjectsDirectory(t *testing.T) {
	base := t.TempDir()
	store, _ := NewFilesystemStore(base)
	prefix := "/a/" + strings.Repeat("b", 250)
	mine, theirs := prefix+"/mine", prefix+"/theirs"
	require.Equal(t, sanitizePath(mine)[:maxSanitizedLength], sanitizePath(theirs)[:maxSanitizedLength])

	// Listed first, so a scan that takes the first match takes this one.
	writeSessionFrom(t, filepath.Join(base, sanitizePath(theirs)[:maxSanitizedLength]+"-aaaa"),
		"55555555-5555-4555-8555-555555555555", theirs)
	writeSessionFrom(t, filepath.Join(base, sanitizePath(mine)[:maxSanitizedLength]+"-zzzz"),
		"66666666-6666-4666-8666-666666666666", mine)

	got, err := store.ListSessions(mine)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "66666666-6666-4666-8666-666666666666", got[0].SessionID)

	got, err = store.ListSessions(theirs)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "55555555-5555-4555-8555-555555555555", got[0].SessionID)
}

// A directory none of whose sessions record the path is not a match, so the project has no sessions.
func TestALongPathWithNoRecordedMatchHasNoSessions(t *testing.T) {
	base := t.TempDir()
	store, _ := NewFilesystemStore(base)
	long := "/a/" + strings.Repeat("b", 250) + "/mine"
	other := "/a/" + strings.Repeat("b", 250) + "/other"
	writeSessionFrom(t, filepath.Join(base, sanitizePath(long)[:maxSanitizedLength]+"-aaaa"),
		"77777777-7777-4777-8777-777777777777", other)

	got, err := store.ListSessions(long)
	require.NoError(t, err)
	assert.Empty(t, got)
}

// A session that moved with the CLI's /cd keeps the original directory on its earlier entries and a
// "relocated" entry for where it went; the last of those is the project.
func TestALongPathIsFoundByTheLastRelocatedPath(t *testing.T) {
	base := t.TempDir()
	store, _ := NewFilesystemStore(base)
	long := "/a/" + strings.Repeat("b", 250) + "/now"
	dir := filepath.Join(base, sanitizePath(long)[:maxSanitizedLength]+"-aaaa")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	lines := `{"type":"user","cwd":"/elsewhere","message":{"role":"user","content":"hi"},"sessionId":"88888888-8888-4888-8888-888888888888"}` + "\n" +
		`{"type":"relocated","relocatedCwd":"` + long + `"}` + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "88888888-8888-4888-8888-888888888888.jsonl"), []byte(lines), 0o644))

	got, err := store.ListSessions(long)
	require.NoError(t, err)
	assert.Len(t, got, 1)
}
