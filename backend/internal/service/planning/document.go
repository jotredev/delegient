package planning

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// stillToDecide is the heading of the pending-questions section, by language.
var stillToDecide = map[string]string{
	"de":    "Noch zu entscheiden",
	"en":    "Still to decide",
	"es":    "Falta decidir",
	"fr":    "Reste à décider",
	"ja":    "未決定のこと",
	"ko":    "아직 결정할 것",
	"pt-BR": "Falta decidir",
	"ru":    "Осталось решить",
	"tr":    "Karar bekleyenler",
	"zh-CN": "待决定",
}

func stillToDecideHeading(locale string) string {
	if h, ok := stillToDecide[locale]; ok {
		return h
	}
	base, _, _ := strings.Cut(locale, "-")
	if h, ok := stillToDecide[base]; ok {
		return h
	}
	return stillToDecide["en"]
}

// composeDocument is the document a person reads and downloads: the stored body
// with the pending questions in it. They go before the closing section (how we
// will know it works) when the body has one, and at the end otherwise.
func composeDocument(idea domain.PlanningIdea, questions []domain.PlanningQuestion) string {
	var section strings.Builder
	for _, q := range questions {
		if !q.Pending() {
			continue
		}
		if section.Len() == 0 {
			section.WriteString("## " + stillToDecideHeading(idea.Locale) + "\n\n")
		}
		section.WriteString("- " + oneLine(q.Text) + "\n")
		for _, option := range q.Options {
			section.WriteString("  - " + oneLine(option) + "\n")
		}
	}
	body := strings.TrimRight(idea.Body, "\n")
	if section.Len() == 0 {
		if body == "" {
			return ""
		}
		return body + "\n"
	}
	if body == "" {
		return section.String()
	}
	if at, ok := lastSection(body); ok {
		return body[:at] + section.String() + "\n" + body[at:] + "\n"
	}
	return body + "\n\n" + section.String()
}

// lastSection finds where the last second-level heading starts, when there is
// more than one. Headings inside code fences do not count.
func lastSection(body string) (int, bool) {
	var fence string
	offset, last, count := 0, 0, 0
	for _, line := range strings.SplitAfter(body, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case fence != "":
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
		case strings.HasPrefix(trimmed, "```"):
			fence = "```"
		case strings.HasPrefix(trimmed, "~~~"):
			fence = "~~~"
		case strings.HasPrefix(line, "## "):
			last = offset
			count++
		}
		offset += len(line)
	}
	return last, count > 1
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// FilePath is the Markdown file of an idea under the data directory.
func FilePath(dataDir string, projectID domain.ProjectID, ideaID string) string {
	return filepath.Join(dataDir, "planning", "ideas", filepath.Base(string(projectID)), filepath.Base(ideaID)+".md")
}

// writeFile mirrors an idea's document to its file. The database is the record,
// so a failed write is logged and the next change writes it again.
func (s *Service) writeFile(ctx context.Context, ideaID string) {
	if s.dataDir == "" {
		return
	}
	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	ctx = context.WithoutCancel(ctx)
	idea, err := s.store.GetPlanningIdea(ctx, ideaID)
	if err != nil {
		s.log.Warn("planning: write idea file", "idea", ideaID, "error", err)
		return
	}
	questions, err := s.store.ListPlanningQuestions(ctx, ideaID)
	if err != nil {
		s.log.Warn("planning: write idea file", "idea", ideaID, "error", err)
		return
	}
	if err := atomicWrite(FilePath(s.dataDir, idea.ProjectID, idea.ID), composeDocument(idea, questions)); err != nil {
		s.log.Warn("planning: write idea file", "idea", ideaID, "error", err)
	}
}

func atomicWrite(path, content string) (err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".idea-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func (s *Service) removeFile(idea domain.PlanningIdea) {
	if s.dataDir == "" {
		return
	}
	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	if err := os.Remove(FilePath(s.dataDir, idea.ProjectID, idea.ID)); err != nil && !os.IsNotExist(err) {
		s.log.Warn("planning: remove idea file", "idea", idea.ID, "error", err)
	}
}

func (s *Service) removeProjectFiles(projectID domain.ProjectID) {
	if s.dataDir == "" || projectID == "" {
		return
	}
	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	if err := os.RemoveAll(filepath.Join(s.dataDir, "planning", "ideas", filepath.Base(string(projectID)))); err != nil {
		s.log.Warn("planning: remove project idea files", "project", projectID, "error", err)
	}
}
