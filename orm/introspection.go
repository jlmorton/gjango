package orm

import (
	"context"
	"sort"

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
