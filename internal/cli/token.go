package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newTokenCmd(app *App) *cobra.Command {
	var project, name string
	cmd := &cobra.Command{
		Use:   "token",
		Short: "Print the project puppet's token, pairing this machine first if it must",
		Long: "Print the token of the puppet sock-mcp would speak as in --project, alone on stdout, so it works as a " +
			"credential helper. Without a machine key on this machine it pairs through the enrollment key " +
			"(SOCK_ENROLL, or the enrollment_key file): approve the request on your phone. The machine key is " +
			"saved to the config file. Outside a git repository the puppet is named --name (or SOCK_NAME), else it " +
			"is \"<directory> <user>@<host>\". Progress goes to stderr. Like --as-puppet it ignores --token and --url.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := app.projectToken(cmd.Context(), project, name, cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), cfg.Token)
			return err
		},
	}
	cmd.Flags().StringVar(&project, "project", "", "the project directory (default: the working directory; CLAUDE_PROJECT_DIR wins when set)")
	cmd.Flags().StringVar(&name, "name", "", "outside git, the puppet's name (default $SOCK_NAME, then the directory)")
	return cmd
}
