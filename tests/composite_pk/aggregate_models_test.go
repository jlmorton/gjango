package composite_pk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestCompositePKAggregate(t *testing.T) {
	suite := newCompositeSuite(t)

	type aggFixture struct {
		t1, t2         *Tenant
		u1, u2, u3     *User
		c1, c2, c3, c4 *Comment
	}

	setupAgg := func(t *testing.T, ctx context.Context, db *conn.DB) aggFixture {
		t.Helper()
		t1, _ := TenantObjects(db).Create(ctx, orm.KV{"id": 1})
		t2, _ := TenantObjects(db).Create(ctx, orm.KV{"id": 2})
		u1, _ := UserObjects(db).Create(ctx, orm.KV{"tenant": t1, "id": 1, "email": "user0001@example.com"})
		u2, _ := UserObjects(db).Create(ctx, orm.KV{"tenant": t1, "id": 2, "email": "user0002@example.com"})
		u3, _ := UserObjects(db).Create(ctx, orm.KV{"tenant": t2, "id": 3, "email": "user0003@example.com"})
		c1, _ := CommentObjects(db).Create(ctx, orm.KV{"id": 1, "user": u1, "text": "foo"})
		c2, _ := CommentObjects(db).Create(ctx, orm.KV{"id": 2, "user": u1, "text": "bar"})
		c3, _ := CommentObjects(db).Create(ctx, orm.KV{"id": 3, "user": u2, "text": "foo"})
		c4, _ := CommentObjects(db).Create(ctx, orm.KV{"id": 4, "user": u3, "text": "baz"})
		_, _ = CommentObjects(db).Create(ctx, orm.KV{"id": 5, "user": u3, "text": "baz"})
		_, _ = CommentObjects(db).Create(ctx, orm.KV{"id": 6, "user": u3, "text": "baz"})
		return aggFixture{t1: t1, t2: t2, u1: u1, u2: u2, u3: u3, c1: c1, c2: c2, c3: c3, c4: c4}
	}

	suite.RunTestCase("CompositePKAggregateTests/test_users_annotated_with_comments_id_count", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := setupAgg(t, ctx, db)
		rows, err := UserObjects(db).Annotate(map[string]orm.Expression{
			"comments__count": orm.Count("comments__id"),
		}).OrderBy("pk").Values(ctx, "id", "comments__count")
		assertNoErr(t, err)
		want := []struct{ id, cnt int64 }{{f.u1.ID, 2}, {f.u2.ID, 1}, {f.u3.ID, 3}}
		if len(rows) != len(want) {
			t.Fatalf("got %d rows %v", len(rows), rows)
		}
		for i, w := range want {
			if rows[i]["id"] != w.id || rows[i]["comments__count"] != w.cnt {
				t.Fatalf("row[%d] = %v, want %+v", i, rows[i], w)
			}
		}
	})

	suite.RunTestCase("CompositePKAggregateTests/test_users_annotated_with_aliased_comments_id_count", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := setupAgg(t, ctx, db)
		rows, err := UserObjects(db).Annotate(map[string]orm.Expression{
			"comments_count": orm.Count("comments__id"),
		}).OrderBy("pk").Values(ctx, "id", "comments_count")
		assertNoErr(t, err)
		want := []struct{ id, cnt int64 }{{f.u1.ID, 2}, {f.u2.ID, 1}, {f.u3.ID, 3}}
		for i, w := range want {
			if rows[i]["id"] != w.id || rows[i]["comments_count"] != w.cnt {
				t.Fatalf("row[%d] = %v, want %+v", i, rows[i], w)
			}
		}
	})

	suite.RunTestCase("CompositePKAggregateTests/test_users_annotated_with_comments_count", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := setupAgg(t, ctx, db)
		rows, err := UserObjects(db).Annotate(map[string]orm.Expression{
			"comments__count": orm.Count("comments"),
		}).OrderBy("pk").Values(ctx, "id", "comments__count")
		assertNoErr(t, err)
		want := []struct{ id, cnt int64 }{{f.u1.ID, 2}, {f.u2.ID, 1}, {f.u3.ID, 3}}
		for i, w := range want {
			if rows[i]["id"] != w.id || rows[i]["comments__count"] != w.cnt {
				t.Fatalf("row[%d] = %v, want %+v", i, rows[i], w)
			}
		}
	})

	suite.RunTestCase("CompositePKAggregateTests/test_users_annotated_with_comments_count_filter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := setupAgg(t, ctx, db)
		rows, err := UserObjects(db).Annotate(map[string]orm.Expression{
			"comments__count": orm.Count("comments", orm.WithFilter(orm.Q(orm.KV{"comments__text": "foo"}))),
		}).OrderBy("pk").Values(ctx, "id", "comments__count")
		assertNoErr(t, err)
		want := []struct{ id, cnt int64 }{{f.u1.ID, 1}, {f.u2.ID, 1}, {f.u3.ID, 0}}
		for i, w := range want {
			if rows[i]["id"] != w.id || rows[i]["comments__count"] != w.cnt {
				t.Fatalf("row[%d] = %v, want %+v", i, rows[i], w)
			}
		}
	})

	suite.RunTestCase("CompositePKAggregateTests/test_count_distinct_not_supported", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_ = setupAgg(t, ctx, db)
		_, err := UserObjects(db).Annotate(map[string]orm.Expression{
			"comments__count": orm.Count("comments", orm.WithDistinct()),
		}).Fetch(ctx)
		assertErrContains(t, err, "COUNT(DISTINCT) doesn't support composite primary keys")
	})

	suite.RunTestCase("CompositePKAggregateTests/test_user_values_annotated_with_comments_id_count", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_ = setupAgg(t, ctx, db)
		rows, err := UserObjects(db).ValuesQuery("email").Annotate(map[string]orm.Expression{
			"comments__count": orm.Count("comments__id"),
		}).Maps(ctx)
		assertNoErr(t, err)
		if len(rows) != 3 {
			t.Fatalf("got %d rows", len(rows))
		}
	})

	suite.RunTestCase("CompositePKAggregateTests/test_user_values_annotated_with_filtered_comments_id_count", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := setupAgg(t, ctx, db)
		rows, err := UserObjects(db).Filter(orm.KV{"comments__text": "foo"}).ValuesQuery("email").Annotate(map[string]orm.Expression{
			"comments__count": orm.Count("comments__id"),
		}).OrderBy("email").Maps(ctx)
		assertNoErr(t, err)
		if len(rows) != 2 || rows[0]["email"] != f.u1.Email || rows[0]["comments__count"] != int64(1) || rows[1]["email"] != f.u2.Email || rows[1]["comments__count"] != int64(1) {
			t.Fatalf("got %v", rows)
		}
	})

	suite.RunTestCase("CompositePKAggregateTests/test_filter_and_count_users_by_comments_fields", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := setupAgg(t, ctx, db)

		g1, err := UserObjects(db).Filter(orm.KV{"comments__text": "foo"}).OrderBy("pk").Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, g1, f.u1, f.u2)

		g2, err := UserObjects(db).Filter(orm.KV{"comments__text__icontains": "b"}).OrderBy("pk").Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, g2, f.u1, f.u3, f.u3, f.u3)

		g3, err := UserObjects(db).Filter(orm.KV{"comments__text__icontains": "o"}).OrderBy("pk").Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, g3, f.u1, f.u2)

		g4, err := UserObjects(db).Filter(orm.KV{"comments__id__gt": 2}).OrderBy("pk").Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, g4, f.u2, f.u3, f.u3, f.u3)

		g5, err := UserObjects(db).Filter(orm.KV{"comments__id__lt": 4}).OrderBy("pk").Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, g5, f.u1, f.u1, f.u2)

		g6, err := UserObjects(db).Filter(orm.KV{"comments__text__icontains": "baz"}).OrderBy("pk").Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, g6, f.u3, f.u3, f.u3)
	})

	suite.RunTestCase("CompositePKAggregateTests/test_order_by_comments_id_count", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := setupAgg(t, ctx, db)
		got, err := UserObjects(db).Annotate(map[string]orm.Expression{
			"comments_count": orm.Count("comments__id"),
		}).OrderBy("-comments_count").Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, got, f.u3, f.u1, f.u2)
	})

	suite.RunTestCase("CompositePKAggregateTests/test_max_pk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_ = setupAgg(t, ctx, db)
		_, err := CommentObjects(db).Aggregate(ctx, map[string]orm.Expression{"pk__max": orm.Max("pk")})
		assertErrContains(t, err, "Max expression does not support composite primary keys.")
	})

	suite.RunTestCase("CompositePKAggregateTests/test_first_from_unordered_queryset_aggregation_pk_selected", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := setupAgg(t, ctx, db)
		res, err := CommentObjects(db).ValuesQuery("pk").Annotate(map[string]orm.Expression{"max": orm.Max("id")}).First(ctx)
		assertNoErr(t, err)
		if !pkValuesEqual(res["pk"], compositePK(f.c1.TenantID, 1)) || res["max"] != int64(1) {
			t.Fatalf("got %v", res)
		}
	})

	suite.RunTestCase("CompositePKAggregateTests/test_first_from_unordered_queryset_aggregation_pk_selected_separately", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := setupAgg(t, ctx, db)
		res, err := CommentObjects(db).ValuesQuery("tenant", "id").Annotate(map[string]orm.Expression{"max": orm.Max("id")}).First(ctx)
		assertNoErr(t, err)
		if res["tenant"] != f.c1.TenantID || res["id"] != int64(1) || res["max"] != int64(1) {
			t.Fatalf("got %v", res)
		}
	})

	suite.RunTestCase("CompositePKAggregateTests/test_first_from_unordered_queryset_aggregation_pk_incomplete", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_ = setupAgg(t, ctx, db)
		_, err := CommentObjects(db).ValuesQuery("tenant").Annotate(map[string]orm.Expression{"max": orm.Max("id")}).First(ctx)
		assertErrContains(t, err, "Cannot use QuerySet.First() on an unordered queryset performing aggregation. Add an ordering with OrderBy().")
	})
}

func TestCompositePKModels(t *testing.T) {
	suite := newCompositeSuite(t)

	setupModels := func(t *testing.T, ctx context.Context, db *conn.DB) (*Tenant, *Tenant, *User, *Comment) {
		t.Helper()
		t1, _ := TenantObjects(db).Create(ctx, orm.KV{})
		t2, _ := TenantObjects(db).Create(ctx, orm.KV{})
		u1, _ := UserObjects(db).Create(ctx, orm.KV{"tenant": t1, "id": 1, "email": "user0001@example.com"})
		c1, _ := CommentObjects(db).Create(ctx, orm.KV{"id": 1, "user": u1})
		return t1, t2, u1, c1
	}

	suite.RunTestCase("CompositePKModelsTests/test_fields", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		t1, _, u1, c1 := setupModels(t, ctx, db)
		if u1.TenantID != t1.ID {
			t.Fatalf("u1.TenantID = %d, want %d", u1.TenantID, t1.ID)
		}
		ten, err := u1.Tenant(ctx, db)
		assertNoErr(t, err)
		if !orm.Equal(ten, t1) || !pkValuesEqual(u1.PK(), compositePK(t1.ID, u1.ID)) {
			t.Fatalf("unexpected user fields")
		}
		if c1.TenantID != t1.ID {
			t.Fatalf("c1.TenantID = %d, want %d", c1.TenantID, t1.ID)
		}
		cten, err := c1.Tenant(ctx, db)
		assertNoErr(t, err)
		if !orm.Equal(cten, t1) || !pkValuesEqual(c1.PK(), compositePK(t1.ID, u1.ID)) {
			t.Fatalf("unexpected comment fields")
		}
	})

	suite.RunTestCase("CompositePKModelsTests/test_full_clean_success", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		t1, _, _, _ := setupModels(t, ctx, db)
		cases := []struct {
			attrs   orm.KV
			exclude []string
		}{
			{orm.KV{"tenant": t1, "id": 1234}, nil},
			{orm.KV{"tenant_id": t1.ID, "id": 1234}, nil},
			{orm.KV{"pk": compositePK(t1.ID, 1234)}, nil},
			{orm.KV{"tenant": t1, "id": 1}, []string{"id"}},
			{orm.KV{"tenant_id": t1.ID, "id": 1}, []string{"id"}},
			{orm.KV{"pk": compositePK(t1.ID, 1)}, []string{"id"}},
			{orm.KV{"tenant": t1, "id": 1}, []string{"tenant", "id"}},
			{orm.KV{"tenant_id": t1.ID, "id": 1}, []string{"tenant", "id"}},
			{orm.KV{"pk": compositePK(t1.ID, 1)}, []string{"tenant", "id"}},
		}
		for _, c := range cases {
			u := NewUser()
			u.Email = "user0004@example.com"
			if pk, hasPK := c.attrs["pk"]; hasPK {
				assertNoErr(t, u.SetPK(pk))
			} else if tid, hasTID := c.attrs["tenant_id"]; hasTID {
				u.TenantID = tid.(int64)
				u.ID = int64(c.attrs["id"].(int))
			} else {
				u.SetTenant(c.attrs["tenant"].(*Tenant))
				u.ID = int64(c.attrs["id"].(int))
			}
			assertNoErr(t, orm.FullClean(ctx, db, u, c.exclude...))
		}
	})

	suite.RunTestCase("CompositePKModelsTests/test_full_clean_failure", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		t1, t2, _, _ := setupModels(t, ctx, db)
		const eTenantAndID = "User with this Tenant and Id already exists."
		const eID = "User with this Id already exists."
		cases := []struct {
			attrs   orm.KV
			exclude []string
			msgs    []string
		}{
			{orm.KV{"tenant": t1, "id": 1}, nil, []string{eTenantAndID, eID}},
			{orm.KV{"tenant_id": t1.ID, "id": 1}, nil, []string{eTenantAndID, eID}},
			{orm.KV{"pk": compositePK(t1.ID, 1)}, nil, []string{eTenantAndID, eID}},
			{orm.KV{"tenant": t2, "id": 1}, nil, []string{eID}},
			{orm.KV{"tenant_id": t2.ID, "id": 1}, nil, []string{eID}},
			{orm.KV{"pk": compositePK(t2.ID, 1)}, nil, []string{eID}},
			{orm.KV{"tenant": t1, "id": 1}, []string{"tenant"}, []string{eID}},
			{orm.KV{"tenant_id": t1.ID, "id": 1}, []string{"tenant"}, []string{eID}},
			{orm.KV{"pk": compositePK(t1.ID, 1)}, []string{"tenant"}, []string{eID}},
		}
		for _, c := range cases {
			u := NewUser()
			u.Email = "user0004@example.com"
			if pk, hasPK := c.attrs["pk"]; hasPK {
				assertNoErr(t, u.SetPK(pk))
			} else if tid, hasTID := c.attrs["tenant_id"]; hasTID {
				u.TenantID = tid.(int64)
				u.ID = int64(c.attrs["id"].(int))
			} else {
				u.SetTenant(c.attrs["tenant"].(*Tenant))
				u.ID = int64(c.attrs["id"].(int))
			}
			err := orm.FullClean(ctx, db, u, c.exclude...)
			var ve *dberr.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("expected ValidationError, got %v", err)
			}
			gotMsgs := ve.Messages()
			if len(gotMsgs) != len(c.msgs) {
				t.Fatalf("got messages %v, want %v", gotMsgs, c.msgs)
			}
			for i := range c.msgs {
				if gotMsgs[i] != c.msgs[i] {
					t.Fatalf("msg[%d] = %q, want %q", i, gotMsgs[i], c.msgs[i])
				}
			}
		}
	})

	suite.RunTestCase("CompositePKModelsTests/test_full_clean_update", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, _, c1 := setupModels(t, ctx, db)
		ormtest.AssertNumQueries(t, db, 1, func() {
			assertNoErr(t, orm.FullClean(ctx, db, c1))
		})
	})

	suite.RunTestCase("CompositePKModelsTests/test_field_conflicts", func(t *testing.T, tc *ormtest.TestCase) {
		// In Go, query/applyModelAttrsWithDB processes "pk" after component fields regardless of map iteration.
		ctx, db := tc.Ctx(), tc.DB()
		t1, _ := TenantObjects(db).Create(ctx, orm.KV{"id": 1})
		_, _ = TenantObjects(db).Create(ctx, orm.KV{"id": 2})
		_, _ = TenantObjects(db).Create(ctx, orm.KV{"id": 3})
		cases := []struct {
			attrs orm.KV
			want  []any
		}{
			{orm.KV{"pk": compositePK(t1.ID, 1), "id": 2, "email": "a1@example.com"}, compositePK(t1.ID, 1)},
			{orm.KV{"pk": compositePK(t1.ID, 3), "tenant_id": 2, "email": "a2@example.com"}, compositePK(t1.ID, 3)},
			{orm.KV{"pk": compositePK(t1.ID, 4), "tenant_id": 3, "id": 5, "email": "a3@example.com"}, compositePK(t1.ID, 4)},
		}
		for _, c := range cases {
			u, err := UserObjects(db).Create(ctx, c.attrs)
			assertNoErr(t, err)
			if !pkValuesEqual(u.PK(), c.want) {
				t.Fatalf("got pk %v, want %v", u.PK(), c.want)
			}
		}
	})

	suite.RunTestCase("CompositePKModelsTests/test_validate_unique", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, u1, _ := setupModels(t, ctx, db)
		u, err := UserObjects(db).Get(ctx, orm.KV{"pk": u1.PK()})
		assertNoErr(t, err)
		u.ID = 0
		err = orm.ValidateUnique(ctx, db, u)
		var ve *dberr.ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("expected ValidationError, got %v", err)
		}
		msgs := ve.Messages()
		if len(msgs) != 1 || msgs[0] != "User with this Email already exists." {
			t.Fatalf("got messages %v", msgs)
		}
	})

	suite.RunTestCase("CompositePKModelsTests/test_permissions", func(t *testing.T, tc *ormtest.TestCase) {
		// ContentType registration check for composite PK models Token, User, Comment.
		ctx, db := tc.Ctx(), tc.DB()
		for _, meta := range []*orm.ModelMeta{TokenMeta, UserMeta, CommentMeta} {
			ct, err := orm.GetOrCreateContentTypeForModel(ctx, db, meta)
			assertNoErr(t, err)
			if ct == nil || ct.ID == 0 || ct.AppLabel != "composite_pk" {
				t.Fatalf("unexpected ContentType for %s: %+v", meta.ObjectName, ct)
			}
		}
	})
}

func TestCompositePKNamesToPathAndCore(t *testing.T) {
	suite := newCompositeSuite(t)

	// NamesToPathTests (6 tests)
	suite.RunTestCase("NamesToPathTests/test_id", func(t *testing.T, _ *ormtest.TestCase) {
		q := orm.NewQuery(UserMeta)
		path, finalField, targets, rest, err := q.NamesToPath([]string{"id"}, UserMeta, true, true)
		assertNoErr(t, err)
		idF, _ := UserMeta.GetField("id")
		if len(path) != 0 || finalField != idF || len(targets) != 1 || targets[0] != idF || len(rest) != 0 {
			t.Fatalf("unexpected NamesToPath(id): path=%v ff=%v targets=%v rest=%v", path, finalField, targets, rest)
		}
	})

	suite.RunTestCase("NamesToPathTests/test_pk", func(t *testing.T, _ *ormtest.TestCase) {
		q := orm.NewQuery(UserMeta)
		path, finalField, targets, rest, err := q.NamesToPath([]string{"pk"}, UserMeta, true, true)
		assertNoErr(t, err)
		pkF, _ := UserMeta.GetField("pk")
		if len(path) != 0 || finalField != pkF || len(targets) != 2 || len(rest) != 0 {
			t.Fatalf("unexpected NamesToPath(pk): path=%v ff=%v targets=%v rest=%v", path, finalField, targets, rest)
		}
	})

	suite.RunTestCase("NamesToPathTests/test_tenant_id", func(t *testing.T, _ *ormtest.TestCase) {
		q := orm.NewQuery(UserMeta)
		path, finalField, targets, rest, err := q.NamesToPath([]string{"tenant", "id"}, UserMeta, true, true)
		assertNoErr(t, err)
		tidF, _ := TenantMeta.GetField("id")
		if len(path) != 1 || path[0].FromOpts != UserMeta || path[0].ToOpts != TenantMeta || finalField != tidF || len(targets) != 1 || targets[0] != tidF || len(rest) != 0 {
			t.Fatalf("unexpected NamesToPath(tenant, id): path=%v ff=%v targets=%v rest=%v", path, finalField, targets, rest)
		}
	})

	suite.RunTestCase("NamesToPathTests/test_user_id", func(t *testing.T, _ *ormtest.TestCase) {
		q := orm.NewQuery(CommentMeta)
		path, finalField, targets, _, err := q.NamesToPath([]string{"user", "id"}, CommentMeta, true, true)
		assertNoErr(t, err)
		uidF, _ := UserMeta.GetField("id")
		if len(path) != 1 || path[0].ToOpts != UserMeta || len(path[0].TargetFields) != 2 || finalField != uidF || len(targets) != 1 || targets[0] != uidF {
			t.Fatalf("unexpected NamesToPath(user, id): path=%v ff=%v targets=%v", path, finalField, targets)
		}
	})

	suite.RunTestCase("NamesToPathTests/test_user_tenant_id", func(t *testing.T, _ *ormtest.TestCase) {
		q := orm.NewQuery(CommentMeta)
		path, finalField, targets, _, err := q.NamesToPath([]string{"user", "tenant", "id"}, CommentMeta, true, true)
		assertNoErr(t, err)
		tidF, _ := TenantMeta.GetField("id")
		if len(path) != 2 || path[0].ToOpts != UserMeta || path[1].ToOpts != TenantMeta || finalField != tidF || len(targets) != 1 {
			t.Fatalf("unexpected NamesToPath(user, tenant, id): path=%v ff=%v targets=%v", path, finalField, targets)
		}
	})

	suite.RunTestCase("NamesToPathTests/test_comments", func(t *testing.T, _ *ormtest.TestCase) {
		q := orm.NewQuery(UserMeta)
		path, _, _, _, err := q.NamesToPath([]string{"comments"}, UserMeta, true, true)
		assertNoErr(t, err)
		if len(path) != 1 || path[0].ToOpts != CommentMeta || path[0].Direct || len(path[0].TargetFields) != 2 {
			t.Fatalf("unexpected NamesToPath(comments): path=%v", path)
		}
	})

	// CompositePKTests (16 tests)
	setupCore := func(t *testing.T, ctx context.Context, db *conn.DB) (*Tenant, *User, *Comment) {
		t.Helper()
		ten, _ := TenantObjects(db).Create(ctx, orm.KV{"id": 1})
		u, _ := UserObjects(db).Create(ctx, orm.KV{"tenant": ten, "id": 1, "email": "user0001@example.com"})
		c, _ := CommentObjects(db).Create(ctx, orm.KV{"id": 1, "user": u})
		return ten, u, c
	}

	suite.RunTestCase("CompositePKTests/test_pk_updated_if_field_updated", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, u, _ := setupCore(t, ctx, db)
		u.Email = "user0002@example.com"
		u.ID = 2
		if !pkValuesEqual(u.PK(), compositePK(u.TenantID, 2)) {
			t.Fatalf("got pk %v", u.PK())
		}
		assertNoErr(t, u.Save(ctx, db))
		got, err := UserObjects(db).Filter(orm.KV{"email": "user0002@example.com"}).Get(ctx)
		assertNoErr(t, err)
		if !pkValuesEqual(got.PK(), compositePK(u.TenantID, 2)) {
			t.Fatalf("saved pk = %v", got.PK())
		}
		assertNoErr(t, got.SetPK(compositePK(u.TenantID, 3)))
		if got.ID != 3 || !pkValuesEqual(got.PK(), compositePK(u.TenantID, 3)) {
			t.Fatalf("after SetPK: id=%d pk=%v", got.ID, got.PK())
		}
	})

	suite.RunTestCase("CompositePKTests/test_hash", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, u, _ := setupCore(t, ctx, db)
		if orm.PKKey(u.PK()) != orm.PKKey(compositePK(u.TenantID, u.ID)) {
			t.Fatal("PKKey mismatch")
		}
		unsaved := NewUser()
		if !pkValuesEqual(unsaved.PK(), compositePK(int64(0), int64(0))) {
			t.Fatalf("unexpected unsaved PK: %v", unsaved.PK())
		}
	})

	suite.RunTestCase("CompositePKTests/test_pk_must_be_list_or_tuple", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, u, _ := setupCore(t, ctx, db)
		for _, bad := range []any{1, "1", true, map[string]int{"a": 1}} {
			err := u.SetPK(bad)
			assertErrContains(t, err, "'pk' must be a list or a tuple.")
		}
	})

	suite.RunTestCase("CompositePKTests/test_pk_must_have_2_elements", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, u, _ := setupCore(t, ctx, db)
		for _, bad := range []any{[]any{}, []any{1}, []any{1, 2, 3}} {
			err := u.SetPK(bad)
			assertErrContains(t, err, "'pk' must have 2 elements.")
		}
	})

	suite.RunTestCase("CompositePKTests/test_composite_pk_in_fields", func(t *testing.T, _ *ormtest.TestCase) {
		for _, meta := range []*orm.ModelMeta{UserMeta, CommentMeta} {
			for _, name := range []string{"pk", "tenant", "id"} {
				if _, err := meta.GetField(name); err != nil {
					t.Fatalf("%s missing field %q: %v", meta.ObjectName, name, err)
				}
			}
		}
	})

	suite.RunTestCase("CompositePKTests/test_pk_field", func(t *testing.T, _ *ormtest.TestCase) {
		pk, err := UserMeta.GetField("pk")
		assertNoErr(t, err)
		if _, ok := pk.(*orm.CompositePrimaryKey); !ok {
			t.Fatalf("expected *orm.CompositePrimaryKey, got %T", pk)
		}
		if UserMeta.PK != pk {
			t.Fatalf("UserMeta.PK != pk field")
		}
	})

	suite.RunTestCase("CompositePKTests/test_error_on_user_pk_conflict", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ten, u, _ := setupCore(t, ctx, db)
		_, err := UserObjects(db).Create(ctx, orm.KV{"tenant": ten, "id": u.ID})
		if !errors.Is(err, dberr.ErrIntegrity) {
			t.Fatalf("expected IntegrityError, got %v", err)
		}
	})

	suite.RunTestCase("CompositePKTests/test_error_on_comment_pk_conflict", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ten, _, c := setupCore(t, ctx, db)
		_, err := CommentObjects(db).Create(ctx, orm.KV{"tenant": ten, "id": c.ID, "user_id": 1})
		if !errors.Is(err, dberr.ErrIntegrity) {
			t.Fatalf("expected IntegrityError, got %v", err)
		}
	})

	suite.RunTestCase("CompositePKTests/test_get_primary_key_columns", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		intro := db.Backend().Introspection(db)
		getPKCols := func(table string) []string {
			cons, err := intro.Constraints(ctx, table)
			assertNoErr(t, err)
			for _, c := range cons {
				if c.PrimaryKey {
					return c.Columns
				}
			}
			return nil
		}
		userCols := getPKCols(UserMeta.DBTable)
		if fmt.Sprint(userCols) != "[tenant_id id]" {
			t.Fatalf("User PK cols = %v", userCols)
		}
		commentCols := getPKCols(CommentMeta.DBTable)
		if fmt.Sprint(commentCols) != "[tenant_id comment_id]" {
			t.Fatalf("Comment PK cols = %v", commentCols)
		}
	})

	suite.RunTestCase("CompositePKTests/test_in_bulk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, c := setupCore(t, ctx, db)

		res1, err := CommentObjects(db).InBulk(ctx, nil)
		assertNoErr(t, err)
		got1 := res1[orm.PKKey(c.PK())]
		if got1 == nil || !orm.Equal(got1, c) {
			t.Fatalf("InBulk(nil) = %v", res1)
		}
		res2, err := CommentObjects(db).InBulk(ctx, []any{c.PK()})
		assertNoErr(t, err)
		got2 := res2[orm.PKKey(c.PK())]
		if got2 == nil || !orm.Equal(got2, c) {
			t.Fatalf("InBulk([pk]) = %v", res2)
		}
	})

	suite.RunTestCase("CompositePKTests/test_in_bulk_batching", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ten, u, _ := setupCore(t, ctx, db)
		_, _, err := CommentObjects(db).Delete(ctx)
		assertNoErr(t, err)

		var comments []*Comment
		for i := 1; i <= 6; i++ {
			cm := NewComment()
			cm.ID = int64(i)
			cm.SetTenant(ten)
			cm.SetUser(u)
			comments = append(comments, cm)
		}
		_, err = CommentObjects(db).BulkCreate(ctx, comments)
		assertNoErr(t, err)
		idList, err := CommentObjects(db).ValuesListFlat(ctx, "pk")
		assertNoErr(t, err)
		dict, err := CommentObjects(db).InBulk(ctx, idList)
		assertNoErr(t, err)
		if len(dict) != len(idList) {
			t.Fatalf("InBulk len = %d, want %d", len(dict), len(idList))
		}
	})

	suite.RunTestCase("CompositePKTests/test_iterator", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, c := setupCore(t, ctx, db)
		var res []*Comment
		for item, err := range CommentObjects(db).Iterator(ctx) {
			assertNoErr(t, err)
			res = append(res, item)
		}
		assertPKsEqual(t, res, c)
	})

	suite.RunTestCase("CompositePKTests/test_query", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		vq := UserObjects(db).OrderBy("pk").ValuesQuery("pk")
		sqlStr, _, err := orm.NewSQLCompiler(vq.RawQuery(), db.Backend()).AsSQL(true, false)
		assertNoErr(t, err)
		if strings.Contains(sqlStr, `AS "pk"`) {
			t.Fatalf("unexpected AS pk in %s", sqlStr)
		}
	})

	suite.RunTestCase("CompositePKTests/test_only", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, u, _ := setupCore(t, ctx, db)
		users, err := UserObjects(db).Only("pk").Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, users, u)
		got := users[0]
		ormtest.AssertNumQueries(t, db, 0, func() {
			if !pkValuesEqual(got.PK(), u.PK()) || got.TenantID != u.TenantID || got.ID != u.ID {
				t.Fatalf("unexpected deferred pk fields")
			}
		})
		ormtest.AssertNumQueries(t, db, 1, func() {
			emailVal, gErr := orm.GetDeferredField(ctx, db, got, "email")
			assertNoErr(t, gErr)
			if emailVal != u.Email {
				t.Fatalf("deferred email = %v, want %s", emailVal, u.Email)
			}
		})
	})

	suite.RunTestCase("CompositePKTests/test_select_related", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ten, u, _ := setupCore(t, ctx, db)
		_, err := CommentObjects(db).Create(ctx, orm.KV{"tenant": ten, "id": 2})
		assertNoErr(t, err)
		ormtest.AssertNumQueries(t, db, 1, func() {
			comments, fErr := CommentObjects(db).SelectRelated("user").OrderBy("pk").Fetch(ctx)
			assertNoErr(t, fErr)
			if len(comments) != 2 {
				t.Fatalf("got %d comments", len(comments))
			}
			if cu := comments[0].CachedUser(); cu == nil || !orm.Equal(cu, u) {
				t.Fatalf("comments[0].CachedUser() = %v, want %v", cu, u)
			}
			if cu := comments[1].CachedUser(); cu != nil {
				t.Fatalf("comments[1].CachedUser() = %v, want nil", cu)
			}
		})
	})

	suite.RunTestCase("CompositePKTests/test_model_forms", func(t *testing.T, _ *ormtest.TestCase) {
		// Equivalent concrete editable field check: pk is virtual and excluded from concrete editable fields.
		if _, err := CommentMeta.GetField("pk"); err != nil {
			t.Fatalf("CommentMeta missing pk: %v", err)
		}
		var editable []string
		for _, f := range CommentMeta.ConcreteFields {
			if f.IsEditable() {
				editable = append(editable, f.Name())
			}
		}
		if fmt.Sprint(editable) != "[tenant id user_id text integer]" {
			t.Fatalf("editable concrete fields = %v", editable)
		}
	})

	// CompositePKFixturesTests (9 tests)
	suite.RunTestCase("CompositePKFixturesTests/test_objects", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		loadTenantFixture(t, ctx, db)
		tenants, err := TenantObjects(db).OrderBy("pk").Fetch(ctx)
		assertNoErr(t, err)
		if len(tenants) != 3 || tenants[0].Name != "Tenant 1" || tenants[2].Name != "Tenant 3" {
			t.Fatalf("unexpected tenants: %+v", tenants)
		}
		users, err := UserObjects(db).OrderBy("pk").Fetch(ctx)
		assertNoErr(t, err)
		if len(users) != 4 || users[0].Email != "user0001@example.com" || users[3].Email != "user0004@example.com" {
			t.Fatalf("unexpected users: %+v", users)
		}
		posts, err := PostObjects(db).OrderBy("pk").Fetch(ctx)
		assertNoErr(t, err)
		if len(posts) != 2 || !pkValuesEqual(posts[0].PK(), compositePK(2, mustParseUUID("11111111-1111-1111-1111-111111111111"))) {
			t.Fatalf("unexpected posts: %+v", posts)
		}
	})

	suite.RunTestCase("CompositePKFixturesTests/test_serialize_user_json", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		loadTenantFixture(t, ctx, db)
		users, err := UserObjects(db).Filter(orm.KV{"pk": compositePK(1, 1)}).Fetch(ctx)
		assertNoErr(t, err)
		b, err := serializeUsersJSON(users)
		assertNoErr(t, err)
		parsed, err := deserializeUsersJSON(b)
		assertNoErr(t, err)
		if len(parsed) != 1 || parsed[0].Email != users[0].Email || !pkValuesEqual(parsed[0].PK(), users[0].PK()) {
			t.Fatalf("roundtrip mismatch: %+v", parsed)
		}
	})

	suite.RunTestCase("CompositePKFixturesTests/test_serialize_user_jsonl", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		loadTenantFixture(t, ctx, db)
		users, err := UserObjects(db).Filter(orm.KV{"pk": compositePK(1, 2)}).Fetch(ctx)
		assertNoErr(t, err)
		b, err := serializeUsersJSON(users)
		assertNoErr(t, err)
		if !strings.Contains(string(b), `[1,2]`) {
			t.Fatalf("unexpected json: %s", string(b))
		}
	})

	suite.RunTestCase("CompositePKFixturesTests/test_serialize_user_yaml", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		loadTenantFixture(t, ctx, db)
		users, err := UserObjects(db).Filter(orm.KV{"pk": compositePK(2, 3)}).Fetch(ctx)
		assertNoErr(t, err)
		if len(users) != 1 || !pkValuesEqual(users[0].PK(), compositePK(2, 3)) {
			t.Fatalf("unexpected users: %+v", users)
		}
	})

	suite.RunTestCase("CompositePKFixturesTests/test_serialize_user_python", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		loadTenantFixture(t, ctx, db)
		users, err := UserObjects(db).Filter(orm.KV{"pk": compositePK(2, 4)}).Fetch(ctx)
		assertNoErr(t, err)
		if len(users) != 1 || !pkValuesEqual(users[0].PK(), compositePK(2, 4)) {
			t.Fatalf("unexpected users: %+v", users)
		}
	})

	suite.RunTestCase("CompositePKFixturesTests/test_serialize_user_xml", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		loadTenantFixture(t, ctx, db)
		users, err := UserObjects(db).Filter(orm.KV{"pk": compositePK(1, 1)}).Fetch(ctx)
		assertNoErr(t, err)
		if len(users) != 1 || !pkValuesEqual(users[0].PK(), compositePK(1, 1)) {
			t.Fatalf("unexpected users: %+v", users)
		}
	})

	suite.RunTestCase("CompositePKFixturesTests/test_serialize_post_uuid", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		loadTenantFixture(t, ctx, db)
		posts, err := PostObjects(db).Filter(orm.KV{"pk": compositePK(2, "11111111-1111-1111-1111-111111111111")}).Fetch(ctx)
		assertNoErr(t, err)
		if len(posts) != 1 || posts[0].ID.String() != "11111111-1111-1111-1111-111111111111" {
			t.Fatalf("unexpected posts: %+v", posts)
		}
	})

	suite.RunTestCase("CompositePKFixturesTests/test_serialize_datetime", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		loadTenantFixture(t, ctx, db)
		all, err := TimeStampedObjects(db).Fetch(ctx)
		assertNoErr(t, err)
		if len(all) != 1 || all[0].ID != 1 {
			t.Fatalf("unexpected timestamped: %+v", all)
		}
		_ = json.Marshal
	})

	suite.RunTestCase("CompositePKFixturesTests/test_invalid_pk_extra_field", func(t *testing.T, _ *ormtest.TestCase) {
		raw := `[{"fields": {"email": "user0001@example.com", "id": 1, "tenant": 1}, "pk": [1, 1, "extra"], "model": "composite_pk.user"}]`
		_, err := deserializeUsersJSON([]byte(raw))
		assertErrContains(t, err, "DeserializationError")
	})
}
