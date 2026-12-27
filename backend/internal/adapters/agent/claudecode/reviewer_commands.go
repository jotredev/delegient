package claudecode

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// The reviewer's read commands. Claude Code's own read-only check no longer
// recognizes them once a user hook rewrites them (RTK turns `git diff` into
// `rtk git diff`), so AO answers for them. Nothing here is a prefix rule: the
// whole command is parsed as the shell would split it, and every word must be
// accounted for. Anything this parser does not fully understand is rejected.

// ReviewerShellCommandAllowed is the single decision both reviewer transports
// use for a shell command that reached AO: the two publish commands, or one
// read command. A missing worker id indicates a broken launch.
func ReviewerShellCommandAllowed(command, workerSessionID string) bool {
	if workerSessionID == "" {
		return false
	}
	return ReviewerSubmitCommandAllowed(command, workerSessionID) || reviewerReadCommandAllowed(command)
}

func reviewerReadCommandAllowed(command string) bool {
	words, ok := splitReviewerCommand(strings.Trim(command, " \t\r\n"))
	if !ok {
		return false
	}
	if len(words) > 0 && words[0].text == "rtk" {
		words = words[1:]
	}
	var spec readCommandSpec
	var args []shellWord
	switch {
	case len(words) >= 2 && words[0].text == "git":
		spec, ok = gitReadCommands[words[1].text]
		args = words[2:]
	case len(words) >= 3 && words[0].text == "gh" && words[1].text == "pr":
		spec, ok = ghReadCommands[words[2].text]
		args = words[3:]
	default:
		return false
	}
	return ok && spec.allows(args)
}

// shellSafeUnquoted holds the bytes, besides letters and digits, that no shell
// reads as syntax in the middle of an unquoted word. ~ ^ and = are further
// restricted by position below.
const shellSafeUnquoted = "_-./:=,@+^~%"

// shellWord is one word as the shell would pass it.
type shellWord struct {
	text string
	// quotedFrom is the offset in text from which the rest of the word came
	// from one single-quoted string, or -1 when it did not.
	quotedFrom int
}

// splitReviewerCommand splits one simple command into words. It fails on any
// construct whose meaning is not literal: operators, redirections, expansions,
// globs, comments, escapes, control characters and unterminated quotes.
func splitReviewerCommand(command string) ([]shellWord, bool) {
	var words []shellWord
	var word strings.Builder
	quotedFrom, closedAt := -1, -1
	end := func() {
		if closedAt != word.Len() {
			quotedFrom = -1
		}
		words = append(words, shellWord{word.String(), quotedFrom})
		word.Reset()
		quotedFrom, closedAt = -1, -1
	}
	inWord := false
	var quote rune
	var previous rune // last unquoted rune of the current word
	for _, r := range command {
		if r < 0x20 || r == 0x7f {
			return nil, false
		}
		switch {
		case quote != 0:
			if r == quote {
				if quote == '\'' {
					closedAt = word.Len()
				}
				quote = 0
				continue
			}
			if quote == '"' && strings.ContainsRune("$`\\!", r) {
				return nil, false
			}
			word.WriteRune(r)
		case r == ' ':
			if inWord {
				end()
				inWord, previous = false, 0
			}
		case r == '\'' || r == '"':
			if r == '\'' {
				quotedFrom = word.Len()
			}
			quote, inWord, previous = r, true, r
		default:
			alphanumeric := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
			if !alphanumeric && !strings.ContainsRune(shellSafeUnquoted, r) {
				return nil, false
			}
			// zsh expands a leading =name to a program path and reads a
			// leading ^ as a negated glob; ~ expands a home directory at the
			// start of a word and after = or :.
			if !inWord && (r == '=' || r == '^' || r == '~') {
				return nil, false
			}
			if r == '~' && (previous == '=' || previous == ':') {
				return nil, false
			}
			word.WriteRune(r)
			inWord, previous = true, r
		}
	}
	if quote != 0 {
		return nil, false
	}
	if inWord {
		end()
	}
	return words, true
}

// readCommandSpec is the closed option list of one read command.
type readCommandSpec struct {
	// flags take no value and must appear exactly as written.
	flags []string
	// values take a value, as --name=value or as the next word.
	values map[string]func(string) bool
	// quoted take a value that must be one single-quoted string.
	quoted map[string]func(string) bool
	// patterns are whole words with a number built in, such as -U10.
	patterns []*regexp.Regexp
	// operand validates a word that is not an option.
	operand     func(string) bool
	maxOperands int // 0 means no limit
}

func (s readCommandSpec) allows(args []shellWord) bool {
	operands, optionsEnded := 0, false
	for i := 0; i < len(args); i++ {
		arg := args[i].text
		if namesEnvFile(arg) {
			return false
		}
		if !optionsEnded && arg == "--" {
			optionsEnded = true
			continue
		}
		if optionsEnded || !strings.HasPrefix(arg, "-") {
			operands++
			if !s.operand(arg) || (s.maxOperands > 0 && operands > s.maxOperands) {
				return false
			}
			continue
		}
		if slices.Contains(s.flags, arg) || slices.ContainsFunc(s.patterns, func(p *regexp.Regexp) bool { return p.MatchString(arg) }) {
			continue
		}
		name, value, inline := arg, "", false
		if strings.HasPrefix(arg, "--") {
			name, value, inline = strings.Cut(arg, "=")
		}
		valid, known := s.values[name]
		mustQuote := false
		if !known {
			valid, mustQuote = s.quoted[name]
			if !mustQuote {
				return false
			}
		}
		valueStart := len(name) + 1 // past "=" in the inline form
		if !inline {
			i++
			if i == len(args) {
				return false
			}
			value, valueStart = args[i].text, 0
			if strings.HasPrefix(value, "-") || namesEnvFile(value) {
				return false
			}
		}
		if mustQuote && (args[i].quotedFrom < 0 || args[i].quotedFrom > valueStart) {
			return false
		}
		if !valid(value) {
			return false
		}
	}
	return true
}

// namesEnvFile reports whether a word names a .env* file: the last component of
// a path, or of the path after a revision, on either side of a range. Folders do
// not count, but a word that could be either, such as .envs, is taken as a file.
// A colon may end a revision or belong to the name, so the name is checked from
// its start and after each colon. No other character ends it: git allows them
// all in a file name. See .agents/rules/no-env-values.md.
func namesEnvFile(word string) bool {
	for _, side := range strings.Split(strings.ReplaceAll(word, "...", ".."), "..") {
		name := strings.ToLower(path.Base(path.Clean(strings.ReplaceAll(side, `\`, "/"))))
		for found := true; found; _, name, found = strings.Cut(name, ":") {
			if strings.HasPrefix(name, ".env") {
				return true
			}
		}
	}
	return false
}

var windowsDrive = regexp.MustCompile(`^[A-Za-z]:`)

// gitOperand accepts a revision or a path inside the checkout. git diff treats
// a path outside it as --no-index and reads any file, so absolute and parent
// paths are out; globs and pathspec magic are out because they can select a
// .env* file without naming it.
func gitOperand(word string) bool {
	if word == "" || word == "-" || strings.HasPrefix(word, "/") || strings.HasPrefix(word, ":") || windowsDrive.MatchString(word) {
		return false
	}
	for _, r := range word {
		if r < 0x20 || r > 0x7e || strings.ContainsRune(`*?[\`, r) {
			return false
		}
	}
	return !slices.Contains(strings.FieldsFunc(word, func(r rune) bool { return r == '/' || r == ':' }), "..")
}

func matches(pattern string) func(string) bool {
	return regexp.MustCompile(`^(?:` + pattern + `)$`).MatchString
}

func anyText(value string) bool { return value != "" }

// signaturePlaceholder makes git run the configured gpg program.
var signaturePlaceholder = regexp.MustCompile(`%[-+ ]?G`)

// prettyFormat accepts git's built-in formats and literal format strings. Any
// other name is an alias from git config, which could verify signatures.
func prettyFormat(value string) bool {
	if signaturePlaceholder.MatchString(value) {
		return false
	}
	if strings.HasPrefix(value, "format:") || strings.HasPrefix(value, "tformat:") || strings.Contains(value, "%") {
		return true
	}
	return slices.Contains([]string{"oneline", "short", "medium", "full", "fuller", "reference", "email", "raw"}, value)
}

var (
	gitDiffFlags = []string{
		"-p", "--patch", "-s", "--no-patch", "--stat", "--numstat", "--shortstat", "--summary",
		"--name-only", "--name-status", "--no-color", "--color=never", "--no-ext-diff", "--no-textconv",
		"-M", "--find-renames", "--no-renames", "-w", "--ignore-all-space", "-b", "--ignore-space-change",
		"-W", "--function-context", "--full-index", "--abbrev-commit",
	}
	gitHistoryFlags = []string{
		"--oneline", "--no-merges", "--merges", "--first-parent", "--reverse", "--all", "--graph",
		"--decorate", "--no-decorate", "--follow", "--left-right",
	}
	gitDiffPatterns = []*regexp.Regexp{regexp.MustCompile(`^-U\d+$`)}
	gitDiffValues   = map[string]func(string) bool{
		"--unified":     matches(`[0-9]+`),
		"--diff-filter": matches(`[ACDMRTUXBacdmrtuxb*]+`),
	}
	gitHistoryValues = map[string]func(string) bool{
		"--unified":     matches(`[0-9]+`),
		"--diff-filter": matches(`[ACDMRTUXBacdmrtuxb*]+`),
		"-n":            matches(`[0-9]+`),
		"--max-count":   matches(`[0-9]+`),
		"--format":      prettyFormat,
		"--pretty":      prettyFormat,
		"--date":        matches(`iso|iso-strict|short|relative|default|unix`),
		"--author":      anyText,
		"--grep":        anyText,
		"--since":       anyText,
		"--until":       anyText,
	}
	gitHistory = readCommandSpec{
		flags:    slices.Concat(gitDiffFlags, gitHistoryFlags),
		values:   gitHistoryValues,
		patterns: append([]*regexp.Regexp{regexp.MustCompile(`^-n?\d+$`)}, gitDiffPatterns...),
		operand:  gitOperand,
	}
)

var gitReadCommands = map[string]readCommandSpec{
	"diff": {
		flags:    append([]string{"--cached", "--staged", "--merge-base"}, gitDiffFlags...),
		values:   gitDiffValues,
		patterns: gitDiffPatterns,
		operand:  gitOperand,
	},
	"log":  gitHistory,
	"show": gitHistory,
	"status": {
		flags: []string{
			"-s", "--short", "-b", "--branch", "-sb", "--long", "--porcelain", "--porcelain=v1", "--porcelain=v2",
			"-uno", "-unormal", "-uall", "--untracked-files=no", "--untracked-files=normal", "--untracked-files=all",
		},
		operand: gitOperand,
	},
}

// ghPullRequest is one selector: a number, a branch, or a github.com pull
// request URL. Other hosts are out so no request leaves for an arbitrary one.
var ghPullRequest = matches(`https://github\.com/[A-Za-z0-9_-]+/[A-Za-z0-9_.-]+/pull/[0-9]+|[A-Za-z0-9][A-Za-z0-9_./-]*`)

// ghRepository is owner/name with no host.
var ghRepository = matches(`[A-Za-z0-9][A-Za-z0-9_-]*/[A-Za-z0-9_.-]+`)

var ghJSONFields = matches(`[A-Za-z]+(,[A-Za-z]+)*`)

// jqEnvironment matches what reads outside the JSON gh fetched: env and $ENV
// print the reviewer's environment, and the module words load files.
var jqEnvironment = regexp.MustCompile(`(?i)(^|[^A-Za-z0-9_])(env|import|include|modulemeta)($|[^A-Za-z0-9_])`)

// jqExpression is literal text to the shell, since it must be single-quoted.
func jqExpression(value string) bool { return value != "" && !jqEnvironment.MatchString(value) }

// --template is absent on purpose, as are --web and --watch: the last would
// leave the reviewer waiting.
func ghCommand(flags []string, extra map[string]func(string) bool) readCommandSpec {
	values := map[string]func(string) bool{"-R": ghRepository, "--repo": ghRepository}
	for name, valid := range extra {
		values[name] = valid
	}
	spec := readCommandSpec{flags: flags, values: values, operand: ghPullRequest, maxOperands: 1}
	if _, json := values["--json"]; json {
		spec.quoted = map[string]func(string) bool{"--jq": jqExpression}
	}
	return spec
}

var ghReadCommands = map[string]readCommandSpec{
	"view":   ghCommand([]string{"-c", "--comments"}, map[string]func(string) bool{"--json": ghJSONFields}),
	"diff":   ghCommand([]string{"--name-only", "--patch", "--color=never"}, nil),
	"checks": ghCommand([]string{"--required"}, map[string]func(string) bool{"--json": ghJSONFields}),
}
