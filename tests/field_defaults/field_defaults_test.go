package field_defaults

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

type plainExpr struct{ orm.BaseExpression }

func (p *plainExpr) ResolveExpression(*orm.Query, bool, map[string]struct{}, bool, bool) (orm.Expression, error) {
	return p, nil
}
func (p *plainExpr) AsSQL(*orm.SQLCompiler, backend.Backend) (string, []any, error) {
	return "", nil, nil
}
func (p *plainExpr) RelabeledClone(map[string]string) orm.Expression { return p }
func (p *plainExpr) Clone() orm.Expression                           { return &plainExpr{} }

// TestFieldDefaults ports Django's field_defaults.tests suite (17 tests).
func TestFieldDefaults(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Registry: orm.DefaultRegistry,
		ModelFilter: func(b backend.Backend, m *orm.ModelMeta) bool {
			if b != nil && b.Features() != nil && !b.Features().SupportsExpressionDefaults() {
				if m == DBArticleMeta || m == DBDefaultsFunctionMeta {
					return false
				}
			}
			return true
		},
	})
	tc := suite.TestCase(t)

	// DefaultTests (15 tests)
	tc.RunCtx("DefaultTests/test_field_defaults", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a := NewArticle()
		now := time.Now().UTC()
		ormtest.AssertNoError(t, a.Save(ctx, db))

		if a.ID <= 0 {
			t.Fatalf("expected positive a.ID, got %d", a.ID)
		}
		if a.Headline != "Default headline" {
			t.Fatalf("a.Headline = %q, want %q", a.Headline, "Default headline")
		}
		diff := now.Sub(a.PubDate)
		if diff < 0 {
			diff = -diff
		}
		if diff >= 5*time.Second {
			t.Fatalf("expected a.PubDate within 5s of now, diff=%v", diff)
		}
	})

	tc.RunCtx("DefaultTests/test_field_db_defaults_returning", func(t *testing.T, ctx context.Context, db *conn.DB) {
		f := db.Features()
		if f == nil || !f.CanReturnColumnsFromInsert() || !f.SupportsExpressionDefaults() {
			t.Skip("skipping: backend lacks can_return_columns_from_insert or supports_expression_defaults")
		}
		a := NewDBArticle()
		ormtest.AssertNoError(t, a.Save(ctx, db))
		if a.ID <= 0 {
			t.Fatalf("expected positive a.ID, got %d", a.ID)
		}
		if a.Headline != "Default headline" {
			t.Fatalf("a.Headline = %q, want %q", a.Headline, "Default headline")
		}
		if a.PubDate.IsZero() {
			t.Fatal("expected non-zero a.PubDate")
		}
		wantCost, _ := types.ParseDecimal("3.33")
		if !a.Cost.Equal(wantCost) {
			t.Fatalf("a.Cost = %v, want %v", a.Cost, wantCost)
		}
	})

	tc.RunCtx("DefaultTests/test_field_db_defaults_refresh", func(t *testing.T, ctx context.Context, db *conn.DB) {
		f := db.Features()
		if f != nil && f.CanReturnColumnsFromInsert() {
			t.Skip("skipping: backend supports can_return_columns_from_insert")
		}
		if f == nil || !f.SupportsExpressionDefaults() {
			t.Skip("skipping: backend lacks supports_expression_defaults")
		}
		a := NewDBArticle()
		ormtest.AssertNoError(t, a.Save(ctx, db))
		ormtest.AssertNoError(t, a.RefreshFromDB(ctx, db))
		if a.ID <= 0 {
			t.Fatalf("expected positive a.ID, got %d", a.ID)
		}
		if a.Headline != "Default headline" {
			t.Fatalf("a.Headline = %q, want %q", a.Headline, "Default headline")
		}
		if a.PubDate.IsZero() {
			t.Fatal("expected non-zero a.PubDate")
		}
		wantCost, _ := types.ParseDecimal("3.33")
		if !a.Cost.Equal(wantCost) {
			t.Fatalf("a.Cost = %v, want %v", a.Cost, wantCost)
		}
	})

	tc.RunCtx("DefaultTests/test_null_db_default", func(t *testing.T, ctx context.Context, db *conn.DB) {
		obj1, err := DBDefaultsObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		if !db.Features().CanReturnColumnsFromInsert() {
			ormtest.AssertNoError(t, obj1.RefreshFromDB(ctx, db))
		}
		if !obj1.Null.Valid || math.Abs(obj1.Null.V-1.1) > 1e-9 {
			t.Fatalf("obj1.Null = %v, want Some(1.1)", obj1.Null)
		}

		obj2, err := DBDefaultsObjects(db).Create(ctx, orm.KV{"null": nil})
		ormtest.AssertNoError(t, err)
		if obj2.Null.Valid {
			t.Fatalf("obj2.Null = %v, want None", obj2.Null)
		}
	})

	tc.RunCtx("DefaultTests/test_db_default_function", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.SupportsExpressionDefaults() {
			t.Skip("skipping: backend lacks supports_expression_defaults")
		}
		m, err := DBDefaultsFunctionObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		if !db.Features().CanReturnColumnsFromInsert() {
			ormtest.AssertNoError(t, m.RefreshFromDB(ctx, db))
		}
		if math.Abs(m.Number-math.Pi) > 1e-6 {
			t.Fatalf("m.Number = %v, want ~%v", m.Number, math.Pi)
		}
		wantYear := int64(time.Now().UTC().Year())
		if m.Year != wantYear {
			t.Fatalf("m.Year = %d, want %d", m.Year, wantYear)
		}
		if math.Abs(m.Added-(math.Pi+4.5)) > 1e-6 {
			t.Fatalf("m.Added = %v, want ~%v", m.Added, math.Pi+4.5)
		}
		if math.Abs(m.MultipleSubfunctions-4.5) > 1e-9 {
			t.Fatalf("m.MultipleSubfunctions = %v, want 4.5", m.MultipleSubfunctions)
		}
	})

	tc.RunCtx("DefaultTests/test_both_default", func(t *testing.T, ctx context.Context, db *conn.DB) {
		table := db.Backend().Operations().QuoteName(DBDefaultsMeta.DBTable)
		sqlStr := fmt.Sprintf("INSERT INTO %s DEFAULT VALUES", table)
		if db.Backend().Vendor() == "mysql" {
			sqlStr = fmt.Sprintf("INSERT INTO %s () VALUES ()", table)
		}
		_, err := db.ExecContext(ctx, sqlStr)
		ormtest.AssertNoError(t, err)

		obj1, err := DBDefaultsObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		if obj1.Both != 2 {
			t.Fatalf("obj1.Both = %d, want 2", obj1.Both)
		}

		obj2, err := DBDefaultsObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		if obj2.Both != 1 {
			t.Fatalf("obj2.Both = %d, want 1", obj2.Both)
		}
	})

	tc.RunCtx("DefaultTests/test_pk_db_default", func(t *testing.T, ctx context.Context, db *conn.DB) {
		obj1, err := DBDefaultsPKObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		if !db.Features().CanReturnColumnsFromInsert() {
			obj1, err = DBDefaultsPKObjects(db).Get(ctx, orm.KV{"pk": "en"})
			ormtest.AssertNoError(t, err)
		}
		if obj1.PK() != "en" || obj1.LanguageCode != "en" {
			t.Fatalf("obj1 = (%v, %q), want en", obj1.PK(), obj1.LanguageCode)
		}

		obj2, err := DBDefaultsPKObjects(db).Create(ctx, orm.KV{"language_code": "de"})
		ormtest.AssertNoError(t, err)
		if obj2.PK() != "de" || obj2.LanguageCode != "de" {
			t.Fatalf("obj2 = (%v, %q), want de", obj2.PK(), obj2.LanguageCode)
		}
	})

	tc.RunCtx("DefaultTests/test_foreign_key_db_default", func(t *testing.T, ctx context.Context, db *conn.DB) {
		parent1, err := DBDefaultsPKObjects(db).Create(ctx, orm.KV{"language_code": "fr"})
		ormtest.AssertNoError(t, err)
		child1, err := DBDefaultsFKObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		if !db.Features().CanReturnColumnsFromInsert() {
			ormtest.AssertNoError(t, child1.RefreshFromDB(ctx, db))
		}
		gotParent1, err := child1.LanguageCode(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotParent1, parent1) {
			t.Fatalf("child1.LanguageCode = %v, want %v", gotParent1, parent1)
		}

		parent2, err := DBDefaultsPKObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		if !db.Features().CanReturnColumnsFromInsert() {
			parent2, err = DBDefaultsPKObjects(db).Get(ctx, orm.KV{"pk": "en"})
			ormtest.AssertNoError(t, err)
		}
		child2, err := DBDefaultsFKObjects(db).Create(ctx, orm.KV{"language_code": parent2})
		ormtest.AssertNoError(t, err)
		gotParent2, err := child2.LanguageCode(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotParent2, parent2) {
			t.Fatalf("child2.LanguageCode = %v, want %v", gotParent2, parent2)
		}
	})

	tc.RunCtx("DefaultTests/test_case_when_db_default_returning", func(t *testing.T, ctx context.Context, db *conn.DB) {
		f := db.Features()
		if f == nil || !f.CanReturnColumnsFromInsert() || !f.SupportsExpressionDefaults() {
			t.Skip("skipping: backend lacks can_return_columns_from_insert or supports_expression_defaults")
		}
		m, err := DBDefaultsFunctionObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		if m.CaseWhen != 3 {
			t.Fatalf("m.CaseWhen = %d, want 3", m.CaseWhen)
		}
	})

	tc.RunCtx("DefaultTests/test_case_when_db_default_no_returning", func(t *testing.T, ctx context.Context, db *conn.DB) {
		f := db.Features()
		if f != nil && f.CanReturnColumnsFromInsert() {
			t.Skip("skipping: backend supports can_return_columns_from_insert")
		}
		if f == nil || !f.SupportsExpressionDefaults() {
			t.Skip("skipping: backend lacks supports_expression_defaults")
		}
		m, err := DBDefaultsFunctionObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, m.RefreshFromDB(ctx, db))
		if m.CaseWhen != 3 {
			t.Fatalf("m.CaseWhen = %d, want 3", m.CaseWhen)
		}
	})

	tc.RunCtx("DefaultTests/test_bulk_create_all_db_defaults", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.SupportsExpressionDefaults() {
			t.Skip("skipping: backend lacks supports_expression_defaults")
		}
		articles := []*DBArticle{NewDBArticle(), NewDBArticle()}
		_, err := DBArticleObjects(db).BulkCreate(ctx, articles)
		ormtest.AssertNoError(t, err)

		headlines, err := DBArticleObjects(db).ValuesListFlat(ctx, "headline")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, headlines, []any{"Default headline", "Default headline"})
	})

	tc.RunCtx("DefaultTests/test_bulk_create_all_db_defaults_one_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.SupportsExpressionDefaults() {
			t.Skip("skipping: backend lacks supports_expression_defaults")
		}
		pubDate := time.Now().UTC().Truncate(time.Microsecond)
		a1 := NewDBArticle()
		a1.PubDate = pubDate
		a2 := NewDBArticle()
		a2.PubDate = pubDate
		_, err := DBArticleObjects(db).BulkCreate(ctx, []*DBArticle{a1, a2})
		ormtest.AssertNoError(t, err)

		rows, err := DBArticleObjects(db).ValuesList(ctx, "headline", "pub_date", "cost")
		ormtest.AssertNoError(t, err)
		if len(rows) != 2 {
			t.Fatalf("len(rows) = %d, want 2", len(rows))
		}
		wantCost, _ := types.ParseDecimal("3.33")
		for i, r := range rows {
			if r[0] != "Default headline" {
				t.Fatalf("row[%d] headline = %v, want Default headline", i, r[0])
			}
			gotDT, ok := r[1].(time.Time)
			if !ok || !gotDT.UTC().Equal(pubDate) {
				t.Fatalf("row[%d] pub_date = %v, want %v", i, r[1], pubDate)
			}
			gotCost, ok := r[2].(types.Decimal)
			if !ok || !gotCost.Equal(wantCost) {
				t.Fatalf("row[%d] cost = %v, want %v", i, r[2], wantCost)
			}
		}
	})

	tc.RunCtx("DefaultTests/test_bulk_create_mixed_db_defaults", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.SupportsExpressionDefaults() {
			t.Skip("skipping: backend lacks supports_expression_defaults")
		}
		a1 := NewDBArticle()
		a2 := NewDBArticle()
		a2.Headline = "Something else"
		_, err := DBArticleObjects(db).BulkCreate(ctx, []*DBArticle{a1, a2})
		ormtest.AssertNoError(t, err)

		headlines, err := DBArticleObjects(db).ValuesListFlat(ctx, "headline")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, headlines, []any{"Default headline", "Something else"}, false)
	})

	tc.RunCtx("DefaultTests/test_bulk_create_mixed_db_defaults_function", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.SupportsExpressionDefaults() {
			t.Skip("skipping: backend lacks supports_expression_defaults")
		}
		m1 := NewDBDefaultsFunction()
		m2 := NewDBDefaultsFunction()
		m2.Year = 2000
		_, err := DBDefaultsFunctionObjects(db).BulkCreate(ctx, []*DBDefaultsFunction{m1, m2})
		ormtest.AssertNoError(t, err)

		years, err := DBDefaultsFunctionObjects(db).ValuesListFlat(ctx, "year")
		ormtest.AssertNoError(t, err)
		wantCurYear := int64(time.Now().UTC().Year())
		ormtest.AssertValuesEqual(t, years, []any{int64(2000), wantCurYear}, false)
	})

	tc.RunCtx("DefaultTests/test_full_clean", func(t *testing.T, ctx context.Context, db *conn.DB) {
		obj := NewDBArticle()
		ormtest.AssertNoError(t, orm.FullClean(ctx, db, obj))
		ormtest.AssertNoError(t, obj.Save(ctx, db))
		ormtest.AssertNoError(t, obj.RefreshFromDB(ctx, db))
		if obj.Headline != "Default headline" {
			t.Fatalf("obj.Headline = %q, want %q", obj.Headline, "Default headline")
		}

		obj2 := NewDBArticle()
		ormtest.AssertNoError(t, obj2.SetFieldValue("headline", "Other title"))
		ormtest.AssertNoError(t, orm.FullClean(ctx, db, obj2))
		ormtest.AssertNoError(t, obj2.Save(ctx, db))
		ormtest.AssertNoError(t, obj2.RefreshFromDB(ctx, db))
		if obj2.Headline != "Other title" {
			t.Fatalf("obj2.Headline = %q, want %q", obj2.Headline, "Other title")
		}

		obj3 := NewDBArticle()
		ormtest.AssertNoError(t, obj3.SetFieldValue("headline", ""))
		err := orm.FullClean(ctx, db, obj3)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
	})

	// AllowedDefaultTests (2 tests)
	t.Run("AllowedDefaultTests/test_allowed", func(t *testing.T) {
		floatField := orm.NewFloatField("")
		tests := []orm.Expression{
			orm.NewValue(10),
			orm.NewFunc("MAX", 1, 2),
			orm.NewRawSQL("Now()", nil),
			orm.NewValue(10).Add(7),
			orm.NewExpressionList(orm.NewValue(1), orm.NewValue(2)),
			orm.NewExpressionWrapper(orm.NewValue(1), floatField),
			orm.NewCase([]*orm.When{orm.NewWhen(orm.GreaterThan(2, 1), 3)}, 4, nil),
		}
		for i, expr := range tests {
			if !orm.IsAllowedDefault(expr) {
				t.Fatalf("case %d (%T): expected IsAllowedDefault == true", i, expr)
			}
		}
	})

	t.Run("AllowedDefaultTests/test_disallowed", func(t *testing.T) {
		floatField := orm.NewFloatField("")
		tests := []orm.Expression{
			&plainExpr{},
			orm.F("field"),
			orm.NewFunc("MAX", orm.F("count"), 1),
			orm.NewValue(10).Add(orm.F("count")),
			orm.NewExpressionList(orm.F("count"), orm.NewValue(2)),
			orm.NewExpressionWrapper(orm.F("count"), floatField),
			orm.Collate(orm.NewValue("John"), "nocase"),
			orm.NewOrderByList("field"),
		}
		for i, expr := range tests {
			if orm.IsAllowedDefault(expr) {
				t.Fatalf("case %d (%T): expected IsAllowedDefault == false", i, expr)
			}
		}
	})
}
