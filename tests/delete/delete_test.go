package delete

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func assertExists(t *testing.T, ctx context.Context, qs *orm.QuerySet[orm.Model], want bool, label string) {
	t.Helper()
	got, err := qs.Exists(ctx)
	ormtest.AssertNoError(t, err)
	if got != want {
		t.Fatalf("%s: Exists() = %v, want %v", label, got, want)
	}
}

func assertCount[T orm.Model](t *testing.T, ctx context.Context, qs *orm.QuerySet[T], want int64, label string) {
	t.Helper()
	got, err := qs.Count(ctx)
	ormtest.AssertNoError(t, err)
	if got != want {
		t.Fatalf("%s: Count() = %d, want %d", label, got, want)
	}
}

func assertProtectedError(t *testing.T, err error, wantModel string, wantFields []string, wantDescriptions []string) {
	t.Helper()
	ormtest.AssertErrorIs(t, err, dberr.ErrProtected)
	var pe *dberr.ProtectedError
	if !errors.As(err, &pe) {
		t.Fatalf("expected *dberr.ProtectedError, got %T (%v)", err, err)
	}
	msg := err.Error()
	if !strings.Contains(msg, fmt.Sprintf("Cannot delete some instances of model %q", wantModel)) {
		t.Fatalf("ProtectedError message %q missing model %q", msg, wantModel)
	}
	for _, f := range wantFields {
		if !strings.Contains(msg, f) {
			t.Fatalf("ProtectedError message %q missing field %q", msg, f)
		}
	}
	if len(wantDescriptions) > 0 {
		got := append([]string(nil), pe.Descriptions...)
		want := append([]string(nil), wantDescriptions...)
		ormtest.AssertValuesEqual(t, got, want, false)
	}
}

func assertRestrictedError(t *testing.T, err error, wantModel string, wantFields []string, wantDescriptions []string) {
	t.Helper()
	ormtest.AssertErrorIs(t, err, dberr.ErrRestricted)
	var re *dberr.RestrictedError
	if !errors.As(err, &re) {
		t.Fatalf("expected *dberr.RestrictedError, got %T (%v)", err, err)
	}
	msg := err.Error()
	if !strings.Contains(msg, fmt.Sprintf("Cannot delete some instances of model %q", wantModel)) {
		t.Fatalf("RestrictedError message %q missing model %q", msg, wantModel)
	}
	for _, f := range wantFields {
		if !strings.Contains(msg, f) {
			t.Fatalf("RestrictedError message %q missing field %q", msg, f)
		}
	}
	if len(wantDescriptions) > 0 {
		got := append([]string(nil), re.Descriptions...)
		want := append([]string(nil), wantDescriptions...)
		ormtest.AssertValuesEqual(t, got, want, false)
	}
}

func assertDeletedCountsEqual(t *testing.T, got, want map[string]int64) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("deleted_objs mismatch: got %v, want %v", got, want)
	}
}

// TestOnDeleteTests ports Django's delete.tests.OnDeleteTests (27 tests).
func TestOnDeleteTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	runSubtest := func(name string, fn func(t *testing.T, ctx context.Context, db *conn.DB, defaultR int64)) {
		tc.RunCtx(name, func(t *testing.T, ctx context.Context, db *conn.DB) {
			cleanup := RegisterDeleteHooks(ctx, db)
			defer cleanup()
			defaultR, err := GetDefaultR(ctx, db)
			ormtest.AssertNoError(t, err)
			fn(t, ctx, db, defaultR)
		})
	}

	runSubtest("test_auto", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		a, err := CreateA(ctx, db, "auto")
		ormtest.AssertNoError(t, err)
		auto, err := a.Auto(ctx, db)
		ormtest.AssertNoError(t, err)
		_, _, err = auto.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		exists, err := AObjects(db).Filter(orm.KV{"name": "auto"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if exists {
			t.Fatalf("expected A(name='auto') to be deleted")
		}
	})

	runSubtest("test_non_callable", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		for _, field := range []orm.Field{
			orm.NewForeignKey("self_fk", "self", orm.WithOnDelete("")),
			orm.NewOneToOneField("self_o2o", "self", orm.WithOnDelete("")),
		} {
			reg := orm.NewRegistry()
			m := &orm.ModelMeta{
				AppLabel:   "delete_non_callable",
				ObjectName: "SelfRef",
				LocalFields: []orm.Field{
					orm.NewAutoField("id", orm.WithPrimaryKey()),
					field,
				},
			}
			err := reg.Register(m)
			ormtest.AssertNoError(t, err)
			err = reg.Finalize()
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), "on_delete must be callable.") {
				t.Fatalf("expected 'on_delete must be callable.', got %v", err)
			}
		}
	})

	runSubtest("test_auto_nullable", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		a, err := CreateA(ctx, db, "auto_nullable")
		ormtest.AssertNoError(t, err)
		autoNullable, err := a.AutoNullable(ctx, db)
		ormtest.AssertNoError(t, err)
		_, _, err = autoNullable.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		exists, err := AObjects(db).Filter(orm.KV{"name": "auto_nullable"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if exists {
			t.Fatalf("expected A(name='auto_nullable') to be deleted")
		}
	})

	runSubtest("test_setvalue", func(t *testing.T, ctx context.Context, db *conn.DB, defaultR int64) {
		a, err := CreateA(ctx, db, "setvalue")
		ormtest.AssertNoError(t, err)
		sv, err := a.Setvalue(ctx, db)
		ormtest.AssertNoError(t, err)
		_, _, err = sv.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		a, err = AObjects(db).Get(ctx, orm.KV{"pk": a.PK()})
		ormtest.AssertNoError(t, err)
		if a.SetvalueID != defaultR {
			t.Fatalf("expected a.SetvalueID = %d, got %d", defaultR, a.SetvalueID)
		}
	})

	runSubtest("test_setnull", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		a, err := CreateA(ctx, db, "setnull")
		ormtest.AssertNoError(t, err)
		sn, err := a.Setnull(ctx, db)
		ormtest.AssertNoError(t, err)
		_, _, err = sn.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		a, err = AObjects(db).Get(ctx, orm.KV{"pk": a.PK()})
		ormtest.AssertNoError(t, err)
		if a.SetnullID.Valid {
			t.Fatalf("expected a.SetnullID to be null, got %v", a.SetnullID)
		}
	})

	runSubtest("test_setdefault", func(t *testing.T, ctx context.Context, db *conn.DB, defaultR int64) {
		a, err := CreateA(ctx, db, "setdefault")
		ormtest.AssertNoError(t, err)
		sd, err := a.Setdefault(ctx, db)
		ormtest.AssertNoError(t, err)
		_, _, err = sd.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		a, err = AObjects(db).Get(ctx, orm.KV{"pk": a.PK()})
		ormtest.AssertNoError(t, err)
		if a.SetdefaultID != defaultR {
			t.Fatalf("expected a.SetdefaultID = %d, got %d", defaultR, a.SetdefaultID)
		}
	})

	runSubtest("test_setdefault_none", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		a, err := CreateA(ctx, db, "setdefault_none")
		ormtest.AssertNoError(t, err)
		sdn, err := a.SetdefaultNone(ctx, db)
		ormtest.AssertNoError(t, err)
		_, _, err = sdn.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		a, err = AObjects(db).Get(ctx, orm.KV{"pk": a.PK()})
		ormtest.AssertNoError(t, err)
		if a.SetdefaultNoneID.Valid {
			t.Fatalf("expected a.SetdefaultNoneID to be null, got %v", a.SetdefaultNoneID)
		}
	})

	runSubtest("test_cascade", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		a, err := CreateA(ctx, db, "cascade")
		ormtest.AssertNoError(t, err)
		c, err := a.Cascade(ctx, db)
		ormtest.AssertNoError(t, err)
		_, _, err = c.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		exists, err := AObjects(db).Filter(orm.KV{"name": "cascade"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if exists {
			t.Fatalf("expected A(name='cascade') to be deleted")
		}
	})

	runSubtest("test_cascade_nullable", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		a, err := CreateA(ctx, db, "cascade_nullable")
		ormtest.AssertNoError(t, err)
		cn, err := a.CascadeNullable(ctx, db)
		ormtest.AssertNoError(t, err)
		_, _, err = cn.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		exists, err := AObjects(db).Filter(orm.KV{"name": "cascade_nullable"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if exists {
			t.Fatalf("expected A(name='cascade_nullable') to be deleted")
		}
	})

	runSubtest("test_protect", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		a, err := CreateA(ctx, db, "protect")
		ormtest.AssertNoError(t, err)
		p, err := a.Protect(ctx, db)
		ormtest.AssertNoError(t, err)
		_, _, err = p.Delete(ctx, db)
		assertProtectedError(t, err, "R", []string{"'A.protect'"}, []string{fmt.Sprintf("A(%v)", a.PK())})
	})

	runSubtest("test_protect_multiple", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		a, err := CreateA(ctx, db, "protect")
		ormtest.AssertNoError(t, err)
		p, err := a.Protect(ctx, db)
		ormtest.AssertNoError(t, err)
		b, err := BObjects(db).Create(ctx, orm.KV{"protect": p})
		ormtest.AssertNoError(t, err)
		_, _, err = p.Delete(ctx, db)
		assertProtectedError(t, err, "R", []string{"'A.protect'", "'B.protect'"}, []string{
			fmt.Sprintf("A(%v)", a.PK()),
			fmt.Sprintf("B(%v)", b.PK()),
		})
	})

	runSubtest("test_protect_path", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		a, err := CreateA(ctx, db, "protect")
		ormtest.AssertNoError(t, err)
		prot, err := a.Protect(ctx, db)
		ormtest.AssertNoError(t, err)
		p, err := PObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		prot.SetP(p)
		ormtest.AssertNoError(t, prot.Save(ctx, db))
		_, _, err = p.Delete(ctx, db)
		assertProtectedError(t, err, "P", []string{"'R.p'"}, []string{fmt.Sprintf("A(%v)", a.PK())})
	})

	runSubtest("test_do_nothing", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		replacementR, err := RObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		disconnect := orm.ConnectPreDelete(nil, func(txCtx context.Context, meta *orm.ModelMeta, instance orm.Model) error {
			if r, ok := instance.(*R); ok {
				mgr, err := r.DonothingSet(db)
				if err != nil {
					return err
				}
				_, err = mgr.All().Update(txCtx, orm.KV{"donothing": replacementR})
				return err
			}
			return nil
		})
		defer disconnect()

		a, err := CreateA(ctx, db, "do_nothing")
		ormtest.AssertNoError(t, err)
		dn, err := a.Donothing(ctx, db)
		ormtest.AssertNoError(t, err)
		_, _, err = dn.Delete(ctx, db)
		ormtest.AssertNoError(t, err)

		a, err = AObjects(db).Get(ctx, orm.KV{"pk": a.PK()})
		ormtest.AssertNoError(t, err)
		gotDN, err := a.Donothing(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotDN, replacementR) {
			t.Fatalf("expected donothing=%v, got %v", replacementR.PK(), gotDN.PK())
		}
	})

	runSubtest("test_do_nothing_qscount", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		b, err := BaseObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			_, _, err := b.Delete(txCtx, db)
			return err
		})
		assertCount(t, ctx, BaseObjects(db).All(), 0, "Base")
	})

	runSubtest("test_inheritance_cascade_up", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		child, err := RChildObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		_, _, err = child.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		exists, err := RObjects(db).Filter(orm.KV{"pk": child.PK()}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if exists {
			t.Fatalf("expected parent R to be deleted")
		}
	})

	runSubtest("test_inheritance_cascade_down", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		child, err := RChildObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		parent, err := child.RPtr(ctx, db)
		ormtest.AssertNoError(t, err)
		_, _, err = parent.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		exists, err := RChildObjects(db).Filter(orm.KV{"pk": child.PK()}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if exists {
			t.Fatalf("expected RChild to be deleted")
		}
	})

	runSubtest("test_cascade_from_child", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		a, err := CreateA(ctx, db, "child")
		ormtest.AssertNoError(t, err)
		child, err := a.Child(ctx, db)
		ormtest.AssertNoError(t, err)
		_, _, err = child.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		existsA, err := AObjects(db).Filter(orm.KV{"name": "child"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if existsA {
			t.Fatalf("expected A(name='child') to be deleted")
		}
		existsR, err := RObjects(db).Filter(orm.KV{"pk": a.ChildID}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if existsR {
			t.Fatalf("expected R(pk=%d) to be deleted", a.ChildID)
		}
	})

	runSubtest("test_cascade_from_parent", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		a, err := CreateA(ctx, db, "child")
		ormtest.AssertNoError(t, err)
		r, err := RObjects(db).Get(ctx, orm.KV{"pk": a.ChildID})
		ormtest.AssertNoError(t, err)
		_, _, err = r.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		existsA, err := AObjects(db).Filter(orm.KV{"name": "child"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if existsA {
			t.Fatalf("expected A(name='child') to be deleted")
		}
		existsChild, err := RChildObjects(db).Filter(orm.KV{"pk": a.ChildID}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if existsChild {
			t.Fatalf("expected RChild(pk=%d) to be deleted", a.ChildID)
		}
	})

	runSubtest("test_setnull_from_child", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		a, err := CreateA(ctx, db, "child_setnull")
		ormtest.AssertNoError(t, err)
		childSetnullID := a.ChildSetnullID.V
		cs, err := a.ChildSetnull(ctx, db)
		ormtest.AssertNoError(t, err)
		_, _, err = cs.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		existsR, err := RObjects(db).Filter(orm.KV{"pk": childSetnullID}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if existsR {
			t.Fatalf("expected R(pk=%d) to be deleted", childSetnullID)
		}
		a, err = AObjects(db).Get(ctx, orm.KV{"pk": a.PK()})
		ormtest.AssertNoError(t, err)
		if a.ChildSetnullID.Valid {
			t.Fatalf("expected a.ChildSetnullID to be null, got %v", a.ChildSetnullID)
		}
	})

	runSubtest("test_setnull_from_parent", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		a, err := CreateA(ctx, db, "child_setnull")
		ormtest.AssertNoError(t, err)
		childSetnullID := a.ChildSetnullID.V
		r, err := RObjects(db).Get(ctx, orm.KV{"pk": childSetnullID})
		ormtest.AssertNoError(t, err)
		_, _, err = r.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		existsChild, err := RChildObjects(db).Filter(orm.KV{"pk": childSetnullID}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if existsChild {
			t.Fatalf("expected RChild(pk=%d) to be deleted", childSetnullID)
		}
		a, err = AObjects(db).Get(ctx, orm.KV{"pk": a.PK()})
		ormtest.AssertNoError(t, err)
		if a.ChildSetnullID.Valid {
			t.Fatalf("expected a.ChildSetnullID to be null, got %v", a.ChildSetnullID)
		}
	})

	runSubtest("test_o2o_setnull", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		a, err := CreateA(ctx, db, "o2o_setnull")
		ormtest.AssertNoError(t, err)
		o2o, err := a.O2oSetnull(ctx, db)
		ormtest.AssertNoError(t, err)
		_, _, err = o2o.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		a, err = AObjects(db).Get(ctx, orm.KV{"pk": a.PK()})
		ormtest.AssertNoError(t, err)
		if a.O2oSetnullID.Valid {
			t.Fatalf("expected a.O2oSetnullID to be null, got %v", a.O2oSetnullID)
		}
	})

	runSubtest("test_restrict", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		a, err := CreateA(ctx, db, "restrict")
		ormtest.AssertNoError(t, err)
		r, err := a.Restrict(ctx, db)
		ormtest.AssertNoError(t, err)
		_, _, err = r.Delete(ctx, db)
		assertRestrictedError(t, err, "R", []string{"'A.restrict'"}, []string{fmt.Sprintf("A(%v)", a.PK())})
	})

	runSubtest("test_restrict_multiple", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		a, err := CreateA(ctx, db, "restrict")
		ormtest.AssertNoError(t, err)
		r, err := a.Restrict(ctx, db)
		ormtest.AssertNoError(t, err)
		b3, err := B3Objects(db).Create(ctx, orm.KV{"restrict": r})
		ormtest.AssertNoError(t, err)
		_, _, err = r.Delete(ctx, db)
		assertRestrictedError(t, err, "R", []string{"'A.restrict'", "'B3.restrict'"}, []string{
			fmt.Sprintf("A(%v)", a.PK()),
			fmt.Sprintf("B3(%v)", b3.PK()),
		})
	})

	runSubtest("test_restrict_path_cascade_indirect", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		a, err := CreateA(ctx, db, "restrict")
		ormtest.AssertNoError(t, err)
		r, err := a.Restrict(ctx, db)
		ormtest.AssertNoError(t, err)
		restrictID := a.RestrictID.V
		p, err := PObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		r.SetP(p)
		ormtest.AssertNoError(t, r.Save(ctx, db))
		_, _, err = p.Delete(ctx, db)
		assertRestrictedError(t, err, "P", []string{"'A.restrict'"}, []string{fmt.Sprintf("A(%v)", a.PK())})

		// Object referenced also with CASCADE relationship can be deleted.
		casc, err := a.Cascade(ctx, db)
		ormtest.AssertNoError(t, err)
		casc.SetP(p)
		ormtest.AssertNoError(t, casc.Save(ctx, db))
		_, _, err = p.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		existsA, err := AObjects(db).Filter(orm.KV{"name": "restrict"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if existsA {
			t.Fatalf("expected A(name='restrict') to be deleted")
		}
		existsR, err := RObjects(db).Filter(orm.KV{"pk": restrictID}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if existsR {
			t.Fatalf("expected R(pk=%d) to be deleted", restrictID)
		}
	})

	runSubtest("test_restrict_path_cascade_direct", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		a, err := CreateA(ctx, db, "restrict")
		ormtest.AssertNoError(t, err)
		restrictID := a.RestrictID.V
		r, err := a.Restrict(ctx, db)
		ormtest.AssertNoError(t, err)
		p, err := PObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		r.SetP(p)
		ormtest.AssertNoError(t, r.Save(ctx, db))
		a.SetCascadeP(p)
		ormtest.AssertNoError(t, a.Save(ctx, db))
		_, _, err = p.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		existsA, err := AObjects(db).Filter(orm.KV{"name": "restrict"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if existsA {
			t.Fatalf("expected A(name='restrict') to be deleted")
		}
		existsR, err := RObjects(db).Filter(orm.KV{"pk": restrictID}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if existsR {
			t.Fatalf("expected R(pk=%d) to be deleted", restrictID)
		}
	})

	runSubtest("test_restrict_path_cascade_indirect_diamond", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		deleteTop, err := DeleteTopObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		b1, err := B1Objects(db).Create(ctx, orm.KV{"delete_top": deleteTop})
		ormtest.AssertNoError(t, err)
		b2, err := B2Objects(db).Create(ctx, orm.KV{"delete_top": deleteTop})
		ormtest.AssertNoError(t, err)
		deleteBottom, err := DeleteBottomObjects(db).Create(ctx, orm.KV{"b1": b1, "b2": b2})
		ormtest.AssertNoError(t, err)

		_, _, err = b1.Delete(ctx, db)
		assertRestrictedError(t, err, "B1", []string{"'DeleteBottom.b1'"}, []string{fmt.Sprintf("DeleteBottom(%v)", deleteBottom.PK())})

		assertCount(t, ctx, DeleteTopObjects(db).All(), 1, "DeleteTop")
		assertCount(t, ctx, B1Objects(db).All(), 1, "B1")
		assertCount(t, ctx, B2Objects(db).All(), 1, "B2")
		assertCount(t, ctx, DeleteBottomObjects(db).All(), 1, "DeleteBottom")

		// Object referenced also with CASCADE relationship can be deleted.
		_, _, err = deleteTop.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, DeleteTopObjects(db).All(), 0, "DeleteTop")
		assertCount(t, ctx, B1Objects(db).All(), 0, "B1")
		assertCount(t, ctx, B2Objects(db).All(), 0, "B2")
		assertCount(t, ctx, DeleteBottomObjects(db).All(), 0, "DeleteBottom")
	})

	runSubtest("test_restrict_gfk_no_fast_delete", func(t *testing.T, ctx context.Context, db *conn.DB, _ int64) {
		deleteTop, err := DeleteTopObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		ctDeleteTop, err := orm.GetOrCreateContentTypeForModel(ctx, db, DeleteTopMeta)
		ormtest.AssertNoError(t, err)
		genericB1, err := GenericB1Objects(db).Create(ctx, orm.KV{
			"content_type": ctDeleteTop,
			"object_id":    deleteTop.ID,
		})
		ormtest.AssertNoError(t, err)
		genericB2, err := GenericB2Objects(db).Create(ctx, orm.KV{
			"content_type": ctDeleteTop,
			"object_id":    deleteTop.ID,
		})
		ormtest.AssertNoError(t, err)
		ctGenericB2, err := orm.GetOrCreateContentTypeForModel(ctx, db, GenericB2Meta)
		ormtest.AssertNoError(t, err)
		genericDeleteBottom, err := GenericDeleteBottomObjects(db).Create(ctx, orm.KV{
			"generic_b1":   genericB1,
			"content_type": ctGenericB2,
			"object_id":    genericB2.ID,
		})
		ormtest.AssertNoError(t, err)

		_, _, err = genericB1.Delete(ctx, db)
		assertRestrictedError(t, err, "GenericB1", []string{"'GenericDeleteBottom.generic_b1'"}, []string{fmt.Sprintf("GenericDeleteBottom(%v)", genericDeleteBottom.PK())})

		assertCount(t, ctx, DeleteTopObjects(db).All(), 1, "DeleteTop")
		assertCount(t, ctx, GenericB1Objects(db).All(), 1, "GenericB1")
		assertCount(t, ctx, GenericB2Objects(db).All(), 1, "GenericB2")
		assertCount(t, ctx, GenericDeleteBottomObjects(db).All(), 1, "GenericDeleteBottom")

		// Object referenced also with CASCADE relationship can be deleted.
		_, _, err = deleteTop.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, DeleteTopObjects(db).All(), 0, "DeleteTop")
		assertCount(t, ctx, GenericB1Objects(db).All(), 0, "GenericB1")
		assertCount(t, ctx, GenericB2Objects(db).All(), 0, "GenericB2")
		assertCount(t, ctx, GenericDeleteBottomObjects(db).All(), 0, "GenericDeleteBottom")
	})
}

// TestDeletionTests ports Django's delete.tests.DeletionTests (18 tests).
func TestDeletionTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	runSubtest := func(name string, fn func(t *testing.T, ctx context.Context, db *conn.DB)) {
		tc.RunCtx(name, func(t *testing.T, ctx context.Context, db *conn.DB) {
			cleanup := RegisterDeleteHooks(ctx, db)
			defer cleanup()
			fn(t, ctx, db)
		})
	}

	runSubtest("test_sliced_queryset", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, _, err := MObjects(db).All().Slice(0, 5).Delete(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Cannot use 'limit' or 'offset' with delete().") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runSubtest("test_pk_none", func(t *testing.T, ctx context.Context, db *conn.DB) {
		m := NewM()
		_, _, err := m.Delete(ctx, db)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "M object can't be deleted because its id attribute is set to None.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runSubtest("test_m2m", func(t *testing.T, ctx context.Context, db *conn.DB) {
		m, err := MObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		r, err := RObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		_, err = MRObjects(db).Create(ctx, orm.KV{"m": m, "r": r})
		ormtest.AssertNoError(t, err)
		_, _, err = r.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, MRObjects(db).All(), 0, "MR after r.Delete")

		r, err = RObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		_, err = MRObjects(db).Create(ctx, orm.KV{"m": m, "r": r})
		ormtest.AssertNoError(t, err)
		_, _, err = m.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, MRObjects(db).All(), 0, "MR after m.Delete")

		m, err = MObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		r, err = RObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		m2mMgr, err := m.M2m(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, m2mMgr.Add(ctx, r))
		_, _, err = r.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		m2mField, err := MMeta.GetField("m2m")
		ormtest.AssertNoError(t, err)
		throughMeta := m2mField.(*orm.ManyToManyField).Through
		throughMgr := orm.NewManager[orm.Model](db, throughMeta)
		assertCount(t, ctx, throughMgr.All(), 0, "through after r.Delete")

		r, err = RObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, m2mMgr.Add(ctx, r))
		_, _, err = m.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, throughMgr.All(), 0, "through after m.Delete")

		m, err = MObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		r, err = RObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		_, err = MRNullObjects(db).Create(ctx, orm.KV{"m": m, "r": r})
		ormtest.AssertNoError(t, err)
		_, _, err = r.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, MRNullObjects(db).All(), 1, "MRNull exists")
		throughNullMgr, err := m.M2mThroughNull(db)
		ormtest.AssertNoError(t, err)
		cnt, err := throughNullMgr.All().Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected m.m2m_through_null to be empty, got %d", cnt)
		}
	})

	runSubtest("test_bulk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r, err := RObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		s, err := SObjects(db).Create(ctx, orm.KV{"r": r})
		ormtest.AssertNoError(t, err)
		for i := 0; i < 2*orm.GetIteratorChunkSize; i++ {
			_, err := TObjects(db).Create(ctx, orm.KV{"s": s})
			ormtest.AssertNoError(t, err)
		}
		// 1 (select related T instances)
		// + 1 (fast-delete related U instances)
		// + 2 (delete T instances in batches of GetIteratorChunkSize)
		// + 1 (delete s)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 5, func(txCtx context.Context) error {
			_, _, err := s.Delete(txCtx, db)
			return err
		})
		assertCount(t, ctx, SObjects(db).All(), 0, "S")
	})

	runSubtest("test_instance_update", func(t *testing.T, ctx context.Context, db *conn.DB) {
		cleanup := RegisterDeleteHooks(ctx, db)
		defer cleanup()

		var deleted []orm.Model
		var relatedSetnullSets [][]int64

		disconnect := orm.ConnectPreDelete(nil, func(txCtx context.Context, meta *orm.ModelMeta, instance orm.Model) error {
			deleted = append(deleted, instance)
			if r, ok := instance.(*R); ok {
				mgr, err := r.SetnullSet(db)
				if err != nil {
					return err
				}
				items, err := mgr.All().Fetch(txCtx)
				if err != nil {
					return err
				}
				pks := make([]int64, 0, len(items))
				for _, item := range items {
					pks = append(pks, item.(*A).ID)
				}
				relatedSetnullSets = append(relatedSetnullSets, pks)
			}
			return nil
		})
		defer disconnect()

		a, err := CreateA(ctx, db, "update_setnull")
		ormtest.AssertNoError(t, err)
		sn, err := a.Setnull(ctx, db)
		ormtest.AssertNoError(t, err)
		_, _, err = sn.Delete(ctx, db)
		ormtest.AssertNoError(t, err)

		a, err = CreateA(ctx, db, "update_cascade")
		ormtest.AssertNoError(t, err)
		casc, err := a.Cascade(ctx, db)
		ormtest.AssertNoError(t, err)
		_, _, err = casc.Delete(ctx, db)
		ormtest.AssertNoError(t, err)

		for _, obj := range deleted {
			if pk := obj.PK(); pk != int64(0) {
				t.Fatalf("expected deleted instance %T to have cleared pk (0), got %v", obj, pk)
			}
			if !obj.State().Adding {
				t.Fatalf("expected deleted instance %T State().Adding == true", obj)
			}
		}
		for _, pkList := range relatedSetnullSets {
			if len(pkList) == 0 {
				continue
			}
			items, err := AObjects(db).Filter(orm.KV{"id__in": pkList}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			for _, item := range items {
				if item.SetnullID.Valid {
					t.Fatalf("expected item.SetnullID to be null, got %v", item.SetnullID)
				}
			}
		}
	})

	runSubtest("test_deletion_order", func(t *testing.T, ctx context.Context, db *conn.DB) {
		type orderEntry struct {
			model *orm.ModelMeta
			pk    int64
		}
		var preDeleteOrder []orderEntry
		var postDeleteOrder []orderEntry

		discPost := orm.ConnectPostDelete(nil, func(_ context.Context, meta *orm.ModelMeta, instance orm.Model) error {
			preDeleteOrder = append(preDeleteOrder, orderEntry{model: meta, pk: instance.PK().(int64)})
			return nil
		})
		defer discPost()
		discPre := orm.ConnectPreDelete(nil, func(_ context.Context, meta *orm.ModelMeta, instance orm.Model) error {
			postDeleteOrder = append(postDeleteOrder, orderEntry{model: meta, pk: instance.PK().(int64)})
			return nil
		})
		defer discPre()

		r, err := RObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		s1, err := SObjects(db).Create(ctx, orm.KV{"r": r})
		ormtest.AssertNoError(t, err)
		s2, err := SObjects(db).Create(ctx, orm.KV{"r": r})
		ormtest.AssertNoError(t, err)
		t1, err := TObjects(db).Create(ctx, orm.KV{"s": s1})
		ormtest.AssertNoError(t, err)
		t2, err := TObjects(db).Create(ctx, orm.KV{"s": s2})
		ormtest.AssertNoError(t, err)
		rchild, err := RChildObjects(db).Create(ctx, orm.KV{"r_ptr": r})
		ormtest.AssertNoError(t, err)
		rPK := r.ID

		_, _, err = r.Delete(ctx, db)
		ormtest.AssertNoError(t, err)

		wantPre := []orderEntry{
			{RChildMeta, rchild.ID},
			{TMeta, t2.ID},
			{TMeta, t1.ID},
			{SMeta, s2.ID},
			{SMeta, s1.ID},
			{RMeta, rPK},
		}
		wantPost := []orderEntry{
			{RChildMeta, rchild.ID},
			{TMeta, t1.ID},
			{TMeta, t2.ID},
			{SMeta, s1.ID},
			{SMeta, s2.ID},
			{RMeta, rPK},
		}
		ormtest.AssertValuesEqual(t, preDeleteOrder, wantPre, true)
		ormtest.AssertValuesEqual(t, postDeleteOrder, wantPost, true)
	})

	runSubtest("test_relational_post_delete_signals_happen_before_parent_object", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var deletions []int64
		disconnect := orm.ConnectPostDelete(SMeta, func(txCtx context.Context, meta *orm.ModelMeta, instance orm.Model) error {
			sInst, ok := instance.(*S)
			if !ok {
				t.Fatalf("expected *S, got %T", instance)
			}
			exists, err := RObjects(db).Filter(orm.KV{"pk": sInst.RID}).Exists(txCtx)
			if err != nil {
				return err
			}
			if !exists {
				t.Fatalf("expected parent R(%d) to still exist in S post_delete", sInst.RID)
			}
			deletions = append(deletions, sInst.ID)
			return nil
		})
		defer disconnect()

		r, err := RObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		s, err := SObjects(db).Create(ctx, orm.KV{"r": r})
		ormtest.AssertNoError(t, err)
		sID := s.ID

		_, _, err = r.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, deletions, []int64{sID}, true)
	})

	runSubtest("test_can_defer_constraint_checks", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().CanDeferConstraintChecks() {
			t.Skip("backend does not support can_defer_constraint_checks")
		}
		av, err := AvatarObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		u, err := UserObjects(db).Create(ctx, orm.KV{"avatar": av})
		ormtest.AssertNoError(t, err)
		a, err := AvatarObjects(db).Get(ctx, orm.KV{"pk": u.AvatarID.V})
		ormtest.AssertNoError(t, err)

		var calls []string
		disconnect := orm.ConnectPostDelete(UserMeta, func(_ context.Context, _ *orm.ModelMeta, _ orm.Model) error {
			calls = append(calls, "")
			return nil
		})
		defer disconnect()

		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(txCtx context.Context) error {
			_, _, err := a.Delete(txCtx, db)
			return err
		})
		assertCount(t, ctx, UserObjects(db).All(), 0, "User")
		assertCount(t, ctx, AvatarObjects(db).All(), 0, "Avatar")
		if len(calls) != 1 {
			t.Fatalf("expected 1 post_delete call, got %d", len(calls))
		}
	})

	runSubtest("test_cannot_defer_constraint_checks", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if db.Features().CanDeferConstraintChecks() {
			t.Skip("backend supports can_defer_constraint_checks")
		}
		av, err := AvatarObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		u, err := UserObjects(db).Create(ctx, orm.KV{"avatar": av})
		ormtest.AssertNoError(t, err)
		a, err := AvatarObjects(db).Get(ctx, orm.KV{"pk": u.AvatarID.V})
		ormtest.AssertNoError(t, err)

		var calls []string
		disconnect := orm.ConnectPostDelete(UserMeta, func(_ context.Context, _ *orm.ModelMeta, _ orm.Model) error {
			calls = append(calls, "")
			return nil
		})
		defer disconnect()

		ormtest.AssertNumQueriesCtx(t, ctx, db, 4, func(txCtx context.Context) error {
			_, _, err := a.Delete(txCtx, db)
			return err
		})
		assertCount(t, ctx, UserObjects(db).All(), 0, "User")
		assertCount(t, ctx, AvatarObjects(db).All(), 0, "Avatar")
		if len(calls) != 1 {
			t.Fatalf("expected 1 post_delete call, got %d", len(calls))
		}
	})

	runSubtest("test_hidden_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r, err := RObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		h, err := HiddenUserObjects(db).Create(ctx, orm.KV{"r": r})
		ormtest.AssertNoError(t, err)
		_, err = HiddenUserProfileObjects(db).Create(ctx, orm.KV{"user": h})
		ormtest.AssertNoError(t, err)

		_, _, err = r.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, HiddenUserProfileObjects(db).All(), 0, "HiddenUserProfile")
	})

	runSubtest("test_large_delete", func(t *testing.T, ctx context.Context, db *conn.DB) {
		const testSize = 2000
		objs := make([]*Avatar, testSize)
		for i := 0; i < testSize; i++ {
			objs[i] = NewAvatar()
		}
		_, err := AvatarObjects(db).BulkCreate(ctx, objs)
		ormtest.AssertNoError(t, err)

		batchSize := db.Features().MaxQueryParams()
		if batchSize <= 0 {
			batchSize = testSize
		}
		batches := int(math.Ceil(float64(len(objs)) / float64(batchSize)))
		fetchesToMem := 1 + batches
		queries := fetchesToMem + testSize/orm.GetIteratorChunkSize
		ormtest.AssertNumQueriesCtx(t, ctx, db, queries, func(txCtx context.Context) error {
			_, _, err := AvatarObjects(db).All().Delete(txCtx)
			return err
		})
		assertCount(t, ctx, AvatarObjects(db).All(), 0, "Avatar")
	})

	runSubtest("test_large_delete_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		const testSize = 2000
		r, err := RObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		s, err := SObjects(db).Create(ctx, orm.KV{"r": r})
		ormtest.AssertNoError(t, err)
		tObjs := make([]*T, testSize)
		for i := 0; i < testSize; i++ {
			tObj := NewT()
			tObj.SetS(s)
			tObjs[i] = tObj
		}
		_, err = TObjects(db).BulkCreate(ctx, tObjs)
		ormtest.AssertNoError(t, err)

		batchSize := db.Features().MaxQueryParams()
		if batchSize <= 0 || batchSize > testSize {
			batchSize = testSize
		}
		expectedNumQueries := int(math.Ceil(float64(testSize) / float64(batchSize)))
		expectedNumQueries += int(math.Ceil(float64(testSize)/float64(orm.GetIteratorChunkSize))) + 2

		ormtest.AssertNumQueriesCtx(t, ctx, db, expectedNumQueries, func(txCtx context.Context) error {
			_, _, err := s.Delete(txCtx, db)
			return err
		})
		assertCount(t, ctx, SObjects(db).All(), 0, "S")
		assertCount(t, ctx, TObjects(db).All(), 0, "T")
	})

	runSubtest("test_delete_with_keeping_parents", func(t *testing.T, ctx context.Context, db *conn.DB) {
		child, err := RChildObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		parentID := child.RPtrID
		_, _, err = child.Delete(ctx, db, orm.WithKeepParents())
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, RChildObjects(db).Filter(orm.KV{"id": child.ID}), 0, "RChild")
		assertCount(t, ctx, RObjects(db).Filter(orm.KV{"id": parentID}), 1, "R parent kept")
	})

	runSubtest("test_delete_with_keeping_parents_relationships", func(t *testing.T, ctx context.Context, db *conn.DB) {
		child, err := RChildObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		parentID := child.RPtrID
		rPtr, err := child.RPtr(ctx, db)
		ormtest.AssertNoError(t, err)
		s1, err := SObjects(db).Create(ctx, orm.KV{"r": rPtr})
		ormtest.AssertNoError(t, err)

		_, _, err = child.Delete(ctx, db, orm.WithKeepParents())
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, RChildObjects(db).Filter(orm.KV{"id": child.ID}), 0, "RChild")
		assertCount(t, ctx, RObjects(db).Filter(orm.KV{"id": parentID}), 1, "R parent kept")
		assertCount(t, ctx, SObjects(db).Filter(orm.KV{"pk": s1.PK()}), 1, "S on R kept")

		childchild, err := RChildChildObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		rcPtr, err := childchild.RchildPtr(ctx, db)
		ormtest.AssertNoError(t, err)
		ccParentID := rcPtr.RPtrID
		ccChildID := childchild.RchildPtrID
		ccRPtr, err := rcPtr.RPtr(ctx, db)
		ormtest.AssertNoError(t, err)
		s2, err := SObjects(db).Create(ctx, orm.KV{"r": ccRPtr})
		ormtest.AssertNoError(t, err)

		_, _, err = childchild.Delete(ctx, db, orm.WithKeepParents())
		ormtest.AssertNoError(t, err)
		assertCount(t, ctx, RChildChildObjects(db).Filter(orm.KV{"id": childchild.ID}), 0, "RChildChild")
		assertCount(t, ctx, RChildObjects(db).Filter(orm.KV{"id": ccChildID}), 1, "RChild kept")
		assertCount(t, ctx, RObjects(db).Filter(orm.KV{"id": ccParentID}), 1, "R kept")
		assertCount(t, ctx, SObjects(db).Filter(orm.KV{"pk": s2.PK()}), 1, "S on grandparent R kept")
	})

	runSubtest("test_queryset_delete_returns_num_rows", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := AvatarObjects(db).BulkCreate(ctx, []*Avatar{
			{Desc: types.Some("a")},
			{Desc: types.Some("b")},
			{Desc: types.Some("c")},
		})
		ormtest.AssertNoError(t, err)
		avatarsCount, err := AvatarObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		deleted, _, err := AvatarObjects(db).All().Delete(ctx)
		ormtest.AssertNoError(t, err)
		if deleted != avatarsCount {
			t.Fatalf("expected deleted=%d, got %d", avatarsCount, deleted)
		}

		r, err := RObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		h1, err := HiddenUserObjects(db).Create(ctx, orm.KV{"r": r})
		ormtest.AssertNoError(t, err)
		_, err = HiddenUserObjects(db).Create(ctx, orm.KV{"r": r})
		ormtest.AssertNoError(t, err)
		_, err = HiddenUserProfileObjects(db).Create(ctx, orm.KV{"user": h1})
		ormtest.AssertNoError(t, err)

		rCnt, err := RObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		huCnt, err := HiddenUserObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		hupCnt, err := HiddenUserProfileObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		existedObjs := map[string]int64{
			RMeta.Label():                 rCnt,
			HiddenUserMeta.Label():        huCnt,
			HiddenUserProfileMeta.Label(): hupCnt,
		}
		_, deletedObjs, err := RObjects(db).All().Delete(ctx)
		ormtest.AssertNoError(t, err)
		assertDeletedCountsEqual(t, deletedObjs, existedObjs)
	})

	runSubtest("test_model_delete_returns_num_rows", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r, err := RObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		h1, err := HiddenUserObjects(db).Create(ctx, orm.KV{"r": r})
		ormtest.AssertNoError(t, err)
		h2, err := HiddenUserObjects(db).Create(ctx, orm.KV{"r": r})
		ormtest.AssertNoError(t, err)
		_, err = HiddenUserObjects(db).Create(ctx, orm.KV{"r": r})
		ormtest.AssertNoError(t, err)
		_, err = HiddenUserProfileObjects(db).Create(ctx, orm.KV{"user": h1})
		ormtest.AssertNoError(t, err)
		_, err = HiddenUserProfileObjects(db).Create(ctx, orm.KV{"user": h2})
		ormtest.AssertNoError(t, err)
		m1, err := MObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		m2, err := MObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		_, err = MRObjects(db).Create(ctx, orm.KV{"r": r, "m": m1})
		ormtest.AssertNoError(t, err)
		mSet, err := r.MSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, mSet.Add(ctx, m1, m2))
		ormtest.AssertNoError(t, r.Save(ctx, db))

		m2mField, err := MMeta.GetField("m2m")
		ormtest.AssertNoError(t, err)
		throughMeta := m2mField.(*orm.ManyToManyField).Through
		throughCnt, err := orm.NewManager[orm.Model](db, throughMeta).Count(ctx)
		ormtest.AssertNoError(t, err)

		rCnt, err := RObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		huCnt, err := HiddenUserObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		mrCnt, err := MRObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		hupCnt, err := HiddenUserProfileObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)

		existedObjs := map[string]int64{
			RMeta.Label():                 rCnt,
			HiddenUserMeta.Label():        huCnt,
			MRMeta.Label():                mrCnt,
			HiddenUserProfileMeta.Label(): hupCnt,
			throughMeta.Label():           throughCnt,
		}
		var expectedTotal int64
		for _, v := range existedObjs {
			expectedTotal += v
		}
		deleted, deletedObjs, err := r.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		if deleted != expectedTotal {
			t.Fatalf("expected total deleted=%d, got %d", expectedTotal, deleted)
		}
		assertDeletedCountsEqual(t, deletedObjs, existedObjs)
	})

	runSubtest("test_proxied_model_duplicate_queries", func(t *testing.T, ctx context.Context, db *conn.DB) {
		avatar, err := AvatarObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
			_, _, err := avatar.Delete(txCtx, db)
			return err
		})
	})

	runSubtest("test_only_referenced_fields_selected", func(t *testing.T, ctx context.Context, db *conn.DB) {
		origin, err := OriginObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)

		expectedQS := ReferrerObjects(db).Only("id", "unique_field").Filter(orm.KV{"origin__in": []*Origin{origin}})
		expectedSQL, _, err := orm.NewSQLCompiler(expectedQS.RawQuery(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)

		queries, err := ormtest.CaptureQueriesCtx(t, ctx, db, func(txCtx context.Context) error {
			_, _, delErr := origin.Delete(txCtx, db)
			return delErr
		})
		ormtest.AssertNoError(t, err)
		if len(queries) != 2 {
			t.Fatalf("expected 2 queries, got %d", len(queries))
		}
		if queries[0].SQL != expectedSQL {
			t.Fatalf("query[0] SQL mismatch:\n  got:  %s\n  want: %s", queries[0].SQL, expectedSQL)
		}

		// All fields are selected if deletion signals are connected.
		for _, sigName := range []string{"pre_delete", "post_delete"} {
			origin2, err := OriginObjects(db).Create(ctx, orm.KV{})
			ormtest.AssertNoError(t, err)
			noop := func(_ context.Context, _ *orm.ModelMeta, _ orm.Model) error { return nil }
			var disconnect func()
			if sigName == "pre_delete" {
				disconnect = orm.ConnectPreDelete(ReferrerMeta, noop)
			} else {
				disconnect = orm.ConnectPostDelete(ReferrerMeta, noop)
			}
			sigQueries, err := ormtest.CaptureQueriesCtx(t, ctx, db, func(txCtx context.Context) error {
				_, _, delErr := origin2.Delete(txCtx, db)
				return delErr
			})
			disconnect()
			ormtest.AssertNoError(t, err)
			if len(sigQueries) != 2 {
				t.Fatalf("%s: expected 2 queries, got %d", sigName, len(sigQueries))
			}
			quotedLarge := db.Backend().Operations().QuoteName("large_field")
			if !strings.Contains(sigQueries[0].SQL, quotedLarge) {
				t.Fatalf("%s: expected %s in SQL %q", sigName, quotedLarge, sigQueries[0].SQL)
			}
		}
	})
}

// TestFastDeleteTests ports Django's delete.tests.FastDeleteTests (14 tests).
func TestFastDeleteTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("test_fast_delete_all", func(t *testing.T, ctx context.Context, db *conn.DB) {
		queries, err := ormtest.CaptureQueriesCtx(t, ctx, db, func(txCtx context.Context) error {
			_, _, delErr := UserObjects(db).All().Delete(txCtx)
			return delErr
		})
		ormtest.AssertNoError(t, err)
		if len(queries) != 1 {
			t.Fatalf("expected 1 query, got %d", len(queries))
		}
		if strings.Contains(queries[0].SQL, "SELECT") {
			t.Fatalf("expected no SELECT in fast delete SQL, got %q", queries[0].SQL)
		}
	})

	tc.RunCtx("test_fast_delete_fk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		av, err := AvatarObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		u, err := UserObjects(db).Create(ctx, orm.KV{"avatar": av})
		ormtest.AssertNoError(t, err)
		a, err := AvatarObjects(db).Get(ctx, orm.KV{"pk": u.AvatarID.V})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
			_, _, err := a.Delete(txCtx, db)
			return err
		})
		assertCount(t, ctx, UserObjects(db).All(), 0, "User")
		assertCount(t, ctx, AvatarObjects(db).All(), 0, "Avatar")
	})

	tc.RunCtx("test_fast_delete_m2m", func(t *testing.T, ctx context.Context, db *conn.DB) {
		to, err := M2MToObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		from, err := M2MFromObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		m2mMgr, err := from.M2m(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, m2mMgr.Add(ctx, to))
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
			_, _, err := from.Delete(txCtx, db)
			return err
		})
	})

	tc.RunCtx("test_fast_delete_revm2m", func(t *testing.T, ctx context.Context, db *conn.DB) {
		to, err := M2MToObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		from, err := M2MFromObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		m2mMgr, err := from.M2m(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, m2mMgr.Add(ctx, to))
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
			_, _, err := from.Delete(txCtx, db)
			return err
		})
	})

	tc.RunCtx("test_fast_delete_qs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		u1, err := UserObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		u2, err := UserObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			_, _, err := UserObjects(db).Filter(orm.KV{"pk": u1.PK()}).Delete(txCtx)
			return err
		})
		assertCount(t, ctx, UserObjects(db).All(), 1, "User")
		assertCount(t, ctx, UserObjects(db).Filter(orm.KV{"pk": u2.PK()}), 1, "u2 exists")
	})

	tc.RunCtx("test_fast_delete_instance_set_pk_none", func(t *testing.T, ctx context.Context, db *conn.DB) {
		u, err := UserObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		collector := orm.NewCollector(db)
		if !collector.CanFastDelete(u, nil) {
			t.Fatalf("expected User to be fast-deletable")
		}
		_, _, err = u.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		if u.ID != 0 || !u.State().Adding {
			t.Fatalf("expected u.ID=0 and Adding=true after delete, got ID=%d Adding=%v", u.ID, u.State().Adding)
		}
	})

	tc.RunCtx("test_fast_delete_joined_qs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a, err := AvatarObjects(db).Create(ctx, orm.KV{"desc": "a"})
		ormtest.AssertNoError(t, err)
		_, err = UserObjects(db).Create(ctx, orm.KV{"avatar": a})
		ormtest.AssertNoError(t, err)
		u2, err := UserObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			_, _, err := UserObjects(db).Filter(orm.KV{"avatar__desc": "a"}).Delete(txCtx)
			return err
		})
		assertCount(t, ctx, UserObjects(db).All(), 1, "User")
		assertCount(t, ctx, UserObjects(db).Filter(orm.KV{"pk": u2.PK()}), 1, "u2 exists")
	})

	tc.RunCtx("test_fast_delete_inheritance", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c, err := ChildObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		p, err := ParentObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
			_, _, err := c.Delete(txCtx, db)
			return err
		})
		assertCount(t, ctx, ChildObjects(db).All(), 0, "Child")
		assertCount(t, ctx, ParentObjects(db).All(), 1, "Parent")
		assertCount(t, ctx, ParentObjects(db).Filter(orm.KV{"pk": p.PK()}), 1, "Parent p exists")

		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
			_, _, err := p.Delete(txCtx, db)
			return err
		})
		assertCount(t, ctx, ParentObjects(db).All(), 0, "Parent")

		c, err = ChildObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		p2, err := c.ParentPtr(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
			_, _, err := p2.Delete(txCtx, db)
			return err
		})
		assertCount(t, ctx, ParentObjects(db).All(), 0, "Parent")
		assertCount(t, ctx, ChildObjects(db).All(), 0, "Child")
	})

	tc.RunCtx("test_fast_delete_large_batch", func(t *testing.T, ctx context.Context, db *conn.DB) {
		users := make([]*User, 2000)
		for i := range users {
			users[i] = NewUser()
		}
		_, err := UserObjects(db).BulkCreate(ctx, users)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			_, _, err := UserObjects(db).All().Delete(txCtx)
			return err
		})

		a, err := AvatarObjects(db).Create(ctx, orm.KV{"desc": "a"})
		ormtest.AssertNoError(t, err)
		usersWithAvatar := make([]*User, 2000)
		for i := range usersWithAvatar {
			u := NewUser()
			u.SetAvatar(a)
			usersWithAvatar[i] = u
		}
		_, err = UserObjects(db).BulkCreate(ctx, usersWithAvatar)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
			_, _, err := a.Delete(txCtx, db)
			return err
		})
		assertCount(t, ctx, UserObjects(db).All(), 0, "User")
	})

	tc.RunCtx("test_fast_delete_empty_no_update_can_self_select", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			cnt, m, err := UserObjects(db).Filter(orm.KV{"avatar__desc": "missing"}).Delete(txCtx)
			if err != nil {
				return err
			}
			if cnt != 0 || len(m) != 0 {
				t.Fatalf("expected (0, {}), got (%d, %v)", cnt, m)
			}
			return nil
		})
	})

	tc.RunCtx("test_fast_delete_combined_relationships", func(t *testing.T, ctx context.Context, db *conn.DB) {
		origin, err := OriginObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		referer, err := ReferrerObjects(db).Create(ctx, orm.KV{"origin": origin, "unique_field": 42})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
			_, _, err := referer.Delete(txCtx, db)
			return err
		})
	})

	tc.RunCtx("test_fast_delete_aggregation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := BaseObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			cnt, m, err := BaseObjects(db).
				Annotate(map[string]orm.Expression{"rels_count": orm.Count("rels")}).
				Filter(orm.KV{"rels_count": 0}).
				Delete(txCtx)
			if err != nil {
				return err
			}
			wantMap := map[string]int64{BaseMeta.Label(): 1}
			if cnt != 1 || !reflect.DeepEqual(m, wantMap) {
				t.Fatalf("expected (1, %v), got (%d, %v)", wantMap, cnt, m)
			}
			return nil
		})
		assertCount(t, ctx, BaseObjects(db).All(), 0, "Base")
	})

	tc.RunCtx("test_fast_delete_empty_result_set", func(t *testing.T, ctx context.Context, db *conn.DB) {
		user, err := UserObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(txCtx context.Context) error {
			cnt, m, err := UserObjects(db).Filter(orm.KV{"pk__in": []int64{}}).Delete(txCtx)
			if err != nil {
				return err
			}
			if cnt != 0 || len(m) != 0 {
				t.Fatalf("expected (0, {}), got (%d, %v)", cnt, m)
			}
			return nil
		})
		gotUsers, err := UserObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, gotUsers, []*User{user})
	})

	tc.RunCtx("test_fast_delete_full_match", func(t *testing.T, ctx context.Context, db *conn.DB) {
		avatar, err := AvatarObjects(db).Create(ctx, orm.KV{"desc": "bar"})
		ormtest.AssertNoError(t, err)
		_, err = UserObjects(db).Create(ctx, orm.KV{"avatar": avatar})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			_, _, err := UserObjects(db).Filter(
				orm.Or(
					orm.Not(orm.Q(orm.KV{"pk__in": []int64{}})),
					orm.Q(orm.KV{"avatar__desc": "foo"}),
				),
			).Delete(txCtx)
			return err
		})
		assertCount(t, ctx, UserObjects(db).All(), 0, "User")
	})
}
