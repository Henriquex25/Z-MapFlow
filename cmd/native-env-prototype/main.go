// native-env-prototype exercises the managed package lifecycle, not desktop UI.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"z-mapflow/internal/nativeenv"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) < 2 {
		return fmt.Errorf("usage: native-env-prototype install|repair|list|verify|remove|clear-cache|prune --root PATH [--catalog-url URL --catalog-sha256 HASH | --id HASH]")
	}
	flags := flag.NewFlagSet(os.Args[1], flag.ContinueOnError)
	root := flags.String("root", "", "dedicated installed/portable environment directory")
	url := flags.String("catalog-url", "", "catalog URL")
	pin := flags.String("catalog-sha256", "", "trusted catalog SHA-256")
	id := flags.String("id", "", "installed environment catalog SHA-256")
	loopback := flags.Bool("allow-loopback-http", false, "developer fixture only: allow literal loopback HTTP")
	if err := flags.Parse(os.Args[2:]); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	manager := &nativeenv.Manager{Root: *root, AllowLoopbackHTTP: *loopback}
	print := func(value any) error { return json.NewEncoder(os.Stdout).Encode(value) }
	switch os.Args[1] {
	case "install", "repair":
		last := ""
		installed, err := manager.Install(ctx, nativeenv.Source{URL: *url, SHA256: *pin}, nativeenv.Requirement{Platform: nativeenv.HostPlatform()}, os.Args[1] == "repair", func(p nativeenv.Progress) {
			stage := p.Stage + ":" + p.Component
			if stage != last {
				fmt.Fprintln(os.Stderr, stage)
				last = stage
			}
		})
		if err != nil {
			return err
		}
		return print(installed)
	case "list":
		status, err := manager.Inspect()
		if err != nil {
			return err
		}
		return print(status)
	case "verify":
		return manager.Verify(ctx, *id)
	case "remove":
		return manager.Remove(*id)
	case "clear-cache":
		return manager.ClearCache()
	case "prune":
		return manager.PruneUnused()
	default:
		return fmt.Errorf("unknown native environment action %q", os.Args[1])
	}
}
