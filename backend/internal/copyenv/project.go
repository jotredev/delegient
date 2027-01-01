package copyenv

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// RegistryDirEnv moves the machine-wide port registry; tests and labs use it.
const RegistryDirEnv = "DELEGIENT_PORT_REGISTRY_DIR"

// DefaultRegistryDir is ~/.delegient/port-offsets, shared by every data dir.
func DefaultRegistryDir() string {
	if dir := os.Getenv(RegistryDirEnv); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".delegient", "port-offsets")
}

// ProjectStore reads the registered projects.
type ProjectStore interface {
	GetProject(ctx context.Context, id string) (domain.ProjectRecord, bool, error)
	ListProjects(ctx context.Context) ([]domain.ProjectRecord, error)
}

// Projects plans the environment of a registered project's copies.
type Projects struct {
	manager Manager
	store   ProjectStore
}

// NewProjects plans with the port registry in registryDir.
func NewProjects(store ProjectStore, registryDir string) *Projects {
	p := &Projects{store: store, manager: Manager{RegistryDir: registryDir}}
	p.manager.Mains = func(ctx context.Context) ([]Input, error) {
		records, err := store.ListProjects(ctx)
		if err != nil {
			return nil, fmt.Errorf("list projects: %w", err)
		}
		inputs := make([]Input, 0, len(records))
		for _, record := range records {
			inputs = append(inputs, input(record, ""))
		}
		return inputs, nil
	}
	return p
}

func input(record domain.ProjectRecord, dir string) Input {
	return Input{MainRoot: record.Path, CopyRoot: dir, ProjectEnv: record.Config.Env, Overrides: record.Config.PortOverrides}
}

func (p *Projects) project(ctx context.Context, id domain.ProjectID) (domain.ProjectRecord, bool, error) {
	record, found, err := p.store.GetProject(ctx, string(id))
	if err != nil {
		return domain.ProjectRecord{}, false, fmt.Errorf("get project %s: %w", id, err)
	}
	return record, found, nil
}

// ForCopy plans the environment of dir, a folder of the project. It is the zero
// Plan for the main folder and for an unknown project.
func (p *Projects) ForCopy(ctx context.Context, id domain.ProjectID, dir string) (Plan, error) {
	if p == nil || id == "" || dir == "" {
		return Plan{}, nil
	}
	record, found, err := p.project(ctx, id)
	if err != nil || !found {
		return Plan{}, err
	}
	plan := p.manager.Plan(ctx, input(record, dir))
	if err := ctx.Err(); err != nil {
		return Plan{}, fmt.Errorf("plan copy environment: %w", err)
	}
	return plan, nil
}

// Variables lists a project's variables for its settings.
func (p *Projects) Variables(ctx context.Context, id domain.ProjectID) ([]Variable, []Problem, bool, error) {
	record, found, err := p.project(ctx, id)
	if err != nil || !found {
		return nil, nil, found, err
	}
	variables, problems := p.manager.Variables(ctx, input(record, ""))
	if err := ctx.Err(); err != nil {
		return nil, nil, false, fmt.Errorf("list port variables: %w", err)
	}
	return variables, problems, true, nil
}
