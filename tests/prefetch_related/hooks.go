package prefetch_related

import (
	"context"
	"fmt"
	"slices"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
)

func init() {
	TeacherMeta.DefaultManagerFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.PrefetchRelated("qualifications")
	}

	BookmarkMeta.GenericRelations = []*orm.GenericRelation{
		orm.NewGenericRelation("tags", "prefetch_related.TaggedItem", orm.WithGenericRelatedQueryName("bookmarks")),
		orm.NewGenericRelation(
			"favorite_tags",
			"prefetch_related.TaggedItem",
			orm.WithGenericContentTypeField("favorite_ct"),
			orm.WithGenericObjectIDField("favorite_fkey"),
			orm.WithGenericRelatedQueryName("favorite_bookmarks"),
		),
	}

	TaggedItemMeta.GenericForeignKeys = []*orm.GenericForeignKey{
		orm.NewGenericForeignKey("content_object", "content_type", "object_id"),
		orm.NewGenericForeignKey("created_by", "created_by_ct", "created_by_fkey"),
		orm.NewGenericForeignKey("favorite", "favorite_ct", "favorite_fkey"),
	}

	CommentMeta.GenericForeignKeys = []*orm.GenericForeignKey{
		orm.NewGenericForeignKey("content_object", "content_type", "object_pk"),
		orm.NewGenericForeignKey("content_object_uuid", "content_type_uuid", "object_pk_uuid"),
	}

	PersonMeta.PropertyGetters = map[string]func(orm.Model) (any, error){
		"primary_house": func(m orm.Model) (any, error) {
			p, ok := m.(*Person)
			if !ok || p == nil {
				return nil, nil
			}
			return p.PrimaryHouse(context.Background(), nil)
		},
		"all_houses": func(m orm.Model) (any, error) {
			p, ok := m.(*Person)
			if !ok || p == nil {
				return nil, nil
			}
			houses, err := p.AllHouses(context.Background(), nil)
			if err != nil {
				return nil, err
			}
			out := make([]orm.Model, len(houses))
			for i, h := range houses {
				out[i] = h
			}
			return out, nil
		},
	}
}

func (p *Person) AllHouses(ctx context.Context, db *conn.DB) ([]*House, error) {
	rm, err := p.Houses(db)
	if err != nil {
		return nil, err
	}
	items, err := rm.All().Fetch(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*House, len(items))
	for i, it := range items {
		out[i] = it.(*House)
	}
	return out, nil
}

func (p *Person) PrimaryHouse(ctx context.Context, db *conn.DB) (*House, error) {
	houses, err := p.AllHouses(ctx, db)
	if err != nil {
		return nil, err
	}
	if len(houses) == 0 {
		return nil, nil
	}
	type houseCount struct {
		h   *House
		cnt int64
	}
	counts := make([]houseCount, len(houses))
	for i, h := range houses {
		rMgr, err := h.Rooms(db)
		if err != nil {
			return nil, err
		}
		cnt, err := rMgr.Count(ctx)
		if err != nil {
			return nil, err
		}
		counts[i] = houseCount{h: h, cnt: cnt}
	}
	slices.SortStableFunc(counts, func(a, b houseCount) int {
		if a.cnt > b.cnt {
			return -1
		}
		if a.cnt < b.cnt {
			return 1
		}
		return 0
	})
	return counts[0].h, nil
}

func getGenericTarget(ctx context.Context, db *conn.DB, inst orm.Model, attrName, ctField, fkField string) (orm.Model, error) {
	if cached, ok := inst.State().GetCachedField(attrName); ok {
		if cached == nil {
			return nil, nil
		}
		if m, ok := cached.(orm.Model); ok {
			return m, nil
		}
	}
	ctRaw, err := inst.GetFieldValue(ctField)
	if err != nil || ctRaw == nil {
		return nil, err
	}
	fkRaw, err := inst.GetFieldValue(fkField)
	if err != nil || fkRaw == nil {
		return nil, err
	}
	var ctID int64
	switch v := ctRaw.(type) {
	case int64:
		ctID = v
	case types.Null[int64]:
		if !v.Valid {
			return nil, nil
		}
		ctID = v.V
	default:
		if s := fmt.Sprint(v); s == "" || s == "{0 false}" {
			return nil, nil
		}
		if iv, ok := ctRaw.(interface{ IsValid() bool }); ok && !iv.IsValid() {
			return nil, nil
		}
		if _, err := fmt.Sscan(fmt.Sprint(ctRaw), &ctID); err != nil || ctID == 0 {
			return nil, nil
		}
	}
	if ctID == 0 {
		return nil, nil
	}
	var fkStr string
	switch v := fkRaw.(type) {
	case string:
		fkStr = v
	case types.Null[string]:
		if !v.Valid {
			return nil, nil
		}
		fkStr = v.V
	case int64:
		if v == 0 {
			return nil, nil
		}
		fkStr = fmt.Sprintf("%d", v)
	case types.Null[int64]:
		if !v.Valid || v.V == 0 {
			return nil, nil
		}
		fkStr = fmt.Sprintf("%d", v.V)
	default:
		fkStr = fmt.Sprint(v)
	}
	if fkStr == "" || fkStr == "0" || fkStr == "{0 false}" || fkStr == "{ false}" {
		return nil, nil
	}
	if db == nil {
		return nil, nil
	}
	ct, err := orm.GetContentTypeByID(ctx, db, orm.DefaultRegistry, ctID)
	if err != nil {
		return nil, err
	}
	targetMeta, ok := orm.DefaultRegistry.GetModel(ct.AppLabel, ct.Model)
	if !ok || targetMeta == nil {
		return nil, fmt.Errorf("unknown ContentType %s.%s", ct.AppLabel, ct.Model)
	}
	var pkArg any = fkRaw
	if targetMeta.PK != nil {
		if pv, pErr := targetMeta.PK.GetPrepValue(fkStr); pErr == nil {
			pkArg = pv
		}
	}
	obj, err := orm.NewManager[orm.Model](db, targetMeta).Get(ctx, orm.KV{"pk": pkArg})
	if err != nil {
		return nil, err
	}
	inst.State().SetCachedField(attrName, obj)
	return obj, nil
}

func (ti *TaggedItem) ContentObject(ctx context.Context, db *conn.DB) (orm.Model, error) {
	if cached, ok := ti.State().GetCachedField("content_object"); ok {
		if cached == nil {
			return nil, nil
		}
		return cached.(orm.Model), nil
	}
	return getGenericTarget(ctx, db, ti, "content_object", "content_type_id", "object_id")
}

func (ti *TaggedItem) CreatedBy(ctx context.Context, db *conn.DB) (orm.Model, error) {
	if cached, ok := ti.State().GetCachedField("created_by"); ok {
		if cached == nil {
			return nil, nil
		}
		return cached.(orm.Model), nil
	}
	if !ti.CreatedByCtID.Valid || !ti.CreatedByFkey.Valid {
		return nil, nil
	}
	return getGenericTarget(ctx, db, ti, "created_by", "created_by_ct_id", "created_by_fkey")
}

func (ti *TaggedItem) Favorite(ctx context.Context, db *conn.DB) (orm.Model, error) {
	if cached, ok := ti.State().GetCachedField("favorite"); ok {
		if cached == nil {
			return nil, nil
		}
		return cached.(orm.Model), nil
	}
	if !ti.FavoriteCtID.Valid || !ti.FavoriteFkey.Valid {
		return nil, nil
	}
	return getGenericTarget(ctx, db, ti, "favorite", "favorite_ct_id", "favorite_fkey")
}

func (ti *TaggedItem) FavoriteBookmarks(ctx context.Context, db *conn.DB) ([]*Bookmark, error) {
	if cached, ok := ti.State().Prefetched("favorite_bookmarks"); ok {
		out := make([]*Bookmark, len(cached))
		for i, m := range cached {
			out[i] = m.(*Bookmark)
		}
		return out, nil
	}
	if !ti.FavoriteCtID.Valid || !ti.FavoriteFkey.Valid {
		return nil, nil
	}
	ct, err := orm.GetOrCreateContentTypeForModel(ctx, db, BookmarkMeta)
	if err != nil {
		return nil, err
	}
	if ti.FavoriteCtID.V != ct.ID {
		return nil, nil
	}
	return BookmarkObjects(db).Filter(orm.KV{"pk": ti.FavoriteFkey.V}).Fetch(ctx)
}

func (b *Bookmark) Tags(ctx context.Context, db *conn.DB) ([]*TaggedItem, error) {
	if cached, ok := b.State().Prefetched("tags"); ok {
		out := make([]*TaggedItem, len(cached))
		for i, m := range cached {
			out[i] = m.(*TaggedItem)
		}
		return out, nil
	}
	ct, err := orm.GetOrCreateContentTypeForModel(ctx, db, BookmarkMeta)
	if err != nil {
		return nil, err
	}
	return TaggedItemObjects(db).Filter(orm.KV{"content_type": ct.ID, "object_id": b.ID}).Fetch(ctx)
}

func (b *Bookmark) FavoriteTags(ctx context.Context, db *conn.DB) ([]*TaggedItem, error) {
	if cached, ok := b.State().Prefetched("favorite_tags"); ok {
		out := make([]*TaggedItem, len(cached))
		for i, m := range cached {
			out[i] = m.(*TaggedItem)
		}
		return out, nil
	}
	ct, err := orm.GetOrCreateContentTypeForModel(ctx, db, BookmarkMeta)
	if err != nil {
		return nil, err
	}
	return TaggedItemObjects(db).Filter(orm.KV{"favorite_ct": ct.ID, "favorite_fkey": fmt.Sprint(b.ID)}).Fetch(ctx)
}

func (c *Comment) ContentObject(ctx context.Context, db *conn.DB) (orm.Model, error) {
	if cached, ok := c.State().GetCachedField("content_object"); ok {
		if cached == nil {
			return nil, nil
		}
		return cached.(orm.Model), nil
	}
	if !c.ContentTypeID.Valid || c.ObjectPk == "" {
		return nil, nil
	}
	return getGenericTarget(ctx, db, c, "content_object", "content_type_id", "object_pk")
}

func (c *Comment) ContentObjectUUID(ctx context.Context, db *conn.DB) (orm.Model, error) {
	if cached, ok := c.State().GetCachedField("content_object_uuid"); ok {
		if cached == nil {
			return nil, nil
		}
		return cached.(orm.Model), nil
	}
	if !c.ContentTypeUUIDID.Valid || c.ObjectPkUUID == "" {
		return nil, nil
	}
	return getGenericTarget(ctx, db, c, "content_object_uuid", "content_type_uuid_id", "object_pk_uuid")
}
