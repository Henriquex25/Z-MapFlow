// Package nativeenv manages opt-in, pinned native compiler environments.
// It is independent of the desktop preferences and never installs global tools.
package nativeenv

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"path"
	"runtime"
	"strings"
)

type Bundle struct {
	Schema      int      `json:"schema"`
	Platform    string   `json:"platform"`
	ZMKRevision string   `json:"zmkRevision"`
	ToolchainID string   `json:"toolchainId"`
	Boards      []string `json:"boards,omitempty"`
	Profile     string   `json:"profile,omitempty"`
}

type Component struct {
	Kind          string            `json:"kind"`
	ID            string            `json:"id"`
	Archive       string            `json:"archive"`
	SHA256        string            `json:"sha256"`
	DownloadBytes int64             `json:"downloadBytes"`
	UnpackedBytes int64             `json:"unpackedBytes"`
	Upstream      []UpstreamArchive `json:"upstream,omitempty"`
}

// UpstreamArchive is acquired from its original publisher, never rehosted by
// the compiler release. Its complete archive and installed tree remain pinned.
type UpstreamArchive struct {
	Format        string `json:"format"`
	URL           string `json:"url"`
	SHA256        string `json:"sha256"`
	DownloadBytes int64  `json:"downloadBytes"`
	UnpackedBytes int64  `json:"unpackedBytes"`
	Prefix        string `json:"prefix"`
}

func componentDigest(c Component) string {
	if len(c.Upstream) == 0 {
		return c.SHA256
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%d\x00%d\x00", c.SHA256, c.DownloadBytes, c.UnpackedBytes)
	for _, p := range c.Upstream {
		fmt.Fprintf(h, "%s\x00%s\x00%s\x00%d\x00%d\x00", p.Format, p.Prefix, p.SHA256, p.DownloadBytes, p.UnpackedBytes)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func componentRecord(c Component) []byte {
	c.Archive = ""
	c.Upstream = append([]UpstreamArchive(nil), c.Upstream...)
	for i := range c.Upstream {
		c.Upstream[i].URL = ""
	}
	b, _ := json.Marshal(c)
	return b
}

type Descriptor struct {
	Path     string `json:"path"`
	Download string `json:"download,omitempty"`
	SHA256   string `json:"sha256"`
	Bytes    int64  `json:"bytes"`
}

type Catalog struct {
	Schema          int          `json:"schema"`
	Profile         string       `json:"profile"`
	Boards          []string     `json:"boards"`
	ZMKRevision     string       `json:"zmkRevision"`
	Platform        string       `json:"platform"`
	Components      []Component  `json:"components"`
	DescriptorFiles []Descriptor `json:"descriptorFiles"`
}

// Source's digest is supplied by a trusted caller, never learned from the same
// untrusted download. Production integration needs an embedded/signed catalog pin.
type Source struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

type Requirement struct {
	Platform    string
	ZMKRevision string
	Boards      []string
}

func HostPlatform() string { return runtime.GOOS + "/" + runtime.GOARCH }

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func validHash(value string, bytes int) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == bytes && value == strings.ToLower(value)
}

func safePath(value string) bool {
	return value != "" && value != "." && path.Clean(value) == value && !strings.HasPrefix(value, "/") && value != ".." && !strings.HasPrefix(value, "../") && !strings.ContainsAny(value, "\\:\x00")
}

func parseCatalog(data []byte, pin string, req Requirement) (Catalog, error) {
	var catalog Catalog
	if !validHash(pin, 32) || digest(data) != pin {
		return catalog, fmt.Errorf("catalog SHA-256 does not match its trusted pin")
	}
	if err := json.Unmarshal(data, &catalog); err != nil {
		return catalog, err
	}
	if (catalog.Schema != 1 && catalog.Schema != 2) || catalog.Profile == "" || !validHash(catalog.ZMKRevision, 20) || len(catalog.Boards) == 0 || len(catalog.Components) != 3 || len(catalog.DescriptorFiles) == 0 {
		return catalog, fmt.Errorf("invalid native environment catalog")
	}
	if catalog.Platform != HostPlatform() || (catalog.Platform != "linux/amd64" && catalog.Platform != "windows/amd64") {
		return catalog, fmt.Errorf("catalog does not support host platform %s", HostPlatform())
	}
	if err := compatible(catalog, req); err != nil {
		return catalog, err
	}
	kinds := map[string]bool{}
	for _, c := range catalog.Components {
		if (c.Kind != "runtime" && c.Kind != "sdk" && c.Kind != "sources") || kinds[c.Kind] || !validHash(c.SHA256, 32) || c.ID != c.Kind+"-"+componentDigest(c)[:16] || !safePath(c.Archive) || strings.Contains(c.Archive, "/") || !strings.HasSuffix(c.Archive, ".tar.gz") || c.DownloadBytes <= 0 || c.DownloadBytes > 16<<30 || c.UnpackedBytes <= 0 || c.UnpackedBytes > 32<<30 {
			return catalog, fmt.Errorf("invalid or duplicate component %q", c.Kind)
		}
		if len(c.Upstream) > 16 || (len(c.Upstream) > 0 && (catalog.Schema != 2 || c.Kind != "runtime")) {
			return catalog, fmt.Errorf("invalid upstream runtime set")
		}
		seen := map[string]bool{}
		var bytes int64
		for _, p := range c.Upstream {
			u, err := url.Parse(p.URL)
			if err != nil || u.User != nil || u.Host == "" || u.Fragment != "" {
				return catalog, fmt.Errorf("invalid upstream URL")
			}
			ip := net.ParseIP(u.Hostname())
			if u.Scheme != "https" && !(u.Scheme == "http" && ip != nil && ip.IsLoopback()) {
				return catalog, fmt.Errorf("upstream archives require HTTPS")
			}
			key := p.SHA256 + "\x00" + p.Prefix
			if (p.Format != "conda" && p.Format != "zip") || !safePath(p.Prefix) || (p.Prefix != c.Kind && !strings.HasPrefix(p.Prefix, c.Kind+"/")) || !validHash(p.SHA256, 32) || p.DownloadBytes <= 0 || p.DownloadBytes > 2<<30 || p.UnpackedBytes <= 0 || p.UnpackedBytes > 8<<30 || seen[key] {
				return catalog, fmt.Errorf("invalid upstream archive")
			}

			seen[key] = true
			bytes += p.UnpackedBytes
		}
		if bytes >= c.UnpackedBytes {
			return catalog, fmt.Errorf("upstream sizes exceed their component")
		}
		kinds[c.Kind] = true
	}
	files := map[string]bool{}
	var total int64
	for _, f := range catalog.DescriptorFiles {
		if f.Download != "" && (!safePath(f.Download) || strings.Contains(f.Download, "/")) {
			return catalog, fmt.Errorf("invalid descriptor download name")
		}
		if !safePath(f.Path) || (f.Path != "bundle.json" && (!strings.HasPrefix(f.Path, "provenance/") || strings.Count(f.Path, "/") != 1)) || files[strings.ToLower(f.Path)] || !validHash(f.SHA256, 32) || f.Bytes <= 0 || f.Bytes > 1<<20 {
			return catalog, fmt.Errorf("invalid descriptor %q", f.Path)
		}
		files[strings.ToLower(f.Path)] = true
		total += f.Bytes
	}
	if !files["bundle.json"] || total > 8<<20 {
		return catalog, fmt.Errorf("invalid descriptor set")
	}
	return catalog, nil
}

func compatible(c Catalog, req Requirement) error {
	if (req.Platform != "" && req.Platform != c.Platform) || (req.ZMKRevision != "" && req.ZMKRevision != c.ZMKRevision) {
		return fmt.Errorf("environment does not match the required platform/ZMK revision")
	}
	for _, board := range req.Boards {
		found := false
		for _, supported := range c.Boards {
			found = found || supported == board
		}
		if !found {
			return fmt.Errorf("native environment does not support board %s", board)
		}
	}
	return nil
}
