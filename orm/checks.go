package orm

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
)

// CheckLevel represents Django's system check severity levels (django.core.checks).
type CheckLevel int

const (
	CheckDebug      CheckLevel = 10
	CheckInfo       CheckLevel = 20
	CheckWarning    CheckLevel = 30
	CheckErrorLevel CheckLevel = 40
	CheckCritical   CheckLevel = 50
)

// IsWarning reports whether the CheckMessage represents a warning.
func (m CheckMessage) IsWarning() bool {
	if m.ID == "fields.E010" {
		return true
	}
	if idx := strings.LastIndexByte(m.ID, '.'); idx >= 0 && idx+1 < len(m.ID) {
		return m.ID[idx+1] == 'W'
	}
	return false
}

// IsError reports whether the CheckMessage represents an error (level >= CheckErrorLevel).
func (m CheckMessage) IsError() bool {
	return !m.IsWarning()
}

// Level returns the CheckLevel for this CheckMessage.
func (m CheckMessage) Level() CheckLevel {
	if m.IsWarning() {
		return CheckWarning
	}
	return CheckErrorLevel
}

// CheckDatabase pairs a Django database alias with its backend.Backend.
type CheckDatabase struct {
	Alias   string
	Backend backend.Backend
}

// LazyOperation represents a pending lazy model operation (apps.lazy_model_operation).
type LazyOperation struct {
	Op          string
	TargetLabel string
	Obj         any
}

// LazySignalConnection represents a pending lazy signal receiver connection.
type LazySignalConnection struct {
	ReceiverDesc string
	SignalName   string
	SenderLabel  string
	Obj          any
}

// CheckOptions configures model, field, and registry system checks.
type CheckOptions struct {
	Databases                  []CheckDatabase
	DatabasesSpecified         bool
	DefaultBackend             backend.Backend
	AllowMigrate               func(alias string, m *ModelMeta) bool
	HasDatabaseRouters         bool
	Settings                   map[string]string
	WarnDefaultPK              bool
	DefaultAutoField           string
	AppConfigClass             string
	InstalledApps              map[string]bool
	HasInstalledApps           bool
	LazyOps                    []LazyOperation
	LazySignals                []LazySignalConnection
	FieldValidators            []func(b backend.Backend, f Field, m *ModelMeta) []CheckMessage
	ImageLibraryInstalled      *bool
	ModelRequiredDBFeatures    map[*ModelMeta]map[string]bool
	ModelRequiredDBVendor      map[*ModelMeta]string
	ModelRawOrdering           map[*ModelMeta]any
	ModelOrderingClash         map[*ModelMeta]bool
	ModelRawUniqueTogether     map[*ModelMeta]any
	ModelCustomCheckOverridden map[*ModelMeta]string
	ModelManagers              map[*ModelMeta][]func() []CheckMessage
	CustomFieldChecks          map[Field]func(f Field, m *ModelMeta, reg *Registry, opts *CheckOptions) []CheckMessage
	FromModel                  *ModelMeta
}

// CheckOption mutates CheckOptions.
type CheckOption func(*CheckOptions)

func newCheckOptions(defaultBackend backend.Backend, opts ...CheckOption) *CheckOptions {
	o := &CheckOptions{
		DefaultBackend:           defaultBackend,
		DefaultAutoField:         "django.db.models.BigAutoField",
		ModelRequiredDBFeatures:  make(map[*ModelMeta]map[string]bool),
		ModelRequiredDBVendor:    make(map[*ModelMeta]string),
		ModelRawOrdering:         make(map[*ModelMeta]any),
		ModelOrderingClash:       make(map[*ModelMeta]bool),
		ModelRawUniqueTogether:   make(map[*ModelMeta]any),
		ModelCustomCheckOverridden: make(map[*ModelMeta]string),
		ModelManagers:            make(map[*ModelMeta][]func() []CheckMessage),
		CustomFieldChecks:        make(map[Field]func(f Field, m *ModelMeta, reg *Registry, opts *CheckOptions) []CheckMessage),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(o)
		}
	}
	if !o.DatabasesSpecified && len(o.Databases) == 0 && o.DefaultBackend != nil {
		o.Databases = []CheckDatabase{{Alias: "default", Backend: o.DefaultBackend}}
	}
	if o.DefaultBackend == nil && len(o.Databases) > 0 {
		o.DefaultBackend = o.Databases[0].Backend
	}
	return o
}

// WithCheckDatabases configures one or more backends (assigned aliases "default", "other", ...).
func WithCheckDatabases(dbs ...backend.Backend) CheckOption {
	return func(o *CheckOptions) {
		o.DatabasesSpecified = true
		o.Databases = nil
		for i, b := range dbs {
			if b == nil {
				continue
			}
			alias := fmt.Sprintf("db%d", i)
			if i == 0 {
				alias = "default"
			} else if i == 1 {
				alias = "other"
			}
			o.Databases = append(o.Databases, CheckDatabase{Alias: alias, Backend: b})
		}
	}
}

// WithCheckDatabase appends a named database alias and backend.
func WithCheckDatabase(alias string, b backend.Backend) CheckOption {
	return func(o *CheckOptions) {
		o.DatabasesSpecified = true
		if b != nil {
			o.Databases = append(o.Databases, CheckDatabase{Alias: alias, Backend: b})
		}
	}
}

// WithCheckNoDatabases marks databases as explicitly empty (equivalent to databases=None).
func WithCheckNoDatabases() CheckOption {
	return func(o *CheckOptions) {
		o.DatabasesSpecified = true
		o.Databases = nil
	}
}

// WithCheckDefaultBackend sets the primary connection backend used for single-connection feature checks.
func WithCheckDefaultBackend(b backend.Backend) CheckOption {
	return func(o *CheckOptions) {
		o.DefaultBackend = b
	}
}

// WithCheckAllowMigrate sets a router callback controlling which databases a model migrates to.
func WithCheckAllowMigrate(fn func(alias string, m *ModelMeta) bool) CheckOption {
	return func(o *CheckOptions) {
		o.AllowMigrate = fn
	}
}

// WithCheckHasDatabaseRouters marks whether DATABASE_ROUTERS is configured (models.W035, fields.W344).
func WithCheckHasDatabaseRouters(has bool) CheckOption {
	return func(o *CheckOptions) {
		o.HasDatabaseRouters = has
	}
}

// WithCheckSettings configures Django-style settings (used for Swappable resolution).
func WithCheckSettings(settings map[string]string) CheckOption {
	return func(o *CheckOptions) {
		if o.Settings == nil {
			o.Settings = make(map[string]string, len(settings))
		}
		for k, v := range settings {
			o.Settings[k] = v
		}
	}
}

// WithCheckWarnDefaultPK controls whether models.W042 is emitted for auto-created PKs.
func WithCheckWarnDefaultPK(warn bool) CheckOption {
	return func(o *CheckOptions) {
		o.WarnDefaultPK = warn
	}
}

// WithCheckDefaultAutoField overrides the DEFAULT_AUTO_FIELD name used in models.W042 messages.
func WithCheckDefaultAutoField(name string) CheckOption {
	return func(o *CheckOptions) {
		o.DefaultAutoField = name
	}
}

// WithCheckAppConfigClass sets the AppConfig class name used in models.W042 hints.
func WithCheckAppConfigClass(name string) CheckOption {
	return func(o *CheckOptions) {
		o.AppConfigClass = name
	}
}

// WithCheckInstalledApps sets installed app labels for lazy reference checks.
func WithCheckInstalledApps(apps ...string) CheckOption {
	return func(o *CheckOptions) {
		o.HasInstalledApps = true
		if o.InstalledApps == nil {
			o.InstalledApps = make(map[string]bool, len(apps))
		}
		for _, a := range apps {
			o.InstalledApps[a] = true
			if idx := strings.LastIndexByte(a, '.'); idx >= 0 && idx+1 < len(a) {
				o.InstalledApps[a[idx+1:]] = true
			}
		}
	}
}

// WithCheckFieldValidator registers a backend-specific field validation callback.
func WithCheckFieldValidator(fn func(b backend.Backend, f Field, m *ModelMeta) []CheckMessage) CheckOption {
	return func(o *CheckOptions) {
		if fn != nil {
			o.FieldValidators = append(o.FieldValidators, fn)
		}
	}
}

// WithCheckImageLibraryInstalled overrides Pillow/image-library availability for ImageField checks.
func WithCheckImageLibraryInstalled(installed bool) CheckOption {
	return func(o *CheckOptions) {
		v := installed
		o.ImageLibraryInstalled = &v
	}
}

// WithCheckLazyOperations adds pending lazy operations for CheckLazyReferences.
func WithCheckLazyOperations(ops ...LazyOperation) CheckOption {
	return func(o *CheckOptions) {
		o.LazyOps = append(o.LazyOps, ops...)
	}
}

// WithCheckLazySignals adds pending lazy signal connections for CheckLazyReferences.
func WithCheckLazySignals(sigs ...LazySignalConnection) CheckOption {
	return func(o *CheckOptions) {
		o.LazySignals = append(o.LazySignals, sigs...)
	}
}

// WithModelRequiredDBFeatures declares Meta.required_db_features for m.
func WithModelRequiredDBFeatures(m *ModelMeta, features ...string) CheckOption {
	return func(o *CheckOptions) {
		if m == nil {
			return
		}
		set := o.ModelRequiredDBFeatures[m]
		if set == nil {
			set = make(map[string]bool, len(features))
			o.ModelRequiredDBFeatures[m] = set
		}
		for _, f := range features {
			set[f] = true
		}
	}
}

// WithModelRequiredDBVendor declares Meta.required_db_vendor for m.
func WithModelRequiredDBVendor(m *ModelMeta, vendor string) CheckOption {
	return func(o *CheckOptions) {
		if m != nil {
			o.ModelRequiredDBVendor[m] = vendor
		}
	}
}

// WithModelRawOrdering supplies a raw Meta.ordering value (e.g. non-list) for models.E014 checking.
func WithModelRawOrdering(m *ModelMeta, ordering any) CheckOption {
	return func(o *CheckOptions) {
		if m != nil {
			o.ModelRawOrdering[m] = ordering
		}
	}
}

// WithModelOrderingClash marks a model as having both ordering and order_with_respect_to (models.E021).
func WithModelOrderingClash(m *ModelMeta, clash bool) CheckOption {
	return func(o *CheckOptions) {
		if m != nil {
			o.ModelOrderingClash[m] = clash
		}
	}
}

// WithModelRawUniqueTogether supplies a raw Meta.unique_together value for models.E010/E011 checking.
func WithModelRawUniqueTogether(m *ModelMeta, ut any) CheckOption {
	return func(o *CheckOptions) {
		if m != nil {
			o.ModelRawUniqueTogether[m] = ut
		}
	}
}

// WithModelCustomCheckOverridden marks that m's check() classmethod was overridden (models.E020).
func WithModelCustomCheckOverridden(m *ModelMeta, repr string) CheckOption {
	return func(o *CheckOptions) {
		if m != nil {
			o.ModelCustomCheckOverridden[m] = repr
		}
	}
}

// WithModelManagers attaches manager check callbacks to m.
func WithModelManagers(m *ModelMeta, fns ...func() []CheckMessage) CheckOption {
	return func(o *CheckOptions) {
		if m != nil {
			o.ModelManagers[m] = append(o.ModelManagers[m], fns...)
		}
	}
}

// WithCustomFieldCheck registers a custom check override for a specific Field instance.
func WithCustomFieldCheck(f Field, fn func(f Field, m *ModelMeta, reg *Registry, opts *CheckOptions) []CheckMessage) CheckOption {
	return func(o *CheckOptions) {
		if f != nil && fn != nil {
			o.CustomFieldChecks[f] = fn
		}
	}
}

// WithFromModel sets the source model context when calling CheckField directly.
func WithFromModel(m *ModelMeta) CheckOption {
	return func(o *CheckOptions) {
		o.FromModel = m
	}
}

func (o *CheckOptions) activeDatabases(m *ModelMeta) []CheckDatabase {
	var out []CheckDatabase
	for _, db := range o.Databases {
		if db.Backend == nil {
			continue
		}
		if o.AllowMigrate != nil && !o.AllowMigrate(db.Alias, m) {
			continue
		}
		out = append(out, db)
	}
	return out
}

func (o *CheckOptions) hasRequiredFeature(m *ModelMeta, feature string) bool {
	if o == nil || m == nil {
		return false
	}
	if set := o.ModelRequiredDBFeatures[m]; set != nil {
		return set[feature]
	}
	return false
}

func (o *CheckOptions) allRequiredFeaturesSatisfied(b backend.Backend, m *ModelMeta) bool {
	if o == nil || m == nil || b == nil {
		return true
	}
	set := o.ModelRequiredDBFeatures[m]
	if len(set) == 0 {
		return true
	}
	for feat, enabled := range set {
		if enabled && !backendHasFeature(b, feat) {
			return false
		}
	}
	return true
}

func backendHasFeature(b backend.Backend, feature string) bool {
	if b == nil {
		return false
	}
	f := b.Features()
	if f == nil {
		return false
	}
	switch feature {
	case "supports_partial_indexes":
		return f.SupportsPartialIndexes()
	case "supports_covering_indexes":
		return f.SupportsCoveringIndexes()
	case "supports_expression_indexes":
		return f.SupportsExpressionIndexes()
	case "supports_nulls_distinct_unique_constraints":
		return f.SupportsNullsDistinctUniqueConstraints()
	case "supports_deferrable_unique_constraints":
		return f.SupportsDeferrableUniqueConstraints()
	case "supports_table_check_constraints":
		return f.SupportsTableCheckConstraints()
	case "supports_comments":
		return f.SupportsComments()
	case "supports_json_field":
		return f.SupportsJSONField()
	case "supports_collation_on_charfield":
		return f.SupportsCollationOnCharField()
	case "supports_collation_on_textfield":
		return f.SupportsCollationOnTextField()
	case "supports_expression_defaults":
		return f.SupportsExpressionDefaults()
	case "supports_stored_generated_columns":
		return f.SupportsStoredGeneratedColumns()
	case "supports_virtual_generated_columns":
		return f.SupportsVirtualGeneratedColumns()
	case "supports_unlimited_charfield":
		return f.SupportsUnlimitedCharField()
	case "supports_index_on_text_field":
		return f.SupportsIndexOnTextField()
	case "interprets_empty_strings_as_nulls":
		return f.InterpretsEmptyStringsAsNulls()
	case "truncates_names":
		if tn, ok := f.(interface{ TruncatesNames() bool }); ok {
			return tn.TruncatesNames()
		}
		return b.Vendor() == "oracle"
	default:
		return false
	}
}

func truncatesNames(b backend.Backend) bool {
	return backendHasFeature(b, "truncates_names")
}

// Check runs full Django-style system checks across all registered models in r.
func (r *Registry) Check(_ context.Context, b backend.Backend, opts ...CheckOption) []CheckMessage {
	allOpts := append([]CheckOption{WithCheckDefaultBackend(b)}, opts...)
	if b != nil {
		allOpts = append([]CheckOption{WithCheckDatabases(b)}, allOpts...)
	}
	return CheckModels(r, allOpts...)
}

// CheckAll runs full Django-style system checks on m against reg and b.
func (m *ModelMeta) CheckAll(reg *Registry, b backend.Backend, opts ...CheckOption) []CheckMessage {
	return CheckModel(m, reg, b, opts...)
}

// CheckModel runs all Django 5.2 model, field, and relation checks for a single ModelMeta.
func CheckModel(meta *ModelMeta, reg *Registry, b backend.Backend, opts ...CheckOption) []CheckMessage {
	if meta == nil {
		return nil
	}
	if reg == nil {
		reg = meta.registry
	}
	if reg == nil {
		reg = DefaultRegistry
	}
	o := newCheckOptions(b, opts...)
	return checkModelInternal(meta, reg, o)
}

// CheckField runs all Django 5.2 field checks on f.
func CheckField(f Field, meta *ModelMeta, reg *Registry, b backend.Backend, opts ...CheckOption) []CheckMessage {
	if f == nil {
		return nil
	}
	if meta == nil {
		meta = f.ModelMeta()
	}
	o := newCheckOptions(b, opts...)
	if meta == nil && o.FromModel != nil {
		meta = o.FromModel
	}
	if reg == nil && meta != nil {
		reg = meta.registry
	}
	if reg == nil {
		reg = DefaultRegistry
	}
	return checkFieldInternal(f, meta, reg, o)
}

// CheckModels runs all Django 5.2 model, cross-model, and lazy-reference checks on reg.
func CheckModels(reg *Registry, opts ...CheckOption) []CheckMessage {
	if reg == nil {
		reg = DefaultRegistry
	}
	o := newCheckOptions(nil, opts...)

	dbTableModels := make(map[string][]string)
	indexes := make(map[string][]string)
	constraints := make(map[string][]string)
	var errors []CheckMessage

	for _, model := range reg.AllModels() {
		if model == nil || model.Abstract || model.AutoCreated {
			continue
		}
		if model.Managed && !model.Proxy {
			dbTableModels[model.DBTable] = append(dbTableModels[model.DBTable], model.Label())
		}
		if repr, overridden := o.ModelCustomCheckOverridden[model]; overridden {
			errors = append(errors, CheckMessage{
				ID:      "models.E020",
				Message: fmt.Sprintf("The '%s.check()' class method is currently overridden by %s.", model.ObjectName, repr),
				Obj:     model,
			})
		} else {
			errors = append(errors, checkModelInternal(model, reg, o)...)
		}
		for _, idx := range model.Indexes {
			if idx.Name != "" {
				indexes[idx.Name] = append(indexes[idx.Name], model.Label())
			}
		}
		for _, c := range model.Constraints {
			if c.Name != "" {
				constraints[c.Name] = append(constraints[c.Name], model.Label())
			}
		}
	}

	var tableKeys []string
	for k := range dbTableModels {
		tableKeys = append(tableKeys, k)
	}
	sort.Strings(tableKeys)
	for _, dbTable := range tableKeys {
		labels := dbTableModels[dbTable]
		if len(labels) != 1 {
			joined := strings.Join(labels, ", ")
			if o.HasDatabaseRouters {
				errors = append(errors, CheckMessage{
					ID:      "models.W035",
					Message: fmt.Sprintf("db_table '%s' is used by multiple models: %s.", dbTable, joined),
					Hint:    fmt.Sprintf("You have configured settings.DATABASE_ROUTERS. Verify that %s are correctly routed to separate databases.", joined),
					Obj:     dbTable,
				})
			} else {
				errors = append(errors, CheckMessage{
					ID:      "models.E028",
					Message: fmt.Sprintf("db_table '%s' is used by multiple models: %s.", dbTable, joined),
					Obj:     dbTable,
				})
			}
		}
	}

	var idxKeys []string
	for k := range indexes {
		idxKeys = append(idxKeys, k)
	}
	sort.Strings(idxKeys)
	for _, idxName := range idxKeys {
		labels := indexes[idxName]
		if len(labels) > 1 {
			uniq := uniqueSortedStrings(labels)
			id := "models.E030"
			scope := "among models:"
			if len(uniq) == 1 {
				id = "models.E029"
				scope = "for model"
			}
			errors = append(errors, CheckMessage{
				ID:      id,
				Message: fmt.Sprintf("index name '%s' is not unique %s %s.", idxName, scope, strings.Join(uniq, ", ")),
			})
		}
	}

	var conKeys []string
	for k := range constraints {
		conKeys = append(conKeys, k)
	}
	sort.Strings(conKeys)
	for _, conName := range conKeys {
		labels := constraints[conName]
		if len(labels) > 1 {
			uniq := uniqueSortedStrings(labels)
			id := "models.E032"
			scope := "among models:"
			if len(uniq) == 1 {
				id = "models.E031"
				scope = "for model"
			}
			errors = append(errors, CheckMessage{
				ID:      id,
				Message: fmt.Sprintf("constraint name '%s' is not unique %s %s.", conName, scope, strings.Join(uniq, ", ")),
			})
		}
	}

	return errors
}

// CheckLazyReferences checks unresolved lazy model references across pending operations,
// signals, and related fields, matching django.core.checks.model_checks._check_lazy_references.
func CheckLazyReferences(reg *Registry, opts ...CheckOption) []CheckMessage {
	if reg == nil {
		reg = DefaultRegistry
	}
	o := newCheckOptions(nil, opts...)

	appExists := func(appLabel string) bool {
		if o.HasInstalledApps {
			return o.InstalledApps[appLabel]
		}
		for _, m := range reg.AllModels() {
			if m != nil && strings.EqualFold(m.AppLabel, appLabel) {
				return true
			}
		}
		return false
	}

	appModelError := func(appLabel, modelName string) string {
		if appExists(appLabel) {
			return fmt.Sprintf("app '%s' doesn't provide model '%s'", appLabel, modelName)
		}
		return fmt.Sprintf("app '%s' isn't installed", appLabel)
	}

	splitModelKey := func(defaultApp, target string) (string, string) {
		if strings.Contains(target, ".") {
			parts := strings.SplitN(target, ".", 2)
			return strings.ToLower(parts[0]), strings.ToLower(parts[1])
		}
		return strings.ToLower(defaultApp), strings.ToLower(target)
	}

	var out []CheckMessage

	for _, op := range o.LazyOps {
		appLabel, modelName := splitModelKey("", op.TargetLabel)
		if _, ok := reg.GetModel(appLabel, modelName); ok {
			continue
		}
		modelKey := appLabel + "." + modelName
		out = append(out, CheckMessage{
			ID:      "models.E022",
			Message: fmt.Sprintf("%s contains a lazy reference to %s, but %s.", op.Op, modelKey, appModelError(appLabel, modelName)),
			Obj:     op.Obj,
		})
	}

	for _, sig := range o.LazySignals {
		appLabel, modelName := splitModelKey("", sig.SenderLabel)
		if _, ok := reg.GetModel(appLabel, modelName); ok {
			continue
		}
		modelKey := appLabel + "." + modelName
		out = append(out, CheckMessage{
			ID:      "signals.E001",
			Message: fmt.Sprintf("%s was connected to the '%s' signal with a lazy reference to the sender '%s', but %s.", sig.ReceiverDesc, sig.SignalName, modelKey, appModelError(appLabel, modelName)),
			Obj:     sig.Obj,
		})
	}

	for _, m := range reg.AllModels() {
		if m == nil || m.Abstract {
			continue
		}
		for _, f := range m.LocalFields {
			var targetStr string
			var targetMeta *ModelMeta
			switch rf := f.(type) {
			case *ForeignKey:
				targetStr, targetMeta = rf.TargetModel, rf.TargetMeta
			case *OneToOneField:
				targetStr, targetMeta = rf.TargetModel, rf.TargetMeta
			case *ForeignObject:
				targetStr, targetMeta = rf.TargetModel, rf.TargetMeta
			default:
				continue
			}
			if targetMeta != nil || targetStr == "" || strings.EqualFold(targetStr, "self") {
				continue
			}
			if resolved, _ := resolveTargetBestEffort(reg, m, targetStr); resolved != nil {
				continue
			}
			appLabel, modelName := splitModelKey(m.AppLabel, targetStr)
			modelKey := appLabel + "." + modelName
			out = append(out, CheckMessage{
				ID:      "fields.E307",
				Message: fmt.Sprintf("The field %s.%s was declared with a lazy reference to '%s', but %s.", m.Label(), f.Name(), modelKey, appModelError(appLabel, modelName)),
				Obj:     f,
			})
		}
		for _, m2m := range m.LocalManyToMany {
			if m2m.TargetMeta != nil || m2m.TargetModel == "" || strings.EqualFold(m2m.TargetModel, "self") {
				continue
			}
			if resolved, _ := resolveTargetBestEffort(reg, m, m2m.TargetModel); resolved != nil {
				continue
			}
			appLabel, modelName := splitModelKey(m.AppLabel, m2m.TargetModel)
			modelKey := appLabel + "." + modelName
			out = append(out, CheckMessage{
				ID:      "fields.E307",
				Message: fmt.Sprintf("The field %s.%s was declared with a lazy reference to '%s', but %s.", m.Label(), m2m.Name(), modelKey, appModelError(appLabel, modelName)),
				Obj:     m2m,
			})
		}
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].Message < out[j].Message
	})
	return out
}

// ValidateModelCreation checks invariants enforced at model class creation time in Django,
// such as prohibiting multiple AutoFields on a single model.
func ValidateModelCreation(meta *ModelMeta) error {
	if meta == nil {
		return nil
	}
	var autoCount int
	for _, f := range meta.LocalFields {
		if f != nil && f.IsAutoField() {
			autoCount++
		}
	}
	if autoCount > 1 {
		return dberr.NewFieldError(fmt.Sprintf("Model %s can't have more than one auto-generated field.", meta.Label()), nil)
	}
	return nil
}

// ValidateManyToManyField validates ManyToManyField construction-time invariants.
func ValidateManyToManyField(f *ManyToManyField) error {
	if f == nil {
		return nil
	}
	hasThroughFields := f.ThroughFields[0] != "" || f.ThroughFields[1] != "" || (f.Extra != nil && f.Extra["through_fields_set"] == true)
	if hasThroughFields && f.Through == nil && f.ThroughModel == "" {
		return dberr.NewFieldError("Cannot specify through_fields without a through model", nil)
	}
	return nil
}

func uniqueSortedStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}
