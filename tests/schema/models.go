package schema

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/backends/postgresql"
	"github.com/jlmorton/gjango/db/backends/sqlite3"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func makeModel(name, dbTable string, fields []orm.Field, opts ...func(*orm.ModelMeta)) *orm.ModelMeta {
	m := &orm.ModelMeta{
		AppLabel:   "schema",
		ModelName:  strings.ToLower(name),
		ObjectName: name,
		DBTable:    dbTable,
		Managed:    true,
		ManagedSet: true,
		LocalFields: fields,
		New: func() orm.Model {
			return orm.NewDynamicModel(nil)
		},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(m)
		}
	}
	m.New = func() orm.Model {
		return orm.NewDynamicModel(m)
	}
	m.Normalize()
	return m
}

func makeReg(models ...*orm.ModelMeta) *orm.Registry {
	reg := orm.NewRegistry()
	for _, m := range models {
		_ = reg.Register(m)
	}
	_ = reg.Finalize()
	return reg
}

func defaultAuthorMeta() *orm.ModelMeta {
	return makeModel("Author", "schema_author", []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewCharField("name", orm.WithMaxLength(255)),
		orm.NewPositiveIntegerField("height", orm.WithNull(), orm.WithBlank()),
		orm.NewIntegerField("weight", orm.WithNull(), orm.WithBlank()),
		orm.NewUUIDField("uuid", orm.WithNull()),
	})
}

func defaultAuthorCharFieldWithIndexMeta() *orm.ModelMeta {
	return makeModel("AuthorCharFieldWithIndex", "schema_authorcharfieldwithindex", []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewCharField("char_field", orm.WithMaxLength(31), orm.WithDBIndex()),
	})
}

func defaultAuthorTextFieldWithIndexMeta() *orm.ModelMeta {
	return makeModel("AuthorTextFieldWithIndex", "schema_authortextfieldwithindex", []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewTextField("text_field", orm.WithDBIndex()),
	})
}

func defaultAuthorWithDefaultHeightMeta() *orm.ModelMeta {
	return makeModel("AuthorWithDefaultHeight", "schema_authorwithdefaultheight", []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewCharField("name", orm.WithMaxLength(255)),
		orm.NewPositiveIntegerField("height", orm.WithNull(), orm.WithBlank(), orm.WithDefault(int64(42))),
	})
}

func defaultAuthorWithEvenLongerNameMeta() *orm.ModelMeta {
	return makeModel("AuthorWithEvenLongerName", "schema_authorwithevenlongername", []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewCharField("name", orm.WithMaxLength(255)),
		orm.NewPositiveIntegerField("height", orm.WithNull(), orm.WithBlank()),
	})
}

func defaultBookMeta() *orm.ModelMeta {
	return makeModel("Book", "schema_book", []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewForeignKey("author", "schema.Author", orm.WithOnDelete(types.CASCADE)),
		orm.NewCharField("title", orm.WithMaxLength(100), orm.WithDBIndex()),
		orm.NewDateTimeField("pub_date"),
	})
}

func defaultBookWeakMeta() *orm.ModelMeta {
	return makeModel("BookWeak", "schema_bookweak", []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewForeignKey("author", "schema.Author", orm.WithOnDelete(types.CASCADE), orm.WithDBConstraint(false)),
		orm.NewCharField("title", orm.WithMaxLength(100), orm.WithDBIndex()),
		orm.NewDateTimeField("pub_date"),
	})
}

func defaultBookWithLongNameMeta() *orm.ModelMeta {
	return makeModel("BookWithLongName", "schema_bookwithlongname", []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewForeignKey("author_foreign_key_with_really_long_field_name", "schema.AuthorWithEvenLongerName", orm.WithOnDelete(types.CASCADE)),
	})
}

func defaultBookWithO2OMeta() *orm.ModelMeta {
	return makeModel("BookWithO2O", "schema_book", []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewOneToOneField("author", "schema.Author", orm.WithOnDelete(types.CASCADE)),
		orm.NewCharField("title", orm.WithMaxLength(100), orm.WithDBIndex()),
		orm.NewDateTimeField("pub_date"),
	})
}

func defaultBookWithoutAuthorMeta() *orm.ModelMeta {
	return makeModel("BookWithoutAuthor", "schema_book", []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewCharField("title", orm.WithMaxLength(100), orm.WithDBIndex()),
		orm.NewDateTimeField("pub_date"),
	})
}

func defaultBookWithSlugMeta() *orm.ModelMeta {
	return makeModel("BookWithSlug", "schema_book", []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewForeignKey("author", "schema.Author", orm.WithOnDelete(types.CASCADE)),
		orm.NewCharField("title", orm.WithMaxLength(100), orm.WithDBIndex()),
		orm.NewDateTimeField("pub_date"),
		orm.NewCharField("slug", orm.WithMaxLength(20), orm.WithUnique()),
	})
}

func defaultIntegerPKMeta() *orm.ModelMeta {
	return makeModel("IntegerPK", "INTEGERPK", []orm.Field{
		orm.NewIntegerField("i", orm.WithPrimaryKey()),
		orm.NewIntegerField("j", orm.WithUnique()),
	})
}

func defaultNoteMeta() *orm.ModelMeta {
	return makeModel("Note", "schema_note", []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewTextField("info"),
		orm.NewTextField("address", orm.WithNull()),
	})
}

func defaultNoteRenameMeta() *orm.ModelMeta {
	return makeModel("NoteRename", "schema_note", []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewTextField("detail_info"),
	})
}

func defaultTagMeta() *orm.ModelMeta {
	return makeModel("Tag", "schema_tag", []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewCharField("title", orm.WithMaxLength(255)),
		orm.NewSlugField("slug", orm.WithMaxLength(50), orm.WithUnique()),
	})
}

func defaultTagM2MTestMeta() *orm.ModelMeta {
	return makeModel("TagM2MTest", "schema_tagm2mtest", []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewCharField("title", orm.WithMaxLength(255)),
		orm.NewSlugField("slug", orm.WithMaxLength(50), orm.WithUnique()),
	})
}

func defaultTagUniqueRenameMeta() *orm.ModelMeta {
	return makeModel("TagUniqueRename", "schema_tag", []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewCharField("title", orm.WithMaxLength(255)),
		orm.NewSlugField("slug2", orm.WithMaxLength(50), orm.WithUnique()),
	})
}

func defaultThingMeta() *orm.ModelMeta {
	return makeModel("Thing", "drop", []orm.Field{
		orm.NewCharField("when", orm.WithMaxLength(1), orm.WithPrimaryKey()),
	})
}

func defaultUniqueTestMeta() *orm.ModelMeta {
	return makeModel("UniqueTest", "schema_uniquetest", []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewIntegerField("year"),
		orm.NewSlugField("slug", orm.WithMaxLength(50)),
	}, func(m *orm.ModelMeta) {
		m.UniqueTogether = [][]string{{"year", "slug"}}
	})
}

func defaultNodeMeta() *orm.ModelMeta {
	return makeModel("Node", "schema_node", []orm.Field{
		orm.NewAutoField("node_id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewForeignKey("parent", "self", orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithNull()), orm.WithRelFieldOption(orm.WithBlank())),
	})
}

// --- Test harness helpers matching Django's SchemaTests ---

type schemaTestEnv struct {
	db *conn.DB
}

func openSchemaTestDB(t *testing.T) *schemaTestEnv {
	t.Helper()
	db, err := ormtest.OpenTestDB()
	ormtest.AssertNoError(t, err)
	t.Cleanup(func() {
		cleanupSchemaTables(t, db)
		_ = db.Close()
	})
	cleanupSchemaTables(t, db)
	return &schemaTestEnv{db: db}
}

func cleanupSchemaTables(t *testing.T, db *conn.DB) {
	t.Helper()
	if db == nil {
		return
	}
	ctx := context.Background()
	intro := db.Introspection()
	if intro == nil {
		return
	}
	tbls, err := intro.TableNames(ctx, false)
	if err != nil {
		return
	}
	isSQLite := db.Backend().Vendor() == "sqlite"
	if isSQLite {
		_, _ = db.ExecContext(ctx, "PRAGMA foreign_keys = OFF")
		defer func() { _, _ = db.ExecContext(ctx, "PRAGMA foreign_keys = ON") }()
	}
	for _, tbl := range tbls {
		if strings.HasPrefix(tbl, "sqlite_") {
			continue
		}
		q := db.Operations().QuoteName(tbl)
		if db.Backend().Vendor() == "postgresql" {
			_, _ = db.ExecContext(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", q))
		} else {
			_, _ = db.ExecContext(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", q))
		}
	}
}

func (e *schemaTestEnv) newEditor(t *testing.T, reg *orm.Registry, opts ...migrations.SchemaEditorOption) *migrations.DjangoSchemaEditor {
	t.Helper()
	return e.newEditorCtx(t, context.Background(), reg, opts...)
}

func (e *schemaTestEnv) newEditorCtx(t *testing.T, ctx context.Context, reg *orm.Registry, opts ...migrations.SchemaEditorOption) *migrations.DjangoSchemaEditor {
	t.Helper()
	allOpts := append([]migrations.SchemaEditorOption{migrations.WithRegistry(reg)}, opts...)
	ed, err := migrations.NewDjangoSchemaEditor(ctx, e.db, allOpts...)
	ormtest.AssertNoError(t, err)
	return ed
}

func (e *schemaTestEnv) withEditor(t *testing.T, reg *orm.Registry, fn func(ed *migrations.DjangoSchemaEditor)) {
	t.Helper()
	ed := e.newEditor(t, reg)
	fn(ed)
	ormtest.AssertNoError(t, ed.Close(context.Background()))
}

func (e *schemaTestEnv) columnClasses(t *testing.T, table string) map[string]backend.ColumnInfo {
	t.Helper()
	cols, err := e.db.Introspection().TableDescription(context.Background(), table)
	ormtest.AssertNoError(t, err)
	out := make(map[string]backend.ColumnInfo, len(cols))
	for _, c := range cols {
		out[c.Name] = c
	}
	return out
}

func (e *schemaTestEnv) getPrimaryKey(t *testing.T, table string) string {
	t.Helper()
	ctx := context.Background()
	switch intro := e.db.Introspection().(type) {
	case *postgresql.PostgresIntrospection:
		pk, err := intro.PrimaryKeyColumn(ctx, table)
		ormtest.AssertNoError(t, err)
		return pk
	case *sqlite3.SQLiteIntrospection:
		pk, err := intro.PrimaryKeyColumn(ctx, table)
		ormtest.AssertNoError(t, err)
		return pk
	}
	cons := e.getConstraints(t, table)
	for _, c := range cons {
		if c.PrimaryKey && len(c.Columns) > 0 {
			return c.Columns[0]
		}
	}
	return ""
}

func (e *schemaTestEnv) getConstraints(t *testing.T, table string) map[string]backend.ConstraintInfo {
	t.Helper()
	cons, err := e.db.Introspection().Constraints(context.Background(), table)
	ormtest.AssertNoError(t, err)
	return cons
}

func (e *schemaTestEnv) getIndexes(t *testing.T, table string) []string {
	t.Helper()
	cons := e.getConstraints(t, table)
	var out []string
	for _, c := range cons {
		if c.Index && len(c.Columns) == 1 {
			out = append(out, c.Columns[0])
		}
	}
	return out
}

func (e *schemaTestEnv) getUniques(t *testing.T, table string) []string {
	t.Helper()
	cons := e.getConstraints(t, table)
	var out []string
	for _, c := range cons {
		if c.Unique && len(c.Columns) == 1 {
			out = append(out, c.Columns[0])
		}
	}
	return out
}

func (e *schemaTestEnv) getConstraintsForColumn(t *testing.T, table, col string) []string {
	t.Helper()
	cons := e.getConstraints(t, table)
	var out []string
	for name, details := range cons {
		if len(details.Columns) == 1 && details.Columns[0] == col {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func (e *schemaTestEnv) getConstraintOpclasses(t *testing.T, name string) []string {
	t.Helper()
	if pgIntro, ok := e.db.Introspection().(*postgresql.PostgresIntrospection); ok {
		ops, err := pgIntro.ConstraintOpclasses(context.Background(), name)
		ormtest.AssertNoError(t, err)
		return ops
	}
	return nil
}

type constraintCounts struct {
	fks     int
	uniques int
	indexes int
}

func (e *schemaTestEnv) getConstraintsCount(t *testing.T, table, col, fkTable, fkCol string) constraintCounts {
	t.Helper()
	cons := e.getConstraints(t, table)
	var counts constraintCounts
	for _, c := range cons {
		if len(c.Columns) == 1 && c.Columns[0] == col {
			if fkTable != "" && c.ForeignKey != nil && c.ForeignKey.Table == fkTable && c.ForeignKey.Column == fkCol {
				counts.fks++
			}
			if c.Unique {
				counts.uniques++
			} else if c.Index {
				counts.indexes++
			}
		}
	}
	return counts
}

func (e *schemaTestEnv) getColumnCollation(t *testing.T, table, col string) string {
	t.Helper()
	cols := e.columnClasses(t, table)
	if c, ok := cols[col]; ok {
		return c.Collation
	}
	t.Fatalf("column %s not found on %s", col, table)
	return ""
}

func (e *schemaTestEnv) getColumnComment(t *testing.T, table, col string) string {
	t.Helper()
	if pgIntro, ok := e.db.Introspection().(*postgresql.PostgresIntrospection); ok {
		cmts, err := pgIntro.ColumnComments(context.Background(), table)
		ormtest.AssertNoError(t, err)
		return cmts[col]
	}
	return ""
}

func (e *schemaTestEnv) getTableComment(t *testing.T, table string) string {
	t.Helper()
	if pgIntro, ok := e.db.Introspection().(*postgresql.PostgresIntrospection); ok {
		cmt, err := pgIntro.TableComment(context.Background(), table)
		ormtest.AssertNoError(t, err)
		return cmt
	}
	return ""
}

func (e *schemaTestEnv) assertForeignKeyExists(t *testing.T, table, col, expectedTable string, expectedCol ...string) {
	t.Helper()
	if f := e.db.Features(); f != nil && !f.CanIntrospectForeignKeys() {
		return
	}
	targetCol := "id"
	if len(expectedCol) > 0 && expectedCol[0] != "" {
		targetCol = expectedCol[0]
	}
	cons := e.getConstraints(t, table)
	for _, details := range cons {
		if len(details.Columns) == 1 && details.Columns[0] == col && details.ForeignKey != nil {
			if details.ForeignKey.Table == expectedTable && details.ForeignKey.Column == targetCol {
				return
			}
			t.Fatalf("FK on %s.%s = (%s, %s), want (%s, %s)", table, col, details.ForeignKey.Table, details.ForeignKey.Column, expectedTable, targetCol)
		}
	}
	t.Fatalf("expected FK on %s.%s -> %s.%s, found none", table, col, expectedTable, targetCol)
}

func (e *schemaTestEnv) assertForeignKeyNotExists(t *testing.T, table, col, expectedTable string) {
	t.Helper()
	if f := e.db.Features(); f != nil && !f.CanIntrospectForeignKeys() {
		return
	}
	cons := e.getConstraints(t, table)
	for _, details := range cons {
		if len(details.Columns) == 1 && details.Columns[0] == col && details.ForeignKey != nil && details.ForeignKey.Table == expectedTable {
			t.Fatalf("unexpected FK on %s.%s -> %s", table, col, expectedTable)
		}
	}
}

func (e *schemaTestEnv) assertIndexOrder(t *testing.T, table, indexName string, order []string) {
	t.Helper()
	cons := e.getConstraints(t, table)
	ci, ok := cons[indexName]
	if !ok {
		t.Fatalf("index %q not found in constraints of %s: %v", indexName, table, cons)
	}
	if !slices.Equal(ci.Orders, order) {
		t.Fatalf("index %q orders = %v, want %v", indexName, ci.Orders, order)
	}
}

func (e *schemaTestEnv) requireVendor(t *testing.T, vendor, reason string) {
	t.Helper()
	if e.db.Backend().Vendor() != vendor {
		t.Skipf("skipping (%s only): %s", vendor, reason)
	}
}

func (e *schemaTestEnv) requireFeature(t *testing.T, ok bool, name string) {
	t.Helper()
	if !ok {
		t.Skipf("skipping: backend lacks feature %s", name)
	}
}

func (e *schemaTestEnv) skipIfFeature(t *testing.T, has bool, name string) {
	t.Helper()
	if has {
		t.Skipf("skipping: backend supports feature %s", name)
	}
}

func createDynamic(ctx context.Context, db *conn.DB, meta *orm.ModelMeta, vals orm.KV) (*orm.DynamicModel, error) {
	return orm.Objects[*orm.DynamicModel](db, meta).Create(ctx, vals)
}

func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }

func checkAddedFieldDefault(t *testing.T, e *schemaTestEnv, reg *orm.Registry, meta *orm.ModelMeta, field orm.Field, expected any) {
	t.Helper()
	ctx := context.Background()
	e.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
		ormtest.AssertNoError(t, ed.AddField(ctx, meta, field))
	})
	var got any
	row := e.db.QueryRowContext(ctx, fmt.Sprintf("SELECT %s FROM %s", e.db.Operations().QuoteName(field.Column()), e.db.Operations().QuoteName(meta.DBTable)))
	ormtest.AssertNoError(t, row.Scan(&got))
	if fmt.Sprintf("%v", got) != fmt.Sprintf("%v", expected) {
		t.Fatalf("added field default = %v (%T), want %v (%T)", got, got, expected, expected)
	}
}
