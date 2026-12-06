package unmanaged_models

import (
	"slices"
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestSimpleTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{
			A01Meta, B01Meta, C01Meta, C01MmAMeta,
			A02Meta, B02Meta, C02Meta, IntermediateMeta,
		},
	})

	suite.RunTestCase("SimpleTests/test_simple", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		a, err := A01Objects(db).Create(ctx, orm.KV{"f_a": "foo", "f_b": 42})
		ormtest.AssertNoError(t, err)
		_, err = B01Objects(db).Create(ctx, orm.KV{"fk_a": a, "f_a": "fred", "f_b": 1729})
		ormtest.AssertNoError(t, err)
		c, err := C01Objects(db).Create(ctx, orm.KV{"f_a": "barney", "f_b": 1})
		ormtest.AssertNoError(t, err)
		mm, err := c.MmA(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, mm.Set(ctx, []any{a}))

		a2List, err := A02Objects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(a2List) != 1 {
			t.Fatalf("expected 1 A02, got %d", len(a2List))
		}
		a2 := a2List[0]
		if a2.FA != "foo" {
			t.Fatalf("got a2.FA=%q, want foo", a2.FA)
		}

		b2List, err := B02Objects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(b2List) != 1 {
			t.Fatalf("expected 1 B02, got %d", len(b2List))
		}
		b2 := b2List[0]
		if b2.FA != "fred" {
			t.Fatalf("got b2.FA=%q, want fred", b2.FA)
		}

		fkA, err := b2.FkA(ctx, db)
		ormtest.AssertNoError(t, err)
		if fkA.FA != "foo" {
			t.Fatalf("got fkA.FA=%q, want foo", fkA.FA)
		}

		emptyC02, err := C02Objects(db).Filter(orm.KV{"f_a": nil}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(emptyC02) != 0 {
			t.Fatalf("expected 0 C02, got %d", len(emptyC02))
		}

		resp, err := C02Objects(db).Filter(orm.KV{"mm_a": a.ID}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(resp) != 1 {
			t.Fatalf("expected 1 C02, got %d", len(resp))
		}
		if resp[0].FA != "barney" {
			t.Fatalf("got resp[0].FA=%q, want barney", resp[0].FA)
		}
	})
}

func TestManyToManyUnmanagedTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{
			Proxy1Meta, Proxy2Meta, Unmanaged1Meta, Unmanaged2Meta, Unmanaged2MmMeta, Managed1Meta, Managed1MmMeta,
		},
	})

	suite.RunTestCase("ManyToManyUnmanagedTests/test_many_to_many_between_unmanaged", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		f, err := Unmanaged2Meta.GetField("mm")
		ormtest.AssertNoError(t, err)
		m2m := f.(*orm.ManyToManyField)
		table := m2m.Through.DBTable
		tables, err := db.Introspection().TableNames(ctx, false)
		ormtest.AssertNoError(t, err)
		if slices.Contains(tables, table) {
			t.Fatalf("Table %q should not exist, but it does", table)
		}
	})

	suite.RunTestCase("ManyToManyUnmanagedTests/test_many_to_many_between_unmanaged_and_managed", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		f, err := Managed1Meta.GetField("mm")
		ormtest.AssertNoError(t, err)
		m2m := f.(*orm.ManyToManyField)
		table := m2m.Through.DBTable
		tables, err := db.Introspection().TableNames(ctx, false)
		ormtest.AssertNoError(t, err)
		if !slices.Contains(tables, table) {
			t.Fatalf("Table %q does not exist", table)
		}
	})
}
