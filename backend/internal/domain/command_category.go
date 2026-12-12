package domain

import "strings"

// Command categories. They name what a shell command does in a fixed
// vocabulary the client turns into its own words; a command that matches no
// rule has no category. Nothing here is free text.
const (
	CommandCategoryTest      = "test"
	CommandCategoryBuild     = "build"
	CommandCategoryLint      = "lint"
	CommandCategoryTypecheck = "typecheck"
	CommandCategoryInstall   = "install"
	CommandCategoryGit       = "git"
	CommandCategoryGitHub    = "github"
	CommandCategorySearch    = "search"
	CommandCategoryRead      = "read"
)

// ClassifyCommand names what a shell command does, from its program and
// subcommand alone. It looks past `cd dir &&` prefixes and leading variable
// assignments, and reads the first remaining command of a pipeline or chain.
// It returns "" when no rule matches: never a guess.
func ClassifyCommand(command string) string {
	for _, segment := range splitCommandChain(command) {
		words := commandWords(segment)
		if len(words) == 0 || words[0] == "cd" {
			continue
		}
		return classifyWords(words)
	}
	return ""
}

// splitCommandChain splits on &&, ||, ; and |, keeping the order.
func splitCommandChain(command string) []string {
	replacer := strings.NewReplacer("&&", "\n", "||", "\n", ";", "\n", "|", "\n")
	return strings.Split(replacer.Replace(command), "\n")
}

// commandWords returns the words of a command without leading NAME=value
// assignments.
func commandWords(segment string) []string {
	words := strings.Fields(segment)
	for len(words) > 0 {
		name, _, isAssign := strings.Cut(words[0], "=")
		if !isAssign || name == "" || strings.ContainsAny(name, "/.-") {
			break
		}
		words = words[1:]
	}
	return words
}

func classifyWords(words []string) string {
	prog, rest := words[0], words[1:]
	switch prog {
	case "npx", "pnpx", "bunx":
		if len(rest) == 0 {
			return ""
		}
		return classifyWords(rest)
	case "npm", "pnpm", "yarn", "bun":
		return classifyPackageManager(rest)
	case "git":
		return CommandCategoryGit
	case "gh":
		return CommandCategoryGitHub
	case "go":
		return classifyGo(rest)
	case "cargo":
		if len(rest) > 0 {
			switch rest[0] {
			case "test":
				return CommandCategoryTest
			case "build", "check":
				return CommandCategoryBuild
			case "clippy":
				return CommandCategoryLint
			}
		}
	case "pytest", "jest", "vitest", "mocha":
		return CommandCategoryTest
	case "golangci-lint", "eslint", "ruff", "flake8", "pylint":
		return CommandCategoryLint
	case "tsc":
		return CommandCategoryTypecheck
	case "pip", "pip3":
		if len(rest) > 0 && rest[0] == "install" {
			return CommandCategoryInstall
		}
	case "grep", "rg", "ag", "find", "fd":
		return CommandCategorySearch
	case "cat", "head", "tail", "ls", "sed", "wc", "tree":
		return CommandCategoryRead
	}
	return ""
}

func classifyGo(rest []string) string {
	if len(rest) == 0 {
		return ""
	}
	switch rest[0] {
	case "test":
		return CommandCategoryTest
	case "build", "install":
		return CommandCategoryBuild
	case "vet":
		return CommandCategoryLint
	case "mod":
		if len(rest) > 1 && (rest[1] == "download" || rest[1] == "tidy") {
			return CommandCategoryInstall
		}
	}
	return ""
}

func classifyPackageManager(rest []string) string {
	if len(rest) == 0 {
		return ""
	}
	script := rest[0]
	if script == "run" || script == "run-script" {
		if len(rest) < 2 {
			return ""
		}
		script = rest[1]
	}
	switch {
	case script == "install" || script == "i" || script == "ci" || script == "add":
		return CommandCategoryInstall
	case script == "test" || strings.HasPrefix(script, "test:") || script == "vitest" || script == "jest":
		return CommandCategoryTest
	case script == "build" || strings.HasPrefix(script, "build:"):
		return CommandCategoryBuild
	case strings.Contains(script, "typecheck"):
		return CommandCategoryTypecheck
	case script == "lint" || strings.HasPrefix(script, "lint:") || strings.HasSuffix(script, ":lint"):
		return CommandCategoryLint
	case script == "exec" || script == "dlx":
		if len(rest) > 1 {
			return classifyWords(rest[1:])
		}
	}
	return ""
}
