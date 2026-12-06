package ir_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/ir"
)

func repoPaths(t *testing.T) (venvPythonPath, djangoTestsPath string) {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return filepath.Join(root, "python", ".venv", "bin", "python"), filepath.Join(root, "third_party", "django", "tests")
}

func intPtr(v int) *int    { return &v }
func boolPtr(v bool) *bool { return &v }

func TestSchemaIRRoundTrip(t *testing.T) {
	want := ir.SchemaIR{
		Version:       ir.SchemaVersion,
		DjangoVersion: "5.2.20",
		GeneratedAt:   "2026-01-01T00:00:00Z",
		Apps: []ir.AppIR{
			{
				Label: "shop",
				Name:  "shop",
				Models: []ir.ModelIR{
					{
						AppLabel:           "shop",
						ModelName:          "orderitem",
						ObjectName:         "OrderItem",
						DBTable:            "shop_orderitem",
						Managed:            true,
						PKField:            "pk",
						CompositePKFields:  []string{"tenant_id", "line_no"},
						Ordering:           []string{"tenant_id", "-line_no"},
						GetLatestBy:        []string{"created_at"},
						OrderWithRespectTo: "tenant",
						UniqueTogether:     [][]string{{"tenant", "sku"}},
						IndexTogether:      [][]string{{"sku", "qty"}},
						Parents:            map[string]string{"shop.baseitem": "baseitem_ptr"},
						DefaultRelatedName: "order_items",
						RequiredDBVendor:   "postgresql",
						Fields: []ir.FieldIR{
							{
								Name:         "pk",
								Attname:      "pk",
								Column:       "",
								FieldClass:   "django.db.models.fields.composite.CompositePrimaryKey",
								InternalType: "CompositePrimaryKey",
								PrimaryKey:   true,
							},
							{
								Name:                "id",
								Attname:             "id",
								Column:              "id",
								FieldClass:          "django.db.models.fields.UUIDField",
								InternalType:        "UUIDField",
								GoTypeHint:          "uuid.UUID",
								Unique:              true,
								Editable:            true,
								HasDefault:          true,
								DefaultIsCallable:   true,
								DefaultCallableName: "uuid.uuid4",
							},
							{
								Name:         "qty",
								Attname:      "qty",
								Column:       "qty",
								FieldClass:   "django.db.models.fields.IntegerField",
								InternalType: "IntegerField",
								GoTypeHint:   "int32",
								Editable:     true,
								HasDefault:   true,
								Default:      &ir.DefaultIR{Kind: "int", Value: float64(0)},
								HasDBDefault: true,
								DBDefaultSQL: "0",
							},
							{
								Name:          "price",
								Attname:       "price",
								Column:        "price",
								FieldClass:    "django.db.models.fields.DecimalField",
								InternalType:  "DecimalField",
								GoTypeHint:    "decimal.Decimal",
								Editable:      true,
								MaxDigits:     intPtr(10),
								DecimalPlaces: intPtr(2),
							},
							{
								Name:         "status",
								Attname:      "status",
								Column:       "status",
								FieldClass:   "django.db.models.fields.CharField",
								InternalType: "CharField",
								GoTypeHint:   "string",
								Editable:     true,
								MaxLength:    intPtr(16),
								DBComment:    "item status",
								DBCollation:  "C",
								Choices: []ir.ChoiceIR{
									{Value: "new", Label: "New", Group: "Active"},
									{Value: "done", Label: "Done"},
								},
							},
							{
								Name:             "total",
								Attname:          "total",
								Column:           "total",
								FieldClass:       "django.db.models.fields.generated.GeneratedField",
								InternalType:     "DecimalField",
								GoTypeHint:       "decimal.Decimal",
								Blank:            true,
								Generated:        true,
								GeneratedSQL:     "(\"qty\" * \"price\")",
								GeneratedPersist: true,
							},
							{
								Name:         "tags",
								Attname:      "tags",
								Column:       "tags",
								FieldClass:   "django.contrib.postgres.fields.array.ArrayField",
								InternalType: "ArrayField",
								GoTypeHint:   "[]string",
								Editable:     true,
								ArraySize:    intPtr(10),
								BaseField: &ir.FieldIR{
									Name:         "",
									Attname:      "",
									Column:       "",
									FieldClass:   "django.db.models.fields.CharField",
									InternalType: "CharField",
									GoTypeHint:   "string",
									Editable:     true,
									MaxLength:    intPtr(32),
								},
							},
							{
								Name:         "order",
								Attname:      "order_id",
								Column:       "order_id",
								FieldClass:   "django.db.models.fields.related.ForeignKey",
								InternalType: "ForeignKey",
								GoTypeHint:   "int64",
								DBIndex:      true,
								Editable:     true,
								Relation: &ir.RelationIR{
									Kind:               "fk",
									TargetApp:          "shop",
									TargetModel:        "order",
									ToFields:           []string{"id"},
									FromFields:         []string{"order"},
									OnDelete:           "CASCADE",
									RelatedName:        "items",
									RelatedQueryName:   "items",
									DBConstraint:       true,
									LimitChoicesToDesc: "{'active': True}",
								},
							},
							{
								Name:         "labels",
								Attname:      "labels",
								Column:       "",
								FieldClass:   "django.db.models.fields.related.ManyToManyField",
								InternalType: "ManyToManyField",
								Editable:     true,
								Relation: &ir.RelationIR{
									Kind:             "m2m",
									TargetApp:        "shop",
									TargetModel:      "label",
									RelatedName:      "items",
									RelatedQueryName: "items",
									ThroughApp:       "shop",
									ThroughModel:     "orderitemlabel",
									ThroughFields:    []string{"item", "label"},
									Symmetrical:      false,
									DBConstraint:     true,
								},
							},
						},
						Indexes: []ir.IndexIR{
							{
								Name:         "idx_status_inc",
								Fields:       []string{"status"},
								ConditionSQL: "\"qty\" > 0",
								Include:      []string{"price"},
								Opclasses:    []string{"varchar_pattern_ops"},
								DBTablespace: "fast_ssd",
							},
						},
						Constraints: []ir.ConstraintIR{
							{
								Kind:                  "unique",
								Name:                  "uniq_tenant_sku",
								Fields:                []string{"tenant_id", "sku"},
								NullsDistinct:         boolPtr(false),
								Deferrable:            "deferred",
								ViolationErrorCode:    "duplicate_sku",
								ViolationErrorMessage: "SKU already exists for tenant.",
							},
							{
								Kind:         "check",
								Name:         "chk_qty_nonneg",
								ConditionSQL: "\"qty\" >= 0",
							},
							{
								Kind:        "exclusion",
								Name:        "excl_range",
								Expressions: []string{"'period' WITH &&"},
								IndexType:   "GIST",
							},
						},
					},
				},
			},
		},
	}

	raw, err := json.MarshalIndent(want, "", "  ")
	if err != nil {
		t.Fatalf("json.MarshalIndent failed: %v", err)
	}

	got, err := ir.ParseSchemaIR(raw)
	if err != nil {
		t.Fatalf("ir.ParseSchemaIR failed: %v", err)
	}

	if !reflect.DeepEqual(&want, got) {
		gotJSON, _ := json.MarshalIndent(got, "", "  ")
		t.Fatalf("round-trip mismatch:\nwant:\n%s\n\ngot:\n%s", raw, gotJSON)
	}
}

func runExtractor(t *testing.T, args ...string) []byte {
	t.Helper()
	venvPythonPath, _ := repoPaths(t)
	if _, err := os.Stat(venvPythonPath); err != nil {
		t.Skipf("python venv binary not found at %s: %v", venvPythonPath, err)
	}

	pythonDir, err := filepath.Abs("../python")
	if err != nil {
		t.Fatalf("resolve python dir: %v", err)
	}
	cliPath := filepath.Join(pythonDir, "gjango_compiler", "cli.py")

	cmd := exec.Command(venvPythonPath, append([]string{cliPath}, args...)...)
	cmd.Env = append(os.Environ(), "PYTHONPATH="+pythonDir)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		t.Fatalf("extractor failed (%v):\nstderr:\n%s\nstdout:\n%s", err, stderr.String(), stdout.String())
	}
	return stdout.Bytes()
}

func TestExtractDjangoTestApps(t *testing.T) {
	_, djangoTestsPath := repoPaths(t)
	if _, err := os.Stat(djangoTestsPath); err != nil {
		t.Skipf("third_party/django/tests not found at %s: %v", djangoTestsPath, err)
	}

	args := []string{
		"--django-test", "basic,get_or_create,many_to_one,one_to_one,many_to_many",
		"--django-tests-dir", djangoTestsPath,
		"--generated-at", "2026-01-01T00:00:00Z",
	}
	raw1 := runExtractor(t, args...)
	raw2 := runExtractor(t, args...)
	if !bytes.Equal(raw1, raw2) {
		t.Fatalf("expected deterministic output across identical invocations")
	}

	schema, err := ir.ParseSchemaIR(raw1)
	if err != nil {
		t.Fatalf("ParseSchemaIR failed: %v", err)
	}

	if schema.Version != ir.SchemaVersion {
		t.Errorf("Version = %q, want %q", schema.Version, ir.SchemaVersion)
	}
	if !strings.HasPrefix(schema.DjangoVersion, "5.2") {
		t.Errorf("DjangoVersion = %q, expected 5.2.x", schema.DjangoVersion)
	}
	if len(schema.Apps) != 5 {
		t.Fatalf("len(Apps) = %d, want 5", len(schema.Apps))
	}

	// 1. basic
	basicApp, ok := schema.FindApp("basic")
	if !ok {
		t.Fatalf("missing basic app")
	}
	article, ok := basicApp.FindModel("Article")
	if !ok {
		t.Fatalf("missing basic.Article")
	}
	if article.DBTable != "basic_article" {
		t.Errorf("Article.DBTable = %q, want basic_article", article.DBTable)
	}
	if !reflect.DeepEqual(article.Ordering, []string{"pub_date", "headline"}) {
		t.Errorf("Article.Ordering = %v, want [pub_date headline]", article.Ordering)
	}
	headline, ok := article.FindField("headline")
	if !ok {
		t.Fatalf("missing Article.headline")
	}
	if headline.MaxLength == nil || *headline.MaxLength != 100 {
		t.Errorf("headline.MaxLength = %v, want 100", headline.MaxLength)
	}
	if !headline.HasDefault || headline.Default == nil || headline.Default.Value != "Default headline" {
		t.Errorf("headline.Default = %+v, want 'Default headline'", headline.Default)
	}

	featured, ok := basicApp.FindModel("FeaturedArticle")
	if !ok {
		t.Fatalf("missing basic.FeaturedArticle")
	}
	featuredArticleField, ok := featured.FindField("article")
	if !ok || featuredArticleField.Relation == nil {
		t.Fatalf("missing FeaturedArticle.article relation")
	}
	if featuredArticleField.Relation.Kind != "o2o" || featuredArticleField.Relation.RelatedName != "featured" {
		t.Errorf("FeaturedArticle.article.Relation = %+v", featuredArticleField.Relation)
	}

	proxyArticle, ok := basicApp.FindModel("ArticleSelectOnSave")
	if !ok || !proxyArticle.Proxy {
		t.Errorf("expected ArticleSelectOnSave proxy=true, got %+v", proxyArticle)
	}

	selfRef, ok := basicApp.FindModel("SelfRef")
	if !ok {
		t.Fatalf("missing basic.SelfRef")
	}
	selfRefField, ok := selfRef.FindField("selfref")
	if !ok || selfRefField.Relation == nil {
		t.Fatalf("missing SelfRef.selfref relation")
	}
	if selfRefField.Relation.Kind != "fk" || selfRefField.Relation.TargetModel != "selfref" ||
		selfRefField.Relation.OnDelete != "SET_NULL" || selfRefField.Relation.RelatedName != "+" {
		t.Errorf("SelfRef.selfref.Relation = %+v", selfRefField.Relation)
	}

	pkDefault, ok := basicApp.FindModel("PrimaryKeyWithDefault")
	if !ok {
		t.Fatalf("missing basic.PrimaryKeyWithDefault")
	}
	uuidField, ok := pkDefault.FindField("uuid")
	if !ok {
		t.Fatalf("missing PrimaryKeyWithDefault.uuid")
	}
	if !uuidField.PrimaryKey || !uuidField.DefaultIsCallable || uuidField.DefaultCallableName != "uuid.uuid4" {
		t.Errorf("PrimaryKeyWithDefault.uuid = %+v", uuidField)
	}

	pkFalsey, ok := basicApp.FindModel("PrimaryKeyWithFalseyDefault")
	if !ok {
		t.Fatalf("missing basic.PrimaryKeyWithFalseyDefault")
	}
	falseyUUID, ok := pkFalsey.FindField("uuid")
	if !ok || !falseyUUID.HasDefault || falseyUUID.Default == nil || falseyUUID.Default.Kind != "int" || falseyUUID.Default.Value != float64(0) {
		t.Errorf("PrimaryKeyWithFalseyDefault.uuid = %+v", falseyUUID)
	}

	pkDbDefault, ok := basicApp.FindModel("PrimaryKeyWithFalseyDbDefault")
	if !ok {
		t.Fatalf("missing basic.PrimaryKeyWithFalseyDbDefault")
	}
	dbDefField, ok := pkDbDefault.FindField("uuid")
	if !ok || !dbDefField.HasDBDefault || dbDefField.DBDefaultSQL != "0" {
		t.Errorf("PrimaryKeyWithFalseyDbDefault.uuid = %+v", dbDefField)
	}

	childPK, ok := basicApp.FindModel("ChildPrimaryKeyWithDefault")
	if !ok {
		t.Fatalf("missing basic.ChildPrimaryKeyWithDefault")
	}
	if childPK.Parents["basic.primarykeywithdefault"] != "primarykeywithdefault_ptr" {
		t.Errorf("ChildPrimaryKeyWithDefault.Parents = %v", childPK.Parents)
	}
	ptrField, ok := childPK.FindField("primarykeywithdefault_ptr")
	if !ok || ptrField.Relation == nil || !ptrField.Relation.ParentLink {
		t.Errorf("expected parent_link=true on primarykeywithdefault_ptr, got %+v", ptrField)
	}

	// 2. get_or_create
	gocApp, ok := schema.FindApp("get_or_create")
	if !ok {
		t.Fatalf("missing get_or_create app")
	}
	if _, ok := gocApp.FindModel("Person"); !ok {
		t.Errorf("missing get_or_create.Person")
	}

	// 3. many_to_one
	m2oApp, ok := schema.FindApp("many_to_one")
	if !ok {
		t.Fatalf("missing many_to_one app")
	}
	m2oArticle, ok := m2oApp.FindModel("Article")
	if !ok {
		t.Fatalf("missing many_to_one.Article")
	}
	reporterField, ok := m2oArticle.FindField("reporter")
	if !ok || reporterField.Relation == nil || reporterField.Relation.Kind != "fk" || reporterField.Relation.TargetModel != "reporter" {
		t.Errorf("many_to_one.Article.reporter = %+v", reporterField)
	}
	toFieldChild, ok := m2oApp.FindModel("ToFieldChild")
	if !ok {
		t.Fatalf("missing many_to_one.ToFieldChild")
	}
	parentField, ok := toFieldChild.FindField("parent")
	if !ok || parentField.Relation == nil || !reflect.DeepEqual(parentField.Relation.ToFields, []string{"name"}) {
		t.Errorf("ToFieldChild.parent.Relation = %+v", parentField.Relation)
	}

	// 4. one_to_one
	o2oApp, ok := schema.FindApp("one_to_one")
	if !ok {
		t.Fatalf("missing one_to_one app")
	}
	restaurant, ok := o2oApp.FindModel("Restaurant")
	if !ok {
		t.Fatalf("missing one_to_one.Restaurant")
	}
	placeField, ok := restaurant.FindField("place")
	if !ok || !placeField.PrimaryKey || placeField.Relation == nil || placeField.Relation.Kind != "o2o" {
		t.Errorf("Restaurant.place = %+v", placeField)
	}

	// 5. many_to_many
	m2mApp, ok := schema.FindApp("many_to_many")
	if !ok {
		t.Fatalf("missing many_to_many app")
	}
	m2mArticle, ok := m2mApp.FindModel("Article")
	if !ok {
		t.Fatalf("missing many_to_many.Article")
	}
	pubsField, ok := m2mArticle.FindField("publications")
	if !ok || pubsField.Relation == nil || pubsField.Relation.Kind != "m2m" ||
		pubsField.Relation.ThroughApp != "many_to_many" || pubsField.Relation.ThroughModel != "article_publications" {
		t.Errorf("many_to_many.Article.publications = %+v", pubsField)
	}
	throughAuto, ok := m2mApp.FindModel("article_publications")
	if !ok || !throughAuto.AutoCreated {
		t.Errorf("expected auto-created many_to_many.article_publications model, got %+v", throughAuto)
	}
	authorsField, ok := m2mArticle.FindField("authors")
	if !ok || authorsField.Relation == nil || authorsField.Relation.ThroughModel != "userarticle" {
		t.Errorf("many_to_many.Article.authors = %+v", authorsField)
	}
}

func TestExtractSettingsMode(t *testing.T) {
	venvPythonPath, _ := repoPaths(t)
	if _, err := os.Stat(venvPythonPath); err != nil {
		t.Skipf("python venv binary not found at %s: %v", venvPythonPath, err)
	}

	tmpDir := t.TempDir()
	projDir := filepath.Join(tmpDir, "myproj")
	appDir := filepath.Join(tmpDir, "myapp")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}

	files := map[string]string{
		filepath.Join(projDir, "__init__.py"): "",
		filepath.Join(projDir, "settings.py"): `
SECRET_KEY = "test-secret"
INSTALLED_APPS = ["myapp"]
DATABASES = {"default": {"ENGINE": "django.db.backends.sqlite3", "NAME": ":memory:"}}
DEFAULT_AUTO_FIELD = "django.db.models.BigAutoField"
`,
		filepath.Join(appDir, "__init__.py"): "",
		filepath.Join(appDir, "models.py"): `
from django.db import models
from django.db.models.functions import Lower
from django.utils import timezone

class CustomSlugField(models.SlugField):
    def get_internal_type(self):
        return "CustomSlugField"

class Item(models.Model):
    pk = models.CompositePrimaryKey("tenant_id", "code")
    tenant_id = models.IntegerField()
    code = CustomSlugField(max_length=32)
    name = models.CharField(max_length=64, db_default="unnamed")
    lower_name = models.GeneratedField(
        expression=Lower("name"),
        output_field=models.CharField(max_length=64),
        db_persist=True,
    )
    created_at = models.DateTimeField(default=timezone.now)

    class Meta:
        constraints = [
            models.CheckConstraint(
                condition=models.Q(tenant_id__gt=0),
                name="item_tenant_pos",
                violation_error_code="invalid_tenant",
                violation_error_message="Tenant must be positive.",
            ),
            models.UniqueConstraint(
                fields=["tenant_id", "name"],
                name="item_tenant_name_uniq",
                deferrable=models.Deferrable.DEFERRED,
            ),
        ]
`,
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	raw := runExtractor(
		t,
		"--settings", "myproj.settings",
		"--pythonpath", tmpDir,
		"--apps", "myapp",
		"--generated-at", "2026-01-01T00:00:00Z",
	)

	schema, err := ir.ParseSchemaIR(raw)
	if err != nil {
		t.Fatalf("ParseSchemaIR failed: %v", err)
	}
	app, ok := schema.FindApp("myapp")
	if !ok {
		t.Fatalf("missing myapp")
	}
	item, ok := app.FindModel("Item")
	if !ok {
		t.Fatalf("missing myapp.Item")
	}
	if item.PKField != "pk" || !reflect.DeepEqual(item.CompositePKFields, []string{"tenant_id", "code"}) {
		t.Errorf("Item PK = %q, CompositePKFields = %v", item.PKField, item.CompositePKFields)
	}
	codeField, ok := item.FindField("code")
	if !ok || codeField.InternalType != "CustomSlugField" || !strings.HasSuffix(codeField.FieldClass, ".CustomSlugField") {
		t.Errorf("Item.code = %+v", codeField)
	}
	lowerName, ok := item.FindField("lower_name")
	if !ok || !lowerName.Generated || !lowerName.GeneratedPersist || lowerName.GeneratedSQL == "" || lowerName.GoTypeHint != "string" {
		t.Errorf("Item.lower_name = %+v", lowerName)
	}
	createdAt, ok := item.FindField("created_at")
	if !ok || !createdAt.DefaultIsCallable || createdAt.DefaultCallableName != "django.utils.timezone.now" {
		t.Errorf("Item.created_at = %+v", createdAt)
	}
	if len(item.Constraints) != 2 {
		t.Fatalf("len(Item.Constraints) = %d, want 2", len(item.Constraints))
	}
}
