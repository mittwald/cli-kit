// Command demo shows the visual packages of cli-kit at work. Run it from the
// module root:
//
//	go run ./examples/demo <command>
//
// Run without a command to browse all demos, or use --help to list them.
// "inputs" opens the tabbed playground and "inputs --inline" walks through
// all the prompts at the terminal cursor.
//
// Every command keeps its output plain when it does not go to a terminal,
// so piping it through cat shows what a script would read. --color and
// --links take auto, always or never.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/mittwald/cli-kit/buildinfo"
	"github.com/mittwald/cli-kit/cobrax"
	"github.com/mittwald/cli-kit/live"
)

func main() {
	os.Exit(run())
}

// run builds and executes the command tree. It is separate from main so its
// deferred calls run before the process exits.
func run() int {
	// Never leave the cursor hidden or the terminal in raw mode, also when
	// the demo is interrupted.
	defer live.InstallSignalRestore()()

	root := newDemoCommand()
	err := root.Execute()
	if errors.Is(err, errDemoMenu) {
		err = runGallery(root, nil)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "demo:", err)
		return 1
	}
	return 0
}

func newDemoCommand() *cobra.Command {
	root := &cobra.Command{
		Args:          cobra.NoArgs,
		RunE:          runGallery,
		Use:           "demo",
		Short:         "Show the visual packages of cli-kit at work",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	cobrax.AddColorFlag(root, "when to use color: auto, always or never")
	links := cobrax.AddModeFlag(root, "links", "when to make links: auto, always or never")

	info := buildinfo.Get()
	cobrax.SetVersion(root, info)
	addDemos(root, "Inputs", newInputsCommand(), newPickCommand(), newDateTimeCommand(), newNumberCommand(), newAgeCommand(), newTimelineCommand())
	addDemos(root, "Applications", newTabsCommand(), newTUICommand())
	addDemos(root, "Motion", newProgressCommand(), newLiveCommand(), newSpinnersCommand(), newBigTextCommand())
	addDemos(root, "Output", newTableCommand(), newThemeCommand(), newNoticeCommand(), newTermCommand(links))
	root.AddCommand(cobrax.NewVersionCommand(info))
	cobrax.NoFileArgs(root)
	// The completion command exists only once the subcommands are added.
	cobrax.AddCompletionInstall(cobrax.HardenCompletion(root))

	return root
}
