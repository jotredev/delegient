package workflow

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

const fullBody = `## Goal
Registrar el plan.

## Context
Parte de #19.
Depends on #20

## May touch
- backend/internal/cli/workflow.go
- backend/internal/cli/

## Must not touch
- frontend/ — lo hace #34

## Acceptance criteria
- El comando envía el plan — checked by: test del CLI
- Los errores se muestran — checked by: test con 400

## Delivery
- PR a la rama del issue
- Descripción en español
`

func TestParseBriefSections(t *testing.T) {
	tests := []struct {
		name string
		body string
		want briefSections
	}{
		{"empty body", "", briefSections{}},
		{"no headings keeps everything absent", "Just prose.\n- a bullet\n", briefSections{}},
		{"complete", fullBody, briefSections{
			Goal:         "Registrar el plan.",
			Context:      "Parte de #19.\nDepends on #20",
			MayTouch:     []string{"backend/internal/cli/workflow.go", "backend/internal/cli/"},
			MustNotTouch: []string{"frontend/ — lo hace #34"},
			Criteria: []sectionCriterion{
				{"El comando envía el plan", "test del CLI"},
				{"Los errores se muestran", "test con 400"},
			},
			Delivery: []string{"PR a la rama del issue", "Descripción en español"},
		}},
		{"incomplete: only goal and delivery", "## Goal\nx\n\n## Delivery\n- y\n", briefSections{Goal: "x", Delivery: []string{"y"}}},
		{"empty sections stay absent", "## Goal\n\n## May touch\n\n## Delivery\n   \n", briefSections{}},
		{"reordered", "## Delivery\n- d\n## Goal\ng\n## Acceptance criteria\n- c — checked by: h\n", briefSections{
			Goal: "g", Delivery: []string{"d"}, Criteria: []sectionCriterion{{"c", "h"}}}},
		{"case, level three, trailing spaces and closing hashes", "### GOAL   \ng\n### may TOUCH ##\n* a\n", briefSections{Goal: "g", MayTouch: []string{"a"}}},
		{"CRLF", "## Goal\r\ng\r\n\r\n## Delivery\r\n- d\r\n", briefSections{Goal: "g", Delivery: []string{"d"}}},
		{"bullets dash star plus and numbered", "## May touch\n- a\n* b\n+ c\n1. d\n2) e\n", briefSections{MayTouch: []string{"a", "b", "c", "d", "e"}}},
		{"unknown sections are ignored and end the previous one", "## Goal\ng\n## Notes\nignore me\n## Delivery\n- d\n", briefSections{Goal: "g", Delivery: []string{"d"}}},
		{"level one and four headings do not count", "# Goal\nx\n#### Delivery\n- y\n", briefSections{}},
		{"continuation lines join their bullet", "## Delivery\n- first\n  more of first\n- second\n", briefSections{Delivery: []string{"first more of first", "second"}}},
		{"task checkboxes are dropped", "## Delivery\n- [ ] a\n- [x] b\n", briefSections{Delivery: []string{"a", "b"}}},
		{"first occurrence of a section wins", "## Goal\none\n## Goal\ntwo\n", briefSections{Goal: "one"}},
		{"headings inside a code fence are content", "## Context\n```\n## Goal\nnot a goal\n```\n", briefSections{Context: "```\n## Goal\nnot a goal\n```"}},
		{"criteria separators", "## Acceptance criteria\n- a - checked by: h1\n- b—checked by: h2\n- c — Checked By: h3\n- d\n- e — checked by:\n", briefSections{Criteria: []sectionCriterion{
			{"a", "h1"}, {"b", "h2"}, {"c", "h3"}, {"d", ""}, {"e", ""}}}},
		{"criterion without text is dropped", "## Acceptance criteria\n-  — checked by: x\n- ok\n", briefSections{Criteria: []sectionCriterion{{"ok", ""}}}},
		{"content in another language", "## Goal\n目的は計画を登録すること\n## Delivery\n- 成果物\n", briefSections{Goal: "目的は計画を登録すること", Delivery: []string{"成果物"}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseBriefSections(tc.body); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got  %#v\nwant %#v", got, tc.want)
			}
		})
	}
}

func TestParseBriefSectionsKeepsDependsOnUnderContext(t *testing.T) {
	got := parseBriefSections("## Goal\ng\n\n## Context\nDepends on #12\n\n## May touch\n- a\n")
	if !strings.Contains(got.Context, "Depends on #12") {
		t.Fatalf("context = %q, want the dependency line kept", got.Context)
	}
}

func TestBriefViewReadsSectionsFromBody(t *testing.T) {
	v := briefView(&domain.WorkflowNodeBrief{Body: fullBody})
	if v.Body != fullBody {
		t.Fatal("body must stay exactly as sent")
	}
	if v.Goal != "Registrar el plan." || len(v.MustNotTouch) != 1 || len(v.Delivery) != 2 {
		t.Fatalf("sections = %+v", v)
	}
	if len(v.Criteria) != 2 || v.Criteria[0].Text != "El comando envía el plan" || v.Criteria[0].HowChecked != "test del CLI" || v.Criteria[0].Status != "" {
		t.Fatalf("criteria = %+v", v.Criteria)
	}
	if !reflect.DeepEqual(v.PlannedFiles, v.MayTouch) || len(v.PlannedFiles) != 2 {
		t.Fatalf("plannedFiles = %v, want the May touch items", v.PlannedFiles)
	}
}

func TestBriefViewExplicitCriteriaAndFilesWin(t *testing.T) {
	v := briefView(&domain.WorkflowNodeBrief{
		Body:         fullBody,
		Criteria:     []domain.WorkflowCriterion{{Text: "mine", HowChecked: "x", Status: domain.CriterionMet}},
		PlannedFiles: []string{"explicit.go"},
	})
	if len(v.Criteria) != 1 || v.Criteria[0].Text != "mine" || v.Criteria[0].Status != "met" {
		t.Fatalf("criteria = %+v", v.Criteria)
	}
	if !reflect.DeepEqual(v.PlannedFiles, []string{"explicit.go"}) {
		t.Fatalf("plannedFiles = %v", v.PlannedFiles)
	}
	if len(v.MayTouch) != 2 {
		t.Fatalf("mayTouch must still be exposed: %v", v.MayTouch)
	}
}

func TestBriefViewJSONOmitsAbsentSections(t *testing.T) {
	raw, err := json.Marshal(briefView(&domain.WorkflowNodeBrief{Body: "plain text, no headings"}))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(raw), `{"body":"plain text, no headings","criteria":[],"plannedFiles":[]}`; got != want {
		t.Fatalf("json = %s, want %s", got, want)
	}
	raw, _ = json.Marshal(briefView(&domain.WorkflowNodeBrief{Body: "## Goal\ng\n"}))
	if got, want := string(raw), `{"body":"## Goal\ng\n","criteria":[],"plannedFiles":[],"goal":"g"}`; got != want {
		t.Fatalf("json = %s, want %s", got, want)
	}
}
