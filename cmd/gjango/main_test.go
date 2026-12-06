package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/ir"
)

func TestGjangoCLI_GenerateFromIRFile(t *testing.T) {
	irJSON := `{
  "version": "1.0",
  "django_version": "5.2",
  "generated_at": "2026-01-01T00:00:00Z",
  "apps": [
    {
      "label": "demo",
      "name": "demo",
      "models": [
        {
          "app_label": "demo",
          "model_name": "note",
          "object_name": "Note",
          "db_table": "demo_note",
          "managed": true,
          "pk_field": "id",
          "fields": [
            {"name": "id", "attname": "id", "column": "id", "internal_type": "AutoField", "go_type_hint": "int32", "primary_key": true},
            {"name": "title", "attname": "title", "column": "title", "internal_type": "CharField", "go_type_hint": "string", "max_length": 120}
          ]
        }
      ]
    }
  ]
}`
	tmpDir := t.TempDir()
	irPath := filepath.Join(tmpDir, "schema.json")
	if err := os.WriteFile(irPath, []byte(irJSON), 0o644); err != nil {
		t.Fatalf("write schema.json: %v", err)
	}
	outDir := filepath.Join(tmpDir, "gen")

	var stdout, stderr bytes.Buffer
	err := run([]string{"generate", "--ir", irPath, "--out", outDir, "--package", "demogen", "--single-package"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("gjango generate failed: %v\nstderr: %s", err, stderr.String())
	}
	genFile := filepath.Join(outDir, "models_gen.go")
	data, err := os.ReadFile(genFile)
	if err != nil {
		t.Fatalf("read generated file: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "package demogen") || !strings.Contains(content, "type Note struct") {
		t.Fatalf("unexpected generated content:\n%s", content)
	}
}

func TestGjangoCLI_ExtractAndGenTestApp(t *testing.T) {
	venvPy := filepath.Join(repoRoot(), "python", ".venv", "bin", "python")
	if _, err := os.Stat(venvPy); err != nil {
		t.Skipf("python venv not present at %s: %v", venvPy, err)
	}

	tmpDir := t.TempDir()
	irOut := filepath.Join(tmpDir, "basic.json")

	var stdout, stderr bytes.Buffer
	if err := run([]string{"extract", "--django-test", "basic", "-o", irOut}, &stdout, &stderr); err != nil {
		t.Fatalf("gjango extract failed: %v\nstderr: %s", err, stderr.String())
	}
	raw, err := os.ReadFile(irOut)
	if err != nil {
		t.Fatalf("read extracted IR: %v", err)
	}
	schema, err := ir.ParseSchemaIR(raw)
	if err != nil {
		t.Fatalf("parse extracted IR: %v", err)
	}
	if _, ok := schema.FindApp("basic"); !ok {
		t.Fatal("expected basic app in extracted IR")
	}

	// Test gen-test-app with positional arg before flags.
	genOut := filepath.Join(tmpDir, "tests", "basic")
	stdout.Reset()
	stderr.Reset()
	if err := run([]string{"gen-test-app", "basic", "--out", genOut, "--package", "basictest"}, &stdout, &stderr); err != nil {
		t.Fatalf("gjango gen-test-app failed: %v\nstderr: %s", err, stderr.String())
	}
	modelBytes, err := os.ReadFile(filepath.Join(genOut, "models_gen.go"))
	if err != nil {
		t.Fatalf("expected models_gen.go in %s: %v", genOut, err)
	}
	if !strings.Contains(string(modelBytes), "package basictest") || !strings.Contains(string(modelBytes), "func ArticleObjects(") {
		t.Fatalf("unexpected gen-test-app output:\n%s", string(modelBytes))
	}
}

func TestGjangoCLI_ArgValidation(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := run([]string{"extract"}, &stdout, &stderr); err == nil {
		t.Fatal("expected error for extract without --django-test or --settings")
	}
	if err := run([]string{"generate", "--ir", "foo.json"}, &stdout, &stderr); err == nil {
		t.Fatal("expected error for generate without --out")
	}
	if err := run([]string{"gen-test-app"}, &stdout, &stderr); err == nil {
		t.Fatal("expected error for gen-test-app without <app>")
	}
}
