package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	sdkerrors "github.com/taumatix/claude-agent-sdk-go/domains/errors"
	"github.com/taumatix/claude-agent-sdk-go/domains/messages"
	"github.com/taumatix/claude-agent-sdk-go/domains/protocol"
	"github.com/taumatix/claude-agent-sdk-go/domains/sessions"
	"github.com/taumatix/claude-agent-sdk-go/domains/transport"
	"github.com/taumatix/claude-agent-sdk-go/shared/reqid"
)

const (
	msgChannelBuffer  = 64
	initializeTimeout = 60 * time.Second
	controlReqTimeout = 60 * time.Second
)

type controlResult struct {
	body json.RawMessage
	err  string
}

type sessionManager struct {
	transport   transport.Transport
	opts        Options
	msgCh       chan messages.Message
	errCh       chan error
	pendingCtrl sync.Map // string → chan controlResult
	// exited is why the CLI died, set before the pending channels are closed.
	exited  error
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	hookIDs map[string]HookHandler
	sdkMCP  map[string]*SDKMCPServer
	// state is the CLI's reported session state, which decides when a Query
	// is over (see run).
	state *sessionState
	// unfinished is set from when Client.Query sends a prompt until run reaches
	// the end of its turn. A Query that is left early, by a break or a context
	// that ends, leaves it set, and the next one finishes that turn first.
	unfinished atomic.Bool
	// resultSeen is that the turn run last read has had its Result. A Query left
	// after it has nothing of its turn to finish. Only run sets it, and one runs
	// at a time.
	resultSeen bool
}

func newSessionManager(ctx context.Context, t transport.Transport, opts Options) *sessionManager {
	ctx2, cancel := context.WithCancel(ctx)
	servers, _ := sdkServers(opts) // duplicates are refused before a session starts
	warnIfToolPermissionShadowed(opts)
	sm := &sessionManager{
		transport: t,
		opts:      opts,
		msgCh:     make(chan messages.Message, msgChannelBuffer),
		errCh:     make(chan error, 1),
		ctx:       ctx2,
		cancel:    cancel,
		hookIDs:   make(map[string]HookHandler),
		sdkMCP:    servers,
		state:     newSessionState(),
	}
	sm.wg.Add(1)
	go sm.readLoop()
	return sm
}

func (sm *sessionManager) initialize() error {
	// Build hooks wire format
	hookWire := map[string]interface{}{}
	hookCounter := 0
	for event, matchers := range sm.opts.HookHandlers {
		entries := []map[string]interface{}{}
		for _, m := range matchers {
			callbackID := fmt.Sprintf("hook_%d", hookCounter)
			hookCounter++
			sm.hookIDs[callbackID] = m.handler()
			entry := map[string]interface{}{
				"hookCallbackIds": []string{callbackID},
			}
			if m.Matcher != "" {
				entry["matcher"] = m.Matcher
			}
			if timeout := hookTimeout(event, m); timeout > 0 {
				entry["timeout"] = timeout.Seconds()
			}
			entries = append(entries, entry)
		}
		hookWire[event] = entries
	}

	reqID := reqid.New()
	body := protocol.InitializeRequestBody{
		Subtype: protocol.SubtypeInitialize,
		Hooks:   hookWire,
		Agents:  map[string]interface{}{},

		AskWhenAutoModeCannotCheck: sm.opts.AskWhenAutoModeCannotCheck,
	}
	data, err := protocol.BuildControlRequest(reqID, body)
	if err != nil {
		return fmt.Errorf("build initialize request: %w", err)
	}

	ch := make(chan controlResult, 1)
	sm.pendingCtrl.Store(reqID, ch)
	defer sm.pendingCtrl.Delete(reqID)

	if err := sm.transport.Send(sm.ctx, data); err != nil {
		return fmt.Errorf("send initialize: %w", err)
	}

	ctx, cancel := context.WithTimeout(sm.ctx, initializeTimeout)
	defer cancel()

	select {
	case res, ok := <-ch:
		if !ok {
			cancelled := &sdkerrors.InitializeError{Msg: "initialize request cancelled"}
			if sm.exited != nil {
				return fmt.Errorf("%w: %w", cancelled, sm.exited)
			}
			return cancelled
		}
		if res.err != "" {
			return &sdkerrors.InitializeError{Msg: "initialize error: " + res.err}
		}
		return nil
	case <-ctx.Done():
		return &sdkerrors.InitializeError{Msg: "initialize timeout: " + ctx.Err().Error()}
	}
}

func (sm *sessionManager) sendUserMessage(content string) error {
	data, err := protocol.BuildUserMessage("", content, nil)
	if err != nil {
		return err
	}
	return sm.transport.Send(sm.ctx, data)
}

// Messages returns the channel on which inbound SDK messages are delivered.
func (sm *sessionManager) Messages() <-chan messages.Message { return sm.msgCh }

// Errors returns the channel on which terminal errors (or nil on clean EOF) are delivered.
func (sm *sessionManager) Errors() <-chan error { return sm.errCh }

// Interrupt sends an interrupt control request to the CLI.
func (sm *sessionManager) Interrupt(ctx context.Context) error {
	data, err := protocol.BuildInterruptRequest(reqid.New())
	if err != nil {
		return err
	}
	return sm.transport.Send(ctx, data)
}

// SetPermissionMode requests a permission mode change.
func (sm *sessionManager) SetPermissionMode(ctx context.Context, mode PermissionMode) error {
	_, err := sm.sendControlRequest(ctx, protocol.SetPermModeRequestBody{
		Subtype: protocol.SubtypeSetPermMode,
		Mode:    string(mode),
	})
	return err
}

// ChangePermissionMode requests a permission mode change and returns the mode the CLI reports in
// effect, or "" when it reports none that is known.
func (sm *sessionManager) ChangePermissionMode(ctx context.Context, mode PermissionMode) (PermissionMode, error) {
	raw, err := sm.sendControlRequest(ctx, protocol.SetPermModeRequestBody{
		Subtype: protocol.SubtypeSetPermMode,
		Mode:    string(mode),
	})
	if err != nil {
		return "", err
	}
	return modeInEffect(raw), nil
}

// modeInEffect reads the mode out of a set_permission_mode response. "manual" is Claude Code's name
// for "default". A body that is not an object, has no mode, or names one this SDK does not know is "".
func modeInEffect(raw json.RawMessage) PermissionMode {
	var body struct {
		Mode string `json:"mode"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &body) != nil {
		return ""
	}
	switch body.Mode {
	case "manual", "default":
		return PermissionModeDefault
	case "acceptEdits", "plan", "bypassPermissions", "dontAsk", "auto":
		return PermissionMode(body.Mode)
	}
	return ""
}

// SetModel requests a model change.
func (sm *sessionManager) SetModel(ctx context.Context, model string) error {
	_, err := sm.sendControlRequest(ctx, protocol.SetModelRequestBody{
		Subtype: protocol.SubtypeSetModel,
		Model:   model,
	})
	return err
}

// MCPStatus asks the CLI for the state of each MCP server.
func (sm *sessionManager) MCPStatus(ctx context.Context) (*protocol.MCPStatusResponse, error) {
	raw, err := sm.sendControlRequest(ctx, protocol.IntrospectRequestBody{Subtype: protocol.SubtypeMCPStatus})
	if err != nil {
		return nil, err
	}
	var out protocol.MCPStatusResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decode mcp_status response: %w", err)
	}
	return &out, nil
}

// MCPReconnect asks the CLI to reconnect a disconnected or failed MCP server.
func (sm *sessionManager) MCPReconnect(ctx context.Context, server string) error {
	_, err := sm.sendControlRequest(ctx, protocol.MCPReconnectRequestBody{
		Subtype:    protocol.SubtypeMCPReconnect,
		ServerName: server,
	})
	return err
}

// MCPToggle asks the CLI to enable or disable an MCP server.
func (sm *sessionManager) MCPToggle(ctx context.Context, server string, enabled bool) error {
	_, err := sm.sendControlRequest(ctx, protocol.MCPToggleRequestBody{
		Subtype:    protocol.SubtypeMCPToggle,
		ServerName: server,
		Enabled:    enabled,
	})
	return err
}

// StopTask asks the CLI to stop a running background task.
func (sm *sessionManager) StopTask(ctx context.Context, taskID string) error {
	_, err := sm.sendControlRequest(ctx, protocol.StopTaskRequestBody{Subtype: protocol.SubtypeStopTask, TaskID: taskID})
	return err
}

// RewindFiles asks the CLI to restore files to their state at a user message.
func (sm *sessionManager) RewindFiles(ctx context.Context, userMessageID string) error {
	_, err := sm.sendControlRequest(ctx, protocol.RewindFilesRequestBody{Subtype: protocol.SubtypeRewindFiles, UserMessageID: userMessageID})
	return err
}

// ContextUsage asks the CLI how the context window is being used.
func (sm *sessionManager) ContextUsage(ctx context.Context) (*protocol.ContextUsageResponse, error) {
	raw, err := sm.sendControlRequest(ctx, protocol.IntrospectRequestBody{Subtype: protocol.SubtypeGetContextUsage})
	if err != nil {
		return nil, err
	}
	var out protocol.ContextUsageResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decode get_context_usage response: %w", err)
	}
	return &out, nil
}

// Close cancels the context, closes the transport, and waits for the read loop
// to finish.
//
// The transport must be closed before the wait, not after. readLoop is parked
// in a pipe read that no context cancellation can interrupt, and the CLI holds
// its stdout open for as long as its stdin is open — so waiting first blocks
// until the caller's context expires, or forever on context.Background().
// Closing first shuts the CLI's stdin, which ends the read.
//
// Cancelling before closing is what keeps the resulting read error quiet:
// readLoop reports a cancelled context as a clean shutdown rather than as a
// ProcessError.
func (sm *sessionManager) Close() error {
	sm.cancel()
	err := sm.transport.Close()
	sm.wg.Wait()
	return err
}

func (sm *sessionManager) readLoop() {
	defer sm.wg.Done()
	defer close(sm.msgCh)

	var mirror *transcriptMirror
	if sm.opts.SessionStore != nil {
		mirror = newTranscriptMirror(sm.opts, sm.deliverMirrorError)
		// Registered after close(msgCh), so it runs first and a final error can
		// still be delivered.
		defer func() { mirror.flush(context.WithoutCancel(sm.ctx)) }()
	}

	failed := false // the last result delivered was a failed one
	for {
		data, err := sm.transport.Receive(sm.ctx)
		if err != nil {
			var exit *sdkerrors.ProcessError
			switch {
			case err == io.EOF || sm.ctx.Err() != nil:
				sm.sendErr(nil)
			case errors.As(err, &exit) && failed:
				// The CLI exits non-zero after a failed result, which the caller
				// already has: v1 ends that stream cleanly (see ResultError).
				sm.sendErr(nil)
			case errors.As(err, &exit):
				sm.exited = exit // read by whoever finds its pending channel closed
				sm.sendErr(exit)
			default:
				sm.sendErr(&sdkerrors.ProcessError{Msg: err.Error()})
			}
			// Unblock all pending control requests
			sm.pendingCtrl.Range(func(key, value interface{}) bool {
				close(value.(chan controlResult))
				sm.pendingCtrl.Delete(key)
				return true
			})
			return
		}

		wire, parseErr := protocol.ParseLine(data)
		if parseErr != nil {
			sm.sendErr(parseErr)
			return
		}

		switch {
		case wire.TranscriptMirror != nil:
			if mirror != nil {
				mirror.enqueue(sm.ctx, wire.TranscriptMirror.FilePath, wire.TranscriptMirror.Entries)
			}
		case wire.ControlResponse != nil:
			sm.handleControlResponse(wire.ControlResponse)
		case wire.ControlRequest != nil:
			sm.wg.Add(1)
			go func() {
				defer sm.wg.Done()
				sm.handleControlRequest(wire.ControlRequest)
			}()
		case wire.ControlCancel != nil:
			sm.cancelPendingRequest(wire.ControlCancel.RequestID)
		case wire.End != nil:
			sm.sendErr(nil)
			return
		case wire.Error != nil:
			sm.sendErr(&sdkerrors.ProcessError{Msg: wire.Error.Message})
			return
		default:
			msg, convertErr := messages.FromWire(wire)
			if convertErr != nil || msg == nil {
				continue
			}
			if mirror != nil && msg.Result != nil {
				mirror.flush(sm.ctx)
			}
			if msg.Result != nil {
				failed = msg.Result.IsError
			} else if msg.Assistant != nil {
				failed = false // a new turn is under way
			}
			select {
			case sm.msgCh <- *msg:
			case <-sm.ctx.Done():
				return
			}
		}
	}
}

// deliverMirrorError surfaces a failed mirror append as a system message. It runs
// on the read loop; a full buffer drops the report rather than stall the loop.
func (sm *sessionManager) deliverMirrorError(key *sessions.SessionKey, errText string) {
	wire, err := protocol.ParseLine(mirrorErrorLine(key, errText))
	if err != nil {
		return
	}
	msg, err := messages.FromWire(wire)
	if err != nil || msg == nil {
		return
	}
	select {
	case sm.msgCh <- *msg:
	default:
	}
}

func (sm *sessionManager) handleControlResponse(env *protocol.ControlResponseEnvelope) {
	v, ok := sm.pendingCtrl.Load(env.Response.RequestID)
	if !ok {
		return
	}
	ch := v.(chan controlResult)
	select {
	case ch <- controlResult{body: env.Response.Response, err: env.Response.Error}:
	default:
	}
}

func (sm *sessionManager) cancelPendingRequest(reqID string) {
	v, ok := sm.pendingCtrl.LoadAndDelete(reqID)
	if !ok {
		return
	}
	close(v.(chan controlResult))
}

func (sm *sessionManager) handleControlRequest(env *protocol.ControlRequestEnvelope) {
	body, err := protocol.ParseControlRequestBody(env)
	if err != nil {
		return
	}

	switch req := body.(type) {
	case *protocol.CanUseToolRequest:
		var respBody interface{}
		if sm.opts.ToolPermissionFunc != nil {
			respBody = sm.permissionFromFunc(req)
		} else {
			allow, reason := true, ""
			if sm.opts.ToolPermissionHandler != nil {
				allow, reason = sm.opts.ToolPermissionHandler(sm.ctx, req.ToolName, req.Input, req.ToolUseID)
			}
			behavior := "allow"
			if !allow {
				behavior = "deny"
			}
			if !allow {
				reason = denyMessage(req.ToolName, reason)
			}
			respBody = protocol.CanUseToolResponseBody{Behavior: behavior, Message: reason}
		}
		data, marshalErr := protocol.BuildControlResponse(env.RequestID, respBody)
		if marshalErr != nil {
			return
		}
		_ = sm.transport.Send(sm.ctx, data)

	case *protocol.MCPMessageRequest:
		sm.wg.Add(1)
		go func() {
			defer sm.wg.Done()
			sm.handleMCPMessage(env.RequestID, req)
		}()

	case *protocol.HookCallbackRequest:
		handler, ok := sm.hookIDs[req.CallbackID]
		if !ok || handler == nil {
			return
		}
		output, _ := handler(sm.ctx, req.CallbackID, req.Input)
		if output == nil {
			output = map[string]interface{}{}
		}
		// Python keyword renames: async_ → async, continue_ → continue
		if v, ok := output["async_"]; ok {
			output["async"] = v
			delete(output, "async_")
		}
		if v, ok := output["continue_"]; ok {
			output["continue"] = v
			delete(output, "continue_")
		}
		data, marshalErr := protocol.BuildControlResponse(env.RequestID, output)
		if marshalErr != nil {
			return
		}
		_ = sm.transport.Send(sm.ctx, data)
	}
}

// denyMessage is what a refused tool call is told. Claude Code can put it in an error tool result,
// and the API refuses one with empty content, so a blank message becomes a sentence naming the tool.
func denyMessage(tool, message string) string {
	if strings.TrimSpace(message) == "" {
		return fmt.Sprintf("Permission to use %s has been denied.", tool)
	}
	return message
}

// permissionFromFunc asks Options.ToolPermissionFunc. An allow always carries
// updatedInput, the original input when the function gave none, as upstream's
// SDK sends it.
func (sm *sessionManager) permissionFromFunc(req *protocol.CanUseToolRequest) protocol.CanUseToolResultBody {
	var suggestions []PermissionUpdate
	if len(req.PermissionSuggestions) > 0 {
		_ = json.Unmarshal(req.PermissionSuggestions, &suggestions)
	}
	res := sm.opts.ToolPermissionFunc(sm.ctx, ToolPermissionRequest{
		ToolName:       req.ToolName,
		Input:          req.Input,
		ToolUseID:      req.ToolUseID,
		Suggestions:    suggestions,
		AgentID:        req.AgentID,
		BlockedPath:    req.BlockedPath,
		DecisionReason: req.DecisionReason,
		Title:          req.Title,
		DisplayName:    req.DisplayName,
		Description:    req.Description,

		AutoModeUnchecked: req.AutoModeUnchecked,
	})
	if !res.Allow {
		return protocol.CanUseToolResultBody{Behavior: "deny", Message: denyMessage(req.ToolName, res.Message), Interrupt: res.Interrupt}
	}
	input := res.UpdatedInput
	if len(input) == 0 {
		input = req.Input
	}
	if len(input) == 0 {
		input = json.RawMessage("{}")
	}
	return protocol.CanUseToolResultBody{
		Behavior: "allow", UpdatedInput: input, UpdatedPermissions: res.UpdatedPermissions,
	}
}

func (sm *sessionManager) sendControlRequest(ctx context.Context, body interface{}) (json.RawMessage, error) {
	reqID := reqid.New()
	ch := make(chan controlResult, 1)
	sm.pendingCtrl.Store(reqID, ch)
	defer sm.pendingCtrl.Delete(reqID)

	data, err := protocol.BuildControlRequest(reqID, body)
	if err != nil {
		return nil, err
	}
	if err := sm.transport.Send(ctx, data); err != nil {
		return nil, err
	}

	select {
	case res, ok := <-ch:
		if !ok {
			return nil, &sdkerrors.InitializeError{Msg: "control request cancelled"}
		}
		if res.err != "" {
			return nil, fmt.Errorf("control request error: %s", res.err)
		}
		return res.body, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (sm *sessionManager) sendErr(err error) {
	select {
	case sm.errCh <- err:
	default:
	}
}

// handleMCPMessage routes a JSON-RPC message to the SDK MCP server it names. It
// runs off the read loop so that a slow tool does not hold up the stream.
func (sm *sessionManager) handleMCPMessage(requestID string, req *protocol.MCPMessageRequest) {
	var data []byte
	var err error
	if req.ServerName == "" || len(req.Message) == 0 {
		data, err = protocol.BuildControlErrorResponse(requestID, "Missing server_name or message for MCP request")
	} else {
		resp := sm.mcpResponse(req)
		data, err = protocol.BuildControlResponse(requestID, protocol.MCPMessageResponseBody{MCPResponse: resp})
	}
	if err != nil {
		return
	}
	_ = sm.transport.Send(sm.ctx, data)
}

func (sm *sessionManager) mcpResponse(req *protocol.MCPMessageRequest) json.RawMessage {
	server, ok := sm.sdkMCP[req.ServerName]
	if !ok {
		var m struct {
			ID json.RawMessage `json:"id"`
		}
		_ = json.Unmarshal(req.Message, &m)
		return rpcError(m.ID, jsonRPCMethodNotFound, "Server '"+req.ServerName+"' not found")
	}
	resp := server.handle(sm.ctx, req.Message)
	if resp == nil {
		// A notification gets no JSON-RPC reply, but the control request that
		// carried it still wants an answer.
		return json.RawMessage(`{"jsonrpc":"2.0","result":{}}`)
	}
	return resp
}
