package sys

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/mcp"
)

// MCPAdapter implementa ports.MCPDiscoveryPort leyendo mcp_config.json y <AGY_HOME>/mcp/.
type MCPAdapter struct {
	paths ports.PathResolverPort
}

// NewMCPAdapter construye MCPAdapter.
func NewMCPAdapter(paths ports.PathResolverPort) *MCPAdapter {
	return &MCPAdapter{paths: paths}
}

func (a *MCPAdapter) Discover(ctx context.Context, cwd string, stdinRaw []any) []mcp.Server {
	if ctx.Err() != nil {
		return nil
	}
	if parsed := mcp.ParseStdinServers(stdinRaw); len(parsed) > 0 {
		return parsed
	}

	p := a.paths.Resolve()
	found := map[string]mcp.Server{}
	hasConfig := false

	cfgFiles := []string{p.MCPConfig}
	if cwd != "" {
		cfgFiles = append(cfgFiles,
			filepath.Join(cwd, ".gemini", "mcp_config.json"),
			filepath.Join(cwd, ".mcp.json"),
		)
	}

	for _, file := range cfgFiles {
		raw, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		var parsed struct {
			MCPServers map[string]struct {
				Disabled bool `json:"disabled"`
			} `json:"mcpServers"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil || parsed.MCPServers == nil {
			continue
		}
		hasConfig = true
		for name, def := range parsed.MCPServers {
			if strings.TrimSpace(name) == "" {
				continue
			}
			if def.Disabled {
				delete(found, name)
				continue
			}
			if _, ok := found[name]; !ok {
				found[name] = mcp.Server{Name: name, Status: "disconnected", Tools: 0}
			}
		}
	}

	mcpDir := filepath.Join(p.AgyHome, "mcp")
	if entries, err := os.ReadDir(mcpDir); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			if hasConfig {
				if _, ok := found[entry.Name()]; !ok {
					continue
				}
			}
			tools := 0
			if files, err := os.ReadDir(filepath.Join(mcpDir, entry.Name())); err == nil {
				for _, f := range files {
					if !f.IsDir() && strings.HasSuffix(f.Name(), ".json") {
						tools++
					}
				}
			}
			found[entry.Name()] = mcp.Server{Name: entry.Name(), Status: "connected", Tools: tools}
		}
	}

	out := make([]mcp.Server, 0, len(found))
	for _, s := range found {
		out = append(out, s)
	}
	mcp.SortServers(out)
	return out
}

func (a *MCPAdapter) Diagnose(ctx context.Context) mcp.DiagnosticReport {
	p := a.paths.Resolve()
	rep := mcp.DiagnosticReport{
		MCPConfigPath: p.MCPConfig,
		Configured:    map[string]bool{},
		Connected:     map[string]int{},
	}
	if ctx.Err() != nil {
		return rep
	}
	if bin, err := exec.LookPath("mem"); err == nil {
		rep.MemPath = bin
	}
	if bin, err := exec.LookPath("codegraph"); err == nil {
		rep.CodegraphPath = bin
	}

	if raw, err := os.ReadFile(p.MCPConfig); err == nil {
		var parsed struct {
			MCPServers map[string]struct {
				Disabled bool `json:"disabled"`
			} `json:"mcpServers"`
		}
		if json.Unmarshal(raw, &parsed) == nil && parsed.MCPServers != nil {
			for name, def := range parsed.MCPServers {
				if !def.Disabled {
					rep.Configured[name] = true
				}
			}
		}
	}

	mcpDir := filepath.Join(p.AgyHome, "mcp")
	if entries, err := os.ReadDir(mcpDir); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			if len(rep.Configured) > 0 && !rep.Configured[entry.Name()] {
				rep.StaleDirs = append(rep.StaleDirs, filepath.Join(mcpDir, entry.Name()))
				continue
			}
			tools := 0
			if files, err := os.ReadDir(filepath.Join(mcpDir, entry.Name())); err == nil {
				for _, f := range files {
					if !f.IsDir() && strings.HasSuffix(f.Name(), ".json") {
						tools++
					}
				}
			}
			rep.Connected[entry.Name()] = tools
		}
	}
	sort.Strings(rep.StaleDirs)
	return rep
}

func (a *MCPAdapter) RemoveDir(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.RemoveAll(path)
}
