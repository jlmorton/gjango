package introspection

import (
	"context"
	"reflect"
	"slices"
	"sort"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestIntrospectionTests(t *testing.T) {
	m := buildIntroModels()
	suite := ormtest.NewSuite(t, ormtest.Config{
		Registry:    m.Registry,
		ModelFilter: introModelFilter,
	})

	run := func(name string, fn func(t *testing.T, ttc *ormtest.TransactionTestCase)) {
		suite.RunTransactionTestCase("IntrospectionTests/"+name, fn)
	}

	// 1
	run("test_table_names", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		ctx := ttc.Ctx()
		tl, err := ttc.DB().Introspection().TableNames(ctx, false)
		ormtest.AssertNoError(t, err)
		sorted := append([]string(nil), tl...)
		sort.Strings(sorted)
		if !reflect.DeepEqual(tl, sorted) {
			t.Fatalf("TableNames not sorted: %v", tl)
		}
		if !slices.Contains(tl, m.Reporter.DBTable) {
			t.Fatalf("%q isn't in TableNames(): %v", m.Reporter.DBTable, tl)
		}
		if !slices.Contains(tl, m.Article.DBTable) {
			t.Fatalf("%q isn't in TableNames(): %v", m.Article.DBTable, tl)
		}
	})

	// 2
	run("test_django_table_names", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		ctx := ttc.Ctx()
		_, err := ttc.DB().ExecContext(ctx, "CREATE TABLE django_ixn_test_table (id INTEGER);")
		ormtest.AssertNoError(t, err)
		tl, err := orm.DjangoTableNames(ctx, ttc.DB(), m.Registry, false, true)
		ormtest.AssertNoError(t, err)
		_, err = ttc.DB().ExecContext(ctx, "DROP TABLE django_ixn_test_table;")
		ormtest.AssertNoError(t, err)
		if slices.Contains(tl, "django_ixn_test_table") {
			t.Fatalf("DjangoTableNames() returned a non-Django table: %v", tl)
		}
	})

	// 3
	run("test_django_table_names_retval_type", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		ctx := ttc.Ctx()
		tl1, err := orm.DjangoTableNames(ctx, ttc.DB(), m.Registry, true, true)
		ormtest.AssertNoError(t, err)
		tl2, err := orm.DjangoTableNames(ctx, ttc.DB(), m.Registry, false, true)
		ormtest.AssertNoError(t, err)
		if reflect.TypeOf(tl1).Kind() != reflect.Slice || reflect.TypeOf(tl2).Kind() != reflect.Slice {
			t.Fatalf("expected slices, got %T and %T", tl1, tl2)
		}
	})

	// 4
	run("test_table_names_with_views", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		ctx := ttc.Ctx()
		_, err := ttc.DB().ExecContext(ctx, "CREATE VIEW introspection_article_view AS SELECT headline FROM introspection_article;")
		ormtest.AssertNoError(t, err)
		t.Cleanup(func() {
			_, _ = ttc.DB().ExecContext(context.Background(), "DROP VIEW IF EXISTS introspection_article_view")
		})
		withViews, err := ttc.DB().Introspection().TableNames(ctx, true)
		ormtest.AssertNoError(t, err)
		if !slices.Contains(withViews, "introspection_article_view") {
			t.Fatalf("expected view in TableNames(true): %v", withViews)
		}
		noViews, err := ttc.DB().Introspection().TableNames(ctx, false)
		ormtest.AssertNoError(t, err)
		if slices.Contains(noViews, "introspection_article_view") {
			t.Fatalf("did not expect view in TableNames(false): %v", noViews)
		}
	})

	// 5
	run("test_unmanaged_through_model", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		tables, err := orm.DjangoTableNames(ttc.Ctx(), ttc.DB(), m.Registry, false, true)
		ormtest.AssertNoError(t, err)
		if slices.Contains(tables, m.ArticleReporter.DBTable) {
			t.Fatalf("did not expect unmanaged through model %q in %v", m.ArticleReporter.DBTable, tables)
		}
	})

	// 6
	run("test_installed_models", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		tables := []string{m.Article.DBTable, m.Reporter.DBTable}
		installed := orm.InstalledModels(ttc.DB(), m.Registry, tables)
		gotSet := make(map[*orm.ModelMeta]bool, len(installed))
		for _, mm := range installed {
			gotSet[mm] = true
		}
		wantSet := map[*orm.ModelMeta]bool{m.Article: true, m.Reporter: true}
		if !reflect.DeepEqual(gotSet, wantSet) {
			t.Fatalf("InstalledModels = %v, want {Article, Reporter}", installed)
		}
	})

	// 7
	run("test_sequence_list", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		seqs, err := orm.RegistrySequenceList(ttc.Ctx(), ttc.DB(), m.Registry)
		ormtest.AssertNoError(t, err)
		var reporterSeqs []backend.SequenceInfo
		for _, s := range seqs {
			if s.Table == m.Reporter.DBTable {
				reporterSeqs = append(reporterSeqs, s)
			}
		}
		if len(reporterSeqs) != 1 {
			t.Fatalf("expected 1 reporter sequence, got %+v", reporterSeqs)
		}
		if reporterSeqs[0].Column != "id" {
			t.Fatalf("reporter sequence column = %q, want 'id'", reporterSeqs[0].Column)
		}
	})

	// 8
	run("test_get_table_description_names", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		desc, err := ttc.DB().Introspection().TableDescription(ttc.Ctx(), m.Reporter.DBTable)
		ormtest.AssertNoError(t, err)
		got := make([]string, len(desc))
		for i, c := range desc {
			got[i] = c.Name
		}
		want := make([]string, len(m.Reporter.LocalFields))
		for i, f := range m.Reporter.LocalFields {
			want[i] = f.Column()
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("columns = %v, want %v", got, want)
		}
	})

	// 9
	run("test_get_table_description_types", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		desc, err := ttc.DB().Introspection().TableDescription(ttc.Ctx(), m.Reporter.DBTable)
		ormtest.AssertNoError(t, err)
		got := make([]string, len(desc))
		for i, c := range desc {
			got[i] = c.FieldType
		}
		ft := ttc.DB().Features().IntrospectedFieldTypes()
		want := []string{
			ft["AutoField"],
			ft["CharField"],
			ft["CharField"],
			ft["CharField"],
			ft["BigIntegerField"],
			ft["BinaryField"],
			ft["SmallIntegerField"],
			ft["DurationField"],
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("field types = %v, want %v", got, want)
		}
	})

	// 10
	run("test_get_table_description_col_lengths", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		desc, err := ttc.DB().Introspection().TableDescription(ttc.Ctx(), m.Reporter.DBTable)
		ormtest.AssertNoError(t, err)
		var lengths []int
		for _, c := range desc {
			if c.FieldType == "CharField" {
				lengths = append(lengths, c.DisplaySize)
			}
		}
		want := []int{30, 30, 254}
		if !reflect.DeepEqual(lengths, want) {
			t.Fatalf("CharField lengths = %v, want %v", lengths, want)
		}
	})

	// 11
	run("test_get_table_description_nullable", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		desc, err := ttc.DB().Introspection().TableDescription(ttc.Ctx(), m.Reporter.DBTable)
		ormtest.AssertNoError(t, err)
		got := make([]bool, len(desc))
		for i, c := range desc {
			got[i] = c.Nullable
		}
		nb := ttc.DB().Features().InterpretsEmptyStringsAsNulls()
		want := []bool{false, nb, nb, nb, true, true, false, false}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("nullable = %v, want %v", got, want)
		}
	})

	// 12
	run("test_bigautofield", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		desc, err := ttc.DB().Introspection().TableDescription(ttc.Ctx(), m.City.DBTable)
		ormtest.AssertNoError(t, err)
		want := ttc.DB().Features().IntrospectedFieldTypes()["BigAutoField"]
		found := false
		for _, c := range desc {
			if c.FieldType == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected %q in City description %+v", want, desc)
		}
	})

	// 13
	run("test_smallautofield", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		desc, err := ttc.DB().Introspection().TableDescription(ttc.Ctx(), m.Country.DBTable)
		ormtest.AssertNoError(t, err)
		want := ttc.DB().Features().IntrospectedFieldTypes()["SmallAutoField"]
		found := false
		for _, c := range desc {
			if c.FieldType == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected %q in Country description %+v", want, desc)
		}
	})

	// 14
	run("test_db_comments", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		if !ttc.DB().Features().SupportsComments() {
			t.Skip("supports_comments not enabled on backend")
		}
		ctx := ttc.Ctx()
		desc, err := ttc.DB().Introspection().TableDescription(ctx, m.DbComment.DBTable)
		ormtest.AssertNoError(t, err)
		tableList, err := backend.GetTableList(ctx, ttc.DB().Introspection())
		ormtest.AssertNoError(t, err)
		var colComments []string
		for _, f := range desc {
			if f.Name == "name" {
				colComments = append(colComments, f.Comment)
			}
		}
		if !reflect.DeepEqual(colComments, []string{"'Name' column comment"}) {
			t.Fatalf("column comments = %v, want ['Name' column comment]", colComments)
		}
		var tblComments []string
		for _, ti := range tableList {
			if ti.Name == m.DbComment.DBTable {
				tblComments = append(tblComments, ti.Comment)
			}
		}
		if !reflect.DeepEqual(tblComments, []string{"Custom table comment"}) {
			t.Fatalf("table comments = %v, want [Custom table comment]", tblComments)
		}
	})

	// 15
	run("test_postgresql_real_type", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		if !ttc.DB().Features().HasRealDatatype() {
			t.Skip("has_real_datatype not enabled on backend")
		}
		ctx := ttc.Ctx()
		_, err := ttc.DB().ExecContext(ctx, "CREATE TABLE django_ixn_real_test_table (number REAL);")
		ormtest.AssertNoError(t, err)
		desc, err := ttc.DB().Introspection().TableDescription(ctx, "django_ixn_real_test_table")
		_, dropErr := ttc.DB().ExecContext(ctx, "DROP TABLE django_ixn_real_test_table;")
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, dropErr)
		if len(desc) != 1 || desc[0].FieldType != "FloatField" {
			t.Fatalf("got %+v, want FloatField", desc)
		}
	})

	// 16
	run("test_get_relations", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		if !ttc.DB().Features().CanIntrospectForeignKeys() {
			t.Skip("can_introspect_foreign_keys not enabled")
		}
		ctx := ttc.Ctx()
		relations, err := backend.GetRelations(ctx, ttc.DB().Introspection(), m.Article.DBTable)
		ormtest.AssertNoError(t, err)
		expected := map[string]backend.ForeignKeyTarget{
			"reporter_id":    {Table: m.Reporter.DBTable, Column: "id"},
			"response_to_id": {Table: m.Article.DBTable, Column: "id"},
		}
		if !reflect.DeepEqual(relations, expected) {
			t.Fatalf("relations = %+v, want %+v", relations, expected)
		}

		// Removing a field shouldn't disturb get_relations (#17785)
		bodyField, _ := m.Article.GetField("body")
		ed, err := migrations.NewDjangoSchemaEditor(ctx, ttc.DB(), migrations.WithRegistry(m.Registry))
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, ed.RemoveField(ctx, m.Article, bodyField))
		ormtest.AssertNoError(t, ed.Close(ctx))

		relationsAfter, err := backend.GetRelations(ctx, ttc.DB().Introspection(), m.Article.DBTable)
		ormtest.AssertNoError(t, err)

		ed2, err := migrations.NewDjangoSchemaEditor(ctx, ttc.DB(), migrations.WithRegistry(m.Registry))
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, ed2.AddField(ctx, m.Article, bodyField))
		ormtest.AssertNoError(t, ed2.Close(ctx))

		if !reflect.DeepEqual(relationsAfter, expected) {
			t.Fatalf("relations after RemoveField = %+v, want %+v", relationsAfter, expected)
		}
	})

	// 17
	run("test_get_primary_key_column", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		ctx := ttc.Ctx()
		pkCol, err := backend.GetPrimaryKeyColumn(ctx, ttc.DB().Introspection(), m.Article.DBTable)
		ormtest.AssertNoError(t, err)
		pkFKCol, err := backend.GetPrimaryKeyColumn(ctx, ttc.DB().Introspection(), m.District.DBTable)
		ormtest.AssertNoError(t, err)
		if pkCol != "id" {
			t.Fatalf("Article PK = %q, want 'id'", pkCol)
		}
		if pkFKCol != "city_id" {
			t.Fatalf("District PK = %q, want 'city_id'", pkFKCol)
		}
	})

	// 18
	run("test_get_constraints_index_types", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		constraints, err := ttc.DB().Introspection().Constraints(ttc.Ctx(), m.Article.DBTable)
		ormtest.AssertNoError(t, err)
		var index, index2 backend.ConstraintInfo
		for _, val := range constraints {
			if reflect.DeepEqual(val.Columns, []string{"headline", "pub_date"}) {
				index = val
			}
			if reflect.DeepEqual(val.Columns, []string{"headline", "response_to_id", "pub_date", "reporter_id"}) {
				index2 = val
			}
		}
		if index.Type != "idx" || index2.Type != "idx" {
			t.Fatalf("index types = (%q, %q), want ('idx', 'idx'); constraints=%+v", index.Type, index2.Type, constraints)
		}
	})

	// 19
	run("test_get_constraints_indexes_orders", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		if !ttc.DB().Features().SupportsIndexColumnOrdering() {
			t.Skip("supports_index_column_ordering not enabled")
		}
		constraints, err := ttc.DB().Introspection().Constraints(ttc.Ctx(), m.Article.DBTable)
		ormtest.AssertNoError(t, err)
		expectedCols := [][]string{
			{"headline", "pub_date"},
			{"headline", "response_to_id", "pub_date", "reporter_id"},
		}
		if ttc.DB().Features().IndexesForeignKeys() {
			expectedCols = append(expectedCols, []string{"reporter_id"}, []string{"response_to_id"})
		}
		indexesVerified := 0
		for _, val := range constraints {
			if val.Index && !(val.PrimaryKey || val.Unique) {
				matched := false
				for _, exp := range expectedCols {
					if reflect.DeepEqual(val.Columns, exp) {
						matched = true
						break
					}
				}
				if !matched {
					t.Fatalf("unexpected index columns %v (expected one of %v)", val.Columns, expectedCols)
				}
				wantOrders := make([]string, len(val.Columns))
				for i := range wantOrders {
					wantOrders[i] = "ASC"
				}
				if !reflect.DeepEqual(val.Orders, wantOrders) {
					t.Fatalf("index %s orders = %v, want %v", val.Name, val.Orders, wantOrders)
				}
				indexesVerified++
			}
		}
		if indexesVerified != len(expectedCols) {
			t.Fatalf("verified %d indexes, want %d (constraints=%+v)", indexesVerified, len(expectedCols), constraints)
		}
	})

	// 20
	run("test_get_constraints_unique_indexes_orders", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		if !ttc.DB().Features().SupportsIndexColumnOrdering() || !ttc.DB().Features().SupportsPartialIndexes() {
			t.Skip("requires index ordering and partial indexes")
		}
		constraints, err := ttc.DB().Introspection().Constraints(ttc.Ctx(), m.UniqueCond.DBTable)
		ormtest.AssertNoError(t, err)
		c, ok := constraints["cond_name_without_color_uniq"]
		if !ok {
			t.Fatalf("cond_name_without_color_uniq not found in %+v", constraints)
		}
		if !c.Unique || !reflect.DeepEqual(c.Columns, []string{"name"}) || !reflect.DeepEqual(c.Orders, []string{"ASC"}) {
			t.Fatalf("got constraint %+v", c)
		}
	})

	// 21
	run("test_get_constraints", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		assertDetails := func(
			details backend.ConstraintInfo,
			cols []string,
			pk, uniq, idx, chk bool,
			fk *backend.ForeignKeyTarget,
		) {
			t.Helper()
			if details.PrimaryKey {
				details.Unique = true
			}
			if details.Unique {
				details.Index = false
			}
			if !reflect.DeepEqual(details.Columns, cols) ||
				details.PrimaryKey != pk ||
				details.Unique != uniq ||
				details.Index != idx ||
				details.Check != chk ||
				!reflect.DeepEqual(details.ForeignKey, fk) {
				t.Fatalf("constraint %q mismatch: got %+v, want cols=%v pk=%v uniq=%v idx=%v chk=%v fk=%+v",
					details.Name, details, cols, pk, uniq, idx, chk, fk)
			}
		}

		ctx := ttc.Ctx()
		customConstraints := map[string]bool{
			"article_email_pub_date_uniq": true,
			"email_pub_date_idx":          true,
		}
		constraints, err := ttc.DB().Introspection().Constraints(ctx, m.Comment.DBTable)
		ormtest.AssertNoError(t, err)

		if ttc.DB().Features().SupportsColumnCheckConstraints() && ttc.DB().Features().CanIntrospectCheckConstraints() {
			chkCons, err := ttc.DB().Introspection().Constraints(ctx, m.CheckConstraint.DBTable)
			ormtest.AssertNoError(t, err)
			for k, v := range chkCons {
				// Avoid colliding on __primary__ / id PK name when merging
				if _, exists := constraints[k]; exists && k == "__primary__" {
					constraints[k+"_chkmodel"] = v
				} else if _, exists := constraints[k]; exists {
					constraints[k+"_chk"] = v
				} else {
					constraints[k] = v
				}
			}
			customConstraints["up_votes_gte_0_check"] = true
			assertDetails(constraints["up_votes_gte_0_check"], []string{"up_votes"}, false, false, false, true, nil)
		}

		assertDetails(constraints["article_email_pub_date_uniq"], []string{"article_id", "email", "pub_date"}, false, true, false, false, nil)
		assertDetails(constraints["email_pub_date_idx"], []string{"email", "pub_date"}, false, false, true, false, nil)

		fieldConstraints := make(map[string]bool)
		for name, details := range constraints {
			if customConstraints[name] {
				continue
			}
			switch {
			case reflect.DeepEqual(details.Columns, []string{"up_votes"}) && details.Check:
				assertDetails(details, []string{"up_votes"}, false, false, false, true, nil)
				fieldConstraints[name] = true
			case reflect.DeepEqual(details.Columns, []string{"voting_number"}) && details.Check:
				assertDetails(details, []string{"voting_number"}, false, false, false, true, nil)
				fieldConstraints[name] = true
			case reflect.DeepEqual(details.Columns, []string{"ref"}) && details.Unique:
				assertDetails(details, []string{"ref"}, false, true, false, false, nil)
				fieldConstraints[name] = true
			case reflect.DeepEqual(details.Columns, []string{"voting_number"}) && details.Unique:
				assertDetails(details, []string{"voting_number"}, false, true, false, false, nil)
				fieldConstraints[name] = true
			case reflect.DeepEqual(details.Columns, []string{"article_id"}) && details.Index:
				assertDetails(details, []string{"article_id"}, false, false, true, false, nil)
				fieldConstraints[name] = true
			case reflect.DeepEqual(details.Columns, []string{"id"}) && details.PrimaryKey:
				assertDetails(details, []string{"id"}, true, true, false, false, nil)
				fieldConstraints[name] = true
			case reflect.DeepEqual(details.Columns, []string{"article_id"}) && details.ForeignKey != nil:
				assertDetails(details, []string{"article_id"}, false, false, false, false, &backend.ForeignKeyTarget{Table: m.Article.DBTable, Column: "id"})
				fieldConstraints[name] = true
			case details.Check:
				fieldConstraints[name] = true
			}
		}

		for k := range constraints {
			if !customConstraints[k] && !fieldConstraints[k] {
				t.Fatalf("unaccounted constraint %q: %+v", k, constraints[k])
			}
		}
		for k := range customConstraints {
			if _, ok := constraints[k]; !ok {
				t.Fatalf("missing expected custom constraint %q", k)
			}
		}
	})
}
