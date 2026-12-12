package agent_test

import (
	"bufio"
	"context"
	"io"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// A malformed line on the CLI's stdin ends its run: the message after it is never answered. This is why a
// Send cut off part-way closes stdin instead of finishing the line and carrying on. Seen on 2.1.332 and 2.1.346.
func TestStubAPI_AMalformedInputLineEndsTheCLIsRun(t *testing.T) {
	cli := stubCLI(t)
	dir := t.TempDir()
	api := stubMessagesAPI(t, "echo hi")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	opts := stubOptions(t, cli, api.URL, dir, nil)

	cmd := exec.CommandContext(ctx, cli, "-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--model", "claude-sonnet-5-5", "--max-turns", "2", "--allowedTools", "Bash")
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "ANTHROPIC_BASE_URL="+opts.Env["ANTHROPIC_BASE_URL"], "ANTHROPIC_API_KEY=stub-key", "CLAUDE_CONFIG_DIR="+opts.Env["CLAUDE_CONFIG_DIR"])
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// Half a message, closed off by a newline, then a whole one.
	_, _ = io.WriteString(stdin, `{"type":"user","message":{"role":"user","content":"par`+"\n")
	_, _ = io.WriteString(stdin, `{"type":"user","message":{"role":"user","content":"hello"}}`+"\n")
	results := 0
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for sc.Scan() {
			line := sc.Text()
			if strings.Contains(line, `"type":"result"`) {
				results++
				_ = stdin.Close()
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(45 * time.Second):
		t.Log("no end of output after 45s")
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if results != 0 {
		t.Fatalf("the CLI answered %d messages after a malformed line: a cut-off Send could be repaired, see ROADMAP", results)
	}
	if !strings.Contains(stderr.String(), "Error parsing streaming input line") {
		t.Fatalf("stderr = %q, want the CLI's parse error", stderr.String())
	}
}
