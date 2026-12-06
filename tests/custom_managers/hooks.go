package custom_managers

import (
	"context"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
)

var (
	funPeopleFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.Filter(orm.KV{"fun": true})
	}
	boringPeopleFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.Filter(orm.KV{"fun": false})
	}
)

func init() {
	_ = orm.RegisterContentType(orm.DefaultRegistry)

	FunPersonMeta.DefaultManagerFilter = funPeopleFilter
	BookMeta.DefaultManagerFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.Filter(orm.KV{"is_published": true})
	}
	FastCarAsDefaultMeta.DefaultManagerFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.Filter(orm.KV{"top_speed__gt": 150})
	}
	RestrictedModelMeta.DefaultManagerFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.Filter(orm.KV{"is_public": true})
	}
	OneToOneRestrictedModelMeta.DefaultManagerFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.Filter(orm.KV{"is_public": true})
	}
}

func PersonFullName(p *Person) string {
	return p.FirstName + " " + p.LastName
}

// PersonManager mirrors custom_managers.models.PersonManager.
type PersonManager struct {
	*orm.Manager[*Person]
}

func NewPersonManager(db *conn.DB) *PersonManager {
	return &PersonManager{Manager: PersonObjects(db)}
}

func (m *PersonManager) GetFunPeople() *orm.QuerySet[*Person] {
	return m.Filter(orm.KV{"fun": true})
}

func PersonFunPeople(db *conn.DB) *orm.QuerySet[*Person] {
	return PersonObjects(db).Filter(orm.KV{"fun": true})
}

func PersonBoringPeople(db *conn.DB) *orm.QuerySet[*Person] {
	return PersonObjects(db).Filter(orm.KV{"fun": false})
}

// CustomQuerySet mirrors custom_managers.models.CustomQuerySet.
type CustomQuerySet struct {
	*orm.QuerySet[*Person]
	FilterCustomQuerySet bool
}

func NewCustomQuerySet(qs *orm.QuerySet[*Person]) *CustomQuerySet {
	return &CustomQuerySet{QuerySet: qs}
}

func (c *CustomQuerySet) Filter(args ...any) *CustomQuerySet {
	return &CustomQuerySet{
		QuerySet:             c.QuerySet.Filter(orm.KV{"fun": true}),
		FilterCustomQuerySet: true,
	}
}

func (c *CustomQuerySet) PublicMethod() *CustomQuerySet {
	return &CustomQuerySet{QuerySet: c.QuerySet.All(), FilterCustomQuerySet: c.FilterCustomQuerySet}
}

// CustomManager mirrors custom_managers.models.CustomManager.
type CustomManager struct {
	*orm.Manager[*Person]
	InitArg             string
	FilterCustomManager bool
}

func NewCustomManager(db *conn.DB, arg string) *CustomManager {
	return &CustomManager{Manager: PersonObjects(db), InitArg: arg}
}

func (m *CustomManager) Filter(args ...any) *CustomQuerySet {
	return &CustomQuerySet{
		QuerySet:             m.Manager.Filter(orm.KV{"fun": true}),
		FilterCustomQuerySet: true,
	}
}

func (m *CustomManager) ManagerOnly() *CustomQuerySet {
	return NewCustomQuerySet(m.Manager.All())
}

func BookPublishedObjects(db *conn.DB) *orm.Manager[*Book] {
	return orm.NewManager[*Book](db, BookMeta)
}

func BookBaseObjects(db *conn.DB) *orm.Manager[*Book] {
	return orm.NewBaseManager[*Book](db, BookMeta)
}

func BookAnnotatedObjects(db *conn.DB) *orm.QuerySet[*Book] {
	return orm.NewBaseManager[*Book](db, BookMeta).Annotate(map[string]orm.Expression{
		"favorite_avg": orm.Avg("favorite_books__favorite_thing_id"),
	})
}

func CarFastCars(db *conn.DB) *orm.QuerySet[*Car] {
	return CarObjects(db).Filter(orm.KV{"top_speed__gt": 150})
}

func FastCarAsBaseBaseManager(db *conn.DB) *orm.QuerySet[*FastCarAsBase] {
	return orm.NewBaseManager[*FastCarAsBase](db, FastCarAsBaseMeta).Filter(orm.KV{"top_speed__gt": 150})
}

func RestrictedModelPlainManager(db *conn.DB) *orm.Manager[*RestrictedModel] {
	return orm.NewBaseManager[*RestrictedModel](db, RestrictedModelMeta)
}

func OneToOneRestrictedModelPlainManager(db *conn.DB) *orm.Manager[*OneToOneRestrictedModel] {
	return orm.NewBaseManager[*OneToOneRestrictedModel](db, OneToOneRestrictedModelMeta)
}

func SetPersonFavoriteThing(ctx context.Context, db *conn.DB, p *Person, target orm.Model) error {
	return orm.SetGenericForeignKey(ctx, db, p, "favorite_thing", target)
}

func SetFunPersonFavoriteThing(ctx context.Context, db *conn.DB, p *FunPerson, target orm.Model) error {
	return orm.SetGenericForeignKey(ctx, db, p, "favorite_thing", target)
}

func BookFavoriteThings(db *conn.DB, b *Book, opts ...orm.RelatedManagerOption) (*orm.GenericRelatedObjectManager, error) {
	return orm.NewGenericRelatedManagerByName(db, b, "favorite_things", opts...)
}

func BookFunPeopleFavoriteThings(db *conn.DB, b *Book, opts ...orm.RelatedManagerOption) (*orm.GenericRelatedObjectManager, error) {
	return orm.NewGenericRelatedManagerByName(db, b, "fun_people_favorite_things", opts...)
}

func BookFavoriteBooksWithOpts(db *conn.DB, b *Book, opts ...orm.RelatedManagerOption) (*orm.RelatedManager, error) {
	return orm.NewRelatedManagerByName(db, b, "favorite_books", opts...)
}

func BookAuthorsWithOpts(db *conn.DB, b *Book, opts ...orm.RelatedManagerOption) (*orm.ManyRelatedManager, error) {
	return orm.NewM2MManager(db, b, "authors", opts...)
}
