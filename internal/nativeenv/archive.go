package nativeenv

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

type entry struct {
	Path   string `json:"path"`
	Type   string `json:"type"`
	Bytes  int64  `json:"bytes,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
	Link   string `json:"link,omitempty"`
	Mode   uint32 `json:"mode,omitempty"`
}

type componentIndex struct {
	Component Component `json:"component"`
	Inventory string    `json:"inventorySha256"`
}

// Extract into an unpublished directory. os.Root bounds every filesystem access;
// explicit path/link checks additionally keep each archive inside its own kind.
func extract(ctx context.Context, archive, destination string, c Component, upstream ...string) error {
	return extractProgress(ctx, archive, destination, c, nil, upstream...)
}

func extractProgress(ctx context.Context, archive, destination string, c Component, progress func(Progress), upstream ...string) error {
	if len(upstream) != len(c.Upstream) {
		return fmt.Errorf("missing upstream archives")
	}
	root, err := os.OpenRoot(destination)
	if err != nil {
		return err
	}
	defer root.Close()
	counter := &progressWriter{write: progress, state: Progress{Stage: "extract", Component: c.Kind, Total: c.UnpackedBytes}}
	counter.advance(0, true)
	state := assembly{ctx: ctx, root: root, component: c, seen: map[string]bool{}, progress: counter}
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	compressed, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer compressed.Close()
	if err = state.tar(compressed, "", false, false); err != nil {
		return err
	}
	if err = state.resolveLinks(); err != nil {
		return err
	}
	for i, part := range c.Upstream {
		if err := state.upstream(upstream[i], part); err != nil {
			return err
		}
	}
	if err := state.finish(); err != nil {
		return err
	}
	counter.advance(0, true)
	return nil
}

func componentReady(base string, c Component) error {
	for _, name := range []string{"", c.Kind} {
		info, err := os.Lstat(filepath.Join(base, name))
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("component %s is missing or not a regular directory", c.Kind)
		}
	}
	data, err := os.ReadFile(filepath.Join(base, "ready.json"))
	if err != nil {
		return err
	}
	var index componentIndex
	if json.Unmarshal(data, &index) != nil {
		return fmt.Errorf("component %s installation record is invalid", c.Kind)
	}
	// Transport names may change when promoting the same content to release
	// assets. Identity and inventory remain bound to the full content digest.
	stored := index.Component
	stored.Archive = c.Archive
	if !bytes.Equal(componentRecord(stored), componentRecord(c)) || !validHash(index.Inventory, 32) {
		return fmt.Errorf("component %s installation record is invalid", c.Kind)
	}
	return nil
}

func verifyComponent(ctx context.Context, base string, c Component) error {
	if err := componentReady(base, c); err != nil {
		return err
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return err
	}
	defer root.Close()
	data, err := root.ReadFile("ready.json")
	if err != nil {
		return err
	}
	var index componentIndex
	if err := json.Unmarshal(data, &index); err != nil {
		return err
	}
	data, err = root.ReadFile("inventory.json")
	if err != nil || digest(data) != index.Inventory {
		return fmt.Errorf("%s inventory is missing or corrupt", c.Kind)
	}
	var entries []entry
	if err := json.Unmarshal(data, &entries); err != nil {
		return err
	}
	expected := map[string]entry{}
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		expected[e.Path] = e
		info, err := root.Lstat(filepath.FromSlash(e.Path))
		if err != nil {
			return fmt.Errorf("%s: %w", e.Path, err)
		}
		switch e.Type {
		case "dir":
			if !info.IsDir() {
				return fmt.Errorf("%s is not a directory", e.Path)
			}
		case "symlink":
			link, err := root.Readlink(filepath.FromSlash(e.Path))
			if err != nil || filepath.ToSlash(link) != e.Link {
				return fmt.Errorf("%s symlink changed", e.Path)
			}
		case "file", "hardlink":
			if !info.Mode().IsRegular() || info.Size() != e.Bytes || (runtime.GOOS != "windows" && info.Mode().Perm()&0111 != os.FileMode(e.Mode)&0111) {
				return fmt.Errorf("%s size/type/permissions changed", e.Path)
			}
			file, err := root.Open(filepath.FromSlash(e.Path))
			if err != nil {
				return err
			}
			hash, err := hashFile(ctx, file)
			file.Close()
			if err != nil {
				return err
			}
			if hash != e.SHA256 {
				return fmt.Errorf("%s checksum changed", e.Path)
			}
		default:
			return fmt.Errorf("invalid component inventory entry")
		}
	}
	return fs.WalkDir(root.FS(), c.Kind, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, ok := expected[name]; !ok && !d.IsDir() {
			return fmt.Errorf("unexpected component file: %s", name)
		}
		return nil
	})
}
