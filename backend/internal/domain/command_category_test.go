package domain

import "testing"

func TestClassifyCommand(t *testing.T) {
	cases := []struct{ cmd, want string }{
		{"go test ./...", CommandCategoryTest},
		{"cd backend && go test ./internal/...", CommandCategoryTest},
		{"CGO_ENABLED=0 go test -race ./...", CommandCategoryTest},
		{"npm test", CommandCategoryTest},
		{"npm run test:unit -- --watch=false", CommandCategoryTest},
		{"pnpm vitest run", CommandCategoryTest},
		{"pytest -q", CommandCategoryTest},
		{"cargo test", CommandCategoryTest},
		{"go build ./...", CommandCategoryBuild},
		{"npm run build", CommandCategoryBuild},
		{"go vet ./...", CommandCategoryLint},
		{"golangci-lint run", CommandCategoryLint},
		{"npm run lint", CommandCategoryLint},
		{"npx eslint src", CommandCategoryLint},
		{"npm run frontend:typecheck", CommandCategoryTypecheck},
		{"npx tsc --noEmit", CommandCategoryTypecheck},
		{"git status --short", CommandCategoryGit},
		{"git -C /x log -3", CommandCategoryGit},
		{"gh pr view 12", CommandCategoryGitHub},
		{"npm ci", CommandCategoryInstall},
		{"pip install -r requirements.txt", CommandCategoryInstall},
		{"grep -rn foo .", CommandCategorySearch},
		{"rg foo", CommandCategorySearch},
		{"find . -name '*.go'", CommandCategorySearch},
		{"cat README.md", CommandCategoryRead},
		{"sed -n 1,20p a.go", CommandCategoryRead},
		{"ls -la", CommandCategoryRead},
		{"cat a.txt | grep x", CommandCategoryRead},
		{"sudo rm -rf /tmp/x", ""},
		{"./scripts/custom.sh", ""},
		{"", ""},
		{"   ", ""},
	}
	for _, c := range cases {
		if got := ClassifyCommand(c.cmd); got != c.want {
			t.Errorf("ClassifyCommand(%q) = %q, want %q", c.cmd, got, c.want)
		}
	}
}
