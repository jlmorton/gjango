package m2m_through

import (
	"time"

	"github.com/go-django-orm/go-django-orm/orm"
)

func init() {
	nowFn := func() any { return time.Now().UTC() }
	orm.RegisterDefault("m2m_through.Membership", "date_joined", nowFn)
	orm.RegisterDefault("m2m_through.CustomMembership", "date_joined", nowFn)
}
