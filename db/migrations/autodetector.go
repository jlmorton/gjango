package migrations

import (
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strconv"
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

// InitialQuestioner is an optional Questioner extension matching Django's ask_initial().
type InitialQuestioner interface {
	AskInitial(appLabel string) bool
}

// UniqueCallableDefaultQuestioner is an optional Questioner extension matching Django's
// ask_unique_callable_default_addition().
type UniqueCallableDefaultQuestioner interface {
	AskUniqueCallableDefaultAddition(fieldName, modelName string)
}

// SilentQuestioner is a configurable non-interactive Questioner.
type SilentQuestioner struct {
	AutoRename      bool
	AutoRenameModel bool
	HasDefault      bool
	DefaultValue    any
	AskInitialVal   *bool // nil defaults to true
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
func (q SilentQuestioner) AskInitial(string) bool {
	if q.AskInitialVal == nil {
		return true
	}
	return *q.AskInitialVal
}

// CallbackQuestioner delegates Questioner hooks to optional user-provided callbacks.
type CallbackQuestioner struct {
	OnRename                        func(modelName, oldName, newName string, field *FieldState) bool
	OnRenameModel                   func(oldModel, newModel *ModelState) bool
	OnNotNullAddition               func(fieldName, modelName string) (bool, any)
	OnNotNullAlteration             func(fieldName, modelName string) (bool, any)
	OnAutoNowAddAddition            func(fieldName, modelName string) (bool, any)
	OnAskInitial                    func(appLabel string) bool
	OnUniqueCallableDefaultAddition func(fieldName, modelName string)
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
func (q CallbackQuestioner) AskInitial(appLabel string) bool {
	if q.OnAskInitial != nil {
		return q.OnAskInitial(appLabel)
	}
	return true
}
func (q CallbackQuestioner) AskUniqueCallableDefaultAddition(fieldName, modelName string) {
	if q.OnUniqueCallableDefaultAddition != nil {
		q.OnUniqueCallableDefaultAddition(fieldName, modelName)
	}
}

// AutodetectOption configures MigrationAutodetector.Changes / DetectChanges.
type AutodetectOption func(*autodetectConfig)

type autodetectConfig struct {
	trimToApps        map[string]struct{}
	convertApps       map[string]struct{}
	migrationName     string
	swappableSettings map[string]string
}

// WithTrimToApps limits returned changes to the specified app labels (and their dependencies).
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

// WithAuthUserModel sets the swappable AUTH_USER_MODEL target (default "auth.User").
func WithAuthUserModel(target string) AutodetectOption {
	return func(c *autodetectConfig) {
		if c.swappableSettings == nil {
			c.swappableSettings = make(map[string]string)
		}
		c.swappableSettings["AUTH_USER_MODEL"] = target
	}
}

// WithSwappableSettings merges swappable setting -> "app.Model" mappings into the autodetector.
func WithSwappableSettings(settings map[string]string) AutodetectOption {
	return func(c *autodetectConfig) {
		if c.swappableSettings == nil {
			c.swappableSettings = make(map[string]string)
		}
		for k, v := range settings {
			c.swappableSettings[k] = v
		}
	}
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
	FromState         *ProjectState
	ToState           *ProjectState
	Questioner        Questioner
	SwappableSettings map[string]string

	existingApps       map[string]struct{}
	oldModelKeys       map[ModelKey]struct{}
	oldProxyKeys       map[ModelKey]struct{}
	oldUnmanagedKeys   map[ModelKey]struct{}
	newModelKeys       map[ModelKey]struct{}
	newProxyKeys       map[ModelKey]struct{}
	newUnmanagedKeys   map[ModelKey]struct{}
	keptModelKeys      map[ModelKey]struct{}
	keptProxyKeys      map[ModelKey]struct{}
	keptUnmanagedKeys  map[ModelKey]struct{}
	oldFieldKeys       map[fieldKey]struct{}
	newFieldKeys       map[fieldKey]struct{}
	renamedModels      map[ModelKey]string   // newKey -> oldModelLower
	renamedModelsRel   map[ModelKey]ModelKey // oldKey -> newKey
	renamedFields      map[fieldKey]string   // (app, modelLower, newFieldName) -> oldFieldName
	renamedOps         []renamedFieldEntry
	throughUsers       map[ModelKey]fieldKey
	alteredIndexes     map[ModelKey]alteredIndexesEntry
	alteredConstraints map[ModelKey]alteredConstraintsEntry
	renamedITValues    map[ModelKey][][]string
	generatedOps       map[string][]pendingOp
	migrations         map[string][]*Migration
}

type fieldKey struct {
	App   string
	Model string // lowercase
	Field string
}

type renamedFieldEntry struct {
	remApp, remModel, remDBCol, remField string
	app, model, field                    string
	newField                             FieldState
}

type alteredIndexesEntry struct {
	added, removed []IndexState
	renamed        []renamedIndexEntry
}

type renamedIndexEntry struct {
	oldName   string
	newName   string
	oldFields []string
}

type alteredConstraintsEntry struct {
	added, removed, altered []ConstraintState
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
		FromState:         fromState,
		ToState:           toState,
		Questioner:        questioner,
		SwappableSettings: map[string]string{"AUTH_USER_MODEL": "auth.User"},
		existingApps:      existing,
	}
}

// SetAuthUserModel sets the AUTH_USER_MODEL swappable target for this autodetector.
func (d *MigrationAutodetector) SetAuthUserModel(target string) {
	if d.SwappableSettings == nil {
		d.SwappableSettings = make(map[string]string)
	}
	d.SwappableSettings["AUTH_USER_MODEL"] = target
}

func (d *MigrationAutodetector) askInitial(appLabel string) bool {
	if iq, ok := d.Questioner.(InitialQuestioner); ok {
		return iq.AskInitial(appLabel)
	}
	return true
}

func (d *MigrationAutodetector) askUniqueCallableDefault(fieldName, modelName string) {
	if uq, ok := d.Questioner.(UniqueCallableDefaultQuestioner); ok {
		uq.AskUniqueCallableDefaultAddition(fieldName, modelName)
	}
}

// Changes computes named, dependency-arranged per-app Migrations transforming FromState into ToState.
func (d *MigrationAutodetector) Changes(graph *MigrationGraph, opts ...AutodetectOption) (map[string][]*Migration, error) {
	var cfg autodetectConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	for k, v := range cfg.swappableSettings {
		if d.SwappableSettings == nil {
			d.SwappableSettings = make(map[string]string)
		}
		d.SwappableSettings[k] = v
	}

	changes, err := d.detectChanges(cfg.convertApps, graph)
	if err != nil {
		return nil, err
	}
	changes = d.ArrangeForGraph(changes, graph, cfg.migrationName)
	if len(cfg.trimToApps) > 0 {
		apps := make([]string, 0, len(cfg.trimToApps))
		for app := range cfg.trimToApps {
			apps = append(apps, app)
		}
		changes = d.TrimToApps(changes, apps...)
	}
	return changes, nil
}

// DetectChanges runs change detection without arranging names for a graph (producing auto_1, auto_2, ...),
// matching Django's MigrationAutodetector._detect_changes().
func (d *MigrationAutodetector) DetectChanges(graph *MigrationGraph, opts ...AutodetectOption) (map[string][]*Migration, error) {
	var cfg autodetectConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	for k, v := range cfg.swappableSettings {
		if d.SwappableSettings == nil {
			d.SwappableSettings = make(map[string]string)
		}
		d.SwappableSettings[k] = v
	}
	return d.detectChanges(cfg.convertApps, graph)
}

func (d *MigrationAutodetector) addOp(appLabel string, op Operation, deps ...opDependency) {
	d.generatedOps[appLabel] = append(d.generatedOps[appLabel], pendingOp{
		op:   op,
		deps: deps,
	})
}

func (d *MigrationAutodetector) addOpBeginning(appLabel string, op Operation, deps ...opDependency) {
	p := pendingOp{op: op, deps: deps}
	d.generatedOps[appLabel] = append([]pendingOp{p}, d.generatedOps[appLabel]...)
}

func (d *MigrationAutodetector) detectChanges(convertApps map[string]struct{}, graph *MigrationGraph) (map[string][]*Migration, error) {
	d.generatedOps = make(map[string][]pendingOp)
	d.renamedModels = make(map[ModelKey]string)
	d.renamedModelsRel = make(map[ModelKey]ModelKey)
	d.renamedFields = make(map[fieldKey]string)
	d.renamedOps = nil
	d.throughUsers = make(map[ModelKey]fieldKey)
	d.alteredIndexes = make(map[ModelKey]alteredIndexesEntry)
	d.alteredConstraints = make(map[ModelKey]alteredConstraintsEntry)
	d.renamedITValues = make(map[ModelKey][][]string)
	d.migrations = make(map[string][]*Migration)

	d.oldModelKeys = make(map[ModelKey]struct{})
	d.oldProxyKeys = make(map[ModelKey]struct{})
	d.oldUnmanagedKeys = make(map[ModelKey]struct{})
	d.newModelKeys = make(map[ModelKey]struct{})
	d.newProxyKeys = make(map[ModelKey]struct{})
	d.newUnmanagedKeys = make(map[ModelKey]struct{})

	for k, ms := range d.FromState.Models {
		if ms.Options.Abstract {
			continue
		}
		if !ms.Options.IsManaged() {
			d.oldUnmanagedKeys[k] = struct{}{}
		} else if _, isReal := d.FromState.RealApps[k.App]; !isReal {
			if ms.Options.Proxy {
				d.oldProxyKeys[k] = struct{}{}
			} else {
				d.oldModelKeys[k] = struct{}{}
			}
		}
	}

	for k, ms := range d.ToState.Models {
		if ms.Options.Abstract {
			continue
		}
		if !ms.Options.IsManaged() {
			d.newUnmanagedKeys[k] = struct{}{}
		} else {
			_, isReal := d.FromState.RealApps[k.App]
			_, convert := convertApps[k.App]
			if !isReal || convert {
				if ms.Options.Proxy {
					d.newProxyKeys[k] = struct{}{}
				} else {
					d.newModelKeys[k] = struct{}{}
				}
			}
		}
	}

	// Ensure relation caches are fresh.
	d.FromState.ClearAppsCache()
	d.ToState.ClearAppsCache()

	d.generateRenamedModels()
	d.prepareFieldLists()
	d.generateThroughModelMap()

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
	if err := d.buildMigrationList(graph); err != nil {
		return nil, err
	}
	d.optimizeMigrations()
	return d.migrations, nil
}

func (d *MigrationAutodetector) prepareFieldLists() {
	d.keptModelKeys = keyIntersection(d.oldModelKeys, d.newModelKeys)
	d.keptProxyKeys = keyIntersection(d.oldProxyKeys, d.newProxyKeys)
	d.keptUnmanagedKeys = keyIntersection(d.oldUnmanagedKeys, d.newUnmanagedKeys)

	d.oldFieldKeys = make(map[fieldKey]struct{})
	for k := range d.keptModelKeys {
		oldMS := d.oldModelFor(k)
		for _, f := range oldMS.Fields {
			d.oldFieldKeys[fieldKey{App: k.App, Model: k.Model, Field: f.Name}] = struct{}{}
		}
	}
	d.newFieldKeys = make(map[fieldKey]struct{})
	for k := range d.keptModelKeys {
		newMS := d.ToState.Models[k]
		for _, f := range newMS.Fields {
			d.newFieldKeys[fieldKey{App: k.App, Model: k.Model, Field: f.Name}] = struct{}{}
		}
	}
}

func (d *MigrationAutodetector) generateThroughModelMap() {
	for _, key := range sortedKeys(d.oldModelKeys) {
		oldMS := d.oldModelFor(key)
		for _, f := range oldMS.Fields {
			if f.Relation != nil && f.Relation.Through != "" {
				throughKey := parseModelRef(key.App, f.Relation.Through)
				d.throughUsers[throughKey] = fieldKey{
					App:   key.App,
					Model: oldMS.NameLower,
					Field: f.Name,
				}
			}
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

func (d *MigrationAutodetector) isSwappableModel(key ModelKey) bool {
	ms, ok := d.ToState.Models[key]
	if !ok {
		return false
	}
	if ms.Options.Swapped != "" {
		return true
	}
	for _, b := range ms.Bases {
		if strings.Contains(b, "AbstractUser") || strings.Contains(b, "AbstractBaseUser") {
			return true
		}
	}
	if authModel, ok := d.SwappableSettings["AUTH_USER_MODEL"]; ok && authModel != "" {
		if strings.EqualFold(authModel, key.App+"."+key.Model) {
			return true
		}
	}
	return false
}

func (d *MigrationAutodetector) swappableSettingFor(f FieldState, targetKey ModelKey) string {
	if f.SwappableSetting != "" {
		return f.SwappableSetting
	}
	if f.Relation != nil && !f.Relation.HasSwappable() {
		return ""
	}
	if len(d.SwappableSettings) == 0 {
		return ""
	}
	keys := sortedMapKeysString(d.SwappableSettings)
	for _, settingName := range keys {
		target := strings.TrimSpace(d.SwappableSettings[settingName])
		if target == "" {
			continue
		}
		if strings.EqualFold(target, targetKey.App+"."+targetKey.Model) {
			return settingName
		}
	}
	return ""
}

func (d *MigrationAutodetector) resolveDependency(dep opDependency) (opDependency, bool) {
	if dep.AppLabel != "__setting__" {
		return dep, false
	}
	target := d.SwappableSettings[dep.ModelName]
	if target == "" && dep.ModelName == "AUTH_USER_MODEL" {
		target = "auth.User"
	}
	parts := strings.SplitN(target, ".", 2)
	if len(parts) != 2 {
		return dep, true
	}
	return opDependency{
		AppLabel:  parts[0],
		ModelName: strings.ToLower(parts[1]),
		FieldName: dep.FieldName,
		Type:      dep.Type,
	}, true
}

func (d *MigrationAutodetector) dependenciesForForeignKey(appLabel, modelName string, f FieldState, state *ProjectState) []opDependency {
	var tk ModelKey
	var ok bool
	if f.Relation != nil && f.Relation.TargetModel != "" {
		tk, ok = f.ResolvedTargetKey(appLabel, modelName)
	} else if state != nil {
		// Look up target via reverse relations if TargetModel wasn't explicitly set.
		for targetKey, bySrc := range state.Relations() {
			if byField, exists := bySrc[NewModelKey(appLabel, modelName)]; exists {
				if _, found := byField[f.Name]; found {
					tk = targetKey
					ok = true
					break
				}
			}
		}
	}
	var deps []opDependency
	if ok {
		if settingName := d.swappableSettingFor(f, tk); settingName != "" {
			deps = append(deps, opDependency{
				AppLabel:  "__setting__",
				ModelName: settingName,
				Type:      depCreate,
			})
		} else {
			deps = append(deps, opDependency{
				AppLabel:  tk.App,
				ModelName: tk.Model,
				Type:      depCreate,
			})
		}
	}
	if f.Relation != nil && f.Relation.Through != "" {
		throughKey := parseModelRef(appLabel, f.Relation.Through)
		deps = append(deps, opDependency{
			AppLabel:  throughKey.App,
			ModelName: throughKey.Model,
			Type:      depCreate,
		})
	}
	return deps
}

func (d *MigrationAutodetector) dependenciesForGeneratedField(f FieldState) []opDependency {
	refList := f.ReferencedBaseFields()
	if len(refList) == 0 {
		return nil
	}
	refs := make(map[string]struct{}, len(refList))
	for _, r := range refList {
		refs[strings.ToLower(r)] = struct{}{}
	}
	var deps []opDependency
	for _, fk := range sortedFieldKeyDiff(d.newFieldKeys, d.oldFieldKeys) {
		ms := d.ToState.Models[ModelKey{App: fk.App, Model: fk.Model}]
		if ms == nil {
			continue
		}
		af, ok := ms.GetField(fk.Field)
		if !ok {
			continue
		}
		_, refName := refs[strings.ToLower(af.Name)]
		_, refAtt := refs[strings.ToLower(af.EffectiveAttname())]
		_, refCol := refs[strings.ToLower(af.EffectiveColumn())]
		if (af.Relation != nil && af.Relation.TargetModel != "") || refName || refAtt || refCol {
			deps = append(deps, opDependency{
				AppLabel:  fk.App,
				ModelName: fk.Model,
				FieldName: af.Name,
				Type:      depCreate,
			})
		}
	}
	return deps
}

func (d *MigrationAutodetector) dependenciesForModel(key ModelKey) []opDependency {
	ms := d.ToState.Models[key]
	if ms == nil {
		return nil
	}
	var deps []opDependency
	for _, f := range ms.Fields {
		if f.IsRelation() {
			deps = append(deps, d.dependenciesForForeignKey(ms.AppLabel, ms.Name, f, d.ToState)...)
		}
	}
	return deps
}

func (d *MigrationAutodetector) generateRenamedModels() {
	added := sortedKeyDiff(d.newModelKeys, d.oldModelKeys)

	for _, newKey := range added {
		newMS := d.ToState.Models[newKey]
		newSig := d.relationAgnosticFieldSig(newMS)
		removed := sortedKeyDiff(d.oldModelKeys, d.newModelKeys)
		for _, oldKey := range removed {
			if oldKey.App != newKey.App {
				continue
			}
			oldMS := d.FromState.Models[oldKey]
			if reflect.DeepEqual(newSig, d.relationAgnosticFieldSig(oldMS)) {
				if d.Questioner.AskRenameModel(oldMS, newMS) {
					var deps []opDependency
					for _, f := range newMS.Fields {
						if f.IsRelation() {
							deps = append(deps, d.dependenciesForForeignKey(newMS.AppLabel, newMS.Name, f, d.ToState)...)
						}
					}
					for otherKey := range d.ToState.Relations()[newKey] {
						deps = append(deps, opDependency{
							AppLabel:  otherKey.App,
							ModelName: otherKey.Model,
							Type:      depCreate,
						})
					}
					d.addOp(newKey.App, &RenameModel{
						OldName: oldMS.Name,
						NewName: newMS.Name,
					}, dedupOpDeps(deps)...)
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
	newAll := keyUnion(d.newModelKeys, d.newUnmanagedKeys)
	deletedManaged := sortedKeyDiff(d.oldModelKeys, newAll)
	deletedUnmanaged := sortedKeyDiff(d.oldUnmanagedKeys, newAll)
	allDeleted := append(deletedManaged, deletedUnmanaged...)

	rels := d.FromState.Relations()
	for _, key := range allDeleted {
		oldMS := d.FromState.Models[key]
		var relatedFields []FieldState
		for _, f := range oldMS.Fields {
			if f.Relation != nil && (f.Relation.TargetModel != "" || f.Relation.Through != "") {
				relatedFields = append(relatedFields, f)
			}
		}
		sort.Slice(relatedFields, func(i, j int) bool {
			return relatedFields[i].Name < relatedFields[j].Name
		})

		if len(oldMS.Options.UniqueTogether) > 0 {
			d.addOp(key.App, &AlterUniqueTogether{
				Name:           key.Model,
				UniqueTogether: nil,
			})
		}
		for _, rf := range relatedFields {
			d.addOp(key.App, &RemoveField{
				ModelName: key.Model,
				Name:      rf.Name,
			})
		}

		var deps []opDependency
		for otherKey, byField := range rels[key] {
			for fname, f := range byField {
				deps = append(deps, opDependency{
					AppLabel:  otherKey.App,
					ModelName: otherKey.Model,
					FieldName: fname,
					Type:      depRemove,
				})
				if !f.IsManyToMany() {
					deps = append(deps, opDependency{
						AppLabel:  otherKey.App,
						ModelName: otherKey.Model,
						FieldName: fname,
						Type:      depAlter,
					})
				}
			}
		}
		for _, rf := range relatedFields {
			deps = append(deps, opDependency{
				AppLabel:  key.App,
				ModelName: key.Model,
				FieldName: rf.Name,
				Type:      depRemove,
			})
		}
		if tu, ok := d.throughUsers[key]; ok {
			deps = append(deps, opDependency{
				AppLabel:  tu.App,
				ModelName: tu.Model,
				FieldName: tu.Field,
				Type:      depRemove,
			})
		}
		d.addOp(key.App, &DeleteModel{Name: oldMS.Name}, dedupOpDeps(deps)...)
	}
}

func (d *MigrationAutodetector) generateCreatedModels() {
	oldAll := keyUnion(d.oldModelKeys, d.oldUnmanagedKeys)
	addedManaged := sortedKeyDiff(d.newModelKeys, oldAll)
	addedUnmanaged := sortedKeyDiff(d.newUnmanagedKeys, oldAll)

	sortSwappableReverse := func(keys []ModelKey) {
		sort.Slice(keys, func(i, j int) bool {
			ki := d.swappableSortKey(keys[i])
			kj := d.swappableSortKey(keys[j])
			if ki[0] != kj[0] {
				return ki[0] > kj[0]
			}
			return ki[1] > kj[1]
		})
	}
	sortSwappableReverse(addedManaged)
	sortSwappableReverse(addedUnmanaged)
	allAdded := append(addedManaged, addedUnmanaged...)

	for _, key := range allAdded {
		ms := d.ToState.Models[key]
		relatedFields := make(map[string]FieldState)
		var primaryKeyRel string
		var primaryKeyField FieldState
		for _, f := range ms.Fields {
			if f.Relation != nil {
				if f.Relation.TargetModel != "" {
					if f.PrimaryKey {
						primaryKeyRel = f.Relation.TargetModel
						primaryKeyField = f
					} else if !f.Relation.ParentLink {
						relatedFields[f.Name] = f
					}
				}
				if f.Relation.Through != "" {
					relatedFields[f.Name] = f
				}
			}
		}

		opts := ms.Options.Clone()
		indexes := opts.Indexes
		constraints := opts.Constraints
		uniqueTogether := opts.UniqueTogether
		orderWithRespectTo := opts.OrderWithRespectTo
		opts.Indexes = nil
		opts.Constraints = nil
		opts.UniqueTogether = nil
		opts.OrderWithRespectTo = ""

		deps := []opDependency{
			{AppLabel: key.App, ModelName: key.Model, Type: depRemove},
		}
		for _, base := range ms.Bases {
			if base == "" || base == "models.Model" || !strings.Contains(base, ".") {
				continue
			}
			bk := parseModelRef(ms.AppLabel, base)
			if bk != key {
				deps = append(deps, opDependency{AppLabel: bk.App, ModelName: bk.Model, Type: depCreate})
				oldBase := d.FromState.Models[bk]
				newBase := d.ToState.Models[bk]
				if oldBase != nil && newBase != nil {
					newBaseFields := fieldMap(newBase.Fields)
					curFields := fieldMap(ms.Fields)
					for _, obf := range oldBase.Fields {
						if _, stillOnBase := newBaseFields[obf.Name]; !stillOnBase {
							if _, onChild := curFields[obf.Name]; onChild {
								deps = append(deps, opDependency{
									AppLabel:  bk.App,
									ModelName: bk.Model,
									FieldName: obf.Name,
									Type:      depRemove,
								})
							}
						}
					}
				}
			}
		}
		if primaryKeyRel != "" {
			deps = append(deps, d.dependenciesForForeignKey(ms.AppLabel, ms.Name, primaryKeyField, d.ToState)...)
		}

		var inlineFields []FieldState
		for _, f := range ms.Fields {
			if _, isRel := relatedFields[f.Name]; !isRel {
				inlineFields = append(inlineFields, f.Clone())
			}
		}

		d.addOpBeginning(key.App, &CreateModel{
			Name:     ms.Name,
			Fields:   inlineFields,
			Options:  opts,
			Bases:    append([]string(nil), ms.Bases...),
			Managers: append([]string(nil), ms.Managers...),
		}, dedupOpDeps(deps)...)

		if !ms.Options.IsManaged() {
			continue
		}

		relNames := make([]string, 0, len(relatedFields))
		for rn := range relatedFields {
			relNames = append(relNames, rn)
		}
		sort.Strings(relNames)

		for _, rn := range relNames {
			rf := relatedFields[rn]
			fDeps := d.dependenciesForForeignKey(ms.AppLabel, ms.Name, rf, d.ToState)
			fDeps = append(fDeps, opDependency{AppLabel: key.App, ModelName: key.Model, Type: depCreate})
			d.addOp(key.App, &AddField{
				ModelName: key.Model,
				Name:      rn,
				Field:     rf.Clone(),
			}, dedupOpDeps(fDeps)...)
		}

		if orderWithRespectTo != "" {
			d.addOp(key.App, &AlterOrderWithRespectTo{
				Name:               key.Model,
				OrderWithRespectTo: orderWithRespectTo,
			},
				opDependency{AppLabel: key.App, ModelName: key.Model, FieldName: orderWithRespectTo, Type: depCreate},
				opDependency{AppLabel: key.App, ModelName: key.Model, Type: depCreate},
			)
		}

		relDeps := make([]opDependency, 0, len(relNames)+1)
		for _, rn := range relNames {
			relDeps = append(relDeps, opDependency{AppLabel: key.App, ModelName: key.Model, FieldName: rn, Type: depCreate})
		}
		relDeps = append(relDeps, opDependency{AppLabel: key.App, ModelName: key.Model, Type: depCreate})

		for _, idx := range indexes {
			d.addOp(key.App, &AddIndex{
				ModelName: key.Model,
				Index:     idx.Clone(),
			}, relDeps...)
		}
		for _, c := range constraints {
			d.addOp(key.App, &AddConstraint{
				ModelName:  key.Model,
				Constraint: c.Clone(),
			}, relDeps...)
		}
		if len(uniqueTogether) > 0 {
			d.addOp(key.App, &AlterUniqueTogether{
				Name:           key.Model,
				UniqueTogether: cloneStringSlices(uniqueTogether),
			}, relDeps...)
		}

		// Fix relationships if the model changed from a proxy model to a concrete model.
		if _, wasProxy := d.oldProxyKeys[key]; wasProxy {
			rels := d.ToState.Relations()
			relKeys := sortedKeysOfRelationMap(rels[key])
			for _, relKey := range relKeys {
				relMS := d.ToState.Models[relKey]
				if relMS == nil {
					continue
				}
				fMap := rels[key][relKey]
				fNames := sortedMapKeysFieldState(fMap)
				for _, fn := range fNames {
					rf := fMap[fn]
					d.addOp(relMS.AppLabel, &AlterField{
						ModelName: relMS.Name,
						Name:      fn,
						Field:     rf.Clone(),
					}, opDependency{AppLabel: key.App, ModelName: key.Model, Type: depCreate})
				}
			}
		}
	}
}

func (d *MigrationAutodetector) swappableSortKey(key ModelKey) [2]string {
	if d.isSwappableModel(key) {
		return [2]string{"___" + key.App, "___" + key.Model}
	}
	return [2]string{key.App, key.Model}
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
		deps := []opDependency{
			{AppLabel: key.App, ModelName: key.Model, Type: depRemove},
		}
		for _, b := range ms.Bases {
			if b != "" && b != "models.Model" && strings.Contains(b, ".") {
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
	checkSet := make(map[ModelKey]struct{})
	for k := range d.keptModelKeys {
		checkSet[k] = struct{}{}
	}
	for k := range d.keptProxyKeys {
		checkSet[k] = struct{}{}
	}
	for k := range d.keptUnmanagedKeys {
		checkSet[k] = struct{}{}
	}
	for k := range d.oldUnmanagedKeys {
		if _, ok := d.newModelKeys[k]; ok {
			checkSet[k] = struct{}{}
		}
	}
	for k := range d.oldModelKeys {
		if _, ok := d.newUnmanagedKeys[k]; ok {
			checkSet[k] = struct{}{}
		}
	}
	for _, key := range sortedKeys(checkSet) {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		oldOpts := extractAlterableOptions(oldMS.Options)
		newOpts := extractAlterableOptions(newMS.Options)
		if !reflect.DeepEqual(oldOpts, newOpts) {
			d.addOp(key.App, &AlterModelOptions{
				Name:    key.Model,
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
	if len(o.Permissions) > 0 {
		m["permissions"] = o.Permissions
	}
	if o.DefaultPermissions != nil {
		m["default_permissions"] = o.DefaultPermissions
	}
	return m
}

func (d *MigrationAutodetector) generateAlteredManagers() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		if !reflect.DeepEqual(oldMS.Managers, newMS.Managers) {
			d.addOp(key.App, &AlterModelManagers{
				Name:     key.Model,
				Managers: append([]string(nil), newMS.Managers...),
			})
		}
	}
}

func (d *MigrationAutodetector) generateAlteredDBTableComment() {
	checkSet := keyUnion(keyUnion(d.keptModelKeys, d.keptProxyKeys), d.keptUnmanagedKeys)
	for _, key := range sortedKeys(checkSet) {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		if oldMS.Options.DBTableComment != newMS.Options.DBTableComment {
			d.addOp(key.App, &AlterModelTableComment{
				Name:         key.Model,
				TableComment: newMS.Options.DBTableComment,
			})
		}
	}
}

func (d *MigrationAutodetector) createRenamedFields() {
	oldKeys := copyFieldKeySet(d.oldFieldKeys)
	for _, fk := range sortedFieldKeyDiff(d.newFieldKeys, oldKeys) {
		newKey := ModelKey{App: fk.App, Model: fk.Model}
		oldMS := d.oldModelFor(newKey)
		newMS := d.ToState.Models[newKey]
		nf, ok := newMS.GetField(fk.Field)
		if !ok {
			continue
		}
		nfDec := nf.DeconstructMap(true)

		for _, remFK := range sortedFieldKeyDiff(oldKeys, d.newFieldKeys) {
			if remFK.App != fk.App || remFK.Model != fk.Model {
				continue
			}
			of, ok := oldMS.GetField(remFK.Field)
			if !ok {
				continue
			}
			ofNorm := of.Clone()
			if nf.Relation != nil && nf.Relation.TargetModel != "" && ofNorm.Relation != nil {
				if tk, ok := ofNorm.ResolvedTargetKey(oldMS.AppLabel, oldMS.Name); ok {
					if renamedTarget, wasRenamed := d.renamedModelsRel[tk]; wasRenamed {
						targetMS := d.ToState.Models[renamedTarget]
						if targetMS != nil {
							ofNorm.Relation.TargetApp = targetMS.AppLabel
							ofNorm.Relation.TargetModel = targetMS.Label()
						}
					}
				}
			}

			ofDec := ofNorm.DeconstructMap(true)
			matched := reflect.DeepEqual(ofDec, nfDec)
			if !matched {
				// Was the field renamed and db_column equal to the old field's column added?
				oldCol := ofNorm.EffectiveColumn()
				ofDecWithCol := copyAnyMap(ofDec)
				ofDecWithCol["db_column"] = oldCol
				if reflect.DeepEqual(ofDecWithCol, nfDec) {
					matched = true
				}
			}

			if matched && d.Questioner.AskRename(newKey.Model, remFK.Field, fk.Field, nf) {
				d.renamedOps = append(d.renamedOps, renamedFieldEntry{
					remApp:   remFK.App,
					remModel: remFK.Model,
					remDBCol: of.Column,
					remField: remFK.Field,
					app:      fk.App,
					model:    fk.Model,
					field:    fk.Field,
					newField: nf.Clone(),
				})
				delete(oldKeys, remFK)
				oldKeys[fk] = struct{}{}
				d.renamedFields[fk] = remFK.Field
				break
			}
		}
	}
}

func (d *MigrationAutodetector) generateRenamedFields() {
	for _, entry := range d.renamedOps {
		if entry.remDBCol != entry.newField.Column {
			altered := entry.newField.Clone()
			altered.Name = entry.remField
			altered.DBColumnSet = true
			d.addOp(entry.app, &AlterField{
				ModelName: entry.model,
				Name:      entry.remField,
				Field:     altered,
			})
		}
		d.addOp(entry.app, &RenameField{
			ModelName: entry.model,
			OldName:   entry.remField,
			NewName:   entry.field,
		})
		delete(d.oldFieldKeys, fieldKey{App: entry.remApp, Model: entry.remModel, Field: entry.remField})
		d.oldFieldKeys[fieldKey{App: entry.app, Model: entry.model, Field: entry.field}] = struct{}{}
	}
}

func (d *MigrationAutodetector) modelRenamedFieldsMap(key ModelKey) map[string]string {
	var renames map[string]string
	for fk, oldName := range d.renamedFields {
		if fk.App == key.App && fk.Model == key.Model {
			if renames == nil {
				renames = make(map[string]string)
			}
			renames[fk.Field] = oldName
		}
	}
	return renames
}

func (d *MigrationAutodetector) createAlteredIndexes() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		renames := d.modelRenamedFieldsMap(key)

		oldIdxs := oldMS.Options.Indexes
		newIdxs := newMS.Options.Indexes

		var added, removed []IndexState
		var renamed []renamedIndexEntry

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
				if oMapped.EqualIgnoreName(nIdx) && oIdx.Name != "" && nIdx.Name != "" && oIdx.Name != nIdx.Name {
					matchedOld[oi] = true
					matchedNew[ni] = true
					renamed = append(renamed, renamedIndexEntry{oldName: oIdx.Name, newName: nIdx.Name})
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

		// Detect index_together converted to named Index.
		oldIT := mapTogetherRenames(oldMS.Options.IndexTogether, renames)
		if !togetherEqual(oldIT, newMS.Options.IndexTogether) {
			newITSet := make(map[string]struct{}, len(newMS.Options.IndexTogether))
			for _, g := range newMS.Options.IndexTogether {
				newITSet[togetherKey(g)] = struct{}{}
			}
			for _, og := range oldIT {
				if _, exists := newITSet[togetherKey(og)]; exists {
					continue
				}
				var matches []int
				for i, nIdx := range added {
					if reflect.DeepEqual(nIdx.Fields, og) && len(nIdx.Expressions) == 0 && nIdx.Condition == nil &&
						nIdx.ConditionSQL == "" && len(nIdx.Include) == 0 && len(nIdx.OpClasses) == 0 && nIdx.Tablespace == "" {
						matches = append(matches, i)
					}
				}
				if len(matches) == 1 {
					idx := added[matches[0]]
					added = append(added[:matches[0]], added[matches[0]+1:]...)
					renamed = append(renamed, renamedIndexEntry{newName: idx.Name, oldFields: og})
					d.renamedITValues[key] = append(d.renamedITValues[key], og)
				}
			}
		}

		if len(added) > 0 || len(removed) > 0 || len(renamed) > 0 {
			d.alteredIndexes[key] = alteredIndexesEntry{added: added, removed: removed, renamed: renamed}
		}
	}
}

func (d *MigrationAutodetector) createAlteredConstraints() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		renames := d.modelRenamedFieldsMap(key)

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
				// Same name and only non-DB violation error metadata changed -> AlterConstraint.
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
			d.alteredConstraints[key] = alteredConstraintsEntry{added: added, removed: removed, altered: altered}
		}
	}
}

func (d *MigrationAutodetector) generateRemovedConstraints() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		entry, ok := d.alteredConstraints[key]
		if !ok {
			continue
		}
		for _, c := range entry.removed {
			d.addOp(key.App, &RemoveConstraint{
				ModelName: key.Model,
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
		if len(entry.added) == 0 {
			continue
		}
		baseDeps := d.dependenciesForModel(key)
		for _, c := range entry.added {
			deps := append([]opDependency(nil), baseDeps...)
			for _, fname := range c.Fields {
				deps = append(deps, opDependency{AppLabel: key.App, ModelName: key.Model, FieldName: fname, Type: depAlter})
			}
			for _, fname := range qNodeReferencedFields(c.Check) {
				deps = append(deps, opDependency{AppLabel: key.App, ModelName: key.Model, FieldName: fname, Type: depAlter})
			}
			for _, fname := range qNodeReferencedFields(c.Condition) {
				deps = append(deps, opDependency{AppLabel: key.App, ModelName: key.Model, FieldName: fname, Type: depAlter})
			}
			d.addOp(key.App, &AddConstraint{
				ModelName:  key.Model,
				Constraint: c.Clone(),
			}, dedupOpDeps(deps)...)
		}
	}
}

func (d *MigrationAutodetector) generateAlteredConstraints() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		entry, ok := d.alteredConstraints[key]
		if !ok || len(entry.altered) == 0 {
			continue
		}
		deps := d.dependenciesForModel(key)
		for _, c := range entry.altered {
			d.addOp(key.App, &AlterConstraint{
				ModelName:  key.Model,
				Name:       c.Name,
				Constraint: c.Clone(),
			}, deps...)
		}
	}
}

func (d *MigrationAutodetector) generateRemovedIndexes() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		entry, ok := d.alteredIndexes[key]
		if !ok {
			continue
		}
		for _, idx := range entry.removed {
			d.addOp(key.App, &RemoveIndex{
				ModelName: key.Model,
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
		for _, pair := range entry.renamed {
			d.addOp(key.App, &RenameIndex{
				ModelName: key.Model,
				OldName:   pair.oldName,
				NewName:   pair.newName,
				OldFields: append([]string(nil), pair.oldFields...),
			})
		}
	}
}

func (d *MigrationAutodetector) generateAddedIndexes() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		entry, ok := d.alteredIndexes[key]
		if !ok || len(entry.added) == 0 {
			continue
		}
		baseDeps := d.dependenciesForModel(key)
		for _, idx := range entry.added {
			deps := append([]opDependency(nil), baseDeps...)
			for _, f := range idx.Fields {
				deps = append(deps, opDependency{AppLabel: key.App, ModelName: key.Model, FieldName: strings.TrimPrefix(f, "-"), Type: depAlter})
			}
			d.addOp(key.App, &AddIndex{
				ModelName: key.Model,
				Index:     idx.Clone(),
			}, dedupOpDeps(deps)...)
		}
	}
}

type alteredTogetherEntry struct {
	oldGroups [][]string
	newGroups [][]string
	key       ModelKey
	deps      []opDependency
}

func (d *MigrationAutodetector) alteredTogetherEntries(isUnique bool) []alteredTogetherEntry {
	var out []alteredTogetherEntry
	for _, key := range sortedKeys(d.keptModelKeys) {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		renames := d.modelRenamedFieldsMap(key)

		var rawOld, rawNew [][]string
		if isUnique {
			rawOld = oldMS.Options.UniqueTogether
			rawNew = newMS.Options.UniqueTogether
		} else {
			rawOld = oldMS.Options.IndexTogether
			rawNew = newMS.Options.IndexTogether
		}
		// Match Django line 1658: self.renamed_fields maps (app, model, newName) -> oldName,
		// so looking up old field names leaves them unchanged and emits AlterUniqueTogether when renamed.
		oldMapped := make([][]string, len(rawOld))
		for i, g := range rawOld {
			mapped := make([]string, len(g))
			for j, fn := range g {
				if prev, ok := renames[fn]; ok {
					mapped[j] = prev
				} else {
					mapped[j] = fn
				}
			}
			oldMapped[i] = mapped
		}
		if togetherEqual(oldMapped, rawNew) {
			continue
		}
		var deps []opDependency
		for _, group := range rawNew {
			for _, fn := range group {
				if f, ok := newMS.GetField(fn); ok && f.Relation != nil && f.Relation.TargetModel != "" {
					deps = append(deps, d.dependenciesForForeignKey(newMS.AppLabel, newMS.Name, *f, d.ToState)...)
				}
			}
		}
		out = append(out, alteredTogetherEntry{
			oldGroups: oldMapped,
			newGroups: rawNew,
			key:       key,
			deps:      dedupOpDeps(deps),
		})
	}
	return out
}

func togetherIntersection(a, b [][]string) [][]string {
	aKeys := make(map[string]struct{}, len(a))
	for _, g := range a {
		if len(g) > 0 {
			aKeys[togetherKey(g)] = struct{}{}
		}
	}
	var out [][]string
	seen := make(map[string]struct{})
	for _, g := range b {
		if len(g) == 0 {
			continue
		}
		k := togetherKey(g)
		if _, inA := aKeys[k]; inA {
			if _, dup := seen[k]; !dup {
				seen[k] = struct{}{}
				out = append(out, append([]string(nil), g...))
			}
		}
	}
	return out
}

func (d *MigrationAutodetector) generateRemovedAlteredTogether() {
	for _, entry := range d.alteredTogetherEntries(true) {
		removal := togetherIntersection(entry.oldGroups, entry.newGroups)
		if len(removal) > 0 || len(canonicalTogetherList(entry.oldGroups)) > 0 {
			d.addOp(entry.key.App, &AlterUniqueTogether{
				Name:           entry.key.Model,
				UniqueTogether: removal,
			}, entry.deps...)
		}
	}
	for _, entry := range d.alteredTogetherEntries(false) {
		renamedMap := make(map[string]struct{})
		for _, rg := range d.renamedITValues[entry.key] {
			renamedMap[togetherKey(rg)] = struct{}{}
		}
		var filteredOld [][]string
		for _, og := range entry.oldGroups {
			if _, ok := renamedMap[togetherKey(og)]; !ok {
				filteredOld = append(filteredOld, og)
			}
		}
		removal := togetherIntersection(filteredOld, entry.newGroups)
		if len(removal) > 0 || len(canonicalTogetherList(filteredOld)) > 0 {
			d.addOp(entry.key.App, &AlterIndexTogether{
				Name:          entry.key.Model,
				IndexTogether: removal,
			}, entry.deps...)
		}
	}
}

func (d *MigrationAutodetector) generateAlteredTogether() {
	for _, entry := range d.alteredTogetherEntries(true) {
		removal := togetherIntersection(entry.oldGroups, entry.newGroups)
		if !togetherEqual(entry.newGroups, removal) {
			deps := append([]opDependency(nil), entry.deps...)
			for _, g := range entry.newGroups {
				for _, fn := range g {
					deps = append(deps, opDependency{AppLabel: entry.key.App, ModelName: entry.key.Model, FieldName: fn, Type: depAlter})
				}
			}
			d.addOp(entry.key.App, &AlterUniqueTogether{
				Name:           entry.key.Model,
				UniqueTogether: cloneStringSlices(entry.newGroups),
			}, dedupOpDeps(deps)...)
		}
	}
	for _, entry := range d.alteredTogetherEntries(false) {
		removal := togetherIntersection(entry.oldGroups, entry.newGroups)
		if !togetherEqual(entry.newGroups, removal) {
			deps := append([]opDependency(nil), entry.deps...)
			for _, g := range entry.newGroups {
				for _, fn := range g {
					deps = append(deps, opDependency{AppLabel: entry.key.App, ModelName: entry.key.Model, FieldName: fn, Type: depAlter})
				}
			}
			d.addOp(entry.key.App, &AlterIndexTogether{
				Name:          entry.key.Model,
				IndexTogether: cloneStringSlices(entry.newGroups),
			}, dedupOpDeps(deps)...)
		}
	}
}

func (d *MigrationAutodetector) generateRemovedFields() {
	for _, fk := range sortedFieldKeyDiff(d.oldFieldKeys, d.newFieldKeys) {
		d.generateRemovedField(fk.App, fk.Model, fk.Field)
	}
}

func (d *MigrationAutodetector) generateRemovedField(appLabel, modelName, fieldName string) {
	d.addOp(appLabel, &RemoveField{
		ModelName: modelName,
		Name:      fieldName,
	},
		opDependency{AppLabel: appLabel, ModelName: strings.ToLower(modelName), FieldName: fieldName, Type: depRemoveOrderWRT},
		opDependency{AppLabel: appLabel, ModelName: strings.ToLower(modelName), FieldName: fieldName, Type: depAlterTogether},
	)
}

func (d *MigrationAutodetector) generateAddedFields() {
	for _, fk := range sortedFieldKeyDiff(d.newFieldKeys, d.oldFieldKeys) {
		ms := d.ToState.Models[ModelKey{App: fk.App, Model: fk.Model}]
		if ms == nil {
			continue
		}
		if f, ok := ms.GetField(fk.Field); ok {
			d.generateAddedField(fk.App, fk.Model, *f)
		}
	}
}

func (d *MigrationAutodetector) generateAddedField(appLabel, modelName string, f FieldState) {
	deps := []opDependency{
		{AppLabel: appLabel, ModelName: strings.ToLower(modelName), FieldName: f.Name, Type: depRemove},
	}
	if f.Relation != nil && f.Relation.TargetModel != "" {
		deps = append(deps, d.dependenciesForForeignKey(appLabel, modelName, f, d.ToState)...)
	}
	if f.Generated {
		deps = append(deps, d.dependenciesForGeneratedField(f)...)
	}

	isTimeField := f.Type == "DateField" || f.Type == "DateTimeField" || f.Type == "TimeField"
	preserveDefault := f.Null ||
		f.HasDefault ||
		f.HasDBDefault ||
		f.IsManyToMany() ||
		(f.Blank && f.EmptyStringsAllowed()) ||
		(isTimeField && f.AutoNow) ||
		f.IsAutoField() ||
		f.Type == "CompositePrimaryKey" ||
		f.Generated

	fieldCopy := f.Clone()
	if !preserveDefault {
		if isTimeField && f.AutoNowAdd {
			if ok, def := d.Questioner.AskAutoNowAddAddition(f.Name, modelName); ok {
				fieldCopy.HasDefault = true
				fieldCopy.Default = def
			}
		} else {
			if ok, def := d.Questioner.AskNotNullAddition(f.Name, modelName); ok {
				fieldCopy.HasDefault = true
				fieldCopy.Default = def
			}
		}
	}
	if fieldCopy.Unique && fieldCopy.HasDefault && fieldCopy.DefaultCallableName != "" {
		d.askUniqueCallableDefault(f.Name, modelName)
	}

	op := &AddField{
		ModelName: modelName,
		Name:      f.Name,
		Field:     fieldCopy,
	}
	if !preserveDefault {
		op.PreserveDefault = Bool(false)
	}
	d.addOp(appLabel, op, dedupOpDeps(deps)...)
}

func (d *MigrationAutodetector) generateAlteredFields() {
	common := fieldKeyIntersection(d.oldFieldKeys, d.newFieldKeys)
	for _, fk := range sortedFieldKeys(common) {
		key := ModelKey{App: fk.App, Model: fk.Model}
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]

		oldFieldName := fk.Field
		if rn, isRenamed := d.renamedFields[fk]; isRenamed {
			oldFieldName = rn
		}
		// If the field was renamed, generateRenamedFields() already handled preserved db_column AlterField.
		if oldFieldName != fk.Field {
			continue
		}

		ofPtr, ok1 := oldMS.GetField(oldFieldName)
		nfPtr, ok2 := newMS.GetField(fk.Field)
		if !ok1 || !ok2 {
			continue
		}
		of := ofPtr.Clone()
		nf := nfPtr.Clone()
		var deps []opDependency

		if nf.Relation != nil && nf.Relation.TargetModel != "" {
			renameKey, okRel := nf.ResolvedTargetKey(fk.App, fk.Model)
			if okRel {
				if _, wasRenamed := d.renamedModels[renameKey]; wasRenamed && of.Relation != nil {
					nf.Relation.TargetApp = of.Relation.TargetApp
					nf.Relation.TargetModel = of.Relation.TargetModel
				}
				if nf.Relation.ToField != "" {
					if _, tfRenamed := d.renamedFields[fieldKey{App: renameKey.App, Model: renameKey.Model, Field: nf.Relation.ToField}]; tfRenamed && of.Relation != nil {
						nf.Relation.TargetApp = of.Relation.TargetApp
						nf.Relation.TargetModel = of.Relation.TargetModel
						nf.Relation.ToField = of.Relation.ToField
					}
				}
				if len(nf.Relation.FromFields) > 0 {
					mappedFrom := make([]string, len(nf.Relation.FromFields))
					for i, ff := range nf.Relation.FromFields {
						if prev, ok := d.renamedFields[fieldKey{App: fk.App, Model: fk.Model, Field: ff}]; ok {
							mappedFrom[i] = prev
						} else {
							mappedFrom[i] = ff
						}
					}
					nf.Relation.FromFields = mappedFrom

					mappedTo := make([]string, len(nf.Relation.ToFields))
					for i, tf := range nf.Relation.ToFields {
						if prev, ok := d.renamedFields[fieldKey{App: renameKey.App, Model: renameKey.Model, Field: tf}]; ok {
							mappedTo[i] = prev
						} else {
							mappedTo[i] = tf
						}
					}
					nf.Relation.ToFields = mappedTo
				}
			}
			deps = append(deps, d.dependenciesForForeignKey(fk.App, fk.Model, nf, d.ToState)...)
		}
		if nf.Relation != nil && nf.Relation.Through != "" && of.Relation != nil {
			throughKey := parseModelRef(fk.App, nf.Relation.Through)
			if _, wasRenamed := d.renamedModels[throughKey]; wasRenamed {
				nf.Relation.Through = of.Relation.Through
			}
		}

		if of.Equal(nf) {
			continue
		}

		bothM2M := of.IsManyToMany() && nf.IsManyToMany()
		neitherM2M := !of.IsManyToMany() && !nf.IsManyToMany()
		if bothM2M || neitherM2M {
			op := &AlterField{
				ModelName: fk.Model,
				Name:      fk.Field,
				Field:     nfPtr.Clone(),
			}
			if of.Null && !nf.Null && !nf.HasDefault && !nf.HasDBDefault && !nf.IsManyToMany() {
				if ok, def := d.Questioner.AskNotNullAlteration(fk.Field, fk.Model); ok {
					op.Field.HasDefault = true
					op.Field.Default = def
					op.PreserveDefault = Bool(false)
				}
			}
			d.addOp(fk.App, op, dedupOpDeps(deps)...)
		} else {
			// Cannot alter between M2M and concrete fields.
			d.generateRemovedField(fk.App, fk.Model, fk.Field)
			d.generateAddedField(fk.App, fk.Model, *nfPtr)
		}
	}
}

func (d *MigrationAutodetector) generateAlteredOrderWithRespectTo() {
	for _, key := range sortedKeys(d.keptModelKeys) {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		if oldMS.Options.OrderWithRespectTo != newMS.Options.OrderWithRespectTo {
			var deps []opDependency
			if newMS.Options.OrderWithRespectTo != "" {
				deps = append(deps, opDependency{
					AppLabel:  key.App,
					ModelName: key.Model,
					FieldName: newMS.Options.OrderWithRespectTo,
					Type:      depCreate,
				})
			}
			d.addOp(key.App, &AlterOrderWithRespectTo{
				Name:               key.Model,
				OrderWithRespectTo: newMS.Options.OrderWithRespectTo,
			}, deps...)
		}
	}
}

func (d *MigrationAutodetector) generateAlteredDBTable() {
	checkSet := keyUnion(keyUnion(d.keptModelKeys, d.keptProxyKeys), d.keptUnmanagedKeys)
	for _, key := range sortedKeys(checkSet) {
		oldMS := d.oldModelFor(key)
		newMS := d.ToState.Models[key]
		if oldMS.Options.DBTable != newMS.Options.DBTable {
			d.addOp(key.App, &AlterModelTable{
				Name:  key.Model,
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
		n := len(ops)
		// Build dependency graph: edges[preIdx] lists indices that depend on preIdx.
		edges := make([][]int, n)
		indegree := make([]int, n)
		for i := 0; i < n; i++ {
			seenPred := make(map[int]bool)
			for _, rawDep := range ops[i].deps {
				dep, _ := d.resolveDependency(rawDep)
				if dep.AppLabel != app {
					continue
				}
				for j := 0; j < n; j++ {
					if i == j || seenPred[j] {
						continue
					}
					if opSatisfiesDep(app, ops[j].op, dep) {
						seenPred[j] = true
						edges[j] = append(edges[j], i)
						indegree[i]++
					}
				}
			}
		}

		// Kahn's FIFO topological sort (matches Python graphlib.TopologicalSorter.static_order()).
		var queue []int
		emitted := make([]bool, n)
		for i := 0; i < n; i++ {
			if indegree[i] == 0 {
				queue = append(queue, i)
			}
		}
		sorted := make([]pendingOp, 0, n)
		for len(sorted) < n {
			if len(queue) == 0 {
				// Deterministically pick first unemitted node if a cycle occurs.
				for i := 0; i < n; i++ {
					if !emitted[i] {
						queue = append(queue, i)
						break
					}
				}
			}
			cur := queue[0]
			queue = queue[1:]
			if emitted[cur] {
				continue
			}
			emitted[cur] = true
			sorted = append(sorted, ops[cur])
			for _, succ := range edges[cur] {
				indegree[succ]--
				if indegree[succ] == 0 && !emitted[succ] {
					queue = append(queue, succ)
				}
			}
		}
		d.generatedOps[app] = sorted
	}
}

func (d *MigrationAutodetector) hasUnmetIntraAppDep(app string, cand pendingOp, remaining []pendingOp, candIdx int) bool {
	for _, dep := range cand.deps {
		resolved, _ := d.resolveDependency(dep)
		if resolved.AppLabel != app {
			continue
		}
		for j, other := range remaining {
			if j == candIdx {
				continue
			}
			if opSatisfiesDep(app, other.op, resolved) {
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
		if !strings.EqualFold(o.Name, dep.ModelName) {
			return false
		}
		if dep.Type == depCreate && dep.FieldName == "" {
			return true
		}
		if dep.Type == depCreate && dep.FieldName != "" {
			for _, f := range o.Fields {
				if f.Name == dep.FieldName {
					return true
				}
			}
		}
	case *DeleteModel:
		return dep.Type == depRemove && dep.FieldName == "" && strings.EqualFold(o.Name, dep.ModelName)
	case *RenameModel:
		return dep.Type == depCreate && dep.FieldName == "" && strings.EqualFold(o.NewName, dep.ModelName)
	case *AddField:
		if (dep.Type == depCreate || dep.Type == depAlter) && dep.FieldName != "" {
			return strings.EqualFold(o.ModelName, dep.ModelName) && strings.EqualFold(o.Name, dep.FieldName)
		}
	case *RemoveField:
		if dep.Type == depRemove && dep.FieldName != "" {
			return strings.EqualFold(o.ModelName, dep.ModelName) && strings.EqualFold(o.Name, dep.FieldName)
		}
	case *AlterField:
		if dep.Type == depAlter && dep.FieldName != "" {
			return strings.EqualFold(o.ModelName, dep.ModelName) && strings.EqualFold(o.Name, dep.FieldName)
		}
	case *RenameField:
		if dep.Type == depAlter && dep.FieldName != "" {
			return strings.EqualFold(o.ModelName, dep.ModelName) && strings.EqualFold(o.NewName, dep.FieldName)
		}
	case *AlterOrderWithRespectTo:
		if !strings.EqualFold(o.Name, dep.ModelName) {
			return false
		}
		if dep.Type == depRemoveOrderWRT && dep.FieldName != "" {
			return !strings.EqualFold(o.OrderWithRespectTo, dep.FieldName)
		}
		if (dep.Type == depAlter || dep.Type == depCreate) && strings.EqualFold(dep.FieldName, "_order") && o.OrderWithRespectTo != "" {
			return true
		}
	case *AlterUniqueTogether:
		return dep.Type == depAlterTogether && dep.FieldName != "" && strings.EqualFold(o.Name, dep.ModelName)
	case *AlterIndexTogether:
		return dep.Type == depAlterTogether && dep.FieldName != "" && strings.EqualFold(o.Name, dep.ModelName)
	}
	return false
}

func (d *MigrationAutodetector) buildMigrationList(graph *MigrationGraph) error {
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

	totalOps := func() int {
		n := 0
		for _, q := range appQueues {
			n += len(q)
		}
		return n
	}

	numOps := totalOps()
	chopMode := false

	for numOps > 0 {
		for _, app := range apps {
			queue := appQueues[app]
			var chopped []Operation
			var deps []MigrationKey

			for _, pop := range queue {
				depsSatisfied := true
				var opDeps []MigrationKey
				for _, rawDep := range pop.deps {
					dep, isSwappable := d.resolveDependency(rawDep)
					if dep.AppLabel == app {
						continue
					}
					for _, otherPop := range appQueues[dep.AppLabel] {
						if opSatisfiesDep(dep.AppLabel, otherPop.op, dep) {
							depsSatisfied = false
							break
						}
					}
					if !depsSatisfied {
						break
					}
					if isSwappable {
						opDeps = append(opDeps, MigrationKey{App: rawDep.AppLabel, Name: rawDep.ModelName})
					} else if len(appMigs[dep.AppLabel]) > 0 {
						last := appMigs[dep.AppLabel][len(appMigs[dep.AppLabel])-1]
						opDeps = append(opDeps, last.Key())
					} else if chopMode {
						if graph != nil {
							if leaves := graph.LeafNodes(dep.AppLabel); len(leaves) > 0 {
								opDeps = append(opDeps, leaves[0])
								continue
							}
						}
						opDeps = append(opDeps, MigrationKey{App: dep.AppLabel, Name: "__first__"})
					} else {
						depsSatisfied = false
						break
					}
				}
				if depsSatisfied {
					chopped = append(chopped, pop.op)
					deps = append(deps, opDeps...)
					appQueues[app] = appQueues[app][1:]
				} else {
					break
				}
			}

			if len(deps) > 0 || len(chopped) > 0 {
				if len(appQueues[app]) == 0 || chopMode {
					idx := len(appMigs[app]) + 1
					mig := NewMigration(app, fmt.Sprintf("auto_%d", idx), chopped...)
					mig.Dependencies = dedupKeys(deps)
					_, existed := d.existingApps[app]
					mig.Initial = Bool(!existed)
					appMigs[app] = append(appMigs[app], mig)
					chopMode = false
				} else {
					requeued := make([]pendingOp, 0, len(chopped)+len(appQueues[app]))
					for i, op := range chopped {
						// Re-attach original deps from original queue prefix.
						requeued = append(requeued, pendingOp{op: op, deps: queue[i].deps})
					}
					requeued = append(requeued, appQueues[app]...)
					appQueues[app] = requeued
				}
			}
		}

		newNumOps := totalOps()
		if newNumOps == numOps {
			if !chopMode {
				chopMode = true
			} else {
				return fmt.Errorf("cannot resolve operation dependencies across apps")
			}
		}
		numOps = newNumOps
	}

	d.migrations = appMigs
	return nil
}

func (d *MigrationAutodetector) optimizeMigrations() {
	for app, migs := range d.migrations {
		for i := 1; i < len(migs); i++ {
			migs[i].Dependencies = append(migs[i].Dependencies, MigrationKey{App: app, Name: migs[i-1].Name})
		}
	}
	for _, migs := range d.migrations {
		for _, m := range migs {
			m.Dependencies = dedupKeys(m.Dependencies)
		}
	}
	opt := NewMigrationOptimizer()
	for app, migs := range d.migrations {
		for _, m := range migs {
			m.Operations = opt.Optimize(m.Operations, app)
		}
	}
}

// ArrangeForGraph updates migration names and dependencies in changes so they extend
// graph from each app's current leaf node, matching MigrationAutodetector.arrange_for_graph().
func (d *MigrationAutodetector) ArrangeForGraph(changes map[string][]*Migration, graph *MigrationGraph, migrationName string) map[string][]*Migration {
	leaves := make(map[string]MigrationKey)
	if graph != nil {
		for _, leaf := range graph.LeafNodes("") {
			leaves[leaf.App] = leaf
		}
	}

	nameMap := make(map[MigrationKey]MigrationKey)
	apps := make([]string, 0, len(changes))
	for app := range changes {
		apps = append(apps, app)
	}
	sort.Strings(apps)

	for _, app := range apps {
		migs := changes[app]
		if len(migs) == 0 {
			continue
		}
		appLeaf, hasLeaf := leaves[app]
		if !hasLeaf && !d.askInitial(app) {
			for _, m := range migs {
				nameMap[m.Key()] = MigrationKey{App: app, Name: "__first__"}
			}
			delete(changes, app)
			continue
		}

		nextNum := 1
		if hasLeaf {
			if n, ok := ParseMigrationNumber(appLeaf.Name); ok {
				nextNum = n + 1
			}
		}

		for i, m := range migs {
			if i == 0 && hasLeaf {
				m.Dependencies = append(m.Dependencies, appLeaf)
			}
			oldKey := m.Key()
			var suffix string
			switch {
			case migrationName != "":
				suffix = sanitizeNamePart(migrationName)
			case i == 0 && !hasLeaf:
				suffix = "initial"
			default:
				suffix = m.SuggestName()
				if len(suffix) > 100 {
					suffix = suffix[:100]
				}
			}
			newName := fmt.Sprintf("%04d_%s", nextNum, suffix)
			nameMap[oldKey] = MigrationKey{App: app, Name: newName}
			m.Name = newName
			nextNum++
		}
	}

	for _, migs := range changes {
		for _, m := range migs {
			remapped := make([]MigrationKey, 0, len(m.Dependencies))
			for _, dep := range m.Dependencies {
				if mapped, ok := nameMap[dep]; ok {
					remapped = append(remapped, mapped)
				} else {
					remapped = append(remapped, dep)
				}
			}
			m.Dependencies = dedupKeys(remapped)
		}
	}

	return changes
}

// TrimToApps filters changes to the requested appLabels plus any apps they transitively depend on,
// matching MigrationAutodetector._trim_to_apps().
func (d *MigrationAutodetector) TrimToApps(changes map[string][]*Migration, appLabels ...string) map[string][]*Migration {
	appDeps := make(map[string]map[string]struct{})
	for app, migs := range changes {
		for _, m := range migs {
			for _, dep := range m.Dependencies {
				if appDeps[app] == nil {
					appDeps[app] = make(map[string]struct{})
				}
				appDeps[app][dep.App] = struct{}{}
			}
		}
	}
	required := make(map[string]struct{}, len(appLabels))
	for _, app := range appLabels {
		required[app] = struct{}{}
	}
	for {
		prevLen := len(required)
		snapshot := make([]string, 0, len(required))
		for app := range required {
			snapshot = append(snapshot, app)
		}
		for _, app := range snapshot {
			for depApp := range appDeps[app] {
				required[depApp] = struct{}{}
			}
		}
		if len(required) == prevLen {
			break
		}
	}
	for app := range changes {
		if _, ok := required[app]; !ok {
			delete(changes, app)
		}
	}
	return changes
}

var (
	squashedNumRE = regexp.MustCompile(`.*_squashed_(\d+)`)
	leadingNumRE  = regexp.MustCompile(`^\d+`)
)

// ParseMigrationNumber extracts the migration sequence number from name (handling _squashed_ names),
// matching Django 5.2's MigrationAutodetector.parse_number().
func ParseMigrationNumber(name string) (int, bool) {
	if m := squashedNumRE.FindStringSubmatch(name); len(m) == 2 {
		n, err := strconv.Atoi(m[1])
		if err == nil {
			return n, true
		}
	}
	if m := leadingNumRE.FindString(name); m != "" {
		n, err := strconv.Atoi(m)
		if err == nil {
			return n, true
		}
	}
	return 0, false
}

// ParseNumber delegates to ParseMigrationNumber.
func (d *MigrationAutodetector) ParseNumber(name string) (int, bool) {
	return ParseMigrationNumber(name)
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

func keyUnion(a, b map[ModelKey]struct{}) map[ModelKey]struct{} {
	out := make(map[ModelKey]struct{}, len(a)+len(b))
	for k := range a {
		out[k] = struct{}{}
	}
	for k := range b {
		out[k] = struct{}{}
	}
	return out
}

func keyIntersection(a, b map[ModelKey]struct{}) map[ModelKey]struct{} {
	out := make(map[ModelKey]struct{})
	for k := range a {
		if _, ok := b[k]; ok {
			out[k] = struct{}{}
		}
	}
	return out
}

func copyFieldKeySet(a map[fieldKey]struct{}) map[fieldKey]struct{} {
	out := make(map[fieldKey]struct{}, len(a))
	for k := range a {
		out[k] = struct{}{}
	}
	return out
}

func fieldKeyIntersection(a, b map[fieldKey]struct{}) map[fieldKey]struct{} {
	out := make(map[fieldKey]struct{})
	for k := range a {
		if _, ok := b[k]; ok {
			out[k] = struct{}{}
		}
	}
	return out
}

func sortedFieldKeys(set map[fieldKey]struct{}) []fieldKey {
	out := make([]fieldKey, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].App != out[j].App {
			return out[i].App < out[j].App
		}
		if out[i].Model != out[j].Model {
			return out[i].Model < out[j].Model
		}
		return out[i].Field < out[j].Field
	})
	return out
}

func sortedFieldKeyDiff(a, b map[fieldKey]struct{}) []fieldKey {
	var diff []fieldKey
	for k := range a {
		if _, ok := b[k]; !ok {
			diff = append(diff, k)
		}
	}
	sort.Slice(diff, func(i, j int) bool {
		if diff[i].App != diff[j].App {
			return diff[i].App < diff[j].App
		}
		if diff[i].Model != diff[j].Model {
			return diff[i].Model < diff[j].Model
		}
		return diff[i].Field < diff[j].Field
	})
	return diff
}

func sortedKeysOfRelationMap(m map[ModelKey]map[string]FieldState) []ModelKey {
	keys := make([]ModelKey, 0, len(m))
	for k := range m {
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

func sortedMapKeysFieldState(m map[string]FieldState) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func fieldMap(fields []FieldState) map[string]FieldState {
	m := make(map[string]FieldState, len(fields))
	for _, f := range fields {
		m[f.Name] = f
	}
	return m
}

func copyAnyMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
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

func dedupOpDeps(deps []opDependency) []opDependency {
	if len(deps) == 0 {
		return nil
	}
	seen := make(map[opDependency]struct{}, len(deps))
	out := make([]opDependency, 0, len(deps))
	for _, d := range deps {
		if _, ok := seen[d]; !ok {
			seen[d] = struct{}{}
			out = append(out, d)
		}
	}
	return out
}
