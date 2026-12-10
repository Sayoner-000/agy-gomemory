package fs

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/render"
)

const (
	extrasCacheVersion = 5
	extrasCacheTTL     = 3 * time.Second
)

type cachedExtras struct {
	V      int           `json:"v"`
	T      int64         `json:"t"`
	Extras render.Extras `json:"extras"`
}

// ExtrasCache almacena render.Extras con TTL corto y escritura atómica en disco.
type ExtrasCache struct {
	paths ports.PathResolverPort
}

// NewExtrasCache crea la caché de extras.
func NewExtrasCache(paths ports.PathResolverPort) *ExtrasCache {
	return &ExtrasCache{paths: paths}
}

func (c *ExtrasCache) cacheFile(cwd string) string {
	dir := filepath.Join(c.paths.TempDir(), "agy-gomemory")
	sum := sha1.Sum([]byte(cwd))
	key := hex.EncodeToString(sum[:])[:16]
	return filepath.Join(dir, key+".json")
}

// Get devuelve los extras cacheados si siguen vigentes.
func (c *ExtrasCache) Get(ctx context.Context, cwd string, nowMs int64) (render.Extras, bool) {
	if ctx.Err() != nil {
		return render.Extras{}, false
	}
	raw, err := os.ReadFile(c.cacheFile(cwd))
	if err != nil {
		return render.Extras{}, false
	}
	var cached cachedExtras
	if json.Unmarshal(raw, &cached) == nil && cached.V == extrasCacheVersion && nowMs-cached.T < extrasCacheTTL.Milliseconds() {
		return cached.Extras, true
	}
	return render.Extras{}, false
}

// Put guarda los extras de forma atómica para evitar lecturas truncadas entre invocaciones concurrentes.
func (c *ExtrasCache) Put(ctx context.Context, cwd string, nowMs int64, extras render.Extras) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	raw, err := json.Marshal(cachedExtras{V: extrasCacheVersion, T: nowMs, Extras: extras})
	if err != nil {
		return err
	}
	return WriteFileAtomic(c.cacheFile(cwd), raw, 0o644)
}

// Invalidate borra la caché de extras para cwd.
func (c *ExtrasCache) Invalidate(_ context.Context, cwd string) {
	if strings.TrimSpace(cwd) == "" {
		return
	}
	_ = os.Remove(c.cacheFile(cwd))
}
