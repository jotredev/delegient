package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

var _ ports.SCMPRFilesReader = (*Provider)(nil)

const (
	prFilesPageSize = 100
	// prFilesMaxPages bounds one read: 300 files is far more than a person
	// reviews in a panel, and each page is one API call.
	prFilesMaxPages = 3
)

// PullRequestFiles lists the changed files of a pull request, with GitHub's
// own patch for each, through the "list pull request files" endpoint. It is a
// read-only call that goes through the same client and credentials as every
// other pull request read.
func (p *Provider) PullRequestFiles(ctx context.Context, ref ports.SCMPRRef) (ports.SCMPRFiles, error) {
	if p == nil || p.client == nil {
		return ports.SCMPRFiles{}, fmt.Errorf("github scm: pull request files provider is not configured")
	}
	if ref.Number <= 0 || strings.TrimSpace(ref.Repo.Owner) == "" || strings.TrimSpace(ref.Repo.Name) == "" {
		return ports.SCMPRFiles{}, fmt.Errorf("github scm: invalid pull request reference")
	}
	var out ports.SCMPRFiles
	for page := 1; page <= prFilesMaxPages; page++ {
		resp, err := p.client.doREST(ctx, http.MethodGet,
			repoPath(ref.Repo.Owner, ref.Repo.Name, "pulls", strconv.Itoa(ref.Number), "files"),
			url.Values{"per_page": {strconv.Itoa(prFilesPageSize)}, "page": {strconv.Itoa(page)}}, nil)
		if err != nil {
			if resp.StatusCode == http.StatusNotFound || errors.Is(err, ports.ErrSCMNotFound) {
				return ports.SCMPRFiles{}, fmt.Errorf("%w: %w", ports.ErrSCMNotFound, err)
			}
			return ports.SCMPRFiles{}, fmt.Errorf("github scm: list pull request files: %w", err)
		}
		var rows []struct {
			Filename         string `json:"filename"`
			PreviousFilename string `json:"previous_filename"`
			Status           string `json:"status"`
			Additions        int    `json:"additions"`
			Deletions        int    `json:"deletions"`
			Changes          int    `json:"changes"`
			Patch            string `json:"patch"`
		}
		if err := json.Unmarshal(resp.Body, &rows); err != nil {
			return ports.SCMPRFiles{}, fmt.Errorf("github scm: decode pull request files: %w", err)
		}
		for _, row := range rows {
			out.Files = append(out.Files, ports.SCMPRFile{
				Path:         row.Filename,
				PreviousPath: row.PreviousFilename,
				Status:       prFileStatus(row.Status),
				Additions:    row.Additions,
				Deletions:    row.Deletions,
				Patch:        row.Patch,
				PatchOmitted: row.Patch == "" && row.Changes > 0,
			})
		}
		if len(rows) < prFilesPageSize {
			return out, nil
		}
	}
	// A full last page: there may be more files than were read.
	out.Truncated = true
	return out, nil
}

// prFileStatus maps GitHub's file status onto the four the panels know.
func prFileStatus(status string) string {
	switch status {
	case "added", "copied":
		return "added"
	case "removed":
		return "deleted"
	case "renamed":
		return "renamed"
	default:
		return "modified"
	}
}
