package nativeenv

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"z-mapflow/internal/storage"
)

var (
	ErrBusy         = errors.New("native environment store is busy; wait for the active operation/build")
	ErrNotInstalled = errors.New("native environment is not installed")
)

type Manager struct {
	Root              string
	Client            *http.Client
	AllowLoopbackHTTP bool // Tests/developer CLI only; never enabled by default.
}

type Installed struct {
	ID         string            `json:"id"`
	Bundle     Bundle            `json:"bundle"`
	Components map[string]string `json:"components"`
	Digests    map[string]string `json:"componentSha256"`
	Manifest   string            `json:"manifest"`
	Workspace  string            `json:"workspace"`
}

type Lease struct {
	Installed
	once      sync.Once
	file      *os.File
	root      string
	workspace string
	external  []leasedWorkspace
}

func (l *Lease) Close() error {
	var err error
	l.once.Do(func() {
		for _, external := range l.external {
			// Close without explicit unlock: an inherited supervisor descriptor
			// must keep protecting its workspace if the launcher exited early.
			external.file.Close()
			if cleanupErr := cleanupWorkspace(external.record); cleanupErr == nil {
				os.Remove(external.journal)
			} else if !errors.Is(cleanupErr, ErrBusy) {
				err = cleanupErr
			}
		}
		unlock(l.file)
		if closeErr := l.file.Close(); err == nil {
			err = closeErr
		}
	})
	return err
}

type ProfileStatus struct {
	ID            string `json:"id"`
	Platform      string `json:"platform"`
	ZMKRevision   string `json:"zmkRevision"`
	State         string `json:"state"`
	Error         string `json:"error,omitempty"`
	UnpackedBytes int64  `json:"unpackedBytes"`
}

type ComponentStatus struct {
	ID            string   `json:"id"`
	Kind          string   `json:"kind"`
	References    []string `json:"references"`
	UnpackedBytes int64    `json:"unpackedBytes"`
	State         string   `json:"state"`
}

type Status struct {
	Profiles          []ProfileStatus   `json:"profiles"`
	Components        []ComponentStatus `json:"components"`
	CacheBytes        int64             `json:"cacheBytes"`
	PendingWorkspaces int               `json:"pendingWorkspaces"`
}

func (m *Manager) lock() (string, *os.File, error) {
	if m.Root == "" {
		return "", nil, fmt.Errorf("a dedicated native environment directory is required")
	}
	root, err := filepath.Abs(m.Root)
	if err != nil {
		return "", nil, err
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", nil, err
	}
	// Refuse to adopt/delete an unrelated directory (e.g. a user's Downloads).
	marker := filepath.Join(root, "store.json")
	_, markerErr := os.Lstat(marker)
	if os.IsNotExist(markerErr) {
		entries, err := os.ReadDir(root)
		if err != nil {
			return "", nil, err
		}
		for _, entry := range entries {
			if entry.Name() != ".lock" {
				return "", nil, fmt.Errorf("environment directory is not empty or managed by Z-MapFlow")
			}
		}
	}
	file, err := os.OpenFile(filepath.Join(root, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return "", nil, err
	}
	if err := tryLock(file); err != nil {
		file.Close()
		return "", nil, err
	}
	failed := func(err error) (string, *os.File, error) { unlock(file); file.Close(); return "", nil, err }
	if os.IsNotExist(markerErr) {
		if err := storage.AtomicJSON(marker, map[string]any{"schema": 1, "owner": "z-mapflow-native"}); err != nil {
			return failed(err)
		}
	}
	data, err := os.ReadFile(marker)
	var identity struct {
		Schema int    `json:"schema"`
		Owner  string `json:"owner"`
	}
	if err != nil || json.Unmarshal(data, &identity) != nil || identity.Schema != 1 || identity.Owner != "z-mapflow-native" {
		return failed(fmt.Errorf("invalid native environment store marker"))
	}
	for _, name := range []string{"p", "c", "tmp", "downloads", "work"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(path, 0700); err != nil {
			return failed(err)
		}
		if info, err := os.Lstat(path); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return failed(fmt.Errorf("invalid managed directory %s", name))
		}
	}
	recoverWorkspaces(root)
	return root, file, nil
}

func release(file *os.File) { unlock(file); file.Close() }

func readProfile(root, id string, req Requirement) (Installed, Catalog, error) {
	var installed Installed
	var catalog Catalog
	if !validHash(id, 32) {
		return installed, catalog, fmt.Errorf("invalid environment ID")
	}
	profile := filepath.Join(root, "p", id)
	data, err := os.ReadFile(filepath.Join(profile, "catalog.json"))
	if os.IsNotExist(err) {
		return installed, catalog, ErrNotInstalled
	}
	if err != nil {
		return installed, catalog, err
	}
	catalog, err = parseCatalog(data, id, req)
	if err != nil {
		return installed, catalog, err
	}
	for _, descriptor := range catalog.DescriptorFiles {
		data, err := os.ReadFile(filepath.Join(profile, filepath.FromSlash(descriptor.Path)))
		if err != nil || int64(len(data)) != descriptor.Bytes || digest(data) != descriptor.SHA256 {
			return installed, catalog, fmt.Errorf("installed descriptor %s is missing/corrupt", descriptor.Path)
		}
	}
	data, err = os.ReadFile(filepath.Join(profile, "bundle.json"))
	if err != nil {
		return installed, catalog, err
	}
	var bundle Bundle
	if json.Unmarshal(data, &bundle) != nil || bundle.Schema != 1 || bundle.Platform != catalog.Platform || bundle.ZMKRevision != catalog.ZMKRevision || bundle.Profile != catalog.Profile || !validHash(bundle.ToolchainID, 32) || !sameStrings(bundle.Boards, catalog.Boards) {
		return installed, catalog, fmt.Errorf("bundle descriptor does not match the catalog")
	}
	// Verify the original producer's provenance-derived toolchain identity too.
	var provenance []Descriptor
	for _, f := range catalog.DescriptorFiles {
		if strings.HasPrefix(f.Path, "provenance/") {
			provenance = append(provenance, f)
		}
	}
	sort.Slice(provenance, func(i, j int) bool { return provenance[i].Path < provenance[j].Path })
	hash := sha256.New()
	for _, f := range provenance {
		data, _ := os.ReadFile(filepath.Join(profile, filepath.FromSlash(f.Path)))
		hash.Write([]byte(strings.TrimPrefix(f.Path, "provenance/") + "\x00"))
		hash.Write(data)
		hash.Write([]byte{0})
	}
	if len(provenance) == 0 || hex.EncodeToString(hash.Sum(nil)) != bundle.ToolchainID {
		return installed, catalog, fmt.Errorf("bundle provenance identity mismatch")
	}
	paths := map[string]string{}
	digests := map[string]string{}
	for _, component := range catalog.Components {
		paths[component.Kind] = filepath.Join(root, "c", component.ID, component.Kind)
		digests[component.Kind] = componentDigest(component)
	}
	// No absolute paths are persisted in profiles. Moving a portable installation
	// selects a fresh runtime workspace without re-downloading immutable packages.
	location := digest([]byte(root))[:12]
	installed = Installed{ID: id, Bundle: bundle, Manifest: filepath.Join(profile, "bundle.json"), Components: paths, Digests: digests, Workspace: filepath.Join(root, "work", id[:16]+"-"+location)}
	return installed, catalog, nil
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	a, b = append([]string{}, a...), append([]string{}, b...)
	sort.Strings(a)
	sort.Strings(b)
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Install reuses verified components and requires no network if this exact
// profile is already installed. Repair explicitly hashes installed file contents.
func (m *Manager) Install(ctx context.Context, source Source, req Requirement, repair bool, progress func(Progress)) (Installed, error) {
	root, lock, err := m.lock()
	if err != nil {
		return Installed{}, err
	}
	defer release(lock)
	if !validHash(source.SHA256, 32) {
		return Installed{}, fmt.Errorf("a trusted catalog SHA-256 is required")
	}
	installed, current, err := readProfile(root, source.SHA256, req)
	if err == nil && !repair {
		for _, c := range current.Components {
			if err := componentReady(filepath.Join(root, "c", c.ID), c); err != nil {
				return Installed{}, fmt.Errorf("environment needs repair: %w", err)
			}
		}
		return installed, nil
	}
	if ctx.Err() != nil {
		return Installed{}, ctx.Err()
	}
	data, err := m.fetch(ctx, source.URL, source.SHA256, 1<<20)
	if err != nil {
		return Installed{}, err
	}
	catalog, err := parseCatalog(data, source.SHA256, req)
	if err != nil {
		return Installed{}, err
	}
	stage, err := os.MkdirTemp(filepath.Join(root, "tmp"), "profile-")
	if err != nil {
		return Installed{}, err
	}
	defer removeTree(stage)
	if err := os.WriteFile(filepath.Join(stage, "catalog.json"), data, 0600); err != nil {
		return Installed{}, err
	}
	for _, f := range catalog.DescriptorFiles {
		name := f.Download
		if name == "" {
			name = f.Path
		}
		url, err := resolveURL(source.URL, name)
		if err != nil {
			return Installed{}, err
		}
		data, err := m.fetch(ctx, url, f.SHA256, f.Bytes)
		if err != nil || int64(len(data)) != f.Bytes {
			return Installed{}, fmt.Errorf("download descriptor %s: size/hash mismatch (%v)", f.Path, err)
		}
		filename := filepath.Join(stage, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
			return Installed{}, err
		}
		if err := os.WriteFile(filename, data, 0600); err != nil {
			return Installed{}, err
		}
	}
	// Validate descriptors before downloading hundreds of MiB of tools.
	validationRoot, err := os.MkdirTemp(filepath.Join(root, "tmp"), "validate-")
	if err != nil {
		return Installed{}, err
	}
	defer removeTree(validationRoot)
	if err := os.MkdirAll(filepath.Join(validationRoot, "p"), 0700); err != nil {
		return Installed{}, err
	}
	if err := os.Rename(stage, filepath.Join(validationRoot, "p", source.SHA256)); err != nil {
		return Installed{}, err
	}
	stage = filepath.Join(validationRoot, "p", source.SHA256)
	if _, _, err := readProfile(validationRoot, source.SHA256, req); err != nil {
		return Installed{}, err
	}
	for _, c := range catalog.Components {
		if err := ctx.Err(); err != nil {
			return Installed{}, err
		}
		base := filepath.Join(root, "c", c.ID)
		check := componentReady(base, c)
		if check == nil && repair {
			if progress != nil {
				progress(Progress{Stage: "verify", Component: c.Kind})
			}
			check = verifyComponent(ctx, base, c)
		}
		if check == nil {
			continue
		}
		// A short content ID is only an address; compare its full digest before
		// replacing any existing component, including during repair.
		if bytes, e := os.ReadFile(filepath.Join(base, "ready.json")); e == nil {
			var previous componentIndex
			if json.Unmarshal(bytes, &previous) == nil && componentDigest(previous.Component) != componentDigest(c) {
				return Installed{}, fmt.Errorf("component ID collision: %s", c.ID)
			}
		}
		url, err := resolveURL(source.URL, c.Archive)
		if err != nil {
			return Installed{}, err
		}
		archive := filepath.Join(root, "downloads", c.SHA256+".part")
		if err := m.download(ctx, url, c, archive, progress); err != nil {
			return Installed{}, fmt.Errorf("download %s: %w", c.Kind, err)
		}
		var upstream []string
		for _, p := range c.Upstream {
			filename := filepath.Join(root, "downloads", p.SHA256+".part")
			request := Component{Kind: c.Kind, SHA256: p.SHA256, DownloadBytes: p.DownloadBytes}
			if err := m.download(ctx, p.URL, request, filename, progress); err != nil {
				return Installed{}, fmt.Errorf("download upstream runtime: %w", err)
			}
			upstream = append(upstream, filename)
		}
		if progress != nil {
			progress(Progress{Stage: "extract", Component: c.Kind})
		}
		componentStage, err := os.MkdirTemp(filepath.Join(root, "tmp"), "component-")
		if err != nil {
			return Installed{}, err
		}
		err = extractProgress(ctx, archive, componentStage, c, progress, upstream...)
		if err == nil {
			err = replaceDirectory(componentStage, base)
		}
		removeTree(componentStage)
		if err != nil {
			return Installed{}, fmt.Errorf("install %s: %w", c.Kind, err)
		}
		if repair {
			if err := removeTree(filepath.Join(root, "work")); err != nil {
				return Installed{}, err
			}
			if err := os.MkdirAll(filepath.Join(root, "work"), 0700); err != nil {
				return Installed{}, err
			}
		}
		if err := os.Remove(archive); err != nil {
			return Installed{}, err
		}
		for _, filename := range upstream {
			if err := os.Remove(filename); err != nil {
				return Installed{}, err
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return Installed{}, err
	}
	if repair {
		workspaces, err := os.ReadDir(filepath.Join(root, "work"))
		if err != nil {
			return Installed{}, err
		}
		for _, w := range workspaces {
			if strings.HasPrefix(w.Name(), source.SHA256[:16]+"-") {
				if err := removeTree(filepath.Join(root, "work", w.Name())); err != nil {
					return Installed{}, err
				}
			}
		}
	}
	if err := replaceDirectory(stage, filepath.Join(root, "p", source.SHA256)); err != nil {
		return Installed{}, err
	}
	installed, _, err = readProfile(root, source.SHA256, req)
	return installed, err
}

// Existing profiles/components remain intact until the replacement is complete.
// The exclusive store lock prevents readers from seeing the two-rename window.
func replaceDirectory(source, destination string) error {
	backup := source + "-old"
	if _, err := os.Lstat(destination); err == nil {
		if err := os.Rename(destination, backup); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(source, destination); err != nil {
		_ = os.Rename(backup, destination)
		return err
	}
	return removeTree(backup)
}

func (m *Manager) Acquire(id string, req Requirement) (*Lease, error) {
	root, lock, err := m.lock()
	if err != nil {
		return nil, err
	}
	installed, catalog, err := readProfile(root, id, req)
	if err == nil {
		for _, c := range catalog.Components {
			if err = componentReady(filepath.Join(root, "c", c.ID), c); err != nil {
				break
			}
		}
	}
	if err != nil {
		release(lock)
		return nil, err
	}
	return &Lease{Installed: installed, file: lock, root: root, workspace: installed.Workspace}, nil
}

func (m *Manager) Verify(ctx context.Context, id string) error {
	root, lock, err := m.lock()
	if err != nil {
		return err
	}
	defer release(lock)
	_, catalog, err := readProfile(root, id, Requirement{})
	if err != nil {
		return err
	}
	for _, c := range catalog.Components {
		if err := verifyComponent(ctx, filepath.Join(root, "c", c.ID), c); err != nil {
			return fmt.Errorf("verify %s: %w", c.Kind, err)
		}
	}
	return nil
}

func (m *Manager) Inspect() (Status, error) {
	root, lock, err := m.lock()
	if err != nil {
		return Status{}, err
	}
	defer release(lock)
	status := Status{Profiles: []ProfileStatus{}, Components: []ComponentStatus{}}
	profiles, err := os.ReadDir(filepath.Join(root, "p"))
	if err != nil {
		return status, err
	}
	components := map[string]*ComponentStatus{}
	unknownReferences := false
	for _, profile := range profiles {
		installed, catalog, err := readProfile(root, profile.Name(), Requirement{})
		item := ProfileStatus{ID: profile.Name(), State: "ready"}
		if err != nil {
			item.State, item.Error = "repair-needed", err.Error()
			unknownReferences = true
		} else {
			item.Platform, item.ZMKRevision = installed.Bundle.Platform, installed.Bundle.ZMKRevision
			for _, c := range catalog.Components {
				item.UnpackedBytes += c.UnpackedBytes
				if err := componentReady(filepath.Join(root, "c", c.ID), c); err != nil {
					item.State, item.Error = "repair-needed", err.Error()
				}
				if components[c.ID] == nil {
					components[c.ID] = &ComponentStatus{ID: c.ID, Kind: c.Kind, UnpackedBytes: c.UnpackedBytes, State: "referenced"}
				}
				components[c.ID].References = append(components[c.ID].References, profile.Name())
			}
		}
		status.Profiles = append(status.Profiles, item)
	}
	directories, err := os.ReadDir(filepath.Join(root, "c"))
	if err != nil {
		return status, err
	}
	for _, directory := range directories {
		if components[directory.Name()] != nil {
			continue
		}
		item := &ComponentStatus{ID: directory.Name(), References: []string{}, State: "unreferenced"}
		if unknownReferences {
			item.State = "reference-unknown"
		}
		data, err := os.ReadFile(filepath.Join(root, "c", directory.Name(), "ready.json"))
		var index componentIndex
		if err != nil || json.Unmarshal(data, &index) != nil || index.Component.ID != directory.Name() {
			item.State = "repair-needed"
		} else {
			item.Kind, item.UnpackedBytes = index.Component.Kind, index.Component.UnpackedBytes
		}
		components[item.ID] = item
	}
	for _, c := range components {
		status.Components = append(status.Components, *c)
	}
	sort.Slice(status.Components, func(i, j int) bool { return status.Components[i].ID < status.Components[j].ID })
	for _, name := range []string{"work", "downloads", "tmp"} {
		err = filepath.WalkDir(filepath.Join(root, name), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.Type().IsRegular() {
				info, err := d.Info()
				if err != nil {
					return err
				}
				status.CacheBytes += info.Size()
			}
			return nil
		})
		if err != nil {
			return status, err
		}
	}
	journals, _ := os.ReadDir(filepath.Join(root, "tmp"))
	for _, entry := range journals {
		if strings.HasPrefix(entry.Name(), "workspace-") && strings.HasSuffix(entry.Name(), ".json") {
			status.PendingWorkspaces++
		}
	}
	return status, nil
}

func (m *Manager) ClearCache() error {
	root, lock, err := m.lock()
	if err != nil {
		return err
	}
	defer release(lock)
	for _, name := range []string{"work", "downloads", "tmp"} {
		if name == "tmp" {
			entries, err := os.ReadDir(filepath.Join(root, name))
			if err != nil {
				return err
			}
			for _, entry := range entries {
				if strings.HasPrefix(entry.Name(), "workspace-") && strings.HasSuffix(entry.Name(), ".json") {
					continue
				}
				if err := removeTree(filepath.Join(root, name, entry.Name())); err != nil {
					return err
				}
			}
			continue
		}
		if err := removeTree(filepath.Join(root, name)); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(root, name), 0700); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) Remove(id string) error {
	if !validHash(id, 32) {
		return fmt.Errorf("invalid environment ID")
	}
	return m.remove(id)
}

func (m *Manager) PruneUnused() error { return m.remove("") }

func (m *Manager) remove(id string) error {
	root, lock, err := m.lock()
	if err != nil {
		return err
	}
	defer release(lock)
	profiles, err := os.ReadDir(filepath.Join(root, "p"))
	if err != nil {
		return err
	}
	used := map[string]bool{}
	for _, p := range profiles {
		if p.Name() == id {
			continue
		}
		_, catalog, err := readProfile(root, p.Name(), Requirement{})
		if err != nil {
			return fmt.Errorf("cannot safely collect shared components: repair/remove profile %s first: %w", p.Name(), err)
		}
		for _, c := range catalog.Components {
			used[c.ID] = true
		}
	}
	if id != "" {
		if err := removeTree(filepath.Join(root, "p", id)); err != nil {
			return err
		}
	}
	workspaces, err := os.ReadDir(filepath.Join(root, "work"))
	if err != nil {
		return err
	}
	for _, w := range workspaces {
		if id != "" && strings.HasPrefix(w.Name(), id[:16]+"-") {
			if err := removeTree(filepath.Join(root, "work", w.Name())); err != nil {
				return err
			}
		}
	}
	components, err := os.ReadDir(filepath.Join(root, "c"))
	if err != nil {
		return err
	}
	for _, c := range components {
		if !used[c.Name()] {
			if err := removeTree(filepath.Join(root, "c", c.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}
