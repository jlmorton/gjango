package generic_relations

import (
	"context"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
)

func init() {
	_ = orm.RegisterContentType(orm.DefaultRegistry)

	GeckoMeta.DefaultManagerFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.Filter(orm.KV{"has_tail": true})
	}
}

func SetTaggedItemContentObject(ctx context.Context, db *conn.DB, ti *TaggedItem, target orm.Model) error {
	return orm.SetGenericForeignKey(ctx, db, ti, "content_object", target)
}

func GetTaggedItemContentObject(ctx context.Context, db *conn.DB, ti *TaggedItem) (orm.Model, error) {
	return orm.GetGenericForeignKey(ctx, db, ti, "content_object")
}

func SetValuableTaggedItemContentObject(ctx context.Context, db *conn.DB, ti *ValuableTaggedItem, target orm.Model) error {
	return orm.SetGenericForeignKey(ctx, db, ti, "content_object", target)
}

func GetValuableTaggedItemContentObject(ctx context.Context, db *conn.DB, ti *ValuableTaggedItem) (orm.Model, error) {
	return orm.GetGenericForeignKey(ctx, db, ti, "content_object")
}

func GetForConcreteObj(ctx context.Context, db *conn.DB, m *ForConcreteModelModel) (orm.Model, error) {
	return orm.GetGenericForeignKey(ctx, db, m, "obj")
}

func SetForConcreteObj(ctx context.Context, db *conn.DB, m *ForConcreteModelModel, target orm.Model) error {
	return orm.SetGenericForeignKey(ctx, db, m, "obj", target)
}

func GetForProxyObj(ctx context.Context, db *conn.DB, m *ForProxyModelModel) (orm.Model, error) {
	return orm.GetGenericForeignKey(ctx, db, m, "obj")
}

func SetForProxyObj(ctx context.Context, db *conn.DB, m *ForProxyModelModel, target orm.Model) error {
	return orm.SetGenericForeignKey(ctx, db, m, "obj", target)
}

func AnimalTags(db *conn.DB, a *Animal) (*orm.GenericRelatedObjectManager, error) {
	return orm.NewGenericRelatedManagerByName(db, a, "tags")
}

func AnimalComparisons(db *conn.DB, a *Animal) (*orm.GenericRelatedObjectManager, error) {
	return orm.NewGenericRelatedManagerByName(db, a, "comparisons")
}

func VegetableTags(db *conn.DB, v *Vegetable) (*orm.GenericRelatedObjectManager, error) {
	return orm.NewGenericRelatedManagerByName(db, v, "tags")
}

func ManualPKTags(db *conn.DB, m *ManualPK) (*orm.GenericRelatedObjectManager, error) {
	return orm.NewGenericRelatedManagerByName(db, m, "tags")
}

func ConcreteRelatedBases(db *conn.DB, c *ConcreteRelatedModel) (*orm.GenericRelatedObjectManager, error) {
	return orm.NewGenericRelatedManagerByName(db, c, "bases")
}

func ProxyRelatedBases(db *conn.DB, p *ProxyRelatedModel) (*orm.GenericRelatedObjectManager, error) {
	return orm.NewGenericRelatedManagerByName(db, p, "bases")
}
