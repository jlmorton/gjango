package migrations

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
)

// MigrationKey uniquely identifies a migration by (App, Name).
type MigrationKey struct {
	App  string
	Name string
}

func (k MigrationKey) String() string {
	return k.App + "." + k.Name
}

// TupleString returns Python-tuple formatting "('app', 'name')" matching Django's Node.__str__.
func (k MigrationKey) TupleString() string {
	return fmt.Sprintf("('%s', '%s')", k.App, k.Name)
}

// --- Migration Error Types ---

// CycleError indicates a circular dependency in the migration graph.
type CycleError struct {
	Cycle []MigrationKey
}

func (e *CycleError) Error() string {
	parts := make([]string, len(e.Cycle))
	for i, k := range e.Cycle {
		parts[i] = k.String()
	}
	return "circular dependency detected: " + strings.Join(parts, " -> ")
}

// NodeNotFoundError indicates a reference to a nonexistent migration node.
type NodeNotFoundError struct {
	Message string
	Node    MigrationKey
	Origin  *MigrationKey
}

func (e *NodeNotFoundError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("migration node %s not found", e.Node)
}

// Repr returns the Python-style representation matching Django's NodeNotFoundError.__repr__.
func (e *NodeNotFoundError) Repr() string {
	return fmt.Sprintf("NodeNotFoundError(%s)", e.Node.TupleString())
}

// InvalidMigrationPlanError indicates an invalid migration plan (e.g. mixed forwards/backwards).
type InvalidMigrationPlanError struct {
	Message string
	Plan    []PlanStep
}

func (e *InvalidMigrationPlanError) Error() string {
	return e.Message
}

// IrreversibleError indicates an attempt to unapply an irreversible migration operation.
type IrreversibleError struct {
	Message string
}

func (e *IrreversibleError) Error() string {
	return e.Message
}

// MigrationSchemaMissingError indicates a failure creating or inspecting django_migrations.
type MigrationSchemaMissingError struct {
	Message string
	Err     error
}

func (e *MigrationSchemaMissingError) Error() string {
	return e.Message
}

func (e *MigrationSchemaMissingError) Unwrap() error {
	return e.Err
}

// InconsistentMigrationHistoryError indicates an applied migration has an unapplied dependency.
type InconsistentMigrationHistoryError struct {
	Message string
}

func (e *InconsistentMigrationHistoryError) Error() string {
	return e.Message
}

// --- Migration ---

// Migration represents a single schema/data migration unit for an app.
type Migration struct {
	AppLabel     string
	Name         string
	Dependencies []MigrationKey
	RunBefore    []MigrationKey
	Replaces     []MigrationKey
	Operations   []Operation
	Initial      *bool
	Atomic       *bool // nil defaults to true (matching Django Migration.atomic = True)
}

// NewMigration constructs a Migration with Atomic defaulting to true.
func NewMigration(appLabel, name string, ops ...Operation) *Migration {
	return &Migration{
		AppLabel:   appLabel,
		Name:       name,
		Operations: ops,
		Atomic:     Bool(true),
	}
}

// Key returns MigrationKey{App: m.AppLabel, Name: m.Name}.
func (m *Migration) Key() MigrationKey {
	return MigrationKey{App: m.AppLabel, Name: m.Name}
}

// IsAtomic reports whether this migration should execute atomically (defaults to true).
func (m *Migration) IsAtomic() bool {
	if m == nil || m.Atomic == nil {
		return true
	}
	return *m.Atomic
}

// String returns "<app_label>.<name>".
func (m *Migration) String() string {
	return fmt.Sprintf("%s.%s", m.AppLabel, m.Name)
}

var nonWordRe = regexp.MustCompile(`\W+`)

// SuggestName returns a suggested filename suffix for the migration, matching
// Django 5.2's Migration.suggest_name().
func (m *Migration) SuggestName() string {
	if m != nil && m.Initial != nil && *m.Initial {
		return "initial"
	}
	if m == nil || len(m.Operations) == 0 {
		return "auto_" + time.Now().Format("20060102_1504")
	}
	fragments := make([]string, 0, len(m.Operations))
	for _, op := range m.Operations {
		if op == nil {
			continue
		}
		raw := op.MigrationNameFragment()
		if raw != "" {
			fragments = append(fragments, nonWordRe.ReplaceAllString(raw, "_"))
		}
	}
	if len(fragments) == 0 || len(fragments) != len(m.Operations) {
		return "auto_" + time.Now().Format("20060102_1504")
	}
	name := fragments[0]
	for _, frag := range fragments[1:] {
		candidate := name + "_" + frag
		if len(candidate) > 52 {
			name += "_and_more"
			break
		}
		name = candidate
	}
	return name
}

// MutateState applies all operations' StateForwards to projectState.
// If preserve is true, projectState is cloned first without mutating the input.
func (m *Migration) MutateState(projectState *ProjectState, preserve bool) (*ProjectState, error) {
	newState := projectState
	if preserve {
		newState = projectState.Clone()
	}
	for _, op := range m.Operations {
		if err := op.StateForwards(m.AppLabel, newState); err != nil {
			return nil, fmt.Errorf("%s (%s): %w", m.String(), op.Describe(), err)
		}
	}
	return newState, nil
}

// Apply executes all operations forwards against schemaEditor, mutating and returning projectState.
func (m *Migration) Apply(ctx context.Context, projectState *ProjectState, schemaEditor backend.SchemaEditor) (*ProjectState, error) {
	me := asMigrationEditor(schemaEditor)
	for _, op := range m.Operations {
		oldState := projectState.Clone()
		if err := op.StateForwards(m.AppLabel, projectState); err != nil {
			return nil, fmt.Errorf("%s (%s): %w", m.String(), op.Describe(), err)
		}

		opAtomic := op.Atomic()
		atomicOperation := (opAtomic != nil && *opAtomic) || (m.IsAtomic() && opAtomic == nil)

		if me != nil && !me.atomicMigration && atomicOperation && me.DB() != nil {
			if err := conn.Atomic(ctx, me.DB(), conn.AtomicOptions{}, func(txCtx context.Context) error {
				return op.DatabaseForwards(txCtx, m.AppLabel, me.withContext(txCtx), oldState, projectState)
			}); err != nil {
				return nil, fmt.Errorf("%s (%s): %w", m.String(), op.Describe(), err)
			}
		} else {
			if err := op.DatabaseForwards(ctx, m.AppLabel, schemaEditor, oldState, projectState); err != nil {
				return nil, fmt.Errorf("%s (%s): %w", m.String(), op.Describe(), err)
			}
		}
	}
	return projectState, nil
}

// Unapply executes all operations backwards against schemaEditor, returning the pre-migration ProjectState.
// projectState must represent the state immediately BEFORE this migration was applied.
func (m *Migration) Unapply(ctx context.Context, projectState *ProjectState, schemaEditor backend.SchemaEditor) (*ProjectState, error) {
	type reverseStep struct {
		op        Operation
		fromState *ProjectState
		toState   *ProjectState
	}

	steps := make([]reverseStep, 0, len(m.Operations))
	newState := projectState
	for _, op := range m.Operations {
		if !op.Reversible() {
			return nil, &IrreversibleError{
				Message: fmt.Sprintf("operation %s in %s is not reversible", op.Describe(), m.String()),
			}
		}
		newState = newState.Clone()
		oldState := newState.Clone()
		if err := op.StateForwards(m.AppLabel, newState); err != nil {
			return nil, fmt.Errorf("%s (%s): %w", m.String(), op.Describe(), err)
		}
		steps = append(steps, reverseStep{
			op:        op,
			fromState: newState,
			toState:   oldState,
		})
	}

	me := asMigrationEditor(schemaEditor)
	for i := len(steps) - 1; i >= 0; i-- {
		step := steps[i]
		opAtomic := step.op.Atomic()
		atomicOperation := (opAtomic != nil && *opAtomic) || (m.IsAtomic() && opAtomic == nil)

		if me != nil && !me.atomicMigration && atomicOperation && me.DB() != nil {
			if err := conn.Atomic(ctx, me.DB(), conn.AtomicOptions{}, func(txCtx context.Context) error {
				return step.op.DatabaseBackwards(txCtx, m.AppLabel, me.withContext(txCtx), step.fromState, step.toState)
			}); err != nil {
				return nil, fmt.Errorf("%s (%s): %w", m.String(), step.op.Describe(), err)
			}
		} else {
			if err := step.op.DatabaseBackwards(ctx, m.AppLabel, schemaEditor, step.fromState, step.toState); err != nil {
				return nil, fmt.Errorf("%s (%s): %w", m.String(), step.op.Describe(), err)
			}
		}
	}
	return projectState, nil
}

// --- GraphNode & MigrationGraph ---

// GraphNode represents a node in MigrationGraph with directed edges to parents and children.
type GraphNode struct {
	Key          MigrationKey
	Parents      map[MigrationKey]*GraphNode
	Children     map[MigrationKey]*GraphNode
	IsDummy      bool
	Origin       *MigrationKey
	ErrorMessage string
}

func newGraphNode(key MigrationKey) *GraphNode {
	return &GraphNode{
		Key:      key,
		Parents:  make(map[MigrationKey]*GraphNode),
		Children: make(map[MigrationKey]*GraphNode),
	}
}

func (n *GraphNode) addChild(child *GraphNode) {
	n.Children[child.Key] = child
}

func (n *GraphNode) addParent(parent *GraphNode) {
	n.Parents[parent.Key] = parent
}

// String returns the tuple string representation matching Django's Node.__str__.
func (n *GraphNode) String() string {
	return n.Key.TupleString()
}

// Repr returns the representation matching Django's Node.__repr__ / DummyNode.__repr__.
func (n *GraphNode) Repr() string {
	if n.IsDummy {
		return fmt.Sprintf("<DummyNode: %s>", n.Key.TupleString())
	}
	return fmt.Sprintf("<Node: %s>", n.Key.TupleString())
}

// MigrationGraph represents the directed acyclic graph of migrations and their dependencies.
type MigrationGraph struct {
	Nodes        map[MigrationKey]*Migration
	NodeMap      map[MigrationKey]*GraphNode
	Replacements map[MigrationKey]*Migration
}

func (g *MigrationGraph) edgeCount() int {
	edges := 0
	for _, n := range g.NodeMap {
		edges += len(n.Parents)
	}
	return edges
}

// String returns "Graph: <N> nodes, <E> edges".
func (g *MigrationGraph) String() string {
	return fmt.Sprintf("Graph: %d nodes, %d edges", len(g.Nodes), g.edgeCount())
}

// Repr returns "<MigrationGraph: nodes=<N>, edges=<E>>".
func (g *MigrationGraph) Repr() string {
	return fmt.Sprintf("<MigrationGraph: nodes=%d, edges=%d>", len(g.Nodes), g.edgeCount())
}

// NewMigrationGraph constructs an empty MigrationGraph.
func NewMigrationGraph() *MigrationGraph {
	return &MigrationGraph{
		Nodes:        make(map[MigrationKey]*Migration),
		NodeMap:      make(map[MigrationKey]*GraphNode),
		Replacements: make(map[MigrationKey]*Migration),
	}
}

// Contains reports whether key is present in the graph as a concrete migration node.
func (g *MigrationGraph) Contains(key MigrationKey) bool {
	m, ok := g.Nodes[key]
	return ok && m != nil
}

// AddNode adds a migration node to the graph.
func (g *MigrationGraph) AddNode(key MigrationKey, migration *Migration) error {
	if _, exists := g.NodeMap[key]; exists {
		return fmt.Errorf("duplicate migration node %s", key)
	}
	g.NodeMap[key] = newGraphNode(key)
	g.Nodes[key] = migration
	return nil
}

// AddDummyNode adds a placeholder node for an unresolved dependency reference.
func (g *MigrationGraph) AddDummyNode(key MigrationKey, origin *MigrationKey, errMsg string) {
	n := newGraphNode(key)
	n.IsDummy = true
	n.Origin = origin
	n.ErrorMessage = errMsg
	g.NodeMap[key] = n
	g.Nodes[key] = nil
}

// AddDependency adds a directed edge parent -> child (child depends on parent).
func (g *MigrationGraph) AddDependency(origin *MigrationKey, child, parent MigrationKey, skipValidation bool) error {
	originStr := "<nil>"
	if origin != nil {
		originStr = origin.String()
	}
	if _, ok := g.Nodes[child]; !ok {
		msg := fmt.Sprintf("Migration %s dependencies reference nonexistent child node %s", originStr, child.TupleString())
		g.AddDummyNode(child, origin, msg)
	}
	if _, ok := g.Nodes[parent]; !ok {
		msg := fmt.Sprintf("Migration %s dependencies reference nonexistent parent node %s", originStr, parent.TupleString())
		g.AddDummyNode(parent, origin, msg)
	}
	g.NodeMap[child].addParent(g.NodeMap[parent])
	g.NodeMap[parent].addChild(g.NodeMap[child])
	if !skipValidation {
		return g.ValidateConsistency()
	}
	return nil
}

// RemoveReplacedNodes removes each replaced node and repoints external dependencies to replacement.
func (g *MigrationGraph) RemoveReplacedNodes(replacement MigrationKey, replaced []MigrationKey) error {
	replacementNode, ok := g.NodeMap[replacement]
	if !ok {
		return &NodeNotFoundError{
			Message: fmt.Sprintf("Unable to find replacement node %s. It was either never added to the migration graph, or has been removed.", replacement.TupleString()),
			Node:    replacement,
		}
	}
	replacedSet := make(map[MigrationKey]struct{}, len(replaced))
	for _, rk := range replaced {
		replacedSet[rk] = struct{}{}
	}
	for _, rk := range replaced {
		delete(g.Nodes, rk)
		replacedNode, exists := g.NodeMap[rk]
		if !exists {
			continue
		}
		delete(g.NodeMap, rk)
		for childKey, child := range replacedNode.Children {
			delete(child.Parents, rk)
			if _, inReplaced := replacedSet[childKey]; !inReplaced {
				replacementNode.addChild(child)
				child.addParent(replacementNode)
			}
		}
		for parentKey, parent := range replacedNode.Parents {
			delete(parent.Children, rk)
			if _, inReplaced := replacedSet[parentKey]; !inReplaced {
				replacementNode.addParent(parent)
				parent.addChild(replacementNode)
			}
		}
	}
	return nil
}

// RemoveReplacementNode removes a partially-applied squashed replacement node and remaps its
// children back to the latest replaced nodes.
func (g *MigrationGraph) RemoveReplacementNode(replacement MigrationKey, replaced []MigrationKey) error {
	delete(g.Nodes, replacement)
	replacementNode, ok := g.NodeMap[replacement]
	if !ok {
		return &NodeNotFoundError{
			Message: fmt.Sprintf("Unable to remove replacement node %s. It was either never added to the migration graph, or has been removed already.", replacement.TupleString()),
			Node:    replacement,
		}
	}
	delete(g.NodeMap, replacement)

	replacedNodes := make(map[MigrationKey]*GraphNode)
	replacedParents := make(map[MigrationKey]struct{})
	for _, key := range replaced {
		if n, exists := g.NodeMap[key]; exists {
			replacedNodes[key] = n
			for pk := range n.Parents {
				replacedParents[pk] = struct{}{}
			}
		}
	}
	for pk := range replacedParents {
		delete(replacedNodes, pk)
	}

	for _, child := range replacementNode.Children {
		delete(child.Parents, replacement)
		for _, rn := range replacedNodes {
			rn.addChild(child)
			child.addParent(rn)
		}
	}
	for _, parent := range replacementNode.Parents {
		delete(parent.Children, replacement)
	}
	return nil
}

// ValidateConsistency ensures no dummy (nonexistent dependency) nodes remain in the graph.
func (g *MigrationGraph) ValidateConsistency() error {
	keys := g.sortedNodeMapKeys()
	for _, k := range keys {
		n := g.NodeMap[k]
		if n.IsDummy {
			return &NodeNotFoundError{
				Message: n.ErrorMessage,
				Node:    n.Key,
				Origin:  n.Origin,
			}
		}
	}
	return nil
}

// EnsureNotCyclic verifies the graph contains no cycles, returning *CycleError otherwise.
func (g *MigrationGraph) EnsureNotCyclic() error {
	todo := make(map[MigrationKey]struct{}, len(g.Nodes))
	for k := range g.Nodes {
		todo[k] = struct{}{}
	}
	ordered := g.sortedNodeKeys()
	for _, start := range ordered {
		if _, ok := todo[start]; !ok {
			continue
		}
		delete(todo, start)
		stack := []MigrationKey{start}
		inStack := map[MigrationKey]int{start: 0}

		for len(stack) > 0 {
			top := stack[len(stack)-1]
			node := g.NodeMap[top]
			advanced := false
			for _, childKey := range sortedGraphNodeKeys(node.Children) {
				if idx, onStack := inStack[childKey]; onStack {
					cycle := append([]MigrationKey(nil), stack[idx:]...)
					return &CycleError{Cycle: cycle}
				}
				if _, remaining := todo[childKey]; remaining {
					delete(todo, childKey)
					inStack[childKey] = len(stack)
					stack = append(stack, childKey)
					advanced = true
					break
				}
			}
			if !advanced {
				popped := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				delete(inStack, popped)
			}
		}
	}
	return nil
}

// ForwardsPlan returns the topological list of migrations to apply ending with target.
func (g *MigrationGraph) ForwardsPlan(target MigrationKey) ([]MigrationKey, error) {
	if _, ok := g.Nodes[target]; !ok {
		return nil, &NodeNotFoundError{
			Message: fmt.Sprintf("Node %s not a valid node", target.TupleString()),
			Node:    target,
		}
	}
	return g.IterativeDFS(g.NodeMap[target], true), nil
}

// BackwardsPlan returns the topological list of migrations to unapply ending with target.
func (g *MigrationGraph) BackwardsPlan(target MigrationKey) ([]MigrationKey, error) {
	if _, ok := g.Nodes[target]; !ok {
		return nil, &NodeNotFoundError{
			Message: fmt.Sprintf("Node %s not a valid node", target.TupleString()),
			Node:    target,
		}
	}
	return g.IterativeDFS(g.NodeMap[target], false), nil
}

// IterativeDFS performs iterative depth-first traversal from start along parents (forwards=true)
// or children (forwards=false), returning keys in dependency order.
func (g *MigrationGraph) IterativeDFS(start *GraphNode, forwards bool) []MigrationKey {
	if start == nil {
		return nil
	}
	type frame struct {
		node      *GraphNode
		processed bool
	}
	var visited []MigrationKey
	visitedSet := make(map[MigrationKey]struct{})
	stack := []frame{{node: start, processed: false}}

	for len(stack) > 0 {
		top := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if _, seen := visitedSet[top.node.Key]; seen {
			continue
		}
		if top.processed {
			visitedSet[top.node.Key] = struct{}{}
			visited = append(visited, top.node.Key)
			continue
		}
		stack = append(stack, frame{node: top.node, processed: true})
		adj := top.node.Parents
		if !forwards {
			adj = top.node.Children
		}
		for _, k := range sortedGraphNodeKeys(adj) {
			stack = append(stack, frame{node: adj[k], processed: false})
		}
	}
	return visited
}

// RootNodes returns all nodes with no same-app parents. Pass "" for all apps.
func (g *MigrationGraph) RootNodes(app string) []MigrationKey {
	var roots []MigrationKey
	for key := range g.Nodes {
		if app != "" && key.App != app {
			continue
		}
		node := g.NodeMap[key]
		hasSameAppParent := false
		for pk := range node.Parents {
			if pk.App == key.App {
				hasSameAppParent = true
				break
			}
		}
		if !hasSameAppParent {
			roots = append(roots, key)
		}
	}
	sortMigrationKeys(roots)
	return roots
}

// LeafNodes returns all nodes with no same-app children. Pass "" for all apps.
func (g *MigrationGraph) LeafNodes(app string) []MigrationKey {
	var leaves []MigrationKey
	for key := range g.Nodes {
		if app != "" && key.App != app {
			continue
		}
		node := g.NodeMap[key]
		hasSameAppChild := false
		for ck := range node.Children {
			if ck.App == key.App {
				hasSameAppChild = true
				break
			}
		}
		if !hasSameAppChild {
			leaves = append(leaves, key)
		}
	}
	sortMigrationKeys(leaves)
	return leaves
}

// MakeState builds a ProjectState at the given migration nodes (or all LeafNodes if nodes is empty).
// If atEnd is false, returns the state immediately before the specified nodes are applied.
func (g *MigrationGraph) MakeState(nodes []MigrationKey, atEnd bool, realApps []string) (*ProjectState, error) {
	if len(nodes) == 0 {
		nodes = g.LeafNodes("")
	}
	if len(nodes) == 0 {
		return NewProjectState(), nil
	}
	state := NewProjectState()
	for _, app := range realApps {
		state.RealApps[app] = struct{}{}
	}

	targetSet := make(map[MigrationKey]struct{}, len(nodes))
	for _, n := range nodes {
		targetSet[n] = struct{}{}
	}

	var plan []MigrationKey
	seen := make(map[MigrationKey]struct{})
	for _, node := range nodes {
		fp, err := g.ForwardsPlan(node)
		if err != nil {
			return nil, err
		}
		for _, step := range fp {
			if _, ok := seen[step]; ok {
				continue
			}
			if !atEnd {
				if _, isTarget := targetSet[step]; isTarget {
					continue
				}
			}
			seen[step] = struct{}{}
			plan = append(plan, step)
		}
	}

	for _, key := range plan {
		m := g.Nodes[key]
		if m == nil {
			continue
		}
		var err error
		state, err = m.MutateState(state, false)
		if err != nil {
			return nil, err
		}
	}
	return state, nil
}

// BuildFromMigrations populates g from a slice of migrations, wiring Dependencies,
// RunBefore, and Replaces (respecting applied records when replaceMigrations is true).
func (g *MigrationGraph) BuildFromMigrations(migrations []*Migration, applied map[MigrationKey]MigrationRecord, replaceMigrations bool) error {
	*g = *NewMigrationGraph()

	byKey := make(map[MigrationKey]*Migration, len(migrations))
	for _, m := range migrations {
		if m == nil {
			continue
		}
		k := m.Key()
		byKey[k] = m
		if err := g.AddNode(k, m); err != nil {
			return err
		}
		if len(m.Replaces) > 0 {
			g.Replacements[k] = m
		}
	}

	keys := g.sortedNodeKeys()
	// 1. Internal (same-app) dependencies first so __first__ resolves accurately.
	for _, k := range keys {
		m := byKey[k]
		for _, dep := range m.Dependencies {
			if dep.App == k.App && dep.Name != "__first__" {
				if err := g.AddDependency(&k, k, dep, true); err != nil {
					return err
				}
			}
		}
	}

	// 2. External dependencies and RunBefore edges.
	for _, k := range keys {
		m := byKey[k]
		for _, dep := range m.Dependencies {
			if dep.App == k.App && dep.Name != "__first__" {
				continue
			}
			resolved, skip := g.resolveSymbolicKey(dep, k.App)
			if skip {
				continue
			}
			if err := g.AddDependency(&k, k, resolved, true); err != nil {
				return err
			}
		}
		for _, rb := range m.RunBefore {
			resolved, skip := g.resolveSymbolicKey(rb, k.App)
			if skip {
				continue
			}
			if err := g.AddDependency(&k, resolved, k, true); err != nil {
				return err
			}
		}
	}

	// 3. Squash replacements.
	if replaceMigrations {
		repKeys := make([]MigrationKey, 0, len(g.Replacements))
		for k := range g.Replacements {
			repKeys = append(repKeys, k)
		}
		sortMigrationKeys(repKeys)
		for _, repKey := range repKeys {
			m := g.Replacements[repKey]
			appliedCount := 0
			for _, target := range m.Replaces {
				if _, ok := applied[target]; ok {
					appliedCount++
				}
			}
			allApplied := appliedCount == len(m.Replaces)
			noneApplied := appliedCount == 0
			if allApplied || noneApplied {
				if err := g.RemoveReplacedNodes(repKey, m.Replaces); err != nil {
					return err
				}
			} else {
				if err := g.RemoveReplacementNode(repKey, m.Replaces); err != nil {
					return err
				}
			}
		}
	}

	if err := g.ValidateConsistency(); err != nil {
		return err
	}
	return g.EnsureNotCyclic()
}

func (g *MigrationGraph) resolveSymbolicKey(key MigrationKey, currentApp string) (MigrationKey, bool) {
	switch key.Name {
	case "__first__":
		roots := g.RootNodes(key.App)
		if len(roots) > 0 {
			return roots[0], false
		}
		if key.App == currentApp {
			return key, true
		}
		return key, false
	case "__latest__":
		leaves := g.LeafNodes(key.App)
		if len(leaves) > 0 {
			return leaves[0], false
		}
		return key, false
	default:
		return key, false
	}
}

func (g *MigrationGraph) sortedNodeKeys() []MigrationKey {
	keys := make([]MigrationKey, 0, len(g.Nodes))
	for k := range g.Nodes {
		keys = append(keys, k)
	}
	sortMigrationKeys(keys)
	return keys
}

func (g *MigrationGraph) sortedNodeMapKeys() []MigrationKey {
	keys := make([]MigrationKey, 0, len(g.NodeMap))
	for k := range g.NodeMap {
		keys = append(keys, k)
	}
	sortMigrationKeys(keys)
	return keys
}

func sortedGraphNodeKeys(m map[MigrationKey]*GraphNode) []MigrationKey {
	keys := make([]MigrationKey, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sortMigrationKeys(keys)
	return keys
}

func sortMigrationKeys(keys []MigrationKey) {
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].App != keys[j].App {
			return keys[i].App < keys[j].App
		}
		return keys[i].Name < keys[j].Name
	})
}
