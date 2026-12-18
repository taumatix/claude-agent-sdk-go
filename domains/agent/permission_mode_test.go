package agent

import (
	"encoding/json"
	"testing"
)

func TestModeInEffectReadsTheCLIsAnswer(t *testing.T) {
	for _, tc := range []struct {
		body string
		want PermissionMode
	}{
		{`{"mode":"plan"}`, PermissionModePlan},
		{`{"mode":"acceptEdits"}`, PermissionModeAcceptEdits},
		{`{"mode":"bypassPermissions"}`, PermissionModeBypass},
		{`{"mode":"dontAsk"}`, "dontAsk"},
		{`{"mode":"auto"}`, "auto"},
		{`{"mode":"default"}`, PermissionModeDefault},
		{`{"mode":"manual"}`, PermissionModeDefault}, // Claude Code's name for default
		{`{"mode":"something-new"}`, ""},             // a mode this SDK does not know
		{`{}`, ""},
		{`{"mode":7}`, ""},
		{`null`, ""},
		{`[]`, ""},
		{``, ""},
	} {
		if got := modeInEffect(json.RawMessage(tc.body)); got != tc.want {
			t.Errorf("modeInEffect(%s) = %q, want %q", tc.body, got, tc.want)
		}
	}
}
