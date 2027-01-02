package planning

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/workerqueue"
)

// LaunchStore is what launching, creating issues and following ideas to done
// add to Store.
type LaunchStore interface {
	Store
	ListProjects(ctx context.Context) ([]domain.ProjectRecord, error)
	ListPRFactsForSession(ctx context.Context, id domain.SessionID) ([]domain.PRFacts, error)
	AddPlanningLaunch(ctx context.Context, launch domain.PlanningLaunch) error
	MarkPlanningLaunchIntegrated(ctx context.Context, id string, at time.Time) error
	GetPlanningLaunchWork(ctx context.Context, launchID string) (domain.PlanningLaunchWork, error)
	SavePlanningLaunchWork(ctx context.Context, launchID string, work domain.PlanningLaunchWork) error
	SetPlanningIdeaIssue(ctx context.Context, id string, issue domain.PlanningIssue, now time.Time) error
	SetPlanningIdeaIssueClosed(ctx context.Context, id string, closedAt *time.Time) error
	ClaimPlanningIdeaIssueRequest(ctx context.Context, id string, now time.Time) (bool, error)
	ReleasePlanningIdeaIssueRequest(ctx context.Context, id string) error
}

// LaunchSessions starts orchestrators and workers and says where a project's
// issues live.
type LaunchSessions interface {
	// KillIfIdle closes a session whose start failed, freeing its worker place,
	// unless it finds an agent on it, which it reports.
	KillIfIdle(ctx context.Context, id domain.SessionID) (running bool, err error)
	SpawnOrchestrator(ctx context.Context, in sessionsvc.SpawnOrchestratorInput) (domain.Session, error)
	Spawn(ctx context.Context, cfg ports.SpawnConfig) (domain.Session, int, int, error)
	ProjectTrackerRepo(ctx context.Context, project domain.ProjectID) (domain.TrackerRepo, error)
}

// WorkerQueue starts a worker or makes it wait for a place.
type WorkerQueue interface {
	Admit(ctx context.Context, in workerqueue.AdmitInput) (workerqueue.Ticket, error)
}

// LaunchDeps are the launcher's collaborators. Tracker and PullRequests may be
// nil when the computer has no credentials for them.
type LaunchDeps struct {
	Store        LaunchStore
	Sessions     LaunchSessions
	Queue        WorkerQueue
	Tracker      IssueTracker
	PullRequests PullRequests
	// Run runs background work; nil runs it in a new goroutine.
	Run func(func())
}

// Launcher is the planning service together with what takes an idea from the
// record to an issue, an orchestrator or a worker, and on to done.
type Launcher struct {
	*Service
	store    LaunchStore
	sessions LaunchSessions
	queue    WorkerQueue
	tracker  IssueTracker
	prs      PullRequests
	run      func(func())

	// issueMu makes a repeated request wait for the first one and see what it
	// did, as launchMu does for launches.
	issueMu sync.Mutex
	// sweepMu guards the completion ledger.
	sweepMu sync.Mutex

	checkedMu sync.Mutex
	checked   map[string]time.Time
}

// NewLauncher builds the launcher over the planning service.
func NewLauncher(svc *Service, deps LaunchDeps) *Launcher {
	l := &Launcher{
		Service: svc, store: deps.Store, sessions: deps.Sessions, queue: deps.Queue, tracker: deps.Tracker,
		prs: deps.PullRequests, run: deps.Run, checked: map[string]time.Time{},
	}
	if l.run == nil {
		l.run = func(fn func()) { go fn() }
	}
	return l
}

// LaunchInput names the idea to launch and what takes it. RequestID stays the
// same when the same request is sent again. IdeaIDs holds one idea.
type LaunchInput struct {
	IdeaIDs   []string
	RequestID string
	// Target defaults to an orchestrator.
	Target domain.PlanningLaunchTarget
}

// LaunchResult is what took the idea. SessionID is empty while its worker waits
// in the project's queue.
type LaunchResult struct {
	Target    domain.PlanningLaunchTarget
	SessionID domain.SessionID
	Queued    bool
}

// maxLaunchPromptBytes is the longest first message an agent takes, the same
// limit a task's brief has.
const maxLaunchPromptBytes = 100 << 10

const (
	maxRequestIDLen = 128
	maxSessionName  = 100
)

var errRequestReused = apierr.Conflict("PLANNING_REQUEST_REUSED", "This request id was used for another launch", nil)

// Launch opens one orchestrator or one worker that starts from the idea's
// document. An idea already running or queued returns what it has.
//
// The launch is recorded before anything is asked to start, so that a cut at
// any point is found again by its client request id instead of starting twice.
func (l *Launcher) Launch(ctx context.Context, project domain.ProjectID, in LaunchInput) (LaunchResult, error) {
	var none LaunchResult
	if err := l.requireProject(ctx, project); err != nil {
		return none, err
	}
	requestID := strings.TrimSpace(in.RequestID)
	if requestID == "" || len(requestID) > maxRequestIDLen {
		return none, apierr.Invalid("PLANNING_REQUEST_ID_REQUIRED", "Send a request id", nil)
	}
	target := in.Target
	switch target {
	case "":
		target = domain.PlanningTargetOrchestrator
	case domain.PlanningTargetOrchestrator, domain.PlanningTargetWorker:
	default:
		return none, apierr.Invalid("PLANNING_TARGET_INVALID", "Launch into an orchestrator or a worker", nil)
	}
	l.launchMu.Lock()
	defer l.launchMu.Unlock()

	ideas, err := l.projectIdeas(ctx, project, in.IdeaIDs)
	if err != nil {
		return none, err
	}
	if len(ideas) > 1 {
		return none, apierr.Invalid("PLANNING_ONE_IDEA", "Launch one plan at a time", nil)
	}
	idea := ideas[0]
	sum := sha256.Sum256([]byte(idea.ID))
	hash := hex.EncodeToString(sum[:])
	clientID := domain.PlanningClientRequestID(project, requestID)
	// A request names one idea: repeating it for another would tie it to a
	// session that never read its document.
	spawned, known, err := l.store.GetSessionByClientRequestID(ctx, clientID)
	if err != nil {
		return none, err
	}
	if known && spawned.ClientRequestHash != hash {
		return none, errRequestReused
	}
	// Repeating this request can never succeed, so the next one needs a new id.
	if known && !l.started(spawned) {
		working, err := l.atWork(ctx, spawned)
		if err != nil {
			return none, err
		}
		if !working {
			return none, apierr.Conflict("PLANNING_START_FAILED", "The previous start did not finish. Launch the plan again", nil)
		}
	}
	all, err := l.store.ListPlanningProjectLaunches(ctx, project)
	if err != nil {
		return none, err
	}
	var recorded []domain.PlanningLaunch
	var launchID string
	for _, launch := range all {
		if launch.RequestID == requestID {
			if launch.IdeaID != idea.ID || launch.Target != target {
				return none, errRequestReused
			}
			launchID = launch.ID
		}
		if launch.IdeaID == idea.ID {
			recorded = append(recorded, launch)
		}
	}
	launches, err := l.resolveLaunches(ctx, project, recorded)
	if err != nil {
		return none, err
	}
	for _, launch := range launches {
		if launch.RequestID == requestID {
			return resultOf(launch)
		}
	}
	if busy, err := l.running(ctx, idea, launches); err != nil {
		return none, err
	} else if busy != nil {
		return resultOf(*busy)
	}
	if err := l.requireUnimplemented(ctx, idea.ID); err != nil {
		return none, err
	}
	if target == domain.PlanningTargetWorker && idea.Issue == nil {
		return none, apierr.Invalid("PLANNING_ISSUE_REQUIRED", "Create the plan's issue before launching a worker", nil)
	}
	prompt, err := l.launchPrompt(ctx, idea, target)
	if err != nil {
		return none, err
	}
	// An agent can come up on a session after running looked, by a provider
	// switch for one: that launch is the plan's, and nothing else is started.
	if back, err := l.closeDead(ctx, launches); err != nil {
		return none, err
	} else if back != nil {
		return resultOf(*back)
	}
	if launchID == "" {
		launchID = uuid.NewString()
		if err := l.store.AddPlanningLaunch(ctx, domain.PlanningLaunch{
			ID: launchID, IdeaID: idea.ID, Target: target, RequestID: requestID, CreatedAt: l.now(),
		}); err != nil {
			return none, fmt.Errorf("planning: record launch of %s: %w", idea.ID, err)
		}
	}
	var session domain.Session
	if target == domain.PlanningTargetOrchestrator {
		session, err = l.sessions.SpawnOrchestrator(ctx, sessionsvc.SpawnOrchestratorInput{
			ProjectID: project, New: true, Name: sessionName(idea.Title), Prompt: prompt,
			ClientRequestID: clientID, ClientRequestHash: hash,
		})
	} else {
		var ticket workerqueue.Ticket
		ticket, err = l.queue.Admit(ctx, workerAdmission(project, idea, prompt, clientID, hash))
		if err != nil {
			return none, err
		}
		if ticket.Queued {
			// Its issue has one place in the queue, which may be someone else's.
			if ticket.Entry.Request.ClientRequestID != clientID {
				return none, apierr.Conflict("PLANNING_ISSUE_QUEUED", "Another task for this issue is already waiting in the queue", nil)
			}
			return LaunchResult{Target: target, Queued: true}, nil
		}
		defer ticket.Release()
		request := workerAdmission(project, idea, prompt, clientID, hash).Request
		session, _, _, err = l.sessions.Spawn(ctx, workerqueue.SpawnConfig(domain.QueuedSpawn{ProjectID: project, Request: request}))
	}
	if err != nil {
		return none, err
	}
	// The session exists: a caller giving up must not leave it unrecorded, and
	// one that fails to be written is found by its client request id.
	if err := l.store.BindPlanningLaunch(context.WithoutCancel(ctx), launchID, session.ID); err != nil {
		l.log.Warn("planning: record launched session", "idea", idea.ID, "sessionID", session.ID, "error", err)
	}
	return LaunchResult{Target: target, SessionID: session.ID}, nil
}

// resultOf answers with an existing launch. One still starting has no session to
// open yet: the caller asks again, with the same request id.
func resultOf(launch domain.PlanningLaunch) (LaunchResult, error) {
	if launch.Starting {
		return LaunchResult{}, apierr.Conflict("CLIENT_REQUEST_INCOMPLETE", "The plan is still starting. Try again in a moment", nil)
	}
	return LaunchResult{Target: launch.Target, SessionID: launch.SessionID, Queued: launch.Queued}, nil
}

// workerAdmission is the task a plan's worker starts as. It names no agent, so
// the project's worker agent takes it.
func workerAdmission(project domain.ProjectID, idea domain.PlanningIdea, prompt, clientID, hash string) workerqueue.AdmitInput {
	return workerqueue.AdmitInput{
		ProjectID: project, IssueNumber: idea.Issue.Number, Kind: domain.KindWorker, WantsQueue: true,
		Request: domain.QueuedSpawnRequest{
			IssueID: domain.IssueID(issueRef(*idea.Issue)), TrackerProvider: domain.TrackerProvider(idea.Issue.Provider),
			Prompt: prompt, DisplayName: sessionName(idea.Title), DisplayNameExplicit: true, Async: true,
			ClientRequestID: clientID, ClientRequestHash: hash,
		},
	}
}

func issueRef(issue domain.PlanningIssue) string {
	if issue.URL != "" {
		return issue.URL
	}
	return fmt.Sprintf("%s#%d", issue.Repo, issue.Number)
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

// running is the launch that still works on the idea, or waits to, if any.
func (l *Launcher) running(ctx context.Context, idea domain.PlanningIdea, launches []domain.PlanningLaunch) (*domain.PlanningLaunch, error) {
	latest := latestLaunch(launches)
	if latest == nil || integrated(launches) || sinceLaunch(idea.DoneAt, latest) != nil ||
		(idea.Issue != nil && sinceLaunch(idea.Issue.ClosedAt, latest) != nil) {
		return nil, nil
	}
	return l.liveLaunch(ctx, launches)
}

// integrated says whether any of the launches, its session still there or not,
// was integrated after the newest one was made. An older success does not count
// against a plan launched again.
func integrated(launches []domain.PlanningLaunch) bool {
	latest := latestLaunch(launches)
	return latest != nil && slices.ContainsFunc(launches, func(x domain.PlanningLaunch) bool {
		return x.IntegratedAt != nil && (x.ID == latest.ID || x.IntegratedAt.After(latest.CreatedAt))
	})
}

// closeDead ends the plan's open sessions that will never work, before another
// takes their place: a start that failed, or one an earlier run of the daemon
// left with no sign of having happened. Their records stay. It stops at one it
// finds at work and returns it.
func (l *Launcher) closeDead(ctx context.Context, launches []domain.PlanningLaunch) (*domain.PlanningLaunch, error) {
	for _, launch := range launches {
		if launch.SessionID == "" {
			continue
		}
		rec, ok, err := l.store.GetSession(ctx, launch.SessionID)
		if err != nil {
			return nil, err
		}
		if !ok || rec.IsTerminated {
			continue
		}
		if working, err := l.atWork(ctx, rec); err != nil {
			return nil, err
		} else if working {
			return &launch, nil
		}
		// An agent can come up after the look above, so closing looks again.
		running, err := l.sessions.KillIfIdle(ctx, rec.ID)
		if errors.Is(err, sessionsvc.ErrAgentStateUnknown) {
			l.log.Warn("planning: check the agent of a session", "session", rec.ID, "error", err)
			return nil, errStateUnknown()
		}
		if err != nil {
			l.log.Warn("planning: close a start that did not finish", "session", rec.ID, "error", err)
			return nil, apierr.Conflict("PLANNING_FAILED_SESSION_OPEN", "An earlier session whose start did not finish could not be closed, so nothing was launched. Close it and try again", nil)
		}
		if running {
			return &launch, nil
		}
	}
	return nil, nil
}

// HoldLaunch is asked before a session is resumed or restored. One of a plan's
// that no longer works stays that way while another launch of the plan does.
// The caller releases once the session is back.
func (s *Service) HoldLaunch(ctx context.Context, id domain.SessionID) (func(), error) {
	none := func() {}
	rec, ok, err := s.store.GetSession(ctx, id)
	if err != nil || !ok || !domain.IsPlanningRequestID(rec.ClientRequestID) {
		return none, err
	}
	s.launchMu.Lock()
	if err := s.requireOnlyLaunch(ctx, id); err != nil {
		s.launchMu.Unlock()
		return none, err
	}
	return s.launchMu.Unlock, nil
}

func (s *Service) requireOnlyLaunch(ctx context.Context, id domain.SessionID) error {
	rec, ok, err := s.store.GetSession(ctx, id)
	if err != nil || !ok {
		return err
	}
	// Bringing back a session that cannot be checked is how it gets checked.
	if working, _ := s.atWork(ctx, rec); working {
		return nil
	}
	all, err := s.store.ListPlanningProjectLaunches(ctx, rec.ProjectID)
	if err != nil {
		return err
	}
	ofSession := func(x domain.PlanningLaunch) bool {
		return x.SessionID == id || domain.PlanningClientRequestID(rec.ProjectID, x.RequestID) == rec.ClientRequestID
	}
	var ideas []string
	for _, launch := range all {
		if ofSession(launch) && !slices.Contains(ideas, launch.IdeaID) {
			ideas = append(ideas, launch.IdeaID)
		}
	}
	// An orchestrator launched for several plans at once keeps them.
	if len(ideas) != 1 {
		return nil
	}
	others := slices.DeleteFunc(all, func(x domain.PlanningLaunch) bool {
		return x.IdeaID != ideas[0] || ofSession(x)
	})
	if others, err = s.resolveLaunches(ctx, rec.ProjectID, others); err != nil {
		return err
	}
	if live, err := s.liveLaunch(ctx, others); err != nil || live == nil {
		return err
	}
	return apierr.Conflict("PLANNING_LAUNCH_REPLACED", "This plan was launched again. Continue in its newer session", nil)
}

// liveLaunch is the newest launch that is queued or whose session is at work.
// It is what both the shown status and a new launch go by. With an error of
// isStateUnknown the launch is still returned.
func (s *Service) liveLaunch(ctx context.Context, launches []domain.PlanningLaunch) (*domain.PlanningLaunch, error) {
	var live []domain.PlanningLaunch
	var unknown error
	for _, launch := range launches {
		if !launch.Queued {
			rec, ok, err := s.store.GetSession(ctx, launch.SessionID)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
			working, err := s.atWork(ctx, rec)
			if !working {
				continue
			}
			unknown = cmp.Or(err, unknown)
		}
		live = append(live, launch)
	}
	return latestLaunch(live), unknown
}

const stateUnknownCode = "PLANNING_SESSION_STATE_UNKNOWN"

func errStateUnknown() error {
	return apierr.Conflict(stateUnknownCode, "Delegient could not tell whether an earlier session's agent is still running, so nothing was launched. Try again", nil)
}

func isStateUnknown(err error) bool {
	var apiErr *apierr.Error
	return errors.As(err, &apiErr) && apiErr.Code == stateUnknownCode
}

// atWork says whether a launch's session can still do the work. One that looks
// dead but has an agent running on it is at work. When that cannot be told it
// counts as at work too, and the error says so.
func (s *Service) atWork(ctx context.Context, rec domain.SessionRecord) (bool, error) {
	if rec.IsTerminated {
		return false, nil
	}
	if s.usable(rec) {
		return true, nil
	}
	running, err := s.sessions.AgentRunning(ctx, rec.ID)
	if err != nil {
		s.log.Warn("planning: check the agent of a session", "session", rec.ID, "error", err)
		return true, errStateUnknown()
	}
	return running, nil
}

// usable says whether the stored state of an open session lets it work. One
// whose asynchronous start failed stays open but never will, and neither does
// one an earlier run of the daemon left with no sign of having started.
func (s *Service) usable(rec domain.SessionRecord) bool {
	if rec.ProvisionState == domain.SessionProvisionFailed {
		return false
	}
	// Provisioning is a start still being finished, or one startup has yet to
	// mark as failed.
	return s.started(rec) || !rec.CreatedAt.Before(s.startedAt) || rec.ProvisionState.IsProvisioning()
}

// started says whether a session's start is settled: its request was confirmed,
// or an earlier run of the daemon got its agent going and could not record it.
func (s *Service) started(rec domain.SessionRecord) bool {
	if rec.ClientRequestID == "" || rec.ClientRequestCommitted {
		return true
	}
	return rec.CreatedAt.Before(s.startedAt) && rec.ProvisionState.WithDefault() == domain.SessionProvisionReady &&
		(rec.Metadata.ProviderConversationID != "" || rec.Metadata.RuntimeHandleID != "")
}

// resolveLaunches finds the session of each launch recorded without one, or its
// place in the queue. A launch with neither started nothing, because its worker
// left the queue or failed to start, and is left out. A session is recorded only
// once its start is settled: until then a failed one removes it.
func (s *Service) resolveLaunches(ctx context.Context, project domain.ProjectID, launches []domain.PlanningLaunch) ([]domain.PlanningLaunch, error) {
	if !slices.ContainsFunc(launches, func(x domain.PlanningLaunch) bool { return x.SessionID == "" }) {
		return launches, nil
	}
	// The queue is read first: an entry leaves it only once its session exists.
	queued, err := s.store.ListQueuedSpawns(ctx, project)
	if err != nil {
		return nil, err
	}
	out := make([]domain.PlanningLaunch, 0, len(launches))
	for _, launch := range launches {
		if launch.SessionID == "" {
			clientID := domain.PlanningClientRequestID(project, launch.RequestID)
			rec, ok, err := s.store.GetSessionByClientRequestID(ctx, clientID)
			if err != nil {
				return nil, err
			}
			switch {
			case ok:
				launch.SessionID = rec.ID
				if !s.started(rec) {
					// Unchecked counts as still starting.
					launch.Starting, _ = s.atWork(ctx, rec)
				} else if err := s.store.BindPlanningLaunch(ctx, launch.ID, rec.ID); err != nil {
					return nil, err
				}
			case slices.ContainsFunc(queued, func(e domain.QueuedSpawn) bool { return e.Request.ClientRequestID == clientID }):
				launch.Queued = true
			default:
				continue
			}
		}
		out = append(out, launch)
	}
	return out, nil
}

// launchTexts frames the document: the idea, the issue to use and, for a
// worker, what closes it.
type launchTexts struct{ idea, issue, closes string }

var launchMessages = map[string]launchTexts{
	"de":    {"Arbeite an dieser Idee aus der Planung. Ihr vollständiges Dokument steht unten.", "Das Issue existiert bereits: %s. Verwende es und erstelle kein weiteres.", "Öffne einen Pull Request, der es schließt (Closes %s)."},
	"en":    {"Work on this idea from Planning. Its full document is below.", "The issue already exists: %s. Use it and do not create another.", "Open a pull request that closes it (Closes %s)."},
	"es":    {"Trabaja esta idea de Planeación. Abajo está su documento completo.", "Ya existe el issue: %s. Usa ese y no crees otro.", "Abre un pull request que lo cierre (Closes %s)."},
	"fr":    {"Travaille sur cette idée de la Planification. Son document complet est ci-dessous.", "L’issue existe déjà : %s. Utilise-la et n’en crée pas d’autre.", "Ouvre une pull request qui la ferme (Closes %s)."},
	"ja":    {"プランニングのこのアイデアに取り組んでください。全文は以下にあります。", "issue はすでにあります: %s。これを使い、新しく作らないでください。", "この issue を閉じる pull request を作成してください (Closes %s)。"},
	"ko":    {"기획의 이 아이디어를 작업하세요. 전체 문서는 아래에 있습니다.", "issue가 이미 있습니다: %s. 이것을 사용하고 새로 만들지 마세요.", "이 issue를 닫는 pull request를 여세요 (Closes %s)."},
	"pt-BR": {"Trabalhe nesta ideia do Planejamento. O documento completo está abaixo.", "A issue já existe: %s. Use essa e não crie outra.", "Abra um pull request que a feche (Closes %s)."},
	"ru":    {"Поработайте над этой идеей из Планирования. Полный документ ниже.", "Issue уже существует: %s. Используйте его и не создавайте новый.", "Откройте pull request, который его закрывает (Closes %s)."},
	"tr":    {"Planlamadaki bu fikir üzerinde çalış. Belgesinin tamamı aşağıda.", "Issue zaten var: %s. Onu kullan, yenisini oluşturma.", "Onu kapatan bir pull request aç (Closes %s)."},
	"zh-CN": {"请处理规划中的这个想法。完整文档见下文。", "issue 已经存在：%s。请使用它，不要新建。", "请创建一个能关闭它的 pull request（Closes %s）。"},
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

// launchPrompt is the first message: the document and, when the idea has one,
// its issue.
func (l *Launcher) launchPrompt(ctx context.Context, idea domain.PlanningIdea, target domain.PlanningLaunchTarget) (string, error) {
	texts := textsFor(idea.Locale)
	document, err := l.ideaDocument(ctx, idea)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(texts.idea)
	if idea.Issue != nil {
		b.WriteString("\n" + fmt.Sprintf(texts.issue, issueRef(*idea.Issue)))
		if target == domain.PlanningTargetWorker {
			b.WriteString("\n" + fmt.Sprintf(texts.closes, fmt.Sprintf("%s#%d", idea.Issue.Repo, idea.Issue.Number)))
		}
	}
	b.WriteString("\n\n---\n\n# " + oneLine(idea.Title) + "\n\n" + document)
	prompt := b.String() + "\n"
	if len(prompt) > maxLaunchPromptBytes {
		return "", apierr.Invalid("PLANNING_PROMPT_TOO_LONG", "The document is too long to launch; shorten it", nil)
	}
	return prompt, nil
}

// sessionName is the idea's title, cut to what a session's name takes.
func sessionName(title string) string {
	title = strings.Join(strings.Fields(title), " ")
	if utf8.RuneCountInString(title) > maxSessionName {
		title = strings.TrimSpace(string([]rune(title)[:maxSessionName-1])) + "…"
	}
	return title
}
