package extra_regress

import (
	"context"
	"fmt"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
)

type AuthUser struct {
	orm.BaseModel
	ID       int64
	Username string
	Email    string
	Password string
}

var AuthUserMeta = &orm.ModelMeta{
	AppLabel:   "auth",
	ModelName:  "user",
	ObjectName: "User",
	DBTable:    "auth_user",
	Managed:    true,
	ManagedSet: true,
	LocalFields: []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		orm.NewCharField("username", orm.WithMaxLength(150), orm.WithUnique()),
		orm.NewCharField("email", orm.WithMaxLength(254), orm.WithBlank()),
		orm.NewCharField("password", orm.WithMaxLength(128)),
	},
	New: func() orm.Model {
		u := &AuthUser{}
		u.State().Adding = true
		return u
	},
}

func AuthUserObjects(db *conn.DB, opts ...orm.QuerySetOption[*AuthUser]) *orm.Manager[*AuthUser] {
	return orm.NewManager[*AuthUser](db, AuthUserMeta, opts...)
}

func (u *AuthUser) ModelMeta() *orm.ModelMeta { return AuthUserMeta }
func (u *AuthUser) PK() any                  { return u.ID }
func (u *AuthUser) SetPK(val any) error      { return u.SetFieldValue("id", val) }
func (u *AuthUser) GetFieldValue(attname string) (any, error) {
	switch attname {
	case "id":
		return u.ID, nil
	case "username":
		return u.Username, nil
	case "email":
		return u.Email, nil
	case "password":
		return u.Password, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("User", attname, "", nil)
}
func (u *AuthUser) SetFieldValue(attname string, val any) error {
	switch attname {
	case "id":
		if val == nil {
			u.ID = 0
			return nil
		}
		v, err := _dgoToInt64(val)
		if err != nil {
			return err
		}
		u.ID = v
		return nil
	case "username":
		if val == nil {
			u.Username = ""
			return nil
		}
		v, err := _dgoToString(val)
		if err != nil {
			return err
		}
		u.Username = v
		return nil
	case "email":
		if val == nil {
			u.Email = ""
			return nil
		}
		v, err := _dgoToString(val)
		if err != nil {
			return err
		}
		u.Email = v
		return nil
	case "password":
		if val == nil {
			u.Password = ""
			return nil
		}
		v, err := _dgoToString(val)
		if err != nil {
			return err
		}
		u.Password = v
		return nil
	}
	return dberr.NewFieldDoesNotExistError("User", attname, "", nil)
}

func (m *RevisionableModel) NewRevision() *RevisionableModel {
	nr := NewRevisionableModel()
	nr.BaseID = m.BaseID
	nr.Title = m.Title
	nr.When = m.When
	return nr
}

func (m *TestObject) String() string {
	return fmt.Sprintf("TestObject: %s,%s,%s", m.First, m.Second, m.Third)
}

func init() {
	orm.RegisterDefault("extra_regress.RevisionableModel", "when", func() any {
		return time.Now()
	})
	RevisionableModelMeta.CustomSave = func(ctx context.Context, db *conn.DB, model orm.Model, opts ...orm.SaveOption) error {
		if err := orm.SaveBase(ctx, db, model, opts...); err != nil {
			return err
		}
		rm := model.(*RevisionableModel)
		if !rm.BaseID.Valid {
			rm.SetBase(rm)
			return orm.SaveBase(ctx, db, model)
		}
		return nil
	}
}
