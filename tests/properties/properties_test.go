package properties

import (
	"context"
	"testing"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestPropertyTests ports Django's PropertyTests (2 tests).
func TestPropertyTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{PersonMeta},
	})

	ctx := context.Background()
	db := suite.DB()
	a, err := PersonObjects(db).Create(ctx, orm.KV{"first_name": "John", "last_name": "Lennon"})
	ormtest.AssertNoError(t, err)

	suite.RunTestCase("PropertyTests/test_getter", func(t *testing.T, tc *ormtest.TestCase) {
		if a.FullName() != "John Lennon" {
			t.Fatalf("expected 'John Lennon', got %q", a.FullName())
		}
		got, ok, err := PersonMeta.GetProperty(a, "full_name")
		ormtest.AssertNoError(t, err)
		if !ok || got != "John Lennon" {
			t.Fatalf("expected ('John Lennon', true), got (%v, %v)", got, ok)
		}
	})

	suite.RunTestCase("PropertyTests/test_setter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		// The "full_name" property hasn't provided a setter.
		if PersonMeta.HasPropertySetter("full_name") {
			t.Fatalf("expected full_name to be read-only")
		}
		handled, err := PersonMeta.SetProperty(a, "full_name", "Paul McCartney")
		ormtest.AssertNoError(t, err)
		if handled {
			t.Fatalf("expected SetProperty(full_name) to report unhandled")
		}

		// And cannot be used to initialize the model.
		_, err = PersonObjects(db).Create(ctx, orm.KV{"full_name": "Paul McCartney"})
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldDoesNotExist)

		// But "full_name_2" has a setter and can be used to initialize the model.
		a2, err := PersonObjects(db).Create(ctx, orm.KV{"full_name_2": "Paul McCartney"})
		ormtest.AssertNoError(t, err)
		if a2.FirstName != "Paul" || a2.LastName != "McCartney" {
			t.Fatalf("expected Paul McCartney, got %q %q", a2.FirstName, a2.LastName)
		}
	})
}
