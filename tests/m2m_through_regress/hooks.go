package m2m_through_regress

import (
	"context"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/orm"
)

// AuthUser represents django.contrib.auth.models.User for m2m_through_regress.
type AuthUser struct {
	orm.BaseModel
	ID       int64
	Username string
	Email    string
	Password string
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

func (u *AuthUser) GroupSet(db *conn.DB) (*orm.ManyRelatedManager, error) {
	return orm.NewM2MManager(db, u, "group_set")
}

func AuthUserObjects(db *conn.DB) *orm.Manager[*AuthUser] {
	return orm.NewManager[*AuthUser](db, AuthUserMeta)
}

func createAuthUser(ctx context.Context, db *conn.DB, username, email, password string) (*AuthUser, error) {
	return AuthUserObjects(db).Create(ctx, orm.KV{
		"username": username,
		"email":    email,
		"password": password,
	})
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
		orm.NewCharField("username", orm.WithUnique(), orm.WithMaxLength(150)),
		orm.NewCharField("email", orm.WithBlank(), orm.WithMaxLength(254)),
		orm.NewCharField("password", orm.WithMaxLength(128)),
	},
	New: func() orm.Model {
		u := &AuthUser{}
		u.State().Adding = true
		return u
	},
}

func init() {
	_ = orm.DefaultRegistry.Register(AuthUserMeta)
}
