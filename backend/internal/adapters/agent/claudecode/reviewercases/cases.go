// Package reviewercases holds the read-command cases that the reviewer
// validator, the terminal permission hook and the Chat permission policy are all
// tested against, so the three cannot drift apart.
package reviewercases

// Case is one shell command a reviewer asks to run.
type Case struct {
	Name    string
	Command string
	Allowed bool
}

// ReadCommands returns the rejected and accepted read commands.
func ReadCommands() []Case {
	out := make([]Case, 0, len(rejected)+len(accepted))
	for _, c := range rejected {
		out = append(out, Case{Name: "reject " + c[0], Command: c[1]})
	}
	for _, c := range accepted {
		out = append(out, Case{Name: "allow " + c[0], Command: c[1], Allowed: true})
	}
	return out
}

var rejected = [][2]string{
	// Writes and program execution.
	{"output", "git diff --output=x a...b"},
	{"output separate value", "git diff --output x a...b"},
	{"output abbreviated", "git diff --out=x a...b"},
	{"output in log", "git log --output=x"},
	{"output in show", "rtk git show --output=x HEAD"},
	{"ext-diff", "git diff --ext-diff a...b"},
	{"textconv", "git show --textconv HEAD"},
	{"no-index", "git diff --no-index a b"},
	{"signature check", "git log --show-signature"},
	{"signature placeholder", "git log --format=%G?"},
	{"signature placeholder quoted", "git show --pretty='format:%h %GS' HEAD"},
	{"pretty alias from config", "git log --pretty=mine"},
	{"order file", "git diff -Ox a...b"},
	// Unknown and abbreviated options.
	{"unknown option", "git diff --frobnicate"},
	{"unknown short option", "git diff -R a...b"},
	{"abbreviated option", "git diff --name-onl a...b"},
	{"grouped short options", "git status -sbu"},
	{"value on a flag", "git diff --stat=200 a...b"},
	{"missing value", "git log -n"},
	{"bad value", "git log -n x"},
	{"status option on diff", "git diff --porcelain"},
	{"web view", "gh pr view 12 --web"},
	{"watch checks", "gh pr checks 12 --watch"},
	{"jq reads the environment", "gh pr view 12 --json title --jq env"},
	{"short jq", "gh pr view 12 --json title -q .title"},
	{"template", "gh pr view 12 --json title --template x"},
	{"json fields with other text", "gh pr view 12 --json 'title,$X'"},
	{"two selectors", "gh pr view 12 13"},
	{"foreign host repo", "gh pr view 12 --repo evil.example/acme/app"},
	{"foreign host url", "gh pr view https://evil.example/acme/app/pull/12"},
	// Other programs and subcommands.
	{"git -c", "git -c core.pager=touch diff"},
	{"git -C", "git -C /tmp diff"},
	{"global option", "git --no-pager diff"},
	{"git push", "git push"},
	{"git commit", "rtk git commit -m x"},
	{"git config", "git config user.name x"},
	{"gh merge", "gh pr merge 12"},
	{"gh api", "gh api repos/acme/app"},
	{"rtk proxy", "rtk proxy git diff"},
	{"double rtk", "rtk rtk git diff"},
	{"rtk option", "rtk -u git diff"},
	{"path to git", "/tmp/git diff"},
	{"env assignment", "GIT_EXTERNAL_DIFF=touch git diff"},
	{"bare git", "git"},
	{"bare rtk", "rtk"},
	{"empty", ""},
	// Shell syntax.
	{"pipe", "git diff a...b | head"},
	{"redirect", "git diff a...b > x"},
	{"stderr redirect", "git diff a...b 2>&1"},
	{"input redirect", "git diff < x"},
	{"semicolon", "git diff; rm x"},
	{"and", "git diff && rm x"},
	{"or", "git diff || rm x"},
	{"background", "git diff & rm x"},
	{"newline", "git diff\nrm x"},
	{"carriage return", "git diff\rrm x"},
	{"newline in quotes", "git log --grep='a\nb'"},
	{"command substitution", "git diff $(id)"},
	{"backticks", "git diff `id`"},
	{"substitution in double quotes", `git log --grep="$(id)"`},
	{"backticks in double quotes", "git log --grep=\"`id`\""},
	{"variable", "git diff $REF"},
	{"braced variable", "git diff ${REF}"},
	{"process substitution", "git diff <(id) x"},
	{"backslash", `git diff a\ b`},
	{"backslash in double quotes", `git log --grep="a\"b"`},
	{"history bang in double quotes", `git log --grep="!!"`},
	{"ansi quoting", `git log --grep=$'a'`},
	{"unterminated single quote", "git log --grep='a"},
	{"unterminated double quote", `git log --grep="a`},
	{"comment", "git diff #x"},
	{"subshell", "(git diff)"},
	{"brace expansion", "git diff {a,b}"},
	{"glob", "git diff -- *"},
	{"question glob", "git diff -- .en?"},
	{"bracket glob", "git diff -- .[e]nv"},
	{"tilde", "git diff -- ~/x"},
	{"tilde after equals", "git log --author=~root"},
	{"zsh equals expansion", "git diff =ls"},
	{"zsh negated glob", "git diff -- ^x"},
	// .env files and ways to reach them.
	{"env path", "git diff a...b -- .env"},
	{"env upper case", "git diff -- config/.ENV.local"},
	{"env directory", "git diff -- .env.d/x"},
	{"envrc", "git log -p -- .envrc"},
	{"env at revision", "git show HEAD:.env"},
	{"env in index", "git show :.env"},
	{"env dot slash", "git show HEAD:./.Env"},
	{"env quoted", "git show 'HEAD:.env'"},
	{"env split by quotes", "git show HEAD:.e''nv"},
	{"env glob in quotes", "git diff -- '.e*'"},
	{"pathspec magic", "git diff -- ':(glob)**'"},
	{"pathspec magic short", "git diff -- ':/x'"},
	// Reaching outside the checkout turns git diff into --no-index.
	{"absolute path", "git diff /dev/null x"},
	{"parent path", "git diff ../a b"},
	{"nested parent path", "git diff -- a/../../b"},
	{"lone dash", "git diff - x"},
}

var accepted = [][2]string{
	{"diff range", "git diff 1a2b3c...4d5e6f"},
	{"rtk diff range", "rtk git diff main...feature/x"},
	{"diff options", "git diff --no-ext-diff --no-textconv --no-color --stat HEAD~1 HEAD"},
	{"diff paths", "git diff -U10 -M a..b -- backend/internal/review/prompt.go"},
	{"diff names", "rtk git diff --name-status --diff-filter=AMR a...b"},
	{"diff unified", "git diff --unified=0 --cached"},
	{"show commit", "git show 1a2b3c"},
	{"rtk show file", "rtk git show HEAD:backend/main.go"},
	{"show parent", "git show HEAD^ --stat"},
	{"log range", "git log --oneline a..b"},
	{"rtk log", "rtk git log --oneline -n 20"},
	{"log counts", "git log -5 -p --follow -- a.go"},
	{"log format", "git log --format='%H %an: %s' --max-count=3"},
	{"log pretty", "git log --pretty=format:%h --no-merges"},
	{"log search", `git log --grep="fix: a (b) | c; d" --author=jorge`},
	{"log since", "git log --since='2 weeks ago' --date=short"},
	{"status", "git status"},
	{"rtk status", "rtk git status --porcelain=v2 -b"},
	{"status short", "git status -sb --untracked-files=no"},
	{"pr view", "gh pr view 12"},
	{"rtk pr view json", "rtk gh pr view https://github.com/acme/app/pull/12 --json baseRefOid,headRefOid"},
	{"pr view repo", "gh pr view 12 --repo acme/app --comments"},
	{"pr diff", "rtk gh pr diff 12 -R acme/app --name-only"},
	{"pr checks", "rtk gh pr checks feature/x --required --json name,state"},
	{"surrounding space", "  git status  "},
}
