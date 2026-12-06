package migrations

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// Questioner provides answers when the autodetector encounters ambiguous schema
// changes (model/field renames or non-nullable field defaults).
type Questioner interface {
	AskRename(modelName, oldName, newName string, field *FieldState) bool
	AskRenameModel(oldModel, newModel *ModelState) bool
	AskNotNullAddition(fieldName, modelName string) (provideDefault bool, defaultVal any)
	AskNotNullAlteration(fieldName, modelName string) (provideDefault bool, defaultVal any)
	AskAutoNowAddAddition(fieldName, modelName string) (provideDefault bool, defaultVal any)
}

// SilentQuestioner is a configurable non-interactive Questioner.
type SilentQuestioner struct {
	AutoRename      bool
	AutoRenameModel bool
	HasDefault      bool
	DefaultValue    any
}

func (q SilentQuestioner) AskRename(string, string, string, *FieldState) bool {
	return q.AutoRename
}
func (q SilentQuestioner) AskRenameModel(*ModelState, *ModelState) bool {
	return q.AutoRenameModel
}
func (q SilentQuestioner) AskNotNullAddition(string, string) (bool, any) {
	return q.HasDefault, q.DefaultValue
}
func (q SilentQuestioner) AskNotNullAlteration(string, string) (bool, any) {
	return q.HasDefault, q.DefaultValue
}
func (q SilentQuestioner) AskAutoNowAddAddition(string, string) (bool, any) {
	return q.HasDefault, q.DefaultValue
}

// CallbackQuestioner delegates Questioner hooks to optional user-provided callbacks.
type CallbackQuestioner struct {
	OnRename              func(modelName, oldName, newName string, field *FieldState) bool
	OnRenameModel         func(oldModel, newModel *ModelState) bool
	OnNotNullAddition     func(fieldName, modelName string) (bool, any)
	OnNotNullAlteration   func(fieldName, modelName string) (bool, any)
	OnAutoNowAddAddition  func(fieldName, modelName string) (bool, any)
}

func (q CallbackQuestioner) AskRename(modelName, oldName, newName string, field *FieldState) bool {
	if q.OnRename != nil {
		return q.OnRename(modelName, oldName, newName, field)
	}
	return false
}
func (q CallbackQuestioner) AskRenameModel(oldModel, newModel *ModelState) bool {
	if q.OnRenameModel != nil {
		return q.OnRenameModel(oldModel, newModel)
	}
	return false
}
func (q CallbackQuestioner) AskNotNullAddition(fieldName, modelName string) (bool, any) {
	if q.OnNotNullAddition != nil {
		return q.OnNotNullAddition(fieldName, modelName)
	}
	return false, nil
}
func (q CallbackQuestioner) AskNotNullAlteration(fieldName, modelName string) (bool, any) {
	if q.OnNotNullAlteration != nil {
		return q.OnNotNullAlteration(fieldName, modelName)
	}
	return false, nil
}
func (q CallbackQuestioner) AskAutoNowAddAddition(fieldName, modelName string) (bool, any) {
	if q.OnAutoNowAddAddition != nil {
		return q.OnAutoNowAddAddition(fieldName, modelName)
	}
	return false, nil
}

// AutodetectOption configures MigrationAutodetector.Changes.
type AutodetectOption func(*autodetectConfig)

type autodetectConfig struct {
	trimToApps    map[string]struct{}
	convertApps   map[string]struct{}
	migrationName string
}

// WithTrimToApps limits returned changes to the specified app labels.
func WithTrimToApps(apps ...string) AutodetectOption {
	return func(c *autodetectConfig) {
		if c.trimToApps == nil {
			c.trimToApps = make(map[string]struct{})
		}
		for _, a := range apps {
			c.trimToApps[a] = struct{}{}
		}
	}
}

// WithConvertApps includes real_apps when generating initial migrations.
func WithConvertApps(apps ...string) AutodetectOption {
	return func(c *autodetectConfig) {
		if c.convertApps == nil {
			c.convertApps = make(map[string]struct{})
		}
		for _, a := range apps {
			c.convertApps[a] = struct{}{}
		}
	}
}

// WithMigrationName overrides the generated migration name fragment.
func WithMigrationName(name string) AutodetectOption {
	return func(c *autodetectConfig) { c.migrationName = name }
}

type depType int

const (
	depCreate depType = iota
	depRemove
	depAlter
	depRemoveOrderWRT
	depAlterTogether
)

type opDependency struct {
	AppLabel  string
	ModelName string // lowercase
	FieldName string
	Type      depType
}

type pendingOp struct {
	op   Operation
	deps []opDependency
}

// MigrationAutodetector compares two ProjectStates (fromState -> toState) and produces
// ordered, dependency-resolved, optimized per-app Migration slices.
type MigrationAutodetector struct {
	FromState  *ProjectState
	ToState    *ProjectState
	Questioner Questioner

	existingApps       map[string]struct{}
	oldModelKeys       map[ModelKey]struct{}
	oldProxyKeys       map[ModelKey]struct{}
	newModelKeys       map[ModelKey]struct{}
	newProxyKeys       map[ModelKey]struct{}
	keptModelKeys      map[ModelKey]struct{}
	keptProxyKeys      map[ModelKey]struct{}
	renamedModels      map[ModelKey]string   // newKey -> oldModelLower
	renamedModelsRel   map[ModelKey]ModelKey // oldKey -> newKey
	renamedFields      map[ModelKey]map[string]string
	alteredIndexes     map[ModelKey]struct{ added, removed []IndexState; renamed [][2]string }
	alteredConstraints map[ModelKey]struct{ added, removed []ConstraintState; altered []ConstraintState }
	generatedOps       map[string][]pendingOp
	migrations         map[string][]*Migration
}

// NewMigrationAutodetector constructs a MigrationAutodetector.
// If questioner is nil, SilentQuestioner{} is used.
func NewMigrationAutodetector(fromState, toState *ProjectState, questioner Questioner) *MigrationAutodetector {
	if fromState == nil {
		fromState = NewProjectState()
	}
	if toState == nil {
		toState = NewProjectState()
	}
	if questioner == nil {
		questioner = SilentQuestioner{}
	}
	existing := make(map[string]struct{})
	for k := range fromState.Models {
		existing[k.App] = struct{}{}
	}
	return &MigrationAutodetector{
		FromState:    fromState,
		ToState:      toState,
		Questioner:   questioner,
		existingApps: existing,
	}
}

// Changes computes per-app Migrations transforming FromState into ToState.
func (d *MigrationAutodetector) Changes(graph *MigrationGraph, opts ...AutodetectOption) (map[string][]*Migration, error) {
	var cfg autodetectConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	d.detectChanges(cfg.convertApps)
	d.arrangeForGraph(graph, cfg.migrationName)
	if len(cfg.trimToApps) > 0 {
		trimmed := make(map[string][]*Migration)
		for app, migs := range d.migrations {
			if _, ok := cfg.trimToApps[app]; ok {
				trimmed[app] = migs
			}
		}
		return trimmed, nil
	}
	return d.migrations, nil
}

func (d *MigrationAutodetector) addOp(appLabel string, op Operation, deps ...opDependency) {
	d.generatedOps[appLabel] = append(d.generatedOps[appLabel], pendingOp{
		op:   op,
		deps: deps,
	})
}

func (d *MigrationAutodetector) detectChanges(convertApps map[string]struct{}) {
	d.generatedOps = make(map[string][]pendingOp)
	d.renamedModels = make(map[ModelKey]string)
	d.renamedModelsRel = make(map[ModelKey]ModelKey)
	d.renamedFields = make(map[ModelKey]map[string]string)
	d.alteredIndexes = make(map[ModelKey]struct{ added, removed []IndexState; renamed [][2]string })
	d.alteredConstraints = make(map[ModelKey]struct{ added, removed []ConstraintState; altered []ConstraintState })
	d.migrations = make(map[string][]*Migration)

	d.oldModelKeys = make(map[ModelKey]struct{})
	d.oldProxyKeys = make(map[ModelKey]struct{})
	d.newModelKeys = make(map[ModelKey]struct{})
	d.newProxyKeys = make(map[ModelKey]struct{})

	for k, ms := range d.FromState.Models {
		if !ms.Options.IsManaged() || ms.Options.Abstract {
			continue
		}
		if _, isReal := d.FromState.RealApps[k.App]; isReal {
			continue
		}
		if ms.Options.Proxy {
			d.oldProxyKeys[k] = struct{}{}
		} else {
			d.oldModelKeys[k] = struct{}{}
		}
	}

	for k, ms := range d.ToState.Models {
		if !ms.Options.IsManaged() || ms.Options.Abstract {
			continue
		}
		if _, isReal := d.FromState.RealApps[k.App]; isReal {
			if _, convert := convertApps[k.App]; !convert {
				continue
			}
		}
		if ms.Options.Proxy {
			d.newProxyKeys[k] = struct{}{}
		} else {
			d.newModelKeys[k] = struct{}{}
		}
	}

	d.generateRenamedModels()
	d.prepareKeptKeys()
	d.generateDeletedModels()
	d.generateCreatedModels()
	d.generateDeletedProxies()
	d.generateCreatedProxies()
	d.generateAlteredOptions()
	d.generateAlteredManagers()
	d.generateAlteredDBTableComment()
	d.createRenamedFields()
	d.createAlteredIndexes()
	d.createAlteredConstraints()
	d.generateRemovedConstraints()
	d.generateRemovedIndexes()
	d.generateRenamedFields()
	d.generateRenamedIndexes()
	d.generateRemovedAlteredTogether()
	d.generateRemovedFields()
	d.generateAddedFields()
	d.generateAlteredFields()
	d.generateAlteredOrderWithRespectTo()
	d.generateAlteredTogether()
	d.generateAddedIndexes()
	d.generateAddedConstraints()
	d.generateAlteredConstraints()
	d.generateAlteredDBTable()

	d.sortOperations()
	d.buildMigrationList()
	d.optimizeMigrations()
}

func (d *MigrationAutodetector) prepareKeptKeys() {
	d.keptModelKeys = make(map[ModelKey]struct{})
	for k := range d.oldModelKeys {
		if _, ok := d.newModelKeys[k]; ok {
			d.keptModelKeys[k] = struct{}{}
		}
	}
	d.keptProxyKeys = make(map[ModelKey]struct{})
	for k := range d.oldProxyKeys {
		if _, ok := d.newProxyKeys[k]; ok {
			d.keptProxyKeys[k] = struct{}{}
		}
	}
}

func (d *MigrationAutodetector) oldModelFor(newKey ModelKey) *ModelState {
	if oldModelName, ok := d.renamedModels[newKey]; ok {
		return d.FromState.Models[ModelKey{App: newKey.App, Model: oldModelName}]
	}
	return d.FromState.Models[newKey]
}

func (d *MigrationAutodetector) relationAgnosticFieldSig(ms *ModelState) []map[string]any {
	fields := make([]FieldState, len(ms.Fields))
	copy(fields, ms.Fields)
	sort.Slice(fields, func(i, j int) bool {
		return fields[i].Name < fields[j].Name
	})
	sigs := make([]map[string]any, len(fields))
	for i, f := range fields {
		sigs[i] = f.DeconstructMap(true)
	}
	return sigs
}

func (d *MigrationAutodetector) generateRenamedModels() {
	added := sortedKeyDiff(d.newModelKeys, d.oldModelKeys)
	removed := sortedKeyDiff(d.oldModelKeys, d.newModelKeys)

	for _, newKey := range added {
		newMS := d.ToState.Models[newKey]
		newSig := d.relationAgnosticFieldSig(newMS)
		for _, oldKey := range removed {
			if oldKey.App != newKey.App {
				continue
			}
			if _, alreadyRenamed := d.renamedModelsRel[oldKey]; alreadyRenamed {
				continue
			}
			oldMS := d.FromState.Models[oldKey]
			if reflect.DeepEqual(newSig, d.relationAgnosticFieldSig(oldMS)) {
				if d.Questioner.AskRenameModel(oldMS, newMS) {
					d.addOp(newKey.App, &RenameModel{
						OldName: oldMS.Name,
						NewName: newMS.Name,
					})
					d.renamedModels[newKey] = oldKey.Model
					d.renamedModelsRel[oldKey] = newKey
					delete(d.oldModelKeys, oldKey)
					d.oldModelKeys[newKey] = struct{}{}
					break
				}
			}
		}
	}
}

func (d *MigrationAutodetector) generateDeletedModels() {
	deleted := sortedKeyDiff(d.oldModelKeys, d.newModelKeys)
	for _, key := range deleted {
		oldMS := d.FromState.Models[key]
		var deps []opDependency
		// Any kept or deleted model that had a field referencing this model should drop/alter its field first.
		for _, otherKey := range sortedKeys(d.oldModelKeys) {
			if otherKey == key {
				continue
			}
			otherMS := d.FromState.Models[otherKey]
			for _, f := range otherMS.Fields {
				if f.Relation == nil {
					continue
				}
				if tk, ok := f.ResolvedTargetKey(otherMS.AppLabel, otherMS.Name); ok && tk == key {
					if _, stillExists := d.newModelKeys[otherKey]; stillExists {
						deps = append(deps, opDependency{AppLabel: otherKey.App, ModelName: otherKey.Model, FieldName: f.Name, Type: depRemove})
					} else if newOtherKey, renamed := d.renamedModelsRel[otherKey]; renamed {
						deps = append(deps, opDependency{AppLabel: newOtherKey.App, ModelName: newOtherKey.Model, FieldName: f.Name, Type: depRemove})
					}
				}
			}
		}
		d.addOp(key.App, &DeleteModel{Name: oldMS.Name}, deps...)
	}
}

func (d *MigrationAutodetector) generateCreatedModels() {
	created := sortedKeyDiff(d.newModelKeys, d.oldModelKeys)
	createdSet := make(map[ModelKey]struct{}, len(created))
	for _, k := range created {
		createdSet[k] = struct{}{}
	}

	for _, key := range created {
		ms := d.ToState.Models[key]
		var deps []opDependency
		var deferredFields []FieldState
		var inlineFields []FieldState

		for _, f := range ms.Fields {
			if f.Relation == nil {
				inlineFields = append(inlineFields, f.Clone())
				continue
			}
			tk, ok := f.ResolvedTargetKey(ms.AppLabel, ms.Name)
			if !ok || tk == key {
				inlineFields = append(inlineFields, f.Clone())
				continue
			}
			// Check for mutual dependency between newly created models to avoid cycles.
			isMutual := false
			if _, targetIsNew := createdSet[tk]; targetIsNew && !f.PrimaryKey && !f.Relation.ParentLink {
				if targetMS, exists := d.ToState.Models[tk]; exists {
					for _, tf := range targetMS.Fields {
						if tf.Relation != nil {
							if backKey, ok2 := tf.ResolvedTargetKey(targetMS.AppLabel, targetMS.Name); ok2 && backKey == key {
								if key.App > tk.App || (key.App == tk.App && key.Model > tk.Model) {
									isMutual = true
									break
								}
							}
						}
					}
				}
			}
			if isMutual {
				deferredFields = append(deferredFields, f.Clone())
				continue
			}

			inlineFields = append(inlineFields, f.Clone())
			deps = append(deps, opDependency{AppLabel: tk.App, ModelName: tk.Model, Type: depCreate})
			if f.Relation.Through != "" {
				throughKey := parseModelRef(ms.AppLabel, f.Relation.Through)
				if throughKey != key {
					deps = append(deps, opDependency{AppLabel: throughKey.App, ModelName: throughKey.Model, Type: depCreate})
				}
			}
		}

		for _, b := range ms.Bases {
			if b == "" || b == "models.Model" {
				continue
			}
			bk := parseModelRef(ms.AppLabel, b)
			if bk != key {
				deps = append(deps, opDependency{AppLabel: bk.App, ModelName: bk.Model, Type: depCreate})
			}
		}

		opts := ms.Options.Clone()
		deferredNames := make(map[string]struct{}, len(deferredFields))
		for _, df := range deferredFields {
			deferredNames[df.Name] = struct{}{}
		}
		var deferredIndexes []IndexState
		var inlineIndexes []IndexState
		for _, idx := range opts.Indexes {
			if indexReferencesAny(idx, deferredNames) {
				deferredIndexes = append(deferredIndexes, idx)
			} else {
				inlineIndexes = append(inlineIndexes, idx)
			}
		}
		opts.Indexes = inlineIndexes

		var deferredConstraints []ConstraintState
		var inlineConstraints []ConstraintState
		for _, c := range opts.Constraints {
			if constraintReferencesAny(c, deferredNames) {
				deferredConstraints = append(deferredConstraints, c)
			} else {
				inlineConstraints = append(inlineConstraints, c)
			}
		}
		opts.Constraints = inlineConstraints

		d.addOp(key.App, &CreateModel{
			Name:     ms.Name,
			Fields:   inlineFields,
			Options:  opts,
			Bases:    append([]string(nil), ms.Bases...),
			Managers: append([]string(nil), ms.Managers...),
		}, deps...)

		for _, df := range deferredFields {
			var fDeps []opDependency
			fDeps = append(fDeps, opDependency{AppLabel: key.App, ModelName: key.Model, Type: depCreate})
			if tk, ok := df.ResolvedTargetKey(ms.AppLabel, ms.Name); ok && tk != key {
				fDeps = append(fDeps, opDependency{AppLabel: tk.App, ModelName: tk.Model, Type: depCreate})
			}
			d.addOp(key.App, &AddField{
				ModelName: ms.Name,
				Name:      df.Name,
				Field:     df,
			}, fDeps...)
		}
		for _, idx := range deferredIndexes {
			d.addOp(key.App, &AddIndex{ModelName: ms.Name, Index: idx},
				opDependency{AppLabel: key.App, ModelName: key.Model, Type: depCreate})
		}
		for _, c := range deferredConstraints {
			d.addOp(key.App, &AddConstraint{ModelName: ms.Name, Constraint: c},
				opDependency{AppLabel: key.App, ModelName: key.Model, Type: depCreate})
		}
	}
}

func (d *MigrationAutodetector) generateDeletedProxies() {
	for _, key := range sortedKeyDiff(d.oldProxyKeys, d.newProxyKeys) {
		oldMS := d.FromState.Models[key]
		d.addOp(key.App, &DeleteModel{Name: oldMS.Name})
	}
}

func (d *MigrationAutodetector) generateCreatedProxies() {
	for _, key := range sortedKeyDiff(d.newProxyKeys, d.oldProxyKeys) {
		ms := d.ToState.Models[key]
		var deps []opDependency
		for _, b := range ms.Bases {
			if b != "" && b != "models.Model" {
				bk := parseModelRef(ms.AppLabel, b)
				deps = append(deps, opDependency{AppLabel: bk.App, ModelName: bk.Model, Type: depCreate})
			}
		}
		d.addOp(key.App, &CreateModel{
			Name:     ms.Name,
			Fields:   nil,
			Options:  ms.Options.Clone(),
			Bases:    append([]string(nil), ms.Bases...),
			Managers: append([]string(nil), ms.Managers...),
		}, deps...)
	}
}

func (d *MigrationAutodetector) generateAlteredOptions() {
	allKept := append(sortedKeys(d.keptModelKeys), sortedKeys(d.keptProxyKeys)...)
	for _, key := range allKept {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		oldOpts := extractAlterableOptions(oldMS.Options)
		newOpts := extractAlterableOptions(newMS.Options)
		if !reflect.DeepEqual(oldOpts, newOpts) {
			d.addOp(key.App, &AlterModelOptions{
				Name:    newMS.Name,
				Options: newOpts,
			})
		}
	}
}

func extractAlterableOptions(o ModelOptions) map[string]any {
	m := make(map[string]any)
	if len(o.Ordering) > 0 {
		m["ordering"] = o.Ordering
	}
	if len(o.GetLatestBy) > 0 {
		m["get_latest_by"] = o.GetLatestBy
	}
	if !o.IsManaged() {
		m["managed"] = false
	}
	if o.DefaultRelatedName != "" {
		m["default_related_name"] = o.DefaultRelatedName
	}
	if o.SelectOnSave {
		m["select_on_save"] = true
	}
	if o.VerboseName != "" {
		m["verbose_name"] = o.VerboseName
	}
	if o.VerboseNamePlural != "" {
		m["verbose_name_plural"] = o.VerboseNamePlural
	}
	if o.BaseManagerName != "" {
		m["base_manager_name"] = o.BaseManagerName
	}
	if o.DefaultManagerName != "" {
		m["default_manager_name"] = o.DefaultManagerName
	}
	return m
}

func (d *MigrationAutodetector) generateAlteredManagers() {
	allKept := append(sortedKeys(d.keptModelKeys), sortedKeys(d.keptProxyKeys)...)
	for _, key := range allKept {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		if !reflect.DeepEqual(oldMS.Managers, newMS.Managers) {
			d.addOp(key.App, &AlterModelManagers{
				Name:     newMS.Name,
				Managers: append([]string(nil), newMS.Managers...),
			})
		}
	}
}

func (d *MigrationAutodetector) generateAlteredDBTableComment() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		if oldMS.Options.DBTableComment != newMS.Options.DBTableComment {
			d.addOp(key.App, &AlterModelTableComment{
				Name:         newMS.Name,
				TableComment: newMS.Options.DBTableComment,
			})
		}
	}
}

func (d *MigrationAutodetector) createRenamedFields() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		oldByName := fieldMap(oldMS.Fields)
		newByName := fieldMap(newMS.Fields)

		var removed, added []string
		for name := range oldByName {
			if _, ok := newByName[name]; !ok {
				removed = append(removed, name)
			}
		}
		for name := range newByName {
			if _, ok := oldByName[name]; !ok {
				added = append(added, name)
			}
		}
		sort.Strings(removed)
		sort.Strings(added)

		renames := make(map[string]string)
		usedOld := make(map[string]bool)
		for _, newName := range added {
			nf := newByName[newName]
			for _, oldName := range removed {
				if usedOld[oldName] {
					continue
				}
				of := oldByName[oldName]
				if of.EqualIgnoreNameAndTarget(nf) && d.Questioner.AskRename(newMS.Name, oldName, newName, &nf) {
					renames[newName] = oldName
					usedOld[oldName] = true
					break
				}
			}
		}
		if len(renames) > 0 {
			d.renamedFields[key] = renames
		}
	}
}

func (d *MigrationAutodetector) generateRenamedFields() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		renames := d.renamedFields[key]
		if len(renames) == 0 {
			continue
		}
		newMS := d.ToState.Models[key]
		newNames := make([]string, 0, len(renames))
		for nn := range renames {
			newNames = append(newNames, nn)
		}
		sort.Strings(newNames)
		for _, newName := range newNames {
			oldName := renames[newName]
			d.addOp(key.App, &RenameField{
				ModelName: newMS.Name,
				OldName:   oldName,
				NewName:   newName,
			})
		}
	}
}

func (d *MigrationAutodetector) createAlteredIndexes() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		renames := d.renamedFields[key]

		oldIdxs := oldMS.Options.Indexes
		newIdxs := newMS.Options.Indexes

		var added, removed []IndexState
		var renamed [][2]string

		matchedOld := make(map[int]bool)
		matchedNew := make(map[int]bool)

		for ni, nIdx := range newIdxs {
			for oi, oIdx := range oldIdxs {
				if matchedOld[oi] {
					continue
				}
				oMapped := mapIndexFieldNames(oIdx, renames)
				if oMapped.Equal(nIdx) {
					matchedOld[oi] = true
					matchedNew[ni] = true
					break
				}
			}
		}

		// Detect renamed indexes (same definition ignoring name).
		for ni, nIdx := range newIdxs {
			if matchedNew[ni] {
				continue
			}
			for oi, oIdx := range oldIdxs {
				if matchedOld[oi] {
					continue
				}
				oMapped := mapIndexFieldNames(oIdx, renames)
				if oMapped.EqualIgnoreName(nIdx) && oIdx.Name != "" && nIdx.Name != "" {
					matchedOld[oi] = true
					matchedNew[ni] = true
					renamed = append(renamed, [2]string{oIdx.Name, nIdx.Name})
					break
				}
			}
		}

		for oi, oIdx := range oldIdxs {
			if !matchedOld[oi] {
				removed = append(removed, oIdx)
			}
		}
		for ni, nIdx := range newIdxs {
			if !matchedNew[ni] {
				added = append(added, nIdx)
			}
		}

		if len(added) > 0 || len(removed) > 0 || len(renamed) > 0 {
			d.alteredIndexes[key] = struct {
				added, removed []IndexState
				renamed        [][2]string
			}{added: added, removed: removed, renamed: renamed}
		}
	}
}

func (d *MigrationAutodetector) createAlteredConstraints() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		renames := d.renamedFields[key]

		oldCons := oldMS.Options.Constraints
		newCons := newMS.Options.Constraints

		var added, removed, altered []ConstraintState
		matchedOld := make(map[int]bool)
		matchedNew := make(map[int]bool)

		for ni, nc := range newCons {
			for oi, oc := range oldCons {
				if matchedOld[oi] {
					continue
				}
				ocMapped := mapConstraintFieldNames(oc, renames)
				if ocMapped.Equal(nc) {
					matchedOld[oi] = true
					matchedNew[ni] = true
					break
				}
				// Same name and only non-DDL message/code changed -> AlterConstraint.
				if ocMapped.Name == nc.Name && ocMapped.Name != "" {
					ocCopy := ocMapped.Clone()
					ncCopy := nc.Clone()
					ocCopy.ViolationErrorCode = ""
					ocCopy.ViolationErrorMessage = ""
					ncCopy.ViolationErrorCode = ""
					ncCopy.ViolationErrorMessage = ""
					if ocCopy.Equal(ncCopy) {
						matchedOld[oi] = true
						matchedNew[ni] = true
						altered = append(altered, nc)
						break
					}
				}
			}
		}

		for oi, oc := range oldCons {
			if !matchedOld[oi] {
				removed = append(removed, oc)
			}
		}
		for ni, nc := range newCons {
			if !matchedNew[ni] {
				added = append(added, nc)
			}
		}

		if len(added) > 0 || len(removed) > 0 || len(altered) > 0 {
			d.alteredConstraints[key] = struct {
				added, removed []ConstraintState
				altered        []ConstraintState
			}{added: added, removed: removed, altered: altered}
		}
	}
}

func (d *MigrationAutodetector) generateRemovedConstraints() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		entry, ok := d.alteredConstraints[key]
		if !ok {
			continue
		}
		newMS := d.ToState.Models[key]
		for _, c := range entry.removed {
			d.addOp(key.App, &RemoveConstraint{
				ModelName: newMS.Name,
				Name:      c.Name,
			})
		}
	}
}

func (d *MigrationAutodetector) generateAddedConstraints() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		entry, ok := d.alteredConstraints[key]
		if !ok {
			continue
		}
		newMS := d.ToState.Models[key]
		for _, c := range entry.added {
			var deps []opDependency
			for _, fname := range c.Fields {
				deps = append(deps, opDependency{AppLabel: key.App, ModelName: key.Model, FieldName: fname, Type: depAlter})
			}
			d.addOp(key.App, &AddConstraint{
				ModelName:  newMS.Name,
				Constraint: c.Clone(),
			}, deps...)
		}
	}
}

func (d *MigrationAutodetector) generateAlteredConstraints() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		entry, ok := d.alteredConstraints[key]
		if !ok {
			continue
		}
		newMS := d.ToState.Models[key]
		for _, c := range entry.altered {
			d.addOp(key.App, &AlterConstraint{
				ModelName:  newMS.Name,
				Name:       c.Name,
				Constraint: c.Clone(),
			})
		}
	}
}

func (d *MigrationAutodetector) generateRemovedIndexes() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		entry, ok := d.alteredIndexes[key]
		if !ok {
			continue
		}
		newMS := d.ToState.Models[key]
		for _, idx := range entry.removed {
			d.addOp(key.App, &RemoveIndex{
				ModelName: newMS.Name,
				Name:      idx.Name,
			})
		}
	}
}

func (d *MigrationAutodetector) generateRenamedIndexes() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		entry, ok := d.alteredIndexes[key]
		if !ok {
			continue
		}
		newMS := d.ToState.Models[key]
		for _, pair := range entry.renamed {
			d.addOp(key.App, &RenameIndex{
				ModelName: newMS.Name,
				OldName:   pair[0],
				NewName:   pair[1],
			})
		}
	}
}

func (d *MigrationAutodetector) generateAddedIndexes() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		entry, ok := d.alteredIndexes[key]
		if !ok {
			continue
		}
		newMS := d.ToState.Models[key]
		for _, idx := range entry.added {
			var deps []opDependency
			for _, f := range idx.Fields {
				deps = append(deps, opDependency{AppLabel: key.App, ModelName: key.Model, FieldName: strings.TrimPrefix(f, "-"), Type: depAlter})
			}
			d.addOp(key.App, &AddIndex{
				ModelName: newMS.Name,
				Index:     idx.Clone(),
			}, deps...)
		}
	}
}

func (d *MigrationAutodetector) generateRemovedAlteredTogether() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		renames := d.renamedFields[key]
		newFields := fieldMap(newMS.Fields)

		// If old unique_together references removed fields, strip those tuples before RemoveField.
		oldUT := mapTogetherRenames(oldMS.Options.UniqueTogether, renames)
		if !togetherEqual(oldUT, newMS.Options.UniqueTogether) {
			var keptBefore []string
			var intermediate [][]string
			for _, ut := range oldUT {
				allPresent := true
				for _, fn := range ut {
					if _, ok := newFields[fn]; !ok {
						allPresent = false
						break
					}
				}
				if allPresent {
					intermediate = append(intermediate, ut)
					keptBefore = append(keptBefore, togetherKey(ut))
				}
			}
			if len(intermediate) != len(oldUT) {
				_ = keptBefore
				d.addOp(key.App, &AlterUniqueTogether{
					Name:           newMS.Name,
					UniqueTogether: intermediate,
				})
			}
		}

		oldIT := mapTogetherRenames(oldMS.Options.IndexTogether, renames)
		if !togetherEqual(oldIT, newMS.Options.IndexTogether) {
			var intermediate [][]string
			for _, it := range oldIT {
				allPresent := true
				for _, fn := range it {
					if _, ok := newFields[fn]; !ok {
						allPresent = false
						break
					}
				}
				if allPresent {
					intermediate = append(intermediate, it)
				}
			}
			if len(intermediate) != len(oldIT) {
				d.addOp(key.App, &AlterIndexTogether{
					Name:          newMS.Name,
					IndexTogether: intermediate,
				})
			}
		}
	}
}

func (d *MigrationAutodetector) generateAlteredTogether() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		renames := d.renamedFields[key]
		newFields := fieldMap(newMS.Fields)

		oldUT := filterTogetherMissingFields(mapTogetherRenames(oldMS.Options.UniqueTogether, renames), newFields)
		if !togetherEqual(oldUT, newMS.Options.UniqueTogether) {
			var deps []opDependency
			for _, ut := range newMS.Options.UniqueTogether {
				for _, fn := range ut {
					deps = append(deps, opDependency{AppLabel: key.App, ModelName: key.Model, FieldName: fn, Type: depAlter})
				}
			}
			d.addOp(key.App, &AlterUniqueTogether{
				Name:           newMS.Name,
				UniqueTogether: cloneStringSlices(newMS.Options.UniqueTogether),
			}, deps...)
		}

		oldIT := filterTogetherMissingFields(mapTogetherRenames(oldMS.Options.IndexTogether, renames), newFields)
		if !togetherEqual(oldIT, newMS.Options.IndexTogether) {
			var deps []opDependency
			for _, it := range newMS.Options.IndexTogether {
				for _, fn := range it {
					deps = append(deps, opDependency{AppLabel: key.App, ModelName: key.Model, FieldName: fn, Type: depAlter})
				}
			}
			d.addOp(key.App, &AlterIndexTogether{
				Name:          newMS.Name,
				IndexTogether: cloneStringSlices(newMS.Options.IndexTogether),
			}, deps...)
		}
	}
}

func (d *MigrationAutodetector) generateRemovedFields() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		newFields := fieldMap(newMS.Fields)
		renames := d.renamedFields[key]
		renamedOld := make(map[string]bool)
		for _, oldName := range renames {
			renamedOld[oldName] = true
		}

		for _, f := range oldMS.Fields {
			if renamedOld[f.Name] {
				continue
			}
			if _, ok := newFields[f.Name]; ok {
				continue
			}
			var deps []opDependency
			if newMS.Options.OrderWithRespectTo != "" && oldMS.Options.OrderWithRespectTo == f.Name {
				deps = append(deps, opDependency{AppLabel: key.App, ModelName: key.Model, Type: depRemoveOrderWRT})
			}
			d.addOp(key.App, &RemoveField{
				ModelName: newMS.Name,
				Name:      f.Name,
			}, deps...)
		}
	}
}

func (d *MigrationAutodetector) generateAddedFields() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		oldFields := fieldMap(oldMS.Fields)
		renames := d.renamedFields[key]

		for _, f := range newMS.Fields {
			if _, isRenamed := renames[f.Name]; isRenamed {
				continue
			}
			if _, ok := oldFields[f.Name]; ok {
				continue
			}
			op := &AddField{
				ModelName: newMS.Name,
				Name:      f.Name,
				Field:     f.Clone(),
			}
			if !f.Null && !f.HasDefault && !f.HasDBDefault && !f.PrimaryKey && !f.IsManyToMany() && !f.Generated {
				if f.AutoNowAdd {
					if ok, def := d.Questioner.AskAutoNowAddAddition(f.Name, newMS.Name); ok {
						op.Field.HasDefault = true
						op.Field.Default = def
						op.PreserveDefault = Bool(false)
					}
				} else {
					if ok, def := d.Questioner.AskNotNullAddition(f.Name, newMS.Name); ok {
						op.Field.HasDefault = true
						op.Field.Default = def
						op.PreserveDefault = Bool(false)
					}
				}
			}
			var deps []opDependency
			if f.Relation != nil {
				if tk, ok := f.ResolvedTargetKey(newMS.AppLabel, newMS.Name); ok && tk != key {
					deps = append(deps, opDependency{AppLabel: tk.App, ModelName: tk.Model, Type: depCreate})
				}
				if f.Relation.Through != "" {
					throughKey := parseModelRef(newMS.AppLabel, f.Relation.Through)
					if throughKey != key {
						deps = append(deps, opDependency{AppLabel: throughKey.App, ModelName: throughKey.Model, Type: depCreate})
					}
				}
			}
			d.addOp(key.App, op, deps...)
		}
	}
}

func (d *MigrationAutodetector) generateAlteredFields() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		oldFields := fieldMap(oldMS.Fields)
		renames := d.renamedFields[key]

		for _, nf := range newMS.Fields {
			oldName := nf.Name
			if rn, isRenamed := renames[nf.Name]; isRenamed {
				oldName = rn
			}
			of, ok := oldFields[oldName]
			if !ok {
				continue
			}

			// Normalize old field's relation target if target model was renamed, and normalize name if field was renamed.
			ofNorm := of.Clone()
			if oldName != nf.Name {
				oldAtt := ofNorm.EffectiveAttname()
				oldCol := ofNorm.EffectiveColumn()
				ofNorm.Name = nf.Name
				if ofNorm.Attname == "" || ofNorm.Attname == oldAtt {
					if ofNorm.Type == "ForeignKey" || ofNorm.Type == "OneToOneField" {
						ofNorm.Attname = nf.Name + "_id"
					} else {
						ofNorm.Attname = nf.Name
					}
				}
				if ofNorm.Column == "" || ofNorm.Column == oldCol {
					ofNorm.Column = ofNorm.Attname
				}
			}
			if ofNorm.Relation != nil {
				if tk, ok := ofNorm.ResolvedTargetKey(oldMS.AppLabel, oldMS.Name); ok {
					if renamedTarget, wasRenamed := d.renamedModelsRel[tk]; wasRenamed {
						targetMS := d.ToState.Models[renamedTarget]
						ofNorm.Relation.TargetApp = targetMS.AppLabel
						ofNorm.Relation.TargetModel = targetMS.Label()
					}
				}
			}

			if ofNorm.Equal(nf) {
				continue
			}

			op := &AlterField{
				ModelName: newMS.Name,
				Name:      nf.Name,
				Field:     nf.Clone(),
			}
			if ofNorm.Null && !nf.Null && !nf.HasDefault && !nf.HasDBDefault && !nf.IsManyToMany() {
				if ok, def := d.Questioner.AskNotNullAlteration(nf.Name, newMS.Name); ok {
					op.Field.HasDefault = true
					op.Field.Default = def
					op.PreserveDefault = Bool(false)
				}
			}
			var deps []opDependency
			if nf.Relation != nil {
				if tk, ok := nf.ResolvedTargetKey(newMS.AppLabel, newMS.Name); ok && tk != key {
					deps = append(deps, opDependency{AppLabel: tk.App, ModelName: tk.Model, Type: depCreate})
				}
			}
			d.addOp(key.App, op, deps...)
		}
	}
}

func (d *MigrationAutodetector) generateAlteredOrderWithRespectTo() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		oldOrder := oldMS.Options.OrderWithRespectTo
		if renames := d.renamedFields[key]; renames != nil {
			for newN, oldN := range renames {
				if oldOrder == oldN {
					oldOrder = newN
					break
				}
			}
		}
		if oldOrder != newMS.Options.OrderWithRespectTo {
			var deps []opDependency
			if newMS.Options.OrderWithRespectTo != "" {
				deps = append(deps, opDependency{
					AppLabel:  key.App,
					ModelName: key.Model,
					FieldName: newMS.Options.OrderWithRespectTo,
					Type:      depAlter,
				})
			}
			d.addOp(key.App, &AlterOrderWithRespectTo{
				Name:               newMS.Name,
				OrderWithRespectTo: newMS.Options.OrderWithRespectTo,
			}, deps...)
		}
	}
}

func (d *MigrationAutodetector) generateAlteredDBTable() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		_, modelRenamed := d.renamedModels[key]
		oldTable := oldMS.EffectiveDBTable()
		newTable := newMS.EffectiveDBTable()
		if modelRenamed && oldMS.Options.DBTable == "" && newMS.Options.DBTable == "" {
			// Default table rename already performed by RenameModel.
			continue
		}
		if oldTable != newTable {
			d.addOp(key.App, &AlterModelTable{
				Name:  newMS.Name,
				Table: newMS.Options.DBTable,
			})
		}
	}
}

func (d *MigrationAutodetector) sortOperations() {
	for app, ops := range d.generatedOps {
		if len(ops) <= 1 {
			continue
		}
		sorted := make([]pendingOp, 0, len(ops))
		remaining := append([]pendingOp(nil), ops...)
		for len(remaining) > 0 {
			progressed := false
			for i, cand := range remaining {
				if !hasUnmetIntraAppDep(app, cand, remaining, i) {
					sorted = append(sorted, cand)
					remaining = append(remaining[:i], remaining[i+1:]...)
					progressed = true
					break
				}
			}
			if !progressed {
				// Break unexpected tie deterministically by emitting head.
				sorted = append(sorted, remaining[0])
				remaining = remaining[1:]
			}
		}
		d.generatedOps[app] = sorted
	}
}

func hasUnmetIntraAppDep(app string, cand pendingOp, remaining []pendingOp, candIdx int) bool {
	for _, dep := range cand.deps {
		if dep.AppLabel != app {
			continue
		}
		for j, other := range remaining {
			if j == candIdx {
				continue
			}
			if opSatisfiesDep(app, other.op, dep) {
				return true
			}
		}
	}
	return false
}

func opSatisfiesDep(app string, op Operation, dep opDependency) bool {
	if dep.AppLabel != app {
		return false
	}
	switch o := op.(type) {
	case *CreateModel:
		return dep.Type == depCreate && strings.EqualFold(o.Name, dep.ModelName)
	case *DeleteModel:
		return dep.Type == depRemove && strings.EqualFold(o.Name, dep.ModelName)
	case *RenameModel:
		return dep.Type == depCreate && strings.EqualFold(o.NewName, dep.ModelName)
	case *AddField:
		return (dep.Type == depCreate || dep.Type == depAlter) &&
			strings.EqualFold(o.ModelName, dep.ModelName) &&
			(dep.FieldName == "" || o.Name == dep.FieldName)
	case *RemoveField:
		return dep.Type == depRemove &&
			strings.EqualFold(o.ModelName, dep.ModelName) &&
			(dep.FieldName == "" || o.Name == dep.FieldName)
	case *AlterField:
		return dep.Type == depAlter &&
			strings.EqualFold(o.ModelName, dep.ModelName) &&
			(dep.FieldName == "" || o.Name == dep.FieldName)
	case *RenameField:
		return dep.Type == depAlter &&
			strings.EqualFold(o.ModelName, dep.ModelName) &&
			(dep.FieldName == "" || o.NewName == dep.FieldName)
	case *AlterOrderWithRespectTo:
		return dep.Type == depRemoveOrderWRT && strings.EqualFold(o.Name, dep.ModelName)
	}
	return false
}

func (d *MigrationAutodetector) buildMigrationList() {
	appQueues := make(map[string][]pendingOp)
	apps := make([]string, 0, len(d.generatedOps))
	for app, ops := range d.generatedOps {
		if len(ops) > 0 {
			appQueues[app] = append([]pendingOp(nil), ops...)
			apps = append(apps, app)
		}
	}
	sort.Strings(apps)

	appMigs := make(map[string][]*Migration, len(apps))
	completed := make(map[string][]Operation)

	hasUnmetCrossAppDep := func(app string, pop pendingOp) (MigrationKey, bool) {
		for _, dep := range pop.deps {
			if dep.AppLabel == app {
				continue
			}
			// Check if dep is still in another app's queue.
			for _, otherPop := range appQueues[dep.AppLabel] {
				if opSatisfiesDep(dep.AppLabel, otherPop.op, dep) {
					// Return the latest migration produced so far for dep.AppLabel.
					migs := appMigs[dep.AppLabel]
					if len(migs) > 0 {
						return migs[len(migs)-1].Key(), true
					}
					return MigrationKey{App: dep.AppLabel, Name: "__pending__"}, true
				}
			}
		}
		return MigrationKey{}, false
	}

	findExternalDepKeys := func(app string, pop pendingOp) []MigrationKey {
		var keys []MigrationKey
		for _, dep := range pop.deps {
			if dep.AppLabel == app {
				continue
			}
			migs := appMigs[dep.AppLabel]
			if len(migs) > 0 {
				keys = append(keys, migs[len(migs)-1].Key())
			} else if _, existed := d.existingApps[dep.AppLabel]; existed {
				keys = append(keys, MigrationKey{App: dep.AppLabel, Name: "__first__"})
			}
		}
		return keys
	}

	numOps := func() int {
		total := 0
		for _, q := range appQueues {
			total += len(q)
		}
		return total
	}

	for numOps() > 0 {
		progressed := false
		for _, app := range apps {
			queue := appQueues[app]
			if len(queue) == 0 {
				continue
			}
			var chunk []Operation
			var chunkExtDeps []MigrationKey
			for len(queue) > 0 {
				pop := queue[0]
				if _, blocked := hasUnmetCrossAppDep(app, pop); blocked {
					break
				}
				chunk = append(chunk, pop.op)
				chunkExtDeps = append(chunkExtDeps, findExternalDepKeys(app, pop)...)
				queue = queue[1:]
			}
			if len(chunk) > 0 {
				appQueues[app] = queue
				progressed = true
				idx := len(appMigs[app]) + 1
				migName := fmt.Sprintf("auto_%04d", idx)
				mig := NewMigration(app, migName, chunk...)
				if len(appMigs[app]) > 0 {
					mig.Dependencies = append(mig.Dependencies, appMigs[app][len(appMigs[app])-1].Key())
				}
				mig.Dependencies = dedupKeys(append(mig.Dependencies, chunkExtDeps...))
				appMigs[app] = append(appMigs[app], mig)
				completed[app] = append(completed[app], chunk...)
			}
		}
		if !progressed {
			// Break cross-app cycle by emitting the first blocked app's head operation.
			for _, app := range apps {
				if len(appQueues[app]) == 0 {
					continue
				}
				pop := appQueues[app][0]
				appQueues[app] = appQueues[app][1:]
				idx := len(appMigs[app]) + 1
				mig := NewMigration(app, fmt.Sprintf("auto_%04d", idx), pop.op)
				if len(appMigs[app]) > 0 {
					mig.Dependencies = append(mig.Dependencies, appMigs[app][len(appMigs[app])-1].Key())
				}
				appMigs[app] = append(appMigs[app], mig)
				break
			}
		}
	}

	d.migrations = appMigs
}

func (d *MigrationAutodetector) optimizeMigrations() {
	opt := NewMigrationOptimizer()
	for app, migs := range d.migrations {
		for _, m := range migs {
			m.Operations = opt.Optimize(m.Operations, app)
		}
	}
}

func (d *MigrationAutodetector) arrangeForGraph(graph *MigrationGraph, migrationName string) {
	leaves := make(map[string]MigrationKey)
	if graph != nil {
		for _, leaf := range graph.LeafNodes("") {
			leaves[leaf.App] = leaf
		}
	}

	nameMap := make(map[MigrationKey]MigrationKey)
	apps := make([]string, 0, len(d.migrations))
	for app := range d.migrations {
		apps = append(apps, app)
	}
	sort.Strings(apps)

	for _, app := range apps {
		migs := d.migrations[app]
		nextNum := 1
		if leaf, ok := leaves[app]; ok {
			nextNum = parseMigrationNumber(leaf.Name) + 1
		}
		for i, m := range migs {
			oldKey := m.Key()
			var name string
			if i == 0 && nextNum == 1 && migrationName == "" {
				name = "0001_initial"
				m.Initial = Bool(true)
			} else if migrationName != "" && len(migs) == 1 {
				name = fmt.Sprintf("%04d_%s", nextNum+i, sanitizeNamePart(migrationName))
			} else {
				name = fmt.Sprintf("%04d_%s", nextNum+i, suggestMigrationName(m.Operations))
			}
			m.Name = name
			nameMap[oldKey] = m.Key()

			if i == 0 {
				if leaf, ok := leaves[app]; ok {
					m.Dependencies = dedupKeys(append([]MigrationKey{leaf}, m.Dependencies...))
				}
			}
		}
	}

	// Remap temporary dependency names (e.g. auto_0001 or __first__) to real migration names.
	for _, app := range apps {
		for _, m := range d.migrations[app] {
			var remapped []MigrationKey
			for _, dep := range m.Dependencies {
				if mapped, ok := nameMap[dep]; ok {
					remapped = append(remapped, mapped)
				} else if dep.Name == "__first__" {
					if leaf, ok := leaves[dep.App]; ok {
						remapped = append(remapped, leaf)
					} else if len(d.migrations[dep.App]) > 0 {
						remapped = append(remapped, d.migrations[dep.App][0].Key())
					}
				} else {
					remapped = append(remapped, dep)
				}
			}
			m.Dependencies = dedupKeys(remapped)
		}
	}
}

func parseMigrationNumber(name string) int {
	n := 0
	digits := 0
	for i := 0; i < len(name); i++ {
		if name[i] >= '0' && name[i] <= '9' {
			n = n*10 + int(name[i]-'0')
			digits++
		} else {
			break
		}
	}
	if digits == 0 {
		return 0
	}
	return n
}

func suggestMigrationName(ops []Operation) string {
	var parts []string
	for _, op := range ops {
		frag := op.MigrationNameFragment()
		if frag != "" {
			parts = append(parts, frag)
		}
		if len(parts) >= 4 {
			break
		}
	}
	if len(parts) == 0 {
		return "auto"
	}
	joined := strings.Join(parts, "_")
	if len(joined) > 50 {
		joined = joined[:50]
	}
	return sanitizeNamePart(joined)
}

func sanitizeNamePart(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' {
			sb.WriteByte(c)
		} else {
			sb.WriteByte('_')
		}
	}
	out := strings.Trim(sb.String(), "_")
	if out == "" {
		return "auto"
	}
	return out
}

// --- Autodetector Helpers ---

func sortedKeys(set map[ModelKey]struct{}) []ModelKey {
	keys := make([]ModelKey, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].App != keys[j].App {
			return keys[i].App < keys[j].App
		}
		return keys[i].Model < keys[j].Model
	})
	return keys
}

func sortedKeyDiff(a, b map[ModelKey]struct{}) []ModelKey {
	var diff []ModelKey
	for k := range a {
		if _, ok := b[k]; !ok {
			diff = append(diff, k)
		}
	}
	sort.Slice(diff, func(i, j int) bool {
		if diff[i].App != diff[j].App {
			return diff[i].App < diff[j].App
		}
		return diff[i].Model < diff[j].Model
	})
	return diff
}

func fieldMap(fields []FieldState) map[string]FieldState {
	m := make(map[string]FieldState, len(fields))
	for _, f := range fields {
		m[f.Name] = f
	}
	return m
}

func indexReferencesAny(idx IndexState, names map[string]struct{}) bool {
	for _, f := range idx.Fields {
		if _, ok := names[strings.TrimPrefix(f, "-")]; ok {
			return true
		}
	}
	for _, c := range idx.Columns {
		if _, ok := names[c]; ok {
			return true
		}
	}
	for _, inc := range idx.Include {
		if _, ok := names[inc]; ok {
			return true
		}
	}
	return false
}

func constraintReferencesAny(c ConstraintState, names map[string]struct{}) bool {
	for _, f := range c.Fields {
		if _, ok := names[f]; ok {
			return true
		}
	}
	for _, col := range c.Columns {
		if _, ok := names[col]; ok {
			return true
		}
	}
	for _, inc := range c.Include {
		if _, ok := names[inc]; ok {
			return true
		}
	}
	return false
}

func mapIndexFieldNames(idx IndexState, renames map[string]string) IndexState {
	if len(renames) == 0 {
		return idx
	}
	rev := make(map[string]string, len(renames))
	for newN, oldN := range renames {
		rev[oldN] = newN
	}
	cp := idx.Clone()
	for i, f := range cp.Fields {
		desc := strings.HasPrefix(f, "-")
		base := strings.TrimPrefix(f, "-")
		if nn, ok := rev[base]; ok {
			if desc {
				cp.Fields[i] = "-" + nn
			} else {
				cp.Fields[i] = nn
			}
		}
	}
	return cp
}

func mapConstraintFieldNames(c ConstraintState, renames map[string]string) ConstraintState {
	if len(renames) == 0 {
		return c
	}
	rev := make(map[string]string, len(renames))
	for newN, oldN := range renames {
		rev[oldN] = newN
	}
	cp := c.Clone()
	for i, f := range cp.Fields {
		if nn, ok := rev[f]; ok {
			cp.Fields[i] = nn
		}
	}
	return cp
}

func mapTogetherRenames(groups [][]string, renames map[string]string) [][]string {
	if len(groups) == 0 || len(renames) == 0 {
		return cloneStringSlices(groups)
	}
	rev := make(map[string]string, len(renames))
	for newN, oldN := range renames {
		rev[oldN] = newN
	}
	out := make([][]string, len(groups))
	for i, g := range groups {
		out[i] = make([]string, len(g))
		for j, fn := range g {
			if nn, ok := rev[fn]; ok {
				out[i][j] = nn
			} else {
				out[i][j] = fn
			}
		}
	}
	return out
}

func filterTogetherMissingFields(groups [][]string, present map[string]FieldState) [][]string {
	var out [][]string
	for _, g := range groups {
		okAll := true
		for _, fn := range g {
			if _, ok := present[fn]; !ok {
				okAll = false
				break
			}
		}
		if okAll {
			out = append(out, append([]string(nil), g...))
		}
	}
	return out
}

func togetherEqual(a, b [][]string) bool {
	sa := canonicalTogetherList(a)
	sb := canonicalTogetherList(b)
	return reflect.DeepEqual(sa, sb)
}

func canonicalTogetherList(groups [][]string) []string {
	keys := make([]string, 0, len(groups))
	seen := make(map[string]struct{}, len(groups))
	for _, g := range groups {
		if len(g) == 0 {
			continue
		}
		k := togetherKey(g)
		if _, ok := seen[k]; !ok {
			seen[k] = struct{}{}
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

func dedupKeys(keys []MigrationKey) []MigrationKey {
	if len(keys) == 0 {
		return nil
	}
	seen := make(map[MigrationKey]struct{}, len(keys))
	out := make([]MigrationKey, 0, len(keys))
	for _, k := range keys {
		if _, ok := seen[k]; !ok {
			seen[k] = struct{}{}
			out = append(out, k)
		}
	}
	return out
}
