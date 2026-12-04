package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	sockv1 "github.com/aeryx-ai/sock-contract/gen/go/sock/v1"

	"github.com/aeryx-ai/sock-cli/internal/socktest"
	client "github.com/aeryx-ai/sock-client"
)

// askApp speaks as socktest.Token, the puppet the fake lets Release, in a
// fresh state directory. It returns the project directory and the puppet's
// ask directory.
func askApp(t *testing.T, srv *socktest.Server) (*App, string, string) {
	t.Helper()
	app, dir := tokenApp(t, srv, map[string]string{"SOCK_TOKEN": socktest.Token})
	return app, dir, client.AskDir(app.Getenv, client.Config{URL: srv.URL, Token: socktest.Token})
}

func TestNotify(t *testing.T) {
	srv := socktest.New(t)
	app, dir, _ := askApp(t, srv)
	out, errOut, err := run(t, app, strings.NewReader("deploy done\n"), "notify", "--project", dir)
	if err != nil || out != "" || errOut != "sent m-1\n" {
		t.Fatalf("stdout %q stderr %q err %v", out, errOut, err)
	}
	sent, _, _, _ := srv.Snapshot()
	if len(sent) != 1 || sent[0].ConversationID != "" || sent[0].Text != "deploy done" {
		t.Fatalf("sent %+v", sent)
	}
	if len(srv.CallsTo("NotifyOwner")) != 1 {
		t.Fatal("no NotifyOwner")
	}
}

func TestAskPrintsAnswer(t *testing.T) {
	srv := socktest.New(t)
	app, dir, _ := askApp(t, srv)
	// the question is m-1 at seq 1 in owner-dm; the owner answers after it
	srv.Streams = []socktest.StreamScript{{Events: []*sockv1.SubscribeResponse{
		socktest.Event(socktest.Text("m-0", "owner-dm", 0, "older")),
		socktest.Event(socktest.Text("m-2", "owner-dm", 2, "yes")),
	}, Hold: true}}
	out, errOut, err := run(t, app, strings.NewReader("ship it?"), "ask", "--project", dir)
	if err != nil || out != "yes\n" || strings.Contains(errOut, "sock_pt_") {
		t.Fatalf("stdout %q stderr %q err %v", out, errOut, err)
	}
	sent, acked, _, _ := srv.Snapshot()
	if len(sent) != 1 || sent[0].Text != "ship it?" || sent[0].ConversationID != "" {
		t.Fatalf("sent %+v", sent)
	}
	if !slices.Equal(acked, []string{"m-2"}) {
		t.Fatalf("acked %v", acked)
	}
	if got := srv.ReleasedCalls(); len(got) != 0 {
		t.Fatalf("released %v", got)
	}
}

func TestAskTimeout(t *testing.T) {
	srv := socktest.New(t)
	app, dir, _ := askApp(t, srv)
	out, errOut, err := run(t, app, strings.NewReader("ship it?"), "ask", "--project", dir, "--timeout", "50ms")
	if out != "" || err == nil || err.Error() != "ask: no answer within 50ms" {
		t.Fatalf("stdout %q stderr %q err %v", out, errOut, err)
	}
	if code := ExitCode(err); code != 2 {
		t.Fatalf("exit %d", code)
	}
}

// deadAskAnswer leaves m-9 in askDir as an ask that died before reading its
// answer does (sock-client's answer file).
func deadAskAnswer(t *testing.T, askDir string) {
	t.Helper()
	b, err := proto.Marshal(socktest.Text("m-9", "owner-dm", 7, "stale"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(askDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(askDir, "answer"), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// A message a dead ask was handed but never read is on the listener's lease
// at the hub: the next ask gives it back at once.
func TestAskReleasesLeftovers(t *testing.T) {
	srv := socktest.New(t)
	app, dir, askDir := askApp(t, srv)
	deadAskAnswer(t, askDir)
	_, errOut, err := run(t, app, strings.NewReader("ship it?"), "ask", "--project", dir, "--timeout", "50ms")
	if ExitCode(err) != 2 || strings.Contains(errOut, "stale") {
		t.Fatalf("stderr %q err %v", errOut, err)
	}
	got := srv.ReleasedCalls()
	if len(got) != 1 || !slices.Equal(got[0].IDs, []string{"m-9"}) || got[0].RetryAfter != 0 {
		t.Fatalf("released %+v", got)
	}
}

func TestAskReleaseFailureIsReported(t *testing.T) {
	srv := socktest.New(t)
	srv.Fail = map[string]error{"Release": socktest.Unavailable()}
	app, dir, askDir := askApp(t, srv)
	deadAskAnswer(t, askDir)
	app.RetryBudget = time.Millisecond
	_, errOut, err := run(t, app, strings.NewReader("ship it?"), "ask", "--project", dir, "--timeout", "50ms")
	if ExitCode(err) != 2 || !strings.Contains(errOut, "release m-9") || strings.Contains(errOut, "stale") {
		t.Fatalf("stderr %q err %v", errOut, err)
	}
}

func TestExitCode(t *testing.T) {
	for err, want := range map[error]int{
		nil:             0,
		errors.New("x"): 1,
		errAskTimeout:   2,
		fmt.Errorf("%w within 1s", errAskTimeout): 2,
	} {
		if got := ExitCode(err); got != want {
			t.Errorf("ExitCode(%v) = %d, want %d", err, got, want)
		}
	}
}

// listen as the puppet of an open ask hands it the owner's next message in
// the question's conversation instead of running --exec or acking it.
func TestListenHandsToAsk(t *testing.T) {
	srv := socktest.New(t)
	app, dir, askDir := askApp(t, srv)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	a, err := client.OpenAsk(ctx, askDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Register("owner-dm", 1); err != nil {
		t.Fatal(err)
	}
	srv.Streams = []socktest.StreamScript{{Events: []*sockv1.SubscribeResponse{
		socktest.Event(socktest.Text("m-2", "owner-dm", 2, "yes")),
		socktest.Event(socktest.Text("m-3", "c-other", 1, "hi")),
	}, Hold: true}}
	ran := t.TempDir()
	acked := ackedCount(srv)
	_, errOut, err := listenUntil(t, app, func() bool { return acked() == 1 }, "--project", dir, "--exec", "touch "+ran+"/ran-$SOCK_MESSAGE_ID")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	if !strings.Contains(errOut, "handed message m-2 to an open ask") {
		t.Fatalf("stderr %q", errOut)
	}
	if _, err := os.Stat(filepath.Join(ran, "ran-m-2")); err == nil {
		t.Fatal("--exec ran for the handed-off answer")
	}
	if _, err := os.Stat(filepath.Join(ran, "ran-m-3")); err != nil {
		t.Fatalf("--exec did not run for the other conversation: %v", err)
	}
	if _, got, _, _ := srv.Snapshot(); !slices.Equal(got, []string{"m-3"}) {
		t.Fatalf("acked %v", got)
	}
	if m := <-a.Answers(ctx); m.GetId() != "m-2" {
		t.Fatalf("ask got %v", m)
	}
	if left := a.Close(); len(left) != 0 {
		t.Fatalf("left %v", left)
	}
}

func TestListenProjectImpliesAsPuppet(t *testing.T) {
	srv := socktest.New(t)
	app, dir := tokenApp(t, srv, map[string]string{"SOCK_TOKEN": socktest.MachineKeyToken})
	env := execEnv(t, app, srv, "--project", dir)
	if !slices.Contains(env, "SOCK_TOKEN=sock_pt_device-new_secret") || !slices.Contains(env, "SOCK_URL="+srv.URL) {
		t.Fatalf("child env %v", env)
	}
}

// Only the wait running out is "no answer": an RPC that timed out on its own
// (the answer's ack, say) is a plain error.
func TestAskWaitErr(t *testing.T) {
	rpc := fmt.Errorf("ack: %w", context.DeadlineExceeded)
	live := context.Background()
	if err := askWaitErr(live, live, time.Second, rpc); ExitCode(err) != 1 || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("RPC timeout became %v (exit %d)", err, ExitCode(err))
	}
	expired, cancel := context.WithTimeout(live, 0)
	defer cancel()
	<-expired.Done()
	if err := askWaitErr(live, expired, time.Second, expired.Err()); ExitCode(err) != 2 || err.Error() != "ask: no answer within 1s" {
		t.Fatalf("wait timeout became %v", err)
	}
}

func TestAskRefusesNonPositiveTimeout(t *testing.T) {
	srv := socktest.New(t)
	app, dir, _ := askApp(t, srv)
	for _, d := range []string{"0s", "-1s"} {
		out, _, err := run(t, app, strings.NewReader("ship it?"), "ask", "--project", dir, "--timeout", d)
		if out != "" || ExitCode(err) != 1 || !strings.Contains(err.Error(), "--timeout must be positive") {
			t.Fatalf("%s: stdout %q err %v", d, out, err)
		}
	}
	if sent, _, _, _ := srv.Snapshot(); len(sent) != 0 {
		t.Fatalf("posted %v", sent)
	}
}
