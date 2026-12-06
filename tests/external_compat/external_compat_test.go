package external_compat_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/codegen"
	"github.com/jlmorton/gjango/db/backends/postgresql"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/ir"
)

type externalConfig struct {
	projectDir   string
	settingsMod  string
	pythonBin    string
	initCallable string
	dotenvFile   string
	pgDSN        string
}

func loadExternalConfig(t *testing.T) externalConfig {
	t.Helper()
	projectDir := strings.TrimSpace(os.Getenv("GJANGO_EXTERNAL_PROJECT_DIR"))
	settingsMod := strings.TrimSpace(os.Getenv("GJANGO_EXTERNAL_SETTINGS"))
	if projectDir == "" || settingsMod == "" {
		t.Skip("set GJANGO_EXTERNAL_PROJECT_DIR and GJANGO_EXTERNAL_SETTINGS to run external Django project compatibility tests")
	}
	if _, err := os.Stat(projectDir); err != nil {
		t.Skipf("external Django project directory not accessible at %s: %v", projectDir, err)
	}

	pythonBin := strings.TrimSpace(os.Getenv("GJANGO_EXTERNAL_PYTHON"))
	if pythonBin == "" {
		venvCand := filepath.Join(projectDir, ".venv", "bin", "python")
		if info, err := os.Stat(venvCand); err == nil && !info.IsDir() {
			pythonBin = venvCand
		} else {
			pythonBin = "python3"
		}
	}

	return externalConfig{
		projectDir:   projectDir,
		settingsMod:  settingsMod,
		pythonBin:    pythonBin,
		initCallable: strings.TrimSpace(os.Getenv("GJANGO_EXTERNAL_INIT_CALLABLE")),
		dotenvFile:   strings.TrimSpace(os.Getenv("GJANGO_EXTERNAL_DOTENV")),
		pgDSN:        strings.TrimSpace(os.Getenv("GJANGO_EXTERNAL_PG_DSN")),
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs("../..")
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	if _, err := os.Stat(filepath.Join(abs, "go.mod")); err != nil {
		t.Fatalf("expected go.mod at repo root %s: %v", abs, err)
	}
	return abs
}

func writeTempGoMod(t *testing.T, modDir string) {
	t.Helper()
	root := repoRoot(t)
	rootGoMod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatalf("read root go.mod: %v", err)
	}

	var goVersion string
	var requires []string
	inRequire := false
	for _, rawLine := range strings.Split(string(rootGoMod), "\n") {
		line := strings.TrimSpace(rawLine)
		if strings.HasPrefix(line, "go ") {
			goVersion = strings.TrimSpace(strings.TrimPrefix(line, "go "))
			continue
		}
		if line == "require (" {
			inRequire = true
			continue
		}
		if inRequire {
			if line == ")" {
				inRequire = false
				continue
			}
			if line != "" {
				requires = append(requires, "\t"+line)
			}
		}
	}
	if goVersion == "" {
		goVersion = "1.24.0"
	}

	var b strings.Builder
	b.WriteString("module example.com/extcompat\n\n")
	fmt.Fprintf(&b, "go %s\n\n", goVersion)
	b.WriteString("require (\n")
	b.WriteString("\tgithub.com/jlmorton/gjango v0.0.0\n")
	for _, r := range requires {
		b.WriteString(r + "\n")
	}
	b.WriteString(")\n\n")
	fmt.Fprintf(&b, "replace github.com/jlmorton/gjango => %s\n", root)

	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(b.String()), 0o644); err != nil {
		t.Fatalf("write temp go.mod: %v", err)
	}
	if sumBytes, err := os.ReadFile(filepath.Join(root, "go.sum")); err == nil {
		if err := os.WriteFile(filepath.Join(modDir, "go.sum"), sumBytes, 0o644); err != nil {
			t.Fatalf("write temp go.sum: %v", err)
		}
	}
}

func runGoCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go %s failed: %v\n%s", strings.Join(args, " "), err, string(out))
	}
	return string(out)
}

func extractAndGenerateExternal(t *testing.T, cfg externalConfig) (*ir.SchemaIR, string) {
	t.Helper()
	root := repoRoot(t)
	tmpDir := t.TempDir()
	schemaPath := filepath.Join(tmpDir, "schema.json")
	cliPath := filepath.Join(root, "python", "gjango_compiler", "cli.py")

	args := []string{
		cliPath,
		"--settings", cfg.settingsMod,
		"--pythonpath", cfg.projectDir,
		"-o", schemaPath,
	}
	if cfg.dotenvFile != "" {
		args = append(args, "--dotenv", cfg.dotenvFile)
	}
	if cfg.initCallable != "" {
		args = append(args, "--init-callable", cfg.initCallable)
	}

	extractStart := time.Now()
	cmd := exec.Command(cfg.pythonBin, args...)
	cmd.Dir = cfg.projectDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gjango_compiler cli.py failed: %v\n%s", err, string(out))
	}
	extractDur := time.Since(extractStart)

	raw, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("read extracted schema.json: %v", err)
	}
	schema, err := ir.ParseSchemaIR(raw)
	if err != nil {
		t.Fatalf("ParseSchemaIR failed: %v", err)
	}

	var totalModels, totalFields int
	for _, app := range schema.Apps {
		totalModels += len(app.Models)
		for _, m := range app.Models {
			totalFields += len(m.Fields)
		}
	}
	t.Logf("Extracted SchemaIR in %v: apps=%d models=%d fields=%d", extractDur, len(schema.Apps), totalModels, totalFields)
	if len(schema.Apps) == 0 || totalModels == 0 {
		t.Fatalf("expected non-empty extracted schema, got apps=%d models=%d", len(schema.Apps), totalModels)
	}

	modDir := filepath.Join(tmpDir, "extcompat")
	genDir := filepath.Join(modDir, "extmodels")
	genStart := time.Now()
	res, err := codegen.Generate(schema, codegen.Options{
		OutDir:        genDir,
		PackageName:   "extmodels",
		SinglePackage: true,
	})
	if err != nil {
		t.Fatalf("codegen.Generate failed: %v", err)
	}
	t.Logf("Generated %d Go files into extmodels in %v", len(res.Files), time.Since(genStart))

	writeTempGoMod(t, modDir)
	return schema, modDir
}

func TestExternalCompat(t *testing.T) {
	cfg := loadExternalConfig(t)
	_, modDir := extractAndGenerateExternal(t, cfg)

	t.Run("ExtractAndCompileAllModels", func(t *testing.T) {
		smokeTest := `package extcompat_test

import (
	"testing"

	"example.com/extcompat/extmodels"
	"github.com/jlmorton/gjango/orm"
)

func TestExternalModelsCompileAndRegister(t *testing.T) {
	reg := orm.NewRegistry()
	if err := extmodels.RegisterModels(reg); err != nil {
		t.Fatalf("RegisterModels failed: %v", err)
	}
	all := reg.AllModels()
	if len(all) == 0 {
		t.Fatalf("expected at least 1 registered model")
	}
	for _, m := range all {
		if m.Abstract {
			continue
		}
		inst := m.New()
		if inst == nil {
			t.Fatalf("model %s New() returned nil", m.Label())
		}
		_ = inst.PK()
	}
	t.Logf("Registered, finalized, and instantiated %d models", len(all))
}
`
		if err := os.WriteFile(filepath.Join(modDir, "smoke_test.go"), []byte(smokeTest), 0o644); err != nil {
			t.Fatalf("write smoke_test.go: %v", err)
		}

		buildStart := time.Now()
		runGoCmd(t, modDir, "build", "-mod=mod", "./...")
		t.Logf("go build ./... succeeded in %v", time.Since(buildStart))

		out := runGoCmd(t, modDir, "test", "-mod=mod", "-v", "-count=1", "-run", "TestExternalModelsCompileAndRegister", ".")
		t.Logf("smoke test output:\n%s", out)
	})

	t.Run("LivePostgresORM", func(t *testing.T) {
		if cfg.pgDSN == "" {
			t.Skip("set GJANGO_EXTERNAL_PG_DSN to run live PostgreSQL verification against the external project database")
		}

		b := postgresql.New()
		db, err := conn.Open("default", b, cfg.pgDSN)
		if err != nil {
			t.Skipf("cannot open external PostgreSQL DSN: %v", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var tableCount int64
		err = db.QueryRowContext(ctx, "SELECT count(*) FROM pg_tables WHERE schemaname = 'public'").Scan(&tableCount)
		_ = db.Close()
		if err != nil {
			t.Skipf("PostgreSQL query failed: %v", err)
		}
		if tableCount == 0 {
			t.Skip("PostgreSQL database has 0 public tables")
		}

		liveTest := fmt.Sprintf(`package extcompat_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"example.com/extcompat/extmodels"
	"github.com/jlmorton/gjango/db/backends/postgresql"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
)

func TestLiveExternalPostgresORM(t *testing.T) {
	reg := orm.NewRegistry()
	if err := extmodels.RegisterModels(reg); err != nil {
		t.Fatalf("RegisterModels failed: %%v", err)
	}

	b := postgresql.New()
	db, err := conn.Open("default", b, %q)
	if err != nil {
		t.Fatalf("conn.Open failed: %%v", err)
	}
	defer func() { _ = db.Close() }()

	ctx := context.Background()
	rows, err := db.QueryContext(ctx, "SELECT tablename FROM pg_tables WHERE schemaname = 'public'")
	if err != nil {
		t.Fatalf("query pg_tables failed: %%v", err)
	}
	existingTables := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		existingTables[name] = true
	}
	_ = rows.Close()

	var tablesQueried, rowsScanned, pkFiltered, srSucceeded, driftedColumns int
	for _, m := range reg.AllModels() {
		if m.Abstract || m.Proxy || !existingTables[m.DBTable] {
			continue
		}
		tablesQueried++
		qs := orm.NewQuerySet[orm.Model](db, m)
		cnt, err := qs.Count(ctx)
		if err != nil {
			t.Fatalf("Count(%%s) failed: %%v", m.Label(), err)
		}
		if cnt == 0 {
			continue
		}

		items, err := qs.Limit(5).List(ctx)
		if err != nil {
			if strings.Contains(err.Error(), "42703") {
				driftedColumns++
				continue
			}
			t.Fatalf("Limit(5).List(%%s) failed: %%v", m.Label(), err)
		}
		rowsScanned += len(items)

		if len(items) > 0 && m.PK != nil {
			if pkVal := items[0].PK(); pkVal != nil {
				got, err := qs.Filter(orm.KV{m.PK.Name(): pkVal}).Count(ctx)
				if err != nil {
					t.Fatalf("Filter(PK) on %%s failed: %%v", m.Label(), err)
				}
				if got < 1 {
					t.Fatalf("Filter(PK) on %%s returned 0 rows", m.Label())
				}
				pkFiltered++
			}
		}

		if srSucceeded < 25 {
			for _, f := range m.ConcreteFields {
				if fk, ok := f.(*orm.ForeignKey); ok {
					if _, err := qs.SelectRelated(fk.Name()).Limit(2).List(ctx); err != nil {
						if strings.Contains(err.Error(), "42703") {
							driftedColumns++
						} else {
							t.Fatalf("SelectRelated(%%s.%%s) failed: %%v", m.Label(), fk.Name(), err)
						}
					} else {
						srSucceeded++
					}
					break
				}
			}
		}
	}
	t.Logf("Live Postgres verified: tablesQueried=%%d rowsScanned=%%d pkFiltered=%%d selectRelated=%%d skippedUnmigratedCols=%%d",
		tablesQueried, rowsScanned, pkFiltered, srSucceeded, driftedColumns)

	if groupMeta, ok := reg.GetModel("auth", "group"); ok && existingTables[groupMeta.DBTable] {
		groupQS := orm.NewQuerySet[orm.Model](db, groupMeta)
		beforeCount, err := groupQS.Count(ctx)
		if err != nil {
			t.Fatalf("Count auth.group failed: %%v", err)
		}
		errSentinelRollback := errors.New("intentional test rollback")
		err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			txQS := orm.NewQuerySet[orm.Model](db, groupMeta)
			g := groupMeta.New()
			if err := g.SetFieldValue("name", "__gjango_external_compat_tx_test__"); err != nil {
				return err
			}
			if err := orm.Save(txCtx, db, g); err != nil {
				return fmt.Errorf("Save in Atomic: %%w", err)
			}
			fetched, err := txQS.Filter(orm.KV{"name": "__gjango_external_compat_tx_test__"}).Get(txCtx)
			if err != nil {
				return fmt.Errorf("Get after Save in Atomic: %%w", err)
			}
			if err := fetched.SetFieldValue("name", "__gjango_external_compat_tx_updated__"); err != nil {
				return err
			}
			if err := orm.Save(txCtx, db, fetched); err != nil {
				return fmt.Errorf("Update Save in Atomic: %%w", err)
			}
			return errSentinelRollback
		})
		if !errors.Is(err, errSentinelRollback) {
			t.Fatalf("expected sentinel rollback error, got %%v", err)
		}
		afterCount, err := groupQS.Count(ctx)
		if err != nil {
			t.Fatalf("Count auth.group after rollback failed: %%v", err)
		}
		if beforeCount != afterCount {
			t.Fatalf("Atomic rollback failed: before=%%d after=%%d", beforeCount, afterCount)
		}
	}
}
`, cfg.pgDSN)

		if err := os.WriteFile(filepath.Join(modDir, "live_postgres_test.go"), []byte(liveTest), 0o644); err != nil {
			t.Fatalf("write live_postgres_test.go: %v", err)
		}
		out := runGoCmd(t, modDir, "test", "-mod=mod", "-v", "-count=1", "-run", "TestLiveExternalPostgresORM", ".")
		t.Logf("live Postgres test output:\n%s", out)
	})
}
