package render

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Sayoner-000/agy-gomemory/internal/config"
	"github.com/Sayoner-000/agy-gomemory/internal/mcp"
)

const (
	cacheVersion = 5
	cacheTTL     = 3 * time.Second
)

func extrasCacheFile(cwd string) string {
	dir := filepath.Join(os.TempDir(), "agy-gomemory")
	sum := sha1.Sum([]byte(cwd))
	key := hex.EncodeToString(sum[:])[:16]
	return filepath.Join(dir, key+".json")
}

// InvalidateExtrasCache borra la caché de extras para cwd (p. ej. tras `mem hcd verify`).
func InvalidateExtrasCache(cwd string) {
	if strings.TrimSpace(cwd) == "" {
		return
	}
	_ = os.Remove(extrasCacheFile(cwd))
}

type cachedExtras struct {
	V      int    `json:"v"`
	T      int64  `json:"t"`
	Extras Extras `json:"extras"`
}

func runCmd(ctx context.Context, bin string, args []string, cwd string, timeout time.Duration) string {
	c, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(c, bin, args...)
	if cwd != "" {
		cmd.Dir = cwd
	}
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return ""
	}
	return string(out)
}

// ComputeExtras consulta rama git, estado HCD (vía mem) y servidores MCP.
func ComputeExtras(ctx context.Context, cwd string, data InputData, cfg config.Config, getenv func(string) string) Extras {
	gitBin := cfg.GitPath
	if gitBin == "" {
		gitBin = "git"
	}

	var branch string
	if data.VCS != nil {
		if data.VCS.Branch != "" {
			branch = data.VCS.Branch
		} else {
			branch = data.VCS.CurrentBranch
		}
	}
	if branch == "" && cwd != "" {
		branch = strings.TrimSpace(runCmd(ctx, gitBin, []string{"rev-parse", "--abbrev-ref", "HEAD"}, cwd, 500*time.Millisecond))
	}
	if branch == "HEAD" {
		branch = ""
	}

	dirty := false
	if data.VCS != nil && data.VCS.Dirty != nil {
		dirty = *data.VCS.Dirty
	} else if branch != "" && cwd != "" {
		st := strings.TrimSpace(runCmd(ctx, gitBin, []string{"status", "--porcelain", "--untracked-files=no"}, cwd, 500*time.Millisecond))
		dirty = len(st) > 0
	}

	var hcd *HCDInfo
	if cfg.ShowHCD && cwd != "" {
		memBin := cfg.MemPath
		if memBin == "" {
			memBin = "mem"
		}
		out := runCmd(ctx, memBin, []string{"hcd", "show", "--json"}, cwd, 1500*time.Millisecond)
		if strings.TrimSpace(out) != "" {
			var parsed struct {
				OK     bool   `json:"ok"`
				UnitID string `json:"unit_id"`
				Kind   string `json:"kind"`
				Stage  string `json:"stage"`
				Tasks  []struct {
					Status string `json:"status"`
				} `json:"tasks"`
			}
			if json.Unmarshal([]byte(out), &parsed) == nil && parsed.OK && parsed.UnitID != "" {
				done := 0
				for _, t := range parsed.Tasks {
					if t.Status == "verified" || (parsed.Stage == "implement" && t.Status == "stale") {
						done++
					}
				}
				hcd = &HCDInfo{
					ID:    parsed.UnitID,
					Kind:  parsed.Kind,
					Stage: parsed.Stage,
					Done:  done,
					Total: len(parsed.Tasks),
				}
			}
		}
	}

	var mcps []mcp.Server
	if cfg.MCP {
		mcps = mcp.Discover(ctx, cwd, data.RawMCPs(), getenv)
	}

	return Extras{
		Branch: branch,
		Dirty:  dirty,
		HCD:    hcd,
		MCPs:   mcps,
	}
}

// GetExtras devuelve Extras usando una caché corta (3s) en el directorio temporal.
func GetExtras(ctx context.Context, cwd string, data InputData, cfg config.Config, getenv func(string) string) Extras {
	file := extrasCacheFile(cwd)
	dir := filepath.Dir(file)

	nowMs := time.Now().UnixMilli()
	if raw, err := os.ReadFile(file); err == nil {
		var cached cachedExtras
		if json.Unmarshal(raw, &cached) == nil && cached.V == cacheVersion && nowMs-cached.T < cacheTTL.Milliseconds() {
			return cached.Extras
		}
	}

	extras := ComputeExtras(ctx, cwd, data, cfg, getenv)
	if err := os.MkdirAll(dir, 0o755); err == nil {
		if raw, err := json.Marshal(cachedExtras{V: cacheVersion, T: nowMs, Extras: extras}); err == nil {
			_ = os.WriteFile(file, raw, 0o644)
		}
	}
	return extras
}
