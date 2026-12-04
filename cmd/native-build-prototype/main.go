// native-build-prototype exercises the real generator/manager without opening
// the desktop or accessing the user's saved project. Docker remains the app default.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
	"z-mapflow/internal/devices"
	"z-mapflow/internal/devices/lily58"
	"z-mapflow/internal/devices/silakka54"
	"z-mapflow/internal/devices/soflev2"
	"z-mapflow/internal/firmware"
	"z-mapflow/internal/models"
	"z-mapflow/internal/nativeenv"
	"z-mapflow/internal/project"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	bundle := flag.String("bundle", "", "prepared native bundle for the current Linux/Windows amd64 host")
	environment := flag.String("environment", "", "managed native environment store (instead of --bundle)")
	catalogURL := flag.String("catalog-url", "", "pinned package catalog URL for managed builds")
	catalogSHA := flag.String("catalog-sha256", "", "trusted catalog SHA-256 for managed builds")
	loopback := flag.Bool("allow-loopback-http", false, "developer fixture only: permit HTTP on literal loopback addresses")
	work := flag.String("work", "", "private writable experiment directory, outside bundle")
	cache := flag.String("cache", "", "optional native cache path without spaces; defaults to WORK/native-cache")
	input := flag.String("project", "", "optional exported project JSON; default: synthetic Sofle fixture")
	variant := flag.String("variant", "nice_nano_v2", "hardware variant for the synthetic fixture")
	keyboard := flag.String("keyboard", "sofle_v2", "keyboard plugin for the synthetic fixture")
	dongle := flag.Bool("status-sync", false, "enable status relay and portrait OLEDs on the synthetic fixture")
	docker := flag.Bool("docker-baseline", false, "use the existing Docker provider for comparison")
	flag.Parse()
	if *work == "" || (!*docker && *bundle == "" && *environment == "") {
		return fmt.Errorf("required: --work PATH and one of --bundle PATH, --environment PATH or --docker-baseline")
	}
	if *environment != "" && (*docker || *bundle != "" || *cache != "" || *catalogSHA == "") {
		return fmt.Errorf("managed builds require --catalog-sha256 and cannot use --bundle/--cache/--docker-baseline")
	}
	root, err := filepath.Abs(*work)
	if err != nil {
		return err
	}
	r, err := devices.NewRegistry(soflev2.NewDevice(), lily58.NewDevice(), silakka54.NewWirelessDevice())
	if err != nil {
		return err
	}
	s := project.Service{Root: filepath.Join(root, "fixture"), Registry: r}
	p, err := s.New(*keyboard)
	if err != nil {
		return err
	}
	p.VariantID = *variant
	p.Options.Locale = "pt-br"
	p.Layout.Macros = []models.Macro{{ID: "zm_native_macro", Name: "Prototype copy", TapMs: 10, WaitMs: 10, Steps: []models.MacroStep{{Kind: "tap", Binding: "&kp LC(C)"}}}}
	p.Layout.Layers[0].Keys[0].Code = "&zm_native_macro"
	p.Layout.Layers[0].Keys[1].Code = "&kp PT_C_CEDILLA"
	if *dongle {
		p.Options.PeripheralStatusSync = true
		for _, id := range []string{"left", "right"} {
			p.BuildTargets = append(p.BuildTargets, models.BuildTarget{TargetID: id, Snippets: []string{project.PortraitSnippet}})
		}
	}
	if *input != "" {
		data, err := os.ReadFile(*input)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, &p); err != nil {
			return err
		}
	}
	p, err = s.Save(p)
	if err != nil {
		return err
	}
	if *cache == "" {
		*cache = filepath.Join(root, "native-cache")
	}
	var provider firmware.Provider = firmware.NativePrototypeProvider{BundleRoot: *bundle, CacheRoot: *cache}
	if *environment != "" {
		provider = firmware.ManagedNativePrototypeProvider{Environment: &nativeenv.Manager{Root: *environment, AllowLoopbackHTTP: *loopback}, Source: nativeenv.Source{URL: *catalogURL, SHA256: *catalogSHA}}
	}
	if *docker {
		provider = firmware.DockerProvider{}
	}
	m := firmware.Manager{Root: root, Registry: r, Provider: provider}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	start := time.Now()
	job, err := m.Start(ctx, p)
	if err != nil {
		return err
	}
	fmt.Println("Build", job.ID, "in", root)
	stage := ""
	for {
		b := m.Current()
		if b.Stage != stage {
			fmt.Println("Stage:", b.Stage)
			stage = b.Stage
		}
		if b.Status != "running" {
			fmt.Printf("%s: %d artifacts in %.2fs; logs: %s\n", b.Status, len(b.Artifacts), time.Since(start).Seconds(), filepath.Join(root, "builds", job.ID, "build.log"))
			if b.Status != "success" {
				for _, line := range b.Logs {
					fmt.Fprintln(os.Stderr, line)
				}
				return fmt.Errorf("%s", b.Error)
			}
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
}
