package infrastructure

import "testing"

func TestNeedsAgentArgv0(t *testing.T) {
	noEnv := func(string) string { return "" }
	guard := func(k string) string {
		if k == argv0GuardEnv {
			return "1"
		}
		return ""
	}
	cases := []struct {
		name   string
		args   []string
		getenv func(string) string
		want   bool
	}{
		{"run desde el shim", []string{"/x/agy-gomemory", "run", "--bin", "/x/.agy-real"}, noEnv, true},
		{"ya es agy", []string{"agy", "run"}, noEnv, false},
		{"ruta terminada en agy", []string{"/usr/local/bin/agy", "run"}, noEnv, false},
		{"guarda activa", []string{"/x/agy-gomemory", "run"}, guard, false},
		{"otro subcomando", []string{"/x/agy-gomemory", "statusline"}, noEnv, false},
		{"sin argumentos", []string{"/x/agy-gomemory"}, noEnv, false},
	}
	for _, c := range cases {
		if got := needsAgentArgv0(c.args, c.getenv); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
