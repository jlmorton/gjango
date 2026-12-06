package composite_pk

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestCompositePKCreate(t *testing.T) {
	suite := newCompositeSuite(t)

	setupCreate := func(t *testing.T, ctx context.Context, db *conn.DB) *Tenant {
		t.Helper()
		ten, err := TenantObjects(db).Create(ctx, orm.KV{})
		assertNoErr(t, err)
		return ten
	}

	suite.RunTestCase("CompositePKCreateTests/test_create_user", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ten := setupCreate(t, ctx, db)

		u1, err := UserObjects(db).Create(ctx, orm.KV{
			"pk":    compositePK(ten.ID, 1),
			"email": "user0001@example.com",
		})
		assertNoErr(t, err)
		if u1.ID != 1 || u1.TenantID != ten.ID || !pkValuesEqual(u1.PK(), compositePK(ten.ID, int64(1))) {
			t.Fatalf("unexpected u1: %+v", u1)
		}

		u2, err := UserObjects(db).Create(ctx, orm.KV{
			"tenant": ten,
			"id":     2,
			"email":  "user0002@example.com",
		})
		assertNoErr(t, err)
		if u2.ID != 2 || u2.TenantID != ten.ID || !pkValuesEqual(u2.PK(), compositePK(ten.ID, int64(2))) {
			t.Fatalf("unexpected u2: %+v", u2)
		}

		u3, err := UserObjects(db).Create(ctx, orm.KV{
			"tenant_id": ten.ID,
			"id":        3,
			"email":     "user0003@example.com",
		})
		assertNoErr(t, err)
		if u3.ID != 3 || u3.TenantID != ten.ID || !pkValuesEqual(u3.PK(), compositePK(ten.ID, int64(3))) {
			t.Fatalf("unexpected u3: %+v", u3)
		}
	})

	suite.RunTestCase("CompositePKCreateTests/test_save_user", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ten := setupCreate(t, ctx, db)

		u1 := NewUser()
		assertNoErr(t, u1.SetPK(compositePK(ten.ID, 1)))
		u1.Email = "user0001@example.com"
		assertNoErr(t, u1.Save(ctx, db))
		if u1.ID != 1 || u1.TenantID != ten.ID {
			t.Fatalf("unexpected u1: %+v", u1)
		}

		u2 := NewUser()
		u2.SetTenant(ten)
		u2.ID = 2
		u2.Email = "user0002@example.com"
		assertNoErr(t, u2.Save(ctx, db))
		if u2.ID != 2 || u2.TenantID != ten.ID {
			t.Fatalf("unexpected u2: %+v", u2)
		}

		u3 := NewUser()
		u3.TenantID = ten.ID
		u3.ID = 3
		u3.Email = "user0003@example.com"
		assertNoErr(t, u3.Save(ctx, db))
		if u3.ID != 3 || u3.TenantID != ten.ID {
			t.Fatalf("unexpected u3: %+v", u3)
		}
	})

	suite.RunTestCase("CompositePKCreateTests/test_bulk_create_users", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ten := setupCreate(t, ctx, db)

		var objs []*User
		for i := 1; i <= 3; i++ {
			u := NewUser()
			u.SetTenant(ten)
			u.ID = int64(i)
			u.Email = fmt.Sprintf("user000%d@example.com", i)
			objs = append(objs, u)
		}
		u4 := NewUser()
		assertNoErr(t, u4.SetPK(compositePK(ten.ID, 4)))
		u4.Email = "user0004@example.com"
		objs = append(objs, u4)

		created, err := UserObjects(db).BulkCreate(ctx, objs)
		assertNoErr(t, err)
		if len(created) != 4 {
			t.Fatalf("expected 4 created users, got %d", len(created))
		}
		cnt, err := UserObjects(db).Count(ctx)
		assertNoErr(t, err)
		if cnt != 4 {
			t.Fatalf("expected count 4, got %d", cnt)
		}
	})

	suite.RunTestCase("CompositePKCreateTests/test_bulk_create_user_with_pk_field_in_update_fields", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Features().SupportsUpdateConflicts() || !db.Features().SupportsUpdateConflictsWithTarget() {
			t.Skip("backend does not support update_conflicts with target")
		}
		ten := setupCreate(t, ctx, db)
		u := NewUser()
		u.SetTenant(ten)
		u.ID = 8291
		u.Email = "user8291@example.com"
		_, err := UserObjects(db).BulkCreate(ctx, []*User{u},
			orm.WithUpdateConflicts([]string{"tenant_id"}, "id", "tenant_id"),
		)
		assertErrContains(t, err, "bulk_create() cannot be used with primary keys in update_fields.")
	})

	suite.RunTestCase("CompositePKCreateTests/test_get_or_create_user", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ten := setupCreate(t, ctx, db)
		cases := []orm.KV{
			{"pk": compositePK(ten.ID, 8314), "defaults": orm.KV{"email": "user8314@example.com"}},
			{"tenant": ten, "id": 3142, "defaults": orm.KV{"email": "user3142@example.com"}},
			{"tenant_id": ten.ID, "id": 4218, "defaults": orm.KV{"email": "user4218@example.com"}},
		}
		for _, fields := range cases {
			cntBefore, err := UserObjects(db).Count(ctx)
			assertNoErr(t, err)
			defs := fields["defaults"].(orm.KV)
			params := orm.KV{}
			for k, v := range fields {
				if k != "defaults" {
					params[k] = v
				}
			}
			u, created, err := UserObjects(db).GetOrCreate(ctx, params, orm.WithDefaults(defs))
			assertNoErr(t, err)
			if !created || u.TenantID != ten.ID || u.Email != defs["email"] {
				t.Fatalf("unexpected GetOrCreate result: u=%+v created=%v", u, created)
			}
			cntAfter, err := UserObjects(db).Count(ctx)
			assertNoErr(t, err)
			if cntAfter != cntBefore+1 {
				t.Fatalf("expected count %d, got %d", cntBefore+1, cntAfter)
			}
		}
	})

	suite.RunTestCase("CompositePKCreateTests/test_update_or_create_user", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ten := setupCreate(t, ctx, db)
		cases := []orm.KV{
			{"pk": compositePK(ten.ID, 2931), "defaults": orm.KV{"email": "user2931@example.com"}},
			{"tenant": ten, "id": 6428, "defaults": orm.KV{"email": "user6428@example.com"}},
			{"tenant_id": ten.ID, "id": 5278, "defaults": orm.KV{"email": "user5278@example.com"}},
		}
		for _, fields := range cases {
			cntBefore, err := UserObjects(db).Count(ctx)
			assertNoErr(t, err)
			defs := fields["defaults"].(orm.KV)
			params := orm.KV{}
			for k, v := range fields {
				if k != "defaults" {
					params[k] = v
				}
			}
			u, created, err := UserObjects(db).UpdateOrCreate(ctx, params, orm.WithDefaults(defs))
			assertNoErr(t, err)
			if !created || u.TenantID != ten.ID || u.Email != defs["email"] {
				t.Fatalf("unexpected UpdateOrCreate result: u=%+v created=%v", u, created)
			}
			cntAfter, err := UserObjects(db).Count(ctx)
			assertNoErr(t, err)
			if cntAfter != cntBefore+1 {
				t.Fatalf("expected count %d, got %d", cntBefore+1, cntAfter)
			}
		}
	})

	suite.RunTestCase("CompositePKCreateTests/test_save_default_pk_not_set", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ormtest.AssertNumQueries(t, db, 1, func() {
			p := NewPost()
			assertNoErr(t, p.Save(ctx, db))
		})
	})

	suite.RunTestCase("CompositePKCreateTests/test_save_default_pk_set", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		post, err := PostObjects(db).Create(ctx, orm.KV{})
		assertNoErr(t, err)
		dup := NewPost()
		dup.TenantID = post.TenantID
		dup.ID = post.ID
		err = dup.Save(ctx, db)
		if !errors.Is(err, dberr.ErrIntegrity) {
			t.Fatalf("expected IntegrityError, got %v", err)
		}
	})
}

func TestCompositePKGet(t *testing.T) {
	suite := newCompositeSuite(t)

	setupGet := func(t *testing.T, ctx context.Context, db *conn.DB) (*Tenant, *Tenant, *User, *User, *Comment, *Comment) {
		t.Helper()
		t1, err := TenantObjects(db).Create(ctx, orm.KV{})
		assertNoErr(t, err)
		t2, err := TenantObjects(db).Create(ctx, orm.KV{})
		assertNoErr(t, err)
		u1, err := UserObjects(db).Create(ctx, orm.KV{"tenant": t1, "id": 1, "email": "user0001@example.com"})
		assertNoErr(t, err)
		u2, err := UserObjects(db).Create(ctx, orm.KV{"tenant": t2, "id": 2, "email": "user0002@example.com"})
		assertNoErr(t, err)
		c1, err := CommentObjects(db).Create(ctx, orm.KV{"id": 1, "user": u1})
		assertNoErr(t, err)
		c2, err := CommentObjects(db).Create(ctx, orm.KV{"id": 2, "user": u2})
		assertNoErr(t, err)
		return t1, t2, u1, u2, c1, c2
	}

	suite.RunTestCase("CompositePKGetTests/test_get_user", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		t1, _, u1, u2, _, _ := setupGet(t, ctx, db)

		g1, err := UserObjects(db).Get(ctx, orm.KV{"pk": u1.PK()})
		assertNoErr(t, err)
		if !orm.Equal(g1, u1) {
			t.Fatalf("got %v, want %v", g1.PK(), u1.PK())
		}
		g2, err := UserObjects(db).Get(ctx, orm.KV{"pk": compositePK(t1.ID, u1.ID)})
		assertNoErr(t, err)
		if !orm.Equal(g2, u1) {
			t.Fatalf("got %v, want %v", g2.PK(), u1.PK())
		}
		g3, err := UserObjects(db).Get(ctx, orm.KV{"pk": u2.PK()})
		assertNoErr(t, err)
		if !orm.Equal(g3, u2) {
			t.Fatalf("got %v, want %v", g3.PK(), u2.PK())
		}
		_, err = UserObjects(db).Get(ctx, orm.KV{"pk": compositePK(t1.ID, u2.ID)})
		if !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("expected DoesNotExist, got %v", err)
		}
	})

	suite.RunTestCase("CompositePKGetTests/test_get_comment", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		t1, _, u1, _, c1, c2 := setupGet(t, ctx, db)

		g1, err := CommentObjects(db).Get(ctx, orm.KV{"pk": c1.PK()})
		assertNoErr(t, err)
		if !orm.Equal(g1, c1) {
			t.Fatalf("got %v, want %v", g1.PK(), c1.PK())
		}
		g2, err := CommentObjects(db).Get(ctx, orm.KV{"pk": compositePK(t1.ID, c1.ID)})
		assertNoErr(t, err)
		if !orm.Equal(g2, c1) {
			t.Fatalf("got %v, want %v", g2.PK(), c1.PK())
		}
		g3, err := CommentObjects(db).Get(ctx, orm.KV{"pk": c2.PK()})
		assertNoErr(t, err)
		if !orm.Equal(g3, c2) {
			t.Fatalf("got %v, want %v", g3.PK(), c2.PK())
		}
		_, err = CommentObjects(db).Get(ctx, orm.KV{"pk": compositePK(t1.ID, c2.ID)})
		if !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("expected DoesNotExist, got %v", err)
		}
		_, err = CommentObjects(db).Get(ctx, orm.KV{"pk": compositePK(t1.ID, u1.ID, c1.ID)})
		assertErrContains(t, err, "'exact' lookup of 'pk' must have 2 elements")
	})

	suite.RunTestCase("CompositePKGetTests/test_get_or_create_user", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		t1, _, u1, _, _, _ := setupGet(t, ctx, db)
		cases := []orm.KV{
			{"pk": u1.PK(), "defaults": orm.KV{"email": "user9375@example.com"}},
			{"pk": compositePK(t1.ID, u1.ID), "defaults": orm.KV{"email": "user9375@example.com"}},
			{"tenant": t1, "id": u1.ID, "defaults": orm.KV{"email": "user3517@example.com"}},
			{"tenant_id": t1.ID, "id": u1.ID, "defaults": orm.KV{"email": "user8391@example.com"}},
		}
		for _, fields := range cases {
			cntBefore, err := UserObjects(db).Count(ctx)
			assertNoErr(t, err)
			defs := fields["defaults"].(orm.KV)
			params := orm.KV{}
			for k, v := range fields {
				if k != "defaults" {
					params[k] = v
				}
			}
			u, created, err := UserObjects(db).GetOrCreate(ctx, params, orm.WithDefaults(defs))
			assertNoErr(t, err)
			if created || u.ID != u1.ID || u.Email != u1.Email {
				t.Fatalf("unexpected GetOrCreate result: u=%+v created=%v", u, created)
			}
			cntAfter, err := UserObjects(db).Count(ctx)
			assertNoErr(t, err)
			if cntAfter != cntBefore {
				t.Fatalf("count changed from %d to %d", cntBefore, cntAfter)
			}
		}
	})

	suite.RunTestCase("CompositePKGetTests/test_lookup_errors", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		cases := []struct {
			kv  orm.KV
			msg string
		}{
			{orm.KV{"pk": 1}, "'exact' lookup of 'pk' must be a tuple or a list"},
			{orm.KV{"pk": []any{1, 2, 3}}, "'exact' lookup of 'pk' must have 2 elements"},
			{orm.KV{"pk__exact": 1}, "'exact' lookup of 'pk' must be a tuple or a list"},
			{orm.KV{"pk__exact": []any{1, 2, 3}}, "'exact' lookup of 'pk' must have 2 elements"},
			{orm.KV{"pk__in": 1}, "'in' lookup of 'pk' must be a tuple or a list"},
			{orm.KV{"pk__in": []any{1, 2, 3}}, "'in' lookup of 'pk' must be a collection of tuples or lists"},
			{orm.KV{"pk__in": [][]any{{1, 2, 3}}}, "'in' lookup of 'pk' must have 2 elements each"},
			{orm.KV{"pk__gt": 1}, "'gt' lookup of 'pk' must be a tuple or a list"},
			{orm.KV{"pk__gt": []any{1, 2, 3}}, "'gt' lookup of 'pk' must have 2 elements"},
			{orm.KV{"pk__gte": 1}, "'gte' lookup of 'pk' must be a tuple or a list"},
			{orm.KV{"pk__gte": []any{1, 2, 3}}, "'gte' lookup of 'pk' must have 2 elements"},
			{orm.KV{"pk__lt": 1}, "'lt' lookup of 'pk' must be a tuple or a list"},
			{orm.KV{"pk__lt": []any{1, 2, 3}}, "'lt' lookup of 'pk' must have 2 elements"},
			{orm.KV{"pk__lte": 1}, "'lte' lookup of 'pk' must be a tuple or a list"},
			{orm.KV{"pk__lte": []any{1, 2, 3}}, "'lte' lookup of 'pk' must have 2 elements"},
		}
		for _, c := range cases {
			_, err := CommentObjects(db).Get(ctx, c.kv)
			assertErrContains(t, err, c.msg)
		}
	})

	suite.RunTestCase("CompositePKGetTests/test_get_user_by_comments", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, u1, _, c1, _ := setupGet(t, ctx, db)
		got, err := UserObjects(db).Get(ctx, orm.KV{"comments": c1})
		assertNoErr(t, err)
		if !orm.Equal(got, u1) {
			t.Fatalf("got %v, want %v", got.PK(), u1.PK())
		}
	})

	suite.RunTestCase("CompositePKGetTests/test_get_previous_by_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		stamp1, err := TimeStampedObjects(db).Create(ctx, orm.KV{"id": 1})
		assertNoErr(t, err)
		stamp2 := NewTimeStamped()
		stamp2.ID = 2
		_, err = stamp2.GetPreviousByCreated(ctx, db)
		assertErrContains(t, err, "get_next/get_previous cannot be used on unsaved objects.")
		assertNoErr(t, stamp2.Save(ctx, db))
		prev, err := stamp2.GetPreviousByCreated(ctx, db)
		assertNoErr(t, err)
		if !orm.Equal(prev, stamp1) {
			t.Fatalf("got %v, want %v", prev.PK(), stamp1.PK())
		}
	})
}

func TestCompositePKDelete(t *testing.T) {
	suite := newCompositeSuite(t)

	setupDelete := func(t *testing.T, ctx context.Context, db *conn.DB) (*Tenant, *Tenant, *User, *User, *Comment, *Comment, *Comment) {
		t.Helper()
		t1, err := TenantObjects(db).Create(ctx, orm.KV{})
		assertNoErr(t, err)
		t2, err := TenantObjects(db).Create(ctx, orm.KV{})
		assertNoErr(t, err)
		u1, err := UserObjects(db).Create(ctx, orm.KV{"tenant": t1, "id": 1, "email": "user0001@example.com"})
		assertNoErr(t, err)
		u2, err := UserObjects(db).Create(ctx, orm.KV{"tenant": t2, "id": 2, "email": "user0002@example.com"})
		assertNoErr(t, err)
		c1, err := CommentObjects(db).Create(ctx, orm.KV{"id": 1, "user": u1})
		assertNoErr(t, err)
		c2, err := CommentObjects(db).Create(ctx, orm.KV{"id": 2, "user": u2})
		assertNoErr(t, err)
		c3, err := CommentObjects(db).Create(ctx, orm.KV{"id": 3, "user": u2})
		assertNoErr(t, err)
		return t1, t2, u1, u2, c1, c2, c3
	}

	suite.RunTestCase("CompositePKDeleteTests/test_delete_tenant_by_pk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		t1, t2, u1, u2, c1, c2, c3 := setupDelete(t, ctx, db)

		total, counts, err := TenantObjects(db).Filter(orm.KV{"pk": t1.PK()}).Delete(ctx)
		assertNoErr(t, err)
		if total != 3 || counts["composite_pk.Comment"] != 1 || counts["composite_pk.User"] != 1 || counts["composite_pk.Tenant"] != 1 {
			t.Fatalf("unexpected delete result: total=%d counts=%v", total, counts)
		}
		for _, tcCheck := range []struct {
			exists bool
			fn     func() (bool, error)
		}{
			{false, func() (bool, error) { return TenantObjects(db).Filter(orm.KV{"pk": t1.PK()}).Exists(ctx) }},
			{true, func() (bool, error) { return TenantObjects(db).Filter(orm.KV{"pk": t2.PK()}).Exists(ctx) }},
			{false, func() (bool, error) { return UserObjects(db).Filter(orm.KV{"pk": u1.PK()}).Exists(ctx) }},
			{true, func() (bool, error) { return UserObjects(db).Filter(orm.KV{"pk": u2.PK()}).Exists(ctx) }},
			{false, func() (bool, error) { return CommentObjects(db).Filter(orm.KV{"pk": c1.PK()}).Exists(ctx) }},
			{true, func() (bool, error) { return CommentObjects(db).Filter(orm.KV{"pk": c2.PK()}).Exists(ctx) }},
			{true, func() (bool, error) { return CommentObjects(db).Filter(orm.KV{"pk": c3.PK()}).Exists(ctx) }},
		} {
			got, err := tcCheck.fn()
			assertNoErr(t, err)
			if got != tcCheck.exists {
				t.Fatalf("exists = %v, want %v", got, tcCheck.exists)
			}
		}
	})

	suite.RunTestCase("CompositePKDeleteTests/test_delete_user_by_pk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, u1, u2, c1, c2, c3 := setupDelete(t, ctx, db)

		total, counts, err := UserObjects(db).Filter(orm.KV{"pk": u1.PK()}).Delete(ctx)
		assertNoErr(t, err)
		if total != 2 || counts["composite_pk.User"] != 1 || counts["composite_pk.Comment"] != 1 {
			t.Fatalf("unexpected delete result: total=%d counts=%v", total, counts)
		}
		if ex, _ := UserObjects(db).Filter(orm.KV{"pk": u1.PK()}).Exists(ctx); ex {
			t.Fatal("u1 should be deleted")
		}
		if ex, _ := UserObjects(db).Filter(orm.KV{"pk": u2.PK()}).Exists(ctx); !ex {
			t.Fatal("u2 should exist")
		}
		if ex, _ := CommentObjects(db).Filter(orm.KV{"pk": c1.PK()}).Exists(ctx); ex {
			t.Fatal("c1 should be deleted")
		}
		if ex, _ := CommentObjects(db).Filter(orm.KV{"pk": c2.PK()}).Exists(ctx); !ex {
			t.Fatal("c2 should exist")
		}
		if ex, _ := CommentObjects(db).Filter(orm.KV{"pk": c3.PK()}).Exists(ctx); !ex {
			t.Fatal("c3 should exist")
		}
	})

	suite.RunTestCase("CompositePKDeleteTests/test_delete_comments_by_user", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, _, u2, c1, c2, c3 := setupDelete(t, ctx, db)

		total, counts, err := CommentObjects(db).Filter(orm.KV{"user": u2}).Delete(ctx)
		assertNoErr(t, err)
		if total != 2 || counts["composite_pk.Comment"] != 2 {
			t.Fatalf("unexpected delete result: total=%d counts=%v", total, counts)
		}
		if ex, _ := CommentObjects(db).Filter(orm.KV{"pk": c1.PK()}).Exists(ctx); !ex {
			t.Fatal("c1 should exist")
		}
		if ex, _ := CommentObjects(db).Filter(orm.KV{"pk": c2.PK()}).Exists(ctx); ex {
			t.Fatal("c2 should be deleted")
		}
		if ex, _ := CommentObjects(db).Filter(orm.KV{"pk": c3.PK()}).Exists(ctx); ex {
			t.Fatal("c3 should be deleted")
		}
	})

	suite.RunTestCase("CompositePKDeleteTests/test_delete_without_pk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		const msg = "Comment object can't be deleted because its pk attribute is set to None."
		for _, c := range []*Comment{
			NewComment(),
			func() *Comment { x := NewComment(); x.TenantID = 1; return x }(),
			func() *Comment { x := NewComment(); x.ID = 1; return x }(),
		} {
			_, _, err := c.Delete(ctx, db)
			assertErrContains(t, err, msg)
		}
	})
}

func TestCompositePKUpdate(t *testing.T) {
	suite := newCompositeSuite(t)

	setupUpdate := func(t *testing.T, ctx context.Context, db *conn.DB) (*Tenant, *Tenant, *User, *User, *Comment, *Comment, *Comment, *Token, *Token) {
		t.Helper()
		t1, err := TenantObjects(db).Create(ctx, orm.KV{"name": "A"})
		assertNoErr(t, err)
		t2, err := TenantObjects(db).Create(ctx, orm.KV{"name": "B"})
		assertNoErr(t, err)
		u1, err := UserObjects(db).Create(ctx, orm.KV{"tenant": t1, "id": 1, "email": "user0001@example.com"})
		assertNoErr(t, err)
		u2, err := UserObjects(db).Create(ctx, orm.KV{"tenant": t2, "id": 2, "email": "user0002@example.com"})
		assertNoErr(t, err)
		c1, err := CommentObjects(db).Create(ctx, orm.KV{"id": 1, "user": u1})
		assertNoErr(t, err)
		c2, err := CommentObjects(db).Create(ctx, orm.KV{"id": 2, "user": u1})
		assertNoErr(t, err)
		c3, err := CommentObjects(db).Create(ctx, orm.KV{"id": 3, "user": u2})
		assertNoErr(t, err)
		tok1, err := TokenObjects(db).Create(ctx, orm.KV{"id": 1, "tenant": t1})
		assertNoErr(t, err)
		_, err = TokenObjects(db).Create(ctx, orm.KV{"id": 2, "tenant": t2})
		assertNoErr(t, err)
		tok3, err := TokenObjects(db).Create(ctx, orm.KV{"id": 3, "tenant": t1})
		assertNoErr(t, err)
		return t1, t2, u1, u2, c1, c2, c3, tok1, tok3
	}

	suite.RunTestCase("CompositePKUpdateTests/test_update_user", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, u1, _, _, _, _, _, _ := setupUpdate(t, ctx, db)

		res, err := UserObjects(db).Filter(orm.KV{"pk": u1.PK()}).Update(ctx, orm.KV{"email": "user9000@example.com"})
		assertNoErr(t, err)
		if res != 1 {
			t.Fatalf("updated %d, want 1", res)
		}
		got, err := UserObjects(db).Get(ctx, orm.KV{"pk": u1.PK()})
		assertNoErr(t, err)
		if got.Email != "user9000@example.com" {
			t.Fatalf("got email %q", got.Email)
		}
	})

	suite.RunTestCase("CompositePKUpdateTests/test_save_user", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, u1, u2, _, _, _, _, _ := setupUpdate(t, ctx, db)
		cntBefore, err := UserObjects(db).Count(ctx)
		assertNoErr(t, err)

		u1.Email = "user9001@example.com"
		assertNoErr(t, u1.Save(ctx, db))
		assertNoErr(t, u1.RefreshFromDB(ctx, db))
		if u1.Email != "user9001@example.com" {
			t.Fatalf("got email %q", u1.Email)
		}

		u2.Email = "user9002@example.com"
		assertNoErr(t, u2.Save(ctx, db, orm.WithUpdateFields("email")))
		assertNoErr(t, u2.RefreshFromDB(ctx, db))
		if u2.Email != "user9002@example.com" {
			t.Fatalf("got email %q", u2.Email)
		}

		cntAfter, err := UserObjects(db).Count(ctx)
		assertNoErr(t, err)
		if cntBefore != cntAfter {
			t.Fatalf("count changed from %d to %d", cntBefore, cntAfter)
		}
	})

	suite.RunTestCase("CompositePKUpdateTests/test_update_fields_deferred", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, _, _, c1, _, _, _, _ := setupUpdate(t, ctx, db)
		c, err := CommentObjects(db).Only("id", "tenant_id").Get(ctx, orm.KV{"pk": c1.PK()})
		assertNoErr(t, err)
		c.Text = "new text"
		ormtest.AssertNumQueries(t, db, 1, func() {
			assertNoErr(t, c.Save(ctx, db, orm.WithUpdateFields("text")))
		})
		cRefreshed, err := CommentObjects(db).Get(ctx, orm.KV{"pk": c1.PK()})
		assertNoErr(t, err)
		if cRefreshed.Text != "new text" {
			t.Fatalf("got %q", cRefreshed.Text)
		}
	})

	suite.RunTestCase("CompositePKUpdateTests/test_update_fields_pk_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, u1, _, _, _, _, _, _ := setupUpdate(t, ctx, db)
		err := u1.Save(ctx, db, orm.WithUpdateFields("id"))
		assertErrContains(t, err, "The following fields do not exist in this model, are m2m fields, primary keys, or are non-concrete fields: id")
	})

	suite.RunTestCase("CompositePKUpdateTests/test_bulk_update_comments", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, _, _, c1, c2, c3, _, _ := setupUpdate(t, ctx, db)
		g1, err := CommentObjects(db).Get(ctx, orm.KV{"pk": c1.PK()})
		assertNoErr(t, err)
		g2, err := CommentObjects(db).Get(ctx, orm.KV{"pk": c2.PK()})
		assertNoErr(t, err)
		g3, err := CommentObjects(db).Get(ctx, orm.KV{"pk": c3.PK()})
		assertNoErr(t, err)
		g1.Text = "foo"
		g2.Text = "bar"
		g3.Text = "baz"
		n, err := CommentObjects(db).BulkUpdate(ctx, []*Comment{g1, g2, g3}, []string{"text"})
		assertNoErr(t, err)
		if n != 3 {
			t.Fatalf("updated %d, want 3", n)
		}
		assertNoErr(t, g1.RefreshFromDB(ctx, db))
		assertNoErr(t, g2.RefreshFromDB(ctx, db))
		assertNoErr(t, g3.RefreshFromDB(ctx, db))
		if g1.Text != "foo" || g2.Text != "bar" || g3.Text != "baz" {
			t.Fatalf("unexpected texts: %q %q %q", g1.Text, g2.Text, g3.Text)
		}
	})

	suite.RunTestCase("CompositePKUpdateTests/test_bulk_update_primary_key_fields", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, _, _, c1, c2, _, _, _ := setupUpdate(t, ctx, db)
		_, err := CommentObjects(db).BulkUpdate(ctx, []*Comment{c1, c2}, []string{"id"})
		assertErrContains(t, err, "bulk_update() cannot be used with primary key fields.")
	})

	suite.RunTestCase("CompositePKUpdateTests/test_update_or_create_user", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		t1, _, u1, _, _, _, _, _, _ := setupUpdate(t, ctx, db)
		cases := []orm.KV{
			{"pk": u1.PK(), "defaults": orm.KV{"email": "user3914@example.com"}},
			{"pk": compositePK(t1.ID, u1.ID), "defaults": orm.KV{"email": "user9375@example.com"}},
			{"tenant": t1, "id": u1.ID, "defaults": orm.KV{"email": "user3517@example.com"}},
			{"tenant_id": t1.ID, "id": u1.ID, "defaults": orm.KV{"email": "user8391@example.com"}},
		}
		for _, fields := range cases {
			cntBefore, err := UserObjects(db).Count(ctx)
			assertNoErr(t, err)
			defs := fields["defaults"].(orm.KV)
			params := orm.KV{}
			for k, v := range fields {
				if k != "defaults" {
					params[k] = v
				}
			}
			u, created, err := UserObjects(db).UpdateOrCreate(ctx, params, orm.WithDefaults(defs))
			assertNoErr(t, err)
			if created || u.ID != u1.ID || u.Email != defs["email"] {
				t.Fatalf("unexpected UpdateOrCreate: u=%+v created=%v", u, created)
			}
			cntAfter, err := UserObjects(db).Count(ctx)
			assertNoErr(t, err)
			if cntBefore != cntAfter {
				t.Fatalf("count changed from %d to %d", cntBefore, cntAfter)
			}
		}
	})

	suite.RunTestCase("CompositePKUpdateTests/test_update_or_create_with_pre_save_pk_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ts, err := TimeStampedObjects(db).Create(ctx, orm.KV{"id": 1})
		assertNoErr(t, err)
		cnt, err := TimeStampedObjects(db).Count(ctx)
		assertNoErr(t, err)
		if cnt != 1 {
			t.Fatalf("expected 1, got %d", cnt)
		}
		ts, created, err := TimeStampedObjects(db).UpdateOrCreate(ctx, orm.KV{"pk": ts.PK()}, orm.WithDefaults(orm.KV{"text": "new text"}))
		assertNoErr(t, err)
		if created || ts.Text != "new text" {
			t.Fatalf("unexpected ts=%+v created=%v", ts, created)
		}
		cnt, err = TimeStampedObjects(db).Count(ctx)
		assertNoErr(t, err)
		if cnt != 1 {
			t.Fatalf("expected 1, got %d", cnt)
		}
	})

	suite.RunTestCase("CompositePKUpdateTests/test_update_comment_by_user_email", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, u1, _, c1, c2, _, _, _ := setupUpdate(t, ctx, db)
		n, err := CommentObjects(db).Filter(orm.KV{"user__email": u1.Email}).Update(ctx, orm.KV{"text": "foo"})
		assertNoErr(t, err)
		if n != 2 {
			t.Fatalf("updated %d, want 2", n)
		}
		assertNoErr(t, c1.RefreshFromDB(ctx, db))
		assertNoErr(t, c2.RefreshFromDB(ctx, db))
		if c1.Text != "foo" || c2.Text != "foo" {
			t.Fatalf("unexpected texts: %q %q", c1.Text, c2.Text)
		}
	})

	suite.RunTestCase("CompositePKUpdateTests/test_update_token_by_tenant_name", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, _, _, _, _, _, tok1, tok3 := setupUpdate(t, ctx, db)
		n, err := TokenObjects(db).Filter(orm.KV{"tenant__name": "A"}).Update(ctx, orm.KV{"secret": "bar"})
		assertNoErr(t, err)
		if n != 2 {
			t.Fatalf("updated %d, want 2", n)
		}
		assertNoErr(t, tok1.RefreshFromDB(ctx, db))
		assertNoErr(t, tok3.RefreshFromDB(ctx, db))
		if tok1.Secret != "bar" || tok3.Secret != "bar" {
			t.Fatalf("unexpected secrets: %q %q", tok1.Secret, tok3.Secret)
		}
	})

	suite.RunTestCase("CompositePKUpdateTests/test_cant_update_to_unsaved_object", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := CommentObjects(db).Update(ctx, orm.KV{"user": NewUser()})
		assertErrContains(t, err, "Unsaved model instance")
	})

	suite.RunTestCase("CompositePKUpdateTests/test_cant_update_pk_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, u1, _, _, _, _, _, _ := setupUpdate(t, ctx, db)
		_, err := CommentObjects(db).Filter(orm.KV{"user__email": u1.Email}).Update(ctx, orm.KV{"pk": compositePK(1, 10)})
		assertErrContains(t, err, "Composite primary key fields must be updated individually.")
	})

	suite.RunTestCase("CompositePKUpdateTests/test_update_value_not_composite", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := CommentObjects(db).Update(ctx, orm.KV{"text": orm.F("pk")})
		assertErrContains(t, err, "Composite primary keys expressions are not allowed in this query")
	})
}

func TestCompositePKOrderByAndValues(t *testing.T) {
	suite := newCompositeSuite(t)

	setupOrderBy := func(t *testing.T, ctx context.Context, db *conn.DB) (*Comment, *Comment, *Comment, *Comment, *Comment) {
		t.Helper()
		t1, _ := TenantObjects(db).Create(ctx, orm.KV{})
		t2, _ := TenantObjects(db).Create(ctx, orm.KV{})
		_, _ = TenantObjects(db).Create(ctx, orm.KV{})
		u1, _ := UserObjects(db).Create(ctx, orm.KV{"tenant": t1, "id": 1, "email": "user0001@example.com"})
		u2, _ := UserObjects(db).Create(ctx, orm.KV{"tenant": t1, "id": 2, "email": "user0002@example.com"})
		u3, _ := UserObjects(db).Create(ctx, orm.KV{"tenant": t2, "id": 3, "email": "user0003@example.com"})
		c1, _ := CommentObjects(db).Create(ctx, orm.KV{"id": 1, "user": u1})
		c2, _ := CommentObjects(db).Create(ctx, orm.KV{"id": 2, "user": u1})
		c3, _ := CommentObjects(db).Create(ctx, orm.KV{"id": 3, "user": u2})
		c4, _ := CommentObjects(db).Create(ctx, orm.KV{"id": 4, "user": u3})
		c5, _ := CommentObjects(db).Create(ctx, orm.KV{"id": 5, "user": u1})
		return c1, c2, c3, c4, c5
	}

	suite.RunTestCase("CompositePKOrderByTests/test_order_comments_by_pk_asc", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		c1, c2, c3, c4, c5 := setupOrderBy(t, ctx, db)
		got, err := CommentObjects(db).OrderBy("pk").Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, got, c1, c2, c3, c5, c4)
	})

	suite.RunTestCase("CompositePKOrderByTests/test_order_comments_by_pk_desc", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		c1, c2, c3, c4, c5 := setupOrderBy(t, ctx, db)
		got, err := CommentObjects(db).OrderBy("-pk").Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, got, c4, c5, c3, c2, c1)
	})

	suite.RunTestCase("CompositePKOrderByTests/test_order_comments_by_pk_expr", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		c1, c2, c3, c4, c5 := setupOrderBy(t, ctx, db)
		gotAsc, err := CommentObjects(db).OrderBy(orm.F("pk")).Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, gotAsc, c1, c2, c3, c5, c4)

		gotDesc, err := CommentObjects(db).OrderBy(orm.F("pk").Desc()).Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, gotDesc, c4, c5, c3, c2, c1)

		gotNulls, err := CommentObjects(db).OrderBy(orm.F("pk").Desc(orm.WithNullsLast())).Fetch(ctx)
		assertNoErr(t, err)
		assertPKsEqual(t, gotNulls, c4, c5, c3, c2, c1)
	})

	setupValues := func(t *testing.T, ctx context.Context, db *conn.DB) (*Tenant, *Tenant, *User, *User, *User, *Post, *Post, *Post) {
		t.Helper()
		t1, _ := TenantObjects(db).Create(ctx, orm.KV{})
		t2, _ := TenantObjects(db).Create(ctx, orm.KV{})
		u1, _ := UserObjects(db).Create(ctx, orm.KV{"tenant": t1, "id": 1, "email": "user0001@example.com"})
		u2, _ := UserObjects(db).Create(ctx, orm.KV{"tenant": t1, "id": 2, "email": "user0002@example.com"})
		u3, _ := UserObjects(db).Create(ctx, orm.KV{"tenant": t2, "id": 3, "email": "user0003@example.com"})
		p1, err := PostObjects(db).Create(ctx, orm.KV{"tenant": t1, "id": mustParseUUID("11111111-1111-1111-1111-111111111111")})
		assertNoErr(t, err)
		p2, err := PostObjects(db).Create(ctx, orm.KV{"tenant": t1, "id": mustParseUUID("22222222-2222-2222-2222-222222222222")})
		assertNoErr(t, err)
		p3, err := PostObjects(db).Create(ctx, orm.KV{"tenant": t2, "id": mustParseUUID("33333333-3333-3333-3333-333333333333")})
		assertNoErr(t, err)
		return t1, t2, u1, u2, u3, p1, p2, p3
	}

	suite.RunTestCase("CompositePKValuesTests/test_values_list", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		t1, t2, u1, u2, u3, p1, p2, p3 := setupValues(t, ctx, db)

		r1, err := UserObjects(db).OrderBy("pk").ValuesList(ctx, "pk")
		assertNoErr(t, err)
		if len(r1) != 3 || !pkValuesEqual(r1[0][0], u1.PK()) || !pkValuesEqual(r1[1][0], u2.PK()) || !pkValuesEqual(r1[2][0], u3.PK()) {
			t.Fatalf("values_list(pk) = %v", r1)
		}

		r2, err := UserObjects(db).OrderBy("pk").ValuesList(ctx, "pk", "email")
		assertNoErr(t, err)
		if len(r2) != 3 || !pkValuesEqual(r2[0][0], u1.PK()) || r2[0][1] != u1.Email {
			t.Fatalf("values_list(pk, email) = %v", r2)
		}

		r3, err := UserObjects(db).OrderBy("pk").ValuesList(ctx, "pk", "id")
		assertNoErr(t, err)
		if len(r3) != 3 || !pkValuesEqual(r3[1][0], u2.PK()) || !pkValuesEqual(r3[1][1], u2.ID) {
			t.Fatalf("values_list(pk, id) = %v", r3)
		}

		r4, err := UserObjects(db).OrderBy("pk").ValuesList(ctx, "pk", "tenant_id", "id")
		assertNoErr(t, err)
		if len(r4) != 3 || !pkValuesEqual(r4[2][0], u3.PK()) || !pkValuesEqual(r4[2][1], u3.TenantID) || !pkValuesEqual(r4[2][2], u3.ID) {
			t.Fatalf("values_list(pk, tenant_id, id) = %v", r4)
		}

		flat, err := UserObjects(db).OrderBy("pk").ValuesListFlat(ctx, "pk")
		assertNoErr(t, err)
		if len(flat) != 3 || !pkValuesEqual(flat[0], u1.PK()) || !pkValuesEqual(flat[2], u3.PK()) {
			t.Fatalf("values_list(pk, flat=True) = %v", flat)
		}

		postFlat, err := PostObjects(db).OrderBy("pk").ValuesListFlat(ctx, "pk")
		assertNoErr(t, err)
		if len(postFlat) != 3 || !pkValuesEqual(postFlat[0], compositePK(t1.ID, p1.ID)) || !pkValuesEqual(postFlat[1], compositePK(t1.ID, p2.ID)) || !pkValuesEqual(postFlat[2], compositePK(t2.ID, p3.ID)) {
			t.Fatalf("Post values_list(pk, flat=True) = %v", postFlat)
		}

		postRows, err := PostObjects(db).OrderBy("pk").ValuesList(ctx, "pk")
		assertNoErr(t, err)
		if len(postRows) != 3 || !pkValuesEqual(postRows[0][0], compositePK(t1.ID, p1.ID)) {
			t.Fatalf("Post values_list(pk) = %v", postRows)
		}

		postPKID, err := PostObjects(db).OrderBy("pk").ValuesList(ctx, "pk", "id")
		assertNoErr(t, err)
		if len(postPKID) != 3 || !pkValuesEqual(postPKID[0][0], p1.PK()) || !pkValuesEqual(postPKID[0][1], p1.ID) {
			t.Fatalf("Post values_list(pk, id) = %v", postPKID)
		}

		postIDPK, err := PostObjects(db).OrderBy("pk").ValuesList(ctx, "id", "pk")
		assertNoErr(t, err)
		if len(postIDPK) != 3 || !pkValuesEqual(postIDPK[0][0], p1.ID) || !pkValuesEqual(postIDPK[0][1], p1.PK()) {
			t.Fatalf("Post values_list(id, pk) = %v", postIDPK)
		}

		dupPK, err := UserObjects(db).OrderBy("pk").ValuesList(ctx, "pk", "pk")
		assertNoErr(t, err)
		if len(dupPK) != 3 || len(dupPK[0]) != 2 || !pkValuesEqual(dupPK[0][0], u1.PK()) || !pkValuesEqual(dupPK[0][1], u1.PK()) {
			t.Fatalf("values_list(pk, pk) = %v", dupPK)
		}

		quad, err := UserObjects(db).OrderBy("pk").ValuesList(ctx, "pk", "id", "pk", "id")
		assertNoErr(t, err)
		if len(quad) != 3 || len(quad[0]) != 4 || !pkValuesEqual(quad[0][0], u1.PK()) || !pkValuesEqual(quad[0][1], u1.ID) || !pkValuesEqual(quad[0][2], u1.PK()) || !pkValuesEqual(quad[0][3], u1.ID) {
			t.Fatalf("values_list(pk, id, pk, id) = %v", quad)
		}
	})

	suite.RunTestCase("CompositePKValuesTests/test_values", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, u1, u2, u3, _, _, _ := setupValues(t, ctx, db)

		m1, err := UserObjects(db).OrderBy("pk").Values(ctx, "pk")
		assertNoErr(t, err)
		if len(m1) != 3 || !pkValuesEqual(m1[0]["pk"], u1.PK()) || !pkValuesEqual(m1[1]["pk"], u2.PK()) || !pkValuesEqual(m1[2]["pk"], u3.PK()) {
			t.Fatalf("values(pk) = %v", m1)
		}

		m2, err := UserObjects(db).OrderBy("pk").Values(ctx, "pk", "email")
		assertNoErr(t, err)
		if len(m2) != 3 || !pkValuesEqual(m2[0]["pk"], u1.PK()) || m2[0]["email"] != u1.Email {
			t.Fatalf("values(pk, email) = %v", m2)
		}

		m3, err := UserObjects(db).OrderBy("pk").Values(ctx, "pk", "id")
		assertNoErr(t, err)
		if len(m3) != 3 || !pkValuesEqual(m3[1]["pk"], u2.PK()) || !pkValuesEqual(m3[1]["id"], u2.ID) {
			t.Fatalf("values(pk, id) = %v", m3)
		}

		m4, err := UserObjects(db).OrderBy("pk").Values(ctx, "pk", "tenant_id", "id")
		assertNoErr(t, err)
		if len(m4) != 3 || !pkValuesEqual(m4[2]["pk"], u3.PK()) || !pkValuesEqual(m4[2]["tenant_id"], u3.TenantID) || !pkValuesEqual(m4[2]["id"], u3.ID) {
			t.Fatalf("values(pk, tenant_id, id) = %v", m4)
		}

		m5, err := UserObjects(db).OrderBy("pk").Values(ctx, "pk", "pk")
		assertNoErr(t, err)
		if len(m5) != 3 || len(m5[0]) != 1 || !pkValuesEqual(m5[0]["pk"], u1.PK()) {
			t.Fatalf("values(pk, pk) = %v", m5)
		}

		m6, err := UserObjects(db).OrderBy("pk").Values(ctx, "pk", "id", "pk", "id")
		assertNoErr(t, err)
		if len(m6) != 3 || len(m6[0]) != 2 || !pkValuesEqual(m6[0]["pk"], u1.PK()) || !pkValuesEqual(m6[0]["id"], u1.ID) {
			t.Fatalf("values(pk, id, pk, id) = %v", m6)
		}
	})

	suite.RunTestCase("CompositePKValuesTests/test_foreign_object_values", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, u1, _, _, _, _, _ := setupValues(t, ctx, db)
		_, err := CommentObjects(db).Create(ctx, orm.KV{"id": 1, "user": u1, "integer": 42})
		assertNoErr(t, err)

		for _, qs := range []*orm.QuerySet[*Comment]{
			CommentObjects(db).All(),
			CommentObjects(db).Exclude(orm.KV{"user__email__endswith": "net"}),
		} {
			vals, err := qs.Values(ctx, "user", "integer")
			assertNoErr(t, err)
			if len(vals) != 1 || !pkValuesEqual(vals[0]["user"], compositePK(u1.TenantID, u1.ID)) || !pkValuesEqual(vals[0]["integer"], 42) {
				t.Fatalf("got values %v", vals)
			}
		}
	})
}
