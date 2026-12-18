package agent_test

import (
	"context"
	"testing"
	"time"

	"github.com/taumatix/claude-agent-sdk-go/domains/agent"
)

// A real `claude` against the local stand-in for the Messages API (see hook_failure_e2e_test.go):
// ChangePermissionMode returns the mode the CLI says is in effect.
//
//	CLAUDE_SDK_STUB_API_CLI=$(which claude) go test ./domains/agent/ -run TestStubAPI_ChangePermissionMode -v

func TestStubAPI_ChangePermissionModeReportsTheModeInEffect(t *testing.T) {
	cli := stubCLI(t)
	dir := t.TempDir()
	api := stubMessagesAPI(t, "true")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	client := agent.NewClient(stubOptions(t, cli, api.URL, dir, nil))
	if err := client.Connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer func() { _ = client.Disconnect() }()

	for _, want := range []agent.PermissionMode{agent.PermissionModePlan, agent.PermissionModeAcceptEdits, "dontAsk", "auto", agent.PermissionModeDefault} {
		got, err := client.ChangePermissionMode(ctx, want)
		if err != nil {
			t.Fatalf("ChangePermissionMode(%s): %v", want, err)
		}
		if got != want {
			t.Errorf("ChangePermissionMode(%s) reports %q in effect", want, got)
		}
	}
}

func TestStubAPI_ChangePermissionModeRefusedByTheCLIIsAnError(t *testing.T) {
	cli := stubCLI(t)
	api := stubMessagesAPI(t, "true")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	client := agent.NewClient(stubOptions(t, cli, api.URL, t.TempDir(), nil))
	if err := client.Connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer func() { _ = client.Disconnect() }()

	// The session was not started with the option to skip permission checks.
	if got, err := client.ChangePermissionMode(ctx, agent.PermissionModeBypass); err == nil {
		t.Errorf("bypassPermissions was accepted: %q in effect", got)
	}
}
