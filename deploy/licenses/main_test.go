package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The notices cover the Go standard library and every module of the binary.
func TestNoticesOfTheApp(t *testing.T) {
	var out strings.Builder
	if err := write(&out, "../../cmd/app"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Go standard library", "github.com/jackc/pgx/v5 ", "Copyright", "golang.org/x/text "} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q", want)
		}
	}
	// only what is linked: a module of the tests is not part of the app
	if strings.Contains(out.String(), "github.com/Federico-Baldan/your_spoti-plusplus ") {
		t.Error("the app lists itself")
	}
}

// A dependency without a licence file fails the build instead of being left out.
func TestModuleWithoutLicenceFails(t *testing.T) {
	dir := t.TempDir()
	if _, err := licenceFiles(dir); err == nil {
		t.Fatal("accepted")
	}
	if err := os.WriteFile(filepath.Join(dir, "LICENSE.md"), []byte("MIT"), 0o600); err != nil {
		t.Fatal(err)
	}
	if files, err := licenceFiles(dir); err != nil || len(files) != 1 {
		t.Fatalf("%v %v", files, err)
	}
}
