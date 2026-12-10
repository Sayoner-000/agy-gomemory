package sys

import (
	"context"
	"encoding/json"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/Sayoner-000/agy-gomemory/internal/domain/flow"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/render"
)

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

// GitExecAdapter implementa ports.VCSPort invocando git con timeouts cortos.
type GitExecAdapter struct{}

// NewGitExecAdapter construye GitExecAdapter.
func NewGitExecAdapter() *GitExecAdapter {
	return &GitExecAdapter{}
}

func (GitExecAdapter) BranchAndDirty(ctx context.Context, cwd, gitBin string) (string, bool) {
	if strings.TrimSpace(gitBin) == "" {
		gitBin = "git"
	}
	branch := strings.TrimSpace(runCmd(ctx, gitBin, []string{"rev-parse", "--abbrev-ref", "HEAD"}, cwd, 500*time.Millisecond))
	if branch == "" || branch == "HEAD" {
		return "", false
	}
	st := strings.TrimSpace(runCmd(ctx, gitBin, []string{"status", "--porcelain", "--untracked-files=no"}, cwd, 500*time.Millisecond))
	return branch, len(st) > 0
}

// HCDExecAdapter implementa ports.HCDQueryPort consultando `mem hcd show --json`.
type HCDExecAdapter struct{}

// NewHCDExecAdapter construye HCDExecAdapter.
func NewHCDExecAdapter() *HCDExecAdapter {
	return &HCDExecAdapter{}
}

func (HCDExecAdapter) QueryClarify(ctx context.Context, cwd, memBin string) flow.HCDClarifyState {
	if strings.TrimSpace(memBin) == "" {
		memBin = "mem"
	}
	out := runCmd(ctx, memBin, []string{"hcd", "show", "--json", "--client", "antigravity"}, cwd, 800*time.Millisecond)
	if strings.TrimSpace(out) == "" {
		return flow.HCDClarifyState{}
	}
	var st flow.HCDClarifyState
	if json.Unmarshal([]byte(out), &st) != nil {
		return flow.HCDClarifyState{}
	}
	return st
}

func (HCDExecAdapter) QueryStatus(ctx context.Context, cwd, memBin string) *render.HCDInfo {
	if strings.TrimSpace(memBin) == "" {
		memBin = "mem"
	}
	out := runCmd(ctx, memBin, []string{"hcd", "show", "--json"}, cwd, 1500*time.Millisecond)
	if strings.TrimSpace(out) == "" {
		return nil
	}
	var parsed struct {
		OK     bool   `json:"ok"`
		UnitID string `json:"unit_id"`
		Kind   string `json:"kind"`
		Stage  string `json:"stage"`
		Tasks  []struct {
			Status string `json:"status"`
		} `json:"tasks"`
	}
	if json.Unmarshal([]byte(out), &parsed) != nil || !parsed.OK || parsed.UnitID == "" {
		return nil
	}
	done := 0
	for _, t := range parsed.Tasks {
		if t.Status == "verified" || (parsed.Stage == "implement" && t.Status == "stale") {
			done++
		}
	}
	return &render.HCDInfo{
		ID:    parsed.UnitID,
		Kind:  parsed.Kind,
		Stage: parsed.Stage,
		Done:  done,
		Total: len(parsed.Tasks),
	}
}

// OSCommandRunner implementa ports.CommandRunnerPort vía os/exec.
type OSCommandRunner struct{}

// NewOSCommandRunner construye OSCommandRunner.
func NewOSCommandRunner() *OSCommandRunner {
	return &OSCommandRunner{}
}

func (OSCommandRunner) RunCommand(ctx context.Context, bin string, args []string, stdout, stderr io.Writer) error {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd.Run()
}
