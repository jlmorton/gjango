package proxy_models

import (
	"strings"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/orm"
)

func (m *MyPerson) HasSpecialName() bool {
	return strings.ToLower(m.Name) == "special"
}

func (m *TrackerUser) Issues(db *conn.DB) (*orm.RelatedManager, error) {
	return orm.NewRelatedManagerByName(db, m, "issues")
}

// MyPersonOtherObjects mirrors MyPerson.other = PersonManager().
func MyPersonOtherObjects(db *conn.DB) *orm.Manager[*MyPerson] {
	return orm.NewBaseManager[*MyPerson](db, MyPersonMeta, func(qs *orm.QuerySet[*MyPerson]) {
		*qs = *qs.Exclude(orm.KV{"name": "fred"})
	})
}

// OtherPersonExcluderObjects mirrors OtherPerson.excluder = SubManager().
func OtherPersonExcluderObjects(db *conn.DB) *orm.Manager[*OtherPerson] {
	return orm.NewBaseManager[*OtherPerson](db, OtherPersonMeta, func(qs *orm.QuerySet[*OtherPerson]) {
		*qs = *qs.Exclude(orm.KV{"name": "wilma"})
	})
}

func init() {
	// PersonManager: excludes name="fred"
	PersonMeta.DefaultManagerFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.Exclude(orm.KV{"name": "fred"})
	}
	// SubManager: excludes name="wilma"
	MyPersonMeta.DefaultManagerFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.Exclude(orm.KV{"name": "wilma"})
	}
	// MyPersonProxy inherits MyPerson's manager
	MyPersonProxyMeta.DefaultManagerFilter = MyPersonMeta.DefaultManagerFilter
	// OtherPerson inherits Person's default manager
	OtherPersonMeta.DefaultManagerFilter = PersonMeta.DefaultManagerFilter

	// Preserve direct proxy_for_model chain alongside ConcreteModel resolution.
	UserProxyProxyMeta.ProxyForModel = UserProxyMeta
	MyPersonProxyMeta.ProxyForModel = MyPersonMeta
	ProxyProxyBugMeta.ProxyForModel = ProxyBugMeta
	_ = orm.DefaultRegistry.Finalize()
}
