package planning

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
)

// LaunchStore is what launching, creating issues and following ideas to done
// add to Store.
type LaunchStore interface {
	Store
	ListProjects(ctx context.Context) ([]domain.ProjectRecord, error)
	ListPRFactsForSession(ctx context.Context, id domain.SessionID) ([]domain.PRFacts, error)
	AddPlanningLaunch(ctx context.Context, launch domain.PlanningLaunch) error
	MarkPlanningLaunchIntegrated(ctx context.Context, id string, at time.Time) error
	GetSessionByClientRequestID(ctx context.Context, id string) (domain.SessionRecord, bool, error)
	GetPlanningLaunchWork(ctx context.Context, launchID string) (domain.PlanningLaunchWork, error)
	SavePlanningLaunchWork(ctx context.Context, launchID string, work domain.PlanningLaunchWork) error
	SetPlanningIdeaIssue(ctx context.Context, id string, issue domain.PlanningIssue, now time.Time) error
	SetPlanningIdeaIssueClosed(ctx context.Context, id string, closedAt *time.Time) error
	ClaimPlanningIdeaIssueRequest(ctx context.Context, id string, now time.Time) (bool, error)
	ReleasePlanningIdeaIssueRequest(ctx context.Context, id string) error
}

// LaunchSessions starts orchestrators and says where a project's issues live.
type LaunchSessions interface {
	SpawnOrchestrator(ctx context.Context, in sessionsvc.SpawnOrchestratorInput) (domain.Session, error)
	ProjectTrackerRepo(ctx context.Context, project domain.ProjectID) (domain.TrackerRepo, error)
}

// LaunchDeps are the launcher's collaborators. Tracker and PullRequests may be
// nil when the computer has no credentials for them.
type LaunchDeps struct {
	Store        LaunchStore
	Sessions     LaunchSessions
	Tracker      IssueTracker
	PullRequests PullRequests
	// Run runs background work; nil runs it in a new goroutine.
	Run func(func())
}

// Launcher is the planning service together with what takes an idea from the
// record to an issue or an orchestrator, and on to done.
type Launcher struct {
	*Service
	store    LaunchStore
	sessions LaunchSessions
	tracker  IssueTracker
	prs      PullRequests
	run      func(func())

	// launchMu and issueMu make a repeated request wait for the first one and
	// see what it did.
	launchMu sync.Mutex
	issueMu  sync.Mutex
	// sweepMu guards the completion ledger.
	sweepMu sync.Mutex

	checkedMu sync.Mutex
	checked   map[string]time.Time
}

// NewLauncher builds the launcher over the planning service.
func NewLauncher(svc *Service, deps LaunchDeps) *Launcher {
	l := &Launcher{
		Service: svc, store: deps.Store, sessions: deps.Sessions, tracker: deps.Tracker,
		prs: deps.PullRequests, run: deps.Run, checked: map[string]time.Time{},
	}
	if l.run == nil {
		l.run = func(fn func()) { go fn() }
	}
	return l
}

// LaunchInput names the ideas to take to one orchestrator. RequestID stays the
// same when the same request is sent again.
type LaunchInput struct {
	IdeaIDs   []string
	RequestID string
}

// maxLaunchPromptBytes is the longest first message an orchestrator takes, the
// same limit a task's brief has.
const maxLaunchPromptBytes = 100 << 10

const (
	maxRequestIDLen     = 128
	maxOrchestratorName = 100
)

var errRequestReused = apierr.Conflict("PLANNING_REQUEST_REUSED", "This request id was used for other ideas", nil)

// Launch opens one orchestrator that starts from the ideas' documents. Ideas
// already running return theirs.
func (l *Launcher) Launch(ctx context.Context, project domain.ProjectID, in LaunchInput) (domain.SessionID, error) {
	if err := l.requireProject(ctx, project); err != nil {
		return "", err
	}
	requestID := strings.TrimSpace(in.RequestID)
	if requestID == "" || len(requestID) > maxRequestIDLen {
		return "", apierr.Invalid("PLANNING_REQUEST_ID_REQUIRED", "Send a request id", nil)
	}
	l.launchMu.Lock()
	defer l.launchMu.Unlock()

	ideas, err := l.projectIdeas(ctx, project, in.IdeaIDs)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(strings.Join(sortedIDs(ideas), ",")))
	hash := hex.EncodeToString(sum[:])
	clientID := "planning:" + string(project) + ":" + requestID
	// A request names one set of ideas: repeating it with others would tie them
	// to an orchestrator that never read their documents.
	spawned, known, err := l.store.GetSessionByClientRequestID(ctx, clientID)
	if err != nil {
		return "", err
	}
	if known && spawned.ClientRequestHash != hash {
		return "", errRequestReused
	}
	latest := make([]*domain.PlanningLaunch, len(ideas))
	var answered domain.SessionID
	recorded := 0
	for i, idea := range ideas {
		launches, err := l.store.ListPlanningIdeaLaunches(ctx, idea.ID)
		if err != nil {
			return "", err
		}
		for _, launch := range launches {
			if launch.RequestID == requestID {
				answered = launch.OrchestratorSessionID
				recorded++
				break
			}
		}
		latest[i] = latestLaunch(launches)
	}
	if answered != "" {
		// With its orchestrator deleted, the records are all that names the set.
		if !known && recorded < len(ideas) {
			return "", errRequestReused
		}
		// The request was answered; finish whatever it left unrecorded.
		return answered, l.record(ctx, ideas, answered, requestID)
	}
	if session, err := l.running(ctx, ideas, latest); session != "" || err != nil {
		return session, err
	}
	if _, err := sharedIssue(ideas); err != nil {
		return "", err
	}
	prompt, err := l.launchPrompt(ctx, ideas)
	if err != nil {
		return "", err
	}
	session, err := l.sessions.SpawnOrchestrator(ctx, sessionsvc.SpawnOrchestratorInput{
		ProjectID: project, New: true, Name: orchestratorName(ideas), Prompt: prompt,
		ClientRequestID:   clientID,
		ClientRequestHash: hash,
	})
	if err != nil {
		return "", err
	}
	return session.ID, l.record(ctx, ideas, session.ID, requestID)
}

// projectIdeas reads the chosen ideas in the order given, each once.
func (l *Launcher) projectIdeas(ctx context.Context, project domain.ProjectID, ids []string) ([]domain.PlanningIdea, error) {
	var ideas []domain.PlanningIdea
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		idea, err := l.idea(ctx, id)
		if err != nil {
			return nil, err
		}
		if idea.ProjectID != project {
			return nil, apierr.NotFound("PLANNING_IDEA_NOT_FOUND", "Unknown idea")
		}
		ideas = append(ideas, idea)
	}
	if len(ideas) == 0 {
		return nil, apierr.Invalid("PLANNING_IDEAS_REQUIRED", "Choose at least one idea", nil)
	}
	return ideas, nil
}

// running returns the orchestrator every idea is already running in. A mix of
// running and other ideas is refused.
func (l *Launcher) running(ctx context.Context, ideas []domain.PlanningIdea, latest []*domain.PlanningLaunch) (domain.SessionID, error) {
	var session domain.SessionID
	var titles []string
	same := true
	for i, idea := range ideas {
		launch := latest[i]
		if launch == nil || launch.IntegratedAt != nil || sinceLaunch(idea.DoneAt, launch) != nil ||
			(idea.Issue != nil && sinceLaunch(idea.Issue.ClosedAt, launch) != nil) {
			same = false
			continue
		}
		rec, ok, err := l.store.GetSession(ctx, launch.OrchestratorSessionID)
		if err != nil {
			return "", err
		}
		if !ok || rec.IsTerminated {
			same = false
			continue
		}
		titles = append(titles, idea.Title)
		if session != "" && session != rec.ID {
			same = false
		}
		session = rec.ID
	}
	switch {
	case len(titles) == 0:
		return "", nil
	case same:
		return session, nil
	default:
		return "", apierr.Conflict("PLANNING_IDEA_RUNNING",
			"Already being worked on: "+strings.Join(titles, ", "), map[string]any{"titles": titles})
	}
}

// sameIssue says whether two references name one issue. A repository and number
// repeat from one server to another.
func sameIssue(a, b domain.PlanningIssue) bool {
	return a.Provider == b.Provider && a.Repo == b.Repo && a.Number == b.Number && serverOf(a.URL) == serverOf(b.URL)
}

// serverOf is an address's host and port, without the port its scheme implies.
func serverOf(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	implied := map[string]string{"http": ":80", "https": ":443"}[u.Scheme]
	return strings.TrimSuffix(strings.ToLower(u.Host), implied)
}

// sharedIssue is the one issue the ideas are tied to, if any.
func sharedIssue(ideas []domain.PlanningIdea) (*domain.PlanningIssue, error) {
	var shared *domain.PlanningIssue
	for _, idea := range ideas {
		issue := idea.Issue
		if issue == nil {
			continue
		}
		if shared != nil && !sameIssue(*shared, *issue) {
			return nil, apierr.Conflict("PLANNING_DIFFERENT_ISSUES", "These ideas have different issues; launch them separately", nil)
		}
		shared = issue
	}
	return shared, nil
}

// record ties the orchestrator to every idea that does not have it yet, and the
// shared issue to every idea without one.
func (l *Launcher) record(ctx context.Context, ideas []domain.PlanningIdea, session domain.SessionID, requestID string) error {
	// The orchestrator exists: a caller giving up must not leave it unrecorded.
	ctx = context.WithoutCancel(ctx)
	now := l.now()
	issue, err := sharedIssue(ideas)
	if err != nil {
		return err
	}
	for _, idea := range ideas {
		launches, err := l.store.ListPlanningIdeaLaunches(ctx, idea.ID)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(launches, func(x domain.PlanningLaunch) bool { return x.RequestID == requestID }) {
			if err := l.store.AddPlanningLaunch(ctx, domain.PlanningLaunch{
				ID: uuid.NewString(), IdeaID: idea.ID, OrchestratorSessionID: session, RequestID: requestID, CreatedAt: now,
			}); err != nil {
				return fmt.Errorf("planning: record launch of %s: %w", idea.ID, err)
			}
		}
		if issue != nil && idea.Issue == nil {
			if err := l.store.SetPlanningIdeaIssue(ctx, idea.ID, *issue, now); err != nil {
				return apiError(err)
			}
		}
	}
	return nil
}

func sortedIDs(ideas []domain.PlanningIdea) []string {
	ids := make([]string, 0, len(ideas))
	for _, idea := range ideas {
		ids = append(ids, idea.ID)
	}
	slices.Sort(ids)
	return ids
}

// orchestratorName is the first idea's title and how many more it carries.
func orchestratorName(ideas []domain.PlanningIdea) string {
	suffix := ""
	if len(ideas) > 1 {
		suffix = fmt.Sprintf(" +%d", len(ideas)-1)
	}
	title := strings.Join(strings.Fields(ideas[0].Title), " ")
	if limit := maxOrchestratorName - utf8.RuneCountInString(suffix); utf8.RuneCountInString(title) > limit {
		title = strings.TrimSpace(string([]rune(title)[:limit-1])) + "…"
	}
	return title + suffix
}

// launchTexts frames the documents: one idea, several, and the issue to use.
type launchTexts struct{ one, many, issue string }

var launchMessages = map[string]launchTexts{
	"de":    {"Arbeite an dieser Idee aus der Planung. Ihr vollständiges Dokument steht unten.", "Arbeite diese Ideen aus der Planung gemeinsam als ein einziges Issue ab. Ihre vollständigen Dokumente stehen unten.", "Das Issue existiert bereits: %s. Verwende es und erstelle kein weiteres."},
	"en":    {"Work on this idea from Planning. Its full document is below.", "Work on these ideas from Planning together, as a single issue. Their full documents are below.", "The issue already exists: %s. Use it and do not create another."},
	"es":    {"Trabaja esta idea de Planeación. Abajo está su documento completo.", "Trabaja estas ideas de Planeación juntas, como un solo issue. Abajo están sus documentos completos.", "Ya existe el issue: %s. Usa ese y no crees otro."},
	"fr":    {"Travaille sur cette idée de la Planification. Son document complet est ci-dessous.", "Travaille sur ces idées de la Planification ensemble, comme une seule issue. Leurs documents entiers sont ci-dessous.", "L’issue existe déjà : %s. Utilise-la et n’en crée pas d’autre."},
	"ja":    {"プランニングのこのアイデアに取り組んでください。全文は以下にあります。", "プランニングのこれらのアイデアを 1 つの issue としてまとめて進めてください。全文は以下にあります。", "issue はすでにあります: %s。これを使い、新しく作らないでください。"},
	"ko":    {"기획의 이 아이디어를 작업하세요. 전체 문서는 아래에 있습니다.", "기획의 이 아이디어들을 하나의 issue로 함께 작업하세요. 전체 문서는 아래에 있습니다.", "issue가 이미 있습니다: %s. 이것을 사용하고 새로 만들지 마세요."},
	"pt-BR": {"Trabalhe nesta ideia do Planejamento. O documento completo está abaixo.", "Trabalhe nestas ideias do Planejamento juntas, como uma única issue. Os documentos completos estão abaixo.", "A issue já existe: %s. Use essa e não crie outra."},
	"ru":    {"Поработайте над этой идеей из Планирования. Полный документ ниже.", "Поработайте над этими идеями из Планирования вместе, как над одним issue. Полные документы ниже.", "Issue уже существует: %s. Используйте его и не создавайте новый."},
	"tr":    {"Planlamadaki bu fikir üzerinde çalış. Belgesinin tamamı aşağıda.", "Planlamadaki bu fikirleri tek bir issue olarak birlikte ele al. Belgelerinin tamamı aşağıda.", "Issue zaten var: %s. Onu kullan, yenisini oluşturma."},
	"zh-CN": {"请处理规划中的这个想法。完整文档见下文。", "请将规划中的这些想法作为同一个 issue 一起处理。完整文档见下文。", "issue 已经存在：%s。请使用它，不要新建。"},
}

func textsFor(locale string) launchTexts {
	if t, ok := launchMessages[locale]; ok {
		return t
	}
	base, _, _ := strings.Cut(locale, "-")
	if t, ok := launchMessages[base]; ok {
		return t
	}
	return launchMessages["en"]
}

// ideaDocument is an idea as it leaves Delegient: its title, summary and
// document.
func (l *Launcher) ideaDocument(ctx context.Context, idea domain.PlanningIdea) (string, error) {
	questions, err := l.store.ListPlanningQuestions(ctx, idea.ID)
	if err != nil {
		return "", err
	}
	parts := []string{}
	for _, part := range []string{idea.Summary, composeDocument(idea, questions)} {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "\n\n"), nil
}

// launchPrompt is the orchestrator's first message: every chosen document.
func (l *Launcher) launchPrompt(ctx context.Context, ideas []domain.PlanningIdea) (string, error) {
	texts := textsFor(ideas[0].Locale)
	var b strings.Builder
	if len(ideas) > 1 {
		b.WriteString(texts.many)
	} else {
		b.WriteString(texts.one)
	}
	issue, err := sharedIssue(ideas)
	if err != nil {
		return "", err
	}
	if issue != nil {
		ref := issue.URL
		if ref == "" {
			ref = fmt.Sprintf("%s#%d", issue.Repo, issue.Number)
		}
		b.WriteString("\n" + fmt.Sprintf(texts.issue, ref))
	}
	for _, idea := range ideas {
		document, err := l.ideaDocument(ctx, idea)
		if err != nil {
			return "", err
		}
		b.WriteString("\n\n---\n\n# " + oneLine(idea.Title) + "\n\n" + document)
	}
	prompt := b.String() + "\n"
	if len(prompt) > maxLaunchPromptBytes {
		return "", apierr.Invalid("PLANNING_PROMPT_TOO_LONG", "The documents are too long for one orchestrator; launch fewer ideas or shorten them", nil)
	}
	return prompt, nil
}
