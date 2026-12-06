package proxy_model_inheritance

import (
	"context"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

type niceModel struct {
	orm.BaseModel
	ID int64
}

func (m *niceModel) ModelMeta() *orm.ModelMeta         { return niceModelMeta }
func (m *niceModel) PK() any                           { return m.ID }
func (m *niceModel) SetPK(val any) error               { return m.SetFieldValue("id", val) }
func (m *niceModel) GetFieldValue(a string) (any, error) {
	if a == "id" {
		return m.ID, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("NiceModel", a, "", nil)
}
func (m *niceModel) SetFieldValue(a string, val any) error {
	if a == "id" {
		if val == nil {
			m.ID = 0
			return nil
		}
		v, err := _dgoToInt64(val)
		if err != nil {
			return err
		}
		m.ID = v
		return nil
	}
	return dberr.NewFieldDoesNotExistError("NiceModel", a, "", nil)
}

var niceModelMeta = &orm.ModelMeta{
	AppLabel:   "app2",
	ModelName:  "nicemodel",
	ObjectName: "NiceModel",
	DBTable:    "app2_nicemodel",
	Managed:    true,
	ManagedSet: true,
	LocalFields: []orm.Field{
		orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
	},
	New: func() orm.Model {
		m := &niceModel{}
		m.State().Adding = true
		return m
	},
}

type app1ProxyModel struct {
	orm.BaseModel
	ID int64
}

func (m *app1ProxyModel) ModelMeta() *orm.ModelMeta         { return app1ProxyModelMeta }
func (m *app1ProxyModel) PK() any                           { return m.ID }
func (m *app1ProxyModel) SetPK(val any) error               { return m.SetFieldValue("id", val) }
func (m *app1ProxyModel) GetFieldValue(a string) (any, error) {
	if a == "id" {
		return m.ID, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("ProxyModel", a, "", nil)
}
func (m *app1ProxyModel) SetFieldValue(a string, val any) error {
	if a == "id" {
		if val == nil {
			m.ID = 0
			return nil
		}
		v, err := _dgoToInt64(val)
		if err != nil {
			return err
		}
		m.ID = v
		return nil
	}
	return dberr.NewFieldDoesNotExistError("ProxyModel", a, "", nil)
}

var app1ProxyModelMeta = &orm.ModelMeta{
	AppLabel:      "app1",
	ModelName:     "proxymodel",
	ObjectName:    "ProxyModel",
	DBTable:       "app2_nicemodel",
	Proxy:         true,
	ProxyForModel: niceModelMeta,
	Managed:       true,
	ManagedSet:    true,
	New: func() orm.Model {
		m := &app1ProxyModel{}
		m.State().Adding = true
		return m
	},
}

// TestProxyModelInheritanceTests ports Django's ProxyModelInheritanceTests (1 test).
func TestProxyModelInheritanceTests(t *testing.T) {
	reg := orm.NewRegistry()
	ormtest.AssertNoError(t, reg.Register(niceModelMeta, app1ProxyModelMeta))
	ttc := ormtest.NewTransactionTestCase(t, reg)

	ttc.RunCtx("ProxyModelInheritanceTests/test_table_exists", func(t *testing.T, ctx context.Context, db *conn.DB) {
		nCount, err := orm.NewManager[*niceModel](db, niceModelMeta).Count(ctx)
		ormtest.AssertNoError(t, err)
		if nCount != 0 {
			t.Fatalf("expected NiceModel count=0, got %d", nCount)
		}
		pCount, err := orm.NewManager[*app1ProxyModel](db, app1ProxyModelMeta).Count(ctx)
		ormtest.AssertNoError(t, err)
		if pCount != 0 {
			t.Fatalf("expected ProxyModel count=0, got %d", pCount)
		}
	})
}

// TestMultiTableInheritanceProxyTest ports Django's MultiTableInheritanceProxyTest (2 tests).
func TestMultiTableInheritanceProxyTest(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("MultiTableInheritanceProxyTest/test_model_subclass_proxy", func(t *testing.T, ctx context.Context, db *conn.DB) {
		instance, err := ConcreteModelSubclassProxyObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		_, _, err = instance.Delete(ctx, db)
		ormtest.AssertNoError(t, err)

		c1, err := ConcreteModelSubclassProxyObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		c2, err := ConcreteModelSubclassObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		c3, err := ConcreteModelObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if c1 != 0 || c2 != 0 || c3 != 0 {
			t.Fatalf("expected all counts=0, got (%d, %d, %d)", c1, c2, c3)
		}
	})

	tc.RunCtx("MultiTableInheritanceProxyTest/test_deletion_through_intermediate_proxy", func(t *testing.T, ctx context.Context, db *conn.DB) {
		child, err := ConcreteModelSubclassObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		proxy, err := ProxyModelObjects(db).Get(ctx, orm.KV{"pk": child.PK()})
		ormtest.AssertNoError(t, err)
		_, _, err = proxy.Delete(ctx, db)
		ormtest.AssertNoError(t, err)

		ex1, err := ConcreteModelObjects(db).Exists(ctx)
		ormtest.AssertNoError(t, err)
		ex2, err := ConcreteModelSubclassObjects(db).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if ex1 || ex2 {
			t.Fatalf("expected ConcreteModel and ConcreteModelSubclass empty, got (%v, %v)", ex1, ex2)
		}
	})
}
