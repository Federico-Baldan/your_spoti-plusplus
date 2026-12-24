// Command licenses prints the licence notices of the Go code linked into a
// program: the standard library and every module. The image build runs it, so
// the notices follow the dependencies.
//
//	go run ./deploy/licenses ./cmd/app > THIRD_PARTY_LICENSES
//
// GOOS and GOARCH select the platform, as for go build.
package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var licenceName = regexp.MustCompile(`(?i)^(licen[cs]e|copying|notice|patents)([-._].*)?$`)

// licenceFiles returns the licence and notice files at the top of a module.
func licenceFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && licenceName.MatchString(e.Name()) && !strings.HasSuffix(e.Name(), ".go") {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	if len(files) == 0 {
		return nil, errors.New("no licence file in " + dir)
	}
	return files, nil
}

func goOutput(args ...string) ([]string, error) {
	cmd := exec.Command("go", args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go %s: %w", args[0], err)
	}
	return strings.Split(strings.TrimSpace(string(out)), "\n"), nil
}

func section(w io.Writer, title, dir string) error {
	files, err := licenceFiles(dir)
	if err != nil {
		return fmt.Errorf("%s: %w", title, err)
	}
	for _, f := range files {
		text, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "\n## %s (%s)\n\n%s\n", title, filepath.Base(f), strings.TrimSpace(string(text))); err != nil {
			return err
		}
	}
	return nil
}

// write prints the notices for the program of package pkg.
func write(w io.Writer, pkg string) error {
	root, err := goOutput("env", "GOROOT")
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w, "# Licences of the Go code in this program"); err != nil {
		return err
	}
	if err := section(w, "Go standard library and runtime", root[0]); err != nil {
		return err
	}
	// one line per linked module other than the program's own
	modules, err := goOutput("list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}\t{{.Dir}}{{end}}{{end}}", pkg)
	if err != nil {
		return err
	}
	slices.Sort(modules)
	for _, m := range slices.Compact(modules) {
		title, dir, ok := strings.Cut(m, "\t")
		if !ok {
			continue
		}
		if err := section(w, title, dir); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	log.SetFlags(0)
	if len(os.Args) != 2 {
		log.Fatal("usage: licenses <package>")
	}
	if err := write(os.Stdout, os.Args[1]); err != nil {
		log.Fatal(err)
	}
}
