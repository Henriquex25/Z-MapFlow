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

// ManagedNativePrototypeProvider is the opt-in experimental integrated compiler.
type ManagedNativePrototypeProvider struct {
	Environment *nativeenv.Manager
	Source      nativeenv.Source
	ToolchainID string
}

func (n ManagedNativePrototypeProvider) Run(ctx context.Context, dir string, p models.Project, plugin models.Plugin, log func(string)) error {
	return n.RunProgress(ctx, dir, p, plugin, log, func(nativeenv.Progress) {})
}

func (n ManagedNativePrototypeProvider) BuildEnvironment(plugin models.Plugin) Environment {
	return Environment{Provider: "native", CatalogID: n.Source.SHA256, ZMKRevision: plugin.ZMKRevision, ToolchainID: n.ToolchainID}
}

func NativeRequirement(p models.Project, plugin models.Plugin) (nativeenv.Requirement, error) {
	req := nativeenv.Requirement{Platform: nativeenv.HostPlatform(), ZMKRevision: plugin.ZMKRevision}
	if err := nativeProjectModules(p, plugin); err != nil {
		return req, err
	}
	variant, err := project.Variant(p, plugin)
	if err != nil {
		return req, err
	}
	for _, target := range variant.Targets {
		req.Boards = append(req.Boards, target.Board)
	}
	return req, nil
}

func (n ManagedNativePrototypeProvider) RunProgress(ctx context.Context, dir string, p models.Project, plugin models.Plugin, log func(string), report func(nativeenv.Progress)) error {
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
	req, err := NativeRequirement(p, plugin)
	if err != nil {
		return err
	}
	stage := ""
	_, err = n.Environment.Install(ctx, n.Source, req, false, func(progress nativeenv.Progress) {
		report(progress)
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
		report(p)
		log("ZMAPFLOW_STAGE:environment_workspace")
		log("Preparing compatible compiler paths: " + p.Component)
	})
	if err != nil {
		return err
	}
	// Keep exact provenance beside the firmware snapshot, including after removal
	// of the installed compiler or relocation of its working cache.
	if err := storage.AtomicJSON(filepath.Join(dir, "native-environment.json"), lease.Installed); err != nil {
		return err
	}
	if err := storage.AtomicJSON(filepath.Join(dir, "native-workspace.json"), paths); err != nil {
		return err
	}
	inputs := lease.Installed
	inputs.Components = paths.Components
	provider := NativePrototypeProvider{BundleRoot: filepath.Dir(lease.Manifest), CacheRoot: paths.Cache, BuildRoot: paths.Build, managed: &inputs, lease: lease}
	return provider.Run(ctx, dir, p, plugin, log)
}
