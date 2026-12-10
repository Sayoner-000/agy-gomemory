package fs

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/flow"
)

// TurnRepo persiste los archivos JSON de estado de turnos en el directorio temporal.
type TurnRepo struct {
	paths ports.PathResolverPort
}

// NewTurnRepo construye un repositorio de turnos en disco.
func NewTurnRepo(paths ports.PathResolverPort) *TurnRepo {
	return &TurnRepo{paths: paths}
}

// Read lee un archivo de turno si existe.
func (r *TurnRepo) Read(ctx context.Context, file string) *flow.Turn {
	if ctx.Err() != nil {
		return nil
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var t flow.Turn
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil
	}
	return &t
}

// Write guarda el turno de forma atómica.
func (r *TurnRepo) Write(ctx context.Context, file string, turn *flow.Turn) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := json.Marshal(turn)
	if err != nil {
		return fmt.Errorf("serializar turno: %w", err)
	}
	return WriteFileAtomic(file, data, 0o644)
}

// LoadRecent carga el turno por conversationID o el más reciente del cwd.
func (r *TurnRepo) LoadRecent(ctx context.Context, conversationID, cwd string, nowMs int64) *flow.Turn {
	if sid := flow.SafeID(conversationID); sid != "" {
		return r.Read(ctx, r.paths.FlowFilePath(sid))
	}
	dir := r.paths.FlowDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var best *flow.Turn
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		t := r.Read(ctx, filepath.Join(dir, e.Name()))
		if t == nil {
			continue
		}
		if cwd != "" && t.Cwd != "" && t.Cwd != cwd {
			continue
		}
		if best == nil || t.UpdatedAt > best.UpdatedAt {
			best = t
		}
	}
	if best != nil && nowMs-best.UpdatedAt < flow.IdleVisible.Milliseconds() {
		return best
	}
	return nil
}

// Prune elimina archivos de turnos más antiguos que flow.PruneAfter.
func (r *TurnRepo) Prune(ctx context.Context, dir string, now time.Time) {
	if ctx.Err() != nil {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		p := filepath.Join(dir, e.Name())
		if info, err := e.Info(); err == nil {
			if now.Sub(info.ModTime()) > flow.PruneAfter {
				_ = os.Remove(p)
			}
		}
	}
}
