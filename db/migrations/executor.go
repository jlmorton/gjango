package migrations

import (
	"context"
	"fmt"
	"strings"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
)

// PlanStep pairs a Migration with its execution direction.
type PlanStep struct {
	Migration *Migration
	Backwards bool
}

// ProgressCallback receives lifecycle notifications during migration execution.
// Actions match Django 5.2: "render_start", "render_success",
// "apply_start", "apply_success", "unapply_start", "unapply_success".
type ProgressCallback func(action string, migration *Migration, fake bool)

// ExecutorOption configures a MigrationExecutor.
type ExecutorOption func(*MigrationExecutor)

// WithProgressCallback sets the progress callback on MigrationExecutor.
func WithProgressCallback(cb ProgressCallback) ExecutorOption {
	return func(e *MigrationExecutor) { e.ProgressCallback = cb }
}

// WithReplaceMigrations controls whether squashed replacements are active (default true).
func WithReplaceMigrations(replace bool) ExecutorOption {
	return func(e *MigrationExecutor) { e.ReplaceMigrations = replace }
}

// WithUnmigratedApps marks apps that exist outside migrations (for ProjectState.RealApps).
func WithUnmigratedApps(apps ...string) ExecutorOption {
	return func(e *MigrationExecutor) {
		for _, a := range apps {
			e.UnmigratedApps[a] = struct{}{}
		}
	}
}

// WithBaseState sets an initial ProjectState for unmigrated/real apps.
func WithBaseState(state *ProjectState) ExecutorOption {
	return func(e *MigrationExecutor) { e.BaseState = state }
}

// WithRouters configures DatabaseRouters consulted during migration execution.
func WithRouters(routers ...DatabaseRouter) ExecutorOption {
	return func(e *MigrationExecutor) {
		e.Routers = append(e.Routers, routers...)
	}
}

// MigrateOption configures MigrationExecutor.Migrate.
type MigrateOption func(*migrateConfig)

type migrateConfig struct {
	plan        []PlanStep
	hasPlan     bool
	state       *ProjectState
	fake        bool
	fakeInitial bool
}

// WithPlan overrides automatic plan calculation with an explicit PlanStep slice.
func WithPlan(plan []PlanStep) MigrateOption {
	return func(c *migrateConfig) {
		c.plan = plan
		c.hasPlan = true
	}
}

// WithState provides a pre-built starting ProjectState for Migrate.
func WithState(state *ProjectState) MigrateOption {
	return func(c *migrateConfig) { c.state = state }
}

// WithFake records migrations in django_migrations without executing DDL/SQL.
func WithFake(fake bool) MigrateOption {
	return func(c *migrateConfig) { c.fake = fake }
}

// WithFakeInitial auto-fakes initial migrations if their tables/columns already exist.
func WithFakeInitial(fakeInitial bool) MigrateOption {
	return func(c *migrateConfig) { c.fakeInitial = fakeInitial }
}

// MigrationExecutor computes migration plans and executes migrations forwards or backwards
// against a *conn.DB, matching Django 5.2's django.db.migrations.executor.MigrationExecutor.
type MigrationExecutor struct {
	DB                *conn.DB
	Migrations        []*Migration
	Graph             *MigrationGraph
	Recorder          *MigrationRecorder
	AppliedMigrations map[MigrationKey]MigrationRecord
	ReplaceMigrations bool
	UnmigratedApps    map[string]struct{}
	BaseState         *ProjectState
	ProgressCallback  ProgressCallback
	Routers           []DatabaseRouter
	RecordMigrationFn func(ctx context.Context, migration *Migration) error
}

// NewMigrationExecutor constructs a MigrationExecutor and builds its initial MigrationGraph.
func NewMigrationExecutor(ctx context.Context, db *conn.DB, migrations []*Migration, opts ...ExecutorOption) (*MigrationExecutor, error) {
	exec := &MigrationExecutor{
		DB:                db,
		Migrations:        append([]*Migration(nil), migrations...),
		Graph:             NewMigrationGraph(),
		Recorder:          NewMigrationRecorder(db),
		AppliedMigrations: make(map[MigrationKey]MigrationRecord),
		ReplaceMigrations: true,
		UnmigratedApps:    make(map[string]struct{}),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(exec)
		}
	}
	if err := exec.BuildGraph(ctx); err != nil {
		return nil, err
	}
	return exec, nil
}

// BuildGraph reloads applied migrations from the database and rebuilds Graph.
func (e *MigrationExecutor) BuildGraph(ctx context.Context) error {
	var applied map[MigrationKey]MigrationRecord
	if e.DB != nil {
		var err error
		applied, err = e.Recorder.AppliedMigrations(ctx)
		if err != nil {
			return err
		}
	} else {
		applied = make(map[MigrationKey]MigrationRecord)
	}
	e.AppliedMigrations = applied

	if err := e.Graph.BuildFromMigrations(e.Migrations, e.AppliedMigrations, e.ReplaceMigrations); err != nil {
		return err
	}

	if e.ReplaceMigrations {
		for repKey, repMig := range e.Graph.Replacements {
			allApplied := true
			for _, target := range repMig.Replaces {
				if _, ok := e.AppliedMigrations[target]; !ok {
					allApplied = false
					break
				}
			}
			if allApplied {
				if _, exists := e.AppliedMigrations[repKey]; !exists {
					e.AppliedMigrations[repKey] = MigrationRecord{
						App:  repKey.App,
						Name: repKey.Name,
					}
				}
			} else {
				delete(e.AppliedMigrations, repKey)
			}
		}
	}
	return nil
}

// CheckConsistentHistory verifies no applied migration depends on an unapplied migration.
func (e *MigrationExecutor) CheckConsistentHistory(ctx context.Context) error {
	if err := e.BuildGraph(ctx); err != nil {
		return err
	}
	for key := range e.AppliedMigrations {
		node, ok := e.Graph.NodeMap[key]
		if !ok {
			continue
		}
		for parentKey := range node.Parents {
			if _, parentApplied := e.AppliedMigrations[parentKey]; !parentApplied {
				return &InconsistentMigrationHistoryError{
					Message: fmt.Sprintf("migration %s is applied before its dependency %s on database %q", key, parentKey, e.dbAlias()),
				}
			}
		}
	}
	return nil
}

func (e *MigrationExecutor) dbAlias() string {
	if e.DB != nil {
		return e.DB.Alias()
	}
	return conn.DefaultAlias
}

// MigrationPlan computes the ordered list of PlanSteps needed to reach targets.
// A target with Name == "" or Name == "zero" unmigrates all migrations for target.App.
func (e *MigrationExecutor) MigrationPlan(ctx context.Context, targets []MigrationKey, cleanStart bool) ([]PlanStep, error) {
	var plan []PlanStep
	applied := make(map[MigrationKey]MigrationRecord)
	if !cleanStart {
		for k, v := range e.AppliedMigrations {
			applied[k] = v
		}
	}

	for _, target := range targets {
		if target.Name == "" || target.Name == "zero" {
			for _, root := range e.Graph.RootNodes("") {
				if root.App != target.App {
					continue
				}
				bp, err := e.Graph.BackwardsPlan(root)
				if err != nil {
					return nil, err
				}
				for _, key := range bp {
					if _, isApplied := applied[key]; isApplied {
						plan = append(plan, PlanStep{
							Migration: e.Graph.Nodes[key],
							Backwards: true,
						})
						delete(applied, key)
					}
				}
			}
			continue
		}

		if _, isApplied := applied[target]; isApplied {
			if e.ReplaceMigrations {
				if _, inGraph := e.Graph.NodeMap[target]; !inGraph {
					e.ReplaceMigrations = false
					if err := e.BuildGraph(ctx); err != nil {
						return nil, err
					}
					return e.MigrationPlan(ctx, targets, cleanStart)
				}
			}
			node := e.Graph.NodeMap[target]
			if node == nil {
				return nil, &NodeNotFoundError{
					Message: fmt.Sprintf("node %s not found in migration graph", target),
					Node:    target,
				}
			}
			var nextInApp []MigrationKey
			for childKey := range node.Children {
				if childKey.App == target.App {
					nextInApp = append(nextInApp, childKey)
				}
			}
			sortMigrationKeys(nextInApp)
			for _, childKey := range nextInApp {
				bp, err := e.Graph.BackwardsPlan(childKey)
				if err != nil {
					return nil, err
				}
				for _, key := range bp {
					if _, stillApplied := applied[key]; stillApplied {
						plan = append(plan, PlanStep{
							Migration: e.Graph.Nodes[key],
							Backwards: true,
						})
						delete(applied, key)
					}
				}
			}
			continue
		}

		fp, err := e.Graph.ForwardsPlan(target)
		if err != nil {
			return nil, err
		}
		for _, key := range fp {
			if _, isApplied := applied[key]; !isApplied {
				mig := e.Graph.Nodes[key]
				plan = append(plan, PlanStep{
					Migration: mig,
					Backwards: false,
				})
				applied[key] = MigrationRecord{App: key.App, Name: key.Name}
			}
		}
	}
	return plan, nil
}

func (e *MigrationExecutor) createProjectState(withApplied bool) (*ProjectState, error) {
	var state *ProjectState
	if e.BaseState != nil {
		state = e.BaseState.Clone()
	} else {
		state = NewProjectState()
	}
	for app := range e.UnmigratedApps {
		state.RealApps[app] = struct{}{}
	}
	if !withApplied {
		return state, nil
	}
	fullPlan, err := e.MigrationPlan(context.Background(), e.Graph.LeafNodes(""), true)
	if err != nil {
		return nil, err
	}
	for _, step := range fullPlan {
		if step.Migration == nil {
			continue
		}
		if _, isApplied := e.AppliedMigrations[step.Migration.Key()]; isApplied {
			if _, err := step.Migration.MutateState(state, false); err != nil {
				return nil, err
			}
		}
	}
	return state, nil
}

// Migrate executes migrations to reach targets (defaults to Graph.LeafNodes("") when targets is nil and WithPlan is not provided).
func (e *MigrationExecutor) Migrate(ctx context.Context, targets []MigrationKey, opts ...MigrateOption) (*ProjectState, error) {
	var cfg migrateConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	if !cfg.hasPlan && targets == nil {
		targets = e.Graph.LeafNodes("")
	}

	var plan []PlanStep
	if cfg.hasPlan {
		plan = cfg.plan
	} else {
		var err error
		plan, err = e.MigrationPlan(ctx, targets, false)
		if err != nil {
			return nil, err
		}
	}

	if len(plan) == 0 {
		hasTable, err := e.Recorder.HasTable(ctx)
		if err != nil {
			return nil, err
		}
		if !hasTable {
			if cfg.state != nil {
				return cfg.state, nil
			}
			return e.createProjectState(false)
		}
	} else {
		if err := e.Recorder.EnsureSchema(ctx); err != nil {
			return nil, err
		}
	}

	fullPlan, err := e.MigrationPlan(ctx, e.Graph.LeafNodes(""), true)
	if err != nil {
		return nil, err
	}

	allForwards := true
	allBackwards := true
	for _, step := range plan {
		if step.Backwards {
			allForwards = false
		} else {
			allBackwards = false
		}
	}

	var state *ProjectState
	if len(plan) == 0 {
		if cfg.state != nil {
			state = cfg.state
		} else {
			state, err = e.createProjectState(true)
			if err != nil {
				return nil, err
			}
		}
	} else if allForwards == allBackwards {
		return nil, &InvalidMigrationPlanError{
			Message: "Migration plans with both forwards and backwards migrations are not supported. Please split your migration process into separate plans of only forwards OR backwards migrations.",
			Plan:    plan,
		}
	} else if allForwards {
		if cfg.state != nil {
			state = cfg.state
		} else {
			state, err = e.createProjectState(true)
			if err != nil {
				return nil, err
			}
		}
		state, err = e.migrateAllForwards(ctx, state, plan, fullPlan, cfg.fake, cfg.fakeInitial)
		if err != nil {
			return nil, err
		}
	} else {
		state, err = e.migrateAllBackwards(ctx, plan, fullPlan, cfg.fake)
		if err != nil {
			return nil, err
		}
	}

	if err := e.CheckReplacements(ctx); err != nil {
		return nil, err
	}
	return state, nil
}

func (e *MigrationExecutor) notify(action string, m *Migration, fake bool) {
	if e.ProgressCallback != nil {
		e.ProgressCallback(action, m, fake)
	}
}

func (e *MigrationExecutor) migrateAllForwards(ctx context.Context, state *ProjectState, plan, fullPlan []PlanStep, fake, fakeInitial bool) (*ProjectState, error) {
	toRun := make(map[*Migration]struct{}, len(plan))
	for _, step := range plan {
		toRun[step.Migration] = struct{}{}
	}
	rendered := state.apps != nil
	for _, step := range fullPlan {
		if len(toRun) == 0 {
			break
		}
		m := step.Migration
		if _, ok := toRun[m]; !ok {
			continue
		}
		if !rendered {
			e.notify("render_start", nil, false)
			if _, err := state.Apps(); err != nil {
				return nil, err
			}
			e.notify("render_success", nil, false)
			rendered = true
		}
		var err error
		state, err = e.ApplyMigration(ctx, state, m, fake, fakeInitial)
		if err != nil {
			return nil, err
		}
		delete(toRun, m)
	}
	return state, nil
}

func (e *MigrationExecutor) migrateAllBackwards(ctx context.Context, plan, fullPlan []PlanStep, fake bool) (*ProjectState, error) {
	toRun := make(map[*Migration]struct{}, len(plan))
	for _, step := range plan {
		toRun[step.Migration] = struct{}{}
	}

	states := make(map[*Migration]*ProjectState, len(plan))
	state, err := e.createProjectState(false)
	if err != nil {
		return nil, err
	}

	appliedSet := make(map[*Migration]struct{})
	for key := range e.AppliedMigrations {
		if m, ok := e.Graph.Nodes[key]; ok && m != nil {
			appliedSet[m] = struct{}{}
		}
	}

	e.notify("render_start", nil, fake)
	for _, step := range fullPlan {
		if len(toRun) == 0 {
			break
		}
		m := step.Migration
		if _, ok := toRun[m]; ok {
			if state.apps == nil {
				if _, err := state.Apps(); err != nil {
					return nil, err
				}
			}
			states[m] = state
			state, err = m.MutateState(state, true)
			if err != nil {
				return nil, err
			}
			delete(toRun, m)
		} else if _, isApplied := appliedSet[m]; isApplied {
			if _, err := m.MutateState(state, false); err != nil {
				return nil, err
			}
		}
	}
	e.notify("render_success", nil, fake)

	for _, step := range plan {
		m := step.Migration
		if _, err := e.UnapplyMigration(ctx, states[m], m, fake); err != nil {
			return nil, err
		}
		delete(appliedSet, m)
	}

	lastUnapplied := plan[len(plan)-1].Migration
	postState := states[lastUnapplied].Clone()
	postState.ClearAppsCache()
	for i, step := range fullPlan {
		if step.Migration == lastUnapplied {
			for _, rem := range fullPlan[i:] {
				if _, isApplied := appliedSet[rem.Migration]; isApplied {
					if _, err := rem.Migration.MutateState(postState, false); err != nil {
						return nil, err
					}
				}
			}
			break
		}
	}
	return postState, nil
}

// ApplyMigration runs a single migration forwards (or fakes it) and records it in django_migrations.
func (e *MigrationExecutor) ApplyMigration(ctx context.Context, state *ProjectState, migration *Migration, fake, fakeInitial bool) (*ProjectState, error) {
	if migration == nil {
		return state, nil
	}
	if e.DB == nil {
		return nil, dberr.NewInterfaceError("MigrationExecutor has nil *conn.DB", nil)
	}
	e.notify("apply_start", migration, fake)

	if !fake && fakeInitial {
		softApplied, afterState, err := e.DetectSoftApplied(ctx, state, migration)
		if err != nil {
			return nil, err
		}
		if softApplied {
			fake = true
			state = afterState
		}
	}

	recordFn := e.RecordMigration
	if e.RecordMigrationFn != nil {
		recordFn = e.RecordMigrationFn
	}

	if fake {
		var err error
		if !fakeInitial {
			state, err = migration.MutateState(state, false)
			if err != nil {
				return nil, err
			}
		}
		if err := recordFn(ctx, migration); err != nil {
			return nil, err
		}
	} else {
		canAtomicDDL := e.DB.Features() != nil && e.DB.Features().CanRollbackDDL()
		runAtomic := migration.IsAtomic() && canAtomicDDL
		if runAtomic {
			err := conn.Atomic(ctx, e.DB, conn.AtomicOptions{}, func(txCtx context.Context) error {
				editor := NewMigrationSchemaEditor(txCtx, e.DB, true)
				editor.SetRouters(e.Routers...)
				var err error
				state, err = migration.Apply(txCtx, state, editor)
				if err != nil {
					return err
				}
				if err := editor.FlushDeferredSQL(txCtx); err != nil {
					return err
				}
				return recordFn(txCtx, migration)
			})
			if err != nil {
				return nil, err
			}
		} else {
			editor := NewMigrationSchemaEditor(ctx, e.DB, false)
			editor.SetRouters(e.Routers...)
			var err error
			state, err = migration.Apply(ctx, state, editor)
			if err != nil {
				return nil, err
			}
			if err := editor.FlushDeferredSQL(ctx); err != nil {
				return nil, err
			}
			if err := recordFn(ctx, migration); err != nil {
				return nil, err
			}
		}
	}

	e.notify("apply_success", migration, fake)
	return state, nil
}

// RecordMigration records migration (or its replaced migrations) as applied in django_migrations.
func (e *MigrationExecutor) RecordMigration(ctx context.Context, migration *Migration) error {
	if len(migration.Replaces) > 0 {
		for _, rep := range migration.Replaces {
			if err := e.Recorder.RecordApplied(ctx, rep.App, rep.Name); err != nil {
				return err
			}
			e.AppliedMigrations[rep] = MigrationRecord{App: rep.App, Name: rep.Name}
		}
	} else {
		if err := e.Recorder.RecordApplied(ctx, migration.AppLabel, migration.Name); err != nil {
			return err
		}
		e.AppliedMigrations[migration.Key()] = MigrationRecord{App: migration.AppLabel, Name: migration.Name}
	}
	return nil
}

// UnapplyMigration runs a single migration backwards and removes its applied record(s).
func (e *MigrationExecutor) UnapplyMigration(ctx context.Context, state *ProjectState, migration *Migration, fake bool) (*ProjectState, error) {
	if migration == nil {
		return state, nil
	}
	if e.DB == nil {
		return nil, dberr.NewInterfaceError("MigrationExecutor has nil *conn.DB", nil)
	}
	e.notify("unapply_start", migration, fake)

	if !fake {
		canAtomicDDL := e.DB.Features() != nil && e.DB.Features().CanRollbackDDL()
		runAtomic := migration.IsAtomic() && canAtomicDDL
		if runAtomic {
			err := conn.Atomic(ctx, e.DB, conn.AtomicOptions{}, func(txCtx context.Context) error {
				editor := NewMigrationSchemaEditor(txCtx, e.DB, true)
				editor.SetRouters(e.Routers...)
				var err error
				state, err = migration.Unapply(txCtx, state, editor)
				if err != nil {
					return err
				}
				return editor.FlushDeferredSQL(txCtx)
			})
			if err != nil {
				return nil, err
			}
		} else {
			editor := NewMigrationSchemaEditor(ctx, e.DB, false)
			editor.SetRouters(e.Routers...)
			var err error
			state, err = migration.Unapply(ctx, state, editor)
			if err != nil {
				return nil, err
			}
			if err := editor.FlushDeferredSQL(ctx); err != nil {
				return nil, err
			}
		}
	}

	if len(migration.Replaces) > 0 {
		for _, rep := range migration.Replaces {
			if err := e.Recorder.RecordUnapplied(ctx, rep.App, rep.Name); err != nil {
				return nil, err
			}
			delete(e.AppliedMigrations, rep)
		}
	}
	if err := e.Recorder.RecordUnapplied(ctx, migration.AppLabel, migration.Name); err != nil {
		return nil, err
	}
	delete(e.AppliedMigrations, migration.Key())

	e.notify("unapply_success", migration, fake)
	return state, nil
}

// CheckReplacements marks any squashed replacement migration as applied if all its replaced
// migrations are already applied.
func (e *MigrationExecutor) CheckReplacements(ctx context.Context) error {
	if e.DB == nil {
		return nil
	}
	applied, err := e.Recorder.AppliedMigrations(ctx)
	if err != nil {
		return err
	}
	repKeys := make([]MigrationKey, 0, len(e.Graph.Replacements))
	for k := range e.Graph.Replacements {
		repKeys = append(repKeys, k)
	}
	sortMigrationKeys(repKeys)
	for _, key := range repKeys {
		mig := e.Graph.Replacements[key]
		allApplied := true
		for _, target := range mig.Replaces {
			if _, ok := applied[target]; !ok {
				allApplied = false
				break
			}
		}
		if _, keyApplied := applied[key]; allApplied && !keyApplied {
			if err := e.Recorder.RecordApplied(ctx, key.App, key.Name); err != nil {
				return err
			}
			e.AppliedMigrations[key] = MigrationRecord{App: key.App, Name: key.Name}
		}
	}
	return nil
}

// DetectSoftApplied checks whether an initial migration's tables/columns already exist in the database.
func (e *MigrationExecutor) DetectSoftApplied(ctx context.Context, projectState *ProjectState, migration *Migration) (bool, *ProjectState, error) {
	if migration.Initial == nil {
		for _, dep := range migration.Dependencies {
			if dep.App == migration.AppLabel {
				return false, projectState, nil
			}
		}
	} else if !*migration.Initial {
		return false, projectState, nil
	}

	var afterState *ProjectState
	var err error
	if projectState == nil {
		afterState, err = e.Graph.MakeState([]MigrationKey{migration.Key()}, true, nil)
	} else {
		afterState, err = migration.MutateState(projectState, true)
	}
	if err != nil {
		return false, projectState, err
	}

	intro := e.DB.Introspection()
	if intro == nil {
		return false, projectState, nil
	}
	tables, err := intro.TableNames(ctx, false)
	if err != nil {
		return false, projectState, err
	}
	existingTables := make(map[string]struct{}, len(tables))
	for _, t := range tables {
		existingTables[strings.ToLower(t)] = struct{}{}
	}

	foundCreateModel := false
	foundAddField := false

	allowModel := func(ms *ModelState) bool {
		if !shouldMigrateModel(ms) {
			return false
		}
		if len(e.Routers) == 0 {
			return true
		}
		dbAlias := conn.DefaultAlias
		if e.DB != nil && e.DB.Alias() != "" {
			dbAlias = e.DB.Alias()
		}
		return AllowMigrate(e.Routers, dbAlias, migration.AppLabel, map[string]any{
			"model_name": strings.ToLower(ms.Name),
			"model":      ms,
		})
	}

	for _, op := range migration.Operations {
		switch o := op.(type) {
		case *CreateModel:
			ms, ok := afterState.GetModel(migration.AppLabel, o.Name)
			if !ok || !allowModel(ms) {
				continue
			}
			if _, exists := existingTables[strings.ToLower(ms.EffectiveDBTable())]; !exists {
				return false, projectState, nil
			}
			m2mSpecs, err := ms.ImplicitM2MTableSpecs(afterState, e.DB.Backend())
			if err != nil {
				return false, projectState, err
			}
			for _, m2mSpec := range m2mSpecs {
				if _, exists := existingTables[strings.ToLower(m2mSpec.Name)]; !exists {
					return false, projectState, nil
				}
			}
			foundCreateModel = true

		case *AddField:
			ms, ok := afterState.GetModel(migration.AppLabel, o.ModelName)
			if !ok || !allowModel(ms) {
				continue
			}
			f, ok := ms.GetField(o.Name)
			if !ok {
				continue
			}
			if f.IsManyToMany() {
				if f.Relation != nil && f.Relation.Through == "" {
					m2mSpec, err := implicitM2MTableSpec(afterState, ms, *f, e.DB.Backend())
					if err != nil {
						return false, projectState, err
					}
					if _, exists := existingTables[strings.ToLower(m2mSpec.Name)]; !exists {
						return false, projectState, nil
					}
					foundAddField = true
				}
				continue
			}
			if !f.IsConcrete() {
				continue
			}
			cols, err := intro.TableDescription(ctx, ms.EffectiveDBTable())
			if err != nil {
				return false, projectState, err
			}
			colFound := false
			targetCol := strings.ToLower(f.EffectiveColumn())
			for _, col := range cols {
				if strings.ToLower(col.Name) == targetCol {
					colFound = true
					break
				}
			}
			if !colFound {
				return false, projectState, nil
			}
			foundAddField = true
		}
	}

	return foundCreateModel || foundAddField, afterState, nil
}
