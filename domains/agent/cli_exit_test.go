//go:build !windows

package agent_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/taumatix/claude-agent-sdk-go/domains/agent"
	sdkerrors "github.com/taumatix/claude-agent-sdk-go/domains/errors"
)

// scriptCLI is a real process standing in for claude: it answers initialize,
// reads the prompt, and then runs after.
func scriptCLI(t *testing.T, after string) string {
	t.Helper()
	script := `#!/bin/sh
[ "$1" = "-v" ] && { echo "2.1.0"; exit 0; }
read -r init
id=$(printf '%s' "$init" | sed -n 's/.*"request_id":"\([^"]*\)".*/\1/p')
printf '{"type":"control_response","response":{"subtype":"success","request_id":"%s","response":{}}}\n' "$id"
read -r prompt
` + after + "\n"
	path := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func runScript(t *testing.T, cli string) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, err := range agent.Query(ctx, "hello", agent.Options{CLIPath: cli}) {
		if err != nil {
			return err
		}
	}
	return nil
}

func TestQueryReportsACLIThatDiesMidTurn(t *testing.T) {
	err := runScript(t, scriptCLI(t, `echo "out of memory" >&2; exit 3`))

	var exit *sdkerrors.ProcessError
	if !errors.As(err, &exit) {
		t.Fatalf("err = %v, want a *ProcessError", err)
	}
	if exit.ExitCode != 3 || !strings.Contains(exit.Stderr, "out of memory") {
		t.Fatalf("ExitCode = %d, Stderr = %q", exit.ExitCode, exit.Stderr)
	}
}

func TestQueryReportsWhyACLIDiedAtStartUp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude")
	script := "#!/bin/sh\n[ \"$1\" = \"-v\" ] && { echo 2.1.0; exit 0; }\nread -r init\necho \"error: unknown option '--nope'\" >&2\nexit 1\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	err := runScript(t, path)

	if err == nil || !strings.Contains(err.Error(), "unknown option '--nope'") {
		t.Fatalf("err = %v, want the CLI's own message", err)
	}
}

// v1 promises that a failed result is delivered and the stream ends cleanly,
// although the CLI then exits non-zero.
func TestQueryStaysCleanWhenAFailedResultIsFollowedByANonZeroExit(t *testing.T) {
	result := `echo '{"type":"result","subtype":"error_max_turns","is_error":true,"session_id":"s","num_turns":1,"duration_ms":1,"duration_api_ms":1}'; exit 1`

	if err := runScript(t, scriptCLI(t, result)); err != nil {
		t.Fatalf("err = %v, want none", err)
	}
}

func TestQueryStaysCleanWhenTheCLIExitsZero(t *testing.T) {
	if err := runScript(t, scriptCLI(t, "exit 0")); err != nil {
		t.Fatalf("err = %v, want none", err)
	}
}
