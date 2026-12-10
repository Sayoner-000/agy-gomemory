package mcp

import (
	"sort"
	"strings"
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

// DiagnosticReport resume la salud de los MCPs gestionados y directorios en disco.
type DiagnosticReport struct {
	MCPConfigPath string
	MemPath       string
	CodegraphPath string
	Configured    map[string]bool
	Connected     map[string]int
	StaleDirs     []string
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

// ParseStdinServers interpreta la lista cruda de MCPs enviada por agy en stdin.
func ParseStdinServers(stdinRaw []any) []Server {
	if len(stdinRaw) == 0 {
		return nil
	}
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
	return out
}

// SortServers ordena primero los conectados y luego alfabéticamente por nombre.
func SortServers(servers []Server) {
	sort.Slice(servers, func(i, j int) bool {
		if servers[i].Status != servers[j].Status {
			return servers[i].Status == "connected"
		}
		return servers[i].Name < servers[j].Name
	})
}
