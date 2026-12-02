package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/internal/uivet"
)

type vetPackage struct {
	ImportPath, Dir, Export            string
	GoFiles, CgoFiles, CompiledGoFiles []string
	DepOnly                            bool
	Error                              *struct{ Err string }
}

func runVetUI(args []string) error {
	return vetUI(args, os.Stdout, os.Stderr)
}

func vetUI(args []string, stdout, stderr io.Writer) error {
	flags := newFlags("vet", "[flags] [dir]", "Runs Go vet and checks native UI build lifetimes.")
	asJSON := flags.Bool("json", false, "write a JSON report with diagnostics from both checks")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 1 {
		return fmt.Errorf("vet accepts one app directory")
	}
	dir := "."
	if flags.NArg() == 1 {
		dir = flags.Arg(0)
	}
	if *asJSON {
		return vetUIJSON(dir, stdout, stderr)
	}
	cmd := exec.Command("go", "vet", "./...")
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go vet: %w", err)
	}
	failures := 0
	if err := analyzeVetUI(dir, stderr, func(_ string, d uivet.Diagnostic) {
		fmt.Fprintln(stderr, d.String())
		failures++
	}); err != nil {
		return err
	}
	if failures > 0 {
		return fmt.Errorf("%d native UI lifetime issue(s)", failures)
	}
	return nil
}

// Keep Go's analyzer payloads intact, including suggested fixes and related
// positions. One invocation can print several package reports to stdout.
type goVetReport map[string]map[string]json.RawMessage

type vetUIReport struct {
	SchemaVersion int               `json:"schemaVersion"`
	Go            []goVetReport     `json:"go"`
	NativeUI      []vetUIDiagnostic `json:"nativeUI"`
}

type vetUIDiagnostic struct {
	Package string `json:"package"`
	File    string `json:"file"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Message string `json:"message"`
}

func vetUIJSON(dir string, stdout, stderr io.Writer) error {
	cmd := exec.Command("go", "vet", "-json", "./...")
	cmd.Dir = dir
	cmd.Stderr = stderr
	data, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("go vet: %w", err)
	}
	report := vetUIReport{SchemaVersion: 1, Go: []goVetReport{}, NativeUI: []vetUIDiagnostic{}}
	decoder := json.NewDecoder(bytes.NewReader(data))
	for {
		var pkg goVetReport
		if err := decoder.Decode(&pkg); err == io.EOF {
			break
		} else if err != nil {
			return fmt.Errorf("read go vet JSON: %w", err)
		}
		if len(pkg) != 0 {
			report.Go = append(report.Go, pkg)
		}
	}
	if err := analyzeVetUI(dir, stderr, func(path string, d uivet.Diagnostic) {
		report.NativeUI = append(report.NativeUI, vetUIDiagnostic{
			Package: path,
			File:    d.Position.Filename,
			Line:    d.Position.Line,
			Column:  d.Position.Column,
			Message: d.Message,
		})
	}); err != nil {
		return err
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(report); err != nil {
		return fmt.Errorf("write vet report: %w", err)
	}
	// go vet -json can succeed even when it emits diagnostics.
	if len(report.Go) != 0 || len(report.NativeUI) != 0 {
		return fmt.Errorf("vet reported diagnostics")
	}
	return nil
}

func analyzeVetUI(dir string, stderr io.Writer, report func(string, uivet.Diagnostic)) error {
	cmd := exec.Command("go", "list", "-export", "-deps", "-json", "./...")
	cmd.Dir = dir
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	var packages []vetPackage
	exports := map[string]string{}
	decoder := json.NewDecoder(stdout)
	for {
		var pkg vetPackage
		err = decoder.Decode(&pkg)
		if err == io.EOF {
			break
		}
		if err != nil {
			_ = cmd.Wait()
			return err
		}
		if pkg.Error != nil {
			_ = cmd.Wait()
			return fmt.Errorf("%s", pkg.Error.Err)
		}
		// A package built for one main package, with its PGO profile,
		// is listed as "path [main]": its types are the same.
		if path := basePath(pkg.ImportPath); exports[path] == "" {
			exports[path] = pkg.Export
		}
		if !pkg.DepOnly {
			packages = append(packages, pkg)
		}
	}
	if err = cmd.Wait(); err != nil {
		return fmt.Errorf("load Go packages: %w", err)
	}
	fs := token.NewFileSet()
	imported := importer.ForCompiler(fs, "gc", func(path string) (io.ReadCloser, error) {
		file := exports[path]
		if file == "" {
			return nil, fmt.Errorf("missing compiled export for %s", path)
		}
		return os.Open(file)
	})
	for _, pkg := range packages {
		path := basePath(pkg.ImportPath)
		if path == "github.com/egoist/mygo/ui" {
			continue
		}
		var files []*ast.File
		// Files that import "C" are in CgoFiles: check them with the rest,
		// against an empty package C whose members are not reported undefined.
		for _, name := range append(pkg.GoFiles, pkg.CgoFiles...) {
			f, err := parser.ParseFile(fs, filepath.Join(pkg.Dir, name), nil, parser.ParseComments)
			if err != nil {
				return err
			}
			files = append(files, f)
		}
		info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{}}
		checked, err := (&types.Config{Importer: imported, FakeImportC: true}).Check(path, fs, files, info)
		if err != nil {
			return err
		}
		for _, d := range uivet.Analyze(fs, files, checked, info) {
			report(path, d)
		}
	}
	return nil
}

// basePath is a package's import path without the " [main]" that go list
// adds when it builds the package for one main package: when several
// packages are listed and a main package has a default.pgo, each of its
// dependencies is built for it with its profile (load.Package.Desc).
func basePath(path string) string {
	if base, _, ok := strings.Cut(path, " ["); ok {
		return base
	}
	return path
}
