package orm_test

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/db/backend"
	"github.com/go-django-orm/go-django-orm/db/backends/mysql"
	"github.com/go-django-orm/go-django-orm/db/backends/postgresql"
	"github.com/go-django-orm/go-django-orm/db/backends/sqlite3"
	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
)

// qualifyBackend wraps sqlite3 backend to test SupportsWindowQualify() == true SQL emission.
type qualifyBackend struct {
	backend.Backend
}

type qualifyFeatures struct {
	backend.Features
}

func (qualifyFeatures) SupportsWindowQualify() bool { return true }
func (b qualifyBackend) Features() backend.Features {
	return qualifyFeatures{Features: b.Backend.Features()}
}

func setupWindowTestDB(t *testing.T) (
	*conn.DB,
	*orm.Registry,
	*orm.ModelMeta, // Employee
	*orm.ModelMeta, // Author
	*orm.ModelMeta, // Book
	*orm.ModelMeta, // Tag
) {
	t.Helper()
	db, err := conn.Open("default", sqlite3.New(), ":memory:")
	if err != nil {
		t.Fatalf("conn.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	reg := orm.NewRegistry()

	empMeta := &orm.ModelMeta{
		AppLabel:   "hr",
		ObjectName: "Employee",
		ModelName:  "employee",
		DBTable:    "hr_employee",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("name", orm.WithMaxLength(64)),
			orm.NewCharField("dept", orm.WithMaxLength(32)),
			orm.NewIntegerField("salary"),
			orm.NewDecimalField("bonus", 10, 2),
			orm.NewFloatField("score"),
			orm.NewDateField("hired_on"),
			orm.NewDateTimeField("created_at"),
		},
	}

	authorMeta := &orm.ModelMeta{
		AppLabel:   "lib",
		ObjectName: "Author",
		ModelName:  "author",
		DBTable:    "lib_author",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("name", orm.WithMaxLength(64)),
		},
	}

	tagMeta := &orm.ModelMeta{
		AppLabel:   "lib",
		ObjectName: "Tag",
		ModelName:  "tag",
		DBTable:    "lib_tag",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("name", orm.WithMaxLength(32)),
		},
	}

	bookMeta := &orm.ModelMeta{
		AppLabel:   "lib",
		ObjectName: "Book",
		ModelName:  "book",
		DBTable:    "lib_book",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("title", orm.WithMaxLength(128)),
			orm.NewIntegerField("rating"),
			orm.NewBooleanField("published"),
			orm.NewForeignKey("author", "lib.Author", orm.WithOnDelete(types.CASCADE)),
		},
		ManyToMany: []*orm.ManyToManyField{
			orm.NewManyToManyField("tags", "lib.Tag"),
		},
	}

	if err := reg.Register(empMeta, authorMeta, tagMeta, bookMeta); err != nil {
		t.Fatalf("register models: %v", err)
	}
	if err := reg.Finalize(); err != nil {
		t.Fatalf("finalize registry: %v", err)
	}

	ctx := context.Background()
	if err := orm.CreateSchema(ctx, db, reg); err != nil {
		t.Fatalf("CreateSchema: %v", err)
	}

	return db, reg, empMeta, authorMeta, bookMeta, tagMeta
}

func seedEmployees(t *testing.T, db *conn.DB, empMeta *orm.ModelMeta) {
	t.Helper()
	ctx := context.Background()
	rows := []struct {
		name   string
		dept   string
		salary int64
		bonus  string
		score  float64
		hired  types.Date
		ts     time.Time
	}{
		{"Alice", "eng", 100, "10.50", 1.5, types.Date{Year: 2022, Month: 3, Day: 15}, time.Date(2024, 6, 15, 14, 35, 22, 0, time.UTC)},
		{"Bob", "eng", 120, "12.00", 2.5, types.Date{Year: 2023, Month: 7, Day: 4}, time.Date(2024, 6, 15, 14, 45, 10, 0, time.UTC)},
		{"Carol", "eng", 120, "15.50", 3.5, types.Date{Year: 2024, Month: 1, Day: 20}, time.Date(2024, 7, 1, 9, 5, 59, 0, time.UTC)},
		{"Dave", "sales", 80, "5.00", 0.5, types.Date{Year: 2021, Month: 11, Day: 9}, time.Date(2024, 8, 20, 20, 15, 30, 0, time.UTC)},
		{"Eve", "sales", 150, "20.00", 4.0, types.Date{Year: 2024, Month: 12, Day: 25}, time.Date(2024, 12, 25, 23, 59, 5, 0, time.UTC)},
	}
	for _, r := range rows {
		m := orm.NewDynamicModel(empMeta)
		_ = m.SetFieldValue("name", r.name)
		_ = m.SetFieldValue("dept", r.dept)
		_ = m.SetFieldValue("salary", r.salary)
		dec, _ := types.ParseDecimal(r.bonus)
		_ = m.SetFieldValue("bonus", dec)
		_ = m.SetFieldValue("score", r.score)
		_ = m.SetFieldValue("hired_on", r.hired)
		_ = m.SetFieldValue("created_at", r.ts)
		if err := orm.Save(ctx, db, m); err != nil {
			t.Fatalf("seed employee %s: %v", r.name, err)
		}
	}
}

func TestWindowFunctionsAndFrames(t *testing.T) {
	db, _, empMeta, _, _, _ := setupWindowTestDB(t)
	seedEmployees(t, db, empMeta)
	ctx := context.Background()
	qs := orm.NewQuerySet[orm.Model](db, empMeta)

	// 1. Ranking & analytic functions: RowNumber, Rank, DenseRank, PercentRank, CumeDist, Ntile, FirstValue, LastValue, NthValue, Lag, Lead
	rows, err := qs.Annotate(map[string]orm.Expression{
		"rn":        orm.NewWindow(orm.RowNumber(), orm.WithPartitionBy("dept"), orm.WithWindowOrderBy("-salary", "name")),
		"rnk":       orm.NewWindow(orm.Rank(), orm.WithPartitionBy("dept"), orm.WithWindowOrderBy("-salary")),
		"drnk":      orm.NewWindow(orm.DenseRank(), orm.WithPartitionBy("dept"), orm.WithWindowOrderBy("-salary")),
		"prnk":      orm.NewWindow(orm.PercentRank(), orm.WithPartitionBy("dept"), orm.WithWindowOrderBy("salary")),
		"cdist":     orm.NewWindow(orm.CumeDist(), orm.WithPartitionBy("dept"), orm.WithWindowOrderBy("salary")),
		"tile":      orm.NewWindow(orm.Ntile(2), orm.WithPartitionBy("dept"), orm.WithWindowOrderBy("salary", "name")),
		"first_sal": orm.NewWindow(orm.FirstValue("salary"), orm.WithPartitionBy("dept"), orm.WithWindowOrderBy("-salary", "name")),
		"last_sal":  orm.NewWindow(orm.LastValue("salary"), orm.WithPartitionBy("dept"), orm.WithWindowOrderBy("-salary", "name"), orm.WithFrame(orm.RowRange(nil, nil))),
		"second":    orm.NewWindow(orm.NthValue("name", 2), orm.WithPartitionBy("dept"), orm.WithWindowOrderBy("-salary", "name"), orm.WithFrame(orm.RowRange(nil, nil))),
		"prev_sal":  orm.NewWindow(orm.Lag("salary", 1, 0), orm.WithPartitionBy("dept"), orm.WithWindowOrderBy("salary", "name")),
		"next_sal":  orm.NewWindow(orm.Lead("salary", 1, -1), orm.WithPartitionBy("dept"), orm.WithWindowOrderBy("salary", "name")),
		"dept_sum":  orm.NewWindow(orm.Sum("salary"), orm.WithPartitionBy("dept")),
		"run_sum":   orm.NewWindow(orm.Sum("salary"), orm.WithPartitionBy("dept"), orm.WithWindowOrderBy("salary", "name"), orm.WithFrame(orm.RowRange(nil, 0))),
	}).OrderBy("dept", "-salary", "name").Values(ctx,
		"name", "dept", "rn", "rnk", "drnk", "prnk", "cdist", "tile",
		"first_sal", "last_sal", "second", "prev_sal", "next_sal", "dept_sum", "run_sum",
	)
	if err != nil {
		t.Fatalf("window query failed: %v", err)
	}
	if len(rows) != 5 {
		t.Fatalf("expected 5 rows, got %d", len(rows))
	}

	// Row 0: eng, Bob (120) -> rn=1, rnk=1, drnk=1, first=120, last=100, second=Carol, prev=100, next=120, dept_sum=340, run_sum=220
	if rows[0]["name"] != "Bob" || toInt64(rows[0]["rn"]) != 1 || toInt64(rows[0]["rnk"]) != 1 || toInt64(rows[0]["drnk"]) != 1 {
		t.Fatalf("unexpected row 0 ranking: %+v", rows[0])
	}
	if toInt64(rows[0]["first_sal"]) != 120 || toInt64(rows[0]["last_sal"]) != 100 || rows[0]["second"] != "Carol" {
		t.Fatalf("unexpected row 0 values: %+v", rows[0])
	}
	if toInt64(rows[0]["prev_sal"]) != 100 || toInt64(rows[0]["next_sal"]) != 120 || toInt64(rows[0]["dept_sum"]) != 340 {
		t.Fatalf("unexpected row 0 lag/lead/sum: %+v", rows[0])
	}
	// Row 1: eng, Carol (120) -> rn=2, rnk=1, drnk=1
	if rows[1]["name"] != "Carol" || toInt64(rows[1]["rn"]) != 2 || toInt64(rows[1]["rnk"]) != 1 || toInt64(rows[1]["drnk"]) != 1 {
		t.Fatalf("unexpected row 1 ranking: %+v", rows[1])
	}
	// Row 2: eng, Alice (100) -> rn=3, rnk=3, drnk=2, prev_sal=0 (default), run_sum=100
	if rows[2]["name"] != "Alice" || toInt64(rows[2]["rn"]) != 3 || toInt64(rows[2]["rnk"]) != 3 || toInt64(rows[2]["drnk"]) != 2 || toInt64(rows[2]["prev_sal"]) != 0 || toInt64(rows[2]["run_sum"]) != 100 {
		t.Fatalf("unexpected row 2: %+v", rows[2])
	}
	// Row 3: sales, Eve (150) -> next_sal=-1 (default)
	if rows[3]["name"] != "Eve" || toInt64(rows[3]["next_sal"]) != -1 || toInt64(rows[3]["dept_sum"]) != 230 {
		t.Fatalf("unexpected row 3: %+v", rows[3])
	}

	// 2. Window frames & exclusions: RowRange, ValueRange, WindowExcludeCurrentRow / Group / Ties / NoOthers
	frameTests := []struct {
		name string
		win  *orm.Window
		want string
	}{
		{
			"rows_bounds",
			orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy("salary"), orm.WithFrame(orm.RowRange(-1, 1))),
			`ROWS BETWEEN 1 PRECEDING AND 1 FOLLOWING`,
		},
		{
			"rows_exclude_current",
			orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy("salary"), orm.WithFrame(orm.RowRange(nil, nil, orm.WindowExcludeCurrentRow))),
			`ROWS BETWEEN UNBOUNDED PRECEDING AND UNBOUNDED FOLLOWING EXCLUDE CURRENT ROW`,
		},
		{
			"range_exclude_group",
			orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy("salary"), orm.WithFrame(orm.ValueRange(nil, 0, orm.WindowExcludeGroup))),
			`RANGE BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW EXCLUDE GROUP`,
		},
		{
			"range_exclude_ties",
			orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy("salary"), orm.WithFrame(orm.ValueRange(0, nil, orm.WindowExcludeTies))),
			`RANGE BETWEEN CURRENT ROW AND UNBOUNDED FOLLOWING EXCLUDE TIES`,
		},
		{
			"rows_exclude_no_others",
			orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy("salary"), orm.WithFrame(orm.RowRange(-2, 0, orm.WindowExcludeNoOthers))),
			`ROWS BETWEEN 2 PRECEDING AND CURRENT ROW EXCLUDE NO OTHERS`,
		},
	}
	for _, tc := range frameTests {
		q := orm.NewQuery(empMeta)
		_ = q.AddAnnotation("w", tc.win)
		sqlStr, params, err := orm.NewSQLCompiler(q, db.Backend()).AsSQL(false, false)
		if err != nil {
			t.Fatalf("%s AsSQL error: %v", tc.name, err)
		}
		if !strings.Contains(sqlStr, tc.want) {
			t.Fatalf("%s: expected %q in %s", tc.name, tc.want, sqlStr)
		}
		// Execute against SQLite to verify syntax is valid!
		r, err := db.QueryContext(ctx, sqlStr, params...)
		if err != nil {
			t.Fatalf("%s exec error (%s): %v", tc.name, sqlStr, err)
		}
		_ = r.Close()
	}

	// Verify exclusion semantics in SQLite across all 5 rows: total=570; excluding Alice(100)=470
	exclRows, err := qs.Annotate(map[string]orm.Expression{
		"others_sum": orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy("salary"), orm.WithFrame(orm.RowRange(nil, nil, orm.WindowExcludeCurrentRow))),
	}).OrderBy("name").Values(ctx, "name", "others_sum")
	if err != nil {
		t.Fatalf("exclude current row exec failed: %v", err)
	}
	if exclRows[0]["name"] != "Alice" || toInt64(exclRows[0]["others_sum"]) != 470 {
		t.Fatalf("expected Alice others_sum=470, got %+v", exclRows[0])
	}

	// 3. Backend capability checks: MySQL rejects frame exclusion, PostgreSQL rejects bounded RANGE offsets
	mysqlQ := orm.NewQuery(empMeta)
	_ = mysqlQ.AddAnnotation("w", orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy("salary"), orm.WithFrame(orm.RowRange(nil, 0, orm.WindowExcludeCurrentRow))))
	if _, _, err := orm.NewSQLCompiler(mysqlQ, mysql.New()).AsSQL(false, false); err == nil {
		t.Fatalf("expected MySQL to reject frame exclusion")
	}

	pgQ := orm.NewQuery(empMeta)
	_ = pgQ.AddAnnotation("w", orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy("salary"), orm.WithFrame(orm.ValueRange(-10, 10))))
	if _, _, err := orm.NewSQLCompiler(pgQ, postgresql.New()).AsSQL(false, false); err == nil {
		t.Fatalf("expected PostgreSQL to reject bounded RANGE frame")
	}

	// 4. SQLite DecimalField inside Window wraps CAST outside OVER(...)
	decRows, err := qs.Annotate(map[string]orm.Expression{
		"dept_bonus": orm.NewWindow(orm.Sum("bonus"), orm.WithPartitionBy("dept")),
	}).Filter("name", "Dave").Values(ctx, "dept_bonus")
	if err != nil {
		t.Fatalf("decimal window failed: %v", err)
	}
	if len(decRows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(decRows))
	}
	decQ := orm.NewQuery(empMeta)
	_ = decQ.AddAnnotation("dept_bonus", orm.NewWindow(orm.Sum("bonus"), orm.WithPartitionBy("dept")))
	decSQL, _, err := orm.NewSQLCompiler(decQ, db.Backend()).AsSQL(false, false)
	if err != nil {
		t.Fatalf("decimal window AsSQL: %v", err)
	}
	if !strings.Contains(decSQL, "CAST(SUM(") || !strings.Contains(decSQL, ") OVER (PARTITION BY") || !strings.Contains(decSQL, ") AS NUMERIC)") {
		t.Fatalf("expected CAST(... OVER (...) AS NUMERIC), got: %s", decSQL)
	}

	// 5. Window inside Case/When, Arithmetic expressions, and OrderBy
	compRows, err := qs.Annotate(map[string]orm.Expression{
		"diff_from_dept_avg": orm.F("salary").Sub(orm.NewWindow(orm.Avg("salary"), orm.WithPartitionBy("dept"))),
		"tier": orm.NewCase(
			[]*orm.When{
				orm.NewWhen(orm.KV{"salary__gt": orm.NewWindow(orm.Avg("salary"), orm.WithPartitionBy("dept"))}, orm.NewValue("above")),
			},
			orm.NewValue("at_or_below"),
			orm.NewCharField("", orm.WithMaxLength(16)),
		),
	}).OrderBy(orm.NewWindow(orm.RowNumber(), orm.WithWindowOrderBy("-salary", "name")).Asc()).Values(ctx, "name", "tier", "diff_from_dept_avg")
	if err != nil {
		t.Fatalf("window in Case/Arithmetic/OrderBy failed: %v", err)
	}
	if compRows[0]["name"] != "Eve" || compRows[0]["tier"] != "above" {
		t.Fatalf("unexpected top row: %+v", compRows[0])
	}

	// 6. Window validation errors
	badExprs := []orm.Expression{
		orm.NewWindow(orm.Lower("name")),
		orm.NewWindow(orm.Lag(nil)),
		orm.NewWindow(orm.Lag("salary", 0)),
		orm.NewWindow(orm.NthValue("salary", 0)),
		orm.NewWindow(orm.Ntile(0)),
		orm.NewWindow(orm.Sum("salary"), orm.WithFrame(orm.RowRange(5, 1))),
		orm.NewWindow(orm.Sum("salary"), orm.WithFrame(orm.ValueRange(1, 0))),
		orm.NewWindow(orm.Sum("salary"), orm.WithFrame(orm.ValueRange(nil, -1))),
	}
	for i, bad := range badExprs {
		bq := orm.NewQuery(empMeta)
		if err := bq.AddAnnotation("bad", bad); err == nil {
			t.Fatalf("case %d: expected validation error", i)
		}
	}
}

func TestWindowFilteringQualifyAndSubqueryWrapping(t *testing.T) {
	db, _, empMeta, _, _, _ := setupWindowTestDB(t)
	seedEmployees(t, db, empMeta)
	ctx := context.Background()
	qs := orm.NewQuerySet[orm.Model](db, empMeta)

	// 1. Filter on Annotated Window -> wraps in subquery on SQLite/PG/MySQL
	topPerDept, err := qs.Annotate(map[string]orm.Expression{
		"rn": orm.NewWindow(orm.RowNumber(), orm.WithPartitionBy("dept"), orm.WithWindowOrderBy("-salary", "name")),
	}).Filter("rn", 1).OrderBy("dept").List(ctx)
	if err != nil {
		t.Fatalf("Filter on window annotation failed: %v", err)
	}
	if len(topPerDept) != 2 {
		t.Fatalf("expected 2 top employees (1 per dept), got %d", len(topPerDept))
	}
	if n0, _ := topPerDept[0].GetFieldValue("name"); n0 != "Bob" {
		t.Fatalf("expected eng top Bob, got %v", n0)
	}
	if n1, _ := topPerDept[1].GetFieldValue("name"); n1 != "Eve" {
		t.Fatalf("expected sales top Eve, got %v", n1)
	}
	if rnVal, ok := topPerDept[0].State().GetAnnotation("rn"); !ok || toInt64(rnVal) != 1 {
		t.Fatalf("expected annotation rn=1 on model, got %v (ok=%v)", rnVal, ok)
	}

	// 2. Filter on Alias (unselected) Window -> uses qualify_mask to drop qual0
	aliasQS := qs.Alias(map[string]orm.Expression{
		"rn": orm.NewWindow(orm.RowNumber(), orm.WithPartitionBy("dept"), orm.WithWindowOrderBy("-salary", "name")),
	}).Filter("rn__lte", 2).OrderBy("dept", "rn")
	aliasRows, err := aliasQS.Values(ctx, "name", "dept")
	if err != nil {
		t.Fatalf("Alias + Filter on window failed: %v", err)
	}
	if len(aliasRows) != 4 {
		t.Fatalf("expected 4 rows (2 per dept), got %d", len(aliasRows))
	}
	if _, hasQual := aliasRows[0]["qual0"]; hasQual {
		t.Fatalf("qual0 should be masked out: %+v", aliasRows[0])
	}
	if _, hasRN := aliasRows[0]["rn"]; hasRN {
		t.Fatalf("alias rn should be masked out: %+v", aliasRows[0])
	}

	// Verify SQL structure uses qualify_mask
	aliasSQL, _, err := orm.NewSQLCompiler(aliasQS.RawQuery().Clone(), db.Backend()).AsSQL(true, false)
	if err != nil {
		t.Fatalf("aliasSQL failed: %v", err)
	}
	if !strings.Contains(aliasSQL, `"qualify"`) || !strings.Contains(aliasSQL, `"qualify_mask"`) {
		t.Fatalf("expected qualify and qualify_mask subqueries, got: %s", aliasSQL)
	}

	// 3. Combined WHERE + QUALIFY + ORDER BY + LIMIT + Count() + Exists()
	filteredQS := qs.Filter("salary__gte", 100).Annotate(map[string]orm.Expression{
		"rn": orm.NewWindow(orm.RowNumber(), orm.WithPartitionBy("dept"), orm.WithWindowOrderBy("-salary", "name")),
	}).Filter("rn", 1).OrderBy("-salary").Limit(1)

	cnt, err := filteredQS.Count(ctx)
	if err != nil {
		t.Fatalf("Count with window filter failed: %v", err)
	}
	if cnt != 1 {
		t.Fatalf("expected Count=1, got %d", cnt)
	}
	exists, err := filteredQS.Exists(ctx)
	if err != nil {
		t.Fatalf("Exists with window filter failed: %v", err)
	}
	if !exists {
		t.Fatalf("expected Exists=true")
	}
	top1, err := filteredQS.List(ctx)
	if err != nil {
		t.Fatalf("filteredQS.All failed: %v", err)
	}
	if len(top1) != 1 {
		t.Fatalf("expected 1 row, got %d", len(top1))
	}
	if n, _ := top1[0].GetFieldValue("name"); n != "Eve" {
		t.Fatalf("expected Eve, got %v", n)
	}

	// 4. Heterogeneous OR predicate (salary = 80 OR rn = 1)
	orRows, err := qs.Alias(map[string]orm.Expression{
		"rn": orm.NewWindow(orm.RowNumber(), orm.WithPartitionBy("dept"), orm.WithWindowOrderBy("-salary", "name")),
	}).Filter(orm.Q(orm.KV{"salary": 80}).Or(orm.KV{"rn": 1})).OrderBy("name").Values(ctx, "name")
	if err != nil {
		t.Fatalf("OR with window failed: %v", err)
	}
	// Dave (salary=80), Bob (eng rn=1), Eve (sales rn=1) -> 3 rows
	if len(orRows) != 3 {
		t.Fatalf("expected 3 rows (Bob, Dave, Eve), got %d: %+v", len(orRows), orRows)
	}

	// 5. Backend with SupportsWindowQualify() == true emits direct QUALIFY clause
	qb := qualifyBackend{Backend: db.Backend()}
	qDirect := qs.Annotate(map[string]orm.Expression{
		"rn": orm.NewWindow(orm.RowNumber(), orm.WithPartitionBy("dept"), orm.WithWindowOrderBy("-salary")),
	}).Filter("rn", 1).RawQuery().Clone()
	qSQL, _, err := orm.NewSQLCompiler(qDirect, qb).AsSQL(true, false)
	if err != nil {
		t.Fatalf("qualifyBackend AsSQL failed: %v", err)
	}
	if !strings.Contains(qSQL, " QUALIFY ") || strings.Contains(qSQL, `"qualify_mask"`) {
		t.Fatalf("expected direct QUALIFY clause when SupportsWindowQualify()==true, got: %s", qSQL)
	}
}

func TestAggregateModifiersAndStringAgg(t *testing.T) {
	db, _, empMeta, _, _, _ := setupWindowTestDB(t)
	seedEmployees(t, db, empMeta)
	ctx := context.Background()
	qs := orm.NewQuerySet[orm.Model](db, empMeta)

	// 1. Distinct + Filter + WithAggDefault on SQLite
	aggRes, err := qs.Aggregate(ctx, map[string]orm.Expression{
		"distinct_depts": orm.Count("dept", orm.WithDistinct()),
		"distinct_sal":   orm.Sum("salary", orm.WithDistinct()),
		"high_eng":       orm.Count("id", orm.WithFilter(orm.Q(orm.KV{"dept": "eng", "salary__gt": 100}))),
		"empty_sum":      orm.Sum("salary", orm.WithFilter(orm.Q(orm.KV{"dept": "nonexistent"})), orm.WithAggDefault(0)),
		"empty_in_sum":   orm.Sum("salary", orm.WithFilter(orm.Q(orm.KV{"id__in": []int{}})), orm.WithAggDefault(42)),
	})
	if err != nil {
		t.Fatalf("Aggregate failed: %v", err)
	}
	if toInt64(aggRes["distinct_depts"]) != 2 {
		t.Fatalf("expected distinct_depts=2, got %v", aggRes["distinct_depts"])
	}
	// Distinct salaries: 100, 120, 80, 150 -> sum = 450
	if toInt64(aggRes["distinct_sal"]) != 450 {
		t.Fatalf("expected distinct_sal=450, got %v", aggRes["distinct_sal"])
	}
	if toInt64(aggRes["high_eng"]) != 2 {
		t.Fatalf("expected high_eng=2, got %v", aggRes["high_eng"])
	}
	if toInt64(aggRes["empty_sum"]) != 0 {
		t.Fatalf("expected empty_sum=0, got %v", aggRes["empty_sum"])
	}
	if toInt64(aggRes["empty_in_sum"]) != 42 {
		t.Fatalf("expected empty_in_sum=42, got %v", aggRes["empty_in_sum"])
	}

	// 2. StringAgg with OrderBy & Filter & Default on SQLite
	strRows, err := qs.ValuesQuery("dept").Annotate(map[string]orm.Expression{
		"names":          orm.StringAgg("name", ", ", orm.WithOrderBy("-salary", "name")),
		"filtered_names": orm.StringAgg("name", "|", orm.WithFilter(orm.Q(orm.KV{"salary__gte": 120})), orm.WithOrderBy("name"), orm.WithAggDefault("none")),
	}).OrderBy("dept").Maps(ctx)
	if err != nil {
		t.Fatalf("StringAgg failed: %v", err)
	}
	if len(strRows) != 2 {
		t.Fatalf("expected 2 dept groups, got %d", len(strRows))
	}
	if strRows[0]["names"] != "Bob, Carol, Alice" {
		t.Fatalf("unexpected eng names: %v", strRows[0]["names"])
	}
	if strRows[0]["filtered_names"] != "Bob|Carol" {
		t.Fatalf("unexpected eng filtered_names: %v", strRows[0]["filtered_names"])
	}
	if strRows[1]["names"] != "Eve, Dave" {
		t.Fatalf("unexpected sales names: %v", strRows[1]["names"])
	}

	// 3. MySQL fallback for Filter (CASE WHEN) and StringAgg (GROUP_CONCAT ... SEPARATOR ...)
	mq := orm.NewQuery(empMeta)
	_ = mq.AddAnnotation("fcnt", orm.Count("id", orm.WithFilter(orm.Q(orm.KV{"salary__gte": 100}))))
	_ = mq.AddAnnotation("fstar", orm.Count("*", orm.WithFilter(orm.Q(orm.KV{"salary__gte": 100}))))
	_ = mq.AddAnnotation("names", orm.StringAgg("name", ", ", orm.WithDistinct(), orm.WithOrderBy("-name"), orm.WithFilter(orm.Q(orm.KV{"salary__gte": 100}))))
	mSQL, _, err := orm.NewSQLCompiler(mq, mysql.New()).AsSQL(false, false)
	if err != nil {
		t.Fatalf("MySQL aggregate AsSQL failed: %v", err)
	}
	if !strings.Contains(mSQL, "COUNT(CASE WHEN") || !strings.Contains(mSQL, "GROUP_CONCAT(DISTINCT CASE WHEN") || !strings.Contains(mSQL, "SEPARATOR ?") {
		t.Fatalf("unexpected MySQL aggregate SQL: %s", mSQL)
	}

	// 4. Reject distinct on Min/Max
	badAgg := orm.NewQuery(empMeta)
	_ = badAgg.AddAnnotation("bad", orm.Min("salary", orm.WithDistinct()))
	if _, _, err := orm.NewSQLCompiler(badAgg, db.Backend()).AsSQL(false, false); err == nil {
		t.Fatalf("expected error for Min with WithDistinct()")
	}
}

func TestExtraDBFunctions(t *testing.T) {
	db, _, empMeta, _, _, _ := setupWindowTestDB(t)
	seedEmployees(t, db, empMeta)
	ctx := context.Background()
	qs := orm.NewQuerySet[orm.Model](db, empMeta)

	// 1. Text functions on SQLite
	textRows, err := qs.Filter("name", "Alice").Annotate(map[string]orm.Expression{
		"chr_a":   orm.Chr(orm.NewValue(65)),
		"ord_a":   orm.Ord("name"),
		"concatp": orm.ConcatPair("name", orm.NewValue("!")),
		"left2":   orm.Left("name", 2),
		"right2":  orm.Right("name", 2),
		"lpad":    orm.LPad("name", 7, orm.NewValue("*")),
		"rpad":    orm.RPad("name", 7, orm.NewValue("-")),
		"rep":     orm.Repeat("dept", 2),
		"repl":    orm.Replace("name", orm.NewValue("li"), orm.NewValue("LI")),
		"rev":     orm.Reverse("name"),
		"idx":     orm.StrIndex("name", orm.NewValue("lic")),
		"md5v":    orm.MD5("name"),
		"sha1v":   orm.SHA1("name"),
		"sha224v": orm.SHA224("name"),
		"sha256v": orm.SHA256("name"),
		"sha384v": orm.SHA384("name"),
		"sha512v": orm.SHA512("name"),
		"ltrimv":  orm.LTrim(orm.NewValue("  hi")),
		"rtrimv":  orm.RTrim(orm.NewValue("hi  ")),
	}).Values(ctx,
		"chr_a", "ord_a", "concatp", "left2", "right2", "lpad", "rpad",
		"rep", "repl", "rev", "idx", "md5v", "sha1v", "sha224v", "sha256v", "sha384v", "sha512v",
		"ltrimv", "rtrimv",
	)
	if err != nil {
		t.Fatalf("text functions failed: %v", err)
	}
	r := textRows[0]
	if r["chr_a"] != "A" || toInt64(r["ord_a"]) != 65 || r["concatp"] != "Alice!" || r["left2"] != "Al" || r["right2"] != "ce" {
		t.Fatalf("unexpected text results (part 1): %+v", r)
	}
	if r["lpad"] != "**Alice" || r["rpad"] != "Alice--" || r["rep"] != "engeng" || r["repl"] != "ALIce" || r["rev"] != "ecilA" || toInt64(r["idx"]) != 2 {
		t.Fatalf("unexpected text results (part 2): %+v", r)
	}
	if r["ltrimv"] != "hi" || r["rtrimv"] != "hi" || len(r["md5v"].(string)) != 32 || len(r["sha1v"].(string)) != 40 || len(r["sha256v"].(string)) != 64 || len(r["sha512v"].(string)) != 128 {
		t.Fatalf("unexpected hash/trim results: %+v", r)
	}

	// 2. Comparison / JSON / Collate functions on SQLite
	compRows, err := qs.Filter("name", "Alice").Annotate(map[string]orm.Expression{
		"nullif_eq": orm.NullIf("dept", orm.NewValue("eng")),
		"nullif_ne": orm.NullIf("dept", orm.NewValue("sales")),
		"least_v":   orm.Least("salary", orm.NewValue(90), orm.NewValue(110)),
		"great_v":   orm.Greatest("salary", orm.NewValue(90), orm.NewValue(110)),
		"json_obj":  orm.JSONObject(map[string]any{"name": "name", "salary": "salary"}),
		"json_arr":  orm.JSONArray("name", "salary"),
		"collated":  orm.Collate("name", "NOCASE"),
	}).Values(ctx, "nullif_eq", "nullif_ne", "least_v", "great_v", "json_obj", "json_arr", "collated")
	if err != nil {
		t.Fatalf("comparison/json functions failed: %v", err)
	}
	cr := compRows[0]
	if cr["nullif_eq"] != nil || cr["nullif_ne"] != "eng" || toInt64(cr["least_v"]) != 90 || toInt64(cr["great_v"]) != 110 {
		t.Fatalf("unexpected comparison results: %+v", cr)
	}
	jObj, ok := cr["json_obj"].(map[string]any)
	if !ok || jObj["name"] != "Alice" || toInt64(jObj["salary"]) != 100 {
		t.Fatalf("unexpected json_obj result: %#v", cr["json_obj"])
	}
	jArr, ok := cr["json_arr"].([]any)
	if !ok || len(jArr) != 2 || jArr[0] != "Alice" || toInt64(jArr[1]) != 100 {
		t.Fatalf("unexpected json_arr result: %#v", cr["json_arr"])
	}
	if cr["collated"] != "Alice" {
		t.Fatalf("unexpected collate result: %+v", cr["collated"])
	}

	// 3. Math functions on SQLite
	mathRows, err := qs.Filter("name", "Alice").Annotate(map[string]orm.Expression{
		"abs_v":   orm.Abs(orm.NewValue(-7)),
		"mod_v":   orm.Mod("salary", 30),
		"acos_v":  orm.ACos(orm.NewValue(1.0)),
		"asin_v":  orm.ASin(orm.NewValue(0.0)),
		"atan_v":  orm.ATan(orm.NewValue(0.0)),
		"atan2_v": orm.ATan2(orm.NewValue(0.0), orm.NewValue(1.0)),
		"ceil_v":  orm.Ceil("score"),
		"floor_v": orm.Floor("score"),
		"cos_v":   orm.Cos(orm.NewValue(0.0)),
		"cot_v":   orm.Cot(orm.NewValue(math.Pi / 4)),
		"deg_v":   orm.Degrees(orm.Pi()),
		"rad_v":   orm.Radians(orm.NewValue(180.0)),
		"exp_v":   orm.Exp(orm.NewValue(0.0)),
		"ln_v":    orm.Ln(orm.NewValue(1.0)),
		"log_v":   orm.Log(orm.NewValue(10.0), orm.NewValue(100.0)),
		"pi_v":    orm.Pi(),
		"pow_v":   orm.Power(orm.NewValue(2), orm.NewValue(5)),
		"rand_v":  orm.Random(),
		"round_v": orm.Round(orm.NewValue(3.14159), 2),
		"sign_v":  orm.Sign(orm.NewValue(-42)),
		"sin_v":   orm.Sin(orm.NewValue(0.0)),
		"sqrt_v":  orm.Sqrt(orm.NewValue(16)),
		"tan_v":   orm.Tan(orm.NewValue(0.0)),
	}).Values(ctx,
		"abs_v", "mod_v", "acos_v", "asin_v", "atan_v", "atan2_v",
		"ceil_v", "floor_v", "cos_v", "cot_v", "deg_v", "rad_v",
		"exp_v", "ln_v", "log_v", "pi_v", "pow_v", "rand_v",
		"round_v", "sign_v", "sin_v", "sqrt_v", "tan_v",
	)
	if err != nil {
		t.Fatalf("math functions failed: %v", err)
	}
	mr := mathRows[0]
	if toInt64(mr["abs_v"]) != 7 || toInt64(mr["mod_v"]) != 10 || toInt64(mr["sign_v"]) != -1 {
		t.Fatalf("unexpected int math results: %+v", mr)
	}
	if mr["ceil_v"].(float64) != 2 || mr["floor_v"].(float64) != 1 || math.Abs(mr["deg_v"].(float64)-180) > 1e-6 || math.Abs(mr["rad_v"].(float64)-math.Pi) > 1e-6 {
		t.Fatalf("unexpected float math results (1): %+v", mr)
	}
	if math.Abs(mr["log_v"].(float64)-2) > 1e-6 || math.Abs(mr["pow_v"].(float64)-32) > 1e-6 || math.Abs(mr["round_v"].(float64)-3.14) > 1e-6 || math.Abs(mr["sqrt_v"].(float64)-4) > 1e-6 {
		t.Fatalf("unexpected float math results (2): %+v", mr)
	}
	if rv := mr["rand_v"].(float64); rv < 0 || rv >= 1 {
		t.Fatalf("expected rand in [0, 1), got %v", rv)
	}

	// Negative Round precision rejected on SQLite
	badRound := orm.NewQuery(empMeta)
	_ = badRound.AddAnnotation("r", orm.Round("score", -1))
	if _, _, err := orm.NewSQLCompiler(badRound, db.Backend()).AsSQL(false, false); err == nil {
		t.Fatalf("expected error for negative Round precision on SQLite")
	}

	// 4. Datetime Extract* and Trunc* functions on SQLite
	dtRows, err := qs.Filter("name", "Alice").Annotate(map[string]orm.Expression{
		"ex_yr":      orm.ExtractYear("created_at"),
		"ex_mo":      orm.ExtractMonth("created_at"),
		"ex_day":     orm.ExtractDay("created_at"),
		"ex_wk":      orm.ExtractWeek("created_at"),
		"ex_wd":      orm.ExtractWeekDay("created_at"),
		"ex_iwd":     orm.ExtractIsoWeekDay("created_at"),
		"ex_iyr":     orm.ExtractIsoYear("created_at"),
		"ex_qtr":     orm.ExtractQuarter("created_at"),
		"ex_hr":      orm.ExtractHour("created_at"),
		"ex_min":     orm.ExtractMinute("created_at"),
		"ex_sec":     orm.ExtractSecond("created_at"),
		"ex_d_yr":    orm.Extract("hired_on", "year"),
		"tr_date":    orm.TruncDate("created_at"),
		"tr_time":    orm.TruncTime("created_at"),
		"tr_yr":      orm.TruncYear("created_at"),
		"tr_qtr":     orm.TruncQuarter("created_at"),
		"tr_mo":      orm.TruncMonth("created_at"),
		"tr_wk":      orm.TruncWeek("created_at"),
		"tr_day":     orm.TruncDay("created_at"),
		"tr_hr":      orm.TruncHour("created_at"),
		"tr_min":     orm.TruncMinute("created_at"),
		"tr_sec":     orm.TruncSecond("created_at"),
		"tr_hired_y": orm.TruncYear("hired_on"),
	}).Values(ctx,
		"ex_yr", "ex_mo", "ex_day", "ex_wk", "ex_wd", "ex_iwd", "ex_iyr", "ex_qtr",
		"ex_hr", "ex_min", "ex_sec", "ex_d_yr",
		"tr_date", "tr_time", "tr_yr", "tr_qtr", "tr_mo", "tr_wk", "tr_day", "tr_hr", "tr_min", "tr_sec", "tr_hired_y",
	)
	if err != nil {
		t.Fatalf("datetime functions failed: %v", err)
	}
	dr := dtRows[0]
	// Alice created_at = 2024-06-15 14:35:22 UTC (Saturday -> week_day=7, iso_week_day=6, Q2, week 24)
	if toInt64(dr["ex_yr"]) != 2024 || toInt64(dr["ex_mo"]) != 6 || toInt64(dr["ex_day"]) != 15 || toInt64(dr["ex_qtr"]) != 2 {
		t.Fatalf("unexpected Extract date parts: %+v", dr)
	}
	if toInt64(dr["ex_hr"]) != 14 || toInt64(dr["ex_min"]) != 35 || toInt64(dr["ex_sec"]) != 22 || toInt64(dr["ex_d_yr"]) != 2022 {
		t.Fatalf("unexpected Extract time/hired parts: %+v", dr)
	}
	if toInt64(dr["ex_wd"]) != 7 || toInt64(dr["ex_iwd"]) != 6 || toInt64(dr["ex_iyr"]) != 2024 || toInt64(dr["ex_wk"]) != 24 {
		t.Fatalf("unexpected Extract weekday/iso parts: %+v", dr)
	}

	// 5. Cross-backend SQL verification (PostgreSQL + MySQL)
	pgQ := orm.NewQuery(empMeta)
	_ = pgQ.AddAnnotation("sha256v", orm.SHA256("name"))
	_ = pgQ.AddAnnotation("ordv", orm.Ord("name"))
	_ = pgQ.AddAnnotation("chrv", orm.Chr(orm.NewValue(65)))
	_ = pgQ.AddAnnotation("idxv", orm.StrIndex("name", orm.NewValue("a")))
	_ = pgQ.AddAnnotation("jsonv", orm.JSONObject(map[string]any{"k": "name"}))
	_ = pgQ.AddAnnotation("randv", orm.Random())
	pgSQL, _, err := orm.NewSQLCompiler(pgQ, postgresql.New()).AsSQL(false, false)
	if err != nil {
		t.Fatalf("PG functions AsSQL failed: %v", err)
	}
	for _, sub := range []string{"ENCODE(DIGEST(", "ASCII(", "CHR(", "STRPOS(", "JSONB_BUILD_OBJECT(", "RANDOM()"} {
		if !strings.Contains(pgSQL, sub) {
			t.Fatalf("expected %q in PG SQL: %s", sub, pgSQL)
		}
	}

	myQ := orm.NewQuery(empMeta)
	_ = myQ.AddAnnotation("sha256v", orm.SHA256("name"))
	_ = myQ.AddAnnotation("lenv", orm.Length("name"))
	_ = myQ.AddAnnotation("ordv", orm.Ord("name"))
	_ = myQ.AddAnnotation("chrv", orm.Chr(orm.NewValue(65)))
	_ = myQ.AddAnnotation("concatv", orm.Concat("name", "dept"))
	mySQL, _, err := orm.NewSQLCompiler(myQ, mysql.New()).AsSQL(false, false)
	if err != nil {
		t.Fatalf("MySQL functions AsSQL failed: %v", err)
	}
	for _, sub := range []string{"SHA2(", "CHAR_LENGTH(", "ORD(", "USING utf16", "CONCAT_WS('',"} {
		if !strings.Contains(mySQL, sub) {
			t.Fatalf("expected %q in MySQL SQL: %s", sub, mySQL)
		}
	}
}

func TestFilteredRelationExecutionAndCompilation(t *testing.T) {
	db, _, _, authorMeta, bookMeta, tagMeta := setupWindowTestDB(t)
	ctx := context.Background()

	save := func(m orm.Model) {
		if err := orm.Save(ctx, db, m); err != nil {
			t.Fatalf("save failed: %v", err)
		}
	}

	aAlice := orm.NewDynamicModel(authorMeta)
	_ = aAlice.SetFieldValue("name", "Alice")
	save(aAlice)
	aBob := orm.NewDynamicModel(authorMeta)
	_ = aBob.SetFieldValue("name", "Bob")
	save(aBob)
	aCarol := orm.NewDynamicModel(authorMeta)
	_ = aCarol.SetFieldValue("name", "Carol")
	save(aCarol)

	tFeat := orm.NewDynamicModel(tagMeta)
	_ = tFeat.SetFieldValue("name", "featured")
	save(tFeat)
	tDraft := orm.NewDynamicModel(tagMeta)
	_ = tDraft.SetFieldValue("name", "draft")
	save(tDraft)

	mkBook := func(title string, rating int64, pub bool, author orm.Model) orm.Model {
		b := orm.NewDynamicModel(bookMeta)
		_ = b.SetFieldValue("title", title)
		_ = b.SetFieldValue("rating", rating)
		_ = b.SetFieldValue("published", pub)
		_ = b.SetFieldValue("author", author)
		save(b)
		return b
	}

	b1 := mkBook("Go ORM", 5, true, aAlice)
	b2 := mkBook("Alice", 2, true, aAlice) // title == author.name, low rating
	b3 := mkBook("Draft Book", 5, false, aBob)
	_ = mkBook("Bob Low", 1, true, aBob)

	// Link M2M tags via through table
	tagM2M := bookMeta.ManyToMany[0]
	throughTable := tagM2M.Through.DBTable
	_, _ = db.ExecContext(ctx, "INSERT INTO "+throughTable+" (book_id, tag_id) VALUES (?, ?), (?, ?), (?, ?)",
		b1.PK(), tFeat.PK(),
		b2.PK(), tDraft.PK(),
		b3.PK(), tFeat.PK(),
	)

	authorQS := orm.NewQuerySet[orm.Model](db, authorMeta)
	bookQS := orm.NewQuerySet[orm.Model](db, bookMeta)

	// 1. Reverse FK FilteredRelation: ON clause contains AND condition, preserves outer rows for isnull=true
	goodBooksFR := orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__rating__gte": 4, "book__published": true}))
	withGood, err := authorQS.Annotate(map[string]orm.Expression{
		"good_books": goodBooksFR,
	}).Filter("good_books__isnull", false).OrderBy("name").List(ctx)
	if err != nil {
		t.Fatalf("FilteredRelation isnull=false failed: %v", err)
	}
	if len(withGood) != 1 {
		t.Fatalf("expected 1 author (Alice), got %d", len(withGood))
	}
	if n, _ := withGood[0].GetFieldValue("name"); n != "Alice" {
		t.Fatalf("expected Alice, got %v", n)
	}

	withoutGood, err := authorQS.Annotate(map[string]orm.Expression{
		"good_books": goodBooksFR,
	}).Filter("good_books__isnull", true).OrderBy("name").List(ctx)
	if err != nil {
		t.Fatalf("FilteredRelation isnull=true failed: %v", err)
	}
	if len(withoutGood) != 2 {
		t.Fatalf("expected 2 authors (Bob, Carol), got %d", len(withoutGood))
	}

	// 2. Chained filters on the same FilteredRelation reuse the single JOIN alias
	chainedQS := authorQS.Annotate(map[string]orm.Expression{
		"rated_books": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__rating__gte": 4})),
	}).Filter("rated_books__published", false).Filter("rated_books__title__icontains", "draft")
	chainedSQL, _, err := orm.NewSQLCompiler(chainedQS.RawQuery().Clone(), db.Backend()).AsSQL(true, false)
	if err != nil {
		t.Fatalf("chainedSQL failed: %v", err)
	}
	if strings.Count(chainedSQL, "JOIN ") != 1 {
		t.Fatalf("expected exactly 1 JOIN for reused FilteredRelation alias, got: %s", chainedSQL)
	}
	chainedRes, err := chainedQS.List(ctx)
	if err != nil {
		t.Fatalf("chained FilteredRelation exec failed: %v", err)
	}
	if len(chainedRes) != 1 {
		t.Fatalf("expected 1 author (Bob), got %d", len(chainedRes))
	}
	if n, _ := chainedRes[0].GetFieldValue("name"); n != "Bob" {
		t.Fatalf("expected Bob, got %v", n)
	}

	// 3. Single Annotate call with BOTH FilteredRelation and Count referencing it (regardless of key sort order!)
	// Plus Values + OrderBy
	countRows, err := authorQS.Annotate(map[string]orm.Expression{
		"aaa_cnt":    orm.Count("good_books"),
		"good_books": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__rating__gte": 4, "book__published": true})),
	}).OrderBy("-aaa_cnt", "name").Values(ctx, "name", "aaa_cnt")
	if err != nil {
		t.Fatalf("Count(FilteredRelation) failed: %v", err)
	}
	if len(countRows) != 3 {
		t.Fatalf("expected 3 authors, got %d", len(countRows))
	}
	if countRows[0]["name"] != "Alice" || toInt64(countRows[0]["aaa_cnt"]) != 1 || toInt64(countRows[1]["aaa_cnt"]) != 0 || toInt64(countRows[2]["aaa_cnt"]) != 0 {
		t.Fatalf("unexpected Count(FilteredRelation) rows: %+v", countRows)
	}

	// Values referencing FilteredRelation columns directly
	valRows, err := authorQS.Annotate(map[string]orm.Expression{
		"self_titled": orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__title": orm.F("name")})),
	}).Filter("self_titled__isnull", false).OrderBy("self_titled__title").Values(ctx, "name", "self_titled__title", "self_titled__rating")
	if err != nil {
		t.Fatalf("Values on FilteredRelation with F() failed: %v", err)
	}
	if len(valRows) != 1 || valRows[0]["name"] != "Alice" || valRows[0]["self_titled__title"] != "Alice" || toInt64(valRows[0]["self_titled__rating"]) != 2 {
		t.Fatalf("unexpected self_titled rows: %+v", valRows)
	}

	// 4. Forward FK FilteredRelation + SelectRelated
	srBooks, err := bookQS.Annotate(map[string]orm.Expression{
		"alice_author": orm.NewFilteredRelation("author", orm.Q(orm.KV{"author__name": "Alice"})),
	}).SelectRelated("alice_author").OrderBy("title").List(ctx)
	if err != nil {
		t.Fatalf("SelectRelated(FilteredRelation) failed: %v", err)
	}
	// author FK is non-null, so INNER JOIN with ON (author.id = alice_author.id AND alice_author.name = 'Alice') returns Alice's 2 books
	if len(srBooks) != 2 {
		t.Fatalf("expected 2 books by Alice, got %d", len(srBooks))
	}
	cachedAuthor, ok := srBooks[0].State().GetCachedField("alice_author")
	if !ok || cachedAuthor == nil {
		t.Fatalf("expected alice_author cached on book")
	}
	if aname, _ := cachedAuthor.(orm.Model).GetFieldValue("name"); aname != "Alice" {
		t.Fatalf("expected cached alice_author name=Alice, got %v", aname)
	}

	// 5. M2M FilteredRelation
	featBooks, err := bookQS.Annotate(map[string]orm.Expression{
		"feat_tag": orm.NewFilteredRelation("tags", orm.Q(orm.KV{"tags__name": "featured"})),
	}).Filter("feat_tag__isnull", false).OrderBy("title").Values(ctx, "title", "feat_tag__name")
	if err != nil {
		t.Fatalf("M2M FilteredRelation failed: %v", err)
	}
	if len(featBooks) != 2 || featBooks[0]["title"] != "Draft Book" || featBooks[1]["title"] != "Go ORM" {
		t.Fatalf("unexpected M2M FilteredRelation rows: %+v", featBooks)
	}

	// 6. Validation errors
	badCases := []struct {
		alias string
		fr    *orm.FilteredRelation
	}{
		{"bad.alias", orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__rating": 5}))},
		{"name", orm.NewFilteredRelation("book", orm.Q(orm.KV{"book__rating": 5}))},
		{"outside", orm.NewFilteredRelation("book", orm.Q(orm.KV{"name": "Alice"}))},
	}
	for i, bc := range badCases {
		if err := authorQS.Annotate(map[string]orm.Expression{bc.alias: bc.fr}).Err(); err == nil {
			t.Fatalf("case %d: expected validation error for FilteredRelation %q", i, bc.alias)
		}
	}
}
