package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/taumatix/claude-agent-sdk-go/domains/protocol"
)

// ToolPermissionHandler is called by the session manager when the CLI requests permission
// to use a tool. Return allow=true to permit the tool use, or false with a reason to deny.
//
// Deprecated: use ToolPermissionFunc, which can also rewrite the input, apply permission
// updates and interrupt the turn. This type stays through v1, frozen.
type ToolPermissionHandler func(ctx context.Context, toolName string, input json.RawMessage, toolUseID string) (allow bool, reason string)

// PermissionUpdate and PermissionRuleValue are the control protocol's permission
// changes; see protocol.PermissionUpdate for the accepted Type and Destination values.
type (
	PermissionUpdate    = protocol.PermissionUpdate
	PermissionRuleValue = protocol.PermissionRuleValue
)

// ToolPermissionRequest is what the CLI asks when it wants to use a tool. Every
// field beyond the first three is optional and empty when the CLI did not send it.
type ToolPermissionRequest struct {
	ToolName  string
	Input     json.RawMessage
	ToolUseID string
	// Suggestions are the permission changes the CLI proposes for "always allow".
	// Returning them in PermissionResult.UpdatedPermissions accepts them.
	Suggestions []PermissionUpdate
	// AgentID is set when the request comes from a subagent.
	AgentID string
	// BlockedPath is the path that triggered the request, e.g. one outside the
	// allowed directories.
	BlockedPath string
	// DecisionReason says why the request was raised, for instance the reason a
	// PreToolUse hook gave when it answered "ask".
	DecisionReason string
	// Title is the full prompt sentence ("Claude wants to read foo.txt"),
	// DisplayName a short label for the action, Description a subtitle.
	Title       string
	DisplayName string
	Description string
	// AutoModeUnchecked is set when auto mode could not check the call and the CLI is asking
	// instead of refusing it, which it does only with Options.AskWhenAutoModeCannotCheck.
	AutoModeUnchecked bool
}

// PermissionResult answers a ToolPermissionRequest.
type PermissionResult struct {
	// Allow permits the tool use. When false, Message is shown to the model; if it is blank,
	// "Permission to use <tool> has been denied." is sent instead.
	Allow   bool
	Message string
	// UpdatedInput replaces the tool's input when Allow is true. Empty keeps the
	// original input.
	UpdatedInput json.RawMessage
	// UpdatedPermissions are applied by the CLI when Allow is true.
	UpdatedPermissions []PermissionUpdate
	// Interrupt stops the whole turn rather than only refusing this tool use.
	Interrupt bool
}

// ToolPermissionFunc is the richer form of ToolPermissionHandler. When
// Options.ToolPermissionFunc is set it is used and ToolPermissionHandler is not.
type ToolPermissionFunc func(ctx context.Context, req ToolPermissionRequest) PermissionResult

// HookMatcher associates a hook event matcher pattern with a handler function.
type HookMatcher struct {
	// Matcher is a tool name pattern (e.g., "Bash" or "Write|Edit"). Empty means match all.
	Matcher string

	// Handler is the function called when the hook fires.
	//
	// Handler is the raw form, kept through v1. Prefer TypedHandler.
	Handler HookHandler

	// TypedHandler receives the decoded input (see ParseHookInput) and returns a
	// SyncHookJSONOutput or AsyncHookJSONOutput. It is used only when Handler is nil.
	TypedHandler TypedHookHandler

	// Timeout is the maximum time allowed for the hook to respond. Past it the CLI gives up on the
	// handler and, for a PreToolUse hook, does not run the call. Zero sends none, except for a
	// FailClosed guard, which gets DefaultFailClosedTimeout: with no timeout the CLI waits for a
	// handler for as long as it takes.
	Timeout time.Duration

	// FailClosed refuses when the handler returns an error or panics: a
	// PreToolUse or PermissionRequest hook denies the call, and a
	// UserPromptSubmit hook blocks the prompt. Set it on every hook that guards.
	// Without it the error is discarded and the call goes ahead, since the CLI
	// treats an empty or failed answer as no objection. It has no effect on
	// other events. A handler that never returns is bounded by Timeout, which defaults to
	// DefaultFailClosedTimeout for a guard.
	FailClosed bool
}

// DefaultFailClosedTimeout is the Timeout a FailClosed PreToolUse, PermissionRequest or
// UserPromptSubmit hook gets when it sets none, so a guard that hangs refuses the call after a
// minute instead of holding it for ever.
const DefaultFailClosedTimeout = 60 * time.Second

// hookTimeout is the timeout sent to the CLI for a hook on event: the matcher's own, or
// DefaultFailClosedTimeout for a fail-closed guard that sets none, or zero for none.
func hookTimeout(event string, m HookMatcher) time.Duration {
	if m.Timeout > 0 {
		return m.Timeout
	}
	if m.FailClosed {
		switch event {
		case "PreToolUse", "PermissionRequest", "UserPromptSubmit":
			return DefaultFailClosedTimeout
		}
	}
	return 0
}

// HookHandler is called when the CLI fires a registered hook event.
// It receives the callback ID and raw input payload.
// The returned map is serialized and sent back to the CLI as the hook response.
//
// This is the raw form, kept through v1. New code uses TypedHookHandler.
type HookHandler func(ctx context.Context, callbackID string, input json.RawMessage) (map[string]interface{}, error)

// TypedHookHandler is HookHandler with the input decoded. A nil HookJSONOutput
// answers with an empty object, which the CLI treats as "no opinion". An event
// this SDK has no type for arrives as *UnknownHookInput.
type TypedHookHandler func(ctx context.Context, input HookInput) (HookJSONOutput, error)

// handler returns the raw handler to register: Handler if set, else TypedHandler
// wrapped, else nil.
func (m HookMatcher) handler() HookHandler {
	if m.FailClosed {
		open := m
		open.FailClosed = false
		return failClosed(open.handler())
	}
	if m.Handler != nil {
		return m.Handler
	}
	if m.TypedHandler == nil {
		return nil
	}
	typed := m.TypedHandler
	return func(ctx context.Context, _ string, raw json.RawMessage) (map[string]interface{}, error) {
		in, err := ParseHookInput(raw)
		if err != nil {
			return nil, err
		}
		out, err := typed(ctx, in)
		if err != nil || out == nil {
			return map[string]interface{}{}, err
		}
		return out.Map(), nil
	}
}

// failClosed turns a handler's error or panic into a refusal, for the events
// that can refuse.
func failClosed(inner HookHandler) HookHandler {
	if inner == nil {
		return nil
	}
	return func(ctx context.Context, id string, in json.RawMessage) (out map[string]interface{}, err error) {
		defer func() {
			if r := recover(); r != nil {
				out, err = hookRefusal(in, fmt.Sprintf("hook panicked: %v", r)), nil
			}
		}()
		out, err = inner(ctx, id, in)
		if err != nil {
			if refusal := hookRefusal(in, "hook failed: "+err.Error()); refusal != nil {
				return refusal, nil
			}
		}
		return out, err
	}
}

// hookRefusal is the answer that refuses in the hook that sent input, or nil for
// an event with nothing to refuse. The CLI ignores a control error response, so
// the refusal has to be an ordinary answer.
func hookRefusal(input json.RawMessage, reason string) map[string]interface{} {
	var in struct {
		Event string `json:"hook_event_name"`
	}
	_ = json.Unmarshal(input, &in)
	specific := func(fields map[string]interface{}) map[string]interface{} {
		fields["hookEventName"] = in.Event
		return map[string]interface{}{"hookSpecificOutput": fields}
	}
	switch in.Event {
	case "PreToolUse":
		return specific(map[string]interface{}{"permissionDecision": "deny", "permissionDecisionReason": reason})
	case "PermissionRequest":
		return specific(map[string]interface{}{"decision": map[string]interface{}{"behavior": "deny", "message": reason}})
	case "UserPromptSubmit":
		return map[string]interface{}{"decision": "block", "reason": reason}
	}
	return nil
}

// Connection states of an MCP server in an mcp_status response.
const (
	MCPStatusConnected = protocol.MCPStatusConnected
	MCPStatusFailed    = protocol.MCPStatusFailed
	MCPStatusNeedsAuth = protocol.MCPStatusNeedsAuth
	MCPStatusPending   = protocol.MCPStatusPending
	MCPStatusDisabled  = protocol.MCPStatusDisabled
)

// Introspection responses, re-exported from the protocol package.
type (
	MCPStatusResponse = protocol.MCPStatusResponse
	MCPServerStatus   = protocol.MCPServerStatus
	MCPServerInfo     = protocol.MCPServerInfo
	MCPToolInfo       = protocol.MCPToolInfo
	// MCPToolStatusAnnotations is what MCPToolInfo.ParsedAnnotations returns.
	MCPToolStatusAnnotations = protocol.MCPToolStatusAnnotations
	MCPConnectionStatus      = protocol.MCPConnectionStatus
	ContextUsageResponse     = protocol.ContextUsageResponse
	ContextUsageCategory     = protocol.ContextUsageCategory
)
