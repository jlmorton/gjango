package migrations

import (
	"context"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
)

// DatabaseRouter controls whether migrations are permitted to modify a database,
// mirroring Django's DATABASE_ROUTERS allow_migrate hook.
// Return nil to abstain (deferring to subsequent routers), or &true / &false for a decision.
type DatabaseRouter interface {
	AllowMigrate(dbAlias, appLabel string, hints map[string]any) *bool
}

// DatabaseRouterFunc adapts a function into a DatabaseRouter.
type DatabaseRouterFunc func(dbAlias, appLabel string, hints map[string]any) *bool

// AllowMigrate implements DatabaseRouter.
func (f DatabaseRouterFunc) AllowMigrate(dbAlias, appLabel string, hints map[string]any) *bool {
	return f(dbAlias, appLabel, hints)
}

// AllowMigrate evaluates routers in order (returning true if no router objects).
func AllowMigrate(routers []DatabaseRouter, dbAlias, appLabel string, hints map[string]any) bool {
	if dbAlias == "" {
		dbAlias = conn.DefaultAlias
	}
	for _, r := range routers {
		if r == nil {
			continue
		}
		if res := r.AllowMigrate(dbAlias, appLabel, hints); res != nil {
			return *res
		}
	}
	return true
}

func allowMigrateModelOp(schemaEditor backend.SchemaEditor, appLabel string, ms *ModelState) bool {
	if !shouldMigrateModel(ms) {
		return false
	}
	me := asMigrationEditor(schemaEditor)
	if me == nil || len(me.routers) == 0 {
		return true
	}
	return me.AllowMigrateModel(appLabel, ms)
}

func allowMigrateHintsOp(schemaEditor backend.SchemaEditor, appLabel string, hints map[string]any) bool {
	me := asMigrationEditor(schemaEditor)
	if me == nil || len(me.routers) == 0 {
		return true
	}
	return me.AllowMigrate(appLabel, hints)
}

// AllowMigrate reports whether the configured routers permit migrations for appLabel with hints.
func (m *MigrationSchemaEditor) AllowMigrate(appLabel string, hints map[string]any) bool {
	dbAlias := conn.DefaultAlias
	if m.db != nil && m.db.Alias() != "" {
		dbAlias = m.db.Alias()
	}
	return AllowMigrate(m.routers, dbAlias, appLabel, hints)
}

// AllowMigrateModel reports whether routers permit migrating ms in appLabel.
func (m *MigrationSchemaEditor) AllowMigrateModel(appLabel string, ms *ModelState) bool {
	if ms == nil {
		return m.AllowMigrate(appLabel, nil)
	}
	if ms.Options.Swapped != "" {
		return false
	}
	return m.AllowMigrate(appLabel, map[string]any{
		"model_name": strings.ToLower(ms.Name),
		"model":      ms,
	})
}

// SetRouters configures database routers consulted by migration DDL/data operations.
func (m *MigrationSchemaEditor) SetRouters(routers ...DatabaseRouter) {
	if m != nil {
		m.routers = append([]DatabaseRouter(nil), routers...)
	}
}

// Routers returns a copy of configured DatabaseRouters.
func (m *MigrationSchemaEditor) Routers() []DatabaseRouter {
	if m == nil {
		return nil
	}
	return append([]DatabaseRouter(nil), m.routers...)
}

// AddDeferredSQL queues a deferred SQL callback or SQL statement executed before migration recording.
func (m *MigrationSchemaEditor) AddDeferredSQL(fn func(context.Context) error) {
	if m != nil && fn != nil {
		m.deferredSQL = append(m.deferredSQL, fn)
	}
}

// FlushDeferredSQL executes all queued deferred SQL hooks on MigrationSchemaEditor.
func (m *MigrationSchemaEditor) FlushDeferredSQL(ctx context.Context) error {
	if m == nil {
		return nil
	}
	for _, fn := range m.deferredSQL {
		if err := fn(ctx); err != nil {
			return err
		}
	}
	m.deferredSQL = nil
	return nil
}

func (m *MigrationSchemaEditor) withContext(ctx context.Context) *MigrationSchemaEditor {
	if m == nil {
		return nil
	}
	cp := *m
	cp.ctx = ctx
	return &cp
}
