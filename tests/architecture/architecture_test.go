package architecture_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

const modulePrefix = "github.com/Sayoner-000/agy-gomemory/"

func repoRoot(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return abs
}

func collectImports(t *testing.T, root, relDir string) map[string][]string {
	t.Helper()
	dir := filepath.Join(root, relDir)
	fset := token.NewFileSet()
	res := map[string][]string{}

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		for _, imp := range file.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			res[rel] = append(res[rel], p)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", relDir, err)
	}
	return res
}

func TestHexagonalLayerBoundaries(t *testing.T) {
	root := repoRoot(t)

	// 1. Domain: no puede importar application, adapters, infrastructure ni I/O de SO/red.
	domainForbidden := []string{
		modulePrefix + "internal/application",
		modulePrefix + "internal/adapters",
		modulePrefix + "internal/infrastructure",
		"os",
		"os/exec",
		"net/http",
		"syscall",
		"golang.org/x/sys",
		"golang.org/x/term",
	}
	for file, imps := range collectImports(t, root, "internal/domain") {
		for _, imp := range imps {
			for _, bad := range domainForbidden {
				if imp == bad || strings.HasPrefix(imp, bad+"/") {
					t.Errorf("violación hexagonal en domain (%s): importa %q", file, imp)
				}
			}
		}
	}

	// 2. Application: solo puede importar domain, application/ports y stdlib pura (sin adapters/infrastructure/os/exec/net/http/syscall).
	appForbidden := []string{
		modulePrefix + "internal/adapters",
		modulePrefix + "internal/infrastructure",
		"os",
		"os/exec",
		"net/http",
		"syscall",
		"golang.org/x/sys",
		"golang.org/x/term",
	}
	for file, imps := range collectImports(t, root, "internal/application") {
		for _, imp := range imps {
			for _, bad := range appForbidden {
				if imp == bad || strings.HasPrefix(imp, bad+"/") {
					t.Errorf("violación hexagonal en application (%s): importa %q", file, imp)
				}
			}
		}
	}

	// 3. Adapters: no pueden importar infrastructure.
	for file, imps := range collectImports(t, root, "internal/adapters") {
		for _, imp := range imps {
			if strings.HasPrefix(imp, modulePrefix+"internal/infrastructure") {
				t.Errorf("violación hexagonal en adapters (%s): importa %q", file, imp)
			}
		}
	}

	// 4. Entrypoint cmd/: solo debe importar infrastructure (composition root) y stdlib.
	for file, imps := range collectImports(t, root, "cmd") {
		for _, imp := range imps {
			if strings.HasPrefix(imp, modulePrefix+"internal/") && !strings.HasPrefix(imp, modulePrefix+"internal/infrastructure") {
				t.Errorf("violación composition root en %s: debe importar solo internal/infrastructure, no %q", file, imp)
			}
		}
	}
}
