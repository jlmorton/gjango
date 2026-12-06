package m2m_regress

import (
	"github.com/go-django-orm/go-django-orm/orm"
)

type authUserStub struct {
	orm.BaseModel
	ID int64
}

func (u *authUserStub) ModelMeta() *orm.ModelMeta          { return authUserStubMeta }
func (u *authUserStub) PK() any                            { return u.ID }
func (u *authUserStub) SetPK(val any) error                { return nil }
func (u *authUserStub) GetFieldValue(string) (any, error)  { return u.ID, nil }
func (u *authUserStub) SetFieldValue(string, any) error    { return nil }

var authUserStubMeta = &orm.ModelMeta{
	AppLabel:   "auth",
	ModelName:  "user",
	ObjectName: "User",
	DBTable:    "auth_user",
	Managed:    true,
	ManagedSet: true,
	LocalFields: []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
	},
	New: func() orm.Model {
		u := &authUserStub{}
		u.State().Adding = true
		return u
	},
}

func init() {
	_ = orm.DefaultRegistry.Register(authUserStubMeta)
}
