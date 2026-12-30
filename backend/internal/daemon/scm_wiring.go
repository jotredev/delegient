package daemon

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	scmgithub "github.com/aoagents/agent-orchestrator/backend/internal/adapters/scm/github"
	scmgitlab "github.com/aoagents/agent-orchestrator/backend/internal/adapters/scm/gitlab"
	scmmulti "github.com/aoagents/agent-orchestrator/backend/internal/adapters/scm/multi"
	"github.com/aoagents/agent-orchestrator/backend/internal/adapters/workspace/gitworktree"
	"github.com/aoagents/agent-orchestrator/backend/internal/config"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/lifecycle"
	scmobserve "github.com/aoagents/agent-orchestrator/backend/internal/observe/scm"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	prsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/pr"
	reviewsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/review"
	sessionmanager "github.com/aoagents/agent-orchestrator/backend/internal/session_manager"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
)

// startSCMObserver wires the provider-neutral SCM observer with both GitHub
// and GitLab providers via a multi Provider dispatcher. Missing credentials
// for one provider do not prevent the other from starting; the observer is
// disabled only when no provider has usable credentials.
func startSCMObserver(ctx context.Context, store *sqlite.Store, lcm *lifecycle.Manager, branchStates scmobserve.BranchStateReconciler, gitlabCfg config.GitLabConfig, reviewRefresher *scmReviewRefresher, logger *slog.Logger) <-chan struct{} {
	var named []scmmulti.NamedProvider

	ghProvider, ghErr := newGitHubSCMProvider(logger)
	if ghErr != nil {
		logSCMProviderDisabled(logger, "github", ghErr)
	} else {
		named = append(named, scmmulti.NamedProvider{Key: "github", Provider: ghProvider})
	}

	glProvider, glErr := newGitLabSCMProvider(gitlabCfg, logger)
	if glErr != nil {
		logSCMProviderDisabled(logger, "gitlab", glErr)
	} else {
		named = append(named, scmmulti.NamedProvider{Key: "gitlab", Provider: glProvider})
	}

	if len(named) == 0 {
		logger.Warn("scm observer disabled: no usable SCM provider")
		return closedDone()
	}
	provider := scmmulti.New(named...)
	observer := scmobserve.New(provider, store, lcm, scmobserve.Config{Logger: logger, ScopedIdentityResolver: provider, BranchStates: branchStates, DefaultBranch: newPRGuard(store, nil).DefaultBranch})
	lcm.SetReviewThreadReader(observer)
	reviewRefresher.Bind(observer)
	return observer.Start(ctx)
}

// branchCleanupInterval is how soon after a merge the redundant branches go,
// and how often a cleanup that could not finish is tried again.
const branchCleanupInterval = 2 * time.Minute

// The session manager owns the build caches the cleanup frees.
var _ prsvc.BuildCaches = (*sessionmanager.Manager)(nil)

// startBranchCleanup deletes the branches of work that reached the default
// branch. It is GitHub only: without a GitHub provider nothing is deleted.
func startBranchCleanup(ctx context.Context, dataDir string, store *sqlite.Store, sessions any, messenger *modeAwareMessenger, logger *slog.Logger) <-chan struct{} {
	closer, ok := sessions.(prsvc.BranchCleanupSessions)
	if !ok {
		return closedDone()
	}
	github, err := newGitHubSCMProvider(logger)
	if err != nil {
		logSCMProviderDisabled(logger, "github", err)
		return closedDone()
	}
	git, err := gitworktree.New(gitworktree.Options{
		ManagedRoot:  filepath.Join(dataDir, "worktrees"),
		RepoResolver: projectRepoResolver{store: store},
		Logger:       logger,
	})
	if err != nil {
		logger.Warn("branch cleanup disabled", "err", err)
		return closedDone()
	}
	cleanup := &prsvc.BranchCleanup{
		Store: store, SCM: github, Git: git, Sessions: closer, Messenger: messenger,
		DefaultBranch: newPRGuard(store, nil).DefaultBranch, Logger: logger,
		SessionBranch: func(id domain.SessionID) string {
			return sessionmanager.DefaultSpawnBranch(id, domain.KindWorker, "", domain.ProjectKindSingleRepo, dataDir)
		},
	}
	cleanup.BuildCaches, _ = sessions.(prsvc.BuildCaches)
	return cleanup.Start(ctx, branchCleanupInterval)
}

func newGitHubSCMProvider(logger *slog.Logger) (*scmgithub.Provider, error) {
	tokens := scmgithub.FallbackTokenSource{
		scmgithub.EnvTokenSource{EnvVars: []string{"DELEGIENT_GITHUB_TOKEN"}},
		&scmgithub.GHTokenSource{},
	}
	return scmgithub.NewProvider(scmgithub.ProviderOptions{Token: tokens, SkipTokenPreflight: true, Logger: logger})
}

// newGitHubRepoResolver returns the resolver that follows github.com repository
// renames and transfers, sharing AO's GitHub auth. It returns a nil interface
// (not a typed nil) when the provider cannot be built, so callers degrade to
// exact origin matching.
func newGitHubRepoResolver(logger *slog.Logger) ports.GitHubRepositoryResolver {
	gh, err := newGitHubSCMProvider(logger)
	if err != nil {
		return nil
	}
	return scmgithub.NewRepoResolver(gh)
}

func newGitLabSCMProvider(gitlabCfg config.GitLabConfig, logger *slog.Logger) (*scmgitlab.Provider, error) {
	tokens := scmgitlab.FallbackTokenSource{
		scmgitlab.EnvTokenSource{EnvVars: []string{"DELEGIENT_GITLAB_TOKEN"}},
		&scmgitlab.GLabTokenSource{},
	}
	hostTokens := make(map[string]scmgitlab.TokenSource, len(gitlabCfg.HostTokens))
	for host, token := range gitlabCfg.HostTokens {
		hostTokens[host] = scmgitlab.StaticTokenSource(token)
	}
	return scmgitlab.NewProvider(scmgitlab.ProviderOptions{
		Token:              tokens,
		SkipTokenPreflight: true,
		Logger:             logger,
		AllowedHosts:       gitlabCfg.AllowedHosts,
		HostTokens:         hostTokens,
	})
}

func logSCMProviderDisabled(logger *slog.Logger, provider string, err error) {
	if errors.Is(err, scmgithub.ErrNoToken) || errors.Is(err, scmgithub.ErrAuthFailed) ||
		errors.Is(err, scmgitlab.ErrNoToken) || errors.Is(err, scmgitlab.ErrAuthFailed) {
		logger.Warn("scm provider disabled: no usable token", "provider", provider, "err", err)
	} else {
		logger.Warn("scm provider disabled: setup failed", "provider", provider, "err", err)
	}
}

// newMultiSCMProvider builds a multi-provider for use outside the polling
// observer (e.g. session service PR claiming). Returns nil when no provider
// has usable credentials — callers must tolerate a nil SCM.
func newMultiSCMProvider(gitlabCfg config.GitLabConfig, logger *slog.Logger) *scmmulti.Provider {
	var named []scmmulti.NamedProvider
	if gh, err := newGitHubSCMProvider(logger); err == nil {
		named = append(named, scmmulti.NamedProvider{Key: "github", Provider: gh})
	}
	if gl, err := newGitLabSCMProvider(gitlabCfg, logger); err == nil {
		named = append(named, scmmulti.NamedProvider{Key: "gitlab", Provider: gl})
	}
	if len(named) == 0 {
		return nil
	}
	return scmmulti.New(named...)
}

// newMultiSCMMerger builds a multi-merger for PR merge actions, registering
// both GitHub and GitLab providers. When one provider is unavailable (missing
// token), the multi-merger still routes to the healthy one — same
// degrade-gracefully pattern as newMultiSCMProvider. Returns nil when no
// provider has usable credentials.
func newMultiSCMMerger(gitlabCfg config.GitLabConfig, logger *slog.Logger) *scmmulti.Merger {
	var named []scmmulti.NamedMerger
	if gh, err := newGitHubSCMProvider(logger); err == nil {
		named = append(named, scmmulti.NamedMerger{Key: "github", Merger: gh})
	}
	if gl, err := newGitLabSCMProvider(gitlabCfg, logger); err == nil {
		named = append(named, scmmulti.NamedMerger{Key: "gitlab", Merger: gl})
	}
	if len(named) == 0 {
		return nil
	}
	return scmmulti.NewMerger(named...)
}

// scmRefreshTarget is what the running observer offers early-refresh callers.
type scmRefreshTarget interface {
	reviewsvc.ThreadRefresher
	RequestSessionRefresh(sessionID domain.SessionID)
}

// scmReviewRefresher hands early-refresh requests to the SCM observer once it
// is running. Before then, or without any SCM provider, a request is dropped
// and the observer's regular poll picks the change up.
type scmReviewRefresher struct {
	mu     sync.RWMutex
	target scmRefreshTarget
}

// Bind attaches the running observer.
func (r *scmReviewRefresher) Bind(target scmRefreshTarget) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.target = target
	r.mu.Unlock()
}

// RequestReviewRefresh forwards to the bound observer without blocking.
func (r *scmReviewRefresher) RequestReviewRefresh(prURL string) {
	if r == nil {
		return
	}
	r.mu.RLock()
	target := r.target
	r.mu.RUnlock()
	if target != nil {
		target.RequestReviewRefresh(prURL)
	}
}

// RequestSessionRefresh forwards to the bound observer without blocking.
func (r *scmReviewRefresher) RequestSessionRefresh(id domain.SessionID) {
	r.mu.RLock()
	target := r.target
	r.mu.RUnlock()
	if target != nil {
		target.RequestSessionRefresh(id)
	}
}

func closedDone() <-chan struct{} {
	done := make(chan struct{})
	close(done)
	return done
}
