package migrations

import "fmt"

// MigrationOptimizer optimizes a sequence of migration Operations by iteratively
// applying pairwise Operation.Reduce rules until convergence, matching Django 5.2's
// django.db.migrations.optimizer.MigrationOptimizer.
type MigrationOptimizer struct {
	// Iterations records the number of optimization passes executed in the last Optimize call.
	Iterations int
}

// NewMigrationOptimizer constructs a MigrationOptimizer.
func NewMigrationOptimizer() *MigrationOptimizer {
	return &MigrationOptimizer{}
}

// OptimizeChecked validates appLabel (must be non-empty) and optimizes operations.
func (o *MigrationOptimizer) OptimizeChecked(operations []Operation, appLabel string) ([]Operation, error) {
	if appLabel == "" {
		return nil, fmt.Errorf("app_label must be a str")
	}
	return o.Optimize(operations, appLabel), nil
}

// Optimize iteratively reduces operations for appLabel until no further reductions apply.
func (o *MigrationOptimizer) Optimize(operations []Operation, appLabel string) []Operation {
	o.Iterations = 0
	cur := append([]Operation(nil), operations...)
	for {
		next, changed := o.optimizeInner(cur, appLabel)
		o.Iterations++
		if !changed {
			return next
		}
		cur = next
	}
}

func (o *MigrationOptimizer) optimizeInner(operations []Operation, appLabel string) ([]Operation, bool) {
	newOperations := make([]Operation, 0, len(operations))
	for i, operation := range operations {
		right := true
		reduced := false
		for j, other := range operations[i+1:] {
			res := operation.Reduce(other, appLabel)
			if res.Reduced {
				inBetween := operations[i+1 : i+1+j]
				canLeftReduce := true
				if !right {
					for _, mid := range inBetween {
						if !mid.Reduce(other, appLabel).CanSkip {
							canLeftReduce = false
							break
						}
					}
				}
				if right {
					newOperations = append(newOperations, inBetween...)
					newOperations = append(newOperations, res.Ops...)
				} else if canLeftReduce {
					newOperations = append(newOperations, res.Ops...)
					newOperations = append(newOperations, inBetween...)
				} else {
					newOperations = append(newOperations, operation)
					reduced = true
					break
				}
				newOperations = append(newOperations, operations[i+j+2:]...)
				return newOperations, true
			} else if !res.CanSkip {
				right = false
			}
		}
		if !reduced {
			newOperations = append(newOperations, operation)
		}
	}
	return newOperations, false
}
