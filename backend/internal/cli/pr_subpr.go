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

func newPRMergeSubCommand(ctx *commandContext) *cobra.Command {
	var prURL, expectedHeadSHA string
	cmd := &cobra.Command{
		Use:   "merge-sub <pr-number>",
		Short: "Merge a worker's sub-PR into its issue branch (orchestrators only)",
		Long: "Merge a worker's sub-PR into its issue branch with a merge commit. Only an orchestrator session may run it, " +
			"and the daemon merges only when CI ran and passed at the exact head, the reviewer approved that head, and " +
			"there are no conflicts. It never merges into the default branch. When no check ran, the daemon refuses " +
			"(SUB_PR_NO_CHECKS) and a person must merge the sub-PR. Both --url and --expected-head-sha are required.",
		Args: usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			prNumber, req, err := pinnedPRArgs(args[0], prURL, expectedHeadSHA)
			if err != nil {
				return err
			}
			var res mergePRResponse
			if err := ctx.postJSON(cmd.Context(), "prs/"+url.PathEscape(prNumber)+"/merge-sub", req, &res); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "merged sub-PR #%d into its issue branch with a merge commit\n", res.PRNumber)
			return err
		},
	}
	cmd.Flags().StringVar(&prURL, "url", "", "Full URL of the tracked sub-PR (required)")
	cmd.Flags().StringVar(&expectedHeadSHA, "expected-head-sha", "", "Head commit SHA of the sub-PR that CI and the reviewer checked (required)")
	return cmd
}

func newPRSyncCommand(ctx *commandContext) *cobra.Command {
	var prURL, expectedHeadSHA string
	cmd := &cobra.Command{
		Use:   "sync <pr-number>",
		Short: "Merge the default branch into a final PR's issue branch (orchestrators only)",
		Long: "Bring the issue branch of a final PR (the one that targets the default branch) up to date by merging the " +
			"default branch into it. It never rebases. The daemon refuses while ready sub-PRs still target the issue " +
			"branch (SYNC_SUBPRS_PENDING) and reports conflicts as SYNC_CONFLICTS, which a sync worker must resolve. " +
			"Both --url and --expected-head-sha are required.",
		Args: usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			prNumber, req, err := pinnedPRArgs(args[0], prURL, expectedHeadSHA)
			if err != nil {
				return err
			}
			var res syncPRResponse
			if err := ctx.postJSON(cmd.Context(), "prs/"+url.PathEscape(prNumber)+"/sync", req, &res); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "merged the default branch into the branch of PR #%d\n", res.PRNumber)
			return err
		},
	}
	cmd.Flags().StringVar(&prURL, "url", "", "Full URL of the final pull request (required)")
	cmd.Flags().StringVar(&expectedHeadSHA, "expected-head-sha", "", "Current head commit SHA of the final pull request (required)")
	return cmd
}
