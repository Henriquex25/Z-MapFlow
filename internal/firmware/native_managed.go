package firmware

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"z-mapflow/internal/models"
	"z-mapflow/internal/nativeenv"
	"z-mapflow/internal/project"
	"z-mapflow/internal/storage"
)

// ManagedNativePrototypeProvider is opt-in in the developer CLI only. Desktop
// builds still use Docker; their history/flash fingerprints are not migrated.
type ManagedNativePrototypeProvider struct {
	Environment *nativeenv.Manager
	Source      nativeenv.Source
}

func (n ManagedNativePrototypeProvider) Run(ctx context.Context, dir string, p models.Project, plugin models.Plugin, log func(string)) error {
	if n.Environment == nil {
		return fmt.Errorf("native environment manager is required")
	}
	root, err := nativeenv.CanonicalPath(n.Environment.Root)
	if err != nil {
		return err
	}
	job, err := nativeenv.CanonicalPath(dir)
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(root, job)
	if err != nil {
		return err
	}
	if relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return fmt.Errorf("build snapshots must be outside the managed environment store")
	}
	if err := nativeProjectModules(p, plugin); err != nil {
		return err
	}
	variant, err := project.Variant(p, plugin)
	if err != nil {
		return err
	}
	req := nativeenv.Requirement{Platform: nativeenv.HostPlatform(), ZMKRevision: plugin.ZMKRevision}
	for _, target := range variant.Targets {
		req.Boards = append(req.Boards, target.Board)
	}
	stage := ""
	_, err = n.Environment.Install(ctx, n.Source, req, false, func(progress nativeenv.Progress) {
		current := progress.Stage + ":" + progress.Component
		if current != stage {
			log("ZMAPFLOW_STAGE:environment_" + progress.Stage)
			log("Native environment: " + current)
			stage = current
		}
	})
	if err != nil {
		return err
	}
	lease, err := n.Environment.Acquire(n.Source.SHA256, req)
	if err != nil {
		return err
	}
	defer func() {
		if err := lease.Close(); err != nil {
			log("Native temporary workspace cleanup deferred: " + err.Error())
		}
	}()
	paths, err := lease.PrepareCompilerPaths(ctx, func(p nativeenv.Progress) {
		log("ZMAPFLOW_STAGE:environment_workspace")
		log("Preparing compatible compiler paths: " + p.Component)
	})
	if err != nil {
		return err
	}
	// Record the exact environment independently of the desktop's current Docker
	// fingerprints. This file stays with the private experiment's build snapshot.
	if err := storage.AtomicJSON(filepath.Join(dir, "native-environment.json"), lease.Installed); err != nil {
		return err
	}
	if err := storage.AtomicJSON(filepath.Join(dir, "native-workspace.json"), paths); err != nil {
		return err
	}
	inputs := lease.Installed
	inputs.Components = paths.Components
	provider := NativePrototypeProvider{BundleRoot: filepath.Dir(lease.Manifest), CacheRoot: paths.Cache, managed: &inputs, lease: lease}
	return provider.Run(ctx, dir, p, plugin, log)
}
