package cli

import (
	"strings"
	"testing"

	"connectrpc.com/connect"

	sockv1 "github.com/aeryx-ai/sock-contract/gen/go/sock/v1"

	"github.com/aeryx-ai/sock-cli/internal/socktest"
)

func TestEnrollmentKeyCreate(t *testing.T) {
	app, srv := signedIn(t)
	out, errOut := mustRun(t, app, "enrollment-key", "create")
	if out != socktest.EnrollmentKeyToken+"\n" {
		t.Fatalf("stdout %q", out)
	}
	if !strings.Contains(errOut, "device device-ek") || !strings.Contains(errOut, "any previous enrollment key is now revoked") || strings.Contains(errOut, "sock_ek_") {
		t.Fatalf("stderr %q", errOut)
	}
	if req := lastRequest[*sockv1.MintEnrollmentKeyRequest](t, srv, "MintEnrollmentKey"); req.GetLabel() != "enrollment" {
		t.Fatalf("label %q", req.GetLabel())
	}
}

func TestEnrollmentKeyCreateLabel(t *testing.T) {
	app, srv := signedIn(t)
	mustRun(t, app, "enrollment-key", "create", "--label", "laptop")
	if req := lastRequest[*sockv1.MintEnrollmentKeyRequest](t, srv, "MintEnrollmentKey"); req.GetLabel() != "laptop" {
		t.Fatalf("label %q", req.GetLabel())
	}
}

func TestEnrollmentKeyCreateNeedsRecentSignIn(t *testing.T) {
	app, srv := signedIn(t)
	srv.MintEnrollmentKeyErr = socktest.ErrorText(connect.CodePermissionDenied, sockv1.ErrorReason_ERROR_REASON_RECENT_SIGN_IN_REQUIRED, "sign in again to mint an enrollment key")
	out, _, err := run(t, app, nil, "enrollment-key", "create")
	if err == nil || out != "" || !strings.Contains(err.Error(), "sign in again to mint an enrollment key") {
		t.Fatalf("stdout %q err %v", out, err)
	}
}

func TestEnrollmentKeyCreateJSONWarns(t *testing.T) {
	app, _ := signedIn(t)
	out, errOut := mustRun(t, app, "--json", "enrollment-key", "create")
	if !strings.Contains(out, socktest.EnrollmentKeyToken) || !strings.Contains(errOut, "any previous enrollment key is now revoked") {
		t.Fatalf("stdout %q stderr %q", out, errOut)
	}
}
