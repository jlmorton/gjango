package force_insert_update

import (
	"context"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func TestForceInsertUpdate(t *testing.T) {
	t.Run("ForceTests", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

		tc.RunCtx("test_force_update", func(t *testing.T, ctx context.Context, db *conn.DB) {
			c, err := CounterObjects(db).Create(ctx, orm.KV{"name": "one", "value": 1})
			ormtest.AssertNoError(t, err)

			// The normal case
			c.Value = 2
			ormtest.AssertNoError(t, c.Save(ctx, db))

			// Same thing, via an update
			c.Value = 3
			ormtest.AssertNoError(t, c.Save(ctx, db, orm.WithForceUpdate()))

			// Won't work because force_update and force_insert are mutually exclusive
			c.Value = 4
			err = c.Save(ctx, db, orm.WithForceInsert(), orm.WithForceUpdate())
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), "Cannot force both insert and updating in model saving.") {
				t.Fatalf("unexpected error: %v", err)
			}

			// Try to update something that doesn't have a primary key in the first place.
			c1 := NewCounter()
			c1.Name = "two"
			c1.Value = 2
			err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				return c1.Save(txCtx, db, orm.WithForceUpdate())
			})
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), "Cannot force an update in save() with no primary key.") {
				t.Fatalf("unexpected error: %v", err)
			}
			ormtest.AssertNoError(t, c1.Save(ctx, db, orm.WithForceInsert()))

			// Won't work because we can't insert a pk of the same value.
			c.Value = 5
			err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				return c.Save(txCtx, db, orm.WithForceInsert())
			})
			ormtest.AssertIntegrityError(t, err)

			// Trying to update should still fail, even with manual primary keys, if
			// the data isn't in the database already.
			obj := NewWithCustomPK()
			obj.Name = 1
			obj.Value = 1
			err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				return obj.Save(txCtx, db, orm.WithForceUpdate())
			})
			ormtest.AssertErrorIs(t, err, dberr.ErrDatabase)
			if !strings.Contains(err.Error(), "Forced update did not affect any rows.") {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	})

	t.Run("InheritanceTests", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

		tc.RunCtx("test_force_update_on_inherited_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
			a := NewInheritedCounter()
			a.Name = "count"
			a.Value = 1
			a.Tag = "spam"
			ormtest.AssertNoError(t, a.Save(ctx, db))
			ormtest.AssertNoError(t, a.Save(ctx, db, orm.WithForceUpdate()))
		})

		tc.RunCtx("test_force_update_on_proxy_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
			a := NewProxyCounter()
			a.Name = "count"
			a.Value = 1
			ormtest.AssertNoError(t, a.Save(ctx, db))
			ormtest.AssertNoError(t, a.Save(ctx, db, orm.WithForceUpdate()))
		})

		tc.RunCtx("test_force_update_on_inherited_model_without_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
			a := NewSubCounter()
			a.Name = "count"
			a.Value = 1
			ormtest.AssertNoError(t, a.Save(ctx, db))
			a.Value = 2
			ormtest.AssertNoError(t, a.Save(ctx, db, orm.WithForceUpdate()))
		})
	})

	t.Run("ForceInsertInheritanceTests", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

		tc.RunCtx("test_force_insert_not_bool_or_tuple", func(t *testing.T, ctx context.Context, db *conn.DB) {
			msg := "force_insert must be a bool or tuple."
			for _, badVal := range []any{1, "test", []int{}} {
				err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
					return NewCounter().Save(txCtx, db, orm.WithForceInsertValue(badVal))
				})
				ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
				if !strings.Contains(err.Error(), msg) {
					t.Fatalf("expected %q for %T, got %v", msg, badVal, err)
				}
			}
		})

		tc.RunCtx("test_force_insert_not_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
			err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				return NewCounter().Save(txCtx, db, orm.WithForceInsertValue([]any{struct{}{}}))
			})
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), "Invalid force_insert member.") || !strings.Contains(err.Error(), "must be a model subclass.") {
				t.Fatalf("unexpected error: %v", err)
			}

			instance := NewCounter()
			err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				return NewCounter().Save(txCtx, db, orm.WithForceInsertValue([]any{instance}))
			})
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), "Invalid force_insert member.") || !strings.Contains(err.Error(), "must be a model subclass.") {
				t.Fatalf("unexpected error: %v", err)
			}
		})

		tc.RunCtx("test_force_insert_not_base", func(t *testing.T, ctx context.Context, db *conn.DB) {
			err := NewCounter().Save(ctx, db, orm.WithForceInsertParents(SubCounterMeta))
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			want := "Invalid force_insert member. SubCounter must be a base of Counter."
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("expected %q, got %v", want, err)
			}
		})

		tc.RunCtx("test_force_insert_false", func(t *testing.T, ctx context.Context, db *conn.DB) {
			var obj *SubCounter
			ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(txCtx context.Context) error {
				var err error
				obj, err = SubCounterObjects(db).Create(txCtx, orm.KV{"pk": 1, "value": 0})
				return err
			})

			ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
				s := NewSubCounter()
				ormtest.AssertNoError(t, s.SetPK(obj.PK()))
				s.Value = 1
				return s.Save(txCtx, db)
			})
			ormtest.AssertNoError(t, obj.RefreshFromDB(ctx, db))
			if obj.Value != 1 {
				t.Fatalf("expected obj.Value=1, got %d", obj.Value)
			}

			ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
				s := NewSubCounter()
				ormtest.AssertNoError(t, s.SetPK(obj.PK()))
				s.Value = 2
				return s.Save(txCtx, db, orm.WithForceInsertValue(false))
			})
			ormtest.AssertNoError(t, obj.RefreshFromDB(ctx, db))
			if obj.Value != 2 {
				t.Fatalf("expected obj.Value=2, got %d", obj.Value)
			}

			ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
				s := NewSubCounter()
				ormtest.AssertNoError(t, s.SetPK(obj.PK()))
				s.Value = 3
				return s.Save(txCtx, db, orm.WithForceInsertParents())
			})
			ormtest.AssertNoError(t, obj.RefreshFromDB(ctx, db))
			if obj.Value != 3 {
				t.Fatalf("expected obj.Value=3, got %d", obj.Value)
			}
		})

		tc.RunCtx("test_force_insert_false_with_existing_parent", func(t *testing.T, ctx context.Context, db *conn.DB) {
			parent, err := CounterObjects(db).Create(ctx, orm.KV{"pk": 1, "value": 1})
			ormtest.AssertNoError(t, err)
			ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
				_, cErr := SubCounterObjects(db).Create(txCtx, orm.KV{"pk": parent.PK(), "value": 2})
				return cErr
			})
		})

		tc.RunCtx("test_force_insert_parent", func(t *testing.T, ctx context.Context, db *conn.DB) {
			ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(txCtx context.Context) error {
				s := NewSubCounter()
				ormtest.AssertNoError(t, s.SetPK(1))
				s.Value = 1
				return s.Save(txCtx, db, orm.WithForceInsert())
			})
			// Force insert a new parent and don't UPDATE first.
			ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
				s := NewSubCounter()
				ormtest.AssertNoError(t, s.SetPK(2))
				s.Value = 1
				return s.Save(txCtx, db, orm.WithForceInsertParents(CounterMeta))
			})
			ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
				s := NewSubCounter()
				ormtest.AssertNoError(t, s.SetPK(3))
				s.Value = 1
				return s.Save(txCtx, db, orm.WithForceInsertParents(orm.ModelBaseMeta))
			})
		})

		tc.RunCtx("test_force_insert_with_grandparent", func(t *testing.T, ctx context.Context, db *conn.DB) {
			ormtest.AssertNumQueriesCtx(t, ctx, db, 4, func(txCtx context.Context) error {
				s := NewSubSubCounter()
				ormtest.AssertNoError(t, s.SetPK(1))
				s.Value = 1
				return s.Save(txCtx, db, orm.WithForceInsert())
			})
			// Force insert parents on all levels and don't UPDATE first.
			ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(txCtx context.Context) error {
				s := NewSubSubCounter()
				ormtest.AssertNoError(t, s.SetPK(2))
				s.Value = 1
				return s.Save(txCtx, db, orm.WithForceInsertParents(orm.ModelBaseMeta))
			})
			ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(txCtx context.Context) error {
				s := NewSubSubCounter()
				ormtest.AssertNoError(t, s.SetPK(3))
				s.Value = 1
				return s.Save(txCtx, db, orm.WithForceInsertParents(CounterMeta))
			})
			// Force insert only the last parent.
			ormtest.AssertNumQueriesCtx(t, ctx, db, 4, func(txCtx context.Context) error {
				s := NewSubSubCounter()
				ormtest.AssertNoError(t, s.SetPK(4))
				s.Value = 1
				return s.Save(txCtx, db, orm.WithForceInsertParents(SubCounterMeta))
			})
		})

		tc.RunCtx("test_force_insert_with_existing_grandparent", func(t *testing.T, ctx context.Context, db *conn.DB) {
			// Force insert only the last child.
			grandparent, err := CounterObjects(db).Create(ctx, orm.KV{"pk": 1, "value": 1})
			ormtest.AssertNoError(t, err)
			ormtest.AssertNumQueriesCtx(t, ctx, db, 4, func(txCtx context.Context) error {
				s := NewSubSubCounter()
				ormtest.AssertNoError(t, s.SetPK(grandparent.PK()))
				s.Value = 1
				return s.Save(txCtx, db, orm.WithForceInsert())
			})

			// Force insert a parent, and don't force insert a grandparent.
			grandparent, err = CounterObjects(db).Create(ctx, orm.KV{"pk": 2, "value": 1})
			ormtest.AssertNoError(t, err)
			ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(txCtx context.Context) error {
				s := NewSubSubCounter()
				ormtest.AssertNoError(t, s.SetPK(grandparent.PK()))
				s.Value = 1
				return s.Save(txCtx, db, orm.WithForceInsertParents(SubCounterMeta))
			})

			// Force insert parents on all levels, grandparent conflicts.
			grandparent, err = CounterObjects(db).Create(ctx, orm.KV{"pk": 3, "value": 1})
			ormtest.AssertNoError(t, err)
			err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				s := NewSubSubCounter()
				ormtest.AssertNoError(t, s.SetPK(grandparent.PK()))
				s.Value = 1
				return s.Save(txCtx, db, orm.WithForceInsertParents(CounterMeta))
			})
			ormtest.AssertIntegrityError(t, err)
		})

		tc.RunCtx("test_force_insert_diamond_mti", func(t *testing.T, ctx context.Context, db *conn.DB) {
			// Force insert all parents.
			ormtest.AssertNumQueriesCtx(t, ctx, db, 4, func(txCtx context.Context) error {
				d := NewDiamondSubSubCounter()
				ormtest.AssertNoError(t, d.SetPK(1))
				d.Value = 1
				return d.Save(txCtx, db, orm.WithForceInsertParents(CounterMeta, SubCounterMeta, OtherSubCounterMeta))
			})
			ormtest.AssertNumQueriesCtx(t, ctx, db, 4, func(txCtx context.Context) error {
				d := NewDiamondSubSubCounter()
				ormtest.AssertNoError(t, d.SetPK(2))
				d.Value = 1
				return d.Save(txCtx, db, orm.WithForceInsertParents(orm.ModelBaseMeta))
			})
			// Force insert parents, and don't force insert a common grandparent.
			ormtest.AssertNumQueriesCtx(t, ctx, db, 5, func(txCtx context.Context) error {
				d := NewDiamondSubSubCounter()
				ormtest.AssertNoError(t, d.SetPK(3))
				d.Value = 1
				return d.Save(txCtx, db, orm.WithForceInsertParents(SubCounterMeta, OtherSubCounterMeta))
			})

			grandparent, err := CounterObjects(db).Create(ctx, orm.KV{"pk": 4, "value": 1})
			ormtest.AssertNoError(t, err)
			ormtest.AssertNumQueriesCtx(t, ctx, db, 4, func(txCtx context.Context) error {
				d := NewDiamondSubSubCounter()
				ormtest.AssertNoError(t, d.SetPK(grandparent.PK()))
				d.Value = 1
				return d.Save(txCtx, db, orm.WithForceInsertParents(SubCounterMeta, OtherSubCounterMeta))
			})

			// Force insert all parents, grandparent conflicts.
			grandparent, err = CounterObjects(db).Create(ctx, orm.KV{"pk": 5, "value": 1})
			ormtest.AssertNoError(t, err)
			err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				d := NewDiamondSubSubCounter()
				ormtest.AssertNoError(t, d.SetPK(grandparent.PK()))
				d.Value = 1
				return d.Save(txCtx, db, orm.WithForceInsertParents(orm.ModelBaseMeta))
			})
			ormtest.AssertIntegrityError(t, err)
		})
	})
}
