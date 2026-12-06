package str

import (
	"testing"
	"time"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestSimpleTests ports Django's SimpleTests in str (2 tests).
func TestSimpleTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{InternationalArticleMeta},
	})

	suite.RunTestCase("SimpleTests/test_international", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		a, err := InternationalArticleObjects(db).Create(ctx, orm.KV{
			"headline": "Girl wins €12.500 in lottery",
			"pub_date": time.Date(2005, 7, 28, 0, 0, 0, 0, time.UTC),
		})
		ormtest.AssertNoError(t, err)
		if got := a.String(); got != "Girl wins €12.500 in lottery" {
			t.Fatalf("expected 'Girl wins €12.500 in lottery', got %q", got)
		}
		if got := orm.Str(a); got != "Girl wins €12.500 in lottery" {
			t.Fatalf("expected orm.Str == 'Girl wins €12.500 in lottery', got %q", got)
		}
	})

	suite.RunTestCase("SimpleTests/test_defaults", func(t *testing.T, tc *ormtest.TestCase) {
		defaultMeta := &orm.ModelMeta{
			AppLabel:   "str",
			ModelName:  "default",
			ObjectName: "Default",
			DBTable:    "str_default",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			},
		}
		reg := orm.NewRegistry()
		ormtest.AssertNoError(t, reg.Register(defaultMeta))
		ormtest.AssertNoError(t, reg.Finalize())

		obj := orm.NewDynamicModel(defaultMeta)
		if got := orm.Str(obj); got != "Default object (None)" {
			t.Fatalf("expected 'Default object (None)', got %q", got)
		}
		if got := orm.Repr(obj); got != "<Default: Default object (None)>" {
			t.Fatalf("expected '<Default: Default object (None)>', got %q", got)
		}

		obj2 := orm.NewDynamicModel(defaultMeta)
		ormtest.AssertNoError(t, obj2.SetPK(int64(100)))
		if got := orm.Str(obj2); got != "Default object (100)" {
			t.Fatalf("expected 'Default object (100)', got %q", got)
		}
		if got := orm.Repr(obj2); got != "<Default: Default object (100)>" {
			t.Fatalf("expected '<Default: Default object (100)>', got %q", got)
		}
	})
}
