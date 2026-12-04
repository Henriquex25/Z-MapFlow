package nativeenv

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func upstreamFixture(t *testing.T, f *fixtureServer, unsafe string) {
	t.Helper()
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	for _, kind := range []string{"pkg", "info"} {
		var stream bytes.Buffer
		tw := tar.NewWriter(&stream)
		name, content := "Library/bin/upstream.exe", "original publisher payload"
		if unsafe != "" {
			name = unsafe
		}
		if kind == "info" {
			name, content = "info/licenses/LICENSE", "publisher license"
		}
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0555, Typeflag: tar.TypeReg, Size: int64(len(content))}); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(content))
		tw.Close()
		encoder, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
		if err != nil {
			t.Fatal(err)
		}
		output, err := writer.Create(kind + "-fixture.tar.zst")
		if err != nil {
			t.Fatal(err)
		}
		output.Write(encoder.EncodeAll(stream.Bytes(), nil))
		encoder.Close()
	}
	writer.Close()
	raw := archive.Bytes()
	f.files["original.conda"] = raw
	c := &f.cat.Components[0]
	c.Upstream = []UpstreamArchive{{Format: "conda", URL: f.server.URL + "/original.conda", SHA256: digest(raw), DownloadBytes: int64(len(raw)), UnpackedBytes: int64(len("original publisher payloadpublisher license")), Prefix: "runtime"}}
	c.UnpackedBytes += c.Upstream[0].UnpackedBytes
	c.ID = c.Kind + "-" + componentDigest(*c)[:16]
	f.cat.Schema = 2
	f.publish(t, "")
}

func TestOriginalPublisherAssemblyOfflineRepairAndIdentity(t *testing.T) {
	f := newFixture(t)
	upstreamFixture(t, f, "")
	manager := &Manager{Root: filepath.Join(t.TempDir(), "private store"), AllowLoopbackHTTP: true}
	installed, err := manager.Install(context.Background(), f.source(), Requirement{}, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = manager.Verify(context.Background(), installed.ID); err != nil {
		t.Fatal(err)
	}
	c := f.cat.Components[0]
	if installed.Digests["runtime"] != componentDigest(c) {
		t.Fatal("assembled identity ignores upstream parts")
	}
	payload := filepath.Join(installed.Components["runtime"], "Library", "bin", "upstream.exe")
	if data, err := os.ReadFile(payload); err != nil || string(data) != "original publisher payload" {
		t.Fatal("original payload missing", err)
	}
	license := filepath.Join(installed.Components["runtime"], "licenses", "upstream", c.Upstream[0].SHA256[:16], "LICENSE")
	if data, err := os.ReadFile(license); err != nil || string(data) != "publisher license" {
		t.Fatal("license missing", err)
	}
	changed := c
	changed.Upstream = append([]UpstreamArchive(nil), c.Upstream...)
	changed.Upstream[0].URL = "https://another.example/original.conda"
	if !bytes.Equal(componentRecord(c), componentRecord(changed)) || componentDigest(c) != componentDigest(changed) {
		t.Fatal("transport changed immutable content identity")
	}
	changed.Upstream[0].SHA256 = strings.Repeat("f", 64)
	if componentDigest(c) == componentDigest(changed) {
		t.Fatal("upstream change kept immutable component identity")
	}
	// Repair must reacquire original inputs and then retain the assembled files
	// offline, even after the mutable working cache has been cleared.
	os.Chmod(payload, 0600)
	os.WriteFile(payload, []byte("corrupted"), 0555)
	if err = manager.Verify(context.Background(), installed.ID); err == nil {
		t.Fatal("unverified original file")
	}
	if _, err = manager.Install(context.Background(), f.source(), Requirement{}, true, nil); err != nil {
		t.Fatal(err)
	}
	if f.counts()["original.conda"] != 2 {
		t.Fatal("repair did not reacquire the original")
	}
	if err = manager.ClearCache(); err != nil {
		t.Fatal(err)
	}
	f.server.Close()
	manager.Client = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("offline acquisition used network")
		return nil, nil
	})}
	if _, err = manager.Install(context.Background(), Source{SHA256: installed.ID}, Requirement{}, false, nil); err != nil {
		t.Fatal(err)
	}
	if err = manager.Verify(context.Background(), installed.ID); err != nil {
		t.Fatal(err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOriginalPublisherUnsafeArchiveAndHashFailAtomically(t *testing.T) {
	for _, scenario := range []string{"../escape", "/absolute", "fixture", "bad-hash", "bad-size", "no-loopback"} {
		t.Run(scenario, func(t *testing.T) {
			f := newFixture(t)
			unsafe := ""
			if scenario == "../escape" || scenario == "/absolute" || scenario == "fixture" {
				unsafe = scenario
			}
			upstreamFixture(t, f, unsafe)
			c := &f.cat.Components[0]
			if scenario == "bad-hash" {
				c.Upstream[0].SHA256 = strings.Repeat("a", 64)
			}
			if scenario == "bad-size" {
				c.Upstream[0].UnpackedBytes++
				c.UnpackedBytes++
			}
			c.ID = c.Kind + "-" + componentDigest(*c)[:16]
			f.publish(t, "")
			manager := &Manager{Root: filepath.Join(t.TempDir(), "store"), AllowLoopbackHTTP: scenario != "no-loopback"}
			if _, err := manager.Install(context.Background(), f.source(), Requirement{}, false, nil); err == nil {
				t.Fatal("unsafe assembly accepted")
			}
			state, err := manager.Inspect()
			if err != nil || len(state.Profiles) != 0 || len(state.Components) != 0 {
				t.Fatalf("failed assembly published state: %+v %v", state, err)
			}
		})
	}
}

func TestOriginalZipAssemblyAndSchemaValidation(t *testing.T) {
	f := newFixture(t)
	var buffer bytes.Buffer
	zw := zip.NewWriter(&buffer)
	out, _ := zw.Create("nested/dtc.exe")
	out.Write([]byte("DTC"))
	zw.Close()
	f.files["dtc.zip"] = buffer.Bytes()
	c := &f.cat.Components[0]
	c.Upstream = []UpstreamArchive{{Format: "zip", URL: f.server.URL + "/dtc.zip", SHA256: digest(buffer.Bytes()), DownloadBytes: int64(buffer.Len()), UnpackedBytes: 3, Prefix: "runtime/Tools/dtc"}}
	c.UnpackedBytes += 3
	c.ID = c.Kind + "-" + componentDigest(*c)[:16]
	f.cat.Schema = 2
	f.publish(t, "")
	manager := &Manager{Root: filepath.Join(t.TempDir(), "store"), AllowLoopbackHTTP: true}
	installed, err := manager.Install(context.Background(), f.source(), Requirement{}, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = manager.Verify(context.Background(), installed.ID); err != nil {
		t.Fatal(err)
	}
	for _, version := range []int{1, 3} {
		cat := f.cat
		cat.Schema = version
		data, _ := json.Marshal(cat)
		if _, err := parseCatalog(data, digest(data), Requirement{}); err == nil {
			t.Fatal("unsupported upstream catalog schema accepted")
		}
	}
}
