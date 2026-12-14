package cli

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// queuedSpawn is a worker spawn waiting in a project's queue.
type queuedSpawn struct {
	ID          int64  `json:"id"`
	IssueNumber int    `json:"issueNumber,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	Reason      string `json:"reason"`
	WaitingOn   []int  `json:"waitingOn"`
	Position    int    `json:"position"`
	Active      int    `json:"active"`
	Limit       *int   `json:"limit"`
}

type workerQueue struct {
	Active  int           `json:"active"`
	Limit   *int          `json:"limit"`
	Entries []queuedSpawn `json:"entries"`
}

func issueList(numbers []int) string {
	parts := make([]string, 0, len(numbers))
	for _, n := range numbers {
		parts = append(parts, "#"+strconv.Itoa(n))
	}
	return strings.Join(parts, ", ")
}

// writeQueuedSpawn tells the agent why its spawn waits. The daemon starts it on
// its own and tells the orchestrator when it does.
func writeQueuedSpawn(out io.Writer, q queuedSpawn) error {
	if q.Reason == "dependencies" && len(q.WaitingOn) > 0 {
		_, err := fmt.Fprintf(out, "The task waits for %s to be merged into the issue branch; it is queued and starts on its own.\n", issueList(q.WaitingOn))
		return err
	}
	limit := "the project's"
	if q.Limit != nil {
		limit = strconv.Itoa(*q.Limit)
	}
	_, err := fmt.Fprintf(out, "Worker limit of %s reached; the task is queued and starts on its own when a place frees.\n", limit)
	return err
}

func newSpawnQueueCommand(ctx *commandContext) *cobra.Command {
	var project string
	cmd := &cobra.Command{
		Use:   "queue",
		Short: "List or remove worker spawns waiting in a project's queue",
		Args:  noArgs,
	}
	cmd.PersistentFlags().StringVar(&project, "project", "", "Project id (default: the current session's or directory's project)")
	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List the project's worker places and queued spawns",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := ctx.resolveSpawnProject(cmd.Context(), project)
			if err != nil {
				return err
			}
			var q workerQueue
			if err := ctx.getJSON(cmd.Context(), "projects/"+url.PathEscape(p.ID)+"/worker-queue", &q); err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			limit := "unlimited"
			if q.Limit != nil {
				limit = strconv.Itoa(*q.Limit)
			}
			if _, err := fmt.Fprintf(out, "%d of %s workers active, %d queued\n", q.Active, limit, len(q.Entries)); err != nil {
				return err
			}
			for _, e := range q.Entries {
				label := fmt.Sprintf("%q", e.DisplayName)
				if e.IssueNumber > 0 {
					label = "#" + strconv.Itoa(e.IssueNumber)
				}
				why := "waiting for a place"
				if e.Reason == "dependencies" && len(e.WaitingOn) > 0 {
					why = "waiting for " + issueList(e.WaitingOn)
				}
				if _, err := fmt.Fprintf(out, "%d  %s  %s\n", e.ID, label, why); err != nil {
					return err
				}
			}
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "remove <entry-id>",
		Short: "Remove a queued worker spawn so it never starts",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := strconv.ParseInt(strings.TrimSpace(args[0]), 10, 64)
			if err != nil || id <= 0 {
				return usageError{fmt.Errorf("entry id must be a positive number")}
			}
			p, err := ctx.resolveSpawnProject(cmd.Context(), project)
			if err != nil {
				return err
			}
			path := "projects/" + url.PathEscape(p.ID) + "/worker-queue/" + strconv.FormatInt(id, 10)
			if by := strings.TrimSpace(os.Getenv("DELEGIENT_SESSION_ID")); by != "" {
				path += "?by=" + url.QueryEscape(by)
			}
			if err := ctx.deleteJSON(cmd.Context(), path, nil); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "removed queued task %d\n", id)
			return err
		},
	})
	return cmd
}
