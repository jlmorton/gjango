package delete

import (
	"context"
	"sync"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/orm"
)

var (
	hookStateMu sync.Mutex
	hookCtx     context.Context
	hookDB      *conn.DB
)

func setHookContext(ctx context.Context, db *conn.DB) {
	hookStateMu.Lock()
	hookCtx = ctx
	hookDB = db
	hookStateMu.Unlock()
}

func getHookContext() (context.Context, *conn.DB) {
	hookStateMu.Lock()
	defer hookStateMu.Unlock()
	if hookCtx == nil {
		return context.Background(), hookDB
	}
	return hookCtx, hookDB
}

// GetDefaultR mirrors delete.models.get_default_r.
func GetDefaultR(ctx context.Context, db *conn.DB) (int64, error) {
	r, _, err := RObjects(db).GetOrCreate(ctx, orm.KV{"is_default": true})
	if err != nil {
		return 0, err
	}
	return r.ID, nil
}

// RegisterDeleteHooks wires callable defaults and ON DELETE SET callables for tests/delete.
func RegisterDeleteHooks(ctx context.Context, db *conn.DB) func() {
	setHookContext(ctx, db)
	callable := func() any {
		c, d := getHookContext()
		if d == nil {
			return int64(0)
		}
		pk, err := GetDefaultR(c, d)
		if err != nil {
			panic(err)
		}
		return pk
	}
	orm.RegisterDefault("delete.A", "setdefault", callable)
	orm.RegisterOnDeleteSet("delete.models.get_default_r", callable)
	return func() {
		orm.RegisterDefault("delete.A", "setdefault", nil)
		orm.RegisterOnDeleteSet("delete.models.get_default_r", nil)
	}
}

// CreateA mirrors delete.models.create_a.
func CreateA(ctx context.Context, db *conn.DB, name string) (*A, error) {
	a := &A{Name: name}
	a.State().Adding = true

	createR := func() (*R, error) {
		return RObjects(db).Create(ctx, orm.KV{})
	}
	var err error
	var r *R

	if r, err = createR(); err != nil {
		return nil, err
	}
	a.SetAuto(r)

	if r, err = createR(); err != nil {
		return nil, err
	}
	a.SetAutoNullable(r)

	if r, err = createR(); err != nil {
		return nil, err
	}
	a.SetSetvalue(r)

	if r, err = createR(); err != nil {
		return nil, err
	}
	a.SetSetnull(r)

	if r, err = createR(); err != nil {
		return nil, err
	}
	a.SetSetdefault(r)

	if r, err = createR(); err != nil {
		return nil, err
	}
	a.SetSetdefaultNone(r)

	if r, err = createR(); err != nil {
		return nil, err
	}
	a.SetCascade(r)

	if r, err = createR(); err != nil {
		return nil, err
	}
	a.SetCascadeNullable(r)

	if r, err = createR(); err != nil {
		return nil, err
	}
	a.SetProtect(r)

	if r, err = createR(); err != nil {
		return nil, err
	}
	a.SetRestrict(r)

	if r, err = createR(); err != nil {
		return nil, err
	}
	a.SetDonothing(r)

	if r, err = createR(); err != nil {
		return nil, err
	}
	a.SetO2oSetnull(r)

	child, err := RChildObjects(db).Create(ctx, orm.KV{})
	if err != nil {
		return nil, err
	}
	a.SetChild(child)

	childSetnull, err := RChildObjects(db).Create(ctx, orm.KV{})
	if err != nil {
		return nil, err
	}
	a.SetChildSetnull(childSetnull)

	if err := a.Save(ctx, db); err != nil {
		return nil, err
	}
	return a, nil
}
