package nativeenv

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Progress struct {
	Stage     string `json:"stage"`
	Component string `json:"component,omitempty"`
	Bytes     int64  `json:"bytes"`
	Total     int64  `json:"total"`
}

func (m *Manager) allowedURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Host == "" || u.Fragment != "" {
		return nil, fmt.Errorf("invalid native package URL")
	}
	if u.Scheme == "https" {
		return u, nil
	}
	ip := net.ParseIP(u.Hostname())
	if m.AllowLoopbackHTTP && u.Scheme == "http" && ip != nil && ip.IsLoopback() {
		return u, nil
	}
	return nil, fmt.Errorf("native packages require HTTPS (loopback HTTP is a developer-only option)")
}

func (m *Manager) request(ctx context.Context, raw, byteRange string) (*http.Response, error) {
	if _, err := m.allowedURL(raw); err != nil {
		return nil, err
	}
	client := http.Client{}
	if m.Client != nil {
		client = *m.Client
	}
	previous := client.CheckRedirect
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return fmt.Errorf("too many native package redirects")
		}
		if _, err := m.allowedURL(req.URL.String()); err != nil {
			return err
		}
		if previous != nil {
			return previous(req, via)
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	if byteRange != "" {
		req.Header.Set("Range", byteRange)
	}
	response, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if encoding := response.Header.Get("Content-Encoding"); encoding != "" && encoding != "identity" {
		response.Body.Close()
		return nil, fmt.Errorf("unexpected package content encoding")
	}
	return response, nil
}

func (m *Manager) fetch(ctx context.Context, raw, expected string, limit int64) ([]byte, error) {
	response, err := m.request(ctx, raw, "")
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("package metadata request returned HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit || digest(data) != expected {
		return nil, fmt.Errorf("metadata size/SHA-256 verification failed")
	}
	return data, nil
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

func hashFile(ctx context.Context, file *os.File) (string, error) {
	hash := sha256.New()
	if _, err := io.Copy(hash, contextReader{ctx, file}); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

type progressWriter struct {
	write func(Progress)
	state Progress
	last  time.Time
}

func (w *progressWriter) Write(p []byte) (int, error) {
	w.advance(int64(len(p)), false)
	return len(p), nil
}

func (w *progressWriter) advance(bytes int64, force bool) {
	w.state.Bytes += bytes
	if w.write != nil && (force || w.last.IsZero() || time.Since(w.last) >= 100*time.Millisecond) {
		if w.state.Bytes > 0 {
			w.last = time.Now()
		}
		w.write(w.state)
	}
}

func (m *Manager) download(ctx context.Context, raw string, c Component, filename string, progress func(Progress)) error {
	file, err := os.OpenFile(filename, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	offset := info.Size()
	if offset > c.DownloadBytes {
		if err := file.Truncate(0); err != nil {
			return err
		}
		offset = 0
	}
	if offset < c.DownloadBytes {
		rangeHeader := ""
		if offset > 0 {
			rangeHeader = "bytes=" + strconv.FormatInt(offset, 10) + "-"
		}
		response, err := m.request(ctx, raw, rangeHeader)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		switch response.StatusCode {
		case http.StatusOK:
			offset = 0 // Server does not support Range: restart, never append a full body.
			if err = file.Truncate(0); err != nil {
				return err
			}
		case http.StatusPartialContent:
			want := fmt.Sprintf("bytes %d-%d/%d", offset, c.DownloadBytes-1, c.DownloadBytes)
			if offset == 0 || response.Header.Get("Content-Range") != want {
				return fmt.Errorf("invalid resumed package range")
			}
		default:
			return fmt.Errorf("component download returned HTTP %d", response.StatusCode)
		}
		if _, err := file.Seek(offset, io.SeekStart); err != nil {
			return err
		}
		remaining := c.DownloadBytes - offset
		counter := &progressWriter{write: progress, state: Progress{Stage: "download", Component: c.Kind, Bytes: offset, Total: c.DownloadBytes}}
		counter.advance(0, true)
		copied, err := io.Copy(io.MultiWriter(file, counter), io.LimitReader(response.Body, remaining+1))
		counter.advance(0, true)
		if err != nil {
			return err // Keep a resumable partial file on cancellation/disconnection.
		}
		if copied != remaining {
			return fmt.Errorf("incomplete or oversized %s download", c.Kind)
		}
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	counter := &progressWriter{write: progress, state: Progress{Stage: "verify", Component: c.Kind, Total: c.DownloadBytes}}
	counter.advance(0, true)
	hash := sha256.New()
	_, err = io.Copy(io.MultiWriter(hash, counter), contextReader{ctx, file})
	counter.advance(0, true)
	actual := hex.EncodeToString(hash.Sum(nil))
	if err != nil {
		return err
	}
	if actual != c.SHA256 {
		// An invalid complete file must not cause an endless failed resume.
		_ = file.Truncate(0)
		return fmt.Errorf("%s archive SHA-256 verification failed", c.Kind)
	}
	return file.Sync()
}

func resolveURL(base, relative string) (string, error) {
	if !safePath(relative) {
		return "", fmt.Errorf("invalid package relative path")
	}
	u, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	// Metadata paths are data: no URL schemes, query strings or fragments.
	if strings.ContainsAny(relative, "?#") {
		return "", fmt.Errorf("invalid package relative URL")
	}
	return u.ResolveReference(&url.URL{Path: relative}).String(), nil
}
