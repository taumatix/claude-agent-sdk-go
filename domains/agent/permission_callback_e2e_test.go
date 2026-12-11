package agent_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/taumatix/claude-agent-sdk-go/domains/agent"
)

// bashAskedWith runs one query in which the model asks Bash to create a file
// that nothing has approved, and reports whether the file was created.
func bashAskedWith(t *testing.T, configure func(*agent.Options)) bool {
	t.Helper()
	cli := stubCLI(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "created")
	api := stubMessagesAPI(t, "touch "+target)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	opts := stubOptions(t, cli, api.URL, dir, nil)
	opts.AllowedTools = nil
	configure(&opts)
	for _, err := range agent.Query(ctx, "create the file", opts) {
		if err != nil {
			t.Fatalf("query: %v", err)
		}
	}
	_, err := os.Stat(target)
	return err == nil
}

// A callback alone is enough: no PermissionPromptTool has to be set.
func TestStubAPI_ToolPermissionFuncIsAskedAndCanAllow(t *testing.T) {
	var asked string
	ran := bashAskedWith(t, func(o *agent.Options) {
		o.ToolPermissionFunc = func(_ context.Context, req agent.ToolPermissionRequest) agent.PermissionResult {
			asked = req.ToolName
			return agent.PermissionResult{Allow: true}
		}
	})
	if asked != "Bash" || !ran {
		t.Fatalf("asked = %q, ran = %v; want the callback to be asked about Bash and its allow honoured", asked, ran)
	}
}

func TestStubAPI_ToolPermissionHandlerIsAskedAndCanDeny(t *testing.T) {
	var asked string
	ran := bashAskedWith(t, func(o *agent.Options) {
		o.ToolPermissionHandler = func(_ context.Context, tool string, _ json.RawMessage, _ string) (bool, string) {
			asked = tool
			return false, "not here"
		}
	})
	if asked != "Bash" || ran {
		t.Fatalf("asked = %q, ran = %v; want the handler to be asked about Bash and its deny honoured", asked, ran)
	}
}
