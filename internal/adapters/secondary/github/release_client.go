package github

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Sayoner-000/agy-gomemory/internal/domain/update"
)

// ReleaseClient implementa ports.ReleaseClientPort sobre GitHub Releases HTTPS (TLS 1.2+).
type ReleaseClient struct {
	httpClient *http.Client
	goos       string
	goarch     string
}

// NewReleaseClient crea un cliente HTTP seguro con timeout y TLS 1.2+.
func NewReleaseClient(client *http.Client) *ReleaseClient {
	if client == nil {
		client = &http.Client{
			Timeout: 60 * time.Second,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
			},
		}
	}
	return &ReleaseClient{
		httpClient: client,
		goos:       runtime.GOOS,
		goarch:     runtime.GOARCH,
	}
}

type githubRelease struct {
	TagName string `json:"tag_name"`
}

func (c *ReleaseClient) GOOS() string   { return c.goos }
func (c *ReleaseClient) GOARCH() string { return c.goarch }

func (c *ReleaseClient) ResolveLatestTag(ctx context.Context, apiBase, repo, userAgent string) (string, error) {
	url := fmt.Sprintf("%s/repos/%s/releases/latest", strings.TrimRight(apiBase, "/"), repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("consultar última release en %s: %w", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub API respondió HTTP %d al consultar %s", resp.StatusCode, url)
	}
	var rel githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, update.MaxChecksumBytes)).Decode(&rel); err != nil {
		return "", fmt.Errorf("leer respuesta de release: %w", err)
	}
	tag := strings.TrimSpace(rel.TagName)
	if tag == "" {
		return "", fmt.Errorf("la respuesta de GitHub Releases no incluye tag_name")
	}
	return tag, nil
}

func (c *ReleaseClient) FetchChecksums(ctx context.Context, url, userAgent string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("descargar SHA256SUMS.txt: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("HTTP %d al descargar SHA256SUMS.txt", resp.StatusCode)
	}
	return resp.Body, nil
}

func (c *ReleaseClient) DownloadToTemp(ctx context.Context, url, dstBinaryPath, userAgent string, maxBytes int64) (string, string, error) {
	dir := filepath.Dir(dstBinaryPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", fmt.Errorf("crear directorio destino: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("descargar %s: %w", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("HTTP %d al descargar %s", resp.StatusCode, url)
	}
	f, err := os.CreateTemp(dir, ".agy-gomemory-update-*.tmp")
	if err != nil {
		return "", "", err
	}
	tmpPath := f.Name()
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxBytes+1))
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(tmpPath)
		return "", "", copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return "", "", closeErr
	}
	if n > maxBytes {
		_ = os.Remove(tmpPath)
		return "", "", fmt.Errorf("el archivo descargado excede el tamaño máximo permitido (%d bytes)", maxBytes)
	}
	return tmpPath, hex.EncodeToString(h.Sum(nil)), nil
}

func (c *ReleaseClient) ReplaceBinaryAtomic(ctx context.Context, tmpPath, dstPath, goos string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if goos == "windows" {
		oldPath := dstPath + ".old"
		_ = os.Remove(oldPath)
		if _, err := os.Stat(dstPath); err == nil {
			if err := os.Rename(dstPath, oldPath); err != nil {
				return fmt.Errorf("mover binario anterior: %w", err)
			}
		}
		if err := os.Rename(tmpPath, dstPath); err != nil {
			_ = os.Rename(oldPath, dstPath)
			return fmt.Errorf("instalar nuevo binario: %w", err)
		}
		_ = os.Remove(oldPath)
		return nil
	}
	if err := os.Chmod(tmpPath, 0o755); err != nil {
		return err
	}
	return os.Rename(tmpPath, dstPath)
}

func (c *ReleaseClient) RemoveFile(path string) {
	if path != "" {
		_ = os.Remove(path)
	}
}
