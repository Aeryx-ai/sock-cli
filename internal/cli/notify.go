package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	client "github.com/aeryx-ai/sock-client"
)

func newNotifyCmd(app *App) *cobra.Command {
	var project, name string
	cmd := &cobra.Command{
		Use:   "notify [text...]",
		Short: "Message your owner as the project's puppet",
		Long: "Post text (the arguments, else stdin) to your owner as the puppet sock token would print, pairing this " +
			"machine first if it must. The message id goes to stderr. Like sock token it ignores --token and --url.",
		RunE: func(cmd *cobra.Command, args []string) error {
			text, err := readText(args, cmd.InOrStdin(), app.StdinIsTTY())
			if err != nil {
				return err
			}
			_, c, err := app.projectSDK(cmd.Context(), project, name, cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			m, err := c.Notify(cmd.Context(), text)
			if err != nil {
				return app.describe(client.Describe(err))
			}
			_, err = fmt.Fprintln(cmd.ErrOrStderr(), "sent "+line(m.GetId()))
			return err
		},
	}
	puppetFlags(cmd, &project, &name)
	return cmd
}
