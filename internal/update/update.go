package update

import (
	"bufio"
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
	"strconv"
	"strings"
	"time"
)

const (
	DefaultRepo        = "Sayoner-000/agy-gomemory"
	defaultAPIBase     = "https://api.github.com"
	defaultDownloadURL = "https://github.com"
	maxChecksumBytes   = 64 * 1024
	maxBinaryBytes     = 128 * 1024 * 1024
)

// Options configura la actualización de agy-gomemory desde GitHub Releases.
type Options struct {
	Repo            string
	TargetVersion   string // "latest" (defecto) o tag específico (p. ej. "v2.2.0")
	CurrentVersion  string
	BinaryPath      string
	CheckOnly       bool
	Force           bool
	APIBaseURL      string
	DownloadBaseURL string
	HTTPClient      *http.Client
	GOOS            string
	GOARCH          string
}

// Result resume el resultado de Run.
type Result struct {
	PreviousVersion string
	TargetVersion   string
	Asset           string
	BinaryPath      string
	Available       bool
	Updated         bool
}

type githubRelease struct {
	TagName string `json:"tag_name"`
}

func defaultHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 60 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		},
	}
}

// NormalizeVersion elimina el prefijo "v" y espacios.
func NormalizeVersion(v string) string {
	return strings.TrimPrefix(strings.TrimSpace(v), "v")
}

// CompareVersions compara versiones semver simples (major.minor.patch).
// Devuelve -1 si a < b, 0 si a == b, 1 si a > b.
func CompareVersions(a, b string) int {
	pa := parseSemver(a)
	pb := parseSemver(b)
	for i := 0; i < 3; i++ {
		if pa[i] < pb[i] {
			return -1
		}
		if pa[i] > pb[i] {
			return 1
		}
	}
	return 0
}

func parseSemver(v string) [3]int {
	s := NormalizeVersion(v)
	if idx := strings.IndexAny(s, "-+"); idx >= 0 {
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	var out [3]int
	for i := 0; i < len(parts) && i < 3; i++ {
		n, _ := strconv.Atoi(parts[i])
		out[i] = n
	}
	return out
}

// AssetName devuelve el nombre exacto del binario publicado en GitHub Releases.
func AssetName(goos, goarch string) (string, error) {
	switch goos {
	case "linux", "darwin", "windows":
	default:
		return "", fmt.Errorf("sistema operativo no soportado: %s", goos)
	}
	switch goarch {
	case "amd64", "arm64":
	default:
		return "", fmt.Errorf("arquitectura no soportada: %s", goarch)
	}
	if goos == "windows" && goarch != "amd64" {
		return "", fmt.Errorf("arquitectura no publicada para windows: %s", goarch)
	}
	ext := ""
	if goos == "windows" {
		ext = ".exe"
	}
	return fmt.Sprintf("agy-gomemory-%s-%s%s", goos, goarch, ext), nil
}

func resolveLatestTag(ctx context.Context, client *http.Client, apiBase, repo, currentVer string) (string, error) {
	url := fmt.Sprintf("%s/repos/%s/releases/latest", strings.TrimRight(apiBase, "/"), repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "agy-gomemory/"+NormalizeVersion(currentVer))
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("consultar última release en %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub API respondió HTTP %d al consultar %s", resp.StatusCode, url)
	}
	var rel githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxChecksumBytes)).Decode(&rel); err != nil {
		return "", fmt.Errorf("leer respuesta de release: %w", err)
	}
	tag := strings.TrimSpace(rel.TagName)
	if tag == "" {
		return "", fmt.Errorf("la respuesta de GitHub Releases no incluye tag_name")
	}
	return tag, nil
}

func parseChecksumForAsset(r io.Reader, asset string) (string, error) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		if name == asset {
			sum := strings.ToLower(strings.TrimSpace(fields[0]))
			if len(sum) != 64 {
				return "", fmt.Errorf("checksum inválido para %s en SHA256SUMS.txt", asset)
			}
			return sum, nil
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("no se encontró checksum para %s en SHA256SUMS.txt", asset)
}

func downloadToFile(ctx context.Context, client *http.Client, url, dstPath, userAgent string, maxBytes int64) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("descargar %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d al descargar %s", resp.StatusCode, url)
	}
	f, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxBytes+1))
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(dstPath)
		return "", copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dstPath)
		return "", closeErr
	}
	if n > maxBytes {
		_ = os.Remove(dstPath)
		return "", fmt.Errorf("el archivo descargado excede el tamaño máximo permitido (%d bytes)", maxBytes)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func replaceBinaryAtomic(tmpPath, dstPath, goos string) error {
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

// Run consulta GitHub Releases, verifica integridad SHA-256 y reemplaza el binario atómicamente.
func Run(ctx context.Context, opts Options, out io.Writer) (Result, error) {
	if out == nil {
		out = io.Discard
	}
	repo := strings.TrimSpace(opts.Repo)
	if repo == "" {
		repo = DefaultRepo
	}
	apiBase := strings.TrimSpace(opts.APIBaseURL)
	if apiBase == "" {
		apiBase = defaultAPIBase
	}
	dlBase := strings.TrimSpace(opts.DownloadBaseURL)
	if dlBase == "" {
		dlBase = defaultDownloadURL
	}
	client := opts.HTTPClient
	if client == nil {
		client = defaultHTTPClient()
	}
	goos := opts.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	goarch := opts.GOARCH
	if goarch == "" {
		goarch = runtime.GOARCH
	}

	asset, err := AssetName(goos, goarch)
	if err != nil {
		return Result{}, err
	}

	targetTag := strings.TrimSpace(opts.TargetVersion)
	if targetTag == "" || strings.EqualFold(targetTag, "latest") {
		targetTag, err = resolveLatestTag(ctx, client, apiBase, repo, opts.CurrentVersion)
		if err != nil {
			return Result{}, err
		}
	} else if !strings.HasPrefix(targetTag, "v") {
		targetTag = "v" + targetTag
	}

	currNorm := NormalizeVersion(opts.CurrentVersion)
	targetNorm := NormalizeVersion(targetTag)
	res := Result{
		PreviousVersion: currNorm,
		TargetVersion:   targetNorm,
		Asset:           asset,
		BinaryPath:      opts.BinaryPath,
		Available:       CompareVersions(currNorm, targetNorm) < 0 || (opts.TargetVersion != "" && !strings.EqualFold(opts.TargetVersion, "latest") && currNorm != targetNorm),
	}

	if !opts.Force && !res.Available {
		fmt.Fprintf(out, "✓ agy-gomemory ya está en la última versión (v%s).\n", currNorm)
		return res, nil
	}
	if opts.CheckOnly {
		fmt.Fprintf(out, "↑ Actualización disponible: v%s → v%s (%s)\n", currNorm, targetNorm, asset)
		fmt.Fprintln(out, "  Ejecuta `agy-gomemory update` para instalarla.")
		return res, nil
	}
	if strings.TrimSpace(opts.BinaryPath) == "" {
		return res, fmt.Errorf("ruta de binario destino vacía")
	}

	releaseBase := fmt.Sprintf("%s/%s/releases/download/%s", strings.TrimRight(dlBase, "/"), repo, targetTag)
	ua := "agy-gomemory/" + currNorm

	fmt.Fprintf(out, "Descargando agy-gomemory v%s (%s)...\n", targetNorm, asset)

	// 1. Descargar SHA256SUMS.txt
	sumsReq, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseBase+"/SHA256SUMS.txt", nil)
	if err != nil {
		return res, err
	}
	sumsReq.Header.Set("User-Agent", ua)
	sumsResp, err := client.Do(sumsReq)
	if err != nil {
		return res, fmt.Errorf("descargar SHA256SUMS.txt: %w", err)
	}
	defer sumsResp.Body.Close()
	if sumsResp.StatusCode != http.StatusOK {
		return res, fmt.Errorf("HTTP %d al descargar SHA256SUMS.txt", sumsResp.StatusCode)
	}
	expectedSum, err := parseChecksumForAsset(io.LimitReader(sumsResp.Body, maxChecksumBytes), asset)
	if err != nil {
		return res, err
	}

	// 2. Descargar binario en temporal junto al destino (mismo filesystem para rename atómico).
	if err := os.MkdirAll(filepath.Dir(opts.BinaryPath), 0o755); err != nil {
		return res, fmt.Errorf("crear directorio destino: %w", err)
	}
	tmpPath := fmt.Sprintf("%s.update-%d.tmp", opts.BinaryPath, os.Getpid())
	actualSum, err := downloadToFile(ctx, client, releaseBase+"/"+asset, tmpPath, ua, maxBinaryBytes)
	if err != nil {
		return res, err
	}

	// 3. Verificar SHA-256 estricto.
	if actualSum != expectedSum {
		_ = os.Remove(tmpPath)
		return res, fmt.Errorf("checksum SHA-256 inválido para %s (esperado %s, recibido %s)", asset, expectedSum, actualSum)
	}

	// 4. Reemplazo atómico.
	if err := replaceBinaryAtomic(tmpPath, opts.BinaryPath, goos); err != nil {
		_ = os.Remove(tmpPath)
		return res, err
	}

	res.Updated = true
	fmt.Fprintf(out, "✓ Binario actualizado: v%s → v%s (SHA-256 verificado)\n", currNorm, targetNorm)
	return res, nil
}
