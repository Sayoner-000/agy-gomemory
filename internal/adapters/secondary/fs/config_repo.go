package fs

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/domain/config"
)

// ConfigRepo persiste config.json en disco con escritura atómica.
type ConfigRepo struct{}

// NewConfigRepo crea un repositorio de configuración en disco.
func NewConfigRepo() *ConfigRepo {
	return &ConfigRepo{}
}

// Load lee config.json y aplica defaults para campos ausentes.
func (r *ConfigRepo) Load(ctx context.Context, path string) (config.Config, error) {
	if err := ctx.Err(); err != nil {
		return config.Default(), err
	}
	cfg := config.Default()
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("leer config %s: %w", path, err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return cfg, nil
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return config.Default(), fmt.Errorf("parsear config %s: %w", path, err)
	}
	cfg.Normalize()
	return cfg, nil
}

// Save guarda config.json de forma atómica.
func (r *ConfigRepo) Save(ctx context.Context, path string, cfg config.Config) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cfg.Normalize()
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("serializar config: %w", err)
	}
	data = append(data, '\n')
	return WriteFileAtomic(path, data, 0o644)
}
