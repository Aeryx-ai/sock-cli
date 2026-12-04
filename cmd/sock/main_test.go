package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"testing"

	"github.com/aeryx-ai/sock-cli/internal/socktest"
)

// TestMain runs main itself when re-executed by a test, so exit codes are
// checked through the real entry point.
func TestMain(m *testing.M) {
	if os.Getenv("SOCK_TEST_MAIN") == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestAskTimeoutExits2(t *testing.T) {
	srv := socktest.New(t)
	cmd := exec.Command(os.Args[0], "ask", "--timeout", "50ms", "ship it?")
	cmd.Env = []string{"SOCK_TEST_MAIN=1", "SOCK_URL=" + srv.URL, "SOCK_TOKEN=" + socktest.Token,
		"HOME=" + t.TempDir(), "XDG_STATE_HOME=" + t.TempDir(), "XDG_CONFIG_HOME=" + t.TempDir()}
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	var ee *exec.ExitError
	if err := cmd.Run(); !errors.As(err, &ee) || ee.ExitCode() != 2 {
		t.Fatalf("err %v, stderr %q", err, errOut.String())
	}
	if out.String() != "" || errOut.String() != "sock: ask: no answer within 50ms\n" {
		t.Fatalf("stdout %q stderr %q", out.String(), errOut.String())
	}
}
