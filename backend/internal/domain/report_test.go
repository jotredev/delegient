package domain

import (
	"strings"
	"testing"
	"time"
)

func TestReportDeliveryEnvelopeRoundTrip(t *testing.T) {
	message := WrapReportDelivery("report-batch:abc_123", "Reports since your previous turn:\ncomplete")
	if got, ok := ReportDeliveryID(message); !ok || got != "report-batch:abc_123" {
		t.Fatalf("ReportDeliveryID() = %q, %v", got, ok)
	}
	for _, invalid := range []string{
		`<ao-report-delivery id="bad value">x`,
		`<ao-report-delivery id="bad\"value">x`,
		"ordinary prompt",
	} {
		if got, ok := ReportDeliveryID(invalid); ok {
			t.Fatalf("ReportDeliveryID(%q) = %q, true", invalid, got)
		}
	}
}

func TestValidateReportContent(t *testing.T) {
	pr := "https://github.com/owner/repo/pull/42"
	tests := []struct {
		name          string
		state         ReportState
		note, message string
		outputs       []ReportOutput
		wantErr       bool
	}{
		{name: "free form", message: strings.Repeat("界", 1000)},
		{name: "output only", outputs: []ReportOutput{{Kind: ReportOutputArtifact, Reference: "opaque://anything"}, {Kind: ReportOutputPRCreated, Reference: pr}, {Kind: ReportOutputPRReviewed, Reference: pr}}},
		{name: "state only", state: ReportCheckpoint, note: "checkpoint"},
		{name: "state and outputs", state: ReportDone, note: "finished", outputs: []ReportOutput{{Kind: ReportOutputArtifact, Reference: "result"}}},
		{name: "empty", wantErr: true},
		{name: "message with output", message: "message", outputs: []ReportOutput{{Kind: ReportOutputArtifact, Reference: "result"}}, wantErr: true},
		{name: "note without state", note: "note", outputs: []ReportOutput{{Kind: ReportOutputArtifact, Reference: "result"}}, wantErr: true},
		{name: "state missing note", state: ReportDone, wantErr: true},
		{name: "unknown state", state: "working", note: "note", wantErr: true},
		{name: "long message", message: strings.Repeat("x", 1001), wantErr: true},
		{name: "long note", state: ReportStuck, note: strings.Repeat("x", 1001), wantErr: true},
		{name: "empty artifact", outputs: []ReportOutput{{Kind: ReportOutputArtifact}}, wantErr: true},
		{name: "invalid created PR", outputs: []ReportOutput{{Kind: ReportOutputPRCreated, Reference: "https://example.com/o/r/pull/1"}}, wantErr: true},
		{name: "invalid reviewed PR", outputs: []ReportOutput{{Kind: ReportOutputPRReviewed, Reference: "git://github.com/o/r/pull/1"}}, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateReportContent(tc.state, tc.note, tc.message, tc.outputs)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestReportRecordValidatesSettlementDeadline(t *testing.T) {
	now := time.Date(2026, 9, 7, 1, 2, 3, 0, time.UTC)
	rec := ReportRecord{ID: "rpt_1", SessionID: "worker", ProjectID: "ao", State: ReportDone, Note: "done", CreatedAt: now, DeliveryState: ReportPending, AvailableAt: now.Add(ReportSettlementWindow), SettlementDeadline: now.Add(ReportSettlementWindow), RepeatCount: 1}
	if err := rec.Validate(); err != nil {
		t.Fatal(err)
	}
	rec.SettlementDeadline = time.Time{}
	if err := rec.Validate(); err == nil {
		t.Fatal("expected missing settlement deadline to fail")
	}
}

func TestIsCoordinationMessage(t *testing.T) {
	tests := []struct {
		message string
		want    bool
	}{
		{message: WrapReportDelivery("report-1", "worker finished"), want: true},
		{message: "  " + WrapSessionDelivery("send-1", "hello"), want: true},
		{message: `<ao-handoff-request id="1">`, want: true},
		{message: "Delegient transferred the previous agent's context in hidden system instructions. Continue.", want: true},
		{message: WrapReportDelivery("report-2", "worker finished") + "\nalso fix the login bug"},
		{message: "fix the login bug"},
		{message: "please mention <ao-handoff-request in the docs"},
		{message: ""},
	}
	for _, tt := range tests {
		if got := IsCoordinationMessage(tt.message); got != tt.want {
			t.Errorf("IsCoordinationMessage(%q) = %v, want %v", tt.message, got, tt.want)
		}
	}
}

func TestIsReportPending(t *testing.T) {
	base := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { v := base.Add(d); return &v }
	tests := []struct {
		name        string
		state       ReportState
		interaction *time.Time
		terminated  bool
		want        bool
	}{
		{"needs_input with no interaction", ReportNeedsInput, nil, false, true},
		{"stuck with no interaction", ReportStuck, nil, false, true},
		{"done is never pending", ReportDone, nil, false, false},
		{"checkpoint is never pending", ReportCheckpoint, nil, false, false},
		{"interaction after the report answers it", ReportNeedsInput, at(time.Minute), false, false},
		{"interaction before the report leaves it pending", ReportNeedsInput, at(-time.Minute), false, true},
		{"interaction at the same instant does not answer it", ReportStuck, at(0), false, true},
		{"zero interaction time is no interaction", ReportNeedsInput, &time.Time{}, false, true},
		{"terminated session has nothing pending", ReportNeedsInput, nil, true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := ReportRecord{State: tc.state, CreatedAt: base}
			if got := IsReportPending(rec, tc.interaction, tc.terminated); got != tc.want {
				t.Fatalf("IsReportPending = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNewPendingReportKeepsFirstLineTrimmed(t *testing.T) {
	created := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	got := NewPendingReport(ReportRecord{State: ReportStuck, Note: "  which branch?  \nsecond line", CreatedAt: created})
	if got.State != ReportStuck || got.Note != "which branch?" || !got.CreatedAt.Equal(created) {
		t.Fatalf("pending = %+v", got)
	}
	long := NewPendingReport(ReportRecord{State: ReportNeedsInput, Note: strings.Repeat("é", 200)})
	if n := len([]rune(long.Note)); n != 140 {
		t.Fatalf("note runes = %d, want 140", n)
	}
}
