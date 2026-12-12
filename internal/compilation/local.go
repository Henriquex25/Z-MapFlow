package compilation

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
)

// Prepared folders use the same pinned catalogs, digest validation and resumable
// download path as HTTPS. No server is started and no arbitrary URL is accepted.
func LocalClient(directory, catalogURL string) *http.Client {
	u, _ := url.Parse(catalogURL)
	base := path.Dir(u.Path) + "/"
	return &http.Client{Transport: localTransport{directory: directory, host: u.Host, base: base}}
}

type localTransport struct{ directory, host, base string }
type fileBody struct {
	io.Reader
	file *os.File
	root *os.Root
}

func (b *fileBody) Close() error { err := b.file.Close(); _ = b.root.Close(); return err }
func (t localTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != "GET" || req.URL.Scheme != "https" || req.URL.Host != t.host || !strings.HasPrefix(req.URL.Path, t.base) || req.URL.RawQuery != "" {
		return nil, fmt.Errorf("Invalid local package request")
	}
	name := strings.TrimPrefix(req.URL.Path, t.base)
	if name == "" || strings.ContainsAny(name, "/\\") || name == ".." {
		return nil, fmt.Errorf("Invalid local package path")
	}
	root, err := os.OpenRoot(t.directory)
	if err != nil {
		return nil, err
	}
	f, err := root.Open(name)
	if err != nil {
		root.Close()
		return nil, err
	}
	failed := func(err error) (*http.Response, error) { f.Close(); root.Close(); return nil, err }
	info, err := f.Stat()
	if err != nil {
		return failed(err)
	}
	if !info.Mode().IsRegular() {
		return failed(fmt.Errorf("Local package is not a regular file"))
	}
	start := int64(0)
	code := 200
	headers := http.Header{}
	if value := req.Header.Get("Range"); value != "" {
		if !strings.HasPrefix(value, "bytes=") || !strings.HasSuffix(value, "-") {
			return failed(fmt.Errorf("Invalid local byte range"))
		}
		start, err = strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(value, "bytes="), "-"), 10, 64)
		if err != nil || start < 0 || start >= info.Size() {
			return failed(fmt.Errorf("Invalid local byte range"))
		}
		code = 206
		headers.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, info.Size()-1, info.Size()))
	}
	return &http.Response{StatusCode: code, Header: headers, ContentLength: info.Size() - start, Body: &fileBody{Reader: io.NewSectionReader(f, start, info.Size()-start), file: f, root: root}, Request: req}, nil
}
