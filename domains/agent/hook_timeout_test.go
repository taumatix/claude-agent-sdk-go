package agent

import (
	"testing"
	"time"
)

func TestAFailClosedGuardGetsADefaultTimeout(t *testing.T) {
	for _, tc := range []struct {
		name  string
		event string
		m     HookMatcher
		want  time.Duration
	}{
		{"guard, no timeout", "PreToolUse", HookMatcher{FailClosed: true}, DefaultFailClosedTimeout},
		{"permission request", "PermissionRequest", HookMatcher{FailClosed: true}, DefaultFailClosedTimeout},
		{"prompt guard", "UserPromptSubmit", HookMatcher{FailClosed: true}, DefaultFailClosedTimeout},
		{"own timeout wins", "PreToolUse", HookMatcher{FailClosed: true, Timeout: 5 * time.Second}, 5 * time.Second},
		{"not fail-closed", "PreToolUse", HookMatcher{}, 0},
		{"not fail-closed, own timeout", "PreToolUse", HookMatcher{Timeout: 3 * time.Second}, 3 * time.Second},
		{"fail-closed does nothing for Stop", "Stop", HookMatcher{FailClosed: true}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := hookTimeout(tc.event, tc.m); got != tc.want {
				t.Errorf("hookTimeout(%s) = %v, want %v", tc.event, got, tc.want)
			}
		})
	}
}
