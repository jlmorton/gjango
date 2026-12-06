package custom_pk

import (
	"context"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func TestCustomPK(t *testing.T) {
	t.Run("BasicCustomPKTests", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
		ctx := context.Background()
		db := tc.DB()

		// setUpTestData
		dan, err := EmployeeObjects(db).Create(ctx, orm.KV{
			"employee_code": 123,
			"first_name":    "Dan",
			"last_name":     "Jones",
		})
		ormtest.AssertNoError(t, err)
		fran, err := EmployeeObjects(db).Create(ctx, orm.KV{
			"employee_code": 456,
			"first_name":    "Fran",
			"last_name":     "Bones",
		})
		ormtest.AssertNoError(t, err)
		business, err := BusinessObjects(db).Create(ctx, orm.KV{"name": "Sears"})
		ormtest.AssertNoError(t, err)
		empM2M, err := business.Employees(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, empM2M.Add(ctx, dan, fran))

		tc.RunCtx("test_querysets", func(t *testing.T, ctx context.Context, db *conn.DB) {
			ormtest.AssertQuerySetEqual(t, ctx, EmployeeObjects(db).Filter(orm.KV{"pk": 123}), []any{dan})
			ormtest.AssertQuerySetEqual(t, ctx, EmployeeObjects(db).Filter(orm.KV{"employee_code": 123}), []any{dan})
			ormtest.AssertQuerySetEqual(t, ctx, EmployeeObjects(db).Filter(orm.KV{"pk__in": []int{123, 456}}), []any{fran, dan})
			ormtest.AssertQuerySetEqual(t, ctx, EmployeeObjects(db).All(), []any{fran, dan})

			ormtest.AssertQuerySetEqualTransform(t, ctx, BusinessObjects(db).Filter(orm.KV{"name": "Sears"}), []string{"Sears"}, func(b *Business) string {
				return b.Name
			}, false)
			ormtest.AssertQuerySetEqualTransform(t, ctx, BusinessObjects(db).Filter(orm.KV{"pk": "Sears"}), []string{"Sears"}, func(b *Business) string {
				return b.Name
			}, false)
		})

		tc.RunCtx("test_querysets_related_name", func(t *testing.T, ctx context.Context, db *conn.DB) {
			mgr, err := business.Employees(db)
			ormtest.AssertNoError(t, err)
			ormtest.AssertQuerySetEqual(t, ctx, mgr.All(), []any{fran, dan})

			bizMgr, err := fran.BusinessSet(db)
			ormtest.AssertNoError(t, err)
			ormtest.AssertQuerySetEqualTransform(t, ctx, bizMgr.All(), []string{"Sears"}, func(m orm.Model) string {
				return m.(*Business).Name
			}, false)
		})

		tc.RunCtx("test_querysets_relational", func(t *testing.T, ctx context.Context, db *conn.DB) {
			ormtest.AssertQuerySetEqual(t, ctx, EmployeeObjects(db).Filter(orm.KV{"business__name": "Sears"}), []any{fran, dan})
			ormtest.AssertQuerySetEqual(t, ctx, EmployeeObjects(db).Filter(orm.KV{"business__pk": "Sears"}), []any{fran, dan})

			ormtest.AssertQuerySetEqualTransform(t, ctx, BusinessObjects(db).Filter(orm.KV{"employees__employee_code": 123}), []string{"Sears"}, func(b *Business) string {
				return b.Name
			}, false)
			ormtest.AssertQuerySetEqualTransform(t, ctx, BusinessObjects(db).Filter(orm.KV{"employees__pk": 123}), []string{"Sears"}, func(b *Business) string {
				return b.Name
			}, false)
			ormtest.AssertQuerySetEqualTransform(t, ctx, BusinessObjects(db).Filter(orm.KV{"employees__first_name__startswith": "Fran"}), []string{"Sears"}, func(b *Business) string {
				return b.Name
			}, false)
		})

		tc.RunCtx("test_get", func(t *testing.T, ctx context.Context, db *conn.DB) {
			got, err := EmployeeObjects(db).Get(ctx, orm.KV{"pk": 123})
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, dan) {
				t.Fatalf("expected %v, got %v", dan, got)
			}
			got, err = EmployeeObjects(db).Get(ctx, orm.KV{"pk": 456})
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, fran) {
				t.Fatalf("expected %v, got %v", fran, got)
			}

			_, err = EmployeeObjects(db).Get(ctx, orm.KV{"pk": 42})
			ormtest.AssertDoesNotExist(t, err)

			got, err = EmployeeObjects(db).Get(ctx, orm.KV{"employee_code": 123})
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, dan) {
				t.Fatalf("expected %v, got %v", dan, got)
			}
		})

		tc.RunCtx("test_pk_attributes", func(t *testing.T, ctx context.Context, db *conn.DB) {
			e, err := EmployeeObjects(db).Get(ctx, orm.KV{"pk": 123})
			ormtest.AssertNoError(t, err)
			if e.PK() != int64(123) {
				t.Fatalf("expected e.PK()=123, got %v", e.PK())
			}
			if e.EmployeeCode != 123 {
				t.Fatalf("expected e.EmployeeCode=123, got %d", e.EmployeeCode)
			}
			_, err = e.GetFieldValue("id")
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldDoesNotExist)
		})

		tc.RunCtx("test_in_bulk", func(t *testing.T, ctx context.Context, db *conn.DB) {
			emps, err := EmployeeObjects(db).InBulk(ctx, []any{123, 456})
			ormtest.AssertNoError(t, err)
			if !orm.Equal(emps[int64(123)], dan) {
				t.Fatalf("expected emps[123]=%v, got %v", dan, emps[int64(123)])
			}

			bizs, err := BusinessObjects(db).InBulk(ctx, []any{"Sears"})
			ormtest.AssertNoError(t, err)
			if len(bizs) != 1 || !orm.Equal(bizs["Sears"], business) {
				t.Fatalf("expected {Sears: %v}, got %v", business, bizs)
			}
		})

		tc.RunCtx("test_save", func(t *testing.T, ctx context.Context, db *conn.DB) {
			franObj, err := EmployeeObjects(db).Get(ctx, orm.KV{"pk": 456})
			ormtest.AssertNoError(t, err)
			franObj.LastName = "Jones"
			ormtest.AssertNoError(t, franObj.Save(ctx, db))

			ormtest.AssertQuerySetEqual(t, ctx, EmployeeObjects(db).Filter(orm.KV{"last_name": "Jones"}), []any{dan, franObj})
		})
	})

	t.Run("CustomPKTests", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

		tc.RunCtx("test_custom_pk_create", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := EmployeeObjects(db).Create(ctx, orm.KV{"employee_code": 1234, "first_name": "Foo", "last_name": "Bar"})
			ormtest.AssertNoError(t, err)
			_, err = EmployeeObjects(db).Create(ctx, orm.KV{"pk": 1235, "first_name": "Foo", "last_name": "Baz"})
			ormtest.AssertNoError(t, err)
			_, err = BusinessObjects(db).Create(ctx, orm.KV{"name": "Bears"})
			ormtest.AssertNoError(t, err)
			_, err = BusinessObjects(db).Create(ctx, orm.KV{"pk": "Tears"})
			ormtest.AssertNoError(t, err)
		})

		tc.RunCtx("test_unicode_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
			b, err := BusinessObjects(db).Create(ctx, orm.KV{"name": "jaźń"})
			ormtest.AssertNoError(t, err)
			if b.Name != "jaźń" {
				t.Fatalf("expected Name='jaźń', got %q", b.Name)
			}
		})

		tc.RunCtx("test_unique_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := EmployeeObjects(db).Create(ctx, orm.KV{
				"employee_code": 123,
				"first_name":    "Frank",
				"last_name":     "Jones",
			})
			ormtest.AssertNoError(t, err)

			err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				_, cErr := EmployeeObjects(db).Create(txCtx, orm.KV{
					"employee_code": 123,
					"first_name":    "Fred",
					"last_name":     "Jones",
				})
				return cErr
			})
			ormtest.AssertIntegrityError(t, err)
		})

		tc.RunCtx("test_zero_non_autoincrement_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := EmployeeObjects(db).Create(ctx, orm.KV{
				"employee_code": 0,
				"first_name":    "Frank",
				"last_name":     "Jones",
			})
			ormtest.AssertNoError(t, err)
			emp, err := EmployeeObjects(db).Get(ctx, orm.KV{"pk": 0})
			ormtest.AssertNoError(t, err)
			if emp.EmployeeCode != 0 {
				t.Fatalf("expected EmployeeCode=0, got %d", emp.EmployeeCode)
			}
		})

		tc.RunCtx("test_custom_field_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
			newBar, err := BarObjects(db).Create(ctx, orm.KV{})
			ormtest.AssertNoError(t, err)
			if newBar.ID == "" || len(newBar.ID) != 10 {
				t.Fatalf("expected 10-char generated Bar.ID, got %q", newBar.ID)
			}
			newFoo, err := FooObjects(db).Create(ctx, orm.KV{"bar": newBar})
			ormtest.AssertNoError(t, err)

			f, err := FooObjects(db).Get(ctx, orm.KV{"bar": newBar.PK()})
			ormtest.AssertNoError(t, err)
			if !orm.Equal(f, newFoo) {
				t.Fatalf("expected %v, got %v", newFoo, f)
			}
			fBar, err := f.Bar(ctx, db)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(fBar, newBar) {
				t.Fatalf("expected %v, got %v", newBar, fBar)
			}

			f, err = FooObjects(db).Get(ctx, orm.KV{"bar": newBar})
			ormtest.AssertNoError(t, err)
			if !orm.Equal(f, newFoo) {
				t.Fatalf("expected %v, got %v", newFoo, f)
			}
			fBar, err = f.Bar(ctx, db)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(fBar, newBar) {
				t.Fatalf("expected %v, got %v", newBar, fBar)
			}
		})

		tc.RunCtx("test_required_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
			// Matches Django @skipIfDBFeature("supports_unspecified_pk")
			if db.Backend() != nil && db.Backend().Vendor() == "sqlite" {
				t.Skip("SQLite supports unspecified primary keys (supports_unspecified_pk)")
			}
			err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				_, cErr := EmployeeObjects(db).Create(txCtx, orm.KV{
					"first_name": "Tom",
					"last_name":  "Smith",
				})
				return cErr
			})
			ormtest.AssertIntegrityError(t, err)
		})

		tc.RunCtx("test_auto_field_subclass_create", func(t *testing.T, ctx context.Context, db *conn.DB) {
			obj, err := CustomAutoFieldModelObjects(db).Create(ctx, orm.KV{})
			ormtest.AssertNoError(t, err)
			if obj.ID <= 0 {
				t.Fatalf("expected positive generated ID, got %d", obj.ID)
			}
			wrapped := obj.WrapperID()
			if wrapped.Value != obj.ID {
				t.Fatalf("expected MyWrapper(%d), got %v", obj.ID, wrapped)
			}
			// Verify MyAutoField GetPrepValue unwraps MyWrapper
			prep, err := CustomAutoFieldModelMeta.LocalFields[0].GetPrepValue(wrapped)
			ormtest.AssertNoError(t, err)
			if prep != obj.ID {
				t.Fatalf("expected GetPrepValue=%d, got %v", obj.ID, prep)
			}
		})

		tc.RunCtx("test_auto_field_subclass_bulk_create", func(t *testing.T, ctx context.Context, db *conn.DB) {
			if db.Backend() != nil && !db.Backend().Features().CanReturnColumnsFromBulkInsert() {
				t.Skip("backend does not support can_return_rows_from_bulk_insert")
			}
			obj := NewCustomAutoFieldModel()
			_, err := CustomAutoFieldModelObjects(db).BulkCreate(ctx, []*CustomAutoFieldModel{obj})
			ormtest.AssertNoError(t, err)
			if obj.ID <= 0 {
				t.Fatalf("expected positive generated ID from BulkCreate, got %d", obj.ID)
			}
			wrapped := obj.WrapperID()
			if wrapped.Value != obj.ID {
				t.Fatalf("expected MyWrapper(%d), got %v", obj.ID, wrapped)
			}
		})
	})
}
