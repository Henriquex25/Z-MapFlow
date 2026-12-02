package nativeenv

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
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
func extract(ctx context.Context, archive, destination string, c Component) error {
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
	root, err := os.OpenRoot(destination)
	if err != nil {
		return err
	}
	defer root.Close()
	reader := tar.NewReader(contextReader{ctx, compressed})
	var entries []entry
	seen := map[string]bool{}
	var links []entry
	var total int64
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		name := header.Name
		if header.Typeflag == tar.TypeDir {
			name = strings.TrimSuffix(name, "/")
		}
		key := name
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if !safePath(name) || (name != c.Kind && !strings.HasPrefix(name, c.Kind+"/")) || seen[key] || len(entries) >= 250000 {
			return fmt.Errorf("invalid/duplicate archive path %q", name)
		}
		seen[key] = true
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			if info, e := root.Lstat(filepath.FromSlash(parent)); e == nil && !info.IsDir() {
				return fmt.Errorf("archive writes through a non-directory: %s", parent)
			}
		}
		if err := root.MkdirAll(filepath.FromSlash(path.Dir(name)), 0700); err != nil {
			return err
		}
		e := entry{Path: name, Mode: uint32(header.FileInfo().Mode().Perm())}
		switch header.Typeflag {
		case tar.TypeDir:
			e.Type = "dir"
			if err := root.MkdirAll(filepath.FromSlash(name), 0700); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if header.Size < 0 || header.Size > c.UnpackedBytes-total {
				return fmt.Errorf("archive exceeds declared unpacked size")
			}
			total += header.Size
			e.Type, e.Bytes = "file", header.Size
			output, err := root.OpenFile(filepath.FromSlash(name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			hash := sha256.New()
			_, err = io.Copy(io.MultiWriter(output, hash), reader)
			if err == nil {
				err = output.Chmod(header.FileInfo().Mode().Perm())
			}
			closeErr := output.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
			e.SHA256 = hex.EncodeToString(hash.Sum(nil))
		case tar.TypeSymlink:
			e.Type, e.Link = "symlink", header.Linkname
			target := path.Clean(path.Join(path.Dir(name), e.Link))
			if strings.HasPrefix(e.Link, "/") || strings.ContainsAny(e.Link, "\\:\x00") || (target != c.Kind && !strings.HasPrefix(target, c.Kind+"/")) {
				return fmt.Errorf("archive symlink leaves its component: %s", name)
			}
			if err := root.Symlink(filepath.FromSlash(e.Link), filepath.FromSlash(name)); err != nil {
				return err
			}
		case tar.TypeLink:
			e.Type, e.Link = "hardlink", header.Linkname
			if !safePath(e.Link) || !strings.HasPrefix(e.Link, c.Kind+"/") {
				return fmt.Errorf("archive hardlink leaves its component: %s", name)
			}
			links = append(links, e)
		default:
			return fmt.Errorf("unsupported archive entry type for %s", name)
		}
		entries = append(entries, e)
	}
	// Python tarfile emits backward file hardlinks. Do not accept symlink targets
	// or unresolved hardlink chains, even if they would stay within os.Root.
	byPath := map[string]entry{}
	for _, e := range entries {
		byPath[e.Path] = e
	}
	for _, link := range links {
		target, ok := byPath[link.Link]
		if !ok || target.Type != "file" || target.Bytes > c.UnpackedBytes-total {
			return fmt.Errorf("invalid archive hardlink target: %s", link.Link)
		}
		if err := root.Link(filepath.FromSlash(link.Link), filepath.FromSlash(link.Path)); err != nil {
			return err
		}
		total += target.Bytes
		for i := range entries {
			if entries[i].Path == link.Path {
				entries[i].Bytes, entries[i].SHA256, entries[i].Mode = target.Bytes, target.SHA256, target.Mode
				break
			}
		}
	}
	if total != c.UnpackedBytes {
		return fmt.Errorf("%s unpacked size mismatch: got %d, want %d", c.Kind, total, c.UnpackedBytes)
	}
	// Consume the gzip trailer too, rather than ignoring a truncated CRC trailer.
	if n, err := io.Copy(io.Discard, io.LimitReader(contextReader{ctx, compressed}, (1<<20)+1)); err != nil {
		return err
	} else if n > 1<<20 {
		return fmt.Errorf("excessive data after archive EOF")
	}
	if info, err := root.Lstat(c.Kind); err != nil || !info.IsDir() {
		return fmt.Errorf("archive lacks its component directory")
	}
	data, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	if err := root.WriteFile("inventory.json", data, 0600); err != nil {
		return err
	}
	index, _ := json.Marshal(componentIndex{Component: c, Inventory: digest(data)})
	return root.WriteFile("ready.json", index, 0600)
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
	if stored != c || !validHash(index.Inventory, 32) {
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
