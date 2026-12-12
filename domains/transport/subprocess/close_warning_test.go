package subprocess_test

import (
	"bytes"
	"log"
	"testing"

	"github.com/stretchr/testify/assert"
)

// capturedLog returns what the standard logger prints until the test ends.
func capturedLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	return &buf
}

// Closing a CLI that does not exit once its input ends stops it, and says so: nothing else reports that
// a reply in progress, a sub-agent or a background command was cut off.
func TestClose_SaysWhenTheCLIHadToBeStopped(t *testing.T) {
	buf := capturedLog(t)
	tr := scriptTransport(t, "sleep 60")

	_ = tr.Close()

	assert.Contains(t, buf.String(), "still running")
	assert.Contains(t, buf.String(), "stopped it")
}

func TestClose_SaysNothingWhenTheCLIExitsOnItsOwn(t *testing.T) {
	buf := capturedLog(t)
	tr := scriptTransport(t, `while IFS= read -r _; do :; done`)

	_ = tr.Close()

	assert.Empty(t, buf.String())
}
