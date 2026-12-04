package nativeenv

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"z-mapflow/internal/storage"
)

// CanonicalPath also resolves an existing ancestor when the final path does not
// exist yet. A space-free alias must not hide an incompatible physical path.
func CanonicalPath(name string) (string, error) {
	abs, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	var tail []string
	for {
		resolved, err := filepath.EvalSymlinks(abs)
		if err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, tail[i])
			}
			return resolved, nil
		}
		if !os.IsNotExist(err) || filepath.Dir(abs) == abs {
			return "", err
		}
		tail = append(tail, filepath.Base(abs))
		abs = filepath.Dir(abs)
	}
}

func CompilerPathCompatible(name string) bool {
	if runtime.GOOS == "windows" && len(name) > 100 {
		return false
	}
	for _, c := range name {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || strings.ContainsRune("/\\:._-", c) {
			continue
		}
		return false
	}
	return name != ""
}

// CompilerBuildPathCompatible reserves space for Zephyr's generated target and
// object/dependency names. ASCII alone does not protect GCC from MAX_PATH.
func CompilerBuildPathCompatible(name string) bool {
	return CompilerPathCompatible(name) && (runtime.GOOS != "windows" || len(name) <= 72)
}

type CompilerPaths struct {
	Build      string            `json:"build"`
	Cache      string            `json:"cache"`
	Components map[string]string `json:"components"`
	Temporary  bool              `json:"temporary"`
}

type workspaceRecord struct {
	Schema  int    `json:"schema"`
	Token   string `json:"token"`
	Profile string `json:"profile"`
	Path    string `json:"path"`
}

type leasedWorkspace struct {
	record  workspaceRecord
	journal string
	file    *os.File
}

func compatibleTempBases() []string {
	bases := []string{os.TempDir()}
	if runtime.GOOS == "windows" {
		if system := os.Getenv("SystemRoot"); system != "" {
			bases = append(bases, filepath.Join(system, "Temp"))
		}
	} else {
		bases = append(bases, "/tmp", "/var/tmp")
	}
	var result []string
	seen := map[string]bool{}
	for _, base := range bases {
		canonical, err := CanonicalPath(base)
		if err != nil || !CompilerPathCompatible(canonical) || seen[canonical] {
			continue
		}
		if runtime.GOOS == "windows" && len(canonical) > 35 {
			continue
		}
		seen[canonical] = true
		result = append(result, canonical)
	}
	return result
}

func (l *Lease) live() error {
	if l.file == nil {
		return fmt.Errorf("native environment lease is closed")
	}
	_, err := l.file.Stat()
	return err
}

// PrepareCompilerPaths retains the zero-copy fast path for compatible stores.
// Other paths use a private physical ASCII view, never a symlink alias that
// Python/CMake may resolve back to the unsupported original spelling.
func (l *Lease) PrepareCompilerPaths(ctx context.Context, progress func(Progress)) (CompilerPaths, error) {
	if err := l.live(); err != nil {
		return CompilerPaths{}, err
	}
	paths := CompilerPaths{Cache: l.Workspace, Build: filepath.Join(l.Workspace, "build"), Components: map[string]string{}}
	for kind, name := range l.Components {
		paths.Components[kind] = name
	}
	if CompilerPathCompatible(paths.Cache) && CompilerBuildPathCompatible(paths.Build) && CompilerPathCompatible(paths.Components["sdk"]) && CompilerPathCompatible(paths.Components["sources"]) {
		return paths, nil
	}
	var lastErr error
	for _, base := range compatibleTempBases() {
		if err := ctx.Err(); err != nil {
			return CompilerPaths{}, err
		}
		var token [16]byte
		if _, err := rand.Read(token[:]); err != nil {
			return CompilerPaths{}, err
		}
		record := workspaceRecord{Schema: 1, Token: hex.EncodeToString(token[:]), Profile: l.ID}
		record.Path = filepath.Join(base, "zmapflow-native-"+record.Token)
		if !CompilerBuildPathCompatible(filepath.Join(record.Path, "b")) || !CompilerPathCompatible(filepath.Join(record.Path, "cache")) {
			lastErr = fmt.Errorf("temporary base leaves insufficient room for compiler output paths")
			continue
		}
		journal := filepath.Join(l.root, "tmp", "workspace-"+record.Token+".json")
		if err := storage.AtomicJSON(journal, record); err != nil {
			return CompilerPaths{}, err
		}
		if err := mkdirPrivate(record.Path); err != nil {
			os.Remove(journal)
			lastErr = err
			continue
		}
		marker, _ := json.Marshal(record)
		if err := os.WriteFile(filepath.Join(record.Path, "owner.json"), marker, 0600); err != nil {
			removeTree(record.Path)
			os.Remove(journal)
			lastErr = err
			continue
		}
		file, err := os.OpenFile(filepath.Join(record.Path, ".lease"), os.O_CREATE|os.O_RDWR, 0600)
		if err == nil {
			err = tryLock(file)
		}
		if err != nil {
			if file != nil {
				file.Close()
			}
			removeTree(record.Path)
			os.Remove(journal)
			lastErr = err
			continue
		}
		l.external = append(l.external, leasedWorkspace{record: record, journal: journal, file: file})
		paths.Temporary = true
		if !CompilerPathCompatible(paths.Cache) {
			paths.Cache = filepath.Join(record.Path, "cache")
		}
		paths.Build = filepath.Join(record.Path, "b")
		if progress != nil {
			progress(Progress{Stage: "workspace", Component: "build"})
		}
		for _, kind := range []string{"sdk", "sources"} {
			if CompilerPathCompatible(paths.Components[kind]) {
				continue
			}
			if progress != nil {
				progress(Progress{Stage: "workspace", Component: kind})
			}
			view := filepath.Join(record.Path, kind)
			if err := materialize(ctx, l.Components[kind], view); err != nil {
				return CompilerPaths{}, err
			}
			paths.Components[kind] = view
		}
		return paths, nil
	}
	return CompilerPaths{}, fmt.Errorf("no writable compatible temporary directory is available: %v", lastErr)
}

func materialize(ctx context.Context, source, destination string) error {
	return filepath.WalkDir(source, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		relative, err := filepath.Rel(source, name)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0700)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			link, err := os.Readlink(name)
			if err != nil {
				return err
			}
			resolved := filepath.Clean(filepath.Join(filepath.Dir(relative), link))
			if filepath.IsAbs(link) || resolved == ".." || strings.HasPrefix(resolved, ".."+string(filepath.Separator)) {
				return fmt.Errorf("component link leaves its tree")
			}
			return os.Symlink(link, target)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("invalid component file %s", relative)
		}
		// On Windows clearing readonly attributes when deleting a hardlink also
		// affects its source. Copy readonly files so cleanup cannot mutate them.
		gitMetadata := strings.Contains("/"+filepath.ToSlash(relative)+"/", "/.git/")
		if !gitMetadata && (runtime.GOOS != "windows" || info.Mode().Perm()&0200 != 0) {
			if err := os.Link(name, target); err == nil {
				return nil
			}
		}
		input, err := os.Open(name)
		if err != nil {
			return err
		}
		defer input.Close()
		output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = io.Copy(output, contextReader{ctx, input})
		if err == nil {
			err = output.Chmod(info.Mode().Perm())
		}
		closeErr := output.Close()
		if err != nil {
			return err
		}
		return closeErr
	})
}

func cleanupWorkspace(record workspaceRecord) error {
	if record.Schema != 1 || !validHash(record.Token, 16) || !validHash(record.Profile, 32) || filepath.Base(record.Path) != "zmapflow-native-"+record.Token || !filepath.IsAbs(record.Path) {
		return fmt.Errorf("invalid compiler workspace record")
	}
	allowed := false
	for _, base := range compatibleTempBases() {
		allowed = allowed || filepath.Dir(record.Path) == base
	}
	if !allowed {
		return fmt.Errorf("compiler workspace is outside approved temporary directories")
	}
	info, err := os.Lstat(record.Path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("compiler workspace is not a regular directory")
	}
	data, err := os.ReadFile(filepath.Join(record.Path, "owner.json"))
	if os.IsNotExist(err) {
		// A crash before writing the owner marker can leave an empty directory.
		// Remove only if empty; never recursively adopt unmarked contents.
		return os.Remove(record.Path)
	}
	if err != nil {
		return err
	}
	var owner workspaceRecord
	if json.Unmarshal(data, &owner) != nil || owner != record {
		return fmt.Errorf("compiler workspace owner mismatch")
	}
	file, err := os.OpenFile(filepath.Join(record.Path, ".lease"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	if err := tryLock(file); err != nil {
		file.Close()
		return err
	}
	// Holding a Windows file handle prevents directory deletion. No other writer
	// can acquire this root through its journal while the store lease is held.
	unlock(file)
	file.Close()
	// Keep ownership evidence until the payload is gone. If cleanup is itself
	// interrupted, the next operation can safely finish removing the remainder.
	entries, err := os.ReadDir(record.Path)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() == "owner.json" || entry.Name() == ".lease" {
			continue
		}
		if err := removeTree(filepath.Join(record.Path, entry.Name())); err != nil {
			return err
		}
	}
	if err := os.Remove(filepath.Join(record.Path, ".lease")); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Remove(filepath.Join(record.Path, "owner.json")); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.Remove(record.Path)
}

func recoverWorkspaces(root string) {
	entries, _ := os.ReadDir(filepath.Join(root, "tmp"))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), "workspace-") || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		name := filepath.Join(root, "tmp", entry.Name())
		data, err := os.ReadFile(name)
		if err != nil || len(data) > 4096 {
			continue
		}
		var record workspaceRecord
		if json.Unmarshal(data, &record) != nil || entry.Name() != "workspace-"+record.Token+".json" {
			continue
		}
		if cleanupWorkspace(record) == nil {
			os.Remove(name)
		}
	}
}

// ResetRuntime removes only the lease's private working runtime. Installed
// components, build snapshots and downloaded templates are never removed.
func (l *Lease) ResetRuntime(cache string) error {
	if err := l.live(); err != nil {
		return err
	}
	allowed := cache == l.workspace
	for _, external := range l.external {
		allowed = allowed || cache == filepath.Join(external.record.Path, "cache")
	}
	if !allowed {
		return fmt.Errorf("runtime cache does not belong to this lease")
	}
	if err := removeTree(filepath.Join(cache, "runtime")); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(cache, ".runtime-ready")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
