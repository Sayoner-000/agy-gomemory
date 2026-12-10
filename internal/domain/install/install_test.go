package install

import (
	"strings"
	"testing"

	"github.com/Sayoner-000/agy-gomemory/internal/domain/config"
)

func TestInstallDomainHelpers(t *testing.T) {
	opts := DefaultOptions(config.Default())
	if !opts.ApplySettings || !opts.ApplyHooks || !opts.ApplyMCPs || !opts.ApplyFonts {
		t.Fatalf("DefaultOptions inesperado: %+v", opts)
	}
	if q := QuoteArg(`/tmp/a "b" $c`); !strings.Contains(q, `\"b\"`) || !strings.Contains(q, `\$c`) {
		t.Fatalf("QuoteArg=%q", q)
	}
	if !SameJSON(map[string]any{"a": 1}, map[string]any{"a": 1}) || SameJSON(map[string]any{"a": 1}, map[string]any{"a": 2}) {
		t.Fatal("SameJSON inesperado")
	}
	grp := HookGroup("/usr/local/bin/agy-gomemory")
	if grp["enabled"] != true {
		t.Fatalf("HookGroup=%+v", grp)
	}
	blk := ShellWrapperBlock("/bin/agy-gomemory")
	rc := "# init\n\n" + blk + "\n"
	cleaned, changed := StripShellBlock(rc)
	if !changed || cleaned != "# init\n" {
		t.Fatalf("StripShellBlock=%q changed=%v", cleaned, changed)
	}
	if _, ch := StripShellBlock("# plain\n"); ch {
		t.Fatal("StripShellBlock no debía cambiar texto sin bloque")
	}
	script := ShimScript("/bin/agy-gomemory", "/bin/.agy-real")
	if !strings.Contains(script, ShimMarker) || !strings.Contains(script, ".agy-real") {
		t.Fatalf("ShimScript=%q", script)
	}
	// Respaldo sin wrapper: agy real con argv[0]=agy para que herdr lo reconozca.
	if !strings.Contains(script, `exec -a agy "/bin/.agy-real"`) {
		t.Fatalf("ShimScript sin exec -a agy: %q", script)
	}
}
