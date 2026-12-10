package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

// workflowPlanResponse mirrors the part of the daemon's workflow plan response
// the CLI prints.
type workflowPlanResponse struct {
	Plan struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Issue  struct {
			Number int `json:"number"`
		} `json:"issue"`
		Nodes []json.RawMessage `json:"nodes"`
	} `json:"plan"`
}

func newWorkflowCommand(ctx *commandContext) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "workflow",
		Short: "Manage the workflow plan of an issue (orchestrators only)",
	}
	plan := &cobra.Command{
		Use:   "plan",
		Short: "Manage the workflow plan",
	}
	plan.AddCommand(newWorkflowPlanPutCommand(ctx))
	cmd.AddCommand(plan)
	return cmd
}

func newWorkflowPlanPutCommand(ctx *commandContext) *cobra.Command {
	var file string
	cmd := &cobra.Command{
		Use:   "put --file <plan.json>",
		Short: "Register or update the workflow plan of an issue",
		Long: "Send the workflow plan of a parent issue to the daemon so the Workflow view can follow it. " +
			"Send it again whenever it changes: the plan is updated in place and the worker bindings, " +
			"recorded state and time segments of the nodes that remain are kept. A node that already has a " +
			"worker or recorded time cannot be removed. Use --file - to read the JSON from stdin.\n\n" +
			"projectId and orchestratorSessionId are filled from DELEGIENT_PROJECT_ID and DELEGIENT_SESSION_ID " +
			"when the file leaves them out.\n\n" +
			"Shape (only the fields below are required; nodes[].kind is worker, sync or e2e):\n" +
			"  {\n" +
			"    \"issue\": {\"number\": 19, \"url\": \"https://github.com/o/r/issues/19\", \"title\": \"...\", \"branch\": \"feat/19-x\"},\n" +
			"    \"defaultBranch\": \"main\",\n" +
			"    \"status\": \"running\",\n" +
			"    \"nodes\": [\n" +
			"      {\"kind\": \"worker\", \"subIssue\": {\"number\": 20, \"url\": \"...\", \"title\": \"...\"}, \"dependsOn\": [],\n" +
			"       \"agent\": \"claude-code\", \"model\": \"opus\", \"effort\": \"high\",\n" +
			"       \"brief\": {\"body\": \"<the sub-issue body>\"}},\n" +
			"      {\"kind\": \"worker\", \"subIssue\": {\"number\": 21, \"url\": \"...\", \"title\": \"...\"}, \"dependsOn\": [20]}\n" +
			"    ]\n" +
			"  }\n\n" +
			"nodes[].brief is optional: body is the sub-issue text, from which the daemon reads its fixed sections " +
			"(Goal, Context, May touch, Must not touch, Acceptance criteria, Delivery). " +
			"When body is omitted, the daemon reads the sub-issue body from GitHub. " +
			"nodes[].agent, model and effort are what you plan for the node: they show until a worker is bound, then the " +
			"worker's real values win; an unknown agent is ignored. " +
			"Optional too: nodes[].branch, estimateSeconds, finalPrUrl, brief.criteria and brief.plannedFiles.",
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			file = strings.TrimSpace(file)
			if file == "" {
				return usageError{errors.New("usage: --file is required (a path, or - for stdin)")}
			}
			raw, err := readPlanFile(cmd.InOrStdin(), file)
			if err != nil {
				return err
			}
			body, err := planPutBody(raw)
			if err != nil {
				return err
			}
			var res workflowPlanResponse
			if err := ctx.putJSON(cmd.Context(), "workflow-plans", body, &res); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "registered workflow plan %s for issue #%d: %d nodes, status %s\n",
				res.Plan.ID, res.Plan.Issue.Number, len(res.Plan.Nodes), res.Plan.Status)
			return err
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "Plan JSON file, or - to read stdin (required)")
	return cmd
}

func readPlanFile(stdin io.Reader, file string) ([]byte, error) {
	var (
		raw []byte
		err error
	)
	if file == "-" {
		raw, err = io.ReadAll(stdin)
	} else {
		raw, err = os.ReadFile(file)
	}
	if err != nil {
		return nil, fmt.Errorf("read plan: %w", err)
	}
	return raw, nil
}

// planPutBody checks the plan is a JSON object and fills projectId and
// orchestratorSessionId from the session environment when the plan omits them.
func planPutBody(raw []byte) (map[string]json.RawMessage, error) {
	var body map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&body); err != nil || body == nil {
		return nil, usageError{errors.New("usage: the plan must be a JSON object")}
	}
	if dec.More() {
		return nil, usageError{errors.New("usage: the plan must be a single JSON object")}
	}
	for key, env := range map[string]string{"projectId": "DELEGIENT_PROJECT_ID", "orchestratorSessionId": "DELEGIENT_SESSION_ID"} {
		if v, ok := jsonString(body[key]); ok && v != "" {
			continue
		}
		if val := strings.TrimSpace(os.Getenv(env)); val != "" {
			enc, _ := json.Marshal(val)
			body[key] = enc
		}
	}
	return body, nil
}

func jsonString(raw json.RawMessage) (string, bool) {
	var s string
	if len(raw) == 0 || json.Unmarshal(raw, &s) != nil {
		return "", false
	}
	return strings.TrimSpace(s), true
}
