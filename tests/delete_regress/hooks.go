package delete_regress

import (
	"context"
	"sync"
	"sync/atomic"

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

// GetBestToy mirrors delete_regress.models.get_best_toy.
func GetBestToy(ctx context.Context, db *conn.DB) (*Toy, error) {
	toy, _, err := ToyObjects(db).GetOrCreate(ctx, orm.KV{"name": "best"})
	return toy, err
}

// GetWorstToy mirrors delete_regress.models.get_worst_toy.
func GetWorstToy(ctx context.Context, db *conn.DB) (*Toy, error) {
	toy, _, err := ToyObjects(db).GetOrCreate(ctx, orm.KV{"name": "worst"})
	return toy, err
}

// RegisterCollectorHooks registers get_best_toy / get_worst_toy callables and
// returns a cleanup func plus call counters.
func RegisterCollectorHooks(ctx context.Context, db *conn.DB) (bestCalls *atomic.Int64, worstCalls *atomic.Int64, cleanup func()) {
	setHookContext(ctx, db)
	bestCalls = &atomic.Int64{}
	worstCalls = &atomic.Int64{}

	orm.RegisterDefault("delete_regress.Collector", "best_toy", func() any {
		bestCalls.Add(1)
		c, d := getHookContext()
		if d == nil {
			return int64(0)
		}
		toy, err := GetBestToy(c, d)
		if err != nil {
			panic(err)
		}
		return toy
	})
	orm.RegisterOnDeleteSet("delete_regress.models.get_worst_toy", func() any {
		worstCalls.Add(1)
		c, d := getHookContext()
		if d == nil {
			return int64(0)
		}
		toy, err := GetWorstToy(c, d)
		if err != nil {
			panic(err)
		}
		return toy
	})
	cleanup = func() {
		orm.RegisterDefault("delete_regress.Collector", "best_toy", nil)
		orm.RegisterOnDeleteSet("delete_regress.models.get_worst_toy", nil)
	}
	return bestCalls, worstCalls, cleanup
}
