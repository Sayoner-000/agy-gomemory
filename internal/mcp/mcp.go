package mcp

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/config"
)

// Server representa un servidor MCP descubierto o configurado.
type Server struct {
	Name   string `json:"name"`
	Status string `json:"status"` // "connected" | "disconnected"
	Tools  int    `json:"tools"`
}

// ServerDef es la definición estándar en mcp_config.json.
type ServerDef struct {
	Command   string   `json:"command,omitempty"`
	Args      []string `json:"args,omitempty"`
	ServerURL string   `json:"serverUrl,omitempty"`
	Disabled  bool     `json:"disabled,omitempty"`
}

// ManagedServers devuelve los servidores gestionados por agy-gomemory.
func ManagedServers() map[string]ServerDef {
	return map[string]ServerDef{
		"gomemory": {
			Command: "mem",
			Args:    []string{"mcp"},
		},
		"codegraph": {
			Command: "codegraph",
			Args:    []string{"serve", "--mcp"},
		},
	}
}

// Discover detecta servidores MCP conectados y configurados para agy.
// Si existe mcp_config.json, ignora directorios huérfanos en <AGY_HOME>/mcp/.
func Discover(_ context.Context, cwd string, stdinRaw []any, getenv func(string) string) []Server {
	if len(stdinRaw) > 0 {
		var out []Server
		for _, item := range stdinRaw {
			switch v := item.(type) {
			case string:
				if strings.TrimSpace(v) != "" {
					out = append(out, Server{Name: v, Status: "connected"})
				}
			case map[string]any:
				name, _ := v["name"].(string)
				if strings.TrimSpace(name) == "" {
					continue
				}
				status := "connected"
				if b, ok := v["connected"].(bool); ok && !b {
					status = "disconnected"
				}
				if s, ok := v["status"].(string); ok && (s == "disconnected" || s == "error") {
					status = "disconnected"
				}
				tools := 0
				switch t := v["tools"].(type) {
				case float64:
					tools = int(t)
				case []any:
					tools = len(t)
				}
				out = append(out, Server{Name: name, Status: status, Tools: tools})
			}
		}
		if len(out) > 0 {
			return out
		}
	}

	p := config.ResolvePaths(getenv)
	found := map[string]Server{}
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
				found[name] = Server{Name: name, Status: "disconnected", Tools: 0}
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
			found[entry.Name()] = Server{Name: entry.Name(), Status: "connected", Tools: tools}
		}
	}

	out := make([]Server, 0, len(found))
	for _, s := range found {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Status != out[j].Status {
			return out[i].Status == "connected"
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// DiagnosticReport resume la salud de los MCPs gestionados y directorios en disco.
type DiagnosticReport struct {
	MCPConfigPath string
	MemPath       string
	CodegraphPath string
	Configured    map[string]bool
	Connected     map[string]int
	StaleDirs     []string
}

// Diagnose inspecciona binarios en PATH, mcp_config.json y directorios huérfanos.
func Diagnose(_ context.Context, getenv func(string) string) DiagnosticReport {
	p := config.ResolvePaths(getenv)
	rep := DiagnosticReport{
		MCPConfigPath: p.MCPConfig,
		Configured:    map[string]bool{},
		Connected:     map[string]int{},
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
