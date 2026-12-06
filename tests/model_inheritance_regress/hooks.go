package model_inheritance_regress

import (
	"time"

	"github.com/go-django-orm/go-django-orm/orm"
)

func init() {
	orm.RegisterDefault("model_inheritance_regress.Parent", "created", func() any {
		return time.Now().UTC()
	})
}
