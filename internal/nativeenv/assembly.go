package nativeenv

import (
	"archive/tar"
	"archive/zip"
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

	"github.com/klauspost/compress/zstd"
)

type assembly struct {
	ctx       context.Context
	root      *os.Root
	component Component
	entries   []entry
	seen      map[string]bool
	links     []entry
	total     int64
	progress  *progressWriter
}

func (s *assembly) add(h *tar.Header, input io.Reader, prefix string, mergeDirs bool) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	name := h.Name
	if h.Typeflag == tar.TypeDir {
		name = strings.TrimSuffix(name, "/")
	}
	if !safePath(name) {
		return fmt.Errorf("invalid archive path %q", name)
	}
	if prefix != "" {
		name = prefix + "/" + name
	}
	kind := s.component.Kind
	if name != kind && !strings.HasPrefix(name, kind+"/") {
		return fmt.Errorf("archive leaves its component")
	}
	key := name
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	if s.seen[key] {
		if mergeDirs && h.Typeflag == tar.TypeDir {
			for _, e := range s.entries {
				if e.Path == name && e.Type == "dir" {
					return nil
				}
			}
		}
		return fmt.Errorf("invalid/duplicate archive path %q", name)
	}
	if len(s.entries) >= 250000 {
		return fmt.Errorf("too many archive entries")
	}
	s.seen[key] = true
	for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
		if info, err := s.root.Lstat(filepath.FromSlash(parent)); err == nil && !info.IsDir() {
			return fmt.Errorf("archive writes through a non-directory: %s", parent)
		}
	}
	if err := s.root.MkdirAll(filepath.FromSlash(path.Dir(name)), 0700); err != nil {
		return err
	}
	e := entry{Path: name, Mode: uint32(h.FileInfo().Mode().Perm())}
	switch h.Typeflag {
	case tar.TypeDir:
		e.Type = "dir"
		if err := s.root.MkdirAll(filepath.FromSlash(name), 0700); err != nil {
			return err
		}
	case tar.TypeReg, tar.TypeRegA:
		if h.Size < 0 || h.Size > s.component.UnpackedBytes-s.total {
			return fmt.Errorf("archive exceeds declared unpacked size")
		}
		s.total += h.Size
		e.Type, e.Bytes = "file", h.Size
		output, err := s.root.OpenFile(filepath.FromSlash(name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		hash := sha256.New()
		n, err := io.Copy(io.MultiWriter(output, hash, s.progress), io.LimitReader(contextReader{s.ctx, input}, h.Size))
		if err == nil && n != h.Size {
			err = io.ErrUnexpectedEOF
		}
		if err == nil {
			err = output.Chmod(h.FileInfo().Mode().Perm())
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
		e.Type, e.Link = "symlink", h.Linkname
		target := path.Clean(path.Join(path.Dir(name), e.Link))
		if strings.HasPrefix(e.Link, "/") || strings.ContainsAny(e.Link, "\\:\x00") || (target != kind && !strings.HasPrefix(target, kind+"/")) {
			return fmt.Errorf("archive symlink leaves its component: %s", name)
		}
		if err := s.root.Symlink(filepath.FromSlash(e.Link), filepath.FromSlash(name)); err != nil {
			return err
		}
	case tar.TypeLink:
		if !safePath(h.Linkname) {
			return fmt.Errorf("invalid archive hardlink")
		}
		e.Type, e.Link = "hardlink", h.Linkname
		if prefix != "" {
			e.Link = prefix + "/" + e.Link
		}
		if !strings.HasPrefix(e.Link, kind+"/") {
			return fmt.Errorf("archive hardlink leaves its component")
		}
		s.links = append(s.links, e)
	default:
		return fmt.Errorf("unsupported archive entry type for %s", name)
	}
	s.entries = append(s.entries, e)
	return nil
}

func (s *assembly) tar(input io.Reader, prefix string, mergeDirs, licensesOnly bool) error {
	reader := tar.NewReader(contextReader{s.ctx, input})
	for {
		h, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if licensesOnly {
			if !safePath(strings.TrimSuffix(h.Name, "/")) {
				return fmt.Errorf("unsafe package metadata path")
			}
			if !strings.HasPrefix(h.Name, "info/licenses/") {
				continue
			}
			copy := *h
			copy.Name = strings.TrimPrefix(h.Name, "info/licenses/")
			if copy.Name == "" {
				continue
			}
			if copy.Typeflag != tar.TypeReg && copy.Typeflag != tar.TypeRegA && copy.Typeflag != tar.TypeDir {
				return fmt.Errorf("unsupported upstream license entry")
			}
			h = &copy
		}
		if err := s.add(h, reader, prefix, mergeDirs); err != nil {
			return err
		}
	}
	if n, err := io.Copy(io.Discard, io.LimitReader(contextReader{s.ctx, input}, (1<<20)+1)); err != nil {
		return err
	} else if n > 1<<20 {
		return fmt.Errorf("excessive data after archive EOF")
	}
	return nil
}

func (s *assembly) upstream(filename string, p UpstreamArchive) error {
	archive, err := zip.OpenReader(filename)
	if err != nil {
		return err
	}
	defer archive.Close()
	if len(archive.File) > 250000 {
		return fmt.Errorf("too many upstream ZIP entries")
	}
	start := s.total
	if p.Format == "zip" {
		for _, f := range archive.File {
			if f.Mode()&os.ModeType != 0 && !f.FileInfo().IsDir() {
				return fmt.Errorf("unsupported upstream ZIP entry")
			}
			h, err := tar.FileInfoHeader(f.FileInfo(), "")
			if err != nil {
				return err
			}
			h.Name = f.Name
			stream, err := f.Open()
			if err != nil {
				return err
			}
			err = s.add(h, stream, p.Prefix, true)
			if err == nil {
				_, err = io.Copy(io.Discard, contextReader{s.ctx, stream})
			}
			closeErr := stream.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
		}
	} else {
		members := map[string]*zip.File{}
		seen := map[string]bool{}
		for _, f := range archive.File {
			name := f.Name
			if !safePath(name) || strings.Contains(name, "/") || seen[name] {
				return fmt.Errorf("invalid conda ZIP path")
			}
			seen[name] = true
			kind := ""
			if strings.HasPrefix(name, "pkg-") && strings.HasSuffix(name, ".tar.zst") {
				kind = "pkg"
			}
			if strings.HasPrefix(name, "info-") && strings.HasSuffix(name, ".tar.zst") {
				kind = "info"
			}
			if kind != "" {
				if members[kind] != nil || f.Mode()&os.ModeType != 0 {
					return fmt.Errorf("duplicate/invalid conda stream")
				}
				members[kind] = f
			} else if name != "metadata.json" {
				return fmt.Errorf("unexpected conda ZIP member")
			}
		}
		for _, kind := range []string{"pkg", "info"} {
			member := members[kind]
			if member == nil {
				return fmt.Errorf("missing conda %s stream", kind)
			}
			compressed, err := member.Open()
			if err != nil {
				return err
			}
			decoder, err := zstd.NewReader(contextReader{s.ctx, compressed}, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true), zstd.WithDecoderMaxMemory(256<<20))
			if err != nil {
				compressed.Close()
				return err
			}
			prefix := p.Prefix
			limit := p.UnpackedBytes + (128 << 20)
			if kind == "info" {
				prefix = s.component.Kind + "/licenses/upstream/" + p.SHA256[:16]
				limit = 64 << 20
			}
			bounded := &io.LimitedReader{R: decoder, N: limit + 1}
			err = s.tar(bounded, prefix, true, kind == "info")
			if err == nil && bounded.N == 0 {
				err = fmt.Errorf("oversized upstream stream")
			}
			decoder.Close()
			if err == nil {
				_, err = io.Copy(io.Discard, contextReader{s.ctx, compressed})
			}
			closeErr := compressed.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
		}
	}
	if err := s.resolveLinks(); err != nil {
		return err
	}

	if s.total-start != p.UnpackedBytes {
		return fmt.Errorf("upstream unpacked size mismatch: got %d, want %d", s.total-start, p.UnpackedBytes)
	}
	return nil
}

func (s *assembly) resolveLinks() error {
	byPath := map[string]entry{}
	for _, e := range s.entries {
		byPath[e.Path] = e
	}
	for _, link := range s.links {
		target, ok := byPath[link.Link]
		if !ok || target.Type != "file" || target.Bytes > s.component.UnpackedBytes-s.total {
			return fmt.Errorf("invalid archive hardlink target: %s", link.Link)
		}
		if err := s.root.Link(filepath.FromSlash(link.Link), filepath.FromSlash(link.Path)); err != nil {
			return err
		}
		s.total += target.Bytes
		s.progress.advance(target.Bytes, false)
		for i := range s.entries {
			if s.entries[i].Path == link.Path {
				s.entries[i].Bytes, s.entries[i].SHA256, s.entries[i].Mode = target.Bytes, target.SHA256, target.Mode
				break
			}
		}
	}
	s.links = nil
	return nil
}

func (s *assembly) finish() error {
	if err := s.resolveLinks(); err != nil {
		return err
	}
	if s.total != s.component.UnpackedBytes {
		return fmt.Errorf("%s unpacked size mismatch: got %d, want %d", s.component.Kind, s.total, s.component.UnpackedBytes)
	}
	if info, err := s.root.Lstat(s.component.Kind); err != nil || !info.IsDir() {
		return fmt.Errorf("archive lacks its component directory")
	}
	// Upstream archive prefixes and sparse ZIP/TAR directory lists can create
	// parent directories without explicit headers. Inventory those too.
	if err := fs.WalkDir(s.root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		key := name
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if !s.seen[key] {
			if !d.IsDir() {
				return fmt.Errorf("untracked assembled file: %s", name)
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			s.entries = append(s.entries, entry{Path: name, Type: "dir", Mode: uint32(info.Mode().Perm())})
			s.seen[key] = true
		}
		return nil
	}); err != nil {
		return err
	}
	data, err := json.Marshal(s.entries)
	if err != nil {
		return err
	}
	if err = s.root.WriteFile("inventory.json", data, 0600); err != nil {
		return err
	}
	index, _ := json.Marshal(componentIndex{Component: s.component, Inventory: digest(data)})
	return s.root.WriteFile("ready.json", index, 0600)
}
