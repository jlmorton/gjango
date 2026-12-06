package migrations_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/ormtest"
)

func TestExceptionTests(t *testing.T) {
	t.Run("ExceptionTests/test_node_not_found_error_repr", func(t *testing.T) {
		node := migrations.MigrationKey{App: "some_app_label", Name: "some_migration_label"}
		err := &migrations.NodeNotFoundError{Message: "some message", Node: node}
		want := "NodeNotFoundError(('some_app_label', 'some_migration_label'))"
		if got := err.Repr(); got != want {
			t.Fatalf("Repr() = %q, want %q", got, want)
		}
	})
}

func TestGraphTests(t *testing.T) {
	mk := func(app, name string) migrations.MigrationKey {
		return migrations.MigrationKey{App: app, Name: name}
	}
	assertKeys := func(t *testing.T, got, want []migrations.MigrationKey) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}

	t.Run("GraphTests/test_simple_graph", func(t *testing.T) {
		g := migrations.NewMigrationGraph()
		for _, k := range []migrations.MigrationKey{
			mk("app_a", "0001"), mk("app_a", "0002"), mk("app_a", "0003"), mk("app_a", "0004"),
			mk("app_b", "0001"), mk("app_b", "0002"),
		} {
			ormtest.AssertNoError(t, g.AddNode(k, nil))
		}
		o4 := mk("app_a", "0004")
		o3 := mk("app_a", "0003")
		o2 := mk("app_a", "0002")
		ob2 := mk("app_b", "0002")
		ormtest.AssertNoError(t, g.AddDependency(&o4, mk("app_a", "0004"), mk("app_a", "0003"), false))
		ormtest.AssertNoError(t, g.AddDependency(&o3, mk("app_a", "0003"), mk("app_a", "0002"), false))
		ormtest.AssertNoError(t, g.AddDependency(&o2, mk("app_a", "0002"), mk("app_a", "0001"), false))
		ormtest.AssertNoError(t, g.AddDependency(&o3, mk("app_a", "0003"), mk("app_b", "0002"), false))
		ormtest.AssertNoError(t, g.AddDependency(&ob2, mk("app_b", "0002"), mk("app_b", "0001"), false))

		fp, err := g.ForwardsPlan(mk("app_a", "0001"))
		ormtest.AssertNoError(t, err)
		assertKeys(t, fp, []migrations.MigrationKey{mk("app_a", "0001")})

		fp, err = g.ForwardsPlan(mk("app_b", "0002"))
		ormtest.AssertNoError(t, err)
		assertKeys(t, fp, []migrations.MigrationKey{mk("app_b", "0001"), mk("app_b", "0002")})

		fp, err = g.ForwardsPlan(mk("app_a", "0004"))
		ormtest.AssertNoError(t, err)
		assertKeys(t, fp, []migrations.MigrationKey{
			mk("app_b", "0001"), mk("app_b", "0002"),
			mk("app_a", "0001"), mk("app_a", "0002"), mk("app_a", "0003"), mk("app_a", "0004"),
		})

		bp, err := g.BackwardsPlan(mk("app_b", "0002"))
		ormtest.AssertNoError(t, err)
		assertKeys(t, bp, []migrations.MigrationKey{mk("app_a", "0004"), mk("app_a", "0003"), mk("app_b", "0002")})

		assertKeys(t, g.RootNodes(""), []migrations.MigrationKey{mk("app_a", "0001"), mk("app_b", "0001")})
		assertKeys(t, g.LeafNodes(""), []migrations.MigrationKey{mk("app_a", "0004"), mk("app_b", "0002")})
	})

	t.Run("GraphTests/test_complex_graph", func(t *testing.T) {
		g := migrations.NewMigrationGraph()
		for _, k := range []migrations.MigrationKey{
			mk("app_a", "0001"), mk("app_a", "0002"), mk("app_a", "0003"), mk("app_a", "0004"),
			mk("app_b", "0001"), mk("app_b", "0002"),
			mk("app_c", "0001"), mk("app_c", "0002"),
		} {
			ormtest.AssertNoError(t, g.AddNode(k, nil))
		}
		add := func(c, p migrations.MigrationKey) {
			ormtest.AssertNoError(t, g.AddDependency(&c, c, p, false))
		}
		add(mk("app_a", "0004"), mk("app_a", "0003"))
		add(mk("app_a", "0003"), mk("app_a", "0002"))
		add(mk("app_a", "0002"), mk("app_a", "0001"))
		add(mk("app_a", "0003"), mk("app_b", "0002"))
		add(mk("app_b", "0002"), mk("app_b", "0001"))
		add(mk("app_a", "0004"), mk("app_c", "0002"))
		add(mk("app_c", "0002"), mk("app_c", "0001"))
		add(mk("app_c", "0001"), mk("app_b", "0001"))
		add(mk("app_c", "0002"), mk("app_a", "0002"))

		fp, err := g.ForwardsPlan(mk("app_c", "0002"))
		ormtest.AssertNoError(t, err)
		assertKeys(t, fp, []migrations.MigrationKey{
			mk("app_b", "0001"), mk("app_c", "0001"), mk("app_a", "0001"), mk("app_a", "0002"), mk("app_c", "0002"),
		})

		fp, err = g.ForwardsPlan(mk("app_a", "0004"))
		ormtest.AssertNoError(t, err)
		assertKeys(t, fp, []migrations.MigrationKey{
			mk("app_b", "0001"), mk("app_c", "0001"), mk("app_a", "0001"), mk("app_a", "0002"),
			mk("app_c", "0002"), mk("app_b", "0002"), mk("app_a", "0003"), mk("app_a", "0004"),
		})

		bp, err := g.BackwardsPlan(mk("app_b", "0001"))
		ormtest.AssertNoError(t, err)
		assertKeys(t, bp, []migrations.MigrationKey{
			mk("app_a", "0004"), mk("app_c", "0002"), mk("app_c", "0001"),
			mk("app_a", "0003"), mk("app_b", "0002"), mk("app_b", "0001"),
		})

		assertKeys(t, g.RootNodes(""), []migrations.MigrationKey{mk("app_a", "0001"), mk("app_b", "0001"), mk("app_c", "0001")})
		assertKeys(t, g.LeafNodes(""), []migrations.MigrationKey{mk("app_a", "0004"), mk("app_b", "0002"), mk("app_c", "0002")})
	})

	t.Run("GraphTests/test_circular_graph", func(t *testing.T) {
		g := migrations.NewMigrationGraph()
		for _, k := range []migrations.MigrationKey{
			mk("app_a", "0001"), mk("app_a", "0002"), mk("app_a", "0003"),
			mk("app_b", "0001"), mk("app_b", "0002"),
		} {
			ormtest.AssertNoError(t, g.AddNode(k, nil))
		}
		_ = g.AddDependency(nil, mk("app_a", "0003"), mk("app_a", "0002"), true)
		_ = g.AddDependency(nil, mk("app_a", "0002"), mk("app_a", "0001"), true)
		_ = g.AddDependency(nil, mk("app_a", "0001"), mk("app_b", "0002"), true)
		_ = g.AddDependency(nil, mk("app_b", "0002"), mk("app_b", "0001"), true)
		_ = g.AddDependency(nil, mk("app_b", "0001"), mk("app_a", "0003"), true)
		if err := g.EnsureNotCyclic(); err == nil {
			t.Fatal("expected CircularDependencyError")
		} else if _, ok := err.(*migrations.CycleError); !ok {
			t.Fatalf("got %T, want *CycleError", err)
		}
	})

	t.Run("GraphTests/test_circular_graph_2", func(t *testing.T) {
		g := migrations.NewMigrationGraph()
		ormtest.AssertNoError(t, g.AddNode(mk("A", "0001"), nil))
		ormtest.AssertNoError(t, g.AddNode(mk("C", "0001"), nil))
		ormtest.AssertNoError(t, g.AddNode(mk("B", "0001"), nil))
		_ = g.AddDependency(nil, mk("A", "0001"), mk("B", "0001"), true)
		_ = g.AddDependency(nil, mk("B", "0001"), mk("A", "0001"), true)
		_ = g.AddDependency(nil, mk("C", "0001"), mk("B", "0001"), true)
		if err := g.EnsureNotCyclic(); err == nil {
			t.Fatal("expected CircularDependencyError")
		} else if _, ok := err.(*migrations.CycleError); !ok {
			t.Fatalf("got %T, want *CycleError", err)
		}
	})

	t.Run("GraphTests/test_iterative_dfs", func(t *testing.T) {
		g := migrations.NewMigrationGraph()
		root := mk("app_a", "1")
		ormtest.AssertNoError(t, g.AddNode(root, nil))
		expected := []migrations.MigrationKey{root}
		for i := 2; i < 750; i++ {
			parent := mk("app_a", fmt.Sprintf("%d", i-1))
			child := mk("app_a", fmt.Sprintf("%d", i))
			ormtest.AssertNoError(t, g.AddNode(child, nil))
			ormtest.AssertNoError(t, g.AddDependency(&child, child, parent, false))
			expected = append(expected, child)
		}
		leaf := expected[len(expected)-1]
		fp, err := g.ForwardsPlan(leaf)
		ormtest.AssertNoError(t, err)
		assertKeys(t, fp, expected)

		bp, err := g.BackwardsPlan(root)
		ormtest.AssertNoError(t, err)
		rev := append([]migrations.MigrationKey(nil), expected...)
		slices.Reverse(rev)
		assertKeys(t, bp, rev)
	})

	t.Run("GraphTests/test_iterative_dfs_complexity", func(t *testing.T) {
		const n = 50
		g := migrations.NewMigrationGraph()
		for i := 1; i <= n; i++ {
			s := fmt.Sprintf("%d", i)
			ormtest.AssertNoError(t, g.AddNode(mk("app_a", s), nil))
			ormtest.AssertNoError(t, g.AddNode(mk("app_b", s), nil))
			ormtest.AssertNoError(t, g.AddNode(mk("app_c", s), nil))
		}
		for i := 1; i < n; i++ {
			s := fmt.Sprintf("%d", i)
			sn := fmt.Sprintf("%d", i+1)
			ormtest.AssertNoError(t, g.AddDependency(nil, mk("app_b", s), mk("app_a", s), true))
			ormtest.AssertNoError(t, g.AddDependency(nil, mk("app_c", s), mk("app_a", s), true))
			ormtest.AssertNoError(t, g.AddDependency(nil, mk("app_a", sn), mk("app_b", s), true))
			ormtest.AssertNoError(t, g.AddDependency(nil, mk("app_a", sn), mk("app_c", s), true))
		}
		plan, err := g.ForwardsPlan(mk("app_a", fmt.Sprintf("%d", n)))
		ormtest.AssertNoError(t, err)
		var want []migrations.MigrationKey
		for i := 1; i < n; i++ {
			s := fmt.Sprintf("%d", i)
			want = append(want, mk("app_a", s), mk("app_c", s), mk("app_b", s))
		}
		want = append(want, mk("app_a", fmt.Sprintf("%d", n)))
		assertKeys(t, plan, want)
	})

	t.Run("GraphTests/test_plan_invalid_node", func(t *testing.T) {
		g := migrations.NewMigrationGraph()
		msg := "Node ('app_b', '0001') not a valid node"
		if _, err := g.ForwardsPlan(mk("app_b", "0001")); err == nil || err.Error() != msg {
			t.Fatalf("ForwardsPlan err = %v, want %q", err, msg)
		}
		if _, err := g.BackwardsPlan(mk("app_b", "0001")); err == nil || err.Error() != msg {
			t.Fatalf("BackwardsPlan err = %v, want %q", err, msg)
		}
	})

	t.Run("GraphTests/test_missing_parent_nodes", func(t *testing.T) {
		g := migrations.NewMigrationGraph()
		ormtest.AssertNoError(t, g.AddNode(mk("app_a", "0001"), nil))
		ormtest.AssertNoError(t, g.AddNode(mk("app_a", "0002"), nil))
		ormtest.AssertNoError(t, g.AddNode(mk("app_a", "0003"), nil))
		ormtest.AssertNoError(t, g.AddNode(mk("app_b", "0001"), nil))
		o3 := mk("app_a", "0003")
		o2 := mk("app_a", "0002")
		o1 := mk("app_a", "0001")
		ormtest.AssertNoError(t, g.AddDependency(&o3, mk("app_a", "0003"), mk("app_a", "0002"), false))
		ormtest.AssertNoError(t, g.AddDependency(&o2, mk("app_a", "0002"), mk("app_a", "0001"), false))
		msg := "Migration app_a.0001 dependencies reference nonexistent parent node ('app_b', '0002')"
		if err := g.AddDependency(&o1, mk("app_a", "0001"), mk("app_b", "0002"), false); err == nil || err.Error() != msg {
			t.Fatalf("err = %v, want %q", err, msg)
		}
	})

	t.Run("GraphTests/test_missing_child_nodes", func(t *testing.T) {
		g := migrations.NewMigrationGraph()
		ormtest.AssertNoError(t, g.AddNode(mk("app_a", "0001"), nil))
		o := mk("app_a", "0002")
		msg := "Migration app_a.0002 dependencies reference nonexistent child node ('app_a', '0002')"
		if err := g.AddDependency(&o, mk("app_a", "0002"), mk("app_a", "0001"), false); err == nil || err.Error() != msg {
			t.Fatalf("err = %v, want %q", err, msg)
		}
	})

	t.Run("GraphTests/test_validate_consistency_missing_parent", func(t *testing.T) {
		g := migrations.NewMigrationGraph()
		ormtest.AssertNoError(t, g.AddNode(mk("app_a", "0001"), nil))
		o := mk("app_a", "0001")
		ormtest.AssertNoError(t, g.AddDependency(&o, mk("app_a", "0001"), mk("app_b", "0002"), true))
		msg := "Migration app_a.0001 dependencies reference nonexistent parent node ('app_b', '0002')"
		if err := g.ValidateConsistency(); err == nil || err.Error() != msg {
			t.Fatalf("err = %v, want %q", err, msg)
		}
	})

	t.Run("GraphTests/test_validate_consistency_missing_child", func(t *testing.T) {
		g := migrations.NewMigrationGraph()
		ormtest.AssertNoError(t, g.AddNode(mk("app_b", "0002"), nil))
		o := mk("app_b", "0002")
		ormtest.AssertNoError(t, g.AddDependency(&o, mk("app_a", "0001"), mk("app_b", "0002"), true))
		msg := "Migration app_b.0002 dependencies reference nonexistent child node ('app_a', '0001')"
		if err := g.ValidateConsistency(); err == nil || err.Error() != msg {
			t.Fatalf("err = %v, want %q", err, msg)
		}
	})

	t.Run("GraphTests/test_validate_consistency_no_error", func(t *testing.T) {
		g := migrations.NewMigrationGraph()
		ormtest.AssertNoError(t, g.AddNode(mk("app_a", "0001"), nil))
		ormtest.AssertNoError(t, g.AddNode(mk("app_b", "0002"), nil))
		o := mk("app_a", "0001")
		ormtest.AssertNoError(t, g.AddDependency(&o, mk("app_a", "0001"), mk("app_b", "0002"), true))
		ormtest.AssertNoError(t, g.ValidateConsistency())
	})

	t.Run("GraphTests/test_validate_consistency_dummy", func(t *testing.T) {
		msg := "app_a.0001 (req'd by app_b.0002) is missing!"
		g := migrations.NewMigrationGraph()
		o := mk("app_b", "0002")
		g.AddDummyNode(mk("app_a", "0001"), &o, msg)
		if err := g.ValidateConsistency(); err == nil || err.Error() != msg {
			t.Fatalf("err = %v, want %q", err, msg)
		}
	})

	t.Run("GraphTests/test_remove_replaced_nodes", func(t *testing.T) {
		g := migrations.NewMigrationGraph()
		o1 := mk("app_a", "0002")
		o2 := mk("app_b", "0001")
		g.AddDummyNode(mk("app_a", "0001"), &o1, "BAD!")
		g.AddDummyNode(mk("app_a", "0002"), &o2, "BAD!")
		ormtest.AssertNoError(t, g.AddDependency(&o1, mk("app_a", "0002"), mk("app_a", "0001"), true))
		ormtest.AssertNoError(t, g.AddNode(mk("app_c", "0001"), nil))
		ormtest.AssertNoError(t, g.AddNode(mk("app_b", "0001"), nil))
		oa1 := mk("app_a", "0001")
		ormtest.AssertNoError(t, g.AddDependency(&oa1, mk("app_a", "0001"), mk("app_c", "0001"), true))
		ormtest.AssertNoError(t, g.AddDependency(&o2, mk("app_b", "0001"), mk("app_a", "0002"), true))

		rep := mk("app_a", "0001_squashed_0002")
		msg := "Unable to find replacement node ('app_a', '0001_squashed_0002'). It was either never added to the migration graph, or has been removed."
		if err := g.RemoveReplacedNodes(rep, []migrations.MigrationKey{mk("app_a", "0001"), mk("app_a", "0002")}); err == nil || err.Error() != msg {
			t.Fatalf("err = %v, want %q", err, msg)
		}
		ormtest.AssertNoError(t, g.AddNode(rep, nil))
		if err := g.ValidateConsistency(); err == nil || err.Error() != "BAD!" {
			t.Fatalf("expected BAD!, got %v", err)
		}
		ormtest.AssertNoError(t, g.RemoveReplacedNodes(rep, []migrations.MigrationKey{mk("app_a", "0001"), mk("app_a", "0002")}))
		ormtest.AssertNoError(t, g.ValidateConsistency())

		pNode := g.NodeMap[mk("app_c", "0001")]
		rNode := g.NodeMap[rep]
		cNode := g.NodeMap[mk("app_b", "0001")]
		if rNode.Parents[pNode.Key] == nil || pNode.Children[rNode.Key] == nil {
			t.Fatal("expected parent <-> replacement link")
		}
		if rNode.Children[cNode.Key] == nil || cNode.Parents[rNode.Key] == nil {
			t.Fatal("expected replacement <-> child link")
		}
	})

	t.Run("GraphTests/test_remove_replacement_node", func(t *testing.T) {
		g := migrations.NewMigrationGraph()
		ormtest.AssertNoError(t, g.AddNode(mk("app_a", "0001"), nil))
		ormtest.AssertNoError(t, g.AddNode(mk("app_a", "0002"), nil))
		o := mk("app_a", "0002")
		ormtest.AssertNoError(t, g.AddDependency(&o, mk("app_a", "0002"), mk("app_a", "0001"), false))

		rep := mk("app_a", "0001_squashed_0002")
		msg := "Unable to remove replacement node ('app_a', '0001_squashed_0002'). It was either never added to the migration graph, or has been removed already."
		if err := g.RemoveReplacementNode(rep, []migrations.MigrationKey{mk("app_a", "0001"), mk("app_a", "0002")}); err == nil || err.Error() != msg {
			t.Fatalf("err = %v, want %q", err, msg)
		}
		ormtest.AssertNoError(t, g.AddNode(rep, nil))
		ormtest.AssertNoError(t, g.AddNode(mk("app_b", "0001"), nil))
		ob := mk("app_b", "0001")
		ormtest.AssertNoError(t, g.AddDependency(&ob, mk("app_b", "0001"), rep, false))
		ormtest.AssertNoError(t, g.RemoveReplacementNode(rep, []migrations.MigrationKey{mk("app_a", "0001"), mk("app_a", "0002")}))
		ormtest.AssertNoError(t, g.ValidateConsistency())

		repNode := g.NodeMap[mk("app_a", "0002")]
		cNode := g.NodeMap[mk("app_b", "0001")]
		otherNode := g.NodeMap[mk("app_a", "0001")]
		if repNode.Children[cNode.Key] == nil || cNode.Parents[repNode.Key] == nil {
			t.Fatal("expected child remapped to 0002")
		}
		if otherNode.Children[cNode.Key] != nil || cNode.Parents[otherNode.Key] != nil {
			t.Fatal("did not expect child remapped to 0001")
		}
	})

	t.Run("GraphTests/test_infinite_loop", func(t *testing.T) {
		g := migrations.NewMigrationGraph()
		ormtest.AssertNoError(t, g.AddNode(mk("app_a", "0001"), nil))
		ormtest.AssertNoError(t, g.AddNode(mk("app_b", "0001"), nil))
		ormtest.AssertNoError(t, g.AddNode(mk("app_b", "0002"), nil))
		ormtest.AssertNoError(t, g.AddNode(mk("app_c", "0001_squashed_0002"), nil))

		_ = g.AddDependency(nil, mk("app_b", "0001"), mk("app_c", "0001_squashed_0002"), true)
		_ = g.AddDependency(nil, mk("app_b", "0002"), mk("app_a", "0001"), true)
		_ = g.AddDependency(nil, mk("app_b", "0002"), mk("app_b", "0001"), true)
		_ = g.AddDependency(nil, mk("app_c", "0001_squashed_0002"), mk("app_b", "0002"), true)
		if err := g.EnsureNotCyclic(); err == nil {
			t.Fatal("expected CycleError")
		} else if _, ok := err.(*migrations.CycleError); !ok {
			t.Fatalf("got %T, want *CycleError", err)
		}
	})

	t.Run("GraphTests/test_stringify", func(t *testing.T) {
		g := migrations.NewMigrationGraph()
		if got := g.String(); got != "Graph: 0 nodes, 0 edges" {
			t.Fatalf("String() = %q", got)
		}
		ormtest.AssertNoError(t, g.AddNode(mk("app_a", "0001"), nil))
		ormtest.AssertNoError(t, g.AddNode(mk("app_a", "0002"), nil))
		ormtest.AssertNoError(t, g.AddNode(mk("app_a", "0003"), nil))
		ormtest.AssertNoError(t, g.AddNode(mk("app_b", "0001"), nil))
		ormtest.AssertNoError(t, g.AddNode(mk("app_b", "0002"), nil))
		_ = g.AddDependency(nil, mk("app_a", "0002"), mk("app_a", "0001"), true)
		_ = g.AddDependency(nil, mk("app_a", "0003"), mk("app_a", "0002"), true)
		_ = g.AddDependency(nil, mk("app_a", "0003"), mk("app_b", "0002"), true)
		if got := g.String(); got != "Graph: 5 nodes, 3 edges" {
			t.Fatalf("String() = %q", got)
		}
		if got := g.Repr(); got != "<MigrationGraph: nodes=5, edges=3>" {
			t.Fatalf("Repr() = %q", got)
		}
	})

	t.Run("NodeTests/test_node_repr", func(t *testing.T) {
		g := migrations.NewMigrationGraph()
		_ = g.AddNode(mk("app_a", "0001"), nil)
		if got := g.NodeMap[mk("app_a", "0001")].Repr(); got != "<Node: ('app_a', '0001')>" {
			t.Fatalf("Repr() = %q", got)
		}
	})

	t.Run("NodeTests/test_node_str", func(t *testing.T) {
		g := migrations.NewMigrationGraph()
		_ = g.AddNode(mk("app_a", "0001"), nil)
		if got := g.NodeMap[mk("app_a", "0001")].String(); got != "('app_a', '0001')" {
			t.Fatalf("String() = %q", got)
		}
	})

	t.Run("NodeTests/test_dummynode_repr", func(t *testing.T) {
		g := migrations.NewMigrationGraph()
		o := mk("app_a", "0001")
		g.AddDummyNode(o, &o, "x is missing")
		if got := g.NodeMap[o].Repr(); got != "<DummyNode: ('app_a', '0001')>" {
			t.Fatalf("Repr() = %q", got)
		}
	})
}
