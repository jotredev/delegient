package copyenv

import (
	"context"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// blocked are the names a .env file never sets in a terminal: they change how
// the shell or a tool runs, so a cloned repository could use them to run code.
var blocked = regexp.MustCompile(`(?i)^((LD|DYLD|GIT|SSH|DELEGIENT|AO|BASH|ZSH|NPM_CONFIG|YARN|PNPM|COREPACK)_.*|PS\d|R?PROMPT.*|PATH|FPATH|CDPATH|HOME|SHELL|SHELLOPTS|BASHOPTS|ENV|ZDOTDIR|IFS|USER|USERNAME|USERPROFILE|LOGNAME|PWD|OLDPWD|SHLVL|TERM|TERMINFO|TMPDIR|TMP|TEMP|COMSPEC|PATHEXT|SYSTEMROOT|APPDATA|LOCALAPPDATA|EDITOR|VISUAL|PAGER|MANPAGER|BROWSER|LESS|LESSOPEN|LESSCLOSE|HISTFILE|GLOBIGNORE|NODE_OPTIONS|NODE_PATH|NODE_REPL_EXTERNAL_MODULE|PYTHONSTARTUP|PYTHONPATH|PYTHONHOME|PYTHONUSERBASE|PERL5OPT|PERL5LIB|PERL5DB|RUBYOPT|RUBYLIB|GEM_HOME|GEM_PATH|JAVA_TOOL_OPTIONS|_JAVA_OPTIONS|JDK_JAVA_OPTIONS|CLASSPATH|MAVEN_OPTS|GRADLE_OPTS|MAKEFLAGS|GOFLAGS|RUSTFLAGS|RUSTC_WRAPPER|KUBECONFIG|AWS_CONFIG_FILE|XDG_CONFIG_HOME|SSLKEYLOGFILE|CLAUDECODE|CLAUDE_CONFIG_DIR|CODEX_HOME)$`)

// Input is one project's main folder and, when there is one, a copy of it.
type Input struct {
	MainRoot string
	CopyRoot string
	// ProjectEnv is the project's configured environment. It wins over .env.
	ProjectEnv map[string]string
	Overrides  map[string]string
}

// Plan is what a copy's terminal or agent receives.
type Plan struct {
	// Files are the .env values, ports moved: secrets, for the person's own
	// terminal only.
	Files map[string]string
	// ProjectEnv is the configured environment with its ports moved, and
	// ConfiguredEnv the same before moving.
	ProjectEnv    map[string]string
	ConfiguredEnv map[string]string
	// Ports are the moved variables that are only a port number: the one thing
	// taken from .env that an agent may see.
	Ports map[string]string
	// Copy says the ports of a copy were worked out: false for the main folder
	// and when the registry failed.
	Copy bool
	// Moved is where each moved port number goes, those only launch.json names
	// included.
	Moved map[int]int
	// EnvPorts are the .env variables that are only a port number, unmoved.
	EnvPorts map[string]string
	// Numbers are the copy's ports after moving.
	Numbers []int
	// Busy are the copy's ports that something else is using.
	Busy []int
	// Reserved are the ports this copy may not take, held by another copy or a
	// main folder whether or not anything listens there yet.
	Reserved []int
	// OwnMain are the numbers in Reserved that only the main folder of the copy's
	// own project holds, and Excepted those of them marked Do not move; the rules
	// in registry.go say which preview may still start on one.
	OwnMain  []int
	Excepted []int
	// RegistryErr says why no port was moved.
	RegistryErr error
	// TooLarge is set when the files give more than a process can start with;
	// Files is then empty and Ports stays.
	TooLarge bool
}

// Variable is how the settings show one variable: names only.
type Variable struct {
	Name  string
	Moved bool
	// Override is the person's correction, if any.
	Override string
	// Conflict is why the variable is left alone: ConflictPorts or ConflictValues.
	Conflict string
}

const (
	// ConflictPorts means a port number is both the project's and a service's.
	ConflictPorts = "ports"
	// ConflictValues means two folders give the variable different values, so
	// one terminal cannot carry it.
	ConflictValues = "values"
)

// Manager plans copies' environments. The zero value moves nothing.
type Manager struct {
	// RegistryDir holds the machine-wide offsets.
	RegistryDir string
	// Mains returns every known project's main folder and configuration.
	Mains func(context.Context) ([]Input, error)
	// Free and Own are overridden in tests.
	Free func(ctx context.Context, port int) bool
	Own  func(ctx context.Context, port int, dir string) bool
}

type scan struct {
	values    map[string]string // one value per name, project env excluded
	conflicts []string          // names whose folders disagree
	project   map[string]string
	refs      []ref
	decisions map[int]decision
	// launchOnly are the ports only launch.json names: reserved, never in a
	// terminal's environment or notice.
	launchOnly map[int]bool
	// fixed are the ports launch.json's previews keep as written: held too.
	fixed    []int
	problems []Problem
	tooLarge bool
}

func read(ctx context.Context, in Input) scan {
	folders, problems := load(ctx, in.MainRoot, in.CopyRoot)
	all := map[string]value{}
	var root map[string]value
	for _, f := range folders {
		if f.dir == "" {
			root = f.values
		}
		for name, v := range f.values {
			// The terminal gets the project's value, so references must too.
			if configured, ok := in.ProjectEnv[name]; ok {
				v = value{text: configured, literal: true, file: v.file}
				f.values[name] = v
			}
			if _, ok := all[name]; !ok {
				all[name] = v
			}
		}
	}
	s := scan{values: map[string]string{}, project: in.ProjectEnv, problems: problems}
	expansion := &expander{ctx: ctx}
	oversized := map[string]bool{}
	differs := map[string]bool{}
	for _, f := range folders {
		for _, name := range slices.Sorted(maps.Keys(f.values)) {
			v := f.values[name]
			if _, configured := in.ProjectEnv[name]; configured {
				continue
			}
			// Never set, so it counts for nothing here. References to it still
			// resolve from the scopes.
			if blocked.MatchString(name) {
				continue
			}
			text, ok := expansion.top(name, v, []map[string]value{f.values, root, all})
			if !ok {
				if !oversized[v.file] {
					oversized[v.file] = true
					s.problems = append(s.problems, Problem{Path: v.file, Reason: ReasonTooBig})
				}
				continue
			}
			s.refs = append(s.refs, refs(name, text)...)
			if previous, ok := s.values[name]; ok && previous != text {
				differs[name] = true
			}
			s.values[name] = text
		}
	}
	for name := range differs {
		delete(s.values, name)
		s.conflicts = append(s.conflicts, name)
	}
	sort.Strings(s.conflicts)
	s.checkTotal(folders)
	for name, text := range in.ProjectEnv {
		s.refs = append(s.refs, refs(name, text)...)
	}
	s.decisions = decide(s.refs, in.Overrides)
	// launch.json only settles numbers nothing else names, so it never changes
	// what a terminal or an agent receives.
	dir := in.CopyRoot
	if dir == "" {
		dir = in.MainRoot
	}
	s.launchOnly = map[int]bool{}
	var launch []ref
	launch, s.fixed = launchPorts(ctx, dir)
	for port, d := range decide(slices.Concat(s.refs, launch), in.Overrides) {
		if _, known := s.decisions[port]; !known {
			s.decisions[port] = d
			s.launchOnly[port] = true
		}
	}
	return s
}

// checkTotal marks the scan when its values are more than one process takes,
// and lists the files they come from.
func (s *scan) checkTotal(folders []folder) {
	total := 0
	for name, text := range s.values {
		total += len(name) + len(text) + 2
	}
	if s.tooLarge = total > maxEnvTotal; !s.tooLarge {
		return
	}
	files := map[string]bool{}
	for _, f := range folders {
		for _, v := range f.values {
			files[v.file] = true
		}
	}
	for _, file := range slices.Sorted(maps.Keys(files)) {
		s.problems = append(s.problems, Problem{Path: file, Reason: ReasonTooBig})
	}
}

func (s scan) ports(move bool) []int {
	var out []int
	for port, d := range s.decisions {
		if d.move == move {
			out = append(out, port)
		}
	}
	sort.Ints(out)
	return out
}

// Variables lists the variables of a project that hold a local port or that
// cannot be passed, and the .env files that were skipped.
func (m *Manager) Variables(ctx context.Context, in Input) ([]Variable, []Problem) {
	s := read(ctx, in)
	byName := map[string]*Variable{}
	get := func(name string) *Variable {
		if byName[name] == nil {
			byName[name] = &Variable{Name: name, Override: in.Overrides[name]}
		}
		return byName[name]
	}
	for _, r := range s.refs {
		v := get(r.name)
		d := s.decisions[r.port]
		v.Moved = v.Moved || d.move
		if d.conflict {
			v.Conflict = ConflictPorts
		}
	}
	for _, name := range s.conflicts {
		get(name).Conflict = ConflictValues
	}
	out := make([]Variable, 0, len(byName))
	for _, v := range byName {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, s.problems
}

// IsCopy reports whether dir is a folder of its own rather than the main one.
func IsCopy(mainRoot, dir string) bool {
	return mainRoot != "" && dir != "" && canonical(mainRoot) != canonical(dir)
}

func canonical(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return filepath.Clean(path)
}

// Plan reads the .env files again and returns the environment of in.CopyRoot.
// A main folder gets an empty plan: it stays as it is.
func (m *Manager) Plan(ctx context.Context, in Input) Plan {
	if m == nil || !IsCopy(in.MainRoot, in.CopyRoot) {
		return Plan{}
	}
	s := read(ctx, in)
	plan := Plan{Files: map[string]string{}, ProjectEnv: maps.Clone(in.ProjectEnv), ConfiguredEnv: in.ProjectEnv, Ports: map[string]string{}}
	moved := m.claim(ctx, in, s, &plan)
	plan.Copy, plan.Moved, plan.EnvPorts = plan.RegistryErr == nil, moved, map[string]string{}
	for name, text := range s.values {
		if _, ok := parsePort(text); ok && portName.MatchString(name) {
			plan.EnvPorts[name] = text
		}
		plan.Files[name] = rewrite(name, text, moved)
		if port, ok := parsePort(text); ok && portName.MatchString(name) && moved[port] != 0 {
			plan.Ports[name] = plan.Files[name]
		}
	}
	for name, text := range plan.ProjectEnv {
		plan.ProjectEnv[name] = rewrite(name, text, moved)
	}
	if s.tooLarge {
		plan.Files, plan.TooLarge = nil, true
	}
	return plan
}

// claim returns where each moved port goes, and records what went wrong.
func (m *Manager) claim(ctx context.Context, in Input, s scan, plan *Plan) map[int]int {
	var want wanted
	base := s.ports(true)
	for _, port := range base {
		if s.launchOnly[port] {
			want.optional = append(want.optional, port)
		} else {
			want.required = append(want.required, port)
		}
	}
	want.fixed = s.fixed
	want.main = canonical(in.MainRoot)
	// A copy that names no port still reads what others hold, best effort.
	nothing := len(base) == 0 && len(want.fixed) == 0
	fail := func(err error) map[int]int {
		if !nothing {
			plan.RegistryErr = err
		}
		return nil
	}
	free, own := m.Free, m.Own
	if free == nil {
		free = portFree
	}
	if own == nil {
		own = listenedFromInside
	}
	// Every main folder keeps its ports, including this project's unmoved ones.
	mains := map[string][]int{}
	addMain := func(root string, found scan) {
		ports := slices.AppendSeq(slices.Clone(found.fixed), maps.Keys(found.decisions))
		slices.Sort(ports)
		mains[canonical(root)] = slices.Compact(ports)
	}
	if m.Mains != nil {
		others, err := m.Mains(ctx)
		if err != nil {
			return fail(err)
		}
		for _, other := range others {
			if ctx.Err() != nil {
				break
			}
			if canonical(other.MainRoot) != canonical(in.MainRoot) {
				addMain(other.MainRoot, read(ctx, Input{MainRoot: other.MainRoot, ProjectEnv: other.ProjectEnv, Overrides: other.Overrides}))
			}
		}
	}
	// s holds the copy's replacements; what the main folder keeps is read from
	// the main folder alone.
	addMain(in.MainRoot, read(ctx, Input{MainRoot: in.MainRoot, ProjectEnv: in.ProjectEnv, Overrides: in.Overrides}))
	reg := registry{dir: m.RegistryDir, lockWait: 2 * time.Second, free: free}
	copyRoot := canonical(in.CopyRoot)
	offset, clashes, onlyMain, err := reg.claim(ctx, copyRoot, want, slices.Concat(knownServicePorts, s.ports(false)), mains)
	if err != nil {
		return fail(err)
	}
	plan.Reserved, plan.OwnMain = slices.Sorted(maps.Keys(clashes)), onlyMain
	plan.Excepted = slices.DeleteFunc(slices.Clone(onlyMain), func(port int) bool { return !s.decisions[port].keep })
	moved := map[int]int{}
	for _, port := range base {
		to := port + offset
		if to > maxPort {
			if !s.launchOnly[port] {
				plan.Busy = append(plan.Busy, port)
			}
			continue
		}
		moved[port] = to
		if s.launchOnly[port] {
			continue
		}
		plan.Numbers = append(plan.Numbers, to)
		if clashes[to] || (!free(ctx, to) && !own(ctx, to, copyRoot)) {
			plan.Busy = append(plan.Busy, to)
		}
	}
	return moved
}

// Redact removes the .env values from an error before it is logged or returned.
func (p Plan) Redact(text string) string {
	for _, v := range p.Files {
		if len(strings.TrimSpace(v)) >= 4 {
			text = strings.ReplaceAll(text, v, "[redacted]")
		}
	}
	return text
}
