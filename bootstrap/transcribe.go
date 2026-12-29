package bootstrap

import (
	"context"
	"flag"
	"fmt"
	"io"

	vukem "github.com/AlexGalhardo/vukem"

	"github.com/AlexGalhardo/transylo/internal/transcribe"
)

// modelCommand installs a speech model. It is the only way a server gets one:
// a request never downloads anything.
type modelCommand struct{}

// Name implements vukem.Command.
func (modelCommand) Name() string { return "transcribe:model" }

// Description implements vukem.Command.
func (modelCommand) Description() string { return "Download a speech model for transcription" }

// Flags implements vukem.Command.
func (modelCommand) Flags(*flag.FlagSet) {}

// NoBoot implements vukem.NoBootCommand: a download needs no database.
func (modelCommand) NoBoot() bool { return true }

// Run implements vukem.Command.
func (modelCommand) Run(ctx context.Context, app *vukem.App, args []string) error {
	dir := transcribe.ModelDir(app.Source.Get)

	store, err := transcribe.NewStore(dir)
	if err != nil {
		return err
	}

	out := app.Stdout()

	if len(args) != 1 {
		fmt.Fprintf(out, "usage: app transcribe:model <name>\n\nModels, kept in %s:\n", dir)

		for _, m := range transcribe.Models() {
			installed := ""
			if _, err := store.Path(m.Name); err == nil {
				installed = "  (installed)"
			}

			fmt.Fprintf(out, "  %-16s %5d MB%s\n", m.Name, m.Size>>20, installed)
		}

		return vukem.ErrUsage
	}

	path, err := store.Download(ctx, args[0], printProgress(out))
	if err != nil {
		return err
	}

	_, err = fmt.Fprintf(out, "%s is installed: %s\nRestart the app to offer transcription.\n", args[0], path)

	return err
}

// printProgress writes a line for every tenth of a download.
func printProgress(w io.Writer) func(done, total int64) {
	next := int64(0)

	return func(done, total int64) {
		if total <= 0 {
			return
		}

		percent := done * 100 / total
		if percent < next {
			return
		}

		next = percent - percent%10 + 10

		fmt.Fprintf(w, "%3d%% of %d MB\n", percent, total>>20)
	}
}
