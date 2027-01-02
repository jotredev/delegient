package controllers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAnAPICallerCannotUsePlanningsRequestIDs(t *testing.T) {
	for id, want := range map[string]bool{
		"": true, "draft-1": true, "planning-1": true, "my-planning:1": true,
		"planning:p:r1": false, "Planning:p:r1": false, "PLANNING:": false,
	} {
		if got := validClientRequestID(id); got != want {
			t.Errorf("validClientRequestID(%q) = %v, want %v", id, got, want)
		}
	}
}

func TestAForkCannotUsePlanningsRequestIDs(t *testing.T) {
	svc := &fakeForkService{enabled: true}
	rec := httptest.NewRecorder()
	forkRouter(svc).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/sessions/p-1/fork", strings.NewReader(`{"clientRequestId":" Planning:p:r1"}`)))
	if rec.Code != http.StatusBadRequest || len(svc.forked) != 0 {
		t.Fatalf("code = %d %s, forked %v", rec.Code, rec.Body, svc.forked)
	}
}
