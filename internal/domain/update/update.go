package update

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

const (
	DefaultRepo        = "Sayoner-000/agy-gomemory"
	DefaultAPIBase     = "https://api.github.com"
	DefaultDownloadURL = "https://github.com"
	MaxChecksumBytes   = 64 * 1024
	MaxBinaryBytes     = 128 * 1024 * 1024
)

var validRepoRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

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
	GOOS            string
	GOARCH          string
}

// Result resume el resultado de la actualización.
type Result struct {
	PreviousVersion string
	TargetVersion   string
	Asset           string
	BinaryPath      string
	Available       bool
	Updated         bool
}

// ValidateRepo verifica que repo tenga formato estricto "owner/name" sin path traversal ni query.
func ValidateRepo(repo string) error {
	r := strings.TrimSpace(repo)
	if !validRepoRe.MatchString(r) || strings.Contains(r, "..") {
		return fmt.Errorf("repositorio inválido %q (usa formato owner/repo)", repo)
	}
	return nil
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

// ParseChecksumForAsset extrae el SHA-256 esperado para asset desde SHA256SUMS.txt.
func ParseChecksumForAsset(r io.Reader, asset string) (string, error) {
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
