package copyenv

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestHelperApp is the test project: a server that answers with its copy's
// name, or the web that asks its API_URL.
func TestHelperApp(t *testing.T) {
	switch os.Getenv("HELPER_APP") {
	case "server":
		name := os.Getenv("HELPER_NAME")
		_ = http.ListenAndServe("127.0.0.1:"+os.Getenv("PORT"), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, name)
		}))
	case "web":
		client := http.Client{Timeout: time.Second}
		for range 100 {
			resp, err := client.Get(os.Getenv("API_URL"))
			if err == nil {
				body, _ := io.ReadAll(resp.Body)
				_ = resp.Body.Close()
				fmt.Print("answered=" + string(body) + ";")
				os.Exit(0)
			}
			time.Sleep(50 * time.Millisecond)
		}
		os.Exit(1)
	}
}

func TestTwoCopiesEachTalkToTheirOwnServer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	base := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	if base > 60000 {
		base -= 2000
	}
	root := t.TempDir()
	main := filepath.Join(root, "main")
	copies := []string{filepath.Join(root, "one"), filepath.Join(root, "two")}
	for _, dir := range append([]string{main}, copies...) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	body := fmt.Sprintf("PORT=%d\nAPI_URL=http://127.0.0.1:%d\n", base, base)
	if err := os.WriteFile(filepath.Join(main, ".env"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	manager := Manager{RegistryDir: filepath.Join(root, "registry")}
	helper := func(kind string, env map[string]string, name string) *exec.Cmd {
		cmd := exec.Command(os.Args[0], "-test.run=^TestHelperApp$")
		cmd.Env = append(os.Environ(), "HELPER_APP="+kind, "HELPER_NAME="+name)
		for k, v := range env {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
		return cmd
	}
	var envs []map[string]string
	for i, dir := range copies {
		plan := manager.Plan(context.Background(), Input{MainRoot: main, CopyRoot: dir})
		env := map[string]string{}
		for k, v := range plan.Files {
			env[k] = v
		}
		for k, v := range plan.Ports {
			env[k] = v
		}
		envs = append(envs, env)
		api, err := url.Parse(env["API_URL"])
		if err != nil || api.Port() != env["PORT"] || env["PORT"] == fmt.Sprint(base) {
			t.Fatalf("copy %d: PORT=%s API_URL=%s", i, env["PORT"], env["API_URL"])
		}
		server := helper("server", env, filepath.Base(dir))
		if err := server.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = server.Process.Kill(); _, _ = server.Process.Wait() })
	}
	if envs[0]["PORT"] == envs[1]["PORT"] {
		t.Fatal("both copies got the same port")
	}
	for i, dir := range copies {
		out, err := helper("web", envs[i], "").Output()
		want := "answered=" + filepath.Base(dir) + ";"
		if err != nil || !strings.Contains(string(out), want) {
			t.Fatalf("web of copy %d: %q %v", i, out, err)
		}
	}
}
