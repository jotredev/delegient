package domain

import "testing"

func TestClassifyFileTool(t *testing.T) {
	cases := []struct {
		tool, input string
		action      string
		path        string
		ok          bool
	}{
		{"Read", `{"file_path":"/ws/a.go"}`, FileActionRead, "/ws/a.go", true},
		{"Edit", `{"file_path":"/ws/a.go","old_string":"SECRET","new_string":"x"}`, FileActionEdit, "/ws/a.go", true},
		{"MultiEdit", `{"file_path":"/ws/b.go","edits":[]}`, FileActionEdit, "/ws/b.go", true},
		{"Write", `{"file_path":"/ws/c.go","content":"body"}`, FileActionEdit, "/ws/c.go", true},
		{"NotebookEdit", `{"notebook_path":"/ws/n.ipynb"}`, FileActionEdit, "/ws/n.ipynb", true},
		{"Read", `{}`, "", "", false},
		{"Read", `not json`, "", "", false},
		{"Grep", `{"pattern":"x"}`, "", "", false},
		{"Bash", `{"command":"ls"}`, "", "", false},
	}
	for _, c := range cases {
		action, path, ok := ClassifyFileTool(c.tool, []byte(c.input))
		if ok != c.ok || action != c.action || path != c.path {
			t.Errorf("%s %s = (%q, %q, %v), want (%q, %q, %v)", c.tool, c.input, action, path, ok, c.action, c.path, c.ok)
		}
	}
}

func TestRelativeToolPath(t *testing.T) {
	cases := []struct{ path, cwd, want string }{
		{"/ws/repo/src/a.go", "/ws/repo", "src/a.go"},
		{"/ws/repo/src/a.go", "/ws/repo/", "src/a.go"},
		{"/ws/repository/a.go", "/ws/repo", "/ws/repository/a.go"},
		{"/elsewhere/a.go", "/ws/repo", "/elsewhere/a.go"},
		{"src/a.go", "/ws/repo", "src/a.go"},
		{"/ws/repo/a.go", "", "/ws/repo/a.go"},
		{"/ws/repo", "/ws/repo", "/ws/repo"},
	}
	for _, c := range cases {
		if got := RelativeToolPath(c.path, c.cwd); got != c.want {
			t.Errorf("RelativeToolPath(%q, %q) = %q, want %q", c.path, c.cwd, got, c.want)
		}
	}
}
