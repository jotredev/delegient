package controllers_test

import (
	"net/http"
	"testing"

	prsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/pr"
)

const pinBody = `{"prUrl":"` + prURLForTests + `","expectedHeadSha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`

func TestPRsMergeSub_PassesRequestAndReturnsMergeCommitMethod(t *testing.T) {
	svc := &fakePRService{}
	srv := newPRTestServer(t, svc)
	resp, status, _ := doRequest(t, srv, "POST", "/api/v1/prs/42/merge-sub", pinBody)
	if status != http.StatusOK {
		t.Fatalf("status = %d body=%s", status, resp)
	}
	want := prsvc.SubPRMergeRequest{PRID: "42", PRURL: prURLForTests, ExpectedHeadSHA: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	if svc.subMergeReq != want {
		t.Fatalf("request = %#v", svc.subMergeReq)
	}
}

func TestPRsMergeSub_MapsSentinelsToCodes(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{prsvc.ErrPRDefaultBranchForbidden, http.StatusForbidden, "ORCHESTRATOR_DEFAULT_BRANCH_FORBIDDEN"},
		{prsvc.ErrSubPRNotOrchestrator, http.StatusForbidden, "SUB_PR_NOT_ORCHESTRATOR"},
		{prsvc.ErrSubPRAutoMergeOff, http.StatusConflict, "SUB_PR_AUTO_MERGE_OFF"},
		{prsvc.ErrSubPRNoChecks, http.StatusConflict, "SUB_PR_NO_CHECKS"},
		{prsvc.ErrSubPRNotReady, http.StatusConflict, "SUB_PR_NOT_READY"},
		{prsvc.ErrSubPRBaseNotIssueBranch, http.StatusBadRequest, "SUB_PR_BASE_NOT_ISSUE_BRANCH"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			srv := newPRTestServer(t, &fakePRService{subMergeErr: tc.err})
			resp, status, _ := doRequest(t, srv, "POST", "/api/v1/prs/42/merge-sub", pinBody)
			assertErrorCode(t, resp, status, tc.status, tc.code)
		})
	}
}

func TestPRsMergeSubAndSync_RequireURLAndHead(t *testing.T) {
	for _, path := range []string{"/api/v1/prs/42/merge-sub", "/api/v1/prs/42/sync"} {
		srv := newPRTestServer(t, &fakePRService{})
		resp, status, _ := doRequest(t, srv, "POST", path, `{"prUrl":"`+prURLForTests+`"}`)
		assertErrorCode(t, resp, status, http.StatusBadRequest, "INVALID_PR")
		resp, status, _ = doRequest(t, srv, "POST", path, `{`)
		assertErrorCode(t, resp, status, http.StatusBadRequest, "INVALID_JSON")
		resp, status, _ = doRequest(t, srv, "POST", "/api/v1/prs/abc"+path[len("/api/v1/prs/42"):], pinBody)
		assertErrorCode(t, resp, status, http.StatusBadRequest, "INVALID_PR")
	}
}

func TestPRsSync_PassesRequestAndMapsSentinels(t *testing.T) {
	svc := &fakePRService{}
	srv := newPRTestServer(t, svc)
	resp, status, _ := doRequest(t, srv, "POST", "/api/v1/prs/42/sync", pinBody)
	if status != http.StatusOK {
		t.Fatalf("status = %d body=%s", status, resp)
	}
	if svc.syncReq.PRID != "42" || svc.syncReq.PRURL != prURLForTests {
		t.Fatalf("request = %#v", svc.syncReq)
	}
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{prsvc.ErrSyncConflicts, http.StatusConflict, "SYNC_CONFLICTS"},
		{prsvc.ErrSyncSubPRsPending, http.StatusConflict, "SYNC_SUBPRS_PENDING"},
		{prsvc.ErrSyncNotFinalPR, http.StatusBadRequest, "SYNC_NOT_FINAL_PR"},
		{prsvc.ErrSubPRNotOrchestrator, http.StatusForbidden, "SUB_PR_NOT_ORCHESTRATOR"},
	} {
		srv := newPRTestServer(t, &fakePRService{syncErr: tc.err})
		resp, status, _ := doRequest(t, srv, "POST", "/api/v1/prs/42/sync", pinBody)
		assertErrorCode(t, resp, status, tc.status, tc.code)
	}
}
