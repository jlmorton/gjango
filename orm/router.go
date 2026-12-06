package orm

import (
	"fmt"
	"sync"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
)

// HintInstance is the hint key used when passing a model instance to database routers.
const HintInstance = "instance"

// BoolPtr returns a pointer to b for tri-state router decisions (AllowRelation / AllowMigrate).
func BoolPtr(b bool) *bool { return &b }

// ReadRouter selects a database alias for read operations on model.
// Returning ("", nil) defers to subsequent routers in the chain.
type ReadRouter interface {
	DBForRead(model *ModelMeta, hints map[string]any) (string, error)
}

// WriteRouter selects a database alias for write operations on model.
// Returning ("", nil) defers to subsequent routers in the chain.
type WriteRouter interface {
	DBForWrite(model *ModelMeta, hints map[string]any) (string, error)
}

// RelationRouter determines whether a relation between obj1 and obj2 is allowed.
// Returning (nil, nil) defers to subsequent routers in the chain.
type RelationRouter interface {
	AllowRelation(obj1, obj2 Model, hints map[string]any) (*bool, error)
}

// MigrateRouter determines whether migrations for appLabel / meta may run on dbAlias.
// Returning (nil, nil) defers to subsequent routers in the chain.
type MigrateRouter interface {
	AllowMigrate(dbAlias, appLabel string, meta *ModelMeta, hints map[string]any) (*bool, error)
}

// BaseRouter is an optional embeddable no-op router implementing all four router interfaces.
type BaseRouter struct{}

func (BaseRouter) DBForRead(*ModelMeta, map[string]any) (string, error)              { return "", nil }
func (BaseRouter) DBForWrite(*ModelMeta, map[string]any) (string, error)             { return "", nil }
func (BaseRouter) AllowRelation(Model, Model, map[string]any) (*bool, error)         { return nil, nil }
func (BaseRouter) AllowMigrate(string, string, *ModelMeta, map[string]any) (*bool, error) {
	return nil, nil
}

// ConnectionRouter evaluates an ordered chain of database routers (matching Django's ConnectionRouter).
type ConnectionRouter struct {
	mu      sync.RWMutex
	routers []any
}

// NewConnectionRouter creates a ConnectionRouter over the provided router values.
func NewConnectionRouter(routers ...any) *ConnectionRouter {
	return &ConnectionRouter{
		routers: append([]any(nil), routers...),
	}
}

// Routers returns a shallow copy of the configured router list.
func (cr *ConnectionRouter) Routers() []any {
	if cr == nil {
		return nil
	}
	cr.mu.RLock()
	defer cr.mu.RUnlock()
	return append([]any(nil), cr.routers...)
}

// HasRouters reports whether any routers are registered.
func (cr *ConnectionRouter) HasRouters() bool {
	if cr == nil {
		return false
	}
	cr.mu.RLock()
	defer cr.mu.RUnlock()
	return len(cr.routers) > 0
}

// SetRouters replaces the configured routers.
func (cr *ConnectionRouter) SetRouters(routers ...any) {
	if cr == nil {
		return
	}
	cr.mu.Lock()
	defer cr.mu.Unlock()
	cr.routers = append([]any(nil), routers...)
}

// DBForRead returns the database alias chosen for reading model, falling back to
// hints["instance"].State().DB if set, or "default".
func (cr *ConnectionRouter) DBForRead(model *ModelMeta, hints map[string]any) (string, error) {
	return cr.routeDB(false, model, hints)
}

// DBForWrite returns the database alias chosen for writing model, falling back to
// hints["instance"].State().DB if set, or "default".
func (cr *ConnectionRouter) DBForWrite(model *ModelMeta, hints map[string]any) (string, error) {
	return cr.routeDB(true, model, hints)
}

func (cr *ConnectionRouter) routeDB(isWrite bool, model *ModelMeta, hints map[string]any) (string, error) {
	routers := cr.Routers()
	for _, r := range routers {
		if r == nil {
			continue
		}
		var chosen string
		var err error
		if isWrite {
			if wr, ok := r.(WriteRouter); ok {
				chosen, err = wr.DBForWrite(model, hints)
			}
		} else {
			if rr, ok := r.(ReadRouter); ok {
				chosen, err = rr.DBForRead(model, hints)
			}
		}
		if err != nil {
			return "", err
		}
		if chosen != "" {
			return chosen, nil
		}
	}
	if hints != nil {
		if inst, ok := hints[HintInstance].(Model); ok && inst != nil && !isNilModel(inst) {
			if dbAlias := inst.State().DB; dbAlias != "" {
				return dbAlias, nil
			}
		}
	}
	return conn.DefaultAlias, nil
}

// AllowRelation consults configured RelationRouters and defaults to comparing State().DB aliases.
func (cr *ConnectionRouter) AllowRelation(obj1, obj2 Model, hints map[string]any) (bool, error) {
	for _, r := range cr.Routers() {
		if r == nil {
			continue
		}
		if rr, ok := r.(RelationRouter); ok {
			allowed, err := rr.AllowRelation(obj1, obj2, hints)
			if err != nil {
				return false, err
			}
			if allowed != nil {
				return *allowed, nil
			}
		}
	}
	return ResolveModelDBAlias(obj1) == ResolveModelDBAlias(obj2), nil
}

// AllowMigrate consults configured MigrateRouters and defaults to true.
func (cr *ConnectionRouter) AllowMigrate(dbAlias, appLabel string, meta *ModelMeta, hints map[string]any) (bool, error) {
	for _, r := range cr.Routers() {
		if r == nil {
			continue
		}
		if mr, ok := r.(MigrateRouter); ok {
			allowed, err := mr.AllowMigrate(dbAlias, appLabel, meta, hints)
			if err != nil {
				return false, err
			}
			if allowed != nil {
				return *allowed, nil
			}
		}
	}
	return true, nil
}

// AllowMigrateModel checks AllowMigrate for meta (passing hints={"model": meta}).
func (cr *ConnectionRouter) AllowMigrateModel(dbAlias string, meta *ModelMeta) (bool, error) {
	if meta == nil {
		return true, nil
	}
	return cr.AllowMigrate(dbAlias, meta.AppLabel, meta, map[string]any{"model": meta})
}

var defaultRouter = NewConnectionRouter()

// DefaultRouter returns the global ConnectionRouter used by managers, querysets, and models.
func DefaultRouter() *ConnectionRouter {
	return defaultRouter
}

// SetDatabaseRouters configures the global DefaultRouter with routers.
func SetDatabaseRouters(routers ...any) {
	defaultRouter.SetRouters(routers...)
}

// OverrideDatabaseRouters temporarily replaces the global DefaultRouter's routers
// and returns a restore function (intended for defer/Cleanup in tests).
func OverrideDatabaseRouters(routers ...any) func() {
	prev := defaultRouter.Routers()
	defaultRouter.SetRouters(routers...)
	return func() {
		defaultRouter.SetRouters(prev...)
	}
}

// ResolveModelDBAlias returns m.State().DB if non-empty, or conn.DefaultAlias ("default").
func ResolveModelDBAlias(m Model) string {
	if m == nil || isNilModel(m) {
		return conn.DefaultAlias
	}
	if alias := m.State().DB; alias != "" {
		return alias
	}
	return conn.DefaultAlias
}

func dbAliasOrDefault(db *conn.DB) string {
	if db == nil || db.Alias() == "" {
		return conn.DefaultAlias
	}
	return db.Alias()
}

func resolveConnForAlias(baseDB *conn.DB, conns *conn.Connections, alias string) (*conn.DB, error) {
	if conns == nil && baseDB != nil {
		conns = baseDB.Connections()
	}
	if alias == "" {
		alias = conn.DefaultAlias
	}
	if conns != nil && conns.Has(alias) {
		return conns.Get(alias)
	}
	if baseDB != nil {
		baseAlias := dbAliasOrDefault(baseDB)
		if baseAlias == alias || (alias == conn.DefaultAlias && baseDB.Alias() == "") {
			return baseDB, nil
		}
	}
	if conns != nil {
		return conns.Get(alias)
	}
	if baseDB == nil {
		return nil, dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	return nil, dberr.NewInterfaceError(fmt.Sprintf("The connection %q doesn't exist.", alias), nil)
}

func resolveRoutedDB(baseDB *conn.DB, conns *conn.Connections, explicitAlias string, meta *ModelMeta, isWrite bool, hintInst Model) (*conn.DB, error) {
	if conns == nil && baseDB != nil {
		conns = baseDB.Connections()
	}
	if explicitAlias != "" {
		return resolveConnForAlias(baseDB, conns, explicitAlias)
	}
	var hints map[string]any
	if hintInst != nil && !isNilModel(hintInst) {
		hints = map[string]any{HintInstance: hintInst}
	}
	if defaultRouter.HasRouters() {
		var alias string
		var err error
		if isWrite {
			alias, err = defaultRouter.DBForWrite(meta, hints)
		} else {
			alias, err = defaultRouter.DBForRead(meta, hints)
		}
		if err != nil {
			return nil, err
		}
		return resolveConnForAlias(baseDB, conns, alias)
	}
	if hintInst != nil && !isNilModel(hintInst) {
		if instAlias := hintInst.State().DB; instAlias != "" {
			return resolveConnForAlias(baseDB, conns, instAlias)
		}
	}
	if baseDB != nil {
		return baseDB, nil
	}
	if conns != nil && conns.Has(conn.DefaultAlias) {
		return conns.Get(conn.DefaultAlias)
	}
	return nil, dberr.NewInterfaceError("database connection must not be nil", nil)
}

// CheckRelationAllowed verifies router.AllowRelation for owner and target.
// If either model has an empty State().DB, router.DBForWrite is consulted first (matching Django's
// ForwardManyToOneDescriptor.__set__), and restored if AllowRelation rejects the relation.
func CheckRelationAllowed(owner, target Model) error {
	if target == nil || isNilModel(target) || owner == nil || isNilModel(owner) {
		return nil
	}
	ownerState := owner.State()
	targetState := target.State()
	prevOwnerDB := ownerState.DB
	prevTargetDB := targetState.DB

	if ownerState.DB == "" {
		if alias, err := defaultRouter.DBForWrite(owner.ModelMeta(), map[string]any{HintInstance: target}); err != nil {
			return err
		} else if alias != "" {
			ownerState.DB = alias
		}
	}
	if targetState.DB == "" {
		if alias, err := defaultRouter.DBForWrite(target.ModelMeta(), map[string]any{HintInstance: owner}); err != nil {
			ownerState.DB = prevOwnerDB
			return err
		} else if alias != "" {
			targetState.DB = alias
		}
	}

	allowed, err := defaultRouter.AllowRelation(target, owner, nil)
	if err != nil {
		ownerState.DB = prevOwnerDB
		targetState.DB = prevTargetDB
		return err
	}
	if !allowed {
		ownerState.DB = prevOwnerDB
		targetState.DB = prevTargetDB
		return dberr.NewFieldError(fmt.Sprintf("Cannot assign %q: the current database router prevents this relation.", fmt.Sprint(target)), nil)
	}
	return nil
}
