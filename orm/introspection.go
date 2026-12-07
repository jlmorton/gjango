package orm

import (
	"context"
	"sort"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
)

// MigratableModels returns all concrete, non-proxy, non-swapped models registered in reg.
func MigratableModels(reg *Registry) []*ModelMeta {
	if reg == nil {
		return nil
	}
	var out []*ModelMeta
	for _, m := range reg.AllModels() {
		if m == nil || m.Abstract || m.Proxy || m.Swapped != "" {
			continue
		}
		out = append(out, m)
	}
	return out
}

// DjangoTableNames returns table names associated with managed models in reg,
// matching Django's BaseDatabaseIntrospection.django_table_names.
func DjangoTableNames(ctx context.Context, db *conn.DB, reg *Registry, onlyExisting, includeViews bool) ([]string, error) {
	seen := make(map[string]bool)
	for _, m := range MigratableModels(reg) {
		if !m.Managed {
			continue
		}
		seen[m.DBTable] = true
		for _, m2m := range m.LocalManyToMany {
			if m2m != nil && m2m.Through != nil && m2m.Through.Managed {
				seen[m2m.Through.DBTable] = true
			}
		}
	}
	tables := make([]string, 0, len(seen))
	for t := range seen {
		tables = append(tables, t)
	}
	if onlyExisting && db != nil && db.Introspection() != nil {
		intro := db.Introspection()
		existingList, err := intro.TableNames(ctx, includeViews)
		if err != nil {
			return nil, err
		}
		existingSet := make(map[string]bool, len(existingList))
		for _, t := range existingList {
			existingSet[t] = true
		}
		filtered := make([]string, 0, len(tables))
		for _, t := range tables {
			if existingSet[backend.IdentifierConverter(intro, t)] {
				filtered = append(filtered, t)
			}
		}
		tables = filtered
	}
	sort.Strings(tables)
	return tables, nil
}

// InstalledModels returns all managed/migratable models in reg whose DBTable
// is present in tables, matching BaseDatabaseIntrospection.installed_models.
func InstalledModels(db *conn.DB, reg *Registry, tables []string) []*ModelMeta {
	var intro backend.Introspection
	if db != nil {
		intro = db.Introspection()
	}
	tableSet := make(map[string]bool, len(tables))
	for _, t := range tables {
		tableSet[backend.IdentifierConverter(intro, t)] = true
	}
	var out []*ModelMeta
	for _, m := range MigratableModels(reg) {
		if tableSet[backend.IdentifierConverter(intro, m.DBTable)] {
			out = append(out, m)
		}
	}
	return out
}

// RegistrySequenceList returns sequence descriptors for all managed models in reg,
// matching BaseDatabaseIntrospection.sequence_list.
func RegistrySequenceList(ctx context.Context, db *conn.DB, reg *Registry) ([]backend.SequenceInfo, error) {
	if db == nil || db.Introspection() == nil {
		return nil, nil
	}
	intro := db.Introspection()
	var seqs []backend.SequenceInfo
	for _, m := range MigratableModels(reg) {
		if !m.Managed {
			continue
		}
		modelSeqs, err := backend.GetSequences(ctx, intro, m.DBTable)
		if err != nil {
			return nil, err
		}
		seqs = append(seqs, modelSeqs...)
		for _, m2m := range m.LocalManyToMany {
			if m2m != nil && m2m.Through != nil && m2m.Through.AutoCreated {
				m2mSeqs, err := backend.GetSequences(ctx, intro, m2m.Through.DBTable)
				if err != nil {
					return nil, err
				}
				if len(m2mSeqs) > 0 {
					seqs = append(seqs, m2mSeqs...)
				} else {
					seqs = append(seqs, backend.SequenceInfo{Table: m2m.Through.DBTable})
				}
			}
		}
	}
	return seqs, nil
}

// PrepareJoinOnClause builds LHS and RHS Col expressions for joining two tables,
// matching Django's BaseDatabaseOperations.prepare_join_on_clause.
func PrepareJoinOnClause(lhsTable string, lhsField Field, rhsTable string, rhsField Field) (*Col, *Col) {
	return NewCol(lhsTable, lhsField, lhsField), NewCol(rhsTable, rhsField, rhsField)
}

// PrepareJoinOnClauseWithBackend builds join ON expressions, applying a PostgreSQL CAST
// on RHS when lhsField and rhsField have differing DB types.
func PrepareJoinOnClauseWithBackend(b backend.Backend, lhsTable string, lhsField Field, rhsTable string, rhsField Field) (Expression, Expression) {
	lhs, rhs := PrepareJoinOnClause(lhsTable, lhsField, rhsTable, rhsField)
	if b != nil && b.Vendor() == "postgresql" && lhsField != nil && rhsField != nil {
		if lhsField.DBType(b) != rhsField.DBType(b) {
			return lhs, Cast(rhs, lhsField)
		}
	}
	return lhs, rhs
}

// SerializeDBToString serializes all rows of migratable, managed models in reg
// (optionally filtered by migratedApps) into a JSON string using base managers,
// matching Django's BaseDatabaseCreation.serialize_db_to_string.
func SerializeDBToString(ctx context.Context, db *conn.DB, reg *Registry, migratedApps map[string]bool) (string, error) {
	if db == nil || reg == nil {
		return "[]", nil
	}
	var objs []Model
	for _, m := range MigratableModels(reg) {
		if !m.Managed || m.AutoCreated {
			continue
		}
		if len(migratedApps) > 0 && !migratedApps[m.AppLabel] {
			continue
		}
		qs := NewQuerySet[Model](db, m)
		if m.PK != nil {
			qs = qs.OrderBy(m.PK.Name())
		}
		fetched, err := qs.Fetch(ctx)
		if err != nil {
			return "", err
		}
		objs = append(objs, fetched...)
	}
	return Serialize("json", objs, WithSerializerRegistry(reg), WithSerializerDB(ctx, db))
}

// DeserializeDBFromString reloads JSON data produced by SerializeDBToString into db
// inside an atomic transaction with constraint checking disabled and deferred forward
// references enabled, matching Django's BaseDatabaseCreation.deserialize_db_from_string.
func DeserializeDBFromString(ctx context.Context, db *conn.DB, reg *Registry, data string) error {
	if db == nil || reg == nil {
		return nil
	}
	return conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		return db.ConstraintChecksDisabled(txCtx, func(cCtx context.Context) error {
			loadedModels := make(map[*ModelMeta]bool)
			var objsWithDeferred []*DeserializedObject
			err := DeserializeStreamFromReader(
				strings.NewReader(data),
				"json",
				func(obj *DeserializedObject) error {
					if obj == nil || obj.Object == nil || obj.Object.ModelMeta() == nil {
						return nil
					}
					loadedModels[obj.Object.ModelMeta()] = true
					if err := obj.Save(cCtx, db); err != nil {
						return err
					}
					if len(obj.DeferredFields) > 0 {
						objsWithDeferred = append(objsWithDeferred, obj)
					}
					return nil
				},
				WithSerializerRegistry(reg),
				WithSerializerDB(cCtx, db),
				WithHandleForwardReferences(true),
			)
			if err != nil {
				return err
			}
			for _, obj := range objsWithDeferred {
				if err := obj.SaveDeferredFields(cCtx, db, true); err != nil {
					return err
				}
			}
			if err := checkFixtureConstraints(cCtx, db, loadedModels); err != nil {
				return err
			}
			return resetFixtureSequences(cCtx, db, loadedModels, 0, nil)
		})
	})
}
