package cli

import (
	"github.com/spf13/cobra"

	sockv1 "github.com/aeryx-ai/sock-contract/gen/go/sock/v1"
)

func newEnrollmentKeyCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{Use: "enrollment-key", Short: "The key that lets a box ask your phone to pair it"}
	var label string
	create := &cobra.Command{
		Use:   "create",
		Short: "Mint your enrollment key",
		Long: "Mint an enrollment key (sock_ek_…): it can only ask your phone to pair a machine, and nothing else. It is " +
			"printed alone on stdout, once, so it pipes; the device id and a warning go to stderr. Any previous " +
			"enrollment key is revoked. Needs a login from the last 10 minutes. Give it to a box as SOCK_ENROLL.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			label, err := labelOr(label, "enrollment")
			if err != nil {
				return err
			}
			c, err := app.clients()
			if err != nil {
				return err
			}
			res, err := unary(cmd.Context(), app, c.Identity.MintEnrollmentKey, &sockv1.MintEnrollmentKeyRequest{Label: label})
			if err != nil {
				return err
			}
			if app.jsonOut {
				return app.printer().json(cmd.OutOrStdout(), res)
			}
			warn(cmd.ErrOrStderr(), "any previous enrollment key is now revoked")
			return printToken(cmd, res.GetToken(), res.GetDevice().GetId())
		},
	}
	create.Flags().StringVar(&label, "label", "", "what the key is for (default enrollment)")
	cmd.AddCommand(create)
	return cmd
}
