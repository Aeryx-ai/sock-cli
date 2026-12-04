package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	client "github.com/aeryx-ai/sock-client"
	sockv1 "github.com/aeryx-ai/sock-contract/gen/go/sock/v1"

	"github.com/aeryx-ai/sock-cli/internal/socktest"
)

// tokenApp is an app on a fresh box: its own config file, state directory and
// home, so no earlier puppet or machine key is found.
func tokenApp(t *testing.T, srv *socktest.Server, env map[string]string) (*App, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "myproj") // outside git
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	vars := map[string]string{"XDG_STATE_HOME": filepath.Join(t.TempDir(), "state"), "HOME": t.TempDir()}
	for k, v := range env {
		vars[k] = v
	}
	return humanApp(t, srv, vars), dir
}

func TestTokenPrintsOnlyToken(t *testing.T) {
	srv := socktest.New(t)
	app, dir := tokenApp(t, srv, map[string]string{"SOCK_TOKEN": socktest.MachineKeyToken})
	out, errOut := mustRun(t, app, "token", "--project", dir)
	if out != "sock_pt_device-new_secret\n" || strings.Contains(errOut, "sock_pt_") {
		t.Fatalf("stdout %q stderr %q", out, errOut)
	}
	req := lastRequest[*sockv1.CreatePuppetRequest](t, srv, "CreatePuppet")
	want := "myproj " + client.ShortUser() + "@" + client.ShortHost()
	if req.GetName() != want {
		t.Fatalf("puppet %q, want %q", req.GetName(), want)
	}
}

func TestTokenPairs(t *testing.T) {
	srv := socktest.New(t)
	srv.PairPending = 1
	app, dir := tokenApp(t, srv, map[string]string{"SOCK_ENROLL": socktest.EnrollmentKeyToken})
	out, errOut := mustRun(t, app, "token", "--project", dir)
	if out != "sock_pt_device-new_secret\n" {
		t.Fatalf("stdout %q", out)
	}
	if !strings.Contains(errOut, "waiting for approval") || strings.Contains(errOut, "sock_mk_") {
		t.Fatalf("stderr %q", errOut)
	}
	if got := len(srv.CallsTo("FinishPairing")); got != 2 {
		t.Fatalf("%d polls, want 2", got)
	}
	f, err := client.LoadFileConfig(app.ConfigPath)
	if err != nil || f.MachineKey != socktest.MachineKeyToken {
		t.Fatalf("config file machine_key %q: %v", f.MachineKey, err)
	}
}

func TestTokenDenied(t *testing.T) {
	srv := socktest.New(t)
	srv.PairDenied = true
	app, dir := tokenApp(t, srv, map[string]string{"SOCK_ENROLL": socktest.EnrollmentKeyToken})
	out, errOut, err := run(t, app, nil, "token", "--project", dir)
	if err == nil || out != "" || !strings.Contains(err.Error(), "pairing denied") {
		t.Fatalf("stdout %q stderr %q err %v", out, errOut, err)
	}
}

func TestTokenNothingToPairWith(t *testing.T) {
	app, dir := tokenApp(t, socktest.New(t), nil)
	out, _, err := run(t, app, nil, "token", "--project", dir)
	if err == nil || out != "" || !strings.Contains(err.Error(), "set SOCK_ENROLL to your enrollment key (Sock app, Settings, Agents)") {
		t.Fatalf("stdout %q err %v", out, err)
	}
}

func TestTokenName(t *testing.T) {
	srv := socktest.New(t)
	app, dir := tokenApp(t, srv, map[string]string{"SOCK_TOKEN": socktest.MachineKeyToken})
	mustRun(t, app, "token", "--project", dir, "--name", "backup")
	if req := lastRequest[*sockv1.CreatePuppetRequest](t, srv, "CreatePuppet"); req.GetName() != "backup" {
		t.Fatalf("puppet %q", req.GetName())
	}
}

func TestTokenRefusesFlagCredentials(t *testing.T) {
	app, dir := tokenApp(t, socktest.New(t), map[string]string{"SOCK_TOKEN": socktest.MachineKeyToken})
	out, _, err := run(t, app, nil, "token", "--project", dir, "--token", socktest.Token)
	if err == nil || out != "" || strings.Contains(err.Error(), "--as-puppet") || !strings.Contains(err.Error(), "drop --token and --url") {
		t.Fatalf("--token accepted or misworded: stdout %q err %v", out, err)
	}
}
