package launcher

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/kandev/kandev/internal/maintenance"
)

const maintenanceDowngradeTarget = "accept-downgrade"

func runMaintenanceDowngrade(argv []string) int {
	flags := flag.NewFlagSet("kandev maintenance "+maintenanceDowngradeTarget, flag.ContinueOnError)
	home := flags.String("home-dir", "", "Kandev home directory override")
	confirmed := flags.Bool("no-running-backends", false, "Confirm that no backend uses this PostgreSQL database")
	flags.Usage = func() {
		_, _ = fmt.Fprintln(flags.Output(), `Usage: kandev maintenance accept-downgrade [--home-dir <path>] [--no-running-backends]
Forfeit unfinished exact cancellations and protected streams. Stop all backends first.`)
		flags.PrintDefaults()
	}
	if err := flags.Parse(argv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		flags.Usage()
		return 2
	}
	cfg, err := loadBootstrapConfigWithHome(*home)
	if err == nil {
		applyMaintenanceHomeDirOverride(cfg, *home)
		summary, overrideErr := maintenance.AcceptDowngrade(context.Background(), resolveHomeDirForConfig(cfg), resolveDatabasePathForConfig(cfg), cfg.Database, *confirmed)
		if overrideErr == nil {
			fmt.Printf("Downgrade accepted: forfeited %s.\n", summary)
			return 0
		}
		err = overrideErr
	}
	fmt.Fprintf(os.Stderr, "[kandev] %v\n", err)
	return 1
}
