package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// A planning chat gets these tools instead of the others: they are the only way
// it changes anything.

// planningDaemon is what the planning tools need beyond Daemon.
type planningDaemon interface {
	Daemon
	PatchJSON(ctx context.Context, path string, body, out any) error
	// PostAndWaitJSON posts with no time limit.
	PostAndWaitJSON(ctx context.Context, path string, body, out any) error
}

func planningChat() bool { return os.Getenv(ports.EnvPlanningChat) == "1" }

func planningSchema(required []string, properties map[string]any) map[string]any {
	return map[string]any{"type": "object", "properties": properties, "required": required}
}

func planningProperty(kind, description string) map[string]any {
	return map[string]any{"type": kind, "description": description}
}

var planningTools = []map[string]any{
	{
		"name":        "planning_list_ideas",
		"description": "Lists this project's saved ideas. With ideaId, reads that idea: its document, its version and its questions with their answers.",
		"inputSchema": planningSchema([]string{}, map[string]any{
			"ideaId": planningProperty("string", "Read this one idea."),
		}),
		"annotations": map[string]any{"readOnlyHint": true},
	},
	{
		"name": "planning_save_idea",
		"description": "Saves an idea and its Markdown document. Without ideaId it creates one. " +
			"To change one, send its ideaId, the version you read and only the fields that change. " +
			"If the person edited the document meanwhile, nothing is saved and you get their version: start from it and save again. " +
			"Do not write the pending decisions into the document; planning_ask records them.",
		"inputSchema": planningSchema([]string{}, map[string]any{
			"ideaId":   planningProperty("string", "The idea to change; omit to create one."),
			"version":  planningProperty("integer", "The version you read; required with ideaId."),
			"title":    planningProperty("string", "Short name; required to create."),
			"chatName": planningProperty("string", "When creating the chat's first idea: a name for this chat by its topic, 3 to 5 words, in the person's language."),
			"summary":  planningProperty("string", "One or two sentences."),
			"body":     planningProperty("string", "The whole Markdown document: what it is, why, what is decided, and how we will know it works."),
			"complete": planningProperty("boolean", "True only when nothing is left to decide."),
		}),
	},
	{
		"name": "planning_ask",
		"description": "Asks the person one question about an idea. It is saved with the idea, shown in this chat and on the idea, " +
			"and this call waits until they answer it in either place. Ask one question at a time.",
		"inputSchema": planningSchema([]string{"ideaId", "question"}, map[string]any{
			"ideaId":   planningProperty("string", "The idea the question is about."),
			"question": planningProperty("string", "The question, in the person's language."),
			"options": map[string]any{
				"type": "array", "maxItems": 10, "items": map[string]any{"type": "string"},
				"description": "Likely answers. The person can also type another.",
			},
		}),
	},
	{
		"name":        "planning_read_issue",
		"description": "Reads one issue of this project's tracker.",
		"inputSchema": planningSchema([]string{"number"}, map[string]any{
			"number": planningProperty("integer", "The issue number."),
		}),
		"annotations": map[string]any{"readOnlyHint": true},
	},
}

type planningArgs struct {
	IdeaID   string   `json:"ideaId"`
	Version  int      `json:"version"`
	Title    *string  `json:"title"`
	Summary  *string  `json:"summary"`
	Body     *string  `json:"body"`
	Complete *bool    `json:"complete"`
	Question string   `json:"question"`
	Options  []string `json:"options"`
	Number   int      `json:"number"`
	ChatName string   `json:"chatName"`
}

func (s *server) callPlanning(ctx context.Context, name string, raw json.RawMessage) map[string]any {
	out, err := s.planning(ctx, name, raw)
	if err != nil {
		return mcpToolError(err)
	}
	text, err := json.Marshal(out)
	if err != nil {
		return mcpToolError(err)
	}
	return map[string]any{"content": []any{mcpText(string(text))}}
}

func (s *server) planning(ctx context.Context, name string, raw json.RawMessage) (any, error) {
	var args planningArgs
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, fmt.Errorf("invalid arguments: %w", err)
		}
	}
	daemon, ok := s.daemon.(planningDaemon)
	project := strings.TrimSpace(os.Getenv("DELEGIENT_PROJECT_ID"))
	if !ok || project == "" {
		return nil, errors.New("the planning tools only run inside a Delegient planning chat")
	}
	projectPath := "projects/" + url.PathEscape(project) + "/planning/"
	ideaPath := "planning/ideas/" + url.PathEscape(args.IdeaID)
	var out map[string]any
	switch name {
	case "planning_list_ideas":
		if args.IdeaID == "" {
			err := daemon.GetJSON(ctx, projectPath+"ideas", &out)
			return out, err
		}
		err := daemon.GetJSON(ctx, ideaPath, &out)
		return out, err
	case "planning_read_issue":
		err := daemon.GetJSON(ctx, projectPath+"issues/"+strconv.Itoa(args.Number), &out)
		return out, err
	case "planning_ask":
		if args.IdeaID == "" {
			return nil, errors.New("ideaId is required")
		}
		err := daemon.PostAndWaitJSON(ctx, ideaPath+"/questions?ask=true",
			map[string]any{"text": args.Question, "options": args.Options}, &out)
		return out, err
	default: // planning_save_idea
		body := map[string]any{}
		for key, value := range map[string]*string{"title": args.Title, "summary": args.Summary, "body": args.Body} {
			if value != nil {
				body[key] = *value
			}
		}
		if args.Complete != nil {
			body["complete"] = *args.Complete
		}
		if args.IdeaID == "" {
			if args.ChatName != "" {
				body["chatName"] = args.ChatName
			}
			err := daemon.PostJSON(ctx, projectPath+"ideas", body, &out)
			return out, err
		}
		body["version"] = args.Version
		err := daemon.PatchJSON(ctx, ideaPath, body, &out)
		if err == nil || !strings.Contains(err.Error(), "PLANNING_IDEA_CONFLICT") {
			return out, err
		}
		var current map[string]any
		if readErr := daemon.GetJSON(ctx, ideaPath, &current); readErr != nil {
			return nil, errors.Join(err, readErr)
		}
		latest, marshalErr := json.Marshal(current)
		if marshalErr != nil {
			return nil, errors.Join(err, marshalErr)
		}
		return nil, fmt.Errorf("%w. Nothing was saved. Start from the current version and save again: %s", err, latest)
	}
}
