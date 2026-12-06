package composite_pk

import (
	"context"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

type noTupleFeatures struct {
	backend.Features
}

func (noTupleFeatures) SupportsTupleLookups() bool { return false }

type noTupleBackend struct {
	backend.Backend
}

func (b *noTupleBackend) Features() backend.Features {
	return noTupleFeatures{Features: b.Backend.Features()}
}

func TestCompositePKFilter(t *testing.T) {
	suite := newCompositeSuite(t)
	runFilterSuite(t, suite, "CompositePKFilterTests", false)
	runFilterSuite(t, suite, "CompositePKFilterTupleLookupFallbackTests", true)
}

func runFilterSuite(t *testing.T, suite *ormtest.Suite, classPrefix string, forceFallback bool) {
	t.Helper()

	type filterFixture struct {
		t1, t2, t3         *Tenant
		u1, u2, u3, u4     *User
		c1, c2, c3, c4, c5 *Comment
	}

	setupFilter := func(t *testing.T, ctx context.Context, db *conn.DB) filterFixture {
		t.Helper()
		t1, err := TenantObjects(db).Create(ctx, orm.KV{})
		assertNoErr(t, err)
		t2, err := TenantObjects(db).Create(ctx, orm.KV{})
		assertNoErr(t, err)
		t3, err := TenantObjects(db).Create(ctx, orm.KV{})
		assertNoErr(t, err)
		u1, err := UserObjects(db).Create(ctx, orm.KV{"tenant": t1, "id": 1, "email": "user0001@example.com"})
		assertNoErr(t, err)
		u2, err := UserObjects(db).Create(ctx, orm.KV{"tenant": t1, "id": 2, "email": "user0002@example.com"})
		assertNoErr(t, err)
		u3, err := UserObjects(db).Create(ctx, orm.KV{"tenant": t2, "id": 3, "email": "user0003@example.com"})
		assertNoErr(t, err)
		u4, err := UserObjects(db).Create(ctx, orm.KV{"tenant": t3, "id": 4, "email": "user0004@example.com"})
		assertNoErr(t, err)
		c1, err := CommentObjects(db).Create(ctx, orm.KV{"id": 1, "user": u1})
		assertNoErr(t, err)
		c2, err := CommentObjects(db).Create(ctx, orm.KV{"id": 2, "user": u1})
		assertNoErr(t, err)
		c3, err := CommentObjects(db).Create(ctx, orm.KV{"id": 3, "user": u2})
		assertNoErr(t, err)
		c4, err := CommentObjects(db).Create(ctx, orm.KV{"id": 4, "user": u3})
		assertNoErr(t, err)
		c5, err := CommentObjects(db).Create(ctx, orm.KV{"id": 5, "user": u1})
		assertNoErr(t, err)
		return filterFixture{t1: t1, t2: t2, t3: t3, u1: u1, u2: u2, u3: u3, u4: u4, c1: c1, c2: c2, c3: c3, c4: c4, c5: c5}
	}

	runCase := func(name string, fn func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, tcAssert func(int, func()))) {
		if !forceFallback {
			suite.RunTestCase(classPrefix+"/"+name, func(t *testing.T, tc *ormtest.TestCase) {
				f := setupFilter(t, tc.Ctx(), tc.DB())
				fn(t, tc.Ctx(), tc.DB(), f, func(n int, cb func()) { ormtest.AssertNumQueries(t, tc.DB(), n, cb) })
			})
			return
		}
		suite.RunTransactionTestCase(classPrefix+"/"+name, func(t *testing.T, ttc *ormtest.TransactionTestCase) {
			if !ttc.DB().Features().SupportsTupleLookups() {
				t.Skip("backend does not support tuple lookups")
			}
			fbDB := conn.New(ttc.DB().Alias(), &noTupleBackend{Backend: ttc.DB().Backend()}, ttc.DB().SQLDB())
			f := setupFilter(t, ttc.Ctx(), fbDB)
			fn(t, ttc.Ctx(), fbDB, f, func(n int, cb func()) { ormtest.AssertNumQueries(t, fbDB, n, cb) })
		})
	}

	runCase("test_filter_and_count_user_by_pk", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		cases := []struct {
			kv    orm.KV
			count int64
		}{
			{orm.KV{"pk": f.u1.PK()}, 1},
			{orm.KV{"pk": f.u2.PK()}, 1},
			{orm.KV{"pk": f.u3.PK()}, 1},
			{orm.KV{"pk": compositePK(f.t1.ID, f.u1.ID)}, 1},
			{orm.KV{"pk": compositePK(f.t1.ID, f.u2.ID)}, 1},
			{orm.KV{"pk": compositePK(f.t2.ID, f.u3.ID)}, 1},
			{orm.KV{"pk": compositePK(f.t1.ID, f.u3.ID)}, 0},
			{orm.KV{"pk": compositePK(f.t2.ID, f.u1.ID)}, 0},
			{orm.KV{"pk": compositePK(f.t2.ID, f.u2.ID)}, 0},
		}
		for _, c := range cases {
			cnt, err := UserObjects(db).Filter(c.kv).Count(ctx)
			assertNoErr(t, err)
			if cnt != c.count {
				t.Fatalf("filter(%v) count = %d, want %d", c.kv, cnt, c.count)
			}
		}
	})

	runCase("test_rhs_pk", func(t *testing.T, ctx context.Context, db *conn.DB, _ filterFixture, _ func(int, func())) {
		_, err := CommentObjects(db).Filter(orm.KV{"text__gt": orm.F("pk")}).Count(ctx)
		assertErrContains(t, err, "CompositePrimaryKey cannot be used as a lookup value.")
	})

	runCase("test_rhs_combinable", func(t *testing.T, ctx context.Context, db *conn.DB, _ filterFixture, _ func(int, func())) {
		for _, expr := range []orm.Expression{
			orm.F("pk").Add([]any{1, 1}),
			orm.NewValue([]any{1, 1}).Add(orm.F("pk")),
		} {
			_, err := CommentObjects(db).Filter(orm.KV{"text__gt": expr}).Count(ctx)
			assertErrContains(t, err, "CombinedExpression expression does not support composite primary keys.")
		}
	})

	runCase("test_filter_comments_by_pk_gt", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		cases := []struct {
			pk   any
			want []any
		}{
			{f.c1.PK(), []any{f.c2, f.c3, f.c5, f.c4}},
			{f.c2.PK(), []any{f.c3, f.c5, f.c4}},
			{f.c3.PK(), []any{f.c5, f.c4}},
			{f.c5.PK(), []any{f.c4}},
			{f.c4.PK(), nil},
		}
		for _, c := range cases {
			got, err := CommentObjects(db).Filter(orm.KV{"pk__gt": c.pk}).OrderBy("pk").Fetch(ctx)
			assertNoErr(t, err)
			assertPKsEqual(t, got, c.want...)
		}
	})

	runCase("test_filter_comments_by_pk_gte", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		cases := []struct {
			pk   any
			want []any
		}{
			{f.c1.PK(), []any{f.c1, f.c2, f.c3, f.c5, f.c4}},
			{f.c2.PK(), []any{f.c2, f.c3, f.c5, f.c4}},
			{f.c3.PK(), []any{f.c3, f.c5, f.c4}},
			{f.c5.PK(), []any{f.c5, f.c4}},
			{f.c4.PK(), []any{f.c4}},
		}
		for _, c := range cases {
			got, err := CommentObjects(db).Filter(orm.KV{"pk__gte": c.pk}).OrderBy("pk").Fetch(ctx)
			assertNoErr(t, err)
			assertPKsEqual(t, got, c.want...)
		}
	})

	runCase("test_filter_comments_by_pk_lt", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		cases := []struct {
			pk   any
			want []any
		}{
			{f.c1.PK(), nil},
			{f.c2.PK(), []any{f.c1}},
			{f.c3.PK(), []any{f.c1, f.c2}},
			{f.c5.PK(), []any{f.c1, f.c2, f.c3}},
			{f.c4.PK(), []any{f.c1, f.c2, f.c3, f.c5}},
		}
		for _, c := range cases {
			got, err := CommentObjects(db).Filter(orm.KV{"pk__lt": c.pk}).OrderBy("pk").Fetch(ctx)
			assertNoErr(t, err)
			assertPKsEqual(t, got, c.want...)
		}
	})

	runCase("test_filter_comments_by_pk_lte", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		cases := []struct {
			pk   any
			want []any
		}{
			{f.c1.PK(), []any{f.c1}},
			{f.c2.PK(), []any{f.c1, f.c2}},
			{f.c3.PK(), []any{f.c1, f.c2, f.c3}},
			{f.c5.PK(), []any{f.c1, f.c2, f.c3, f.c5}},
			{f.c4.PK(), []any{f.c1, f.c2, f.c3, f.c5, f.c4}},
		}
		for _, c := range cases {
			got, err := CommentObjects(db).Filter(orm.KV{"pk__lte": c.pk}).OrderBy("pk").Fetch(ctx)
			assertNoErr(t, err)
			assertPKsEqual(t, got, c.want...)
		}
	})

	runCase("test_filter_comments_by_pk_in", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		cases := []struct {
			pks  []any
			want []any
		}{
			{[]any{}, nil},
			{[]any{f.c1.PK()}, []any{f.c1}},
			{[]any{f.c1.PK(), f.c2.PK()}, []any{f.c1, f.c2}},
			{[]any{f.c1.PK(), f.c2.PK(), f.c3.PK()}, []any{f.c1, f.c2, f.c3}},
			{[]any{f.c1.PK(), f.c2.PK(), f.c3.PK(), f.c4.PK()}, []any{f.c1, f.c2, f.c3, f.c4}},
			{[]any{f.c1.PK(), f.c2.PK(), f.c3.PK(), f.c4.PK(), f.c5.PK()}, []any{f.c1, f.c2, f.c3, f.c5, f.c4}},
		}
		for _, c := range cases {
			got, err := CommentObjects(db).Filter(orm.KV{"pk__in": c.pks}).OrderBy("pk").Fetch(ctx)
			assertNoErr(t, err)
			assertPKsEqual(t, got, c.want...)
		}
	})

	runCase("test_filter_comments_by_pk_in_subquery", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		g1, err := CommentObjects(db).Filter(orm.KV{"pk__in": CommentObjects(db).Filter(orm.KV{"pk": f.c1.PK()})}).Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, g1, f.c1)

		g2, err := CommentObjects(db).Filter(orm.KV{"pk__in": CommentObjects(db).Filter(orm.KV{"pk": f.c1.PK()}).ValuesQuery("tenant_id", "id")}).Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, g2, f.c1)

		f.c2.Integer = f.c1.ID
		assertNoErr(t, f.c2.Save(ctx, db))
		g3, err := CommentObjects(db).Filter(orm.KV{"pk__in": CommentObjects(db).ValuesQuery("tenant_id", "integer")}).Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, g3, f.c1)
	})

	runCase("test_filter_by_pk_in_subquery_invalid_selected_columns", func(t *testing.T, ctx context.Context, db *conn.DB, _ filterFixture, _ func(int, func())) {
		_, err := CommentObjects(db).Filter(orm.KV{"pk__in": CommentObjects(db).ValuesQuery("pk", "text")}).Fetch(ctx)
		assertErrContains(t, err, "The QuerySet value for the 'in' lookup must have 2 selected fields (received 3)")
	})

	runCase("test_filter_by_pk_in_none", func(t *testing.T, ctx context.Context, db *conn.DB, _ filterFixture, assertNumQueries func(int, func())) {
		assertNumQueries(0, func() {
			got, err := CommentObjects(db).Filter(orm.KV{"pk__in": [][]any{{nil, 1}, {1, nil}}}).Fetch(ctx)
			assertNoErr(t, err)
			if len(got) != 0 {
				t.Fatalf("expected 0 results, got %d", len(got))
			}
		})
	})

	runCase("test_filter_comments_by_user_and_order_by_pk_asc", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		got, err := CommentObjects(db).Filter(orm.KV{"user": f.u1}).OrderBy("pk").Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, got, f.c1, f.c2, f.c5)
	})

	runCase("test_filter_comments_by_user_and_order_by_pk_desc", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		got, err := CommentObjects(db).Filter(orm.KV{"user": f.u1}).OrderBy("-pk").Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, got, f.c5, f.c2, f.c1)
	})

	runCase("test_filter_comments_by_user_and_exclude_by_pk", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		got, err := CommentObjects(db).Filter(orm.KV{"user": f.u1}).Exclude(orm.KV{"pk": f.c1.PK()}).OrderBy("pk").Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, got, f.c2, f.c5)
	})

	runCase("test_filter_comments_by_user_and_contains", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		ok, err := CommentObjects(db).Filter(orm.KV{"user": f.u1}).Contains(ctx, f.c1)
		assertNoErr(t, err)
		if !ok {
			t.Fatal("expected Contains to return true")
		}
	})

	runCase("test_filter_query_does_not_mutate", func(t *testing.T, ctx context.Context, db *conn.DB, _ filterFixture, _ func(int, func())) {
		qs := UserObjects(db).Filter(orm.KV{"comments__in": CommentObjects(db).All()})
		s1, _, err := orm.NewSQLCompiler(qs.RawQuery(), db.Backend()).AsSQL(true, false)
		assertNoErr(t, err)
		s2, _, err := orm.NewSQLCompiler(qs.RawQuery(), db.Backend()).AsSQL(true, false)
		assertNoErr(t, err)
		if s1 != s2 {
			t.Fatalf("SQL mutated: %q vs %q", s1, s2)
		}
	})

	runCase("test_filter_users_by_comments_in", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		cases := []struct {
			comments []*Comment
			users    []any
		}{
			{[]*Comment{}, nil},
			{[]*Comment{f.c1}, []any{f.u1}},
			{[]*Comment{f.c1, f.c2}, []any{f.u1, f.u1}},
			{[]*Comment{f.c1, f.c2, f.c3}, []any{f.u1, f.u1, f.u2}},
			{[]*Comment{f.c1, f.c2, f.c3, f.c4}, []any{f.u1, f.u1, f.u2, f.u3}},
			{[]*Comment{f.c1, f.c2, f.c3, f.c4, f.c5}, []any{f.u1, f.u1, f.u1, f.u2, f.u3}},
		}
		for _, c := range cases {
			got, err := UserObjects(db).Filter(orm.KV{"comments__in": c.comments}).OrderBy("pk").Fetch(ctx)
			assertNoErr(t, err)
			assertPKsEqual(t, got, c.users...)
		}
	})

	runCase("test_filter_users_by_comments_lt", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		cases := []struct {
			comment *Comment
			users   []any
		}{
			{f.c1, nil},
			{f.c2, []any{f.u1}},
			{f.c3, []any{f.u1, f.u1}},
			{f.c5, []any{f.u1, f.u1, f.u2}},
			{f.c4, []any{f.u1, f.u1, f.u1, f.u2}},
		}
		for _, c := range cases {
			got, err := UserObjects(db).Filter(orm.KV{"comments__lt": c.comment}).OrderBy("pk").Fetch(ctx)
			assertNoErr(t, err)
			assertPKsEqual(t, got, c.users...)
		}
	})

	runCase("test_filter_users_by_comments_lte", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		cases := []struct {
			comment *Comment
			users   []any
		}{
			{f.c1, []any{f.u1}},
			{f.c2, []any{f.u1, f.u1}},
			{f.c3, []any{f.u1, f.u1, f.u2}},
			{f.c5, []any{f.u1, f.u1, f.u1, f.u2}},
			{f.c4, []any{f.u1, f.u1, f.u1, f.u2, f.u3}},
		}
		for _, c := range cases {
			got, err := UserObjects(db).Filter(orm.KV{"comments__lte": c.comment}).OrderBy("pk").Fetch(ctx)
			assertNoErr(t, err)
			assertPKsEqual(t, got, c.users...)
		}
	})

	runCase("test_filter_users_by_comments_gt", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		cases := []struct {
			comment *Comment
			users   []any
		}{
			{f.c1, []any{f.u1, f.u1, f.u2, f.u3}},
			{f.c2, []any{f.u1, f.u2, f.u3}},
			{f.c3, []any{f.u1, f.u3}},
			{f.c5, []any{f.u3}},
			{f.c4, nil},
		}
		for _, c := range cases {
			got, err := UserObjects(db).Filter(orm.KV{"comments__gt": c.comment}).OrderBy("pk").Fetch(ctx)
			assertNoErr(t, err)
			assertPKsEqual(t, got, c.users...)
		}
	})

	runCase("test_filter_users_by_comments_gte", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		cases := []struct {
			comment *Comment
			users   []any
		}{
			{f.c1, []any{f.u1, f.u1, f.u1, f.u2, f.u3}},
			{f.c2, []any{f.u1, f.u1, f.u2, f.u3}},
			{f.c3, []any{f.u1, f.u2, f.u3}},
			{f.c5, []any{f.u1, f.u3}},
			{f.c4, []any{f.u3}},
		}
		for _, c := range cases {
			got, err := UserObjects(db).Filter(orm.KV{"comments__gte": c.comment}).OrderBy("pk").Fetch(ctx)
			assertNoErr(t, err)
			assertPKsEqual(t, got, c.users...)
		}
	})

	runCase("test_filter_users_by_comments_exact", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		cases := []struct {
			comment *Comment
			users   []any
		}{
			{f.c1, []any{f.u1}},
			{f.c2, []any{f.u1}},
			{f.c3, []any{f.u2}},
			{f.c5, []any{f.u1}},
			{f.c4, []any{f.u3}},
		}
		for _, c := range cases {
			got, err := UserObjects(db).Filter(orm.KV{"comments": c.comment}).OrderBy("pk").Fetch(ctx)
			assertNoErr(t, err)
			assertPKsEqual(t, got, c.users...)
		}
	})

	runCase("test_filter_users_by_comments_isnull", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		gTrue, err := UserObjects(db).Filter(orm.KV{"comments__isnull": true}).OrderBy("pk").Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, gTrue, f.u4)

		gFalse, err := UserObjects(db).Filter(orm.KV{"comments__isnull": false}).OrderBy("pk").Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, gFalse, f.u1, f.u1, f.u1, f.u2, f.u3)
	})

	runCase("test_filter_comments_by_pk_isnull", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		gTrue, err := CommentObjects(db).Filter(orm.KV{"pk__isnull": true}).OrderBy("pk").Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, gTrue)

		gFalse, err := CommentObjects(db).Filter(orm.KV{"pk__isnull": false}).OrderBy("pk").Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, gFalse, f.c1, f.c2, f.c3, f.c5, f.c4)
	})

	runCase("test_filter_users_by_comments_subquery", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		subq := CommentObjects(db).Filter(orm.KV{"id": 3}).Only("pk")
		got, err := UserObjects(db).Filter(orm.KV{"comments__in": subq}).Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, got, f.u2)
	})

	runCase("test_cannot_cast_pk", func(t *testing.T, ctx context.Context, db *conn.DB, _ filterFixture, _ func(int, func())) {
		_, err := CommentObjects(db).Filter(orm.KV{"text__gt": orm.Cast(orm.F("pk"), orm.NewTextField("text"))}).Count(ctx)
		assertErrContains(t, err, "Cast expression does not support composite primary keys.")
	})

	runCase("test_explicit_subquery", func(t *testing.T, ctx context.Context, db *conn.DB, _ filterFixture, _ func(int, func())) {
		sub := orm.NewSubquery(UserObjects(db).ValuesQuery("pk").RawQuery())
		cntU, err := UserObjects(db).Filter(orm.KV{"pk__in": sub}).Count(ctx)
		assertNoErr(t, err)
		if cntU != 4 {
			t.Fatalf("User count = %d, want 4", cntU)
		}
		cntC, err := CommentObjects(db).Filter(orm.KV{"user__in": sub}).Count(ctx)
		assertNoErr(t, err)
		if cntC != 5 {
			t.Fatalf("Comment count = %d, want 5", cntC)
		}
	})

	runCase("test_filter_case_when", func(t *testing.T, ctx context.Context, db *conn.DB, _ filterFixture, _ func(int, func())) {
		_, err := CommentObjects(db).Filter(orm.KV{"text": orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"text": ""}, orm.F("pk"))}, nil, nil)}).Fetch(ctx)
		assertErrContains(t, err, "When expression does not support composite primary keys.")

		_, err = CommentObjects(db).Filter(orm.KV{"text": orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"text": ""}, orm.NewValue("text"))}, orm.F("pk"), nil)}).Fetch(ctx)
		assertErrContains(t, err, "Case expression does not support composite primary keys.")
	})

	runCase("test_outer_ref_pk", func(t *testing.T, ctx context.Context, db *conn.DB, _ filterFixture, _ func(int, func())) {
		sub := orm.NewSubquery(CommentObjects(db).Filter(orm.KV{"pk": orm.OuterRef("pk")}).ValuesQuery("id").RawQuery())
		for _, tcItem := range []struct {
			lookup string
			want   int64
		}{
			{"", 5},
			{"__gt", 0},
			{"__gte", 5},
			{"__lt", 0},
			{"__lte", 5},
		} {
			cnt, err := CommentObjects(db).Filter(orm.KV{"id" + tcItem.lookup: sub}).Count(ctx)
			assertNoErr(t, err)
			if cnt != tcItem.want {
				t.Fatalf("id%s count = %d, want %d", tcItem.lookup, cnt, tcItem.want)
			}
		}
	})

	runCase("test_unsupported_rhs", func(t *testing.T, ctx context.Context, db *conn.DB, _ filterFixture, _ func(int, func())) {
		pkExpr := orm.Exact(orm.F("tenant_id"), 1)
		_, err := CommentObjects(db).Filter(orm.KV{"pk": pkExpr}).Fetch(ctx)
		assertErrContains(t, err, `'exact' subquery lookup of 'pk' only supports OuterRef and QuerySet objects (received "Exact")`)
	})

	runCase("test_filter_comments_by_pk_exact_subquery", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		if db.Backend().Vendor() == "mysql" {
			t.Skip("backend does not allow sliced subqueries with IN")
		}
		g1, err := CommentObjects(db).Filter(orm.KV{"pk": CommentObjects(db).Filter(orm.KV{"pk": f.c1.PK()}).Limit(1)}).Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, g1, f.c1)

		g2, err := CommentObjects(db).Filter(orm.KV{"pk__in": CommentObjects(db).Filter(orm.KV{"pk": f.c1.PK()}).ValuesQuery("tenant_id", "id").Limit(1)}).Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, g2, f.c1)

		f.c2.Integer = f.c1.ID
		assertNoErr(t, f.c2.Save(ctx, db))
		g3, err := CommentObjects(db).Filter(orm.KV{"pk__in": CommentObjects(db).ValuesQuery("tenant_id", "integer")}).Limit(1).Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, g3, f.c1)
	})

	runCase("test_outer_ref_not_composite_pk", func(t *testing.T, ctx context.Context, db *conn.DB, _ filterFixture, _ func(int, func())) {
		sub := orm.NewSubquery(CommentObjects(db).Filter(orm.KV{"pk": orm.OuterRef("id")}).ValuesQuery("id").RawQuery())
		_, err := CommentObjects(db).Filter(orm.KV{"id": sub}).Count(ctx)
		assertErrContains(t, err, "Composite field lookups only work with composite expressions.")
	})

	runCase("test_outer_ref_in_filtered_relation", func(t *testing.T, ctx context.Context, db *conn.DB, _ filterFixture, _ func(int, func())) {
		_, err := TenantObjects(db).Annotate(map[string]orm.Expression{
			"filtered_tokens": orm.NewFilteredRelation("tokens", orm.Q(orm.KV{"tokens__pk__gte": orm.OuterRef("tokens")})),
		}).Filter(orm.KV{"filtered_tokens": compositePK(1, 1)}).Fetch(ctx)
		assertErrContains(t, err, "This queryset contains a reference to an outer query and may only be used in a subquery.")
	})

	runCase("test_filter_by_tuple_containing_expression", func(t *testing.T, ctx context.Context, db *conn.DB, f filterFixture, _ func(int, func())) {
		pkLookup := []any{f.c1.TenantID, orm.NewValue(f.c1.ID).Add(1).Sub(1)}
		for _, kv := range []orm.KV{
			{"pk": pkLookup},
			{"pk__in": [][]any{pkLookup}},
		} {
			got, err := CommentObjects(db).Filter(kv).Get(ctx)
			assertNoErr(t, err)
			if !orm.Equal(got, f.c1) {
				t.Fatalf("filter(%v) got %v, want %v", kv, got.PK(), f.c1.PK())
			}
		}
	})

	_ = strings.Contains
}
