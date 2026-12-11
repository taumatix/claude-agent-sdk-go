package agent_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/taumatix/claude-agent-sdk-go/domains/agent"
)

// Cancelling while the loop body is busy leaves both the context and the closed
// message channel ready; either way the caller must be told it was cancelled.
func TestQueryReportsACancelThatArrivesWhileTheLoopBodyIsBusy(t *testing.T) {
	const runs = 40
	silent := 0
	for range runs {
		ctx, cancel := context.WithCancel(context.Background())
		var got error
		for _, err := range agent.Query(ctx, "hello", agent.Options{
			Transport: autoInitTransport([][]byte{makeAssistantMsg("hi")}),
		}) {
			if err != nil {
				got = err
				break
			}
			cancel()
			time.Sleep(2 * time.Millisecond) // the read loop closes the channel meanwhile
		}
		cancel()
		if !errors.Is(got, context.Canceled) {
			silent++
		}
	}
	if silent > 0 {
		t.Fatalf("%d of %d cancelled queries ended without context.Canceled", silent, runs)
	}
}
