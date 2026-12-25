// Package protocol defines the Creative-ink extension protocol v0.
package protocol

import "encoding/json"

const (
	ProtocolVersion = 0
	MaxMessageSize  = 8 << 20
	MaxItemData     = 4 << 10
)

type Trust string

const (
	TrustTrusted    Trust = "trusted"
	TrustUntrusted  Trust = "untrusted"
	TrustRestricted Trust = "restricted"
)
const (
	MethodInitialize             = "initialize"
	MethodInitialized            = "initialized"
	MethodShutdown               = "shutdown"
	MethodExit                   = "exit"
	MethodCancelRequest          = "$/cancelRequest"
	MethodProgress               = "$/progress"
	MethodDidChangeTrust         = "workspace/didChangeTrust"
	MethodDidChangeConfiguration = "workspace/didChangeConfiguration"
	MethodDidChangeFiles         = "workspace/didChangeFiles"
	MethodDidChangeActive        = "editor/didChangeActive"
	MethodGetChildren            = "view/getChildren"
	MethodViewDidChange          = "view/didChange"
	MethodLineDecoration         = "decorations/line"
	MethodExecuteCommand         = "command/execute"
	MethodShowText               = "window/showText"
	MethodShowDiff               = "window/showDiff"
	MethodShowMessage            = "window/showMessage"
	MethodOpenTerminal           = "window/openTerminal"
	MethodLogMessage             = "window/logMessage"
)

type ErrorCode int

const (
	ErrorParse                   ErrorCode = -32700
	ErrorInvalidRequest          ErrorCode = -32600
	ErrorMethodNotFound          ErrorCode = -32601
	ErrorInvalidParams           ErrorCode = -32602
	ErrorInternal                ErrorCode = -32603
	ErrorRequestCancelled        ErrorCode = -32800
	ErrorProtocolVersionMismatch ErrorCode = -32001
	ErrorCapabilityDenied        ErrorCode = -32002
	ErrorNotTrusted              ErrorCode = -32003
	ErrorTextRequired            ErrorCode = -32004
	ErrorInvalidPath             ErrorCode = -32005
	ErrorToolFailed              ErrorCode = -32006
	ErrorNeedsTerminal           ErrorCode = -32007
)

type Info struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}
type ExtensionInfo struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Dir     string `json:"dir"`
}
type Workspace struct {
	Root  string `json:"root"`
	Trust Trust  `json:"trust"`
}
type Capabilities struct {
	Workspace string   `json:"workspace"`
	Exec      []string `json:"exec"`
	Network   bool     `json:"network"`
}
type InitializeParams struct {
	ProtocolVersion int               `json:"protocolVersion"`
	Host            Info              `json:"host"`
	Extension       ExtensionInfo     `json:"extension"`
	Workspace       Workspace         `json:"workspace"`
	Granted         Capabilities      `json:"granted"`
	Binaries        map[string]string `json:"binaries"`
	Config          map[string]any    `json:"config"`
	Locale          string            `json:"locale"`
}
type InitializeResult struct {
	ProtocolVersion int  `json:"protocolVersion"`
	ServerInfo      Info `json:"serverInfo"`
}
type CancelRequestParams struct {
	ID json.RawMessage `json:"id"`
}
type ProgressParams struct {
	Token   json.RawMessage `json:"token"`
	Title   string          `json:"title,omitempty"`
	Message string          `json:"message,omitempty"`
	Percent *float64        `json:"percent,omitempty"`
	Done    bool            `json:"done,omitempty"`
}
type DidChangeTrustParams struct {
	Trust Trust `json:"trust"`
}
type DidChangeConfigurationParams struct {
	Config map[string]any `json:"config"`
}
type DidChangeFilesParams struct {
	Paths []string `json:"paths"`
	Git   bool     `json:"git"`
}
type DidChangeActiveParams struct {
	Path *string `json:"path,omitempty"`
	Line *int    `json:"line,omitempty"`
}
type GetChildrenParams struct {
	ViewID   string  `json:"viewId"`
	ParentID *string `json:"parentId,omitempty"`
}
type ViewItem struct {
	ID          string          `json:"id"`
	ParentID    string          `json:"parentId,omitempty"`
	Label       string          `json:"label"`
	Description string          `json:"description,omitempty"`
	Tooltip     string          `json:"tooltip,omitempty"`
	Icon        string          `json:"icon,omitempty"`
	Badge       string          `json:"badge,omitempty"`
	Tone        string          `json:"tone,omitempty"`
	Collapsible string          `json:"collapsible,omitempty"`
	Command     string          `json:"command,omitempty"`
	Actions     []string        `json:"actions,omitempty"`
	Data        json.RawMessage `json:"data,omitempty"`
}
type GetChildrenResult struct {
	Title       string     `json:"title"`
	Description string     `json:"description,omitempty"`
	Items       []ViewItem `json:"items"`
	Message     *string    `json:"message"`
}
type ViewDidChangeParams struct {
	ViewID string `json:"viewId"`
	ItemID string `json:"itemId,omitempty"`
}
type LineDecorationParams struct {
	DecorationID string  `json:"decorationId"`
	Path         string  `json:"path"`
	Version      int     `json:"version"`
	Text         *string `json:"text,omitempty"`
	Lines        []int   `json:"lines"`
}
type LineDecorationItem struct {
	Line    int             `json:"line"`
	Text    string          `json:"text"`
	Tooltip string          `json:"tooltip,omitempty"`
	Command string          `json:"command,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
}
type LineDecorationResult struct {
	Items []LineDecorationItem `json:"items"`
}
type ExecuteCommandParams struct {
	Command       string          `json:"command"`
	Source        string          `json:"source"`
	Argv          []string        `json:"argv,omitempty"`
	Data          json.RawMessage `json:"data,omitempty"`
	Input         *string         `json:"input,omitempty"`
	ProgressToken json.RawMessage `json:"progressToken,omitempty"`
}
type OutputLine struct {
	Text string `json:"text"`
	Kind string `json:"kind"`
}
type ExecuteCommandResult struct {
	Output  []OutputLine `json:"output,omitempty"`
	Refresh []string     `json:"refresh,omitempty"`
}
type ShowTextParams struct {
	Title    string `json:"title"`
	Text     string `json:"text"`
	Language string `json:"language,omitempty"`
}
type DiffText struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}
type ShowDiffParams struct {
	Title    string   `json:"title"`
	Left     DiffText `json:"left"`
	Right    DiffText `json:"right"`
	Language string   `json:"language,omitempty"`
}
type MessageAction struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}
type ShowMessageParams struct {
	Type    string          `json:"type"`
	Message string          `json:"message"`
	Actions []MessageAction `json:"actions,omitempty"`
}
type ShowMessageResult struct {
	Action *string `json:"action"`
}
type OpenTerminalParams struct {
	Reason string `json:"reason"`
}
type OpenTerminalResult struct {
	Opened bool `json:"opened"`
}
type LogMessageParams struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}
type ToolFailedData struct {
	Tool     string `json:"tool"`
	ExitCode int    `json:"exitCode"`
	Stderr   string `json:"stderr"`
}

func ValidIcon(name string) bool {
	switch name {
	case "file", "folder", "source-control", "check", "sync", "refresh", "add", "remove", "diff", "history", "commit", "branch", "tag", "warning", "error", "info", "terminal", "eye":
		return true
	}
	return false
}
func ValidTone(name string) bool {
	switch name {
	case "added", "modified", "deleted", "renamed", "untracked", "conflict", "ignored", "default":
		return true
	}
	return false
}
