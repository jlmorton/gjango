package orm

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// DefaultRegistry is the global default model registry.
var DefaultRegistry = NewRegistry()

// Registry stores registered ModelMeta definitions and resolves cross-model
// relations, reverse accessors, and auto-created M2M through tables during Finalize.
type pendingSignalOpKey struct {
	signalPtr   any
	receiverKey any
	labelLower  string
}

type pendingSignalOp struct {
	key pendingSignalOpKey
	fn  func(*ModelMeta)
}

type Registry struct {
	mu             sync.RWMutex
	models         []*ModelMeta
	byLabel        map[string]*ModelMeta
	byLabelLower   map[string]*ModelMeta
	byTable        map[string]*ModelMeta
	finalized      bool
	modelsNotReady bool
	pendingOps     []pendingSignalOp
	Config         *Config
}

// NewRegistry creates a new isolated model Registry.
func NewRegistry() *Registry {
	return &Registry{
		byLabel:      make(map[string]*ModelMeta),
		byLabelLower: make(map[string]*ModelMeta),
		byTable:      make(map[string]*ModelMeta),
	}
}

// Register adds one or more ModelMeta definitions to the registry.
func (r *Registry) Register(metas ...*ModelMeta) error {
	r.mu.Lock()
	var newlyRegistered []*ModelMeta
	var resolvedOps []struct {
		fn   func(*ModelMeta)
		meta *ModelMeta
	}
	for _, meta := range metas {
		if meta == nil {
			continue
		}
		meta.registry = r
		meta.Normalize()
		if meta.AppLabel == "" || meta.ObjectName == "" {
			r.mu.Unlock()
			return dberr.NewFieldError("ModelMeta must define AppLabel and ObjectName", nil)
		}
		label := meta.Label()
		labelLower := meta.LabelLower()
		if existing, exists := r.byLabelLower[labelLower]; exists {
			if existing == meta {
				continue
			}
			r.mu.Unlock()
			return dberr.NewFieldError(fmt.Sprintf("model %q already registered", label), nil)
		}
		r.models = append(r.models, meta)
		r.byLabel[label] = meta
		r.byLabelLower[labelLower] = meta
		if !meta.Abstract && !meta.Proxy && meta.DBTable != "" {
			r.byTable[meta.DBTable] = meta
		}
		r.finalized = false
		newlyRegistered = append(newlyRegistered, meta)
		if len(r.pendingOps) > 0 {
			var remaining []pendingSignalOp
			for _, op := range r.pendingOps {
				if op.key.labelLower == labelLower {
					resolvedOps = append(resolvedOps, struct {
						fn   func(*ModelMeta)
						meta *ModelMeta
					}{fn: op.fn, meta: meta})
				} else {
					remaining = append(remaining, op)
				}
			}
			r.pendingOps = remaining
		}
	}
	r.mu.Unlock()

	for _, item := range resolvedOps {
		item.fn(item.meta)
	}
	for _, m := range newlyRegistered {
		if ClassPrepared.HasListeners(m) {
			_, _ = ClassPrepared.Send(m, ClassPreparedEvent{Sender: m})
		}
	}
	return nil
}

func (r *Registry) addPendingSignalOp(key pendingSignalOpKey, fn func(*ModelMeta)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pendingOps = append(r.pendingOps, pendingSignalOp{key: key, fn: fn})
}

func (r *Registry) removePendingSignalOp(key pendingSignalOpKey) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := 0; i < len(r.pendingOps); i++ {
		if r.pendingOps[i].key == key {
			r.pendingOps = append(r.pendingOps[:i], r.pendingOps[i+1:]...)
			i--
		}
	}
}

// PendingSignalOpsCount returns the number of unresolved lazy signal connections on r.
func (r *Registry) PendingSignalOpsCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.pendingOps)
}

// GetModel retrieves a ModelMeta by appLabel and modelName (case-insensitive).
func (r *Registry) GetModel(appLabel, modelName string) (*ModelMeta, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m, ok := r.byLabelLower[strings.ToLower(appLabel)+"."+strings.ToLower(modelName)]
	return m, ok
}

// GetModelByLabel retrieves a ModelMeta by "<app>.<Model>" or "<app>.<model>".
func (r *Registry) GetModelByLabel(label string) (*ModelMeta, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if m, ok := r.byLabel[label]; ok {
		return m, true
	}
	m, ok := r.byLabelLower[strings.ToLower(label)]
	return m, ok
}

// GetModelByTable retrieves a ModelMeta by database table name.
func (r *Registry) GetModelByTable(table string) (*ModelMeta, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m, ok := r.byTable[table]
	return m, ok
}

// AllModels returns all registered models in deterministic registration order.
func (r *Registry) AllModels() []*ModelMeta {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*ModelMeta, len(r.models))
	copy(out, r.models)
	return out
}

// IsFinalized reports whether Finalize has completed since the last Register call.
func (r *Registry) IsFinalized() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.finalized
}

// ModelsReady reports whether the registry models cache is ready.
func (r *Registry) ModelsReady() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return !r.modelsNotReady
}

// SetModelsReady sets whether the registry models cache is ready.
func (r *Registry) SetModelsReady(ready bool) {
	r.mu.Lock()
	r.modelsNotReady = !ready
	r.mu.Unlock()
}

// ClearCache clears cached relation trees on all registered models.
func (r *Registry) ClearCache() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, m := range r.models {
		if m != nil {
			m.relationTree = nil
			m.relationTreePopulated = false
		}
	}
}

func (r *Registry) populateRelationTrees() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, m := range r.models {
		if m == nil || m.Abstract {
			continue
		}
		m.relationTree = m.GetRelatedObjects(true, true)
		m.relationTreePopulated = true
	}
}

// Finalize resolves proxy chains, inheritance parents, foreign keys, reverse
// relations (RelatedObjects and ReverseManyToMany), and auto-created M2M through models.
func (r *Registry) Finalize() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.finalized {
		return nil
	}

	// Reset reverse relations and rebuild from forward declarations.
	for _, m := range r.models {
		m.RelatedObjects = nil
		m.ReverseManyToMany = nil
		m.ReverseGenericRelations = nil
		m.allReverseGenericRels = nil
		m.finalized = false
		m.Normalize()
	}

	// 1. Resolve proxy concrete models.
	for _, m := range r.models {
		if m.Proxy {
			if len(m.LocalFields) > 0 {
				return dberr.NewFieldError(fmt.Sprintf("Proxy model %q contains model fields.", m.ObjectName), nil)
			}
			concreteBases := make(map[*ModelMeta]struct{})
			for p := range m.Parents {
				if p == nil || p.Abstract {
					continue
				}
				c := p.GetConcreteModel()
				if c == nil && !p.Proxy {
					c = p
				}
				if c != nil {
					concreteBases[c] = struct{}{}
				}
			}
			if len(concreteBases) > 1 {
				return dberr.NewFieldError(fmt.Sprintf("Proxy model %q has more than one non-abstract model base class.", m.ObjectName), nil)
			}
			cur := m
			seen := map[*ModelMeta]bool{cur: true}
			for cur != nil && cur.Proxy {
				if cur.ProxyForModel == nil {
					// Check Parents if a parent was set without ProxyForModel.
					for p := range cur.Parents {
						cur.ProxyForModel = p
						break
					}
				}
				next := cur.ProxyForModel
				if next == nil || seen[next] {
					break
				}
				seen[next] = true
				cur = next
			}
			if cur == nil || cur.Proxy {
				return dberr.NewFieldError(fmt.Sprintf("Proxy model %q has no non-abstract model base class.", m.ObjectName), nil)
			}
			m.ConcreteModel = cur
			m.DBTable = cur.DBTable
		} else if m.ConcreteModel == nil {
			m.ConcreteModel = m
		}
	}

	// 2. Rebuild field collections after inheritance/proxy resolution (abstract -> concrete -> proxy).
	for _, m := range r.models {
		if m.Abstract {
			m.Normalize()
		}
	}
	for _, m := range r.models {
		if !m.Abstract && !m.Proxy {
			m.Normalize()
		}
	}
	for _, m := range r.models {
		if m.Proxy {
			m.Normalize()
		}
	}

	// Validate concrete inheritance field/parent_link clashes.
	for _, m := range r.models {
		if m.Abstract || m.Proxy {
			continue
		}
		for p, link := range m.Parents {
			if p == nil || p.Abstract {
				continue
			}
			if link == nil {
				autoName := p.ModelName + "_ptr"
				for _, lf := range m.LocalFields {
					if lf.Name() == autoName {
						return dberr.NewFieldError(fmt.Sprintf(
							"Auto-generated field '%s' in class '%s' for parent_link to base class '%s' clashes with declared field of the same name.",
							autoName, m.ObjectName, p.ObjectName,
						), nil)
					}
				}
			}
			for _, lf := range m.LocalFields {
				if lf == link {
					continue
				}
				if o2o, ok := lf.(*OneToOneField); ok && o2o.ParentLink {
					continue
				}
				for _, pf := range p.LocalConcreteFields {
					if pf.Name() == lf.Name() {
						return dberr.NewFieldError(fmt.Sprintf(
							"Local field '%s' in class '%s' clashes with field of the same name from base class '%s'.",
							lf.Name(), m.ObjectName, p.ObjectName,
						), nil)
					}
				}
			}
		}
	}

	// Snapshot initial models before adding auto-created through models.
	initialModels := make([]*ModelMeta, len(r.models))
	copy(initialModels, r.models)

	var autoThroughs []*ModelMeta

	// 3. Resolve ForeignKey / OneToOneField / ManyToManyField / GenericRelation relations.
	for _, m := range initialModels {
		if m.Abstract || m.Proxy {
			continue
		}
		for _, f := range m.LocalFields {
			switch relField := f.(type) {
			case *ForeignObject:
				if err := r.finalizeForeignObject(m, relField); err != nil {
					return err
				}
			case *ForeignKey:
				if strings.EqualFold(relField.TargetModel, "contenttypes.contenttype") && relField.TargetMeta == nil {
					if _, ok := r.byLabelLower["contenttypes.contenttype"]; !ok {
						ctMeta := ContentTypeMeta
						if r != DefaultRegistry {
							ctMeta = newContentTypeMeta()
						}
						ctMeta.registry = r
						r.models = append(r.models, ctMeta)
						r.byLabel[ctMeta.Label()] = ctMeta
						r.byLabelLower[ctMeta.LabelLower()] = ctMeta
						r.byTable[ctMeta.DBTable] = ctMeta
					}
				}
				if err := r.finalizeForeignKey(m, relField, false); err != nil {
					return err
				}
			case *OneToOneField:
				if err := r.finalizeForeignKey(m, &relField.ForeignKey, true); err != nil {
					return err
				}
			}
		}
		for _, gr := range m.GenericRelations {
			if gr == nil {
				continue
			}
			if gr.TargetMeta == nil || gr.TargetMeta.registry != r {
				resolved, err := r.resolveTargetLocked(m.AppLabel, m, gr.TargetModel)
				if err != nil {
					return fmt.Errorf("%s.%s: %w", m.Label(), gr.Name, err)
				}
				gr.TargetMeta = resolved
			}
			if gr.TargetMeta != nil && !m.Abstract {
				rel := &GenericRel{
					SourceMeta:      m,
					GenericRelation: gr,
				}
				gr.TargetMeta.allReverseGenericRels = append(gr.TargetMeta.allReverseGenericRels, rel)
				if gr.RelatedQueryName != "" && (gr.SourceMeta == nil || gr.SourceMeta == m) {
					gr.TargetMeta.ReverseGenericRelations = append(gr.TargetMeta.ReverseGenericRelations, rel)
				}
			}
		}
		for _, m2m := range m.ManyToMany {
			if m2m.ModelMeta() != nil && m2m.ModelMeta() != m {
				// Inherited M2M field: reverse relation already attached when parent finalized.
				continue
			}
			through, err := r.finalizeManyToMany(m, m2m)
			if err != nil {
				return err
			}
			if through != nil {
				autoThroughs = append(autoThroughs, through)
			}
		}
	}

	for _, m := range initialModels {
		if !m.Proxy {
			continue
		}
		for _, gr := range m.GenericRelations {
			if gr != nil && gr.TargetMeta != nil {
				gr.TargetMeta.allReverseGenericRels = append(gr.TargetMeta.allReverseGenericRels, &GenericRel{
					SourceMeta:      m,
					GenericRelation: gr,
				})
			}
		}
	}

	// Finalize any newly auto-created M2M through models so their FKs attach reverse relations.
	for _, tm := range autoThroughs {
		for _, f := range tm.LocalFields {
			if fk, ok := f.(*ForeignKey); ok {
				if err := r.finalizeForeignKey(tm, fk, false); err != nil {
					return err
				}
			}
		}
		tm.Normalize()
		tm.finalized = true
	}

	// Rebuild lookup maps on all models including newly populated RelatedObjects.
	for _, m := range r.models {
		if m.Proxy {
			concrete := m.GetConcreteModel()
			if concrete != nil && concrete != m {
				m.RelatedObjects = concrete.RelatedObjects
				m.ReverseManyToMany = concrete.ReverseManyToMany
			}
		} else if len(m.Parents) > 0 {
			for _, parent := range m.GetParentList() {
				for _, rel := range parent.RelatedObjects {
					if fk, ok := asFK(rel.Field()); ok && fk.ParentLink && !m.IsSubclass(rel.RelatedModel()) {
						continue
					}
					m.RelatedObjects = appendRelUnique(m.RelatedObjects, rel)
				}
				for _, m2m := range parent.ReverseManyToMany {
					already := false
					for _, ex := range m.ReverseManyToMany {
						if ex == m2m || (ex.FieldRel == m2m.FieldRel && ex.RelatedModelMeta == m2m.RelatedModelMeta) {
							already = true
							break
						}
					}
					if !already {
						m.ReverseManyToMany = append(m.ReverseManyToMany, m2m)
					}
				}
			}
		}
		m.rebuildFieldCollections()
		m.finalized = true
	}

	r.finalized = true
	return nil
}

func (r *Registry) resolveTargetLocked(sourceApp string, self *ModelMeta, target string) (*ModelMeta, error) {
	if strings.EqualFold(target, "self") {
		return self, nil
	}
	if strings.Contains(target, ".") {
		if m, ok := r.byLabel[target]; ok {
			return m, nil
		}
		if m, ok := r.byLabelLower[strings.ToLower(target)]; ok {
			return m, nil
		}
		return nil, dberr.NewFieldError(fmt.Sprintf("unknown target model %q", target), nil)
	}
	if sourceApp != "" {
		if m, ok := r.byLabelLower[strings.ToLower(sourceApp)+"."+strings.ToLower(target)]; ok {
			return m, nil
		}
	}
	// Fallback: search by ObjectName/ModelName across apps if unambiguous.
	lower := strings.ToLower(target)
	var matches []*ModelMeta
	for _, m := range r.models {
		if m.ModelName == lower || m.ObjectName == target {
			matches = append(matches, m)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	return nil, dberr.NewFieldError(fmt.Sprintf("unknown target model %q (app %q)", target, sourceApp), nil)
}

func (r *Registry) finalizeForeignObject(source *ModelMeta, fo *ForeignObject) error {
	var target *ModelMeta
	if fo.TargetMeta != nil && fo.TargetMeta.registry == r {
		target = fo.TargetMeta
	} else {
		targetName := fo.TargetModel
		if targetName == "" && fo.TargetMeta != nil {
			targetName = fo.TargetMeta.Label()
		}
		resolved, err := r.resolveTargetLocked(source.AppLabel, source, targetName)
		if err != nil {
			return fmt.Errorf("%s.%s: %w", source.Label(), fo.Name(), err)
		}
		target = resolved
		fo.TargetMeta = target
	}
	fo.Meta = source
	var toField Field
	if len(fo.ToFields) > 0 && fo.ToFields[0] != "" {
		if tf, err := target.GetField(fo.ToFields[0]); err == nil {
			toField = tf
		}
	}
	if toField == nil {
		toField = target.PK
	}
	fo.TargetField = toField

	relName := fo.RelatedName
	hidden := false
	if strings.HasSuffix(relName, "+") {
		hidden = true
	} else if relName != "" {
		relName = formatRelatedName(relName, source)
	} else if source.DefaultRelatedName != "" {
		relName = formatRelatedName(source.DefaultRelatedName, source)
	} else {
		relName = source.ModelName + "_set"
	}
	relQueryName := fo.RelatedQueryName
	if relQueryName != "" {
		relQueryName = formatRelatedName(relQueryName, source)
	} else if fo.RelatedName != "" && !hidden {
		relQueryName = formatRelatedName(fo.RelatedName, source)
	} else if source.DefaultRelatedName != "" && !hidden {
		relQueryName = formatRelatedName(source.DefaultRelatedName, source)
	} else {
		relQueryName = source.ModelName
	}

	concreteTarget := target.GetConcreteModel()
	if concreteTarget == nil {
		concreteTarget = target
	}
	fieldName := ""
	if toField != nil {
		fieldName = toField.Name()
	}
	rel := &ManyToOneRel{
		FieldRel:         fo,
		ModelMeta:        concreteTarget,
		RelatedModelMeta: source,
		FieldName:        fieldName,
		RelName:          relName,
		RelQueryName:     relQueryName,
		Hidden:           hidden,
	}
	fo.RemoteRel = rel
	concreteTarget.RelatedObjects = appendRelUnique(concreteTarget.RelatedObjects, rel)
	return nil
}

func (r *Registry) finalizeForeignKey(source *ModelMeta, fk *ForeignKey, isO2O bool) error {
	if fk.OnDelete == "" {
		return dberr.NewFieldError("on_delete must be callable.", nil)
	}
	var target *ModelMeta
	if fk.TargetMeta != nil && fk.TargetMeta.registry == r {
		target = fk.TargetMeta
	} else {
		targetName := fk.TargetModel
		if targetName == "" && fk.TargetMeta != nil {
			targetName = fk.TargetMeta.Label()
		}
		resolved, err := r.resolveTargetLocked(source.AppLabel, source, targetName)
		if err != nil {
			return fmt.Errorf("%s.%s: %w", source.Label(), fk.Name(), err)
		}
		target = resolved
		fk.TargetMeta = target
	}

	var toField Field
	if fk.ToField != "" {
		tf, err := target.GetField(fk.ToField)
		if err != nil {
			return fmt.Errorf("%s.%s: to_field %q: %w", source.Label(), fk.Name(), fk.ToField, err)
		}
		if tf.ModelMeta() != nil && tf.ModelMeta() != target.GetConcreteModel() {
			return dberr.NewFieldError(fmt.Sprintf("'%s.%s' refers to field '%s' which is not local to model '%s'.", source.Label(), fk.Name(), fk.ToField, target.Label()), nil)
		}
		toField = tf
	} else {
		toField = target.PK
	}
	if toField == nil {
		return dberr.NewFieldError(fmt.Sprintf("%s.%s: target model %s has no primary key", source.Label(), fk.Name(), target.Label()), nil)
	}
	fk.TargetField = toField

	if fk.FieldAttname == "" {
		fk.FieldAttname = fk.FieldName + "_" + toField.Attname()
	}
	if fk.DBColumn == "" {
		fk.DBColumn = fk.FieldAttname
	}

	relName := fk.RelatedName
	hidden := false
	if strings.HasSuffix(relName, "+") {
		hidden = true
	} else if relName != "" {
		relName = formatRelatedName(relName, source)
	} else if source.DefaultRelatedName != "" {
		relName = formatRelatedName(source.DefaultRelatedName, source)
	} else if isO2O {
		relName = source.ModelName
	} else {
		relName = source.ModelName + "_set"
	}
	relQueryName := fk.RelatedQueryName
	if relQueryName != "" {
		relQueryName = formatRelatedName(relQueryName, source)
	} else if fk.RelatedName != "" && !hidden {
		relQueryName = formatRelatedName(fk.RelatedName, source)
	} else if source.DefaultRelatedName != "" && !hidden {
		relQueryName = formatRelatedName(source.DefaultRelatedName, source)
	} else {
		relQueryName = source.ModelName
	}

	concreteTarget := target.GetConcreteModel()
	if concreteTarget == nil {
		concreteTarget = target
	}

	if isO2O {
		rel := &OneToOneRel{
			ManyToOneRel: ManyToOneRel{
				FieldRel:         fk,
				ModelMeta:        concreteTarget,
				RelatedModelMeta: source,
				FieldName:        toField.Name(),
				RelName:          relName,
				RelQueryName:     relQueryName,
				Hidden:           hidden,
			},
		}
		fk.RemoteRel = rel
		concreteTarget.RelatedObjects = appendRelUnique(concreteTarget.RelatedObjects, rel)
	} else {
		rel := &ManyToOneRel{
			FieldRel:         fk,
			ModelMeta:        concreteTarget,
			RelatedModelMeta: source,
			FieldName:        toField.Name(),
			RelName:          relName,
			RelQueryName:     relQueryName,
			Hidden:           hidden,
		}
		fk.RemoteRel = rel
		concreteTarget.RelatedObjects = appendRelUnique(concreteTarget.RelatedObjects, rel)
	}
	return nil
}

func (r *Registry) finalizeManyToMany(source *ModelMeta, m2m *ManyToManyField) (*ModelMeta, error) {
	var target *ModelMeta
	if m2m.TargetMeta != nil && m2m.TargetMeta.registry == r {
		target = m2m.TargetMeta
	} else {
		targetName := m2m.TargetModel
		if targetName == "" && m2m.TargetMeta != nil {
			targetName = m2m.TargetMeta.Label()
		}
		resolved, err := r.resolveTargetLocked(source.AppLabel, source, targetName)
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %w", source.Label(), m2m.Name(), err)
		}
		target = resolved
		m2m.TargetMeta = target
	}

	var autoThrough *ModelMeta
	if m2m.Through != nil && m2m.Through.AutoCreated && m2m.Through.registry != r {
		m2m.Through = nil
	}
	if m2m.Through == nil && m2m.ThroughModel != "" {
		resolvedThrough, err := r.resolveTargetLocked(source.AppLabel, source, m2m.ThroughModel)
		if err != nil {
			return nil, fmt.Errorf("%s.%s: through %q: %w", source.Label(), m2m.Name(), m2m.ThroughModel, err)
		}
		m2m.Through = resolvedThrough
	}

	if m2m.Through == nil {
		throughTable := m2m.DBTable
		if throughTable == "" {
			throughTable = source.DBTable + "_" + m2m.Name()
		}
		fromFieldName := source.ModelName
		toFieldName := target.ModelName
		if source == target {
			fromFieldName = "from_" + source.ModelName
			toFieldName = "to_" + target.ModelName
		}

		pkField := Field(NewAutoField("id"))
		if r.Config != nil && r.Config.DefaultAutoFieldFactory != nil {
			if customPK := r.Config.DefaultAutoFieldFactory("id"); customPK != nil {
				pkField = customPK
			}
		}
		fkFrom := NewForeignKey(fromFieldName, source.Label(), WithOnDelete(types.CASCADE), WithDBConstraint(m2m.DBConstraint), WithRelFieldOption(WithDBTablespace(m2m.DBTablespace)))
		fkFrom.TargetMeta = source
		fkTo := NewForeignKey(toFieldName, target.Label(), WithOnDelete(types.CASCADE), WithDBConstraint(m2m.DBConstraint), WithRelFieldOption(WithDBTablespace(m2m.DBTablespace)))
		fkTo.TargetMeta = target

		objName := source.ObjectName + "_" + m2m.Name()
		modelName := strings.ToLower(objName)
		throughMeta := &ModelMeta{
			AppLabel:       source.AppLabel,
			ModelName:      modelName,
			ObjectName:     objName,
			DBTable:        throughTable,
			DBTablespace:   source.DBTablespace,
			Managed:        source.Managed || target.Managed,
			ManagedSet:     true,
			AutoCreated:    true,
			PK:             pkField,
			LocalFields:    []Field{pkField, fkFrom, fkTo},
			UniqueTogether: [][]string{{fromFieldName, toFieldName}},
		}
		throughMeta.New = func() Model {
			return NewDynamicModel(throughMeta)
		}
		throughMeta.registry = r
		throughMeta.Normalize()

		label := throughMeta.Label()
		labelLower := throughMeta.LabelLower()
		if existing, ok := r.byLabelLower[labelLower]; ok {
			m2m.Through = existing
		} else {
			r.models = append(r.models, throughMeta)
			r.byLabel[label] = throughMeta
			r.byLabelLower[labelLower] = throughMeta
			if throughMeta.DBTable != "" {
				r.byTable[throughMeta.DBTable] = throughMeta
			}
			m2m.Through = throughMeta
			autoThrough = throughMeta
		}
		if m2m.ThroughFields[0] == "" {
			m2m.ThroughFields = [2]string{fromFieldName, toFieldName}
		}
	}

	relName := m2m.RelatedName
	hidden := strings.HasSuffix(relName, "+") || (source == target && m2m.Symmetrical)
	if relName != "" {
		relName = formatRelatedName(relName, source)
	} else if !hidden {
		if source.DefaultRelatedName != "" {
			relName = formatRelatedName(source.DefaultRelatedName, source)
		} else {
			relName = source.ModelName + "_set"
		}
	}
	relQueryName := m2m.RelatedQueryName
	if relQueryName != "" {
		relQueryName = formatRelatedName(relQueryName, source)
	} else if m2m.RelatedName != "" && !strings.HasSuffix(m2m.RelatedName, "+") {
		relQueryName = formatRelatedName(m2m.RelatedName, source)
	} else if source.DefaultRelatedName != "" && !hidden {
		relQueryName = formatRelatedName(source.DefaultRelatedName, source)
	} else {
		relQueryName = source.ModelName
	}

	rel := &ManyToManyRel{
		FieldRel:         m2m,
		ModelMeta:        target,
		RelatedModelMeta: source,
		Through:          m2m.Through,
		ThroughFields:    m2m.ThroughFields,
		Symmetrical:      m2m.Symmetrical,
		RelName:          relName,
		RelQueryName:     relQueryName,
		Hidden:           hidden,
	}
	m2m.RemoteRel = rel
	target.RelatedObjects = appendRelUnique(target.RelatedObjects, rel)
	target.ReverseManyToMany = append(target.ReverseManyToMany, rel)
	return autoThrough, nil
}

func appendRelUnique(list []ReverseRelation, rel ReverseRelation) []ReverseRelation {
	for _, existing := range list {
		if existing == rel || (existing.Field() == rel.Field() && existing.RelatedModel() == rel.RelatedModel()) {
			return list
		}
	}
	return append(list, rel)
}

func formatRelatedName(tmpl string, source *ModelMeta) string {
	r := strings.NewReplacer(
		"%(app_label)s", source.AppLabel,
		"%(class)s", source.ModelName,
		"%(model_name)s", source.ModelName,
	)
	return r.Replace(tmpl)
}

// sortedModelLabels helper for deterministic diagnostics.
func sortedModelLabels(models []*ModelMeta) []string {
	labels := make([]string, len(models))
	for i, m := range models {
		labels[i] = m.Label()
	}
	sort.Strings(labels)
	return labels
}

// CheckError represents a Django-style system check error on a model or field.
type CheckError struct {
	ID   string
	Msg  string
	Hint string
	Obj  any
}

// CheckModel runs Django-style model and relation checks (models.E006, fields.E302, fields.E303) on m.
func (r *Registry) CheckModel(m *ModelMeta) []CheckError {
	if m == nil {
		return nil
	}
	var errs []CheckError

	// 1. Check abstract ancestor fields vs concrete ancestor fields (models.E006).
	concreteAncestors := make([]*ModelMeta, 0)
	directConcrete := make(map[*ModelMeta]struct{})
	for p := range m.Parents {
		if p != nil && !p.Abstract {
			directConcrete[p] = struct{}{}
		}
	}
	for _, p := range m.GetParentList() {
		if p != nil && !p.Abstract {
			concreteAncestors = append(concreteAncestors, p)
		}
	}

	// Map field name -> concrete ancestor owning it.
	concreteFields := make(map[string]*ModelMeta)
	for _, cp := range concreteAncestors {
		for _, cf := range cp.LocalConcreteFields {
			if _, exists := concreteFields[cf.Name()]; !exists {
				concreteFields[cf.Name()] = cp
			}
		}
	}

	// Check local fields clashing with indirect concrete ancestors (via abstract intermediate).
	for _, lf := range m.LocalFields {
		if cp, ok := concreteFields[lf.Name()]; ok {
			if _, isDirect := directConcrete[cp]; !isDirect {
				errs = append(errs, CheckError{
					ID:  "models.E006",
					Msg: fmt.Sprintf("The field '%s' clashes with the field '%s' from model '%s'.", lf.Name(), lf.Name(), cp.LabelLower()),
					Obj: lf,
				})
			}
		}
	}

	// Check FK fields with unique=True (fields.W342).
	for _, lf := range m.LocalFields {
		if fk, ok := lf.(*ForeignKey); ok && fk.IsUnique() {
			errs = append(errs, CheckError{
				ID:  "fields.W342",
				Msg: "Setting unique=True on a ForeignKey has the same effect as using a OneToOneField.",
				Obj: lf,
			})
		}
	}

	// Check direct/inherited abstract parent fields overridden/shadowing concrete parent fields (e.g. AnotherChild(AbstractParent, ConcreteParent)).
	for _, p := range m.GetParentList() {
		if p == nil || !p.Abstract {
			continue
		}
		for _, af := range p.LocalFields {
			if _, removed := m.RemovedFields[af.Name()]; removed {
				continue
			}
			// Only report if a direct local field on m did not push down or resolve this, OR if p came before a concrete ancestor.
			if cp, ok := concreteFields[af.Name()]; ok {
				// Find order of p vs cp in ParentOrder.
				pIdx, cpIdx := -1, -1
				for i, po := range m.orderedParents() {
					if po == p {
						pIdx = i
					}
					if po == cp {
						cpIdx = i
					}
				}
				if pIdx != -1 && cpIdx != -1 && pIdx < cpIdx {
					errs = append(errs, CheckError{
						ID:  "models.E006",
						Msg: fmt.Sprintf("The field '%s' clashes with the field '%s' from model '%s'.", af.Name(), af.Name(), cp.LabelLower()),
						Obj: af,
					})
				}
			}
		}
	}

	// 2. Check attname clashes among fields on m (e.g., FK 'foo' vs integer 'foo_id').
	for _, f1 := range m.ConcreteFields {
		for _, f2 := range m.ConcreteFields {
			if f1 == f2 {
				continue
			}
			if f1.Name() == f2.Attname() && f1.Name() != f2.Name() {
				errs = append(errs, CheckError{
					ID:  "models.E006",
					Msg: fmt.Sprintf("The field '%s' clashes with the field '%s' from model '%s'.", f1.Name(), f2.Name(), m.LabelLower()),
					Obj: f1,
				})
			}
		}
	}

	// 3. Check reverse accessor / query name clashes (fields.E302 / fields.E303).
	for _, f := range m.LocalFields {
		var fk *ForeignKey
		switch v := f.(type) {
		case *ForeignKey:
			fk = v
		case *OneToOneField:
			fk = &v.ForeignKey
		}
		if fk == nil || fk.TargetMeta == nil || fk.RemoteRel == nil || fk.RemoteRel.IsHidden() {
			continue
		}
		target := fk.TargetMeta.GetConcreteModel()
		if target == nil {
			target = fk.TargetMeta
		}
		acc := fk.RemoteRel.AccessorName()
		qname := fk.RemoteRel.QueryName()
		if _, err := target.GetField(acc); err == nil {
			errs = append(errs, CheckError{
				ID:  "fields.E302",
				Msg: fmt.Sprintf("Reverse accessor '%s.%s' for '%s.%s' clashes with field name '%s.%s'.", target.ObjectName, acc, m.LabelLower(), fk.Name(), target.LabelLower(), acc),
				Obj: f,
			})
		}
		if _, err := target.GetField(qname); err == nil {
			errs = append(errs, CheckError{
				ID:  "fields.E303",
				Msg: fmt.Sprintf("Reverse query name for '%s.%s' clashes with field name '%s.%s'.", m.LabelLower(), fk.Name(), target.LabelLower(), qname),
				Obj: f,
			})
		}
	}

	errs = append(errs, checkModelConstraints(m)...)
	return errs
}

// TruncateDefaultTableNames truncates default and auto-created M2M DBTable names
// to b.Operations().MaxNameLength() matching Django's Options._prepare and
// ManyToManyField._get_m2m_db_table.
func (r *Registry) TruncateDefaultTableNames(b backend.Backend) {
	if r == nil || b == nil || b.Operations() == nil {
		return
	}
	maxLen := b.Operations().MaxNameLength()
	if maxLen <= 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, m := range r.models {
		if m == nil || m.AutoCreated {
			continue
		}
		defaultName := m.AppLabel + "_" + m.ModelName
		if m.DBTable == defaultName && len(m.DBTable) > maxLen {
			oldName := m.DBTable
			newName := b.Operations().TruncateName(oldName, maxLen)
			if newName != oldName {
				delete(r.byTable, oldName)
				m.DBTable = newName
				r.byTable[newName] = m
			}
		}
	}
	for _, m := range r.models {
		if m == nil || m.AutoCreated {
			continue
		}
		for _, m2m := range m.LocalManyToMany {
			if m2m != nil && m2m.Through != nil && m2m.Through.AutoCreated {
				base := strings.Trim(m.DBTable, `"`) + "_" + m2m.Name()
				newName := b.Operations().TruncateName(base, maxLen)
				if newName != m2m.Through.DBTable {
					delete(r.byTable, m2m.Through.DBTable)
					m2m.Through.DBTable = newName
					r.byTable[newName] = m2m.Through
				}
			}
		}
	}
}
