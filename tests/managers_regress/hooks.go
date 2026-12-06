package managers_regress

import (
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
)

var (
	onlyFredFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.Filter(orm.KV{"name": "fred"})
	}
	onlyBarneyFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.Filter(orm.KV{"name": "barney"})
	}
	value42Filter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.Filter(orm.KV{"value": 42})
	}
)

func init() {
	_ = orm.RegisterContentType(orm.DefaultRegistry)

	ParentMeta.DefaultManagerFilter = onlyFredFilter
	Child1Meta.DefaultManagerFilter = onlyFredFilter
	Child2Meta.DefaultManagerFilter = onlyFredFilter
	Child3Meta.DefaultManagerFilter = onlyFredFilter
	// Child4 declares default = Manager() (unfiltered)
	Child5Meta.DefaultManagerFilter = onlyFredFilter
	// Child6 inherits Child4's default Manager() (unfiltered)
	// Child7 defines objects = Manager() (unfiltered)
}

func Child1Manager1(db *conn.DB) *orm.QuerySet[*Child1] {
	return orm.NewBaseManager[*Child1](db, Child1Meta).Filter(orm.KV{"name": "fred"})
}
func Child1Manager2(db *conn.DB) *orm.QuerySet[*Child1] {
	return orm.NewBaseManager[*Child1](db, Child1Meta).Filter(orm.KV{"name": "barney"})
}
func Child1Unfiltered(db *conn.DB) *orm.Manager[*Child1] {
	return orm.NewBaseManager[*Child1](db, Child1Meta)
}

func Child2Restricted(db *conn.DB) *orm.QuerySet[*Child2] {
	return orm.NewBaseManager[*Child2](db, Child2Meta).Filter(orm.KV{"value": 42})
}
func Child2Unfiltered(db *conn.DB) *orm.Manager[*Child2] {
	return orm.NewBaseManager[*Child2](db, Child2Meta)
}

func Child3Manager1(db *conn.DB) *orm.QuerySet[*Child3] {
	return orm.NewBaseManager[*Child3](db, Child3Meta).Filter(orm.KV{"name": "fred"})
}
func Child3Manager2(db *conn.DB) *orm.QuerySet[*Child3] {
	return orm.NewBaseManager[*Child3](db, Child3Meta).Filter(orm.KV{"name": "barney"})
}
func Child3Unfiltered(db *conn.DB) *orm.Manager[*Child3] {
	return orm.NewBaseManager[*Child3](db, Child3Meta)
}

func Child4Manager1(db *conn.DB) *orm.QuerySet[*Child4] {
	return orm.NewBaseManager[*Child4](db, Child4Meta).Filter(orm.KV{"name": "fred"})
}

func Child5Unfiltered(db *conn.DB) *orm.Manager[*Child5] {
	return orm.NewBaseManager[*Child5](db, Child5Meta)
}

func RelatedModelTestGFK(db *conn.DB, r *RelatedModel) (*orm.GenericRelatedObjectManager, error) {
	return orm.NewGenericRelatedManagerByName(db, r, "test_gfk")
}
