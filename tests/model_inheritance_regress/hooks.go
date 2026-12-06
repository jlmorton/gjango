package model_inheritance_regress

import (
	"time"

	"github.com/jlmorton/gjango/orm"
)

func init() {
	orm.RegisterDefault("model_inheritance_regress.Parent", "created", func() any {
		return time.Now().UTC()
	})
}
