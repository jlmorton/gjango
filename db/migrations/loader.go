package migrations

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jlmorton/gjango/db/conn"
)

const MigrationsModuleName = "migrations"

// AmbiguityError is returned when a migration prefix matches more than one migration.
type AmbiguityError struct {
	Message string
}

func (e *AmbiguityError) Error() string { return e.Message }

// BadMigrationError is returned when a migration definition/module is malformed.
type BadMigrationError struct {
	Message string
}

func (e *BadMigrationError) Error() string { return e.Message }

// ImportError represents a module/migration loading error (including missing modules and stale bytecode).
type ImportError struct {
	Module  string
	Message string
}

func (e *ImportError) Error() string { return e.Message }

// KeyNotFoundError indicates no migration matched an app/prefix lookup.
type KeyNotFoundError struct {
	Message string
}

func (e *KeyNotFoundError) Error() string { return e.Message }

// MigrationModuleSpec configures where and how an app's migrations live for MigrationLoader.
type MigrationModuleSpec struct {
	Module             string       // e.g. "migrations.test_migrations"
	Dir                string       // optional filesystem directory containing migration files
	Disabled           bool         // corresponds to MIGRATION_MODULES[app] = None
	NamespaceAmbiguous bool         // true if namespace package without __init__.py spans multiple search paths
	Migrations         []*Migration // in-memory or compiled migrations for this module
	ImportErr          string       // simulated ImportError when non-empty
}

// LoaderOption configures NewMigrationLoader.
type LoaderOption func(*loaderConfig)

type loaderConfig struct {
	build              bool
	ignoreNoMigrations bool
	replaceMigrations  bool
	installedApps      []string
	migrationModules   map[string]MigrationModuleSpec
	moduleRegistry     map[string][]*Migration
	dbAlias            string
}

// WithLoaderBuild controls whether NewMigrationLoader immediately calls BuildGraph (default true).
func WithLoaderBuild(build bool) LoaderOption {
	return func(c *loaderConfig) { c.build = build }
}

// WithIgnoreNoMigrations suppresses missing explicit migration module errors (default false).
func WithIgnoreNoMigrations(ignore bool) LoaderOption {
	return func(c *loaderConfig) { c.ignoreNoMigrations = ignore }
}

// WithLoaderReplaceMigrations controls whether squashed replacements are substituted (default true).
func WithLoaderReplaceMigrations(replace bool) LoaderOption {
	return func(c *loaderConfig) { c.replaceMigrations = replace }
}

// WithLoaderInstalledApps sets the installed app labels for MigrationLoader.
func WithLoaderInstalledApps(apps ...string) LoaderOption {
	return func(c *loaderConfig) {
		c.installedApps = append([]string(nil), apps...)
	}
}

// WithMigrationModules configures per-app MigrationModuleSpec overrides.
func WithMigrationModules(modules map[string]MigrationModuleSpec) LoaderOption {
	return func(c *loaderConfig) {
		for k, v := range modules {
			c.migrationModules[k] = v
		}
	}
}

// WithLoaderModuleMigrations registers pre-built migrations under a module path.
func WithLoaderModuleMigrations(modulePath string, migs ...*Migration) LoaderOption {
	return func(c *loaderConfig) {
		cp := make([]*Migration, len(migs))
		copy(cp, migs)
		c.moduleRegistry[modulePath] = cp
	}
}

// WithLoaderDBAlias overrides the database alias used in error messages (default "default").
func WithLoaderDBAlias(alias string) LoaderOption {
	return func(c *loaderConfig) { c.dbAlias = alias }
}

// MigrationLoader loads migrations from disk/modules and applied state from the database,
// builds the MigrationGraph (resolving __first__, __latest__, run_before, and squashed replacements),
// and checks history consistency.
type MigrationLoader struct {
	DB                 *conn.DB
	DBAlias            string
	IgnoreNoMigrations bool
	ReplaceMigrations  bool
	InstalledApps      []string
	MigrationModules   map[string]MigrationModuleSpec
	ModuleRegistry     map[string][]*Migration

	DiskMigrations    map[MigrationKey]*Migration
	AppliedMigrations map[MigrationKey]MigrationRecord
	UnmigratedApps    map[string]struct{}
	MigratedApps      map[string]struct{}
	Replacements      map[MigrationKey]*Migration
	Graph             *MigrationGraph
}

// NewMigrationLoader creates a MigrationLoader and optionally builds its graph.
func NewMigrationLoader(ctx context.Context, db *conn.DB, opts ...LoaderOption) (*MigrationLoader, error) {
	cfg := loaderConfig{
		build:             true,
		replaceMigrations: true,
		migrationModules:  make(map[string]MigrationModuleSpec),
		moduleRegistry:    make(map[string][]*Migration),
		dbAlias:           "default",
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	l := &MigrationLoader{
		DB:                 db,
		DBAlias:            cfg.dbAlias,
		IgnoreNoMigrations: cfg.ignoreNoMigrations,
		ReplaceMigrations:  cfg.replaceMigrations,
		InstalledApps:      append([]string(nil), cfg.installedApps...),
		MigrationModules:   cfg.migrationModules,
		ModuleRegistry:     cfg.moduleRegistry,
		DiskMigrations:     make(map[MigrationKey]*Migration),
		AppliedMigrations:  make(map[MigrationKey]MigrationRecord),
		UnmigratedApps:     make(map[string]struct{}),
		MigratedApps:       make(map[string]struct{}),
		Replacements:       make(map[MigrationKey]*Migration),
		Graph:              NewMigrationGraph(),
	}
	if cfg.build {
		if err := l.BuildGraph(ctx); err != nil {
			return l, err
		}
	}
	return l, nil
}

// MigrationsModule returns (modulePath, explicit, disabled) for appLabel.
func (l *MigrationLoader) MigrationsModule(appLabel string) (string, bool, bool) {
	if spec, ok := l.MigrationModules[appLabel]; ok {
		if spec.Disabled {
			return "", true, true
		}
		if spec.Module != "" {
			return spec.Module, true, false
		}
		return appLabel + "." + MigrationsModuleName, true, false
	}
	return appLabel + "." + MigrationsModuleName, false, false
}

// LoadDisk loads migrations from configured modules and directories across InstalledApps.
func (l *MigrationLoader) LoadDisk() error {
	l.DiskMigrations = make(map[MigrationKey]*Migration)
	l.UnmigratedApps = make(map[string]struct{})
	l.MigratedApps = make(map[string]struct{})

	for _, appLabel := range l.InstalledApps {
		spec, hasSpec := l.MigrationModules[appLabel]
		modName, explicit, disabled := l.MigrationsModule(appLabel)
		if disabled {
			l.UnmigratedApps[appLabel] = struct{}{}
			continue
		}

		// Explicit or implicit import error simulation.
		if hasSpec && spec.ImportErr != "" {
			if (explicit && l.IgnoreNoMigrations) || (!explicit && strings.Contains(spec.ImportErr, MigrationsModuleName)) {
				l.UnmigratedApps[appLabel] = struct{}{}
				continue
			}
			return &ImportError{Module: modName, Message: spec.ImportErr}
		}

		var dirNames map[string]struct{}
		if hasSpec && spec.Dir != "" {
			info, err := os.Stat(spec.Dir)
			if err != nil {
				if os.IsNotExist(err) {
					if (explicit && l.IgnoreNoMigrations) || !explicit {
						l.UnmigratedApps[appLabel] = struct{}{}
						continue
					}
					return &ImportError{Module: modName, Message: fmt.Sprintf("No module named %q", modName)}
				}
				return err
			}
			// Not a package (e.g. migrations.py file rather than package directory).
			if !info.IsDir() {
				l.UnmigratedApps[appLabel] = struct{}{}
				continue
			}
			// Empty directory without __init__.py is treated as a namespace package (unmigrated).
			initPath := filepath.Join(spec.Dir, "__init__.py")
			if _, initErr := os.Stat(initPath); os.IsNotExist(initErr) {
				l.UnmigratedApps[appLabel] = struct{}{}
				continue
			}

			entries, err := os.ReadDir(spec.Dir)
			if err != nil {
				return err
			}
			dirNames = make(map[string]struct{})
			for _, ent := range entries {
				name := ent.Name()
				if ent.IsDir() || name == "" {
					continue
				}
				if name[0] == '_' || name[0] == '~' || name[0] == '.' {
					continue
				}
				if strings.HasSuffix(name, ".pyc") {
					base := strings.TrimSuffix(name, ".pyc")
					if strings.HasSuffix(base, ".pyc-tpl") || base == "__init__" {
						continue
					}
					data, readErr := os.ReadFile(filepath.Join(spec.Dir, name))
					if readErr == nil && isStalePycMagic(data) {
						return &ImportError{
							Module:  modName + "." + base,
							Message: fmt.Sprintf("Couldn't import '%s.%s' as it appears to be a stale .pyc file.", modName, base),
						}
					}
					dirNames[base] = struct{}{}
					continue
				}
				if strings.HasSuffix(name, ".py") {
					base := strings.TrimSuffix(name, ".py")
					if base != "__init__" {
						dirNames[base] = struct{}{}
					}
					continue
				}
				if strings.HasSuffix(name, ".go") {
					base := strings.TrimSuffix(name, ".go")
					dirNames[base] = struct{}{}
				}
			}
		} else if !hasSpec {
			if _, ok := l.ModuleRegistry[modName]; !ok {
				l.UnmigratedApps[appLabel] = struct{}{}
				continue
			}
		}

		l.MigratedApps[appLabel] = struct{}{}

		var candidateMigs []*Migration
		if hasSpec && len(spec.Migrations) > 0 {
			candidateMigs = spec.Migrations
		} else if regMigs, ok := l.ModuleRegistry[modName]; ok {
			candidateMigs = regMigs
		}

		byName := make(map[string]*Migration, len(candidateMigs))
		for _, m := range candidateMigs {
			if m != nil {
				byName[m.Name] = m
			}
		}

		if dirNames != nil {
			names := make([]string, 0, len(dirNames))
			for n := range dirNames {
				names = append(names, n)
			}
			sort.Strings(names)
			for _, migName := range names {
				m, exists := byName[migName]
				if !exists {
					m = NewMigration(appLabel, migName)
				}
				l.DiskMigrations[MigrationKey{App: appLabel, Name: migName}] = cloneMigrationForLoader(appLabel, migName, m)
			}
		} else {
			for _, m := range candidateMigs {
				if m == nil {
					continue
				}
				cp := cloneMigrationForLoader(appLabel, m.Name, m)
				l.DiskMigrations[MigrationKey{App: appLabel, Name: m.Name}] = cp
			}
		}
	}
	return nil
}

// isStalePycMagic mirrors Python's bad magic number check for stale .pyc test fixtures.
func isStalePycMagic(data []byte) bool {
	if len(data) < 4 {
		return true
	}
	// All-zero magic (0x00000000) or known outdated CPython fixture headers (< 3400).
	magic := uint32(data[0]) | uint32(data[1])<<8
	return magic == 0 || magic < 3400
}

func cloneMigrationForLoader(appLabel, name string, m *Migration) *Migration {
	cp := &Migration{
		AppLabel:     appLabel,
		Name:         name,
		Dependencies: append([]MigrationKey(nil), m.Dependencies...),
		RunBefore:    append([]MigrationKey(nil), m.RunBefore...),
		Replaces:     append([]MigrationKey(nil), m.Replaces...),
		Operations:   append([]Operation(nil), m.Operations...),
		Initial:      m.Initial,
		Atomic:       m.Atomic,
	}
	return cp
}

// GetMigration returns the migration node for (appLabel, name) or NodeNotFoundError.
func (l *MigrationLoader) GetMigration(appLabel, name string) (*Migration, error) {
	k := MigrationKey{App: appLabel, Name: name}
	n, ok := l.Graph.NodeMap[k]
	if !ok {
		return nil, &NodeNotFoundError{
			Message: fmt.Sprintf("Node %s not a valid node", k.TupleString()),
			Node:    k,
		}
	}
	return l.Graph.Nodes[k], func() error { _ = n; return nil }()
}

// GetMigrationByPrefix returns the disk migration matching (appLabel, prefix).
func (l *MigrationLoader) GetMigrationByPrefix(appLabel, prefix string) (*Migration, error) {
	var matches []MigrationKey
	for k := range l.DiskMigrations {
		if k.App == appLabel && strings.HasPrefix(k.Name, prefix) {
			matches = append(matches, k)
		}
	}
	sortMigrationKeys(matches)
	if len(matches) > 1 {
		return nil, &AmbiguityError{
			Message: fmt.Sprintf("There is more than one migration for '%s' with the prefix '%s'", appLabel, prefix),
		}
	}
	if len(matches) == 0 {
		return nil, &KeyNotFoundError{
			Message: fmt.Sprintf("There is no migration for '%s' with the prefix '%s'", appLabel, prefix),
		}
	}
	return l.DiskMigrations[matches[0]], nil
}

// CheckKey resolves symbolic __first__ / __latest__ dependencies against graph/apps.
func (l *MigrationLoader) CheckKey(key MigrationKey, currentApp string) (*MigrationKey, error) {
	if (key.Name != "__first__" && key.Name != "__latest__") || l.Graph.Contains(key) {
		k := key
		return &k, nil
	}
	if key.App == currentApp {
		return nil, nil
	}
	if _, unmig := l.UnmigratedApps[key.App]; unmig {
		return nil, nil
	}
	if _, mig := l.MigratedApps[key.App]; mig {
		var nodes []MigrationKey
		if key.Name == "__first__" {
			nodes = l.Graph.RootNodes(key.App)
		} else {
			nodes = l.Graph.LeafNodes(key.App)
		}
		if len(nodes) > 0 {
			k := nodes[0]
			return &k, nil
		}
		if l.IgnoreNoMigrations {
			return nil, nil
		}
		return nil, fmt.Errorf("Dependency on app with no migrations: %s", key.App)
	}
	return nil, fmt.Errorf("Dependency on unknown app: %s", key.App)
}

func (l *MigrationLoader) addInternalDependencies(key MigrationKey, m *Migration) error {
	for _, parent := range m.Dependencies {
		if parent.App == key.App && parent.Name != "__first__" {
			if err := l.Graph.AddDependency(&key, key, parent, true); err != nil {
				return err
			}
		}
	}
	return nil
}

func (l *MigrationLoader) addExternalDependencies(key MigrationKey, m *Migration) error {
	for _, rawParent := range m.Dependencies {
		if rawParent.App == key.App {
			continue
		}
		parent, err := l.CheckKey(rawParent, key.App)
		if err != nil {
			return err
		}
		if parent != nil {
			if err := l.Graph.AddDependency(&key, key, *parent, true); err != nil {
				return err
			}
		}
	}
	for _, rawChild := range m.RunBefore {
		child, err := l.CheckKey(rawChild, key.App)
		if err != nil {
			return err
		}
		if child != nil {
			if err := l.Graph.AddDependency(&key, *child, key, true); err != nil {
				return err
			}
		}
	}
	return nil
}

// BuildGraph loads disk + database migrations and builds the dependency graph.
func (l *MigrationLoader) BuildGraph(ctx context.Context) error {
	if err := l.LoadDisk(); err != nil {
		return err
	}
	if l.DB == nil {
		l.AppliedMigrations = make(map[MigrationKey]MigrationRecord)
	} else {
		recorder := NewMigrationRecorder(l.DB)
		applied, err := recorder.AppliedMigrations(ctx)
		if err != nil {
			return err
		}
		l.AppliedMigrations = applied
	}

	l.Graph = NewMigrationGraph()
	l.Replacements = make(map[MigrationKey]*Migration)

	diskKeys := make([]MigrationKey, 0, len(l.DiskMigrations))
	for k := range l.DiskMigrations {
		diskKeys = append(diskKeys, k)
	}
	sortMigrationKeys(diskKeys)

	for _, k := range diskKeys {
		m := l.DiskMigrations[k]
		if err := l.Graph.AddNode(k, m); err != nil {
			return err
		}
		if len(m.Replaces) > 0 {
			l.Replacements[k] = m
		}
	}

	for _, k := range diskKeys {
		if err := l.addInternalDependencies(k, l.DiskMigrations[k]); err != nil {
			return err
		}
	}
	for _, k := range diskKeys {
		if err := l.addExternalDependencies(k, l.DiskMigrations[k]); err != nil {
			return err
		}
	}

	if l.ReplaceMigrations {
		repKeys := make([]MigrationKey, 0, len(l.Replacements))
		for k := range l.Replacements {
			repKeys = append(repKeys, k)
		}
		sortMigrationKeys(repKeys)
		for _, repKey := range repKeys {
			m := l.Replacements[repKey]
			appliedCount := 0
			for _, target := range m.Replaces {
				if _, ok := l.AppliedMigrations[target]; ok {
					appliedCount++
				}
			}
			allApplied := appliedCount == len(m.Replaces)
			noneApplied := appliedCount == 0
			if allApplied {
				l.AppliedMigrations[repKey] = MigrationRecord{App: repKey.App, Name: repKey.Name}
			} else {
				delete(l.AppliedMigrations, repKey)
			}
			if allApplied || noneApplied {
				if err := l.Graph.RemoveReplacedNodes(repKey, m.Replaces); err != nil {
					return err
				}
			} else {
				if err := l.Graph.RemoveReplacementNode(repKey, m.Replaces); err != nil {
					return err
				}
			}
		}
	}

	if err := l.Graph.ValidateConsistency(); err != nil {
		if nnf, ok := err.(*NodeNotFoundError); ok {
			reverseReplacements := make(map[MigrationKey][]MigrationKey)
			for repKey, m := range l.Replacements {
				for _, replaced := range m.Replaces {
					reverseReplacements[replaced] = append(reverseReplacements[replaced], repKey)
				}
			}
			if candidates := reverseReplacements[nnf.Node]; len(candidates) > 0 {
				sortMigrationKeys(candidates)
				isReplaced := false
				for _, c := range candidates {
					if l.Graph.Contains(c) {
						isReplaced = true
						break
					}
				}
				if !isReplaced {
					tries := make([]string, len(candidates))
					for i, c := range candidates {
						tries[i] = c.String()
					}
					originStr := "<nil>"
					if nnf.Origin != nil {
						originStr = nnf.Origin.String()
					}
					return &NodeNotFoundError{
						Message: fmt.Sprintf(
							"Migration %s depends on nonexistent node %s. Django tried to replace migration %s with any of [%s] but wasn't able to because some of the replaced migrations are already applied.",
							originStr, nnf.Node.TupleString(), nnf.Node.String(), strings.Join(tries, ", "),
						),
						Node:   nnf.Node,
						Origin: nnf.Origin,
					}
				}
			}
		}
		return err
	}

	return l.Graph.EnsureNotCyclic()
}

// CheckConsistentHistory verifies no applied migration has an unapplied parent dependency.
func (l *MigrationLoader) CheckConsistentHistory(ctx context.Context, db *conn.DB) error {
	recorder := NewMigrationRecorder(db)
	applied, err := recorder.AppliedMigrations(ctx)
	if err != nil {
		return err
	}
	alias := l.DBAlias
	if alias == "" {
		alias = "default"
	}
	appliedKeys := make([]MigrationKey, 0, len(applied))
	for k := range applied {
		appliedKeys = append(appliedKeys, k)
	}
	sortMigrationKeys(appliedKeys)

	for _, migKey := range appliedKeys {
		node, ok := l.Graph.NodeMap[migKey]
		if !ok {
			continue
		}
		parents := make([]MigrationKey, 0, len(node.Parents))
		for pk := range node.Parents {
			parents = append(parents, pk)
		}
		sortMigrationKeys(parents)
		for _, parent := range parents {
			if _, ok := applied[parent]; !ok {
				if rep, isRep := l.Replacements[parent]; isRep {
					allReplacedApplied := true
					for _, rm := range rep.Replaces {
						if _, ok := applied[rm]; !ok {
							allReplacedApplied = false
							break
						}
					}
					if allReplacedApplied {
						continue
					}
				}
				return &InconsistentMigrationHistoryError{
					Message: fmt.Sprintf(
						"Migration %s.%s is applied before its dependency %s.%s on database '%s'.",
						migKey.App, migKey.Name, parent.App, parent.Name, alias,
					),
				}
			}
		}
	}
	return nil
}

// DetectConflicts returns apps having more than one leaf migration mapped to sorted leaf names.
func (l *MigrationLoader) DetectConflicts() map[string][]string {
	seen := make(map[string][]string)
	for _, leaf := range l.Graph.LeafNodes("") {
		seen[leaf.App] = append(seen[leaf.App], leaf.Name)
	}
	conflicts := make(map[string][]string)
	for app, names := range seen {
		if len(names) > 1 {
			sort.Strings(names)
			conflicts[app] = names
		}
	}
	return conflicts
}

// ProjectState computes ProjectState up to nodes (or leaf nodes when nil).
func (l *MigrationLoader) ProjectState(nodes []MigrationKey, atEnd bool) (*ProjectState, error) {
	realApps := make([]string, 0, len(l.UnmigratedApps))
	for app := range l.UnmigratedApps {
		realApps = append(realApps, app)
	}
	sort.Strings(realApps)
	return l.Graph.MakeState(nodes, atEnd, realApps)
}

// CollectSQL returns formatted SQL statements (with migration headers) for plan.
func (l *MigrationLoader) CollectSQL(ctx context.Context, plan []PlanStep) ([]string, error) {
	if l.DB == nil {
		return nil, fmt.Errorf("MigrationLoader.CollectSQL requires a non-nil DB")
	}
	var statements []string
	var state *ProjectState
	for _, step := range plan {
		if step.Migration == nil {
			continue
		}
		if state == nil {
			var err error
			state, err = l.ProjectState([]MigrationKey{step.Migration.Key()}, false)
			if err != nil {
				return nil, err
			}
		}
		editor := NewCollectSQLSchemaEditor(ctx, l.DB, step.Migration.IsAtomic())
		var err error
		if !step.Backwards {
			state, err = applyWithCollectSQL(ctx, step.Migration, state, editor)
		} else {
			state, err = unapplyWithCollectSQL(ctx, step.Migration, state, editor)
		}
		if err != nil {
			return nil, err
		}
		statements = append(statements, editor.CollectedSQL...)
	}
	return statements, nil
}

func opReducesToSQL(op Operation) bool {
	if op == nil {
		return false
	}
	if r, ok := op.(interface{ ReducesToSQL() bool }); ok {
		return r.ReducesToSQL()
	}
	switch o := op.(type) {
	case *RunGo:
		return false
	case *SeparateDatabaseAndState:
		if len(o.DatabaseOperations) == 0 {
			return false
		}
		for _, dop := range o.DatabaseOperations {
			if opReducesToSQL(dop) {
				return true
			}
		}
		return false
	default:
		return true
	}
}

func applyWithCollectSQL(ctx context.Context, m *Migration, state *ProjectState, me *MigrationSchemaEditor) (*ProjectState, error) {
	for _, op := range m.Operations {
		me.CollectedSQL = append(me.CollectedSQL, "--", "-- "+op.Describe(), "--")
		if !opReducesToSQL(op) {
			me.CollectedSQL = append(me.CollectedSQL, "-- THIS OPERATION CANNOT BE WRITTEN AS SQL")
			if err := op.StateForwards(m.AppLabel, state); err != nil {
				return nil, err
			}
			continue
		}
		beforeLen := len(me.CollectedSQL)
		oldState := state.Clone()
		if err := op.StateForwards(m.AppLabel, state); err != nil {
			return nil, err
		}
		if err := op.DatabaseForwards(ctx, m.AppLabel, me, oldState, state); err != nil {
			return nil, err
		}
		if len(me.CollectedSQL) == beforeLen {
			me.CollectedSQL = append(me.CollectedSQL, "-- (no-op)")
		}
	}
	return state, nil
}

func unapplyWithCollectSQL(ctx context.Context, m *Migration, state *ProjectState, me *MigrationSchemaEditor) (*ProjectState, error) {
	type revStep struct {
		op   Operation
		from *ProjectState
		to   *ProjectState
	}
	steps := make([]revStep, 0, len(m.Operations))
	cur := state
	for _, op := range m.Operations {
		if !op.Reversible() {
			return nil, &IrreversibleError{Message: fmt.Sprintf("operation %s in %s is not reversible", op.Describe(), m.String())}
		}
		cur = cur.Clone()
		old := cur.Clone()
		if err := op.StateForwards(m.AppLabel, cur); err != nil {
			return nil, err
		}
		steps = append(steps, revStep{op: op, from: cur, to: old})
	}
	for i := len(steps) - 1; i >= 0; i-- {
		st := steps[i]
		me.CollectedSQL = append(me.CollectedSQL, "--", "-- "+st.op.Describe(), "--")
		if !opReducesToSQL(st.op) {
			me.CollectedSQL = append(me.CollectedSQL, "-- THIS OPERATION CANNOT BE WRITTEN AS SQL")
			continue
		}
		beforeLen := len(me.CollectedSQL)
		if err := st.op.DatabaseBackwards(ctx, m.AppLabel, me, st.from, st.to); err != nil {
			return nil, err
		}
		if len(me.CollectedSQL) == beforeLen {
			me.CollectedSQL = append(me.CollectedSQL, "-- (no-op)")
		}
	}
	return cur, nil
}
