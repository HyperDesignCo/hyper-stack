package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/hyperdesign/hyper-stack/internal/update"
)

func updateCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "update",
		Short: "Install the newest Hyper Stack (projects, databases and settings are kept)",
		Long: `Checks GitHub for a newer Hyper Stack release. If there is one, it downloads it,
checks it against the release's checksums, and replaces this program. A running
dashboard is restarted. Your projects, databases and settings are not touched.`,
		Args: cobra.NoArgs,
	}
	c.Flags().Bool("check", false, "only say whether a newer version exists")
	c.RunE = func(cmd *cobra.Command, _ []string) error {
		check, _ := cmd.Flags().GetBool("check")
		in, err := update.Check(cmd.Context())
		if err != nil {
			return err
		}
		switch {
		case in.Dev:
			fmt.Printf("This is a development build (%s). The newest release is %s.\n", in.Current, in.Latest)
			return nil
		case !in.Available:
			fmt.Printf("Hyper Stack %s is the newest version.\n", in.Current)
			return nil
		}
		fmt.Printf("Hyper Stack %s is available (you have %s). What is new: %s\n", in.Latest, in.Current, in.Notes)
		if check {
			fmt.Println("Install it with: hyper update")
			return nil
		}
		return update.Apply(cmd.Context(), in.Latest, os.Stdout, true)
	}
	return c
}
