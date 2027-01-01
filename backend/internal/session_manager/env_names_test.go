package sessionmanager

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

const (
	sentinelRoot  = "SENTINEL-ROOT-VALUE-91"
	sentinelLocal = "SENTINEL-LOCAL-VALUE-92"
	sentinelWeb   = "SENTINEL-WEB-VALUE-93"
	sentinelOther = "SENTINEL-NONENV-OK-94"
)

func sentinels() []string {
	return []string{sentinelRoot, sentinelLocal, sentinelWeb}
}

func TestProvisionWorkspaceBlocksEnvFilesAndWritesNames(t *testing.T) {
	project := newManagerGitRepo(t)
	writeTestFile(t, filepath.Join(project, ".gitignore"), ".env*\napps/web/.env\nother.settings\n")
	writeTestFile(t, filepath.Join(project, ".worktreeinclude"), ".env*\napps/web/.env\nother.settings\n")
	runManagerGit(t, project, "add", ".gitignore", ".worktreeinclude")
	runManagerGit(t, project, "commit", "-m", "include")
	writeTestFile(t, filepath.Join(project, ".env"), "# main\nexport API_KEY="+sentinelRoot+"\n\nDB_URL=\""+sentinelRoot+"\"\n")
	writeTestFile(t, filepath.Join(project, ".env.local"), "LOCAL_TOKEN="+sentinelLocal+"\n")
	writeTestFile(t, filepath.Join(project, "apps", "web", ".env"), "WEB_SECRET="+sentinelWeb+"\n# comment "+"\n")
	writeTestFile(t, filepath.Join(project, "other.settings"), "plain="+sentinelOther)
	workspace, adapter := newIncludedWorktree(t, project)

	var logs bytes.Buffer
	manager := &Manager{workspace: adapter, logger: slog.New(slog.NewTextHandler(&logs, nil))}
	if err := manager.provisionWorkspace(context.Background(), domain.ProjectRecord{Path: project}, domain.KindWorker, workspace); err != nil {
		t.Fatal(err)
	}

	for _, rel := range []string{".env", ".env.local", "apps/web/.env"} {
		if _, err := os.Lstat(filepath.Join(workspace, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Errorf("%s reached the workspace: %v", rel, err)
		}
	}
	if got, err := os.ReadFile(filepath.Join(workspace, "other.settings")); err != nil || string(got) != "plain="+sentinelOther {
		t.Fatalf("other included file = %q, %v", got, err)
	}

	names, err := os.ReadFile(filepath.Join(workspace, ".delegient", "env-names.txt"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(names), "\n")
	got := strings.Join(lines[1:], "\n")
	want := "\n# .env\nAPI_KEY\nDB_URL\n\n# .env.local\nLOCAL_TOKEN\n\n# apps/web/.env\nWEB_SECRET\n"
	if got != want {
		t.Fatalf("env-names body = %q, want %q", got, want)
	}

	// No value of any source .env* file may appear anywhere in the copy or logs.
	walkErr := filepath.WalkDir(workspace, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Name() == ".git" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, s := range sentinels() {
			if bytes.Contains(data, []byte(s)) {
				t.Errorf("%s contains a .env* value", path)
			}
		}
		return nil
	})
	if walkErr != nil {
		t.Fatal(walkErr)
	}
	for _, s := range sentinels() {
		if strings.Contains(logs.String(), s) {
			t.Errorf("log contains a .env* value: %s", logs.String())
		}
	}
	if !strings.Contains(logs.String(), "apps/web/.env") {
		t.Errorf("warning does not name the blocked path: %s", logs.String())
	}

	// The names file stays out of Git.
	if out := runManagerGit(t, workspace, "check-ignore", ".delegient/env-names.txt"); strings.TrimSpace(out) != ".delegient/env-names.txt" {
		t.Fatalf("env-names.txt is not ignored: %q", out)
	}
}

func TestProvisionWorkspaceWithoutBlockedEnvWritesNoNamesFile(t *testing.T) {
	project := newManagerGitRepo(t)
	writeTestFile(t, filepath.Join(project, ".gitignore"), "other.settings\n")
	writeTestFile(t, filepath.Join(project, ".worktreeinclude"), "other.settings\n")
	runManagerGit(t, project, "add", ".gitignore", ".worktreeinclude")
	runManagerGit(t, project, "commit", "-m", "include")
	writeTestFile(t, filepath.Join(project, "other.settings"), "x")
	workspace, adapter := newIncludedWorktree(t, project)
	if err := (&Manager{workspace: adapter}).provisionWorkspace(context.Background(), domain.ProjectRecord{Path: project}, domain.KindWorker, workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(workspace, ".delegient", "env-names.txt")); !os.IsNotExist(err) {
		t.Fatalf("names file created without a blocked .env*: %v", err)
	}
}

func TestApplySymlinksBlocksEnvFilesAndFoldersHoldingThem(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation requires a host privilege outside this unit test")
	}
	project := t.TempDir()
	workspace := t.TempDir()
	writeTestFile(t, filepath.Join(project, ".env"), "ROOT="+sentinelRoot+"\n")
	writeTestFile(t, filepath.Join(project, "config", ".env.production"), "PROD="+sentinelLocal+"\n")
	writeTestFile(t, filepath.Join(project, "config", "app.json"), "{}")
	writeTestFile(t, filepath.Join(project, "shared", "cache.txt"), "ok")

	var logs bytes.Buffer
	blocked, err := applySymlinks(context.Background(), project, workspace, []string{".env", "config", "shared"}, slog.New(slog.NewTextHandler(&logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(blocked, ",") != ".env,config/.env.production" {
		t.Fatalf("blocked = %v", blocked)
	}
	for _, rel := range []string{".env", "config"} {
		if _, err := os.Lstat(filepath.Join(workspace, rel)); !os.IsNotExist(err) {
			t.Errorf("%s was linked: %v", rel, err)
		}
	}
	info, err := os.Lstat(filepath.Join(workspace, "shared"))
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("shared was not linked: %v, %v", info, err)
	}
	for _, s := range sentinels() {
		if strings.Contains(logs.String(), s) {
			t.Errorf("warning contains a value: %s", logs.String())
		}
	}
	if !strings.Contains(logs.String(), "config") {
		t.Errorf("warning does not name the path: %s", logs.String())
	}
}

func TestEnvVariableNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	writeTestFile(t, path, "\ufeff# comment\n\nA=1\nexport B=\"two words\"\n\texport C=\"quoted # not a comment\"\nD='single value'\nE=\nF=abc123==\nG=\"closed here: ok\" # note\nT='tab'\t# tab comment\n_H1=https://host:8080/p/a.b-c@d%2B,e\n")
	names, err := envVariableNames(context.Background(), filepath.Dir(path), filepath.Base(path))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(names, ","), "A,B,C,D,E,F,G,T,_H1"; got != want {
		t.Fatalf("names = %s, want %s", got, want)
	}
}

func TestApplySymlinksBlocksEnvFilesReachedThroughNestedLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation requires a host privilege outside this unit test")
	}
	project := t.TempDir()
	workspace := t.TempDir()
	writeTestFile(t, filepath.Join(project, ".env"), "ROOT="+sentinelRoot+"\n")
	writeTestFile(t, filepath.Join(project, "secrets", ".env"), "NESTED="+sentinelWeb+"\n")
	writeTestFile(t, filepath.Join(project, "viaDir", "ok.txt"), "ok")
	writeTestFile(t, filepath.Join(project, "viaFile", "ok.txt"), "ok")
	writeTestFile(t, filepath.Join(project, "cycle", "ok.txt"), "ok")
	writeTestFile(t, filepath.Join(project, "plain", "ok.txt"), "ok")
	for link, target := range map[string]string{
		filepath.Join("viaDir", "shared"):      filepath.Join("..", "secrets"),
		filepath.Join("viaFile", "local.conf"): filepath.Join("..", ".env"),
		filepath.Join("cycle", "self"):         "..",
		filepath.Join("brokenDir", ".env"):     "missing-target",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(project, link)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(project, link)); err != nil {
			t.Fatal(err)
		}
	}

	blocked, err := applySymlinks(context.Background(), project, workspace, []string{"viaDir", "viaFile", "cycle", "brokenDir", "plain"}, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"viaDir", "viaFile", "brokenDir"} {
		if _, err := os.Lstat(filepath.Join(workspace, rel)); !os.IsNotExist(err) {
			t.Errorf("%s was linked: %v", rel, err)
		}
	}
	if info, err := os.Lstat(filepath.Join(workspace, "plain")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("plain was not linked: %v, %v", info, err)
	}
	got := strings.Join(uniqueSorted(blocked), ",")
	for _, want := range []string{"viaDir/shared", "viaFile/local.conf", "brokenDir/.env"} {
		if !strings.Contains(got, want) {
			t.Errorf("blocked %q lacks %s", got, want)
		}
	}
}

func TestWriteEnvNamesKeepsUnreadableBlockedPathsWithoutFailing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation requires a host privilege outside this unit test")
	}
	project := newManagerGitRepo(t)
	if err := os.Symlink("missing-target", filepath.Join(project, ".env")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(project, ".env.d"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(project, ".env.local"), "LOCAL_TOKEN="+sentinelLocal+"\n")
	workspace, adapter := newIncludedWorktree(t, project)
	err := writeEnvNames(context.Background(), domain.ProjectRecord{Path: project}, workspace, adapter, []string{".env", ".env.d", ".env.local"}, nil)
	if err != nil {
		t.Fatalf("unreadable blocked path aborted provisioning: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(workspace, ".delegient", "env-names.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# .env\n", "# .env.d\n", "# .env.local\nLOCAL_TOKEN\n"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("env-names.txt lacks %q: %q", want, got)
		}
	}
	if strings.Contains(string(got), sentinelLocal) {
		t.Errorf("env-names.txt contains a value: %q", got)
	}
}

func TestEnvVariableNamesStopsWhenCancelled(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	writeTestFile(t, path, "A=1\n")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := envVariableNames(ctx, filepath.Dir(path), filepath.Base(path)); err == nil {
		t.Fatal("a cancelled read succeeded")
	}
	if _, err := envFilesUnder(ctx, t.TempDir(), "."); err == nil {
		t.Fatal("a cancelled walk succeeded")
	}
}

func TestWriteEnvNamesNeverWritesThroughALinkTheBranchPlanted(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation requires a host privilege outside this unit test")
	}
	for _, layout := range []string{"file link", "folder link"} {
		t.Run(layout, func(t *testing.T) {
			project := newManagerGitRepo(t)
			writeTestFile(t, filepath.Join(project, ".env"), "KEY="+sentinelRoot+"\n")
			workspace, adapter := newIncludedWorktree(t, project)
			outside := t.TempDir()
			victim := filepath.Join(outside, "victim.txt")
			writeTestFile(t, victim, "keep me")
			link := filepath.Join(workspace, ".delegient", "env-names.txt")
			if layout == "file link" {
				if err := os.MkdirAll(filepath.Join(workspace, ".delegient"), 0o750); err != nil {
					t.Fatal(err)
				}
			} else {
				writeTestFile(t, filepath.Join(outside, "env-names.txt"), "keep me")
				victim = filepath.Join(outside, "env-names.txt")
				link = filepath.Join(workspace, ".delegient")
			}
			target := victim
			if layout == "folder link" {
				target = outside
			}
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
			err := writeEnvNames(context.Background(), domain.ProjectRecord{Path: project}, workspace, adapter, []string{".env"}, nil)
			if !errors.Is(err, errEnvNamesConflict) {
				t.Fatalf("a planted link was not reported as a conflict: %v", err)
			}
			if got, readErr := os.ReadFile(victim); readErr != nil || string(got) != "keep me" {
				t.Fatalf("outside file changed: %q, %v", got, readErr)
			}
			if info, statErr := os.Lstat(link); statErr != nil || info.Mode()&os.ModeSymlink == 0 {
				t.Fatalf("the branch's link was removed: %v, %v", info, statErr)
			}
		})
	}
}

func TestWriteEnvNamesKeepsAFileTheBranchOwns(t *testing.T) {
	project := newManagerGitRepo(t)
	writeTestFile(t, filepath.Join(project, ".env"), "KEY=1\n")
	workspace, adapter := newIncludedWorktree(t, project)
	writeTestFile(t, filepath.Join(workspace, ".delegient"), "versioned by the branch")
	err := writeEnvNames(context.Background(), domain.ProjectRecord{Path: project}, workspace, adapter, []string{".env"}, nil)
	if !errors.Is(err, errEnvNamesConflict) {
		t.Fatalf("a file at .delegient was not reported as a conflict: %v", err)
	}
	if got, readErr := os.ReadFile(filepath.Join(workspace, ".delegient")); readErr != nil || string(got) != "versioned by the branch" {
		t.Fatalf("the branch's file changed: %q, %v", got, readErr)
	}
}

func TestWriteEnvNamesReplacesItsOwnEarlierCopyOnResume(t *testing.T) {
	project := newManagerGitRepo(t)
	writeTestFile(t, filepath.Join(project, ".env"), "FIRST=1\n")
	workspace, adapter := newIncludedWorktree(t, project)
	record := domain.ProjectRecord{Path: project}
	if err := writeEnvNames(context.Background(), record, workspace, adapter, []string{".env"}, nil); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(project, ".env"), "SECOND=1\n")
	if err := writeEnvNames(context.Background(), record, workspace, adapter, []string{".env"}, nil); err != nil {
		t.Fatalf("provisioning again failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(workspace, ".delegient", "env-names.txt"))
	if err != nil || !strings.Contains(string(got), "SECOND") || strings.Contains(string(got), "FIRST") {
		t.Fatalf("names file = %q, %v", got, err)
	}
}

func TestWriteEnvNamesDoesNotTouchTheWorkspaceWhenCancelled(t *testing.T) {
	project := newManagerGitRepo(t)
	writeTestFile(t, filepath.Join(project, ".env"), "KEY=1\n")
	workspace, adapter := newIncludedWorktree(t, project)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := writeEnvNames(ctx, domain.ProjectRecord{Path: project}, workspace, adapter, []string{".env"}, nil); err == nil {
		t.Fatal("a cancelled write succeeded")
	}
	if _, err := os.Lstat(filepath.Join(workspace, ".delegient")); !os.IsNotExist(err) {
		t.Fatalf("the workspace was modified after cancellation: %v", err)
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if err := prepareEnvNamesFolder(ctx, root); err == nil {
		t.Error("prepareEnvNamesFolder ignored a cancelled context")
	}
	if err := publishEnvNames(ctx, root, "x"); err == nil {
		t.Error("publishEnvNames ignored a cancelled context")
	}
}

func TestApplySymlinksBlocksAChainOfLinksThroughAnEnvFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation requires a host privilege outside this unit test")
	}
	project := t.TempDir()
	workspace := t.TempDir()
	writeTestFile(t, filepath.Join(project, "secrets", "local.conf"), "TOKEN="+sentinelLocal+"\n")
	writeTestFile(t, filepath.Join(project, "config", "ok.txt"), "ok")
	for link, target := range map[string]string{
		".env.local":                          filepath.Join("secrets", "local.conf"),
		filepath.Join("config", "local.conf"): filepath.Join("..", ".env.local"),
	} {
		if err := os.Symlink(target, filepath.Join(project, link)); err != nil {
			t.Fatal(err)
		}
	}
	blocked, err := applySymlinks(context.Background(), project, workspace, []string{"config"}, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Lstat(filepath.Join(workspace, "config")); !os.IsNotExist(statErr) {
		t.Fatalf("a folder reaching a .env* through a chain of links was linked: %v", statErr)
	}
	if strings.Join(blocked, ",") != "config/local.conf" {
		t.Fatalf("blocked = %v", blocked)
	}
}

func TestLinkChainLoopIsRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation requires a host privilege outside this unit test")
	}
	dir := t.TempDir()
	if err := os.Symlink("b", filepath.Join(dir, "a")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a", filepath.Join(dir, "b")); err != nil {
		t.Fatal(err)
	}
	if _, err := linkChainPassesThroughEnv(context.Background(), filepath.Join(dir, "a")); err == nil {
		t.Fatal("a loop of links was not refused")
	}
}

// Every shape the reviews found, plus the strict-reader rules: one bad line
// leaves the whole file with zero names.
var undelimitableEnvFiles = map[string]string{
	"BOM then multi-line double quote": "\ufeffPRIVATE_KEY=\"start\nabc123==\nend\"\nAFTER=1\n",
	"multi-line double quote":          "KEY=\"start\nSENTINEL_INNER_LINE==\nend\"\n",
	"multi-line single quote":          "KEY='start\nSENTINEL_INNER_LINE==\nend'\n",
	"backtick":                         "KEY=`start\nSENTINEL_INNER_LINE==\nend`\n",
	"ansi-c quote":                     "export KEY=$'start\nSENTINEL_INNER_LINE==\nend'\nAFTER=1\n",
	"escaped ansi-c quote":             "export ESC=$'it\\'s\nSENTINEL_INNER_LINE==\nend'\n",
	"locale quote":                     "KEY=$\"start\nSENTINEL_INNER_LINE==\nend\"\n",
	"substitution":                     "SUB=$(\nSENTINEL_INNER_LINE==\n)\n",
	"subshell":                         "ARR=(\nSENTINEL_INNER_LINE==\n)\n",
	"array opened, closed on the last element": "TOKENS=(\nYWJjZA==)\n",
	"array on one line":                        "ARR=(one two)\n",
	"array opened with a value":                "ARR=(one\nSENTINEL_INNER_LINE==)\n",
	"space in an unquoted value":               "A=b c\n",
	"dollar":                                   "A=$HOME\n",
	"semicolon":                                "A=a;b\n",
	"ampersand":                                "A=a&b\n",
	"pipe":                                     "A=a|b\n",
	"redirect":                                 "A=a>b\n",
	"glob":                                     "A=*\n",
	"question mark":                            "A=a?b\n",
	"tilde":                                    "A=~/x\n",
	"hash inside":                              "A=a#b\n",
	"braces":                                   "A={x}\n",
	"brackets":                                 "A=[x]\n",
	"unquoted trailing comment":                "A=b # c\n",
	"command substitution in doubles":          "A=\"a $(cmd) b\"\n",
	"backtick in doubles":                      "A=\"a `cmd` b\"\n",
	"parameter expansion with a nested quote":            "export TOKEN=\"${TOKEN:-\"\nYWJjZA==\n# end\"}\"\n",
	"parameter expansion on one line":                    "A=\"${HOME}\"\n",
	"variable in doubles":                                "A=\"$HOME/x\"\n",
	"command substitution in doubles, one line":          "A=\"$(cmd)\"\n",
	"escaped quote inside doubles":                       "A=\"x\\\"y\"\n",
	"backslash inside doubles":                           "A=\"C:\\\\dir\"\n",
	"escaped dollar inside doubles":                      "A=\"cost \\$5\"\n",
	"second double quote before the end":                 "A=\"x\"y\"\n",
	"hash glued to the closing quote and a continuation": "export TOKEN=\"prefix\"#\\\nYWJjZA==\n",
	"hash glued to a single quote":                       "A='x'#c\n",
	"letters after the closing quote then a comment":     "A=\"x\"y # c\n",
	"single quote, hash glued, continuation":             "export TOKEN='prefix'#\\\nYWJjZA==\n",
	"backslash right after the closing quote":            "A=\"x\"\\\nYWJjZA==\n",
	"backslash after a space after the closing quote":    "A=\"x\" \\\nYWJjZA==\n",
	"hash glued to a double quote, no continuation":      "A=\"x\"#c\n",
	"heredoc":                        "TEXT=$(cat <<EOF\nSENTINEL_INNER_LINE==\nEOF\n)\n",
	"continuation":                   "CONT=abc\\\nSENTINEL_INNER_LINE==1\nLAST=1\n",
	"continuation then quote":        "export KEY=\\\n\"start\nSENTINEL_INNER_LINE==\nend\"\nLAST=1\n",
	"even backslashes":               "PATHISH=C:\\\\\nLAST=1\n",
	"stray token":                    "ghp_abc123tokenvalue\n",
	"line without equals":            "BARE\n",
	"spaces around equals":           "C = 3\n",
	"name with a dot":                "D.E=1\n",
	"rejected name opens a quote":    "bad name=\"start\nSENTINEL_INNER_LINE==\nend\"\nAFTER=1\n",
	"quote that never closes":        "KEY=\"start\nAFTER=1\n",
	"text after the closing quote":   "KEY=\"a\"b\n",
	"quote inside an unquoted value": "KEY=a\"b\n",
	// python-dotenv reads \' as an escaped quote, so the value goes on.
	"escaped single quote over three lines": "TOKEN='inicio\\'\nYWJjZA==\n# fin'\n",
	"backslash at the start of singles":     "A='\\x'\n",
	"backslash in the middle of singles":    "A='x\\y'\n",
	"backslash at the end of singles":       "A='x\\'\n",
	"backslash in singles then a comment":   "export A='x\\' # c\nYWJjZA==\n",
	"bare base64 token":                     "YWJjZA==\n",
	"unquoted value starting with equals":   "A==x\n",
	"spaces before a leading equals":        "A= =x\n",
	// A base64 key of 32 bytes ends in one "=" and looks like an empty
	// assignment of a mixed-case name.
	"bare base64 key with one equals":    "q7ZkP2mXvT9bLcR4nYhG6sWdJ8aFeU3oKiB5tMxHzQy=\n",
	"exported empty lowercase name":      "export token=\n",
	"empty lowercase name and a comment": "token= # c\n",
}

func TestEnvVariableNamesListsNothingWhenAnyLineIsOutsideTheStrictShape(t *testing.T) {
	for name, content := range undelimitableEnvFiles {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), ".envrc")
			// A good line first: it must not be listed either.
			writeTestFile(t, path, "BEFORE=1\n"+content)
			names, err := envVariableNames(context.Background(), filepath.Dir(path), filepath.Base(path))
			if !errors.Is(err, errUndelimitableValue) || len(names) != 0 {
				t.Fatalf("names = %v, err = %v", names, err)
			}
		})
	}
}

func TestProvisionWorkspaceNeverWritesAValueOfAnUndelimitableEnvFile(t *testing.T) {
	for name, content := range undelimitableEnvFiles {
		t.Run(name, func(t *testing.T) {
			project := newManagerGitRepo(t)
			writeTestFile(t, filepath.Join(project, ".gitignore"), ".env*\n")
			writeTestFile(t, filepath.Join(project, ".worktreeinclude"), ".env*\n")
			runManagerGit(t, project, "add", ".gitignore", ".worktreeinclude")
			runManagerGit(t, project, "commit", "-m", "include env")
			writeTestFile(t, filepath.Join(project, ".envrc"), content)
			workspace, adapter := newIncludedWorktree(t, project)
			if err := (&Manager{workspace: adapter}).provisionWorkspace(context.Background(), domain.ProjectRecord{Path: project}, domain.KindWorker, workspace); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(filepath.Join(workspace, ".delegient", "env-names.txt"))
			if err != nil {
				t.Fatal(err)
			}
			if want := envNamesHeader + "\n\n# .envrc\n"; string(got) != want {
				t.Fatalf("names file = %q, want only the header %q", got, want)
			}
			if _, err := os.Lstat(filepath.Join(workspace, ".envrc")); !os.IsNotExist(err) {
				t.Fatalf(".envrc reached the workspace: %v", err)
			}
		})
	}
}

func TestWriteEnvNamesListsOnlyTheHeaderForAnUndelimitableFile(t *testing.T) {
	project := newManagerGitRepo(t)
	writeTestFile(t, filepath.Join(project, ".envrc"), "export KEY=$'start\nSENTINEL_INNER_LINE==\nend'\n")
	workspace, adapter := newIncludedWorktree(t, project)
	if err := writeEnvNames(context.Background(), domain.ProjectRecord{Path: project}, workspace, adapter, []string{".envrc"}, nil); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(workspace, ".delegient", "env-names.txt"))
	if err != nil || !strings.Contains(string(got), "# .envrc\n") || strings.Contains(string(got), "SENTINEL") || strings.Contains(string(got), "KEY") {
		t.Fatalf("names file = %q, %v", got, err)
	}
}

func TestWriteEnvNamesKeepsWhatARestoreBroughtBack(t *testing.T) {
	project := newManagerGitRepo(t)
	writeTestFile(t, filepath.Join(project, ".env"), "KEY=1\n")
	// A versioned .delegient file, as a branch can carry it.
	writeTestFile(t, filepath.Join(project, ".delegient"), "versioned content")
	runManagerGit(t, project, "add", ".delegient")
	runManagerGit(t, project, "commit", "-m", "version .delegient")
	workspace, adapter := newIncludedWorktree(t, project)
	err := writeEnvNames(context.Background(), domain.ProjectRecord{Path: project}, workspace, adapter, []string{".env"}, nil)
	if !errors.Is(err, errEnvNamesConflict) {
		t.Fatalf("a versioned .delegient was not reported as a conflict: %v", err)
	}
	if got, readErr := os.ReadFile(filepath.Join(workspace, ".delegient")); readErr != nil || string(got) != "versioned content" {
		t.Fatalf("versioned file changed: %q, %v", got, readErr)
	}
	if out := runManagerGit(t, workspace, "status", "--porcelain"); strings.TrimSpace(out) != "" {
		t.Fatalf("the worktree has changes a commit could pick up: %q", out)
	}

}

func TestWriteEnvNamesKeepsContentARestoreRecoveredInsideDelegient(t *testing.T) {
	project := newManagerGitRepo(t)
	writeTestFile(t, filepath.Join(project, ".env"), "KEY=1\n")
	workspace, adapter := newIncludedWorktree(t, project)
	writeTestFile(t, filepath.Join(workspace, ".delegient", "recovered.txt"), "recovered by ApplyPreserved")
	if err := writeEnvNames(context.Background(), domain.ProjectRecord{Path: project}, workspace, adapter, []string{".env"}, nil); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(workspace, ".delegient", "recovered.txt")); err != nil || string(got) != "recovered by ApplyPreserved" {
		t.Fatalf("restored content changed: %q, %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(workspace, ".delegient", "env-names.txt")); err != nil || !strings.Contains(string(got), "# .env\nKEY\n") {
		t.Fatalf("names file = %q, %v", got, err)
	}
}

func TestWriteEnvNamesRefusesWhenTheBranchReIncludesTheFile(t *testing.T) {
	project := newManagerGitRepo(t)
	writeTestFile(t, filepath.Join(project, ".env"), "KEY=1\n")
	workspace, adapter := newIncludedWorktree(t, project)
	writeTestFile(t, filepath.Join(workspace, ".gitignore"), "!/.delegient/env-names.txt\n")
	err := writeEnvNames(context.Background(), domain.ProjectRecord{Path: project}, workspace, adapter, []string{".env"}, nil)
	if err == nil {
		t.Fatal("the names file was published although Git does not ignore it")
	}
	if _, statErr := os.Lstat(filepath.Join(workspace, ".delegient", "env-names.txt")); !os.IsNotExist(statErr) {
		t.Fatalf("names file exists: %v", statErr)
	}
}

func TestApplySymlinksSkipsAFolderItCannotInspect(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs POSIX permissions and a non-root user")
	}
	project := t.TempDir()
	workspace := t.TempDir()
	writeTestFile(t, filepath.Join(project, "config", "app.json"), "{}")
	if err := os.Chmod(filepath.Join(project, "config"), 0o111); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(project, "config"), 0o750) })
	var logs bytes.Buffer
	if _, err := applySymlinks(context.Background(), project, workspace, []string{"config"}, slog.New(slog.NewTextHandler(&logs, nil))); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(workspace, "config")); !os.IsNotExist(err) {
		t.Fatalf("a folder that could not be inspected was linked: %v", err)
	}
	if !strings.Contains(logs.String(), "config") {
		t.Errorf("no warning for the skipped folder: %s", logs.String())
	}
}

// failingExcludeWorkspace is a workspace whose AddExclude always fails; every
// other method would panic on the nil embedded interface.
type failingExcludeWorkspace struct{ ports.Workspace }

func (failingExcludeWorkspace) AddExclude(context.Context, ports.WorkspaceInfo, ...string) error {
	return errors.New("exclude unavailable")
}

func newEnvOnlyProject(t *testing.T) string {
	t.Helper()
	project := newManagerGitRepo(t)
	writeTestFile(t, filepath.Join(project, ".gitignore"), ".env*\n")
	runManagerGit(t, project, "add", ".gitignore")
	runManagerGit(t, project, "commit", "-m", "ignore env")
	writeTestFile(t, filepath.Join(project, ".env"), "ONLY_LINK="+sentinelRoot+"\n")
	return project
}

func TestProvisionWorkspaceListsNamesWhenOnlySymlinksBlock(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation requires a host privilege outside this unit test")
	}
	project := newEnvOnlyProject(t) // no .worktreeinclude: only the symlinks entry names .env
	workspace, adapter := newIncludedWorktree(t, project)
	record := domain.ProjectRecord{Path: project, Config: domain.ProjectConfig{Symlinks: []string{".env"}}}
	if err := (&Manager{workspace: adapter}).provisionWorkspace(context.Background(), record, domain.KindWorker, workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(workspace, ".env")); !os.IsNotExist(err) {
		t.Fatalf(".env reached the workspace: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(workspace, ".delegient", "env-names.txt"))
	if err != nil || !strings.Contains(string(got), "# .env\nONLY_LINK\n") || strings.Contains(string(got), sentinelRoot) {
		t.Fatalf("names file = %q, %v", got, err)
	}
}

func TestProvisionWorkspaceListsAPathBlockedByBothRoutesOnce(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation requires a host privilege outside this unit test")
	}
	project := newEnvOnlyProject(t)
	writeTestFile(t, filepath.Join(project, ".worktreeinclude"), ".env\n")
	runManagerGit(t, project, "add", ".worktreeinclude")
	runManagerGit(t, project, "commit", "-m", "include env")
	workspace, adapter := newIncludedWorktree(t, project)
	record := domain.ProjectRecord{Path: project, Config: domain.ProjectConfig{Symlinks: []string{".env"}}}
	if err := (&Manager{workspace: adapter}).provisionWorkspace(context.Background(), record, domain.KindWorker, workspace); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(workspace, ".delegient", "env-names.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(got), "# .env\n"); n != 1 {
		t.Fatalf("path listed %d times: %q", n, got)
	}
}

func TestProvisionWorkspaceWritesNoNamesWithoutProtection(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation requires a host privilege outside this unit test")
	}
	for name, workspaceAdapter := range map[string]ports.Workspace{
		"no adapter":       nil,
		"AddExclude fails": failingExcludeWorkspace{},
	} {
		t.Run(name, func(t *testing.T) {
			project := newEnvOnlyProject(t)
			workspace := newIncludeWorkspace(t, project)
			record := domain.ProjectRecord{Path: project, Config: domain.ProjectConfig{Symlinks: []string{".env"}}}
			err := (&Manager{workspace: workspaceAdapter}).provisionWorkspace(context.Background(), record, domain.KindWorker, workspace)
			if err == nil {
				t.Fatal("provisioning succeeded without a way to keep the names file out of Git")
			}
			// The failure must come from writeEnvNames, not from an earlier step.
			if !strings.Contains(err.Error(), ".env names:") {
				t.Fatalf("provisioning failed before writeEnvNames: %v", err)
			}
			if _, statErr := os.Lstat(filepath.Join(workspace, ".delegient", "env-names.txt")); !os.IsNotExist(statErr) {
				t.Fatalf("names file written: %v", statErr)
			}
		})
	}
}

func TestApplySymlinksResolvesEachHopFromTheRealDirectoryOfTheLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation requires a host privilege outside this unit test")
	}
	project := t.TempDir()
	workspace := t.TempDir()
	writeTestFile(t, filepath.Join(project, "real", "secret.txt"), "TOKEN="+sentinelLocal+"\n")
	writeTestFile(t, filepath.Join(project, "real", "config", "ok.txt"), "ok")
	// The exact chain from the review: config -> real/config, whose local.conf
	// -> ../alias -> .env.local -> secret.txt. A path cleaned before the links
	// are followed would look for "alias" at the project root and miss it.
	for link, target := range map[string]string{
		"config": filepath.Join("real", "config"),
		filepath.Join("real", "config", "local.conf"): filepath.Join("..", "alias"),
		filepath.Join("real", "alias"):                ".env.local",
		filepath.Join("real", ".env.local"):           "secret.txt",
	} {
		if err := os.Symlink(target, filepath.Join(project, link)); err != nil {
			t.Fatal(err)
		}
	}
	blocked, err := applySymlinks(context.Background(), project, workspace, []string{"config"}, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Lstat(filepath.Join(workspace, "config")); !os.IsNotExist(statErr) {
		t.Fatalf("config was linked and exposes the value of .env.local: %v", statErr)
	}
	if len(blocked) != 1 || !strings.HasSuffix(blocked[0], "local.conf") {
		t.Fatalf("blocked = %v", blocked)
	}
}

func TestLinkChainDoesNotMistakeAnUnrelatedAliasForTheTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation requires a host privilege outside this unit test")
	}
	project := t.TempDir()
	writeTestFile(t, filepath.Join(project, "real", "alias"), "plain")
	writeTestFile(t, filepath.Join(project, "real", "config", "ok.txt"), "ok")
	if err := os.Symlink(filepath.Join("real", "config"), filepath.Join(project, "config")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "alias"), filepath.Join(project, "real", "config", "local.conf")); err != nil {
		t.Fatal(err)
	}
	found, err := envFilesUnder(context.Background(), project, "config")
	if err != nil || len(found) != 0 {
		t.Fatalf("found = %v, err = %v", found, err)
	}
}

func TestLinkChainStopsWhenCancelled(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation requires a host privilege outside this unit test")
	}
	dir := t.TempDir()
	if err := os.Symlink("b", filepath.Join(dir, "a")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("c", filepath.Join(dir, "b")); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, "c"), "x")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := linkChainPassesThroughEnv(ctx, filepath.Join(dir, "a")); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestProvisionWorkspaceKeepsAListingThatDelegientDidNotWrite(t *testing.T) {
	project := newManagerGitRepo(t)
	writeTestFile(t, filepath.Join(project, ".gitignore"), ".env*\n.delegient/env-names.txt\n")
	writeTestFile(t, filepath.Join(project, ".worktreeinclude"), ".env*\n.delegient/env-names.txt\n")
	runManagerGit(t, project, "add", ".gitignore", ".worktreeinclude")
	runManagerGit(t, project, "commit", "-m", "include both")
	writeTestFile(t, filepath.Join(project, ".env"), "KEY=1\n")
	writeTestFile(t, filepath.Join(project, ".delegient", "env-names.txt"), "my own notes, not a Delegient listing\n")
	workspace, adapter := newIncludedWorktree(t, project)
	err := (&Manager{workspace: adapter}).provisionWorkspace(context.Background(), domain.ProjectRecord{Path: project}, domain.KindWorker, workspace)
	if !errors.Is(err, errEnvNamesConflict) {
		t.Fatalf("a foreign listing was not reported as a conflict: %v", err)
	}
	if got, readErr := os.ReadFile(filepath.Join(workspace, ".delegient", "env-names.txt")); readErr != nil || string(got) != "my own notes, not a Delegient listing\n" {
		t.Fatalf("the foreign file changed: %q, %v", got, readErr)
	}
}

func TestIsEnvFileNameIgnoresCase(t *testing.T) {
	for _, name := range []string{".env", ".ENV", ".Env.local", ".ENVRC", ".eNv.production", ".env"} {
		if !isEnvFileName(name) {
			t.Errorf("%q is not recognised as a .env* file", name)
		}
	}
	for _, name := range []string{"env", "envrc", ".en", ".e", "", "my.env", "app.settings"} {
		if isEnvFileName(name) {
			t.Errorf("%q was recognised as a .env* file", name)
		}
	}
}

// On a volume that does not tell cases apart (the macOS default) ".ENV" opens
// the real ".env"; on one that does, it simply does not exist. Either way the
// values must not be linked.
func TestApplySymlinksBlocksADifferentCaseOfAnEnvFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation requires a host privilege outside this unit test")
	}
	project := t.TempDir()
	workspace := t.TempDir()
	writeTestFile(t, filepath.Join(project, ".env"), "ROOT="+sentinelRoot+"\n")
	writeTestFile(t, filepath.Join(project, "config", "ok.txt"), "ok")
	if err := os.Symlink(filepath.Join("..", ".ENV"), filepath.Join(project, "config", "local.conf")); err != nil {
		t.Fatal(err)
	}
	insensitive := false
	if _, err := os.Stat(filepath.Join(project, ".ENV")); err == nil {
		insensitive = true
	}
	blocked, err := applySymlinks(context.Background(), project, workspace, []string{".ENV", "config"}, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{".ENV", ".env", "config"} {
		if _, statErr := os.Lstat(filepath.Join(workspace, rel)); !os.IsNotExist(statErr) {
			t.Errorf("%s was linked (case-insensitive volume: %v): %v", rel, insensitive, statErr)
		}
	}
	if insensitive && len(blocked) == 0 {
		t.Fatal("the volume maps .ENV to .env but nothing was blocked")
	}
}

// These files really are named in capitals, so the result does not depend on
// whether the volume tells cases apart.
func TestApplySymlinksBlocksEnvFilesNamedInCapitals(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation requires a host privilege outside this unit test")
	}
	project := t.TempDir()
	workspace := t.TempDir()
	writeTestFile(t, filepath.Join(project, ".ENV"), "ROOT="+sentinelRoot+"\n")
	writeTestFile(t, filepath.Join(project, "other", ".Env.Local"), "LOCAL="+sentinelLocal+"\n")
	writeTestFile(t, filepath.Join(project, "config", "ok.txt"), "ok")
	writeTestFile(t, filepath.Join(project, "plain", "ok.txt"), "ok")
	if err := os.Symlink(filepath.Join("..", ".ENV"), filepath.Join(project, "config", "local.conf")); err != nil {
		t.Fatal(err)
	}
	blocked, err := applySymlinks(context.Background(), project, workspace, []string{".ENV", "other", "config", "plain"}, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{".ENV", "other", "config"} {
		if _, statErr := os.Lstat(filepath.Join(workspace, rel)); !os.IsNotExist(statErr) {
			t.Errorf("%s was linked: %v", rel, statErr)
		}
	}
	if info, statErr := os.Lstat(filepath.Join(workspace, "plain")); statErr != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("plain was not linked: %v, %v", info, statErr)
	}
	if got := strings.Join(uniqueSorted(blocked), ","); got != ".ENV,config/local.conf,other/.Env.Local" {
		t.Fatalf("blocked = %s", got)
	}
}

func TestCopyWorktreeIncludeBlocksEnvFilesNamedInCapitals(t *testing.T) {
	project := newManagerGitRepo(t)
	writeTestFile(t, filepath.Join(project, ".gitignore"), ".ENV\napps/.Env.Production\napp.settings\n")
	writeTestFile(t, filepath.Join(project, ".worktreeinclude"), ".ENV\napps/.Env.Production\napp.settings\n")
	runManagerGit(t, project, "add", ".gitignore", ".worktreeinclude")
	runManagerGit(t, project, "commit", "-m", "include")
	writeTestFile(t, filepath.Join(project, ".ENV"), "ROOT="+sentinelRoot+"\n")
	writeTestFile(t, filepath.Join(project, "apps", ".Env.Production"), "PROD="+sentinelLocal+"\n")
	writeTestFile(t, filepath.Join(project, "app.settings"), "plain="+sentinelOther)
	workspace, adapter := newIncludedWorktree(t, project)
	blocked, err := copyWorktreeInclude(context.Background(), domain.ProjectRecord{Path: project}, workspace, adapter, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{".ENV", "apps/.Env.Production"} {
		if _, statErr := os.Lstat(filepath.Join(workspace, filepath.FromSlash(rel))); !os.IsNotExist(statErr) {
			t.Errorf("%s was copied: %v", rel, statErr)
		}
	}
	if got, readErr := os.ReadFile(filepath.Join(workspace, "app.settings")); readErr != nil || string(got) != "plain="+sentinelOther {
		t.Fatalf("other included file = %q, %v", got, readErr)
	}
	if got := strings.Join(uniqueSorted(blocked), ","); got != ".ENV,apps/.Env.Production" {
		t.Fatalf("blocked = %s", got)
	}
}

func TestEnvVariableNamesAcceptsAQuotedValueFollowedByASeparatedComment(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".envrc")
	writeTestFile(t, path, "export TOKEN=\"prefix\" # a comment that ends with a backslash \\\nNEXT='x'\t#\tcomment\nLAST=\"y\"   # c\n")
	names, err := envVariableNames(context.Background(), filepath.Dir(path), filepath.Base(path))
	if err != nil || strings.Join(names, ",") != "TOKEN,NEXT,LAST" {
		t.Fatalf("names = %v, err = %v", names, err)
	}
}

func TestEnvVariableNamesAcceptsTheWholeGrammar(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".envrc")
	writeTestFile(t, path, "UNQUOTED=abc123==\nDOUBLE=\"two words, with: punctuation! and 'single' quotes\"\nSINGLE='raw $HOME `x` \"d\"'\nEMPTY=\nSPACED=\"v\" # comment\nTABBED='v'\t# comment\nexport EXPORTED=\"ok\"\n")
	names, err := envVariableNames(context.Background(), filepath.Dir(path), filepath.Base(path))
	if err != nil || strings.Join(names, ",") != "UNQUOTED,DOUBLE,SINGLE,EMPTY,SPACED,TABBED,EXPORTED" {
		t.Fatalf("names = %v, err = %v", names, err)
	}
}

func TestEnvVariableNamesKeepsAValueThatEndsWithEquals(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	writeTestFile(t, path, "KEY=abc123==\nQUOTED=\"=x\"\n")
	names, err := envVariableNames(context.Background(), filepath.Dir(path), filepath.Base(path))
	if err != nil || strings.Join(names, ",") != "KEY,QUOTED" {
		t.Fatalf("names = %v, err = %v", names, err)
	}
}

func TestProvisionWorkspaceNeverOpensAnEnvLinkThatLeavesTheProject(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation requires a host privilege outside this unit test")
	}
	project := newManagerGitRepo(t)
	writeTestFile(t, filepath.Join(project, ".gitignore"), ".env*\nsecrets/\n")
	writeTestFile(t, filepath.Join(project, ".worktreeinclude"), ".env*\n")
	runManagerGit(t, project, "add", ".gitignore", ".worktreeinclude")
	runManagerGit(t, project, "commit", "-m", "include env")
	outside := filepath.Join(t.TempDir(), "outside.conf")
	writeTestFile(t, outside, "OUTSIDE_NAME="+sentinelLocal+"\n")
	writeTestFile(t, filepath.Join(project, "secrets", "inside.conf"), "INSIDE_NAME="+sentinelRoot+"\n")
	relOutside, err := filepath.Rel(project, outside)
	if err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{
		".env.local":    outside,
		".env.relative": relOutside,
		// Links that stay inside the project are still read, absolute or not.
		".env.inside":   filepath.Join(project, "secrets", "inside.conf"),
		".env.shortcut": filepath.Join("secrets", "inside.conf"),
	} {
		if err := os.Symlink(target, filepath.Join(project, link)); err != nil {
			t.Fatal(err)
		}
	}
	workspace, adapter := newIncludedWorktree(t, project)
	if err := (&Manager{workspace: adapter}).provisionWorkspace(context.Background(), domain.ProjectRecord{Path: project}, domain.KindWorker, workspace); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(workspace, ".delegient", "env-names.txt"))
	if err != nil {
		t.Fatal(err)
	}
	want := envNamesHeader + "\n\n# .env.inside\nINSIDE_NAME\n\n# .env.local\n\n# .env.relative\n\n# .env.shortcut\nINSIDE_NAME\n"
	if string(got) != want {
		t.Fatalf("names file = %q, want %q", got, want)
	}
}

func TestSymlinksWalkFoldersNamedLikeEnvFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation requires a host privilege outside this unit test")
	}
	for name, tc := range map[string]struct {
		file, listing string
		links         bool
	}{
		"holding an env file": {file: ".env.local", listing: "\n\n# config/.envs/.env.local\nDEEP_NAME\n"},
		"holding plain files": {file: "app.conf"},
		// The walk visits the folder once, under the first name it meets.
		"env file behind links to the folder":    {file: ".env.local", links: true, listing: "\n\n# config/.env.alias/.env.local\nDEEP_NAME\n"},
		"plain files behind links to the folder": {file: "app.conf", links: true},
	} {
		t.Run(name, func(t *testing.T) {
			project := newManagerGitRepo(t)
			writeTestFile(t, filepath.Join(project, "config", ".envs", tc.file), "DEEP_NAME=1\n")
			if tc.links {
				// A link to such a folder, and a chain through that link, are
				// folders too.
				for link, target := range map[string]string{
					filepath.Join("config", ".env.alias"): ".envs",
					filepath.Join("config", "alias"):      ".env.alias",
				} {
					if err := os.Symlink(target, filepath.Join(project, link)); err != nil {
						t.Fatal(err)
					}
				}
			}
			workspace, adapter := newIncludedWorktree(t, project)
			record := domain.ProjectRecord{Path: project, Config: domain.ProjectConfig{Symlinks: []string{"config"}}}
			if err := (&Manager{workspace: adapter}).provisionWorkspace(context.Background(), record, domain.KindWorker, workspace); err != nil {
				t.Fatal(err)
			}
			info, linkErr := os.Lstat(filepath.Join(workspace, "config"))
			got, namesErr := os.ReadFile(filepath.Join(workspace, ".delegient", "env-names.txt"))
			if tc.listing == "" {
				if linkErr != nil || info.Mode()&os.ModeSymlink == 0 {
					t.Fatalf("config was not linked: %v, %v", info, linkErr)
				}
				if !os.IsNotExist(namesErr) {
					t.Fatalf("names file created: %q, %v", got, namesErr)
				}
				return
			}
			if !os.IsNotExist(linkErr) {
				t.Fatalf("config was linked: %v", linkErr)
			}
			if want := envNamesHeader + tc.listing; namesErr != nil || string(got) != want {
				t.Fatalf("names file = %q, %v; want %q", got, namesErr, want)
			}
		})
	}
}

func TestEnvVariableNamesAllowsEmptyValuesOnlyForConventionalNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	writeTestFile(t, path, "EMPTY=\nexport _X2=\nlower=x\nquoted=\"\"\nsingle='' # c\n")
	names, err := envVariableNames(context.Background(), filepath.Dir(path), filepath.Base(path))
	if err != nil || strings.Join(names, ",") != "EMPTY,_X2,lower,quoted,single" {
		t.Fatalf("names = %v, err = %v", names, err)
	}
}

// On a volume that does not tell cases apart, a link may spell the project
// folder differently. Its target is still inside the project.
func TestEnvVariableNamesReadsATargetThatSpellsTheProjectInAnotherCase(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation requires a host privilege outside this unit test")
	}
	dir := t.TempDir()
	project := filepath.Join(dir, "Repo")
	writeTestFile(t, filepath.Join(project, "secrets", "inside.conf"), "INSIDE_NAME=1\n")
	other := filepath.Join(dir, "repo")
	if _, err := os.Stat(other); err != nil {
		t.Skip("the volume tells cases apart")
	}
	if err := os.Symlink(filepath.Join(other, "secrets", "inside.conf"), filepath.Join(project, ".env.local")); err != nil {
		t.Fatal(err)
	}
	names, err := envVariableNames(context.Background(), project, ".env.local")
	if err != nil || strings.Join(names, ",") != "INSIDE_NAME" {
		t.Fatalf("names = %v, err = %v", names, err)
	}
}

// A cancelled provisioning stops before the path is resolved, so a path that
// cannot be resolved reports the cancellation, not the file system error.
func TestEnvVariableNamesResolvesNothingWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := envVariableNames(ctx, t.TempDir(), "missing"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

// python-dotenv also ends a line at a lone "\r", so what reads here as one
// comment line can open a quoted value that the next lines belong to. A file
// holding anything that two readers may split or decode differently gives no
// names at all, comments included.
func TestEnvVariableNamesRefusesAFileThatReadersSplitDifferently(t *testing.T) {
	for label, content := range map[string]string{
		"lone carriage return":          "# nota\rTOKEN='inicio\nDATO_PRIVADO=x\n# fin'\n",
		"doubled carriage return":       "A=1\r\r\nB=2\n",
		"control character":             "# nota\x0c\nA=1\n",
		"NUL byte":                      "A=1\n# \x00\n",
		"delete character":              "A=1\n# \x7f\n",
		"next line character":           "A=1\n# \u0085\n",
		"unicode line separator":        "A=1\n# nota\u2028B=2\n",
		"unicode paragraph separator":   "A=1\n# nota\u2029B=2\n",
		"invalid UTF-8":                 "A=1\n# \xff\n",
		"invalid UTF-8 in a value":      "A='\xc3'\n",
		"control character after names": "A=1\nB=2\n\x1b\n",
	} {
		t.Run(label, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), ".env")
			writeTestFile(t, path, content)
			names, err := envVariableNames(context.Background(), filepath.Dir(path), filepath.Base(path))
			if !errors.Is(err, errUndelimitableValue) || len(names) != 0 {
				t.Fatalf("names = %v, err = %v", names, err)
			}
		})
	}
}

func TestEnvVariableNamesKeepsCRLFTheBOMAndAccentedComments(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	writeTestFile(t, path, "\ufeff# configuración ñandú\r\n\r\nA=1\r\n\t# señal\t€\r\nB='á'\r\nC=3\r")
	names, err := envVariableNames(context.Background(), filepath.Dir(path), filepath.Base(path))
	if err != nil || strings.Join(names, ",") != "A,B,C" {
		t.Fatalf("names = %v, err = %v", names, err)
	}
}
