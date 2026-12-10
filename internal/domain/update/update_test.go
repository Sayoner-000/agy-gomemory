package update

import (
	"strings"
	"testing"
)

func TestValidateRepoVersionsAssetsAndChecksum(t *testing.T) {
	if err := ValidateRepo("Sayoner-000/agy-gomemory"); err != nil {
		t.Fatalf("repo válido rechazado: %v", err)
	}
	for _, bad := range []string{"", "onlyone", "a/b/c", "../etc/passwd", "owner/repo?foo=bar", "owner/repo#frag", "a..b/c"} {
		if err := ValidateRepo(bad); err == nil {
			t.Errorf("repo inválido %q debía fallar ValidateRepo (B6)", bad)
		}
	}

	if CompareVersions("v2.1.0", "2.2.0") != -1 || CompareVersions("2.2.0", "2.2.0") != 0 || CompareVersions("2.3.0", "2.2.9") != 1 {
		t.Fatal("CompareVersions inesperado")
	}
	if a, err := AssetName("darwin", "arm64"); err != nil || a != "agy-gomemory-darwin-arm64" {
		t.Fatalf("AssetName darwin/arm64=%q err=%v", a, err)
	}
	if a, err := AssetName("windows", "amd64"); err != nil || a != "agy-gomemory-windows-amd64.exe" {
		t.Fatalf("AssetName windows/amd64=%q err=%v", a, err)
	}
	if _, err := AssetName("windows", "arm64"); err == nil {
		t.Fatal("windows/arm64 debía fallar")
	}
	if _, err := AssetName("plan9", "amd64"); err == nil {
		t.Fatal("plan9 debía fallar")
	}
	if _, err := AssetName("linux", "386"); err == nil {
		t.Fatal("linux/386 debía fallar")
	}

	sum := strings.Repeat("a", 64)
	got, err := ParseChecksumForAsset(strings.NewReader(sum+"  *agy-gomemory-linux-amd64\n"), "agy-gomemory-linux-amd64")
	if err != nil || got != sum {
		t.Fatalf("ParseChecksumForAsset=%q err=%v", got, err)
	}
	if _, err := ParseChecksumForAsset(strings.NewReader("short  agy-gomemory-linux-amd64\n"), "agy-gomemory-linux-amd64"); err == nil {
		t.Fatal("checksum corto debía fallar")
	}
	if _, err := ParseChecksumForAsset(strings.NewReader(""), "agy-gomemory-linux-amd64"); err == nil {
		t.Fatal("checksum ausente debía fallar")
	}
}
