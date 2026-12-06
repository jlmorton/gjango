// Command gjango extracts Django 5.2 model metadata into SchemaIR JSON and
// generates gofmt-formatted Go ORM model packages.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/jlmorton/gjango/codegen"
	"github.com/jlmorton/gjango/ir"
)

func repoRoot() string {
	if cwd, err := os.Getwd(); err == nil {
		dir := cwd
		for {
			if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
				return dir
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if _, file, _, ok := runtime.Caller(0); ok {
		dir := filepath.Dir(file)
		for {
			if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
				return dir
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return ""
}

type stringSliceFlag []string

func (s *stringSliceFlag) String() string {
	return strings.Join(*s, ",")
}

func (s *stringSliceFlag) Set(val string) error {
	*s = append(*s, val)
	return nil
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		var exitErr *exitCodeError
		if errors.As(err, &exitErr) {
			if exitErr.msg != "" {
				fmt.Fprintln(os.Stderr, exitErr.msg)
			}
			os.Exit(exitErr.code)
		}
		fmt.Fprintf(os.Stderr, "gjango: %v\n", err)
		os.Exit(1)
	}
}

type exitCodeError struct {
	code int
	msg  string
}

func (e *exitCodeError) Error() string { return e.msg }

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		printUsage(stderr)
		return &exitCodeError{code: 2}
	}

	sub := args[0]
	switch sub {
	case "-h", "--help", "help":
		printUsage(stdout)
		return nil
	case "extract":
		return runExtract(args[1:], stdout, stderr)
	case "generate":
		return runGenerate(args[1:], stdout, stderr)
	case "gen-test-app":
		return runGenTestApp(args[1:], stdout, stderr)
	default:
		printUsage(stderr)
		return fmt.Errorf("unknown subcommand %q", sub)
	}
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `Usage: gjango <subcommand> [flags]

Subcommands:
  extract       Extract Django 5.2 model SchemaIR JSON via Python gjango_compiler
  generate      Generate Go ORM model files from a SchemaIR JSON file
  gen-test-app  Extract a Django test app and generate Go ORM code in one step

Run "gjango <subcommand> --help" for subcommand flags.
`)
}

func runExtract(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("extract", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var djangoTests stringSliceFlag
	var djangoTestsDir string
	var extraApps stringSliceFlag
	var settingsMod string
	var pythonPaths stringSliceFlag
	var apps stringSliceFlag
	var outputFile string
	var indent int
	var generatedAt string

	fs.Var(&djangoTests, "django-test", "Django test app label(s), comma-separated or repeatable")
	fs.StringVar(&djangoTestsDir, "django-tests-dir", "", "Path to Django tests directory")
	fs.Var(&extraApps, "extra-apps", "Extra Django test apps to include in INSTALLED_APPS")
	fs.StringVar(&settingsMod, "settings", "", "Dotted Django settings module path")
	fs.Var(&pythonPaths, "pythonpath", "Directory to prepend to sys.path (repeatable)")
	fs.Var(&apps, "apps", "Comma-separated app labels to extract in --settings mode")
	fs.StringVar(&outputFile, "o", "", "Write SchemaIR JSON to file instead of stdout")
	fs.StringVar(&outputFile, "output", "", "Write SchemaIR JSON to file instead of stdout")
	fs.IntVar(&indent, "indent", 2, "JSON indentation level (0 for compact)")
	fs.StringVar(&generatedAt, "generated-at", "", "Override RFC3339 generated_at timestamp")

	orderedArgs := reorderFlagsFirst(args, map[string]bool{
		"django-test": true, "django-tests-dir": true, "extra-apps": true,
		"settings": true, "pythonpath": true, "apps": true,
		"o": true, "output": true, "indent": true, "generated-at": true,
	})
	if err := fs.Parse(orderedArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	if len(djangoTests) == 0 && settingsMod == "" {
		return errors.New("extract requires either --django-test <apps> or --settings <module>")
	}
	if len(djangoTests) > 0 && settingsMod != "" {
		return errors.New("extract --django-test and --settings are mutually exclusive")
	}

	var pyArgs []string
	for _, dt := range djangoTests {
		pyArgs = append(pyArgs, "--django-test", dt)
	}
	if djangoTestsDir != "" {
		pyArgs = append(pyArgs, "--django-tests-dir", djangoTestsDir)
	}
	for _, ea := range extraApps {
		pyArgs = append(pyArgs, "--extra-apps", ea)
	}
	if settingsMod != "" {
		pyArgs = append(pyArgs, "--settings", settingsMod)
	}
	for _, pp := range pythonPaths {
		pyArgs = append(pyArgs, "--pythonpath", pp)
	}
	for _, a := range apps {
		pyArgs = append(pyArgs, "--apps", a)
	}
	if outputFile != "" {
		pyArgs = append(pyArgs, "-o", outputFile)
	}
	pyArgs = append(pyArgs, "--indent", fmt.Sprintf("%d", indent))
	if generatedAt != "" {
		pyArgs = append(pyArgs, "--generated-at", generatedAt)
	}

	outBytes, err := invokePythonCompiler(pyArgs, stderr)
	if err != nil {
		return err
	}
	if outputFile == "" {
		_, err = stdout.Write(outBytes)
		return err
	}
	fmt.Fprintf(stdout, "Wrote SchemaIR JSON to %s\n", outputFile)
	return nil
}

func runGenerate(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("generate", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var irFile string
	var outDir string
	var pkgName string
	var singlePkg bool
	var modPath string

	fs.StringVar(&irFile, "ir", "", "Path to SchemaIR JSON file (required)")
	fs.StringVar(&outDir, "out", "", "Output directory for generated Go files (required)")
	fs.StringVar(&pkgName, "package", "", "Override generated Go package name")
	fs.BoolVar(&singlePkg, "single-package", false, "Emit all apps into a single Go package")
	fs.StringVar(&modPath, "module", "", "Override Go module import prefix for OutDir")

	orderedArgs := reorderFlagsFirst(args, map[string]bool{
		"ir": true, "out": true, "package": true, "module": true,
	})
	if err := fs.Parse(orderedArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	if irFile == "" {
		return errors.New("generate requires --ir <schema.json>")
	}
	if outDir == "" {
		return errors.New("generate requires --out <dir>")
	}

	data, err := os.ReadFile(irFile)
	if err != nil {
		return fmt.Errorf("read IR file %s: %w", irFile, err)
	}
	schema, err := ir.ParseSchemaIR(data)
	if err != nil {
		return fmt.Errorf("parse SchemaIR %s: %w", irFile, err)
	}

	res, err := codegen.Generate(schema, codegen.Options{
		OutDir:        outDir,
		PackageName:   pkgName,
		SinglePackage: singlePkg,
		ModulePath:    modPath,
	})
	if err != nil {
		return err
	}
	for _, f := range res.Files {
		fmt.Fprintf(stdout, "generated %s\n", f)
	}
	return nil
}

func runGenTestApp(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("gen-test-app", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var outDir string
	var pkgName string
	var singlePkg bool
	var modPath string
	var djangoTestsDir string
	var extraApps stringSliceFlag

	fs.StringVar(&outDir, "out", "", "Output directory (defaults to tests/<app>)")
	fs.StringVar(&pkgName, "package", "", "Override generated Go package name")
	fs.BoolVar(&singlePkg, "single-package", false, "Emit all apps into a single Go package")
	fs.StringVar(&modPath, "module", "", "Override Go module import prefix for OutDir")
	fs.StringVar(&djangoTestsDir, "django-tests-dir", "", "Path to Django tests directory")
	fs.Var(&extraApps, "extra-apps", "Extra Django test apps to include in INSTALLED_APPS")

	orderedArgs := reorderFlagsFirst(args, map[string]bool{
		"out": true, "package": true, "module": true, "django-tests-dir": true, "extra-apps": true,
	})
	if err := fs.Parse(orderedArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	if fs.NArg() < 1 {
		return errors.New("gen-test-app requires <app> positional argument (e.g. gjango gen-test-app basic)")
	}
	appArg := strings.Join(fs.Args(), ",")
	parts := strings.Split(appArg, ",")
	firstApp := strings.TrimSpace(parts[0])
	if firstApp == "" {
		return errors.New("gen-test-app requires a non-empty <app> argument")
	}

	if outDir == "" {
		outDir = filepath.Join("tests", firstApp)
	}

	pyArgs := []string{"--django-test", appArg, "--indent", "0"}
	if djangoTestsDir != "" {
		pyArgs = append(pyArgs, "--django-tests-dir", djangoTestsDir)
	}
	for _, ea := range extraApps {
		pyArgs = append(pyArgs, "--extra-apps", ea)
	}

	irBytes, err := invokePythonCompiler(pyArgs, stderr)
	if err != nil {
		return err
	}
	schema, err := ir.ParseSchemaIR(irBytes)
	if err != nil {
		return fmt.Errorf("parse extracted SchemaIR: %w", err)
	}

	// If single app and SinglePackage wasn't explicitly set, single-app mode writes <out>/<app>/models_gen.go
	// OR if --out tests/<app> is given for a single app, SinglePackage=true writes <out>/models_gen.go directly!
	// Wait: if someone runs `dgo gen-test-app basic --out tests/basic`, putting models_gen.go inside tests/basic/
	// (package basic) rather than tests/basic/basic/models_gen.go is much cleaner unless multiple apps are passed!
	useSinglePkg := singlePkg
	if !useSinglePkg && len(schema.Apps) == 1 && outDir != "" {
		// Check if outDir already ends with the app name (e.g., tests/basic).
		base := filepath.Base(filepath.Clean(outDir))
		if strings.EqualFold(base, schema.Apps[0].Label) {
			useSinglePkg = true
		}
	}

	res, err := codegen.Generate(schema, codegen.Options{
		OutDir:        outDir,
		PackageName:   pkgName,
		SinglePackage: useSinglePkg,
		ModulePath:    modPath,
	})
	if err != nil {
		return err
	}
	for _, f := range res.Files {
		fmt.Fprintf(stdout, "generated %s\n", f)
	}
	return nil
}

func invokePythonCompiler(pyArgs []string, stderr io.Writer) ([]byte, error) {
	pyExe := findPythonExecutable()
	cliPy, err := findCompilerCLI()
	if err != nil {
		return nil, err
	}

	cmdArgs := append([]string{cliPy}, pyArgs...)
	cmd := exec.Command(pyExe, cmdArgs...)
	var outBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("python gjango_compiler failed (%s %s): %w", pyExe, cliPy, err)
	}
	return outBuf.Bytes(), nil
}

func findPythonExecutable() string {
	for _, envVar := range []string{"GJANGO_PYTHON", "DGO_PYTHON"} {
		if env := strings.TrimSpace(os.Getenv(envVar)); env != "" {
			return env
		}
	}
	var candidates []string
	if cwd, err := os.Getwd(); err == nil {
		dir := cwd
		for {
			candidates = append(candidates, filepath.Join(dir, "python", ".venv", "bin", "python"))
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if root := repoRoot(); root != "" {
		candidates = append(candidates, filepath.Join(root, "python", ".venv", "bin", "python"))
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return "python3"
}

func findCompilerCLI() (string, error) {
	var candidates []string
	if cwd, err := os.Getwd(); err == nil {
		dir := cwd
		for {
			candidates = append(candidates, filepath.Join(dir, "python", "gjango_compiler", "cli.py"))
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if root := repoRoot(); root != "" {
		candidates = append(candidates, filepath.Join(root, "python", "gjango_compiler", "cli.py"))
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c, nil
		}
	}
	return "", fmt.Errorf("could not locate python/gjango_compiler/cli.py")
}

// reorderFlagsFirst moves flags (and their values) before positional arguments so
// Go's flag.FlagSet parses flags regardless of whether positional args come first.
func reorderFlagsFirst(args []string, valueFlags map[string]bool) []string {
	var flags []string
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i:]...)
			break
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if !strings.Contains(name, "=") && valueFlags[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		pos = append(pos, a)
	}
	return append(flags, pos...)
}
