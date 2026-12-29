package cli

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/spf13/cobra"
)

// prPinRequest mirrors the daemon's sub-PR merge and sync request.
type prPinRequest struct {
	PRURL           string `json:"prUrl"`
	ExpectedHeadSHA string `json:"expectedHeadSha"`
}

// syncPRResponse is the part of the merge-sub and sync responses the CLI prints.
type syncPRResponse struct {
	OK       bool `json:"ok"`
	PRNumber int  `json:"prNumber"`
}

// pinnedPRArgs reads the pull request number and the --url and
// --expected-head-sha flags the sub-PR commands share.
func pinnedPRArgs(arg, prURL, expectedHeadSHA string) (string, prPinRequest, error) {
	prNumber, err := normalizePRNumber(arg)
	if err != nil {
		return "", prPinRequest{}, err
	}
	req := prPinRequest{PRURL: strings.TrimSpace(prURL), ExpectedHeadSHA: strings.TrimSpace(expectedHeadSHA)}
	if req.PRURL == "" || req.ExpectedHeadSHA == "" {
		return "", prPinRequest{}, usageError{errors.New("usage: --url and --expected-head-sha are required")}
	}
	return prNumber, req, nil
}

// pinnedPRCommand describes one sub-PR command: both post the pinned PR to a
// daemon route and print one line with the PR number the daemon reports.
type pinnedPRCommand struct {
	use, short, long string
	route            string // appended to prs/<number>/
	urlHelp, shaHelp string
	done             string // format with the PR number
}

func newPinnedPRCommand(ctx *commandContext, spec pinnedPRCommand) *cobra.Command {
	var prURL, expectedHeadSHA string
	cmd := &cobra.Command{
		Use:   spec.use,
		Short: spec.short,
		Long:  spec.long,
		Args:  usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			prNumber, req, err := pinnedPRArgs(args[0], prURL, expectedHeadSHA)
			if err != nil {
				return err
			}
			var res syncPRResponse
			if err := ctx.postJSON(cmd.Context(), "prs/"+url.PathEscape(prNumber)+"/"+spec.route, req, &res); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), spec.done+"\n", res.PRNumber)
			return err
		},
	}
	cmd.Flags().StringVar(&prURL, "url", "", spec.urlHelp)
	cmd.Flags().StringVar(&expectedHeadSHA, "expected-head-sha", "", spec.shaHelp)
	return cmd
}

func newPRMergeSubCommand(ctx *commandContext) *cobra.Command {
	return newPinnedPRCommand(ctx, pinnedPRCommand{
		use:   "merge-sub <pr-number>",
		short: "Merge a worker's sub-PR into its issue branch (orchestrators only)",
		long: "Merge a worker's sub-PR into its issue branch with a merge commit. Only an orchestrator session may run it, " +
			"and the daemon merges only when CI ran and passed at the exact head, there are no conflicts and no review " +
			"of the sub-PR is running or asked for changes on that head. A part of a workflow plan needs no review of its own; any other sub-PR also needs an approval. It never merges into the default branch. When no check ran, the daemon refuses " +
			"(SUB_PR_NO_CHECKS) and a person must merge the sub-PR. Both --url and --expected-head-sha are required.",
		route:   "merge-sub",
		urlHelp: "Full URL of the tracked sub-PR (required)",
		shaHelp: "Head commit SHA of the sub-PR that CI checked (required)",
		done:    "merged sub-PR #%d into its issue branch with a merge commit",
	})
}

func newPRSyncCommand(ctx *commandContext) *cobra.Command {
	return newPinnedPRCommand(ctx, pinnedPRCommand{
		use:   "sync <pr-number>",
		short: "Merge the default branch into a final PR's issue branch (orchestrators only)",
		long: "Bring the issue branch of a final PR (the one that targets the default branch) up to date by merging the " +
			"default branch into it. It never rebases. The daemon refuses while ready sub-PRs still target the issue " +
			"branch (SYNC_SUBPRS_PENDING) and reports conflicts as SYNC_CONFLICTS, which a sync worker must resolve. " +
			"Both --url and --expected-head-sha are required.",
		route:   "sync",
		urlHelp: "Full URL of the final pull request (required)",
		shaHelp: "Current head commit SHA of the final pull request (required)",
		done:    "merged the default branch into the branch of PR #%d",
	})
}
