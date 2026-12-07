// Package orm implements the Go Django ORM runtime: model metadata, registries,
// fields, Q/expression/lookup trees, SQL query builders, compilers, and schema
// creation bridges modeled on Django 5.2.
package orm

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
)

// Config holds ORM-wide runtime configuration such as timezone behavior.
type Config struct {
	UseTZ                   bool
	TimeZone                *time.Location
	ConnTimeZone            *time.Location
	DefaultAutoFieldFactory func(name string) Field
}

// DefaultConfig returns the default ORM configuration (UseTZ: false, UTC).
func DefaultConfig() *Config {
	return &Config{
		UseTZ:    false,
		TimeZone: time.UTC,
	}
}

// Location returns the configured time.Location, defaulting to time.UTC.
func (c *Config) Location() *time.Location {
	if c == nil || c.TimeZone == nil {
		return time.UTC
	}
	return c.TimeZone
}

// ConnLocation returns the configured connection time.Location, defaulting to time.UTC.
func (c *Config) ConnLocation() *time.Location {
	if c == nil || c.ConnTimeZone == nil {
		return time.UTC
	}
	return c.ConnTimeZone
}

// TZName returns the IANA timezone name if UseTZ is enabled, or "" otherwise.
func (c *Config) TZName() string {
	if c == nil || !c.UseTZ {
		return ""
	}
	return c.Location().String()
}

// ActiveConfig returns DefaultRegistry.Config or DefaultConfig() if nil.
func ActiveConfig() *Config {
	if DefaultRegistry != nil && DefaultRegistry.Config != nil {
		return DefaultRegistry.Config
	}
	return DefaultConfig()
}

// OverrideTimezoneSettings temporarily sets UseTZ, TimeZone, and ConnTimeZone on DefaultRegistry.Config
// and returns a restore function.
func OverrideTimezoneSettings(useTZ bool, tz *time.Location, connTZ *time.Location) func() {
	if DefaultRegistry.Config == nil {
		DefaultRegistry.Config = DefaultConfig()
	}
	prev := *DefaultRegistry.Config
	DefaultRegistry.Config.UseTZ = useTZ
	if tz != nil {
		DefaultRegistry.Config.TimeZone = tz
	} else {
		DefaultRegistry.Config.TimeZone = time.UTC
	}
	DefaultRegistry.Config.ConnTimeZone = connTZ
	return func() {
		*DefaultRegistry.Config = prev
	}
}

// Choice represents a field choice option.
type Choice struct {
	Value any
	Label string
	Group string
}

// IndexDef represents a Django Meta.indexes entry.
type IndexDef struct {
	Name         string
	Fields       []string
	Expressions  []Expression
	Condition    *QNode
	Include      []string
	OpClasses    []string
	DBTablespace string
	Unique       bool
	Type         string
	Suffix       string
	With         []string
	CustomPath   string
	CustomKwargs map[string]any
}

// ConstraintDef represents a Django Meta.constraints entry.
type ConstraintDef struct {
	Kind                  backend.ConstraintType
	Name                  string
	Fields                []string
	Expressions           []Expression
	Check                 *QNode
	CheckExpr             Expression
	CheckSQL              string
	Condition             *QNode
	Include               []string
	OpClasses             []string
	NullsDistinct         *bool
	Deferrable            backend.DeferrableMode
	IndexType             string
	ExclusionExprs        []ExclusionExpression
	ViolationErrorCode    string
	ViolationErrorMessage string
}

// ModelMeta holds model-level metadata matching Django 5.2's Options (_meta).
type ModelMeta struct {
	AppLabel           string
	ModelName          string
	ObjectName         string
	DBTable            string
	Abstract           bool
	Proxy              bool
	Managed            bool
	ManagedSet         bool // Optional explicit override; if false and Managed is false, defaults Managed=true when normalizing unless explicitly set
	AutoCreated        bool
	PK                 Field
	CompositePKField   *CompositePrimaryKey
	CompositePKFields  []Field
	Fields             []Field
	ConcreteFields     []Field
	LocalFields        []Field
	LocalConcreteFields []Field
	ManyToMany         []*ManyToManyField
	LocalManyToMany    []*ManyToManyField
	RelatedObjects          []ReverseRelation
	ReverseManyToMany       []*ManyToManyRel
	GenericRelations        []*GenericRelation
	GenericForeignKeys      []*GenericForeignKey
	ReverseGenericRelations []*GenericRel
	allReverseGenericRels   []*GenericRel
	Ordering           []string
	OrderingExprs      []any // Optional expression ordering items (overrides Ordering when non-empty)
	GetLatestBy        []string
	OrderWithRespectTo string
	UniqueTogether     [][]string
	Parents            map[*ModelMeta]*OneToOneField
	ParentOrder        []*ModelMeta
	RemovedFields      map[string]struct{}
	DefaultRelatedName string
	SelectOnSave       bool
	Constraints        []ConstraintDef
	Indexes            []IndexDef
	DBTableComment     string
	DBTablespace       string
	VerboseName        string
	Swappable          string
	Swapped            string

	New                    func() Model
	CleanFunc              func(model Model) error
	AbsoluteURLFunc        func(model Model) string
	BeforeSave             func(ctx context.Context, model Model, adding bool) error
	AfterSave              func(ctx context.Context, model Model, created bool) error
	CustomSave             func(ctx context.Context, db *conn.DB, model Model, opts ...SaveOption) error
	CustomDelete           func(ctx context.Context, db *conn.DB, model Model, opts ...DeleteOption) (int64, map[string]int64, error)
	CustomRefreshFromDB    func(ctx context.Context, db *conn.DB, model Model, opts ...RefreshOption) error
	PropertyGetters        map[string]func(model Model) (any, error)
	PropertySetters        map[string]func(model Model, val any) error
	DefaultManagerFilter   func(*QuerySet[Model]) *QuerySet[Model]
	BaseManagerUsesDefault bool
	GetByNaturalKeyFunc    func(ctx context.Context, db *conn.DB, args ...any) (Model, error)
	NaturalKeyDependencies []string

	ConcreteModel *ModelMeta
	ProxyForModel *ModelMeta
	AutoField     Field

	registry              *Registry
	forwardFieldMap       map[string]Field
	allFieldMap           map[string]any
	finalized             bool
	localFieldsResolved   bool
	relationTree          []ReverseRelation
	relationTreePopulated bool
}

// Label returns "<app_label>.<ObjectName>".
func (m *ModelMeta) Label() string {
	return m.AppLabel + "." + m.ObjectName
}

// LabelLower returns "<app_label>.<model_name>".
func (m *ModelMeta) LabelLower() string {
	return m.AppLabel + "." + m.ModelName
}

// ResolvedSwapped returns the target model label if m is swappable and swapped in settings,
// or "" if not swapped (matching Django's Options.swapped, case-insensitively).
func (m *ModelMeta) ResolvedSwapped(settings map[string]string) string {
	if m == nil {
		return ""
	}
	if m.Swappable != "" && settings != nil {
		if val, ok := settings[m.Swappable]; ok && val != "" {
			if strings.EqualFold(val, m.LabelLower()) {
				return ""
			}
			return val
		}
	}
	if m.Swapped != "" && !strings.EqualFold(m.Swapped, m.LabelLower()) {
		return m.Swapped
	}
	return ""
}

// GetAbsoluteURL invokes an override from overrides[model.ModelMeta().LabelLower()] if present,
// otherwise falling back to ModelMeta.AbsoluteURLFunc.
func GetAbsoluteURL(model Model, overrides map[string]func(Model) string) (string, bool) {
	if model == nil || model.ModelMeta() == nil {
		return "", false
	}
	meta := model.ModelMeta()
	if overrides != nil {
		if fn, ok := overrides[meta.LabelLower()]; ok && fn != nil {
			return fn(model), true
		}
	}
	if meta.AbsoluteURLFunc != nil {
		return meta.AbsoluteURLFunc(model), true
	}
	return "", false
}

// IsCompositePK reports whether the model has a composite primary key.
func (m *ModelMeta) IsCompositePK() bool {
	return len(m.CompositePKFields) > 1
}

// PKFields returns the primary key fields (either CompositePKFields or [PK]).
func (m *ModelMeta) PKFields() []Field {
	if len(m.CompositePKFields) > 0 {
		return m.CompositePKFields
	}
	if m.PK != nil {
		return []Field{m.PK}
	}
	return nil
}

// GetConcreteModel returns the concrete ModelMeta (unwrapping proxy chains).
func (m *ModelMeta) GetConcreteModel() *ModelMeta {
	if m.ConcreteModel != nil {
		return m.ConcreteModel
	}
	return m
}

// GetField looks up a forward field by Name or Attname.
func (m *ModelMeta) GetField(name string) (Field, error) {
	if m.forwardFieldMap != nil {
		if f, ok := m.forwardFieldMap[name]; ok {
			return f, nil
		}
	}
	for _, f := range m.Fields {
		if f.Name() == name || f.Attname() == name {
			return f, nil
		}
	}
	for _, f := range m.ManyToMany {
		if f.Name() == name || f.Attname() == name {
			return f, nil
		}
	}
	return nil, dberr.NewFieldDoesNotExistError(m.ObjectName, name, "", nil)
}

// GetAnyField looks up either a forward Field or a ReverseRelation by name/attname/query name.
func (m *ModelMeta) GetAnyField(name string) (any, error) {
	if f, err := m.GetField(name); err == nil {
		return f, nil
	}
	if gr := m.GetGenericRelation(name); gr != nil {
		return gr, nil
	}
	if gfk := m.GetGenericForeignKey(name); gfk != nil {
		return gfk, nil
	}
	if m.registry != nil && !m.registry.ModelsReady() {
		return nil, dberr.NewFieldDoesNotExistError(
			m.ObjectName,
			name,
			fmt.Sprintf(
				"%s has no field named '%s'. The app cache isn't ready yet, so if this is an auto-created related field, it won't be available yet.",
				m.ObjectName, name,
			),
			nil,
		)
	}
	if m.allFieldMap != nil {
		if item, ok := m.allFieldMap[name]; ok {
			return item, nil
		}
	}
	for _, rel := range m.RelatedObjects {
		if name != "" && rel.QueryName() == name {
			return rel, nil
		}
	}
	for _, p := range m.GetParentList() {
		if p == nil {
			continue
		}
		for _, rel := range p.RelatedObjects {
			if fk, ok := asFK(rel.Field()); ok && fk.ParentLink && !m.IsSubclass(rel.RelatedModel()) {
				continue
			}
			if name != "" && rel.QueryName() == name {
				return rel, nil
			}
		}
		for _, rgr := range p.ReverseGenericRelations {
			if rgr != nil && rgr.GenericRelation != nil && rgr.GenericRelation.RelatedQueryName == name && name != "" {
				return rgr, nil
			}
		}
	}
	return nil, dberr.NewFieldDoesNotExistError(m.ObjectName, name, "", nil)
}

// GetGenericRelation looks up a GenericRelation on m by name (including inherited ones).
func (m *ModelMeta) GetGenericRelation(name string) *GenericRelation {
	if m == nil {
		return nil
	}
	for _, gr := range m.GenericRelations {
		if gr != nil && gr.Name == name {
			return gr
		}
	}
	return nil
}

// GetGenericForeignKey looks up a GenericForeignKey on m by name (including inherited ones).
func (m *ModelMeta) GetGenericForeignKey(name string) *GenericForeignKey {
	if m == nil {
		return nil
	}
	for _, gfk := range m.GenericForeignKeys {
		if gfk != nil && gfk.Name == name {
			return gfk
		}
	}
	return nil
}

// GetPrefetchField looks up a forward field, query relation, or reverse accessor name
// (such as "<model>_set") supported by prefetch_related().
func (m *ModelMeta) GetPrefetchField(name string) (any, error) {
	if item, err := m.GetAnyField(name); err == nil {
		return item, nil
	}
	for _, rel := range m.RelatedObjects {
		if name != "" && rel.AccessorName() == name {
			return rel, nil
		}
	}
	for _, p := range m.GetParentList() {
		if p == nil {
			continue
		}
		for _, rel := range p.RelatedObjects {
			if fk, ok := asFK(rel.Field()); ok && fk.ParentLink && !m.IsSubclass(rel.RelatedModel()) {
				continue
			}
			if name != "" && rel.AccessorName() == name {
				return rel, nil
			}
		}
	}
	return nil, dberr.NewFieldDoesNotExistError(m.ObjectName, name, "", nil)
}

// GetProperty invokes a registered property getter for name on model.
func (m *ModelMeta) GetProperty(model Model, name string) (any, bool, error) {
	if m == nil || m.PropertyGetters == nil {
		return nil, false, nil
	}
	fn, ok := m.PropertyGetters[name]
	if !ok || fn == nil {
		return nil, false, nil
	}
	v, err := fn(model)
	return v, true, err
}

// HasPropertySetter reports whether name is registered as a writable model property setter.
func (m *ModelMeta) HasPropertySetter(name string) bool {
	if m == nil || m.PropertySetters == nil {
		return false
	}
	fn, ok := m.PropertySetters[name]
	return ok && fn != nil
}

// SetProperty invokes a registered property setter for name on model.
func (m *ModelMeta) SetProperty(model Model, name string, val any) (bool, error) {
	if m == nil || m.PropertySetters == nil {
		return false, nil
	}
	fn, ok := m.PropertySetters[name]
	if !ok || fn == nil {
		return false, nil
	}
	return true, fn(model, val)
}

// DBReturningFields returns fields whose values should be returned on INSERT.
func (m *ModelMeta) DBReturningFields() []Field {
	var out []Field
	seen := make(map[string]struct{})
	for _, f := range m.LocalConcreteFields {
		if f.HasDBDefault() || f.IsGenerated() {
			out = append(out, f)
			seen[f.Attname()] = struct{}{}
		}
	}
	if m.AutoField != nil {
		if _, ok := seen[m.AutoField.Attname()]; !ok {
			out = append(out, m.AutoField)
		}
	}
	return out
}

// GetParentList returns all ancestor models ordered in C3 MRO order (closest to furthest).
func (m *ModelMeta) GetParentList() []*ModelMeta {
	if m == nil {
		return nil
	}
	mro := c3MRO(m)
	if len(mro) <= 1 {
		return nil
	}
	return mro[1:]
}

// AllParents returns all ancestor models in C3 MRO order, matching Django's Options.all_parents.
func (m *ModelMeta) AllParents() []*ModelMeta {
	return m.GetParentList()
}

func (m *ModelMeta) getDepthFirstParents() []*ModelMeta {
	var out []*ModelMeta
	seen := make(map[*ModelMeta]struct{})
	var walk func(cur *ModelMeta)
	walk = func(cur *ModelMeta) {
		for _, p := range cur.orderedParents() {
			if _, ok := seen[p]; !ok {
				seen[p] = struct{}{}
				out = append(out, p)
				walk(p)
			}
		}
	}
	walk(m)
	return out
}

func c3MRO(m *ModelMeta) []*ModelMeta {
	if m == nil {
		return nil
	}
	parents := m.orderedParents()
	if len(parents) == 0 {
		return []*ModelMeta{m}
	}
	seqs := make([][]*ModelMeta, 0, len(parents)+1)
	for _, p := range parents {
		if p != nil {
			seqs = append(seqs, c3MRO(p))
		}
	}
	seqs = append(seqs, append([]*ModelMeta(nil), parents...))
	merged := c3Merge(seqs)
	return append([]*ModelMeta{m}, merged...)
}

func c3Merge(seqs [][]*ModelMeta) []*ModelMeta {
	var res []*ModelMeta
	for {
		// Remove empty sequences.
		var nonEmpty [][]*ModelMeta
		for _, s := range seqs {
			if len(s) > 0 {
				nonEmpty = append(nonEmpty, s)
			}
		}
		if len(nonEmpty) == 0 {
			return res
		}
		seqs = nonEmpty
		var cand *ModelMeta
		for _, s := range seqs {
			head := s[0]
			inTail := false
			for _, other := range seqs {
				for _, item := range other[1:] {
					if item == head {
						inTail = true
						break
					}
				}
				if inTail {
					break
				}
			}
			if !inTail {
				cand = head
				break
			}
		}
		if cand == nil {
			// Fallback: take first head to avoid infinite loop on non-C3 hierarchies.
			cand = seqs[0][0]
		}
		res = append(res, cand)
		for i, s := range seqs {
			if len(s) > 0 && s[0] == cand {
				seqs[i] = s[1:]
			}
		}
	}
}

// VerboseNameRaw returns the verbose name string for m (defaults to lowercased ObjectName).
func (m *ModelMeta) VerboseNameRaw() string {
	if m == nil {
		return ""
	}
	if m.VerboseName != "" {
		return m.VerboseName
	}
	return strings.ToLower(m.ObjectName)
}

// NewInstance instantiates m, returning an error if m is Abstract.
func (m *ModelMeta) NewInstance() (Model, error) {
	if m == nil {
		return nil, dberr.NewFieldError("ModelMeta must not be nil", nil)
	}
	if m.Abstract {
		return nil, dberr.NewFieldError("Abstract models cannot be instantiated.", nil)
	}
	if m.New == nil {
		return NewDynamicModel(m), nil
	}
	return m.New(), nil
}

// PrivateFields returns GenericRelation and GenericForeignKey descriptors on m.
func (m *ModelMeta) PrivateFields() []any {
	if m == nil {
		return nil
	}
	out := make([]any, 0, len(m.GenericRelations)+len(m.GenericForeignKeys))
	for _, gr := range m.GenericRelations {
		out = append(out, gr)
	}
	for _, gfk := range m.GenericForeignKeys {
		out = append(out, gfk)
	}
	return out
}

// PropertyNames returns all property names registered on m (always including "pk").
func (m *ModelMeta) PropertyNames() []string {
	seen := map[string]struct{}{"pk": {}}
	out := []string{"pk"}
	if m != nil && m.PropertyGetters != nil {
		for k := range m.PropertyGetters {
			if _, ok := seen[k]; !ok {
				seen[k] = struct{}{}
				out = append(out, k)
			}
		}
	}
	return out
}

// GetRelatedObjects returns reverse relations on m (and optionally its concrete ancestors),
// optionally including hidden relations.
func (m *ModelMeta) GetRelatedObjects(includeParents, includeHidden bool) []ReverseRelation {
	if m == nil {
		return nil
	}
	var out []ReverseRelation
	seen := make(map[any]struct{})
	base := m
	if m.Proxy && m.ConcreteModel != nil {
		base = m.ConcreteModel
	}
	addFrom := func(target *ModelMeta) {
		if target == nil {
			return
		}
		for _, rel := range target.RelatedObjects {
			if !includeHidden && rel.IsHidden() {
				continue
			}
			if !includeParents && rel.Model() != nil && rel.Model().GetConcreteModel() != base.GetConcreteModel() {
				continue
			}
			if fk, ok := asFK(rel.Field()); ok && fk.ParentLink && base.IsSubclass(rel.RelatedModel()) {
				continue
			}
			if _, ok := seen[rel]; !ok {
				seen[rel] = struct{}{}
				out = append(out, rel)
			}
		}
		if includeHidden {
			for _, rgr := range target.allReverseGenericRels {
				if rgr == nil {
					continue
				}
				ad := &genericRelReverseAdapter{rel: rgr}
				if !includeParents && ad.Model() != nil && ad.Model().GetConcreteModel() != base.GetConcreteModel() {
					continue
				}
				if _, ok := seen[rgr]; !ok {
					seen[rgr] = struct{}{}
					out = append(out, ad)
				}
			}
		}
	}
	addFrom(base)
	if includeParents {
		for _, p := range base.GetParentList() {
			if p != nil && !p.Abstract {
				addFrom(p)
			}
		}
	}
	return out
}

// GetFields returns a fresh slice of all fields/relations on m, matching Django's Options.get_fields().
func (m *ModelMeta) GetFields(includeParents, includeHidden bool) []any {
	if m == nil {
		return nil
	}
	var out []any
	for _, rel := range m.GetRelatedObjects(includeParents, includeHidden) {
		out = append(out, rel)
	}
	if includeParents {
		for _, f := range m.Fields {
			out = append(out, f)
		}
	} else {
		for _, f := range m.LocalFields {
			out = append(out, f)
		}
		for _, f := range m.ManyToMany {
			if f.ModelMeta() == nil || f.ModelMeta() == m {
				out = append(out, f)
			}
		}
	}
	for _, pf := range m.PrivateFields() {
		out = append(out, pf)
	}
	return out
}

// RelationTree lazily populates and returns the cached reverse relation tree for non-abstract models.
func (m *ModelMeta) RelationTree() []ReverseRelation {
	if m == nil || m.Abstract {
		return nil
	}
	if !m.relationTreePopulated {
		if m.registry != nil {
			m.registry.populateRelationTrees()
		} else {
			m.relationTree = m.GetRelatedObjects(true, true)
			m.relationTreePopulated = true
		}
	}
	out := make([]ReverseRelation, len(m.relationTree))
	copy(out, m.relationTree)
	return out
}

// HasRelationTreeCache reports whether RelationTree has been populated since the last ClearCache.
func (m *ModelMeta) HasRelationTreeCache() bool {
	return m != nil && m.relationTreePopulated
}

type genericRelReverseAdapter struct {
	rel *GenericRel
}

func (r *genericRelReverseAdapter) Name() string {
	if r.rel != nil && r.rel.GenericRelation != nil && r.rel.GenericRelation.RelatedQueryName != "" {
		return r.rel.GenericRelation.RelatedQueryName
	}
	return "+"
}
func (r *genericRelReverseAdapter) AccessorName() string {
	if r.IsHidden() {
		return ""
	}
	return r.Name()
}
func (r *genericRelReverseAdapter) QueryName() string {
	if r.rel != nil && r.rel.GenericRelation != nil {
		return r.rel.GenericRelation.RelatedQueryName
	}
	return ""
}
func (r *genericRelReverseAdapter) Field() RelatedField { return nil }
func (r *genericRelReverseAdapter) Model() *ModelMeta {
	if r.rel != nil && r.rel.GenericRelation != nil {
		return r.rel.GenericRelation.TargetMeta
	}
	return nil
}
func (r *genericRelReverseAdapter) RelatedModel() *ModelMeta {
	if r.rel != nil {
		return r.rel.SourceMeta
	}
	return nil
}
func (r *genericRelReverseAdapter) IsOneToOne() bool   { return false }
func (r *genericRelReverseAdapter) IsManyToMany() bool { return false }
func (r *genericRelReverseAdapter) IsMultiple() bool   { return true }
func (r *genericRelReverseAdapter) IsHidden() bool {
	return r.rel == nil || r.rel.GenericRelation == nil || r.rel.GenericRelation.RelatedQueryName == ""
}
func (r *genericRelReverseAdapter) GetJoiningFields() [][2]Field            { return nil }
func (r *genericRelReverseAdapter) GetPathInfo(*FilteredRelation) []PathInfo { return nil }
func (r *genericRelReverseAdapter) TargetField() Field                       { return nil }

func (m *ModelMeta) orderedParents() []*ModelMeta {
	if len(m.ParentOrder) > 0 {
		return m.ParentOrder
	}
	if len(m.Parents) == 0 {
		return nil
	}
	out := make([]*ModelMeta, 0, len(m.Parents))
	for p := range m.Parents {
		out = append(out, p)
	}
	return out
}

// GetAncestorLink returns the OneToOneField linking this model (directly or indirectly) to ancestor.
func (m *ModelMeta) GetAncestorLink(ancestor *ModelMeta) *OneToOneField {
	if link, ok := m.Parents[ancestor]; ok && link != nil {
		return link
	}
	for _, p := range m.orderedParents() {
		if p == nil {
			continue
		}
		if link := p.GetAncestorLink(ancestor); link != nil {
			if direct := m.Parents[p]; direct != nil {
				return direct
			}
			return link
		}
	}
	return nil
}

// GetPathToParent returns the PathInfo steps from m up to parent.
func (m *ModelMeta) GetPathToParent(parent *ModelMeta) []PathInfo {
	if m == parent {
		return nil
	}
	var chain []*ModelMeta
	var findChain func(cur *ModelMeta) bool
	findChain = func(cur *ModelMeta) bool {
		if cur == parent {
			return true
		}
		for _, p := range cur.orderedParents() {
			if findChain(p) {
				chain = append([]*ModelMeta{p}, chain...)
				return true
			}
		}
		return false
	}
	if !findChain(m) {
		return nil
	}
	cur := m
	var path []PathInfo
	for _, p := range chain {
		link := cur.Parents[p]
		prev := cur
		cur = p
		if link == nil {
			continue
		}
		targetField := p.PK
		if link.ToField != "" {
			if tf, err := p.GetField(link.ToField); err == nil {
				targetField = tf
			}
		}
		path = append(path, PathInfo{
			FromOpts:     prev,
			ToOpts:       p,
			TargetFields: []Field{targetField},
			JoinField:    link,
			Direct:       true,
		})
	}
	return path
}

// IsSubclass reports whether m is equal to or inherits from other (unwrapping proxies).
func (m *ModelMeta) IsSubclass(other *ModelMeta) bool {
	if m == nil || other == nil {
		return false
	}
	mc := m.GetConcreteModel()
	oc := other.GetConcreteModel()
	if mc == oc {
		return true
	}
	for _, p := range mc.GetParentList() {
		if p != nil && p.GetConcreteModel() == oc {
			return true
		}
	}
	return false
}

// GetPathFromParent returns the reverse PathInfo steps from parent down to m.
func (m *ModelMeta) GetPathFromParent(parent *ModelMeta) []PathInfo {
	if m == parent {
		return nil
	}
	var chain []*ModelMeta
	var findChain func(cur *ModelMeta) bool
	findChain = func(cur *ModelMeta) bool {
		if cur == parent {
			return true
		}
		for _, p := range cur.orderedParents() {
			if findChain(p) {
				chain = append(chain, cur)
				return true
			}
		}
		return false
	}
	if !findChain(m) {
		return nil
	}
	prev := parent
	var path []PathInfo
	for _, cur := range chain {
		link := cur.Parents[prev]
		if link == nil {
			prev = cur
			continue
		}
		path = append(path, PathInfo{
			FromOpts:     prev,
			ToOpts:       cur,
			TargetFields: []Field{cur.PK},
			JoinField:    link,
			Direct:       false,
		})
		prev = cur
	}
	return path
}

// Normalize populates derived metadata slices, maps, defaults, and backpointers.
func (m *ModelMeta) Normalize() {
	if m.ObjectName == "" && m.ModelName != "" {
		m.ObjectName = strings.ToUpper(m.ModelName[:1]) + m.ModelName[1:]
	}
	if m.ModelName == "" && m.ObjectName != "" {
		m.ModelName = strings.ToLower(m.ObjectName)
	}
	if m.DBTable == "" && m.AppLabel != "" && m.ModelName != "" {
		m.DBTable = m.AppLabel + "_" + m.ModelName
	}
	if !m.ManagedSet && !m.Managed {
		m.Managed = true
	}
	if m.ConcreteModel == nil {
		if !m.Proxy {
			m.ConcreteModel = m
		} else {
			for p := range m.Parents {
				if p != nil {
					m.ConcreteModel = p.GetConcreteModel()
					break
				}
			}
		}
	}

	if !m.localFieldsResolved {
		m.localFieldsResolved = true
		if !m.Proxy && len(m.LocalFields) == 0 && len(m.Fields) > 0 {
			for _, f := range m.Fields {
				if !f.IsManyToMany() {
					m.LocalFields = append(m.LocalFields, f)
				}
			}
		}
	}

	// Ensure fields have backpointer to m if not already owned by an ancestor.
	for _, f := range m.LocalFields {
		if f.ModelMeta() == nil {
			f.SetModelMeta(m)
		}
	}
	for _, f := range m.ManyToMany {
		if f.ModelMeta() == nil {
			f.SetModelMeta(m)
		}
	}
	if !m.Abstract && !m.Proxy {
		for _, gr := range m.GenericRelations {
			if gr != nil && gr.SourceMeta == nil {
				gr.SourceMeta = m
			}
		}
		for _, gfk := range m.GenericForeignKeys {
			if gfk != nil && gfk.ModelMeta == nil {
				gfk.ModelMeta = m
			}
		}
	}

	m.rebuildFieldCollections()
}

func (m *ModelMeta) rebuildFieldCollections() {
	seenForward := make(map[string]struct{})
	var allFields []Field
	var concrete []Field
	var localConcrete []Field
	var m2mList []*ManyToManyField
	var m2mLocal []*ManyToManyField

	seenGR := make(map[string]struct{})
	var allGRs []*GenericRelation
	addGR := func(gr *GenericRelation) {
		if gr == nil || gr.Name == "" {
			return
		}
		if _, removed := m.RemovedFields[gr.Name]; removed {
			return
		}
		if _, exists := seenGR[gr.Name]; exists {
			return
		}
		seenGR[gr.Name] = struct{}{}
		allGRs = append(allGRs, gr)
	}

	seenGFK := make(map[string]struct{})
	var allGFKs []*GenericForeignKey
	addGFK := func(gfk *GenericForeignKey) {
		if gfk == nil || gfk.Name == "" {
			return
		}
		if _, removed := m.RemovedFields[gfk.Name]; removed {
			return
		}
		if _, exists := seenGFK[gfk.Name]; exists {
			return
		}
		seenGFK[gfk.Name] = struct{}{}
		allGFKs = append(allGFKs, gfk)
	}

	for _, gr := range m.GenericRelations {
		addGR(gr)
	}
	for _, gfk := range m.GenericForeignKeys {
		addGFK(gfk)
	}
	if m.Proxy && m.ConcreteModel != nil && m.ConcreteModel != m {
		for _, gr := range m.ConcreteModel.GenericRelations {
			addGR(gr)
		}
		for _, gfk := range m.ConcreteModel.GenericForeignKeys {
			addGFK(gfk)
		}
	}
	for _, p := range m.GetParentList() {
		if p == nil {
			continue
		}
		for _, gr := range p.GenericRelations {
			addGR(gr)
		}
		for _, gfk := range p.GenericForeignKeys {
			addGFK(gfk)
		}
	}
	m.GenericRelations = allGRs
	m.GenericForeignKeys = allGFKs

	addField := func(f Field, isLocal bool) {
		if f == nil {
			return
		}
		if _, exists := seenForward[f.Name()]; exists {
			return
		}
		seenForward[f.Name()] = struct{}{}
		allFields = append(allFields, f)
		if f.IsManyToMany() {
			if mf, ok := f.(*ManyToManyField); ok {
				m2mList = append(m2mList, mf)
				if isLocal {
					m2mLocal = append(m2mLocal, mf)
				}
			}
		} else if f.IsConcrete() {
			concrete = append(concrete, f)
			if isLocal {
				localConcrete = append(localConcrete, f)
			}
		}
	}

	grShadowed := make(map[string]struct{}, len(m.GenericRelations))
	for _, gr := range m.GenericRelations {
		if gr != nil && gr.Name != "" {
			grShadowed[gr.Name] = struct{}{}
		}
	}

	parentList := m.getDepthFirstParents()
	// 1. Concrete ancestors first (furthest-to-closest order so ancestor fields precede child fields).
	for i := len(parentList) - 1; i >= 0; i-- {
		p := parentList[i]
		if p == nil || p.Abstract {
			continue
		}
		for _, pf := range p.LocalFields {
			if _, removed := m.RemovedFields[pf.Name()]; removed {
				continue
			}
			addField(pf, false)
		}
		for _, pm := range p.ManyToMany {
			if _, removed := m.RemovedFields[pm.Name()]; removed {
				continue
			}
			addField(pm, false)
		}
	}
	if m.Proxy && m.ConcreteModel != nil && m.ConcreteModel != m {
		for _, cf := range m.ConcreteModel.ConcreteFields {
			addField(cf, false)
		}
		for _, cm := range m.ConcreteModel.ManyToMany {
			addField(cm, false)
		}
	}

	// 2. Local fields (take precedence over abstract ancestors).
	for _, f := range m.LocalFields {
		addField(f, true)
	}

	// 3. Abstract ancestors (depth-first via ParentOrder, overridden by local fields or RemovedFields/GenericRelations).
	for _, p := range parentList {
		if p == nil || !p.Abstract {
			continue
		}
		for _, pf := range p.LocalFields {
			if _, removed := m.RemovedFields[pf.Name()]; removed {
				continue
			}
			if _, shadowed := grShadowed[pf.Name()]; shadowed {
				continue
			}
			addField(pf, true)
		}
		for _, pm := range p.ManyToMany {
			if _, removed := m.RemovedFields[pm.Name()]; removed {
				continue
			}
			if _, shadowed := grShadowed[pm.Name()]; shadowed {
				continue
			}
			addField(pm, true)
		}
	}

	for _, f := range m.Fields {
		if _, removed := m.RemovedFields[f.Name()]; removed {
			continue
		}
		addField(f, f.ModelMeta() == nil || f.ModelMeta() == m)
	}
	for _, mf := range m.ManyToMany {
		if _, removed := m.RemovedFields[mf.Name()]; removed {
			continue
		}
		addField(mf, mf.ModelMeta() == nil || mf.ModelMeta() == m)
	}

	m.Fields = allFields
	m.ConcreteFields = concrete
	m.LocalConcreteFields = localConcrete
	m.ManyToMany = m2mList
	m.LocalManyToMany = m2mLocal

	// Determine PK and AutoField; proxy models always match their concrete base's PK/AutoField.
	if m.Proxy && m.ConcreteModel != nil && m.ConcreteModel != m {
		if m.ConcreteModel.PK != nil {
			m.PK = m.ConcreteModel.PK
		}
		if len(m.ConcreteModel.CompositePKFields) > 0 {
			m.CompositePKFields = append([]Field(nil), m.ConcreteModel.CompositePKFields...)
		}
		if m.ConcreteModel.CompositePKField != nil {
			m.CompositePKField = m.ConcreteModel.CompositePKField
		}
		if m.ConcreteModel.AutoField != nil {
			m.AutoField = m.ConcreteModel.AutoField
		}
	}
	for _, f := range m.LocalFields {
		if cpk, ok := f.(*CompositePrimaryKey); ok {
			m.CompositePKField = cpk
			if len(m.CompositePKFields) == 0 && len(cpk.FieldNames) > 0 {
				localMap := make(map[string]Field, len(m.LocalFields)*2)
				for _, lf := range m.LocalFields {
					if lf == cpk {
						continue
					}
					localMap[lf.Name()] = lf
					if lf.Attname() != "" {
						localMap[lf.Attname()] = lf
					}
				}
				var resolved []Field
				for _, fn := range cpk.FieldNames {
					if rf, ok := localMap[fn]; ok {
						resolved = append(resolved, rf)
					}
				}
				if len(resolved) == len(cpk.FieldNames) {
					m.CompositePKFields = resolved
					cpk.Fields = resolved
				}
			}
			break
		}
	}
	if m.PK == nil {
		for _, f := range m.LocalConcreteFields {
			if f.IsPrimaryKey() {
				m.PK = f
				break
			}
		}
	}
	if m.PK == nil && len(m.CompositePKFields) > 0 {
		m.PK = m.CompositePKFields[0]
	}
	if len(m.CompositePKFields) > 1 {
		if m.CompositePKField == nil {
			names := make([]string, len(m.CompositePKFields))
			for i, cf := range m.CompositePKFields {
				names[i] = cf.Name()
			}
			cpk := &CompositePrimaryKey{
				BaseField: BaseField{
					FieldName:    "pk",
					FieldAttname: "pk",
					Blank:        true,
					Editable:     false,
					PrimaryKey:   true,
					Unique:       true,
					Meta:         m,
				},
				FieldNames: names,
				Fields:     append([]Field(nil), m.CompositePKFields...),
			}
			m.CompositePKField = cpk
		} else {
			m.CompositePKField.Meta = m
			m.CompositePKField.Fields = append([]Field(nil), m.CompositePKFields...)
		}
		m.PK = m.CompositePKField
		if _, exists := seenForward["pk"]; !exists {
			seenForward["pk"] = struct{}{}
			m.Fields = append(m.Fields, m.CompositePKField)
		}
	}
	if m.PK == nil {
		for _, f := range m.ConcreteFields {
			if f.IsPrimaryKey() {
				m.PK = f
				break
			}
		}
	}
	if m.AutoField == nil {
		for _, f := range m.LocalConcreteFields {
			if f.IsAutoField() {
				m.AutoField = f
				break
			}
		}
	}

	m.forwardFieldMap = make(map[string]Field, len(m.Fields)*2+1)
	m.allFieldMap = make(map[string]any, len(m.Fields)*2+len(m.RelatedObjects)*2+1)
	for _, f := range m.Fields {
		m.forwardFieldMap[f.Name()] = f
		m.allFieldMap[f.Name()] = f
		if att := f.Attname(); att != "" {
			m.forwardFieldMap[att] = f
			m.allFieldMap[att] = f
		}
	}
	if m.CompositePKField != nil {
		m.forwardFieldMap["pk"] = m.CompositePKField
		m.allFieldMap["pk"] = m.CompositePKField
	}
	for _, rel := range m.RelatedObjects {
		if qn := rel.QueryName(); qn != "" {
			m.allFieldMap[qn] = rel
		}
	}
	for _, gr := range m.GenericRelations {
		if gr != nil && gr.Name != "" {
			m.allFieldMap[gr.Name] = gr
		}
	}
	for _, gfk := range m.GenericForeignKeys {
		if gfk != nil && gfk.Name != "" {
			m.allFieldMap[gfk.Name] = gfk
		}
	}
	for _, rgr := range m.ReverseGenericRelations {
		if rgr != nil && rgr.GenericRelation != nil && rgr.GenericRelation.RelatedQueryName != "" {
			m.allFieldMap[rgr.GenericRelation.RelatedQueryName] = rgr
		}
	}
}

// NonPKConcreteFieldNames returns the allowed Name and Attname values for update_fields.
func (m *ModelMeta) NonPKConcreteFieldNames() map[string]struct{} {
	pkSet := make(map[string]struct{})
	for _, pkf := range m.PKFields() {
		pkSet[pkf.Name()] = struct{}{}
		pkSet[pkf.Attname()] = struct{}{}
	}
	allowed := make(map[string]struct{})
	for _, f := range m.ConcreteFields {
		if f.IsPrimaryKey() {
			continue
		}
		if _, isPK := pkSet[f.Name()]; isPK {
			continue
		}
		allowed[f.Name()] = struct{}{}
		if f.Attname() != "" {
			allowed[f.Attname()] = struct{}{}
		}
	}
	return allowed
}

// --- Registered Callable Defaults ---

var (
	defaultCallbacksMu sync.RWMutex
	defaultCallbacks   = make(map[string]func() any)
)

func defaultCallbackKey(modelLabel, fieldName string) string {
	return strings.ToLower(strings.TrimSpace(modelLabel)) + "::" + strings.TrimSpace(fieldName)
}

// RegisterDefault registers a callable default value factory for a model field.
func RegisterDefault(modelLabel, fieldName string, fn func() any) {
	defaultCallbacksMu.Lock()
	defer defaultCallbacksMu.Unlock()
	if fn == nil {
		delete(defaultCallbacks, defaultCallbackKey(modelLabel, fieldName))
		return
	}
	defaultCallbacks[defaultCallbackKey(modelLabel, fieldName)] = fn
}

// GetRegisteredDefault retrieves a callable default registered via RegisterDefault.
func GetRegisteredDefault(modelLabel, fieldName string) (func() any, bool) {
	defaultCallbacksMu.RLock()
	defer defaultCallbacksMu.RUnlock()
	fn, ok := defaultCallbacks[defaultCallbackKey(modelLabel, fieldName)]
	return fn, ok
}

// ResolveModelLabel resolves a target model name ("self", "app.Model", or "Model")
// relative to sourceApp inside reg.
func ResolveModelLabel(reg *Registry, sourceApp, target string) (*ModelMeta, error) {
	if reg == nil {
		reg = DefaultRegistry
	}
	if target == "" {
		return nil, dberr.NewFieldError("empty target model", nil)
	}
	if strings.Contains(target, ".") {
		if m, ok := reg.GetModelByLabel(target); ok {
			return m, nil
		}
		return nil, dberr.NewFieldError(fmt.Sprintf("unknown target model %q", target), nil)
	}
	if sourceApp != "" {
		if m, ok := reg.GetModel(sourceApp, target); ok {
			return m, nil
		}
	}
	if m, ok := reg.GetModelByLabel(target); ok {
		return m, nil
	}
	return nil, dberr.NewFieldError(fmt.Sprintf("unknown target model %q (app %q)", target, sourceApp), nil)
}
