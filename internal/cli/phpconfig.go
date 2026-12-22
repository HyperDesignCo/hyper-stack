package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/hyperdesign/hyper-stack/internal/app"
	"github.com/hyperdesign/hyper-stack/internal/config"
)

// phpConfigCmd is "hyper php:config": the php.ini values and Xdebug.
func phpConfigCmd(run func(func(context.Context, *app.App, []string) error) func(*cobra.Command, []string) error) *cobra.Command {
	c := &cobra.Command{
		Use:   "php:config",
		Short: "Show or change PHP's memory, upload and time limits, and turn Xdebug on or off",
		Long: `Without options it shows the PHP settings. With options it changes them for every
project and restarts PHP:

  hyper php:config --memory 1024 --upload 256
  hyper php:config --xdebug trigger    debug the requests that ask for it (browser extension)
  hyper php:config --xdebug always     debug every request
  hyper php:config --xdebug off        back to full speed

Your editor listens for Xdebug on port 9003 (the standard one).`,
		Args: cobra.NoArgs,
	}
	d := config.DefaultPHPSettings()
	f := c.Flags()
	f.Int("memory", d.MemoryMB, "memory limit in MB")
	f.Int("upload", d.UploadMB, "largest upload in MB")
	f.Int("time", d.MaxSeconds, "time limit of a request in seconds (0 for none)")
	f.Int("vars", d.MaxInputVars, "most form fields in one request (max_input_vars)")
	f.String("xdebug", d.Xdebug, "off, trigger or always (Windows only)")
	f.Bool("reset", false, "go back to the original values first")
	c.RunE = run(func(ctx context.Context, a *app.App, _ []string) error {
		if f.NFlag() == 0 {
			a.PrintPHPSettings()
			return nil
		}
		s := a.S.PHP
		if reset, _ := f.GetBool("reset"); reset {
			s = d
		}
		for name, to := range map[string]*int{"memory": &s.MemoryMB, "upload": &s.UploadMB, "time": &s.MaxSeconds, "vars": &s.MaxInputVars} {
			if f.Changed(name) {
				*to, _ = f.GetInt(name)
			}
		}
		if f.Changed("xdebug") {
			s.Xdebug, _ = f.GetString("xdebug")
		}
		return a.SetPHPSettings(ctx, s)
	})
	return c
}
