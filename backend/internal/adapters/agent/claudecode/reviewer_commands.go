package claudecode

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The reviewer's read commands. Claude Code's own read-only check no longer
// recognizes them once a user hook rewrites them (RTK turns `git diff` into
// `rtk git diff`), so AO answers for them. Nothing here is a prefix rule: the
// whole command is parsed as the shell would split it, and every word must be
// accounted for. Anything this parser does not fully understand is rejected.

// ReviewerChatEnv marks the launch of a reviewer Chat, for the permission hook
// its Claude Code runs. It holds that launch's ReviewerChatMarker, so a value
// inherited by a terminal pane or a later launch does not match.
const ReviewerChatEnv = "DELEGIENT_REVIEW_CHAT"

// ReviewerChatMarker is the value of ReviewerChatEnv for one review launch.
func ReviewerChatMarker(reviewID, launchID string) string { return reviewID + "/" + launchID }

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
	// bareUnicode says some non-ASCII letter or digit of it was unquoted. Only
	// git show <commit>:<path> takes such a word.
	bareUnicode bool
}

// splitReviewerCommand splits one simple command into words. It fails on any
// construct whose meaning is not literal: operators, redirections, expansions,
// globs, comments, escapes, control characters and unterminated quotes. Unquoted
// non-ASCII letters, marks and digits are literal to every shell.
func splitReviewerCommand(command string) ([]shellWord, bool) {
	var words []shellWord
	var word strings.Builder
	quotedFrom, closedAt := -1, -1
	bareUnicode := false
	end := func() {
		if closedAt != word.Len() {
			quotedFrom = -1
		}
		words = append(words, shellWord{word.String(), quotedFrom, bareUnicode})
		word.Reset()
		quotedFrom, closedAt, bareUnicode = -1, -1, false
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
				if r <= 0x7f || !unicode.In(r, unicode.L, unicode.M, unicode.N) {
					return nil, false
				}
				bareUnicode = true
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
	// blobs also takes <commit>:<path> operands that operand refuses.
	blobs bool
}

func (s readCommandSpec) allows(args []shellWord) bool {
	operands, optionsEnded, bracketed := 0, false, false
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
			blob := s.blobs && !optionsEnded && gitBlob(arg)
			bracketed = bracketed || blob && strings.Contains(arg, "[")
			if !blob && (args[i].bareUnicode || !s.operand(arg)) || (s.maxOperands > 0 && operands > s.maxOperands) {
				return false
			}
			continue
		}
		if args[i].bareUnicode {
			return false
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
			// git takes these values only inline, and reads a next word as a
			// revision or a path pattern.
			if name == "--format" || name == "--pretty" {
				return false
			}
			i++
			if i == len(args) {
				return false
			}
			value, valueStart = args[i].text, 0
			if strings.HasPrefix(value, "-") || namesEnvFile(value) || args[i].bareUnicode {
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
	// git reads a bracketed word that names no blob as a path pattern, which can
	// reach a .env* file. After "--" it must resolve every earlier word as a
	// revision or fail.
	return !bracketed || optionsEnded
}

// namesEnvFile reports whether a word could name a .env* file: in either side of
// a range, the text after the last slash has .env at its start or after : = ( or
// a comma. Those may separate a revision or an option from the name, or belong to
// it, so in doubt the word is rejected. Folders do not count, but a word that
// could be either, such as .envs, is taken as a file. See
// .agents/rules/no-env-values.md.
func namesEnvFile(word string) bool {
	for _, side := range strings.Split(strings.ReplaceAll(word, "...", ".."), "..") {
		name := strings.ToLower(path.Base(path.Clean(strings.ReplaceAll(side, `\`, "/"))))
		for i := range len(name) {
			if strings.HasPrefix(name[i:], ".env") && (i == 0 || strings.IndexByte(":=(,", name[i-1]) >= 0) {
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

// blobOperand is <commit>:<path>. git reads the path there as it is written, so
// brackets and non-ASCII letters name a file and select nothing else.
var blobOperand = regexp.MustCompile(`^([A-Za-z0-9_][A-Za-z0-9_./~^-]*):(.+)$`)

// gitBlob accepts a blob whose path gitOperand may refuse. The commit must be a
// plain revision, and a second colon (a range of two blobs), wildcards,
// backslashes, absolute and parent paths, and characters that cannot be seen
// stay out.
func gitBlob(word string) bool {
	m := blobOperand.FindStringSubmatch(word)
	if len(m) != 3 || strings.Contains(m[1], "..") || strings.HasPrefix(m[2], "/") {
		return false
	}
	for _, r := range m[2] {
		if !visibleRune(r) || strings.ContainsRune(`:*?\`, r) {
			return false
		}
	}
	return !slices.Contains(strings.Split(m[2], "/"), "..")
}

// visibleRune reports a rune that shows in a file name: no control, format,
// private or unassigned code point, no space but the ASCII one, and none that
// Unicode lets render as nothing.
func visibleRune(r rune) bool {
	if r < utf8.RuneSelf {
		return r >= 0x20 && r != 0x7f
	}
	const brailleBlank = 0x2800
	return unicode.IsGraphic(r) && !unicode.IsSpace(r) && r != utf8.RuneError && r != brailleBlank &&
		!unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector)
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

var gitShow = func() readCommandSpec {
	spec := gitHistory
	spec.blobs = true
	return spec
}()

var gitReadCommands = map[string]readCommandSpec{
	"diff": {
		flags:    append([]string{"--cached", "--staged", "--merge-base"}, gitDiffFlags...),
		values:   gitDiffValues,
		patterns: gitDiffPatterns,
		operand:  gitOperand,
	},
	"log":  gitHistory,
	"show": gitShow,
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
