package queries

import (
	"fmt"
	"strconv"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
)

func init() {
	orm.RegisterDefault("queries.DateTimePK", "date", func() any {
		return time.Now().UTC().Truncate(time.Microsecond)
	})

	// CreatedField has db_returning=True and default=Now.
	ReturningModelMeta.LocalFields[1] = orm.NewDateTimeField(
		"created",
		orm.WithEditable(false),
		orm.WithDBDefaultExpr(orm.Now()),
	)
	NonIntegerPKReturningModelMeta.LocalFields[0] = orm.NewDateTimeField(
		"created",
		orm.WithPrimaryKey(),
		orm.WithUnique(),
		orm.WithEditable(false),
		orm.WithDBDefaultExpr(orm.Now()),
	)

	ManagedModelMeta.DefaultManagerFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.Filter(orm.KV{"public": true, "tag__name": "t1"})
	}
	MemberMeta.DefaultManagerFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
		return qs.SelectRelated("details")
	}

	_ = RegisterModels(orm.DefaultRegistry)
}

func newQueriesRegistry(excludeJSON ...bool) *orm.Registry {
	reg := orm.NewRegistry()
	_ = RegisterModels(reg)
	return reg
}

// ManagedModelNormalObjects returns the unfiltered normal_manager for ManagedModel.
func ManagedModelNormalObjects(db *conn.DB, opts ...orm.QuerySetOption[*ManagedModel]) *orm.Manager[*ManagedModel] {
	return orm.NewBaseManager[*ManagedModel](db, ManagedModelMeta, opts...)
}

func (m *NamedCategory) String() string    { return m.Name }
func (m *Tag) String() string              { return m.Name }
func (m *Note) String() string             { return m.Note }
func (m *Annotation) String() string       { return m.Name }
func (m *ExtraInfo) String() string        { return m.Info }
func (m *Author) String() string           { return m.Name }
func (m *Item) String() string             { return m.Name }
func (m *Report) String() string           { return m.Name }
func (m *Cover) String() string            { return m.Title }
func (m *Number) String() string           { return strconv.FormatInt(m.Num, 10) }
func (m *ManagedModel) String() string     { return m.Data }
func (m *Celebrity) String() string        { return m.Name }
func (m *LeafA) String() string            { return m.Data }
func (m *ReservedName) String() string     { return m.Name }
func (m *SharedConnection) String() string { return m.Data }
func (m *SingleObject) String() string     { return m.Name }
func (m *Plaything) String() string        { return m.Name }
func (m *Article) String() string          { return m.Name }
func (m *Food) String() string             { return m.Name }
func (m *Node) String() string             { return fmt.Sprintf("%d", m.Num) }
func (m *ObjectA) String() string          { return m.Name }
func (m *ObjectB) String() string          { return m.Name }
func (m *ObjectC) String() string          { return m.Name }
func (m *SimpleCategory) String() string   { return m.Name }
func (m *SpecialCategory) String() string  { return m.Name }
func (m *CategoryItem) String() string     { return fmt.Sprintf("CategoryItem: %d", m.CategoryID) }
func (m *OneToOneCategory) String() string { return fmt.Sprintf("one2one %s", m.NewName) }
func (m *Job) String() string              { return m.Name }
func (m *Responsibility) String() string   { return m.Description }
func (m *Identifier) String() string       { return m.Name }
func (m *Order) String() string            { return m.Name.V }
func (m *OrderItem) String() string        { return strconv.FormatInt(m.Status, 10) }
func (m *Task) String() string             { return m.Title }
func (m *Staff) String() string            { return m.Name }
func (m *StaffUser) String() string        { return fmt.Sprintf("StaffUser:%d", m.BaseuserPtrID) }
func (m *Company) String() string          { return m.Name }
