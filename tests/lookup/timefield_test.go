package lookup

import (
	"context"
	"testing"

	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func TestTimeFieldLookupTests(t *testing.T) {
	suite := newLookupSuite(t)
	ctx := context.Background()
	db := suite.DB()

	al1, err := AlarmObjects(db).Create(ctx, orm.KV{"desc": "Early", "time": "05:30"})
	ormtest.AssertNoError(t, err)
	_, err = AlarmObjects(db).Create(ctx, orm.KV{"desc": "Late", "time": "10:00"})
	ormtest.AssertNoError(t, err)
	al3, err := AlarmObjects(db).Create(ctx, orm.KV{"desc": "Precise", "time": "12:34:56"})
	ormtest.AssertNoError(t, err)

	suite.RunTestCase("TimeFieldLookupTests/test_hour_lookups", func(t *testing.T, tc *ormtest.TestCase) {
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), AlarmObjects(tc.DB()).Filter(orm.KV{"time__hour": 5}), []any{al1})
	})

	suite.RunTestCase("TimeFieldLookupTests/test_minute_lookups", func(t *testing.T, tc *ormtest.TestCase) {
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), AlarmObjects(tc.DB()).Filter(orm.KV{"time__minute": 30}), []any{al1})
	})

	suite.RunTestCase("TimeFieldLookupTests/test_second_lookups", func(t *testing.T, tc *ormtest.TestCase) {
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), AlarmObjects(tc.DB()).Filter(orm.KV{"time__second": 56}), []any{al3})
	})
}
