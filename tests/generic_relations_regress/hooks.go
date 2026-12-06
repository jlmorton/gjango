package generic_relations_regress

import (
	"context"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
)

var NodeDeleteBlocked = false

func init() {
	_ = orm.RegisterContentType(orm.DefaultRegistry)

	orm.ConnectPreDelete(NodeMeta, func(_ context.Context, _ *orm.ModelMeta, obj orm.Model) error {
		if NodeDeleteBlocked {
			return dberr.NewProtectedError("Not allowed to delete.", 1)
		}
		return nil
	})
}

func PlaceLinks(db *conn.DB, p *Place) (*orm.GenericRelatedObjectManager, error) {
	return orm.NewGenericRelatedManagerByName(db, p, "links")
}

func RestaurantLinks(db *conn.DB, r *Restaurant) (*orm.GenericRelatedObjectManager, error) {
	return orm.NewGenericRelatedManagerByName(db, r, "links")
}

func LinkTargets(db *conn.DB, l *Link) *orm.QuerySet[*HasLinkThing] {
	return HasLinkThingObjects(db).Filter(orm.KV{"links": l})
}
