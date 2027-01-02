package domain

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Workflow plan errors. The service layer maps them to API error codes.
var (
	// ErrWorkflowPlanNotFound means no plan matches the lookup.
	ErrWorkflowPlanNotFound = errors.New("domain: workflow plan not found")
	// ErrWorkflowPlanInvalid means a submitted plan breaks a structural rule.
	ErrWorkflowPlanInvalid = errors.New("domain: workflow plan invalid")
	// ErrWorkflowNodeInUse means a plan update would remove a node that already
	// has a worker bound or recorded time.
	ErrWorkflowNodeInUse = errors.New("domain: workflow node in use")
)

// MaxWorkflowPlanNodes bounds the size of one submitted plan.
const MaxWorkflowPlanNodes = 200

// WorkflowPlanID identifies a workflow plan.
type WorkflowPlanID string

// WorkflowNodeID identifies one node of a workflow plan.
type WorkflowNodeID string

// WorkflowNodeKind is what a plan node represents.
type WorkflowNodeKind string

// Node kinds.
const (
	WorkflowNodeWorker WorkflowNodeKind = "worker"
	WorkflowNodeSync   WorkflowNodeKind = "sync"
	WorkflowNodeE2E    WorkflowNodeKind = "e2e"
)

// Valid reports whether k is a known node kind.
func (k WorkflowNodeKind) Valid() bool {
	return k == WorkflowNodeWorker || k == WorkflowNodeSync || k == WorkflowNodeE2E
}

// RunsWorker reports whether a node of this kind is done by a worker session
// with a sub-PR and a reviewer. Worker and end-to-end test nodes are; the sync
// node is not.
func (k WorkflowNodeKind) RunsWorker() bool {
	return k == WorkflowNodeWorker || k == WorkflowNodeE2E
}

// WorkflowPlanStatus is the orchestrator-declared stage of a plan.
type WorkflowPlanStatus string

// Plan statuses.
const (
	WorkflowPlanPlanning   WorkflowPlanStatus = "planning"
	WorkflowPlanRunning    WorkflowPlanStatus = "running"
	WorkflowPlanSyncing    WorkflowPlanStatus = "syncing"
	WorkflowPlanReady      WorkflowPlanStatus = "ready"
	WorkflowPlanIntegrated WorkflowPlanStatus = "integrated"
	WorkflowPlanAbandoned  WorkflowPlanStatus = "abandoned"
)

// Valid reports whether s is a known plan status.
func (s WorkflowPlanStatus) Valid() bool {
	switch s {
	case WorkflowPlanPlanning, WorkflowPlanRunning, WorkflowPlanSyncing, WorkflowPlanReady, WorkflowPlanIntegrated, WorkflowPlanAbandoned:
		return true
	}
	return false
}

// WorkflowPlan is one orchestrator plan for a parent issue.
type WorkflowPlan struct {
	ID                    WorkflowPlanID
	ProjectID             ProjectID
	OrchestratorSessionID SessionID
	IssueNumber           int
	IssueURL              string
	IssueTitle            string
	IssueBranch           string
	DefaultBranch         string
	FinalPRURL            string
	Status                WorkflowPlanStatus
	EstimateSeconds       *int64
	StartedAt             *time.Time
	FinishedAt            *time.Time
	CreatedAt             time.Time
	UpdatedAt             time.Time
	Nodes                 []WorkflowNode
}

// WorkflowNode is one sub-issue (or sync/e2e step) of a plan.
type WorkflowNode struct {
	ID              WorkflowNodeID
	PlanID          WorkflowPlanID
	Kind            WorkflowNodeKind
	Position        int
	SubIssueNumber  int
	SubIssueURL     string
	SubIssueTitle   string
	Branch          string
	WorkerSessionID SessionID
	EstimateSeconds *int64
	// Fingerprint is an opaque change detector written by the tracker. It is
	// never a status.
	Fingerprint string
	// DependsOn lists the node IDs this node waits for, ordered by position.
	DependsOn []WorkflowNodeID
	// Brief is what the orchestrator reported about the sub-issue (body,
	// criteria, planned files); nil when it reported none.
	Brief *WorkflowNodeBrief
	// PlannedAgent, PlannedModel and PlannedEffort are what the orchestrator
	// planned for the node. They are shown only until a worker is bound.
	PlannedAgent  string
	PlannedModel  string
	PlannedEffort string
	// AddedByDelegient marks a correction sub-issue the daemon opened itself: a
	// later replacement of the plan keeps it.
	AddedByDelegient bool
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// WorkflowPlanInput is a full replacement of a plan's definition.
type WorkflowPlanInput struct {
	ProjectID             ProjectID
	OrchestratorSessionID SessionID
	IssueNumber           int
	IssueURL              string
	IssueTitle            string
	IssueBranch           string
	DefaultBranch         string
	FinalPRURL            string
	Status                WorkflowPlanStatus
	EstimateSeconds       *int64
	Nodes                 []WorkflowNodeInput
}

// WorkflowNodeInput is one submitted node. Dependencies are keyed by sub-issue
// number.
type WorkflowNodeInput struct {
	Kind            WorkflowNodeKind
	SubIssueNumber  int
	SubIssueURL     string
	SubIssueTitle   string
	Branch          string
	EstimateSeconds *int64
	DependsOn       []int
	// Brief replaces the stored brief when non-nil; nil keeps it.
	Brief *WorkflowNodeBrief
	// PlannedAgent, PlannedModel and PlannedEffort replace the stored planned
	// values when any is set; all empty keeps them.
	PlannedAgent  string
	PlannedModel  string
	PlannedEffort string
}

// CriterionStatus is the result the orchestrator recorded for one acceptance
// criterion. Empty means no result was reported.
type CriterionStatus string

// Criterion statuses.
const (
	CriterionPending CriterionStatus = "pending"
	CriterionMet     CriterionStatus = "met"
	CriterionUnmet   CriterionStatus = "unmet"
)

// Valid reports whether s is empty or a known status.
func (s CriterionStatus) Valid() bool {
	switch s {
	case "", CriterionPending, CriterionMet, CriterionUnmet:
		return true
	}
	return false
}

// WorkflowCriterion is one acceptance criterion of a sub-issue.
type WorkflowCriterion struct {
	Text string `json:"text"`
	// HowChecked says how the criterion is verified, when the orchestrator said.
	HowChecked string          `json:"howChecked,omitempty"`
	Status     CriterionStatus `json:"status,omitempty"`
}

// WorkflowNodeBrief is the sub-issue content a node carries.
type WorkflowNodeBrief struct {
	Body         string
	Criteria     []WorkflowCriterion
	PlannedFiles []string
}

// Limits on a submitted brief.
const (
	MaxBriefBodyBytes    = 64 << 10
	MaxBriefCriteria     = 100
	MaxBriefPlannedFiles = 500
)

// ValidateWorkflowPlanInput checks the structural rules of a submitted plan:
// known kinds and status, non-negative estimates, unique sub-issue numbers,
// known dependency keys, no self dependency, no cycle, at most one sync node.
// Every failure wraps ErrWorkflowPlanInvalid.
func ValidateWorkflowPlanInput(in WorkflowPlanInput) error {
	bad := func(format string, args ...any) error {
		return fmt.Errorf("%w: %s", ErrWorkflowPlanInvalid, fmt.Sprintf(format, args...))
	}
	if in.ProjectID == "" {
		return bad("project is required")
	}
	if in.IssueNumber <= 0 {
		return bad("issue number must be positive")
	}
	if in.Status != "" && !in.Status.Valid() {
		return bad("unknown plan status %q", in.Status)
	}
	if in.EstimateSeconds != nil && *in.EstimateSeconds < 0 {
		return bad("estimate must not be negative")
	}
	if len(in.Nodes) > MaxWorkflowPlanNodes {
		return bad("at most %d nodes", MaxWorkflowPlanNodes)
	}
	index := make(map[int]int, len(in.Nodes))
	syncNodes := 0
	for i, n := range in.Nodes {
		if err := validateBrief(n.Brief); err != nil {
			return bad("node %d: %v", n.SubIssueNumber, err)
		}
		if !n.Kind.Valid() {
			return bad("node %d has unknown kind %q", n.SubIssueNumber, n.Kind)
		}
		if n.SubIssueNumber <= 0 {
			return bad("node %d: sub-issue number must be positive", i)
		}
		if _, dup := index[n.SubIssueNumber]; dup {
			return bad("duplicate sub-issue number %d", n.SubIssueNumber)
		}
		if n.EstimateSeconds != nil && *n.EstimateSeconds < 0 {
			return bad("node %d: estimate must not be negative", n.SubIssueNumber)
		}
		if n.Kind == WorkflowNodeSync {
			syncNodes++
		}
		index[n.SubIssueNumber] = i
	}
	if syncNodes > 1 {
		return bad("at most one sync node")
	}
	for _, n := range in.Nodes {
		for _, dep := range n.DependsOn {
			if dep == n.SubIssueNumber {
				return bad("node %d depends on itself", dep)
			}
			if _, ok := index[dep]; !ok {
				return bad("node %d depends on unknown node %d", n.SubIssueNumber, dep)
			}
		}
	}
	// Cycle detection: recursive three-colour DFS (plans are capped at 200 nodes).
	const (
		white = iota
		grey
		black
	)
	colour := make(map[int]int, len(in.Nodes))
	var visit func(num int) bool
	visit = func(num int) bool {
		colour[num] = grey
		for _, dep := range in.Nodes[index[num]].DependsOn {
			switch colour[dep] {
			case grey:
				return true
			case white:
				if visit(dep) {
					return true
				}
			}
		}
		colour[num] = black
		return false
	}
	for _, n := range in.Nodes {
		if colour[n.SubIssueNumber] == white && visit(n.SubIssueNumber) {
			return bad("dependency cycle through node %d", n.SubIssueNumber)
		}
	}
	return nil
}

// ParseIssueNumber extracts the numeric issue id from "41", "#41" or an issue
// URL ending in /41.
func ParseIssueNumber(id IssueID) (int, bool) {
	s := strings.TrimSpace(string(id))
	s = strings.TrimRight(s, "/")
	if i := strings.LastIndexAny(s, "/#"); i >= 0 {
		s = s[i+1:]
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func validateBrief(b *WorkflowNodeBrief) error {
	if b == nil {
		return nil
	}
	if len(b.Body) > MaxBriefBodyBytes {
		return fmt.Errorf("brief body over %d bytes", MaxBriefBodyBytes)
	}
	if len(b.Criteria) > MaxBriefCriteria {
		return fmt.Errorf("at most %d criteria", MaxBriefCriteria)
	}
	for _, c := range b.Criteria {
		if strings.TrimSpace(c.Text) == "" {
			return errors.New("a criterion needs text")
		}
		if !c.Status.Valid() {
			return fmt.Errorf("unknown criterion status %q", c.Status)
		}
	}
	if len(b.PlannedFiles) > MaxBriefPlannedFiles {
		return fmt.Errorf("at most %d planned files", MaxBriefPlannedFiles)
	}
	return nil
}

// WorkflowIssueOwnedError refuses a plan write for an issue that another live
// orchestrator already plans.
type WorkflowIssueOwnedError struct {
	IssueNumber int
	Owner       SessionID
}

func (e *WorkflowIssueOwnedError) Error() string {
	return fmt.Sprintf("issue #%d is already planned by orchestrator %s", e.IssueNumber, e.Owner)
}
