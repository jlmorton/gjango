package bulk_create

import (
	"time"

	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
)

func init() {
	orm.RegisterDefault("bulk_create.NullableFields", "date_field", func() any {
		return types.DateFromTime(time.Now().UTC())
	})
	orm.RegisterDefault("bulk_create.NullableFields", "datetime_field", func() any {
		return time.Now().UTC()
	})
	orm.RegisterDefault("bulk_create.NullableFields", "time_field", func() any {
		return types.TimeFromTime(time.Now().UTC())
	})
	orm.RegisterDefault("bulk_create.NullableFields", "uuid_field", func() any {
		return types.NewUUID()
	})
}
