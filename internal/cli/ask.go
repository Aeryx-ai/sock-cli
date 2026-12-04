package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	sockv1 "github.com/aeryx-ai/sock-contract/gen/go/sock/v1"
	sock "github.com/aeryx-ai/sock-go-sdk"

	client "github.com/aeryx-ai/sock-client"
)

// errAskTimeout ends an ask nobody answered in time: exit code 2.
var errAskTimeout = errors.New("ask: no answer")

// defaultAskTimeout is how long sock ask waits for the owner.
const defaultAskTimeout = 24 * time.Hour

// releaseTimeout bounds giving leftovers back after the ask ended, Ctrl-C
// included.
const releaseTimeout = 10 * time.Second

// ExitCode is the process exit status for the error a command ended with: 2
// for an ask that timed out, 1 for any other error.
func ExitCode(err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errAskTimeout):
		return 2
	}
	return 1
}

// projectSDK resolves the project's puppet as sock token does and builds the
// SDK client that speaks as it.
func (a *App) projectSDK(ctx context.Context, project, name string, stderr io.Writer) (client.Config, *sock.Client, error) {
	cfg, err := a.projectToken(ctx, project, name, true, stderr)
	if err != nil {
		return client.Config{}, nil, err
	}
	return cfg, sock.New(sock.Config(cfg), a.userAgent()), nil
}

// puppetFlags are the flags of a command that speaks as the project's puppet.
func puppetFlags(cmd *cobra.Command, project, name *string) {
	cmd.Flags().StringVar(project, "project", "", "the project directory (default: the working directory; CLAUDE_PROJECT_DIR wins when set)")
	cmd.Flags().StringVar(name, "name", "", "outside git, the puppet's name (default $SOCK_NAME, then the directory)")
}

func newAskCmd(app *App) *cobra.Command {
	var (
		project, name string
		timeout       time.Duration
	)
	cmd := &cobra.Command{
		Use:   "ask [text...]",
		Short: "Ask your owner as the project's puppet and print the answer",
		Long: "Post text (the arguments, else stdin) to your owner as the puppet sock token would print, then wait for " +
			"the owner's next message in that conversation and print its text on stdout. A sock listen running as the " +
			"same puppet hands that answer over instead of running --exec on it, and while one runs the ask opens no stream of its own, " +
			"so the listener keeps every other delivery. One ask per puppet is open at a time; " +
			"a second waits for the first. With no answer within --timeout it exits 2 and prints nothing on stdout. " +
			"Like sock token it ignores --token and --url.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if timeout <= 0 {
				return fmt.Errorf("--timeout must be positive, got %s", timeout)
			}
			text, err := readText(args, cmd.InOrStdin(), app.StdinIsTTY())
			if err != nil {
				return err
			}
			ctx, stderr := cmd.Context(), cmd.ErrOrStderr()
			cfg, c, err := app.projectSDK(ctx, project, name, stderr)
			if err != nil {
				return err
			}
			dir := client.AskDir(app.Getenv, cfg)
			ask, err := client.OpenAsk(ctx, dir)
			if err != nil {
				return err
			}
			defer func() { app.releaseLeftovers(ctx, c, ask.Close(), stderr) }()
			q, err := c.StartAsk(ctx, text)
			if err != nil {
				return app.describe(client.Describe(err))
			}
			if err := ask.Register(q.Message.GetConversationId(), q.Message.GetSeq()); err != nil {
				// the stream still brings the answer unless a listener leases it first
				warnf(stderr, "%v; a sock listen running as this puppet may take the answer", err)
			}
			wctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			answer, err := app.waitAnswer(wctx, c, q, ask.Answers(wctx), func() bool { return client.ListenerAlive(dir) })
			if err != nil {
				return askWaitErr(ctx, wctx, timeout, app.describe(client.Describe(err)))
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), term(answer, true))
			return err
		},
	}
	puppetFlags(cmd, &project, &name)
	cmd.Flags().DurationVar(&timeout, "timeout", defaultAskTimeout, "how long to wait for the owner's answer once the question is posted; pairing and waiting for another ask of this puppet are not counted")
	return cmd
}

// defaultListenerPoll is how often an ask waiting on a listener's hand-off
// checks the listener is still alive.
const defaultListenerPoll = 2 * time.Second

// waitAnswer waits for q's answer. While a sock listen of the same puppet is
// alive (listening) the ask takes the answer only from its hand-off and opens
// no stream: a stream would lease the listener's other deliveries away for as
// long as the ask is open. When the listener goes, it waits on its own stream
// and the same hand-off.
func (a *App) waitAnswer(ctx context.Context, c *sock.Client, q *sock.Question, handoff <-chan *sockv1.Message, listening func() bool) (string, error) {
	if listening() {
		hctx, cancel := context.WithCancel(ctx)
		every := a.ListenerPoll
		if every <= 0 {
			every = defaultListenerPoll
		}
		go func() {
			t := time.NewTicker(every)
			defer t.Stop()
			for {
				select {
				case <-hctx.Done():
					return
				case <-t.C:
					if !listening() {
						cancel()
						return
					}
				}
			}
		}()
		text, err := c.WaitHandoff(hctx, q, handoff)
		gone := hctx.Err() != nil && ctx.Err() == nil
		cancel()
		if err == nil || !gone {
			return text, err
		}
	}
	return c.Wait(ctx, q, handoff)
}

// askWaitErr words Wait's error. Only wctx, the wait for the answer, running
// out is "no answer": an RPC that timed out on its own (the answer's ack, say)
// stays a plain error, and Ctrl-C (ctx ended) is not a timeout.
func askWaitErr(ctx, wctx context.Context, timeout time.Duration, err error) error {
	if ctx.Err() == nil && wctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("%w within %s", errAskTimeout, timeout)
	}
	return err
}

// releaseLeftovers gives back at once what a listener handed this ask but it
// never used: the listener's lease holds those messages otherwise. Best
// effort, ids only: a failure is a line on stderr, never message text.
func (a *App) releaseLeftovers(ctx context.Context, c *sock.Client, left []*sockv1.Message, stderr io.Writer) {
	if len(left) == 0 {
		return
	}
	ids := make([]string, len(left))
	for i, m := range left {
		ids[i] = m.GetId()
	}
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseTimeout)
	defer cancel()
	if _, err := unary(rctx, a, c.Messaging.Release, &sockv1.ReleaseRequest{MessageIds: ids}); err != nil {
		warnf(stderr, "release %s: %v; the hub holds them until the listener's stream ends", strings.Join(ids, " "), err)
	}
}
