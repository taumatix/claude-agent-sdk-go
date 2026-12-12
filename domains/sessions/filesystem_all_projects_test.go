package sessions

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The CLI writes ~/.claude/projects/<project>/<session>.jsonl. The Store functions ask for every
// session with an empty project path and got the top of the base directory only, which holds no
// sessions, so nothing the CLI saved was found.
func cliLayout(t *testing.T) *FilesystemStore {
	t.Helper()
	base := t.TempDir()
	line := []byte(`{"type":"user","uuid":"u1","session_id":"x","message":{"role":"user","content":"hi"}}` + "\n")
	for dir, id := range map[string]string{"-work-a": "s-a", "-work-b": "s-b"} {
		require.NoError(t, os.MkdirAll(filepath.Join(base, dir), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(base, dir, id+".jsonl"), line, 0o644))
	}
	require.NoError(t, os.WriteFile(filepath.Join(base, "s-top.jsonl"), line, 0o644))
	store, err := NewFilesystemStore(base)
	require.NoError(t, err)
	return store
}

func TestListingWithNoProjectPathCoversEveryProject(t *testing.T) {
	infos, err := cliLayout(t).ListSessions("")
	require.NoError(t, err)

	var ids []string
	for _, info := range infos {
		ids = append(ids, info.SessionID)
	}
	assert.ElementsMatch(t, []string{"s-a", "s-b", "s-top"}, ids)
}

func TestGetRenameAndTagFindASessionTheCLIWrote(t *testing.T) {
	store := cliLayout(t)

	info, msgs, err := GetSession(store, "s-a")
	require.NoError(t, err)
	assert.Equal(t, "s-a", info.SessionID)
	assert.Len(t, msgs, 1)

	require.NoError(t, RenameSession(store, "s-b", "a new title"))
	require.NoError(t, TagSession(store, "s-b", "keep"))

	again, _, err := GetSession(store, "s-b")
	require.NoError(t, err)
	assert.Equal(t, "a new title", again.CustomTitle)
	assert.Equal(t, "keep", again.Tag)
	assert.FileExists(t, filepath.Join(filepath.Dir(store.baseDir), filepath.Base(store.baseDir), "-work-b", "s-b.meta.json"))
}
