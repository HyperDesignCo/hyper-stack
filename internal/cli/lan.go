package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/hyperdesign/hyper-stack/internal/app"
)

// lanCmd is "hyper lan": whether other devices can open the projects.
func lanCmd(run func(func(context.Context, *app.App, []string) error) func(*cobra.Command, []string) error) *cobra.Command {
	return &cobra.Command{
		Use:       "lan [on|off]",
		Short:     "Show or change whether other devices on the network can open the projects",
		Args:      cobra.MatchAll(cobra.MaximumNArgs(1), cobra.OnlyValidArgs),
		ValidArgs: []string{"on", "off"},
		RunE: run(func(ctx context.Context, a *app.App, args []string) error {
			if len(args) == 0 {
				a.PrintLANSites()
				return nil
			}
			return a.SetLANSites(ctx, args[0] == "on")
		}),
	}
}
