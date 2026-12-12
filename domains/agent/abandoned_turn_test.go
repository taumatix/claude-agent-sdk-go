package agent_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/taumatix/claude-agent-sdk-go/domains/agent"
)

func texts(t *testing.T, c *agent.Client, prompt string, stopAfter int) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var got []string
	for msg, err := range c.Query(ctx, prompt) {
		require.NoError(t, err)
		if msg.Assistant != nil {
			for _, block := range msg.Assistant.Content {
				if block.Text != nil {
					got = append(got, block.Text.Text)
				}
			}
		}
		if stopAfter > 0 && len(got) >= stopAfter {
			break
		}
	}
	return got
}

// A Query that was left early, by break, leaves the rest of its turn on the wire. The next Query
// used to return that, up to the old turn's Result, and every later one stayed a turn behind.
func TestAQueryLeftEarlyDoesNotLeakIntoTheNext(t *testing.T) {
	ft := autoInitTransport([][]byte{
		makeAssistantMsg("one-a"), makeAssistantMsg("one-b"), makeResultMsg(),
		makeAssistantMsg("two-a"), makeResultMsg(),
		makeAssistantMsg("three-a"), makeResultMsg(),
	})
	c := agent.NewClient(agent.Options{Transport: ft})
	require.NoError(t, c.Connect(context.Background()))
	defer c.Disconnect()

	assert.Equal(t, []string{"one-a"}, texts(t, c, "first", 1))
	assert.Equal(t, []string{"two-a"}, texts(t, c, "second", 0), "the rest of the first turn came back")
	assert.Equal(t, []string{"three-a"}, texts(t, c, "third", 0), "a later Query stayed a turn behind")
}

// Leaving a Query by ending its context is the same.
func TestAQueryEndedByItsContextDoesNotLeakIntoTheNext(t *testing.T) {
	ft := autoInitTransport([][]byte{
		makeAssistantMsg("one-a"), makeAssistantMsg("one-b"), makeResultMsg(),
		makeAssistantMsg("two-a"), makeResultMsg(),
	})
	c := agent.NewClient(agent.Options{Transport: ft})
	require.NoError(t, c.Connect(context.Background()))
	defer c.Disconnect()

	ctx, cancel := context.WithCancel(context.Background())
	for msg, err := range c.Query(ctx, "first") {
		if err == nil && msg.Assistant != nil {
			cancel()
			break
		}
	}
	cancel()

	assert.Equal(t, []string{"two-a"}, texts(t, c, "second", 0))
}

// Stopping right after the Result, before the Query returned, leaves nothing of the turn behind to wait for.
func TestAQueryLeftAfterItsResultDoesNotWaitForAnotherTurn(t *testing.T) {
	ft := autoInitTransport([][]byte{
		makeAssistantMsg("one-a"), makeResultMsg(),
		makeAssistantMsg("two-a"), makeResultMsg(),
	})
	c := agent.NewClient(agent.Options{Transport: ft})
	require.NoError(t, c.Connect(context.Background()))
	defer c.Disconnect()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for msg, err := range c.Query(ctx, "first") {
		require.NoError(t, err)
		if msg.Result != nil {
			break
		}
	}

	assert.Equal(t, []string{"two-a"}, texts(t, c, "second", 0))
}
