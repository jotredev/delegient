package controllers

import "time"

// SessionToolCallFacts is one tool call a tool-use hook reports, in the shape of
// the tool-event contract (domain.ToolEvent). It carries a shell command's text
// and output excerpt only; no other tool's input or output.
type SessionToolCallFacts struct {
	Kind          string `json:"kind" enum:"command,skill,mcp,tool,read,edit,search,web,subagent,other" description:"What kind of call this is. tool is the legacy kind of a file read or edit, now read or edit; file calls are recorded by name and path only."`
	Name          string `json:"name,omitempty" description:"Display name: the shell tool for a command, the skill name, the MCP tool name, or the tool's own name."`
	MCPServer     string `json:"mcpServer,omitempty" description:"MCP server name, for an MCP call."`
	Summary       string `json:"summary,omitempty" description:"The tool's own description of what it does, when the agent supplied one."`
	Command       string `json:"command,omitempty" maxLength:"4096" description:"Shell command text."`
	FilePath      string `json:"filePath,omitempty" maxLength:"4096" description:"Path a file tool touched, relative to the workspace when inside it."`
	OutputExcerpt string `json:"outputExcerpt,omitempty" maxLength:"16384" description:"Head and tail of the command output."`
	ExitCode      *int   `json:"exitCode,omitempty" description:"Exit code, when the agent reports one."`
	Failed        bool   `json:"failed,omitempty"`
	ResponseBytes *int64 `json:"responseBytes,omitempty" minimum:"0" description:"Size in bytes of an MCP call's response text. Only the size is kept, never the response."`
	Subagent      bool   `json:"subagent,omitempty" description:"The call was made by a subagent."`

	ToolUseID  string     `json:"toolUseId,omitempty" description:"The agent's id for the call. The hook's own tool use id names the first call; this names each further one."`
	Harness    string     `json:"harness,omitempty" description:"The agent that made the call."`
	Source     string     `json:"source,omitempty" enum:",hook,transcript,chat" description:"Where the event was read from."`
	ToolName   string     `json:"toolName,omitempty" description:"The tool as the agent named it."`
	MCPTool    string     `json:"mcpTool,omitempty" description:"The tool part of an MCP call."`
	Status     string     `json:"status,omitempty" enum:",running,ok,failed,unknown" description:"How far the call got."`
	StartedAt  *time.Time `json:"startedAt,omitempty" description:"When the agent says the call started; absent when it gives no time, and the daemon stamps the time it received the hook."`
	EndedAt    *time.Time `json:"endedAt,omitempty" description:"When the agent says the call ended."`
	TimeOrigin string     `json:"timeOrigin,omitempty" enum:",harness,received" description:"Whose clock the times come from."`
}

// ListSessionToolCallsQuery is the query string of GET
// /api/v1/sessions/{sessionId}/tool-calls.
type ListSessionToolCallsQuery struct {
	Kind   string `query:"kind,omitempty" enum:"command,skill,mcp" description:"Only calls of this kind."`
	Limit  int    `query:"limit,omitempty" minimum:"1" maximum:"200" description:"Page size, default 50."`
	Before string `query:"before,omitempty" description:"RFC 3339 time: only calls that started before it. Pass the oldest startedAt of the previous page."`
}

// ToolCallResponse is one recorded command, skill or MCP call.
type ToolCallResponse struct {
	ID              string     `json:"id"`
	Kind            string     `json:"kind" enum:"command,skill,mcp"`
	Name            string     `json:"name"`
	MCPServer       string     `json:"mcpServer"`
	Summary         string     `json:"summary"`
	Command         string     `json:"command"`
	Output          string     `json:"output"`
	OutputTruncated bool       `json:"outputTruncated"`
	ExitCode        *int       `json:"exitCode"`
	Failed          bool       `json:"failed"`
	StartedAt       time.Time  `json:"startedAt"`
	EndedAt         *time.Time `json:"endedAt"`
	DurationMs      *int64     `json:"durationMs"`
	// Category says what a shell command does, in a fixed vocabulary, for the
	// commands the agent gave no description. Empty when no rule matches.
	Category string `json:"category,omitempty" enum:",test,build,lint,typecheck,install,git,github,search,read"`
}

// ListSessionToolCallsResponse lists tool calls, newest first.
type ListSessionToolCallsResponse struct {
	ToolCalls []ToolCallResponse `json:"toolCalls"`
}

// SessionServerResponse is one server the daemon started for a session.
type SessionServerResponse struct {
	ID        int64      `json:"id"`
	Port      int        `json:"port"`
	URL       string     `json:"url"`
	Command   string     `json:"command"`
	Running   bool       `json:"running"`
	StartedAt time.Time  `json:"startedAt"`
	StoppedAt *time.Time `json:"stoppedAt"`
}

// ListSessionServersResponse lists a session's servers, newest first.
type ListSessionServersResponse struct {
	Servers []SessionServerResponse `json:"servers"`
}
