package domain

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A reviewer's denied command can carry the whole review text or a secret, so
// only a label from the closed lists below is ever kept or sent. Nothing is
// copied from the command: every label is one of these literals.

// ReviewDeniedOther labels every denial the closed lists do not name.
const ReviewDeniedOther = "other"

// MaxReviewDeniedLabels bounds the distinct labels kept for one review pass.
const MaxReviewDeniedLabels = 12

var reviewDeniedCommands = map[string]bool{}

var reviewDeniedTools = []string{
	"Bash", "Read", "Grep", "Glob", "LS", "Edit", "MultiEdit", "Write", "NotebookEdit",
	"WebFetch", "WebSearch", "Task", "Agent", "TodoWrite", "Skill", "BashOutput", "KillShell",
}

func init() {
	// Programs named alone, then the subcommands each one is labeled with.
	for _, program := range strings.Fields("git gh delegient rg grep cat ls sed awk head tail find wc jq echo printf curl wget python python3 node npm npx pnpm yarn go make cargo docker cd rm mv cp mkdir touch chmod sleep env xargs diff sort tee which pwd true test bash sh zsh") {
		reviewDeniedCommands[program] = true
	}
	for parent, children := range map[string]string{
		"git":       "add apply blame branch cat-file checkout cherry-pick clean clone commit config diff fetch grep init log ls-files ls-remote ls-tree merge merge-base mv pull push rebase remote reset restore rev-list rev-parse rm show stash status switch tag worktree",
		"gh":        "api auth issue pr repo run search workflow",
		"gh pr":     "checkout checks close comment create diff edit list merge ready review status view",
		"gh issue":  "close comment create edit list view",
		"gh run":    "list rerun view watch",
		"delegient": "report review session",
		"go":        "build fmt generate run test vet",
		"npm":       "ci exec install run test",
		"pnpm":      "exec install run test",
		"yarn":      "install run test",
		"cargo":     "build check test",
		"docker":    "build compose ps run",
	} {
		for _, child := range strings.Fields(children) {
			reviewDeniedCommands[parent+" "+child] = true
		}
	}
}

// ReviewDeniedLabel names a denied tool call: the known program and subcommand
// of a shell command (ignoring an rtk prefix), the name of another known tool,
// or ReviewDeniedOther.
func ReviewDeniedLabel(toolName, command string) string {
	if toolName != "Bash" {
		return NormalizeReviewDeniedLabel(toolName)
	}
	words := strings.Fields(command)
	if len(words) > 0 && words[0] == "rtk" {
		words = words[1:]
		if len(words) > 0 && words[0] == "proxy" {
			words = words[1:]
		}
	}
	label := ""
	for _, word := range words {
		next := strings.TrimSpace(label + " " + word)
		if !reviewDeniedCommands[next] {
			break
		}
		label = next
	}
	if label == "" {
		return ReviewDeniedOther
	}
	return label
}

// NormalizeReviewDeniedLabel keeps a label the closed lists contain and turns
// anything else into ReviewDeniedOther. The daemon applies it to what it is
// sent, so a caller cannot store text of its own.
func NormalizeReviewDeniedLabel(label string) string {
	if reviewDeniedCommands[label] || slices.Contains(reviewDeniedTools, label) {
		return label
	}
	return ReviewDeniedOther
}

// ReviewDenial is one denied tool call. The terminal reviewer's hook appends
// them to a file in the data directory, which the daemon consumes before it
// changes any review pass: the hook calls no one, and the denial is on disk
// before the reviewer can end its turn.
type ReviewDenial struct {
	At       time.Time
	LaunchID string
	Label    string
}

// ReviewDenialDir holds the published denial files of dataDir.
func ReviewDenialDir(dataDir string) string { return filepath.Join(dataDir, "review-denials") }

const reviewDenialSuffix = ".denial"

// ReviewDenialFileName names one published denial of a review. A file is written
// under another name and renamed to this once complete, so a reader never sees
// part of it. unique must not contain a dot.
func ReviewDenialFileName(reviewID, unique string) string {
	return reviewID + "." + unique + reviewDenialSuffix
}

// ReviewDenialReviewID reports the review of a published denial file.
func ReviewDenialReviewID(name string) (string, bool) {
	rest, ok := strings.CutSuffix(name, reviewDenialSuffix)
	dot := strings.LastIndex(rest, ".")
	if !ok || dot <= 0 {
		return "", false
	}
	return rest[:dot], true
}

// Line is the denial as the content of its file.
func (d ReviewDenial) Line() string {
	launch := d.LaunchID
	if launch == "" {
		launch = "-"
	}
	return strconv.FormatInt(d.At.UnixNano(), 10) + " " + launch + " " + NormalizeReviewDeniedLabel(d.Label) + "\n"
}

// ParseReviewDenial reads one line written by Line.
func ParseReviewDenial(line string) (ReviewDenial, bool) {
	fields := strings.SplitN(strings.TrimSpace(line), " ", 3)
	if len(fields) != 3 {
		return ReviewDenial{}, false
	}
	nanos, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return ReviewDenial{}, false
	}
	d := ReviewDenial{At: time.Unix(0, nanos), LaunchID: fields[1], Label: NormalizeReviewDeniedLabel(fields[2])}
	if d.LaunchID == "-" {
		d.LaunchID = ""
	}
	return d, true
}
