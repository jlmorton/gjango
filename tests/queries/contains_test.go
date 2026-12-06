package queries

import (
	"context"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func seedContainsData(t *testing.T, ctx context.Context, db *conn.DB) (*DumbCategory, *ProxyCategory) {
	t.Helper()
	cat, err := DumbCategoryObjects(db).Create(ctx, orm.KV{})
	ormtest.AssertNoError(t, err)
	proxyCat, err := ProxyCategoryObjects(db).Create(ctx, orm.KV{})
	ormtest.AssertNoError(t, err)
	return cat, proxyCat
}

func TestContains(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: newQueriesRegistry()})

	suite.RunTestCase("ContainsTests/test_unsaved_obj", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := DumbCategoryObjects(db).Contains(ctx, NewDumbCategory())
		if err == nil || !strings.Contains(strings.ToLower(err.Error()), "cannot be used on unsaved objects") {
			t.Fatalf("expected unsaved obj error, got %v", err)
		}
	})

	suite.RunTestCase("ContainsTests/test_obj_type", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		// In Go, Contains takes orm.Model; nil or non-model returns false / error.
		ok, err := DumbCategoryObjects(db).Contains(ctx, nil)
		ormtest.AssertNoError(t, err)
		if ok {
			t.Fatal("expected Contains(nil)=false")
		}
	})

	suite.RunTestCase("ContainsTests/test_values", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		cat, _ := seedContainsData(t, ctx, db)

		_, err := DumbCategoryObjects(db).ValuesListQuery("pk").Contains(ctx, cat)
		if err == nil || !strings.Contains(err.Error(), "Cannot call QuerySet.contains() after .values() or .values_list().") {
			t.Fatalf("expected values_list contains error, got %v", err)
		}
		_, err = DumbCategoryObjects(db).ValuesQuery("pk").Contains(ctx, cat)
		if err == nil || !strings.Contains(err.Error(), "Cannot call QuerySet.contains() after .values() or .values_list().") {
			t.Fatalf("expected values contains error, got %v", err)
		}
	})

	suite.RunTestCase("ContainsTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		cat, _ := seedContainsData(t, ctx, db)

		ormtest.AssertNumQueries(t, db, 1, func() {
			ok, err := DumbCategoryObjects(db).Contains(ctx, cat)
			ormtest.AssertNoError(t, err)
			if !ok {
				t.Fatal("expected Contains(cat)=true")
			}
		})
		ormtest.AssertNumQueries(t, db, 1, func() {
			ok, err := DumbCategoryObjects(db).Contains(ctx, cat)
			ormtest.AssertNoError(t, err)
			if !ok {
				t.Fatal("expected Contains(cat)=true on second call")
			}
		})
	})

	suite.RunTestCase("ContainsTests/test_evaluated_queryset", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		cat, proxyCat := seedContainsData(t, ctx, db)

		qs := DumbCategoryObjects(db).All()
		proxyQS := ProxyCategoryObjects(db).All()
		_, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		_, err = proxyQS.Fetch(ctx)
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueries(t, db, 0, func() {
			for _, tcCheck := range []struct {
				name string
				fn   func() (bool, error)
			}{
				{"qs.contains(cat)", func() (bool, error) { return qs.Contains(ctx, cat) }},
				{"qs.contains(proxyCat)", func() (bool, error) { return qs.Contains(ctx, proxyCat) }},
				{"proxyQS.contains(cat)", func() (bool, error) { return proxyQS.Contains(ctx, cat) }},
				{"proxyQS.contains(proxyCat)", func() (bool, error) { return proxyQS.Contains(ctx, proxyCat) }},
			} {
				ok, err := tcCheck.fn()
				ormtest.AssertNoError(t, err)
				if !ok {
					t.Fatalf("expected %s to be true", tcCheck.name)
				}
			}
		})
	})

	suite.RunTestCase("ContainsTests/test_proxy_model", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		cat, proxyCat := seedContainsData(t, ctx, db)

		ormtest.AssertNumQueries(t, db, 1, func() {
			ok, err := DumbCategoryObjects(db).Contains(ctx, proxyCat)
			ormtest.AssertNoError(t, err)
			if !ok {
				t.Fatal("expected DumbCategory.Contains(proxyCat)=true")
			}
		})
		ormtest.AssertNumQueries(t, db, 1, func() {
			ok, err := ProxyCategoryObjects(db).Contains(ctx, cat)
			ormtest.AssertNoError(t, err)
			if !ok {
				t.Fatal("expected ProxyCategory.Contains(cat)=true")
			}
		})
	})

	suite.RunTestCase("ContainsTests/test_wrong_model", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedContainsData(t, ctx, db)

		qs := DumbCategoryObjects(db).All()
		named := NewNamedCategory()
		named.Name = "category"
		ormtest.AssertNumQueries(t, db, 0, func() {
			ok, err := qs.Contains(ctx, named)
			ormtest.AssertNoError(t, err)
			if ok {
				t.Fatal("expected Contains(wrong model)=false")
			}
		})
		_, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 0, func() {
			ok, err := qs.Contains(ctx, named)
			ormtest.AssertNoError(t, err)
			if ok {
				t.Fatal("expected Contains(wrong model)=false after evaluation")
			}
		})
	})
}
