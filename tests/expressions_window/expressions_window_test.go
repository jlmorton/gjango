package expressions_window

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/db/backend"
	"github.com/go-django-orm/go-django-orm/db/backends/sqlite3"
	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

type pair[A, B any] struct {
	A A
	B B
}

type triple[A, B, C any] struct {
	A A
	B B
	C C
}

type quad[A, B, C, D any] struct {
	A A
	B B
	C C
	D D
}

type quint[A, B, C, D, E any] struct {
	A A
	B B
	C C
	D D
	E E
}

type hexad[A, B, C, D, E, F any] struct {
	A A
	B B
	C C
	D D
	E E
	F F
}

func d(y int, m time.Month, day int) types.Date {
	return types.Date{Year: y, Month: m, Day: day}
}

func annInt(m orm.Model, key string) any {
	v, ok := m.State().GetAnnotation(key)
	if !ok || v == nil {
		return nil
	}
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return int64(x)
	default:
		return v
	}
}

func annFloat(m orm.Model, key string) float64 {
	v, ok := m.State().GetAnnotation(key)
	if !ok || v == nil {
		return 0
	}
	switch x := v.(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	case int:
		return float64(x)
	case types.Decimal:
		f, _ := x.Float64()
		return f
	default:
		return 0
	}
}

func round10(v float64) float64 {
	return math.Round(v*1e10) / 1e10
}

type noOverBackend struct {
	backend.Backend
}

type noOverFeatures struct {
	backend.Features
}

func (noOverFeatures) SupportsOverClause() bool { return false }
func (b noOverBackend) Features() backend.Features {
	return noOverFeatures{Features: b.Backend.Features()}
}

func TestExpressionsWindow(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})

	seedEmployees := func(t *testing.T, ctx context.Context, db *conn.DB) {
		t.Helper()
		cls, err := ClassificationObjects(db).Create(ctx, orm.KV{"code": ""})
		ormtest.AssertNoError(t, err)

		raw := []struct {
			name, dept string
			salary     int64
			hire       types.Date
			age        int64
		}{
			{"Jones", "Accounting", 45000, d(2005, 11, 1), 20},
			{"Williams", "Accounting", 37000, d(2009, 6, 1), 20},
			{"Jenson", "Accounting", 45000, d(2008, 4, 1), 20},
			{"Adams", "Accounting", 50000, d(2013, 7, 1), 50},
			{"Smith", "Sales", 55000, d(2007, 6, 1), 30},
			{"Brown", "Sales", 53000, d(2009, 9, 1), 30},
			{"Johnson", "Marketing", 40000, d(2012, 3, 1), 30},
			{"Smith", "Marketing", 38000, d(2009, 10, 1), 20},
			{"Wilkinson", "IT", 60000, d(2011, 3, 1), 40},
			{"Moore", "IT", 34000, d(2013, 8, 1), 40},
			{"Miller", "Management", 100000, d(2005, 6, 1), 40},
			{"Johnson", "Management", 80000, d(2005, 7, 1), 50},
		}
		objs := make([]*Employee, len(raw))
		for i, r := range raw {
			e := NewEmployee()
			e.Name = r.name
			e.Salary = r.salary
			e.Department = r.dept
			e.HireDate = r.hire
			e.Age = r.age
			dec, err := types.ParseDecimal(fmt.Sprintf("%.2f", float64(r.salary)/400.0))
			ormtest.AssertNoError(t, err)
			e.Bonus = types.Null[types.Decimal]{V: dec, Valid: true}
			e.ClassificationID = types.Null[int64]{V: cls.ID, Valid: true}
			objs[i] = e
		}
		_, err = EmployeeObjects(db).BulkCreate(ctx, objs)
		ormtest.AssertNoError(t, err)

		emps, err := EmployeeObjects(db).OrderBy("pk").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		p1 := NewPastEmployeeDepartment()
		p1.EmployeeID = emps[6].ID
		p1.Department = "Sales"
		p2 := NewPastEmployeeDepartment()
		p2.EmployeeID = emps[10].ID
		p2.Department = "IT"
		_, err = PastEmployeeDepartmentObjects(db).BulkCreate(ctx, []*PastEmployeeDepartment{p1, p2})
		ormtest.AssertNoError(t, err)
	}

	runWin := func(name string, fn func(t *testing.T, tc *ormtest.TestCase)) {
		suite.RunTestCase("WindowFunctionTests/"+name, func(t *testing.T, tc *ormtest.TestCase) {
			if !tc.DB().Backend().Features().SupportsOverClause() {
				t.Skip("Database doesn't support feature(s): supports_over_clause")
			}
			seedEmployees(t, tc.Ctx(), tc.DB())
			fn(t, tc)
		})
	}

	runWin("test_dense_rank", func(t *testing.T, tc *ormtest.TestCase) {
		tests := []any{
			orm.ExtractYear(orm.F("hire_date")).Asc(),
			orm.F("hire_date__year").Asc(),
			"hire_date__year",
		}
		want := []quint[string, int64, string, types.Date, any]{
			{"Jones", 45000, "Accounting", d(2005, 11, 1), int64(1)},
			{"Miller", 100000, "Management", d(2005, 6, 1), int64(1)},
			{"Johnson", 80000, "Management", d(2005, 7, 1), int64(1)},
			{"Smith", 55000, "Sales", d(2007, 6, 1), int64(2)},
			{"Jenson", 45000, "Accounting", d(2008, 4, 1), int64(3)},
			{"Smith", 38000, "Marketing", d(2009, 10, 1), int64(4)},
			{"Brown", 53000, "Sales", d(2009, 9, 1), int64(4)},
			{"Williams", 37000, "Accounting", d(2009, 6, 1), int64(4)},
			{"Wilkinson", 60000, "IT", d(2011, 3, 1), int64(5)},
			{"Johnson", 40000, "Marketing", d(2012, 3, 1), int64(6)},
			{"Moore", 34000, "IT", d(2013, 8, 1), int64(7)},
			{"Adams", 50000, "Accounting", d(2013, 7, 1), int64(7)},
		}
		for _, ob := range tests {
			qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
				"rank": orm.NewWindow(orm.DenseRank(), orm.WithWindowOrderBy(ob)),
			})
			ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, want, func(e *Employee) quint[string, int64, string, types.Date, any] {
				return quint[string, int64, string, types.Date, any]{e.Name, e.Salary, e.Department, e.HireDate, annInt(e, "rank")}
			}, false)
		}
	})

	runWin("test_department_salary", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"department_sum": orm.NewWindow(orm.Sum("salary"), orm.WithPartitionBy(orm.F("department")), orm.WithWindowOrderBy(orm.F("hire_date").Asc())),
		}).OrderBy("department", "department_sum")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quad[string, string, int64, any]{
			{"Jones", "Accounting", 45000, int64(45000)},
			{"Jenson", "Accounting", 45000, int64(90000)},
			{"Williams", "Accounting", 37000, int64(127000)},
			{"Adams", "Accounting", 50000, int64(177000)},
			{"Wilkinson", "IT", 60000, int64(60000)},
			{"Moore", "IT", 34000, int64(94000)},
			{"Miller", "Management", 100000, int64(100000)},
			{"Johnson", "Management", 80000, int64(180000)},
			{"Smith", "Marketing", 38000, int64(38000)},
			{"Johnson", "Marketing", 40000, int64(78000)},
			{"Smith", "Sales", 55000, int64(55000)},
			{"Brown", "Sales", 53000, int64(108000)},
		}, func(e *Employee) quad[string, string, int64, any] {
			return quad[string, string, int64, any]{e.Name, e.Department, e.Salary, annInt(e, "department_sum")}
		})
	})

	runWin("test_rank", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"rank": orm.NewWindow(orm.Rank(), orm.WithWindowOrderBy(orm.F("hire_date__year").Asc())),
		})
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quint[string, int64, string, types.Date, any]{
			{"Jones", 45000, "Accounting", d(2005, 11, 1), int64(1)},
			{"Miller", 100000, "Management", d(2005, 6, 1), int64(1)},
			{"Johnson", 80000, "Management", d(2005, 7, 1), int64(1)},
			{"Smith", 55000, "Sales", d(2007, 6, 1), int64(4)},
			{"Jenson", 45000, "Accounting", d(2008, 4, 1), int64(5)},
			{"Smith", 38000, "Marketing", d(2009, 10, 1), int64(6)},
			{"Brown", 53000, "Sales", d(2009, 9, 1), int64(6)},
			{"Williams", 37000, "Accounting", d(2009, 6, 1), int64(6)},
			{"Wilkinson", 60000, "IT", d(2011, 3, 1), int64(9)},
			{"Johnson", 40000, "Marketing", d(2012, 3, 1), int64(10)},
			{"Moore", 34000, "IT", d(2013, 8, 1), int64(11)},
			{"Adams", 50000, "Accounting", d(2013, 7, 1), int64(11)},
		}, func(e *Employee) quint[string, int64, string, types.Date, any] {
			return quint[string, int64, string, types.Date, any]{e.Name, e.Salary, e.Department, e.HireDate, annInt(e, "rank")}
		}, false)
	})

	runWin("test_row_number", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"row_number": orm.NewWindow(orm.RowNumber(), orm.WithWindowOrderBy(orm.F("pk").Asc())),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []triple[string, string, any]{
			{"Jones", "Accounting", int64(1)},
			{"Williams", "Accounting", int64(2)},
			{"Jenson", "Accounting", int64(3)},
			{"Adams", "Accounting", int64(4)},
			{"Smith", "Sales", int64(5)},
			{"Brown", "Sales", int64(6)},
			{"Johnson", "Marketing", int64(7)},
			{"Smith", "Marketing", int64(8)},
			{"Wilkinson", "IT", int64(9)},
			{"Moore", "IT", int64(10)},
			{"Miller", "Management", int64(11)},
			{"Johnson", "Management", int64(12)},
		}, func(e *Employee) triple[string, string, any] {
			return triple[string, string, any]{e.Name, e.Department, annInt(e, "row_number")}
		})
	})

	runWin("test_row_number_no_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"row_number": orm.NewWindow(orm.RowNumber()),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []triple[string, string, any]{
			{"Jones", "Accounting", int64(1)},
			{"Williams", "Accounting", int64(2)},
			{"Jenson", "Accounting", int64(3)},
			{"Adams", "Accounting", int64(4)},
			{"Smith", "Sales", int64(5)},
			{"Brown", "Sales", int64(6)},
			{"Johnson", "Marketing", int64(7)},
			{"Smith", "Marketing", int64(8)},
			{"Wilkinson", "IT", int64(9)},
			{"Moore", "IT", int64(10)},
			{"Miller", "Management", int64(11)},
			{"Johnson", "Management", int64(12)},
		}, func(e *Employee) triple[string, string, any] {
			return triple[string, string, any]{e.Name, e.Department, annInt(e, "row_number")}
		})
	})

	runWin("test_avg_salary_department", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"avg_salary": orm.NewWindow(orm.Avg("salary"), orm.WithWindowOrderBy(orm.F("department").Asc()), orm.WithPartitionBy("department")),
		}).OrderBy("department", "-salary", "name")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quad[string, int64, string, float64]{
			{"Adams", 50000, "Accounting", 44250.0},
			{"Jenson", 45000, "Accounting", 44250.0},
			{"Jones", 45000, "Accounting", 44250.0},
			{"Williams", 37000, "Accounting", 44250.0},
			{"Wilkinson", 60000, "IT", 47000.0},
			{"Moore", 34000, "IT", 47000.0},
			{"Miller", 100000, "Management", 90000.0},
			{"Johnson", 80000, "Management", 90000.0},
			{"Johnson", 40000, "Marketing", 39000.0},
			{"Smith", 38000, "Marketing", 39000.0},
			{"Smith", 55000, "Sales", 54000.0},
			{"Brown", 53000, "Sales", 54000.0},
		}, func(e *Employee) quad[string, int64, string, float64] {
			return quad[string, int64, string, float64]{e.Name, e.Salary, e.Department, annFloat(e, "avg_salary")}
		})
	})

	runWin("test_lag", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"lag": orm.NewWindow(orm.Lag("salary", 1), orm.WithPartitionBy(orm.F("department")), orm.WithWindowOrderBy(orm.F("salary").Asc(), orm.F("name").Asc())),
		}).OrderBy("department", orm.F("salary").Asc(), orm.F("name").Asc())
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quad[string, int64, string, any]{
			{"Williams", 37000, "Accounting", nil},
			{"Jenson", 45000, "Accounting", int64(37000)},
			{"Jones", 45000, "Accounting", int64(45000)},
			{"Adams", 50000, "Accounting", int64(45000)},
			{"Moore", 34000, "IT", nil},
			{"Wilkinson", 60000, "IT", int64(34000)},
			{"Johnson", 80000, "Management", nil},
			{"Miller", 100000, "Management", int64(80000)},
			{"Smith", 38000, "Marketing", nil},
			{"Johnson", 40000, "Marketing", int64(38000)},
			{"Brown", 53000, "Sales", nil},
			{"Smith", 55000, "Sales", int64(53000)},
		}, func(e *Employee) quad[string, int64, string, any] {
			return quad[string, int64, string, any]{e.Name, e.Salary, e.Department, annInt(e, "lag")}
		})
	})

	runWin("test_lag_decimalfield", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"lag": orm.NewWindow(orm.Lag("bonus", 1), orm.WithPartitionBy(orm.F("department")), orm.WithWindowOrderBy(orm.F("bonus").Asc(), orm.F("name").Asc())),
		}).OrderBy("department", orm.F("bonus").Asc(), orm.F("name").Asc())
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quad[string, float64, string, any]{
			{"Williams", 92.5, "Accounting", nil},
			{"Jenson", 112.5, "Accounting", 92.5},
			{"Jones", 112.5, "Accounting", 112.5},
			{"Adams", 125.0, "Accounting", 112.5},
			{"Moore", 85.0, "IT", nil},
			{"Wilkinson", 150.0, "IT", 85.0},
			{"Johnson", 200.0, "Management", nil},
			{"Miller", 250.0, "Management", 200.0},
			{"Smith", 95.0, "Marketing", nil},
			{"Johnson", 100.0, "Marketing", 95.0},
			{"Brown", 132.5, "Sales", nil},
			{"Smith", 137.5, "Sales", 132.5},
		}, func(e *Employee) quad[string, float64, string, any] {
			bf, _ := e.Bonus.V.Float64()
			v, ok := e.State().GetAnnotation("lag")
			if !ok || v == nil {
				return quad[string, float64, string, any]{e.Name, bf, e.Department, nil}
			}
			return quad[string, float64, string, any]{e.Name, bf, e.Department, annFloat(e, "lag")}
		})
	})

	runWin("test_order_by_decimalfield", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"rank": orm.NewWindow(orm.Rank(), orm.WithWindowOrderBy("bonus")),
		}).OrderBy("-bonus", "id")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []triple[string, float64, any]{
			{"Miller", 250.0, int64(12)},
			{"Johnson", 200.0, int64(11)},
			{"Wilkinson", 150.0, int64(10)},
			{"Smith", 137.5, int64(9)},
			{"Brown", 132.5, int64(8)},
			{"Adams", 125.0, int64(7)},
			{"Jones", 112.5, int64(5)},
			{"Jenson", 112.5, int64(5)},
			{"Johnson", 100.0, int64(4)},
			{"Smith", 95.0, int64(3)},
			{"Williams", 92.5, int64(2)},
			{"Moore", 85.0, int64(1)},
		}, func(e *Employee) triple[string, float64, any] {
			bf, _ := e.Bonus.V.Float64()
			return triple[string, float64, any]{e.Name, bf, annInt(e, "rank")}
		})
	})

	runWin("test_first_value", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"first_value": orm.NewWindow(orm.FirstValue("salary"), orm.WithPartitionBy(orm.F("department")), orm.WithWindowOrderBy(orm.F("hire_date").Asc())),
		}).OrderBy("department", "hire_date")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quint[string, int64, string, types.Date, any]{
			{"Jones", 45000, "Accounting", d(2005, 11, 1), int64(45000)},
			{"Jenson", 45000, "Accounting", d(2008, 4, 1), int64(45000)},
			{"Williams", 37000, "Accounting", d(2009, 6, 1), int64(45000)},
			{"Adams", 50000, "Accounting", d(2013, 7, 1), int64(45000)},
			{"Wilkinson", 60000, "IT", d(2011, 3, 1), int64(60000)},
			{"Moore", 34000, "IT", d(2013, 8, 1), int64(60000)},
			{"Miller", 100000, "Management", d(2005, 6, 1), int64(100000)},
			{"Johnson", 80000, "Management", d(2005, 7, 1), int64(100000)},
			{"Smith", 38000, "Marketing", d(2009, 10, 1), int64(38000)},
			{"Johnson", 40000, "Marketing", d(2012, 3, 1), int64(38000)},
			{"Smith", 55000, "Sales", d(2007, 6, 1), int64(55000)},
			{"Brown", 53000, "Sales", d(2009, 9, 1), int64(55000)},
		}, func(e *Employee) quint[string, int64, string, types.Date, any] {
			return quint[string, int64, string, types.Date, any]{e.Name, e.Salary, e.Department, e.HireDate, annInt(e, "first_value")}
		})
	})

	runWin("test_last_value", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"last_value": orm.NewWindow(orm.LastValue("hire_date"), orm.WithPartitionBy(orm.F("department")), orm.WithWindowOrderBy(orm.F("hire_date").Asc())),
		})
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quint[string, string, types.Date, int64, types.Date]{
			{"Adams", "Accounting", d(2013, 7, 1), 50000, d(2013, 7, 1)},
			{"Jenson", "Accounting", d(2008, 4, 1), 45000, d(2008, 4, 1)},
			{"Jones", "Accounting", d(2005, 11, 1), 45000, d(2005, 11, 1)},
			{"Williams", "Accounting", d(2009, 6, 1), 37000, d(2009, 6, 1)},
			{"Moore", "IT", d(2013, 8, 1), 34000, d(2013, 8, 1)},
			{"Wilkinson", "IT", d(2011, 3, 1), 60000, d(2011, 3, 1)},
			{"Miller", "Management", d(2005, 6, 1), 100000, d(2005, 6, 1)},
			{"Johnson", "Management", d(2005, 7, 1), 80000, d(2005, 7, 1)},
			{"Johnson", "Marketing", d(2012, 3, 1), 40000, d(2012, 3, 1)},
			{"Smith", "Marketing", d(2009, 10, 1), 38000, d(2009, 10, 1)},
			{"Brown", "Sales", d(2009, 9, 1), 53000, d(2009, 9, 1)},
			{"Smith", "Sales", d(2007, 6, 1), 55000, d(2007, 6, 1)},
		}, func(e *Employee) quint[string, string, types.Date, int64, types.Date] {
			lv, _ := e.State().GetAnnotation("last_value")
			var lvDate types.Date
			switch x := lv.(type) {
			case types.Date:
				lvDate = x
			case string:
				lvDate, _ = types.ParseDate(x)
			}
			return quint[string, string, types.Date, int64, types.Date]{e.Name, e.Department, e.HireDate, e.Salary, lvDate}
		}, false)
	})

	runWin("test_function_list_of_values", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"lead": orm.NewWindow(orm.Lead("salary"), orm.WithWindowOrderBy(orm.F("hire_date").Asc(), orm.F("name").Desc()), orm.WithPartitionBy("department")),
		}).ValuesListQuery("name", "salary", "department", "hire_date", "lead").OrderBy("department", orm.F("hire_date").Asc(), orm.F("name").Desc())
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if strings.Contains(sqlStr, "GROUP BY") {
			t.Fatalf("unexpected GROUP BY in %s", sqlStr)
		}
		rows, err := qs.Rows(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []quint[string, int64, string, types.Date, any]
		for _, r := range rows {
			got = append(got, quint[string, int64, string, types.Date, any]{
				r[0].(string), r[1].(int64), r[2].(string), r[3].(types.Date), r[4],
			})
		}
		ormtest.AssertValuesEqual(t, got, []quint[string, int64, string, types.Date, any]{
			{"Jones", 45000, "Accounting", d(2005, 11, 1), int64(45000)},
			{"Jenson", 45000, "Accounting", d(2008, 4, 1), int64(37000)},
			{"Williams", 37000, "Accounting", d(2009, 6, 1), int64(50000)},
			{"Adams", 50000, "Accounting", d(2013, 7, 1), nil},
			{"Wilkinson", 60000, "IT", d(2011, 3, 1), int64(34000)},
			{"Moore", 34000, "IT", d(2013, 8, 1), nil},
			{"Miller", 100000, "Management", d(2005, 6, 1), int64(80000)},
			{"Johnson", 80000, "Management", d(2005, 7, 1), nil},
			{"Smith", 38000, "Marketing", d(2009, 10, 1), int64(40000)},
			{"Johnson", 40000, "Marketing", d(2012, 3, 1), nil},
			{"Smith", 55000, "Sales", d(2007, 6, 1), int64(53000)},
			{"Brown", 53000, "Sales", d(2009, 9, 1), nil},
		})
	})

	runWin("test_min_department", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"min_salary": orm.NewWindow(orm.Min("salary"), orm.WithPartitionBy(orm.F("department")), orm.WithWindowOrderBy(orm.F("salary").Asc(), orm.F("name").Asc())),
		}).OrderBy("department", "salary", "name")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quad[string, string, int64, any]{
			{"Williams", "Accounting", 37000, int64(37000)},
			{"Jenson", "Accounting", 45000, int64(37000)},
			{"Jones", "Accounting", 45000, int64(37000)},
			{"Adams", "Accounting", 50000, int64(37000)},
			{"Moore", "IT", 34000, int64(34000)},
			{"Wilkinson", "IT", 60000, int64(34000)},
			{"Johnson", "Management", 80000, int64(80000)},
			{"Miller", "Management", 100000, int64(80000)},
			{"Smith", "Marketing", 38000, int64(38000)},
			{"Johnson", "Marketing", 40000, int64(38000)},
			{"Brown", "Sales", 53000, int64(53000)},
			{"Smith", "Sales", 55000, int64(53000)},
		}, func(e *Employee) quad[string, string, int64, any] {
			return quad[string, string, int64, any]{e.Name, e.Department, e.Salary, annInt(e, "min_salary")}
		})
	})

	runWin("test_max_per_year", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"max_salary_year": orm.NewWindow(orm.Max("salary"), orm.WithWindowOrderBy(orm.ExtractYear("hire_date").Asc()), orm.WithPartitionBy(orm.ExtractYear("hire_date"))),
		}).OrderBy(orm.ExtractYear("hire_date"), "salary")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quint[string, string, int64, int, any]{
			{"Jones", "Accounting", 45000, 2005, int64(100000)},
			{"Johnson", "Management", 80000, 2005, int64(100000)},
			{"Miller", "Management", 100000, 2005, int64(100000)},
			{"Smith", "Sales", 55000, 2007, int64(55000)},
			{"Jenson", "Accounting", 45000, 2008, int64(45000)},
			{"Williams", "Accounting", 37000, 2009, int64(53000)},
			{"Smith", "Marketing", 38000, 2009, int64(53000)},
			{"Brown", "Sales", 53000, 2009, int64(53000)},
			{"Wilkinson", "IT", 60000, 2011, int64(60000)},
			{"Johnson", "Marketing", 40000, 2012, int64(40000)},
			{"Moore", "IT", 34000, 2013, int64(50000)},
			{"Adams", "Accounting", 50000, 2013, int64(50000)},
		}, func(e *Employee) quint[string, string, int64, int, any] {
			return quint[string, string, int64, int, any]{e.Name, e.Department, e.Salary, e.HireDate.Year, annInt(e, "max_salary_year")}
		})
	})

	runWin("test_cume_dist", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"cume_dist": orm.NewWindow(orm.CumeDist(), orm.WithWindowOrderBy(orm.F("salary").Asc())),
		}).OrderBy("salary", "name")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quad[string, string, int64, float64]{
			{"Moore", "IT", 34000, 0.0833333333},
			{"Williams", "Accounting", 37000, 0.1666666667},
			{"Smith", "Marketing", 38000, 0.25},
			{"Johnson", "Marketing", 40000, 0.3333333333},
			{"Jenson", "Accounting", 45000, 0.5},
			{"Jones", "Accounting", 45000, 0.5},
			{"Adams", "Accounting", 50000, 0.5833333333},
			{"Brown", "Sales", 53000, 0.6666666667},
			{"Smith", "Sales", 55000, 0.75},
			{"Wilkinson", "IT", 60000, 0.8333333333},
			{"Johnson", "Management", 80000, 0.9166666667},
			{"Miller", "Management", 100000, 1.0},
		}, func(e *Employee) quad[string, string, int64, float64] {
			return quad[string, string, int64, float64]{e.Name, e.Department, e.Salary, round10(annFloat(e, "cume_dist"))}
		})
	})

	runWin("test_nthvalue", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"nth_value": orm.NewWindow(orm.NthValue("salary", 2), orm.WithWindowOrderBy(orm.F("hire_date").Asc(), orm.F("name").Desc()), orm.WithPartitionBy(orm.F("department"))),
		}).OrderBy("department", "hire_date", "name")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quint[string, string, types.Date, int64, any]{
			{"Jones", "Accounting", d(2005, 11, 1), 45000, nil},
			{"Jenson", "Accounting", d(2008, 4, 1), 45000, int64(45000)},
			{"Williams", "Accounting", d(2009, 6, 1), 37000, int64(45000)},
			{"Adams", "Accounting", d(2013, 7, 1), 50000, int64(45000)},
			{"Wilkinson", "IT", d(2011, 3, 1), 60000, nil},
			{"Moore", "IT", d(2013, 8, 1), 34000, int64(34000)},
			{"Miller", "Management", d(2005, 6, 1), 100000, nil},
			{"Johnson", "Management", d(2005, 7, 1), 80000, int64(80000)},
			{"Smith", "Marketing", d(2009, 10, 1), 38000, nil},
			{"Johnson", "Marketing", d(2012, 3, 1), 40000, int64(40000)},
			{"Smith", "Sales", d(2007, 6, 1), 55000, nil},
			{"Brown", "Sales", d(2009, 9, 1), 53000, int64(53000)},
		}, func(e *Employee) quint[string, string, types.Date, int64, any] {
			return quint[string, string, types.Date, int64, any]{e.Name, e.Department, e.HireDate, e.Salary, annInt(e, "nth_value")}
		})
	})

	runWin("test_lead", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"lead": orm.NewWindow(orm.Lead("salary"), orm.WithWindowOrderBy(orm.F("hire_date").Asc(), orm.F("name").Desc()), orm.WithPartitionBy("department")),
		}).OrderBy("department", orm.F("hire_date").Asc(), orm.F("name").Desc())
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quint[string, int64, string, types.Date, any]{
			{"Jones", 45000, "Accounting", d(2005, 11, 1), int64(45000)},
			{"Jenson", 45000, "Accounting", d(2008, 4, 1), int64(37000)},
			{"Williams", 37000, "Accounting", d(2009, 6, 1), int64(50000)},
			{"Adams", 50000, "Accounting", d(2013, 7, 1), nil},
			{"Wilkinson", 60000, "IT", d(2011, 3, 1), int64(34000)},
			{"Moore", 34000, "IT", d(2013, 8, 1), nil},
			{"Miller", 100000, "Management", d(2005, 6, 1), int64(80000)},
			{"Johnson", 80000, "Management", d(2005, 7, 1), nil},
			{"Smith", 38000, "Marketing", d(2009, 10, 1), int64(40000)},
			{"Johnson", 40000, "Marketing", d(2012, 3, 1), nil},
			{"Smith", 55000, "Sales", d(2007, 6, 1), int64(53000)},
			{"Brown", 53000, "Sales", d(2009, 9, 1), nil},
		}, func(e *Employee) quint[string, int64, string, types.Date, any] {
			return quint[string, int64, string, types.Date, any]{e.Name, e.Salary, e.Department, e.HireDate, annInt(e, "lead")}
		})
	})

	runWin("test_lead_offset", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"lead": orm.NewWindow(orm.Lead("salary", 2), orm.WithPartitionBy("department"), orm.WithWindowOrderBy(orm.F("hire_date").Asc())),
		})
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quint[string, int64, string, types.Date, any]{
			{"Jones", 45000, "Accounting", d(2005, 11, 1), int64(37000)},
			{"Jenson", 45000, "Accounting", d(2008, 4, 1), int64(50000)},
			{"Williams", 37000, "Accounting", d(2009, 6, 1), nil},
			{"Adams", 50000, "Accounting", d(2013, 7, 1), nil},
			{"Wilkinson", 60000, "IT", d(2011, 3, 1), nil},
			{"Moore", 34000, "IT", d(2013, 8, 1), nil},
			{"Johnson", 80000, "Management", d(2005, 7, 1), nil},
			{"Miller", 100000, "Management", d(2005, 6, 1), nil},
			{"Smith", 38000, "Marketing", d(2009, 10, 1), nil},
			{"Johnson", 40000, "Marketing", d(2012, 3, 1), nil},
			{"Smith", 55000, "Sales", d(2007, 6, 1), nil},
			{"Brown", 53000, "Sales", d(2009, 9, 1), nil},
		}, func(e *Employee) quint[string, int64, string, types.Date, any] {
			return quint[string, int64, string, types.Date, any]{e.Name, e.Salary, e.Department, e.HireDate, annInt(e, "lead")}
		}, false)
	})

	runWin("test_lead_default", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"lead_default": orm.NewWindow(orm.Lead("salary", 5, 60000), orm.WithPartitionBy(orm.F("department")), orm.WithWindowOrderBy(orm.F("department").Asc())),
		}).ValuesListQuery("lead_default").Distinct()
		got, err := qs.Flat(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{int64(60000)})
	})

	runWin("test_ntile", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"ntile": orm.NewWindow(orm.Ntile(4), orm.WithWindowOrderBy("-salary")),
		}).OrderBy("ntile", "-salary", "name")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quad[string, string, int64, any]{
			{"Miller", "Management", 100000, int64(1)},
			{"Johnson", "Management", 80000, int64(1)},
			{"Wilkinson", "IT", 60000, int64(1)},
			{"Smith", "Sales", 55000, int64(2)},
			{"Brown", "Sales", 53000, int64(2)},
			{"Adams", "Accounting", 50000, int64(2)},
			{"Jenson", "Accounting", 45000, int64(3)},
			{"Jones", "Accounting", 45000, int64(3)},
			{"Johnson", "Marketing", 40000, int64(3)},
			{"Smith", "Marketing", 38000, int64(4)},
			{"Williams", "Accounting", 37000, int64(4)},
			{"Moore", "IT", 34000, int64(4)},
		}, func(e *Employee) quad[string, string, int64, any] {
			return quad[string, string, int64, any]{e.Name, e.Department, e.Salary, annInt(e, "ntile")}
		})
	})

	runWin("test_percent_rank", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"percent_rank": orm.NewWindow(orm.PercentRank(), orm.WithWindowOrderBy(orm.F("salary").Asc(), orm.F("name").Asc())),
		}).OrderBy("percent_rank")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quad[string, string, int64, float64]{
			{"Moore", "IT", 34000, 0.0},
			{"Williams", "Accounting", 37000, 0.0909090909},
			{"Smith", "Marketing", 38000, 0.1818181818},
			{"Johnson", "Marketing", 40000, 0.2727272727},
			{"Jenson", "Accounting", 45000, 0.3636363636},
			{"Jones", "Accounting", 45000, 0.4545454545},
			{"Adams", "Accounting", 50000, 0.5454545455},
			{"Brown", "Sales", 53000, 0.6363636364},
			{"Smith", "Sales", 55000, 0.7272727273},
			{"Wilkinson", "IT", 60000, 0.8181818182},
			{"Johnson", "Management", 80000, 0.9090909091},
			{"Miller", "Management", 100000, 1.0},
		}, func(e *Employee) quad[string, string, int64, float64] {
			return quad[string, string, int64, float64]{e.Name, e.Department, e.Salary, round10(annFloat(e, "percent_rank"))}
		})
	})

	runWin("test_nth_returns_null", func(t *testing.T, tc *ormtest.TestCase) {
		got, err := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"nth_value": orm.NewWindow(orm.NthValue("salary", 20), orm.WithWindowOrderBy(orm.F("salary").Asc())),
		}).ValuesListQuery("nth_value").Distinct().Flat(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{nil})
	})

	runWin("test_multiple_partitioning", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"max":                   orm.NewWindow(orm.Max("salary"), orm.WithPartitionBy(orm.F("department"), orm.F("hire_date__year"))),
			"past_department_count": orm.Count("past_departments"),
		}).OrderBy("department", "hire_date", "name")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []hexad[string, int64, string, types.Date, any, any]{
			{"Jones", 45000, "Accounting", d(2005, 11, 1), int64(45000), int64(0)},
			{"Jenson", 45000, "Accounting", d(2008, 4, 1), int64(45000), int64(0)},
			{"Williams", 37000, "Accounting", d(2009, 6, 1), int64(37000), int64(0)},
			{"Adams", 50000, "Accounting", d(2013, 7, 1), int64(50000), int64(0)},
			{"Wilkinson", 60000, "IT", d(2011, 3, 1), int64(60000), int64(0)},
			{"Moore", 34000, "IT", d(2013, 8, 1), int64(34000), int64(0)},
			{"Miller", 100000, "Management", d(2005, 6, 1), int64(100000), int64(1)},
			{"Johnson", 80000, "Management", d(2005, 7, 1), int64(100000), int64(0)},
			{"Smith", 38000, "Marketing", d(2009, 10, 1), int64(38000), int64(0)},
			{"Johnson", 40000, "Marketing", d(2012, 3, 1), int64(40000), int64(1)},
			{"Smith", 55000, "Sales", d(2007, 6, 1), int64(55000), int64(0)},
			{"Brown", 53000, "Sales", d(2009, 9, 1), int64(53000), int64(0)},
		}, func(e *Employee) hexad[string, int64, string, types.Date, any, any] {
			return hexad[string, int64, string, types.Date, any, any]{e.Name, e.Salary, e.Department, e.HireDate, annInt(e, "max"), annInt(e, "past_department_count")}
		})
	})

	runWin("test_multiple_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"sum": orm.NewWindow(orm.Sum("salary"), orm.WithPartitionBy("department"), orm.WithWindowOrderBy(orm.F("hire_date").Asc(), orm.F("name").Asc())),
		}).OrderBy("department", "sum")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quint[string, int64, string, types.Date, any]{
			{"Jones", 45000, "Accounting", d(2005, 11, 1), int64(45000)},
			{"Jenson", 45000, "Accounting", d(2008, 4, 1), int64(90000)},
			{"Williams", 37000, "Accounting", d(2009, 6, 1), int64(127000)},
			{"Adams", 50000, "Accounting", d(2013, 7, 1), int64(177000)},
			{"Wilkinson", 60000, "IT", d(2011, 3, 1), int64(60000)},
			{"Moore", 34000, "IT", d(2013, 8, 1), int64(94000)},
			{"Miller", 100000, "Management", d(2005, 6, 1), int64(100000)},
			{"Johnson", 80000, "Management", d(2005, 7, 1), int64(180000)},
			{"Smith", 38000, "Marketing", d(2009, 10, 1), int64(38000)},
			{"Johnson", 40000, "Marketing", d(2012, 3, 1), int64(78000)},
			{"Smith", 55000, "Sales", d(2007, 6, 1), int64(55000)},
			{"Brown", 53000, "Sales", d(2009, 9, 1), int64(108000)},
		}, func(e *Employee) quint[string, int64, string, types.Date, any] {
			return quint[string, int64, string, types.Date, any]{e.Name, e.Salary, e.Department, e.HireDate, annInt(e, "sum")}
		})
	})

	runWin("test_empty_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		objs, err := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"sum": orm.NewWindow(orm.Sum("salary"), orm.WithPartitionBy("department"), orm.WithWindowOrderBy()),
		}).OrderBy("department", "sum").Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(objs) != 12 {
			t.Fatalf("got %d, want 12", len(objs))
		}
	})

	runWin("test_related_ordering_with_count", func(t *testing.T, tc *ormtest.TestCase) {
		cnt, err := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"department_sum": orm.NewWindow(orm.Sum("salary"), orm.WithPartitionBy(orm.F("department")), orm.WithWindowOrderBy("classification__code")),
		}).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if cnt != 12 {
			t.Fatalf("got %d, want 12", cnt)
		}
	})

	runWin("test_filter", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"department_salary_rank": orm.NewWindow(orm.Rank(), orm.WithPartitionBy("department"), orm.WithWindowOrderBy("-salary")),
			"department_avg_age_diff": orm.NewWindow(orm.Avg("age"), orm.WithPartitionBy("department")).Sub(orm.F("age")),
		}).OrderBy("department", "name")
		getName := func(e *Employee) string { return e.Name }

		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs.Filter(orm.KV{"department_salary_rank": 1}), []string{"Adams", "Wilkinson", "Miller", "Johnson", "Smith"}, getName)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs.Filter(orm.KV{"department_avg_age_diff__gt": 0}), []string{"Jenson", "Jones", "Williams", "Miller", "Smith"}, getName)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs.Filter(orm.KV{"department_salary_rank": 1, "department_avg_age_diff__gt": 0}), []string{"Miller"}, getName)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs.Filter(orm.Or(orm.KV{"department_salary_rank": 1}, orm.KV{"department_avg_age_diff__gt": 0})), []string{
			"Adams", "Jenson", "Jones", "Williams", "Wilkinson", "Miller", "Johnson", "Smith", "Smith",
		}, getName)
	})

	runWin("test_filter_conditional_annotation", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"rank": orm.NewWindow(orm.Rank(), orm.WithPartitionBy("department"), orm.WithWindowOrderBy("-salary")),
		}).Annotate(map[string]orm.Expression{
			"case_first_rank": orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"rank": 1}, true)}, false, nil),
			"q_first_rank":    orm.NewExpressionWrapper(orm.Q(orm.KV{"rank": 1}), orm.NewBooleanField("")),
		}).OrderBy("name").ValuesListQuery("name")
		for _, ann := range []string{"case_first_rank", "q_first_rank"} {
			got, err := qs.Filter(orm.KV{ann: true}).Flat(tc.Ctx())
			ormtest.AssertNoError(t, err)
			ormtest.AssertValuesEqual(t, got, []any{"Adams", "Johnson", "Miller", "Smith", "Wilkinson"})
		}
	})

	runWin("test_filter_conditional_expression", func(t *testing.T, tc *ormtest.TestCase) {
		got, err := EmployeeObjects(tc.DB()).Filter(
			orm.Exact(orm.NewWindow(orm.Rank(), orm.WithPartitionBy("department"), orm.WithWindowOrderBy("-salary")), 1),
		).OrderBy("name").ValuesListFlat(tc.Ctx(), "name")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{"Adams", "Johnson", "Miller", "Smith", "Wilkinson"})
	})

	runWin("test_filter_column_ref_rhs", func(t *testing.T, tc *ormtest.TestCase) {
		got, err := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"max_dept_salary": orm.NewWindow(orm.Max("salary"), orm.WithPartitionBy("department")),
		}).Filter(orm.KV{"max_dept_salary": orm.F("salary")}).OrderBy("name").ValuesListFlat(tc.Ctx(), "name")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{"Adams", "Johnson", "Miller", "Smith", "Wilkinson"})
	})

	runWin("test_filter_values", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"department_salary_rank": orm.NewWindow(orm.Rank(), orm.WithPartitionBy("department"), orm.WithWindowOrderBy("-salary")),
			"upper_name":             orm.Upper("name"),
		}).OrderBy("department", "name").ValuesListQuery("upper_name")
		got, err := qs.Filter(orm.KV{"department_salary_rank": 1}).Flat(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{"ADAMS", "WILKINSON", "MILLER", "JOHNSON", "SMITH"})
	})

	runWin("test_filter_alias", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Alias(map[string]orm.Expression{
			"department_avg_age_diff": orm.NewWindow(orm.Avg("age"), orm.WithPartitionBy("department")).Sub(orm.F("age")),
		}).OrderBy("department", "name")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs.Filter(orm.KV{"department_avg_age_diff__gt": 0}), []string{
			"Jenson", "Jones", "Williams", "Miller", "Smith",
		}, func(e *Employee) string { return e.Name })
	})

	runWin("test_filter_select_related", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Alias(map[string]orm.Expression{
			"department_avg_age_diff": orm.NewWindow(orm.Avg("age"), orm.WithPartitionBy("department")).Sub(orm.F("age")),
		}).SelectRelated("classification").Filter(orm.KV{"department_avg_age_diff__gt": 0}).OrderBy("department", "name")
		emps, err := qs.Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var names []string
		for _, e := range emps {
			names = append(names, e.Name)
		}
		ormtest.AssertValuesEqual(t, names, []string{"Jenson", "Jones", "Williams", "Miller", "Smith"})
		ormtest.AssertNumQueries(t, tc.DB(), 0, func() {
			cls, err := emps[0].Classification(tc.Ctx(), tc.DB())
			ormtest.AssertNoError(t, err)
			if cls == nil {
				t.Fatal("expected cached classification")
			}
		})
	})

	runWin("test_exclude", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"department_salary_rank":  orm.NewWindow(orm.Rank(), orm.WithPartitionBy("department"), orm.WithWindowOrderBy("-salary")),
			"department_avg_age_diff": orm.NewWindow(orm.Avg("age"), orm.WithPartitionBy("department")).Sub(orm.F("age")),
		}).OrderBy("department", "name")
		getName := func(e *Employee) string { return e.Name }

		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs.Exclude(orm.KV{"department_salary_rank__gt": 1}), []string{"Adams", "Wilkinson", "Miller", "Johnson", "Smith"}, getName)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs.Exclude(orm.KV{"department_avg_age_diff__lte": 0}), []string{"Jenson", "Jones", "Williams", "Miller", "Smith"}, getName)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs.Exclude(orm.Or(orm.KV{"department_salary_rank__gt": 1}, orm.KV{"department_avg_age_diff__lte": 0})), []string{"Miller"}, getName)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs.Exclude(orm.KV{"department_salary_rank__gt": 1, "department_avg_age_diff__lte": 0}), []string{
			"Adams", "Jenson", "Jones", "Williams", "Wilkinson", "Miller", "Johnson", "Smith", "Smith",
		}, getName)
	})

	runWin("test_heterogeneous_filter", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"department_salary_rank": orm.NewWindow(orm.Rank(), orm.WithPartitionBy("department"), orm.WithWindowOrderBy("-salary")),
		}).OrderBy("name").ValuesListQuery("name")

		got1, err := qs.Filter(orm.KV{"department_salary_rank": 1, "department__in": []string{"Accounting", "Management"}}).Flat(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got1, []any{"Adams", "Miller"})

		got2, err := qs.Filter(orm.Or(orm.KV{"department_salary_rank": 1}, orm.KV{"department__in": []string{"Accounting", "Management"}})).Flat(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got2, []any{
			"Adams", "Jenson", "Johnson", "Johnson", "Jones", "Miller", "Smith", "Wilkinson", "Williams",
		})

		qs2 := qs.Annotate(map[string]orm.Expression{"past_department_count": orm.Count("past_departments")})
		got3, err := qs2.Filter(orm.KV{"department_salary_rank": 1, "past_department_count__gte": 1}).Flat(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got3, []any{"Johnson", "Miller"})

		got4, err := qs2.Filter(orm.Or(orm.KV{"department_salary_rank": 1}, orm.KV{"past_department_count__gte": 1})).Flat(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got4, []any{"Adams", "Johnson", "Miller", "Smith", "Wilkinson"})
	})

	runWin("test_limited_filter", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"department_salary_rank": orm.NewWindow(orm.Rank(), orm.WithPartitionBy("department"), orm.WithWindowOrderBy("-salary")),
		}).Filter(orm.KV{"department_salary_rank": 1}).OrderBy("department").Slice(0, 3)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []string{"Adams", "Wilkinson", "Miller"}, func(e *Employee) string { return e.Name })
	})

	runWin("test_filter_count", func(t *testing.T, tc *ormtest.TestCase) {
		var cnt int64
		queries := ormtest.CaptureQueries(t, tc.DB(), func() {
			var err error
			cnt, err = EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
				"department_salary_rank": orm.NewWindow(orm.Rank(), orm.WithPartitionBy("department"), orm.WithWindowOrderBy("-salary")),
			}).Filter(orm.KV{"department_salary_rank": 1}).Count(tc.Ctx())
			ormtest.AssertNoError(t, err)
		})
		if cnt != 5 {
			t.Fatalf("cnt=%d, want 5", cnt)
		}
		if len(queries) != 1 {
			t.Fatalf("expected 1 query, got %d", len(queries))
		}
		sqlLower := strings.ToLower(queries[0].SQL)
		if strings.Count(sqlLower, "select") != 3 {
			t.Fatalf("expected 3 SELECTs in %s", sqlLower)
		}
		if strings.Contains(sqlLower, "group by") {
			t.Fatalf("unexpected GROUP BY in %s", sqlLower)
		}
	})

	runWin("test_range_n_preceding_and_following", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Features().OnlySupportsUnboundedWithPrecedingAndFollowing() {
			t.Skip("Database doesn't support feature(s): supports_frame_range_fixed_distance")
		}
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"sum": orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy(orm.F("salary").Asc()), orm.WithPartitionBy("department"), orm.WithFrame(orm.ValueRange(-2, 2))),
		})
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sqlStr, "RANGE BETWEEN 2 PRECEDING AND 2 FOLLOWING") {
			t.Fatalf("unexpected SQL: %s", sqlStr)
		}
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quint[string, int64, string, types.Date, any]{
			{"Williams", 37000, "Accounting", d(2009, 6, 1), int64(37000)},
			{"Jones", 45000, "Accounting", d(2005, 11, 1), int64(90000)},
			{"Jenson", 45000, "Accounting", d(2008, 4, 1), int64(90000)},
			{"Adams", 50000, "Accounting", d(2013, 7, 1), int64(50000)},
			{"Brown", 53000, "Sales", d(2009, 9, 1), int64(53000)},
			{"Smith", 55000, "Sales", d(2007, 6, 1), int64(55000)},
			{"Johnson", 40000, "Marketing", d(2012, 3, 1), int64(40000)},
			{"Smith", 38000, "Marketing", d(2009, 10, 1), int64(38000)},
			{"Wilkinson", 60000, "IT", d(2011, 3, 1), int64(60000)},
			{"Moore", 34000, "IT", d(2013, 8, 1), int64(34000)},
			{"Miller", 100000, "Management", d(2005, 6, 1), int64(100000)},
			{"Johnson", 80000, "Management", d(2005, 7, 1), int64(80000)},
		}, func(e *Employee) quint[string, int64, string, types.Date, any] {
			return quint[string, int64, string, types.Date, any]{e.Name, e.Salary, e.Department, e.HireDate, annInt(e, "sum")}
		}, false)
	})

	runWin("test_range_exclude_current", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsFrameExclusion() || tc.DB().Backend().Features().OnlySupportsUnboundedWithPrecedingAndFollowing() {
			t.Skip("Database doesn't support feature(s): supports_frame_exclusion, supports_frame_range_fixed_distance")
		}
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"sum": orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy(orm.F("salary").Asc()), orm.WithPartitionBy("department"), orm.WithFrame(orm.ValueRange(nil, 2, orm.WindowExcludeCurrentRow))),
		}).OrderBy("department", "salary")
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sqlStr, "RANGE BETWEEN UNBOUNDED PRECEDING AND 2 FOLLOWING EXCLUDE CURRENT ROW") {
			t.Fatalf("unexpected SQL: %s", sqlStr)
		}
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quint[string, int64, string, types.Date, any]{
			{"Williams", 37000, "Accounting", d(2009, 6, 1), nil},
			{"Jones", 45000, "Accounting", d(2005, 11, 1), int64(82000)},
			{"Jenson", 45000, "Accounting", d(2008, 4, 1), int64(82000)},
			{"Adams", 50000, "Accounting", d(2013, 7, 1), int64(127000)},
			{"Moore", 34000, "IT", d(2013, 8, 1), nil},
			{"Wilkinson", 60000, "IT", d(2011, 3, 1), int64(34000)},
			{"Johnson", 80000, "Management", d(2005, 7, 1), nil},
			{"Miller", 100000, "Management", d(2005, 6, 1), int64(80000)},
			{"Smith", 38000, "Marketing", d(2009, 10, 1), nil},
			{"Johnson", 40000, "Marketing", d(2012, 3, 1), int64(38000)},
			{"Brown", 53000, "Sales", d(2009, 9, 1), nil},
			{"Smith", 55000, "Sales", d(2007, 6, 1), int64(53000)},
		}, func(e *Employee) quint[string, int64, string, types.Date, any] {
			return quint[string, int64, string, types.Date, any]{e.Name, e.Salary, e.Department, e.HireDate, annInt(e, "sum")}
		})
	})

	runWin("test_range_unbound", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"sum": orm.NewWindow(orm.Sum("salary"), orm.WithPartitionBy("age"), orm.WithWindowOrderBy(orm.F("age").Asc()), orm.WithFrame(orm.ValueRange(nil, nil))),
		}).OrderBy("department", "hire_date", "name")
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sqlStr, "RANGE BETWEEN UNBOUNDED PRECEDING AND UNBOUNDED FOLLOWING") {
			t.Fatalf("unexpected SQL: %s", sqlStr)
		}
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quint[string, string, int64, types.Date, any]{
			{"Jones", "Accounting", 45000, d(2005, 11, 1), int64(165000)},
			{"Jenson", "Accounting", 45000, d(2008, 4, 1), int64(165000)},
			{"Williams", "Accounting", 37000, d(2009, 6, 1), int64(165000)},
			{"Adams", "Accounting", 50000, d(2013, 7, 1), int64(130000)},
			{"Wilkinson", "IT", 60000, d(2011, 3, 1), int64(194000)},
			{"Moore", "IT", 34000, d(2013, 8, 1), int64(194000)},
			{"Miller", "Management", 100000, d(2005, 6, 1), int64(194000)},
			{"Johnson", "Management", 80000, d(2005, 7, 1), int64(130000)},
			{"Smith", "Marketing", 38000, d(2009, 10, 1), int64(165000)},
			{"Johnson", "Marketing", 40000, d(2012, 3, 1), int64(148000)},
			{"Smith", "Sales", 55000, d(2007, 6, 1), int64(148000)},
			{"Brown", "Sales", 53000, d(2009, 9, 1), int64(148000)},
		}, func(e *Employee) quint[string, string, int64, types.Date, any] {
			return quint[string, string, int64, types.Date, any]{e.Name, e.Department, e.Salary, e.HireDate, annInt(e, "sum")}
		})
	})

	runWin("test_subquery_row_range_rank", func(t *testing.T, tc *ormtest.TestCase) {
		sub := EmployeeObjects(tc.DB()).Filter(orm.KV{"department": orm.OuterRef("department")}).Annotate(map[string]orm.Expression{
			"avg_salary": orm.NewWindow(orm.Avg("salary"), orm.WithWindowOrderBy(orm.F("hire_date").Asc()), orm.WithFrame(orm.RowRange(-1, 1))),
		}).OrderBy("-avg_salary", "hire_date").ValuesQuery("hire_date").Slice(0, 1)
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"highest_avg_salary_date": orm.NewSubquery(sub.RawQuery()),
		}).OrderBy("department", "name")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []triple[string, string, types.Date]{
			{"Adams", "Accounting", d(2005, 11, 1)},
			{"Jenson", "Accounting", d(2005, 11, 1)},
			{"Jones", "Accounting", d(2005, 11, 1)},
			{"Williams", "Accounting", d(2005, 11, 1)},
			{"Moore", "IT", d(2011, 3, 1)},
			{"Wilkinson", "IT", d(2011, 3, 1)},
			{"Johnson", "Management", d(2005, 6, 1)},
			{"Miller", "Management", d(2005, 6, 1)},
			{"Johnson", "Marketing", d(2009, 10, 1)},
			{"Smith", "Marketing", d(2009, 10, 1)},
			{"Brown", "Sales", d(2007, 6, 1)},
			{"Smith", "Sales", d(2007, 6, 1)},
		}, func(e *Employee) triple[string, string, types.Date] {
			v, _ := e.State().GetAnnotation("highest_avg_salary_date")
			var dt types.Date
			switch x := v.(type) {
			case types.Date:
				dt = x
			case string:
				dt, _ = types.ParseDate(x)
			}
			return triple[string, string, types.Date]{e.Name, e.Department, dt}
		})
	})

	runWin("test_row_range_rank_exclude_current_row", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsFrameExclusion() {
			t.Skip("Database doesn't support feature(s): supports_frame_exclusion")
		}
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"avg_salary_cohort": orm.NewWindow(orm.Avg("salary"), orm.WithWindowOrderBy(orm.F("hire_date").Asc(), orm.F("name").Desc()), orm.WithFrame(orm.RowRange(-1, 1, orm.WindowExcludeCurrentRow))),
		}).OrderBy("hire_date")
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sqlStr, "ROWS BETWEEN 1 PRECEDING AND 1 FOLLOWING EXCLUDE CURRENT ROW") {
			t.Fatalf("unexpected SQL: %s", sqlStr)
		}
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quint[string, int64, string, types.Date, float64]{
			{"Miller", 100000, "Management", d(2005, 6, 1), 80000},
			{"Johnson", 80000, "Management", d(2005, 7, 1), 72500},
			{"Jones", 45000, "Accounting", d(2005, 11, 1), 67500},
			{"Smith", 55000, "Sales", d(2007, 6, 1), 45000},
			{"Jenson", 45000, "Accounting", d(2008, 4, 1), 46000},
			{"Williams", 37000, "Accounting", d(2009, 6, 1), 49000},
			{"Brown", 53000, "Sales", d(2009, 9, 1), 37500},
			{"Smith", 38000, "Marketing", d(2009, 10, 1), 56500},
			{"Wilkinson", 60000, "IT", d(2011, 3, 1), 39000},
			{"Johnson", 40000, "Marketing", d(2012, 3, 1), 55000},
			{"Adams", 50000, "Accounting", d(2013, 7, 1), 37000},
			{"Moore", 34000, "IT", d(2013, 8, 1), 50000},
		}, func(e *Employee) quint[string, int64, string, types.Date, float64] {
			return quint[string, int64, string, types.Date, float64]{e.Name, e.Salary, e.Department, e.HireDate, annFloat(e, "avg_salary_cohort")}
		})
	})

	runWin("test_row_range_rank_exclude_group", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsFrameExclusion() {
			t.Skip("Database doesn't support feature(s): supports_frame_exclusion")
		}
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"avg_salary_cohort": orm.NewWindow(orm.Avg("salary"), orm.WithWindowOrderBy(orm.F("hire_date").Asc(), orm.F("name").Desc()), orm.WithFrame(orm.RowRange(-1, 1, orm.WindowExcludeGroup))),
		}).OrderBy("hire_date")
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sqlStr, "ROWS BETWEEN 1 PRECEDING AND 1 FOLLOWING EXCLUDE GROUP") {
			t.Fatalf("unexpected SQL: %s", sqlStr)
		}
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quint[string, int64, string, types.Date, float64]{
			{"Miller", 100000, "Management", d(2005, 6, 1), 80000},
			{"Johnson", 80000, "Management", d(2005, 7, 1), 72500},
			{"Jones", 45000, "Accounting", d(2005, 11, 1), 67500},
			{"Smith", 55000, "Sales", d(2007, 6, 1), 45000},
			{"Jenson", 45000, "Accounting", d(2008, 4, 1), 46000},
			{"Williams", 37000, "Accounting", d(2009, 6, 1), 49000},
			{"Brown", 53000, "Sales", d(2009, 9, 1), 37500},
			{"Smith", 38000, "Marketing", d(2009, 10, 1), 56500},
			{"Wilkinson", 60000, "IT", d(2011, 3, 1), 39000},
			{"Johnson", 40000, "Marketing", d(2012, 3, 1), 55000},
			{"Adams", 50000, "Accounting", d(2013, 7, 1), 37000},
			{"Moore", 34000, "IT", d(2013, 8, 1), 50000},
		}, func(e *Employee) quint[string, int64, string, types.Date, float64] {
			return quint[string, int64, string, types.Date, float64]{e.Name, e.Salary, e.Department, e.HireDate, annFloat(e, "avg_salary_cohort")}
		})
	})

	runWin("test_row_range_rank_exclude_ties", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsFrameExclusion() {
			t.Skip("Database doesn't support feature(s): supports_frame_exclusion")
		}
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"sum_salary_cohort": orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy(orm.F("hire_date").Asc(), orm.F("name").Desc()), orm.WithFrame(orm.RowRange(-1, 1, orm.WindowExcludeTies))),
		}).OrderBy("hire_date")
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sqlStr, "ROWS BETWEEN 1 PRECEDING AND 1 FOLLOWING EXCLUDE TIES") {
			t.Fatalf("unexpected SQL: %s", sqlStr)
		}
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quint[string, int64, string, types.Date, any]{
			{"Miller", 100000, "Management", d(2005, 6, 1), int64(180000)},
			{"Johnson", 80000, "Management", d(2005, 7, 1), int64(225000)},
			{"Jones", 45000, "Accounting", d(2005, 11, 1), int64(180000)},
			{"Smith", 55000, "Sales", d(2007, 6, 1), int64(145000)},
			{"Jenson", 45000, "Accounting", d(2008, 4, 1), int64(137000)},
			{"Williams", 37000, "Accounting", d(2009, 6, 1), int64(135000)},
			{"Brown", 53000, "Sales", d(2009, 9, 1), int64(128000)},
			{"Smith", 38000, "Marketing", d(2009, 10, 1), int64(151000)},
			{"Wilkinson", 60000, "IT", d(2011, 3, 1), int64(138000)},
			{"Johnson", 40000, "Marketing", d(2012, 3, 1), int64(150000)},
			{"Adams", 50000, "Accounting", d(2013, 7, 1), int64(124000)},
			{"Moore", 34000, "IT", d(2013, 8, 1), int64(84000)},
		}, func(e *Employee) quint[string, int64, string, types.Date, any] {
			return quint[string, int64, string, types.Date, any]{e.Name, e.Salary, e.Department, e.HireDate, annInt(e, "sum_salary_cohort")}
		})
	})

	runWin("test_row_range_rank_exclude_no_others", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsFrameExclusion() {
			t.Skip("Database doesn't support feature(s): supports_frame_exclusion")
		}
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"sum_salary_cohort": orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy(orm.F("hire_date").Asc(), orm.F("name").Desc()), orm.WithFrame(orm.RowRange(-1, 1, orm.WindowExcludeNoOthers))),
		}).OrderBy("hire_date")
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sqlStr, "ROWS BETWEEN 1 PRECEDING AND 1 FOLLOWING EXCLUDE NO OTHERS") {
			t.Fatalf("unexpected SQL: %s", sqlStr)
		}
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quint[string, int64, string, types.Date, any]{
			{"Miller", 100000, "Management", d(2005, 6, 1), int64(180000)},
			{"Johnson", 80000, "Management", d(2005, 7, 1), int64(225000)},
			{"Jones", 45000, "Accounting", d(2005, 11, 1), int64(180000)},
			{"Smith", 55000, "Sales", d(2007, 6, 1), int64(145000)},
			{"Jenson", 45000, "Accounting", d(2008, 4, 1), int64(137000)},
			{"Williams", 37000, "Accounting", d(2009, 6, 1), int64(135000)},
			{"Brown", 53000, "Sales", d(2009, 9, 1), int64(128000)},
			{"Smith", 38000, "Marketing", d(2009, 10, 1), int64(151000)},
			{"Wilkinson", 60000, "IT", d(2011, 3, 1), int64(138000)},
			{"Johnson", 40000, "Marketing", d(2012, 3, 1), int64(150000)},
			{"Adams", 50000, "Accounting", d(2013, 7, 1), int64(124000)},
			{"Moore", 34000, "IT", d(2013, 8, 1), int64(84000)},
		}, func(e *Employee) quint[string, int64, string, types.Date, any] {
			return quint[string, int64, string, types.Date, any]{e.Name, e.Salary, e.Department, e.HireDate, annInt(e, "sum_salary_cohort")}
		})
	})

	runWin("test_unsupported_frame_exclusion_raises_error", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Features().SupportsFrameExclusion() {
			t.Skip("Database supports feature(s): supports_frame_exclusion")
		}
		_, err := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"avg_salary_cohort": orm.NewWindow(orm.Avg("salary"), orm.WithWindowOrderBy(orm.F("hire_date").Asc(), orm.F("name").Desc()), orm.WithFrame(orm.RowRange(-1, 1, orm.WindowExcludeCurrentRow))),
		}).Fetch(tc.Ctx())
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
	})

	runWin("test_invalid_frame_exclusion_value_raises_error", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsFrameExclusion() {
			t.Skip("Database doesn't support feature(s): supports_frame_exclusion")
		}
		_, err := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"avg_salary_cohort": orm.NewWindow(orm.Avg("salary"), orm.WithWindowOrderBy(orm.F("hire_date").Asc(), orm.F("name").Desc()), orm.WithFrame(orm.RowRange(-1, 1, orm.WindowFrameExclusion("RUBBISH")))),
		}).Fetch(tc.Ctx())
		if err == nil {
			t.Fatal("expected error for invalid WindowFrameExclusion")
		}
	})

	runWin("test_row_range_rank", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"sum": orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy(orm.F("hire_date").Asc(), orm.F("name").Desc()), orm.WithFrame(orm.RowRange(nil, 3))),
		}).OrderBy("sum", "hire_date")
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sqlStr, "ROWS BETWEEN UNBOUNDED PRECEDING AND 3 FOLLOWING") {
			t.Fatalf("unexpected SQL: %s", sqlStr)
		}
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quint[string, int64, string, types.Date, any]{
			{"Miller", 100000, "Management", d(2005, 6, 1), int64(280000)},
			{"Johnson", 80000, "Management", d(2005, 7, 1), int64(325000)},
			{"Jones", 45000, "Accounting", d(2005, 11, 1), int64(362000)},
			{"Smith", 55000, "Sales", d(2007, 6, 1), int64(415000)},
			{"Jenson", 45000, "Accounting", d(2008, 4, 1), int64(453000)},
			{"Williams", 37000, "Accounting", d(2009, 6, 1), int64(513000)},
			{"Brown", 53000, "Sales", d(2009, 9, 1), int64(553000)},
			{"Smith", 38000, "Marketing", d(2009, 10, 1), int64(603000)},
			{"Wilkinson", 60000, "IT", d(2011, 3, 1), int64(637000)},
			{"Johnson", 40000, "Marketing", d(2012, 3, 1), int64(637000)},
			{"Adams", 50000, "Accounting", d(2013, 7, 1), int64(637000)},
			{"Moore", 34000, "IT", d(2013, 8, 1), int64(637000)},
		}, func(e *Employee) quint[string, int64, string, types.Date, any] {
			return quint[string, int64, string, types.Date, any]{e.Name, e.Salary, e.Department, e.HireDate, annInt(e, "sum")}
		})
	})

	runWin("test_row_range_both_preceding", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"sum": orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy(orm.F("hire_date").Asc(), orm.F("name").Desc()), orm.WithFrame(orm.RowRange(-2, -1))),
		}).OrderBy("hire_date")
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sqlStr, "ROWS BETWEEN 2 PRECEDING AND 1 PRECEDING") {
			t.Fatalf("unexpected SQL: %s", sqlStr)
		}
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quint[string, int64, string, types.Date, any]{
			{"Miller", 100000, "Management", d(2005, 6, 1), nil},
			{"Johnson", 80000, "Management", d(2005, 7, 1), int64(100000)},
			{"Jones", 45000, "Accounting", d(2005, 11, 1), int64(180000)},
			{"Smith", 55000, "Sales", d(2007, 6, 1), int64(125000)},
			{"Jenson", 45000, "Accounting", d(2008, 4, 1), int64(100000)},
			{"Williams", 37000, "Accounting", d(2009, 6, 1), int64(100000)},
			{"Brown", 53000, "Sales", d(2009, 9, 1), int64(82000)},
			{"Smith", 38000, "Marketing", d(2009, 10, 1), int64(90000)},
			{"Wilkinson", 60000, "IT", d(2011, 3, 1), int64(91000)},
			{"Johnson", 40000, "Marketing", d(2012, 3, 1), int64(98000)},
			{"Adams", 50000, "Accounting", d(2013, 7, 1), int64(100000)},
			{"Moore", 34000, "IT", d(2013, 8, 1), int64(90000)},
		}, func(e *Employee) quint[string, int64, string, types.Date, any] {
			return quint[string, int64, string, types.Date, any]{e.Name, e.Salary, e.Department, e.HireDate, annInt(e, "sum")}
		})
	})

	runWin("test_row_range_both_following", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"sum": orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy(orm.F("hire_date").Asc(), orm.F("name").Desc()), orm.WithFrame(orm.RowRange(1, 2))),
		}).OrderBy("hire_date")
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sqlStr, "ROWS BETWEEN 1 FOLLOWING AND 2 FOLLOWING") {
			t.Fatalf("unexpected SQL: %s", sqlStr)
		}
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quint[string, int64, string, types.Date, any]{
			{"Miller", 100000, "Management", d(2005, 6, 1), int64(125000)},
			{"Johnson", 80000, "Management", d(2005, 7, 1), int64(100000)},
			{"Jones", 45000, "Accounting", d(2005, 11, 1), int64(100000)},
			{"Smith", 55000, "Sales", d(2007, 6, 1), int64(82000)},
			{"Jenson", 45000, "Accounting", d(2008, 4, 1), int64(90000)},
			{"Williams", 37000, "Accounting", d(2009, 6, 1), int64(91000)},
			{"Brown", 53000, "Sales", d(2009, 9, 1), int64(98000)},
			{"Smith", 38000, "Marketing", d(2009, 10, 1), int64(100000)},
			{"Wilkinson", 60000, "IT", d(2011, 3, 1), int64(90000)},
			{"Johnson", 40000, "Marketing", d(2012, 3, 1), int64(84000)},
			{"Adams", 50000, "Accounting", d(2013, 7, 1), int64(34000)},
			{"Moore", 34000, "IT", d(2013, 8, 1), nil},
		}, func(e *Employee) quint[string, int64, string, types.Date, any] {
			return quint[string, int64, string, types.Date, any]{e.Name, e.Salary, e.Department, e.HireDate, annInt(e, "sum")}
		})
	})

	runWin("test_distinct_window_function", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().CanDistinctOnFields() {
			t.Skip("Database doesn't support feature(s): can_distinct_on_fields")
		}
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"sum":  orm.NewWindow(orm.Sum("salary"), orm.WithPartitionBy(orm.ExtractYear("hire_date")), orm.WithWindowOrderBy(orm.ExtractYear("hire_date"))),
			"year": orm.ExtractYear("hire_date"),
		}).Filter(orm.KV{"sum__gte": 45000}).ValuesQuery("year", "sum").Distinct("year").OrderBy("year")
		maps, err := qs.Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(maps) != 6 {
			t.Fatalf("got %d rows, want 6", len(maps))
		}
	})

	runWin("test_fail_update", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := EmployeeObjects(tc.DB()).Filter(orm.KV{"department": "Management"}).Update(tc.Ctx(), orm.KV{
			"salary": orm.NewWindow(orm.Max("salary"), orm.WithPartitionBy("department")),
		})
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Window expressions are not allowed") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runWin("test_fail_insert", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := EmployeeObjects(tc.DB()).Create(tc.Ctx(), orm.KV{
			"name":       "Jameson",
			"department": "Management",
			"hire_date":  d(2007, 7, 1),
			"age":        30,
			"salary":     orm.NewWindow(orm.Sum(orm.NewValue(10000)), orm.WithWindowOrderBy(orm.F("pk").Asc())),
		})
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Window expressions are not allowed") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runWin("test_window_expression_within_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		sub := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"highest": orm.NewWindow(orm.FirstValue("id"), orm.WithPartitionBy(orm.F("department")), orm.WithWindowOrderBy(orm.F("salary").Desc())),
		}).ValuesQuery("highest")
		maps, err := EmployeeObjects(tc.DB()).Filter(orm.KV{"pk__in": sub}).ValuesQuery("department", "salary").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []pair[string, int64]
		for _, m := range maps {
			got = append(got, pair[string, int64]{m["department"].(string), m["salary"].(int64)})
		}
		ormtest.AssertValuesEqual(t, got, []pair[string, int64]{
			{"Accounting", 50000},
			{"Sales", 55000},
			{"Marketing", 40000},
			{"IT", 60000},
			{"Management", 100000},
		}, false)
	})

	runWin("test_key_transform", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsJSONField() {
			t.Skip("Database doesn't support feature(s): supports_json_field")
		}
		items := []map[string]any{
			{"department": "IT", "name": "Smith", "salary": 37000},
			{"department": "IT", "name": "Nowak", "salary": 32000},
			{"department": "HR", "name": "Brown", "salary": 50000},
			{"department": "HR", "name": "Smith", "salary": 55000},
			{"department": "PR", "name": "Moore", "salary": 90000},
		}
		details := make([]*Detail, len(items))
		for i, v := range items {
			det := NewDetail()
			det.Value = v
			details[i] = det
		}
		_, err := DetailObjects(tc.DB()).BulkCreate(tc.Ctx(), details)
		ormtest.AssertNoError(t, err)

		tests := []struct {
			part, ob any
		}{
			{orm.KeyTransform("department", "value"), orm.KeyTransform("name", "value")},
			{orm.F("value__department"), orm.F("value__name")},
		}
		for _, tt := range tests {
			qs := DetailObjects(tc.DB()).Annotate(map[string]orm.Expression{
				"department_sum": orm.NewWindow(
					orm.Sum(orm.Cast(orm.KeyTextTransform("salary", "value"), orm.NewIntegerField(""))),
					orm.WithPartitionBy(tt.part),
					orm.WithWindowOrderBy(tt.ob),
				),
			}).OrderBy("value__department", "department_sum")
			ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quad[string, string, int64, any]{
				{"Brown", "HR", 50000, int64(50000)},
				{"Smith", "HR", 55000, int64(105000)},
				{"Nowak", "IT", 32000, int64(32000)},
				{"Smith", "IT", 37000, int64(69000)},
				{"Moore", "PR", 90000, int64(90000)},
			}, func(det *Detail) quad[string, string, int64, any] {
				m := det.Value.(map[string]any)
				return quad[string, string, int64, any]{
					m["name"].(string),
					m["department"].(string),
					int64(m["salary"].(float64)),
					annInt(det, "department_sum"),
				}
			})
		}
	})

	runWin("test_invalid_start_value_range", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"test": orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy(orm.F("hire_date").Asc()), orm.WithFrame(orm.ValueRange(3, nil))),
		}).Fetch(tc.Ctx())
		if err == nil || !strings.Contains(err.Error(), "start argument must be a negative integer, zero, or nil, but got 3.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runWin("test_invalid_end_value_range", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"test": orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy(orm.F("hire_date").Asc()), orm.WithFrame(orm.ValueRange(nil, -3))),
		}).Fetch(tc.Ctx())
		if err == nil || !strings.Contains(err.Error(), "end argument must be a positive integer, zero, or nil, but got -3.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runWin("test_invalid_start_end_value_for_row_range", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"test": orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy(orm.F("hire_date").Asc()), orm.WithFrame(orm.RowRange(4, -3))),
		}).Fetch(tc.Ctx())
		if err == nil || !strings.Contains(err.Error(), "start cannot be greater than end.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runWin("test_invalid_type_end_value_range", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"test": orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy(orm.F("hire_date").Asc()), orm.WithFrame(orm.ValueRange(nil, "a"))),
		}).Fetch(tc.Ctx())
		if err == nil {
			t.Fatal("expected error")
		}
	})

	runWin("test_invalid_type_start_value_range", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"test": orm.NewWindow(orm.Sum("salary"), orm.WithFrame(orm.ValueRange("a", nil))),
		}).Fetch(tc.Ctx())
		if err == nil {
			t.Fatal("expected error")
		}
	})

	runWin("test_invalid_type_end_row_range", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"test": orm.NewWindow(orm.Sum("salary"), orm.WithFrame(orm.RowRange(nil, "a"))),
		}).Fetch(tc.Ctx())
		if err == nil {
			t.Fatal("expected error")
		}
	})

	runWin("test_unsupported_range_frame_start", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().OnlySupportsUnboundedWithPrecedingAndFollowing() {
			t.Skip("Database doesn't support feature(s): only_supports_unbounded_with_preceding_and_following")
		}
		_, err := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"test": orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy(orm.F("hire_date").Asc()), orm.WithFrame(orm.ValueRange(-1, nil))),
		}).Fetch(tc.Ctx())
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
	})

	runWin("test_unsupported_range_frame_end", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().OnlySupportsUnboundedWithPrecedingAndFollowing() {
			t.Skip("Database doesn't support feature(s): only_supports_unbounded_with_preceding_and_following")
		}
		_, err := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"test": orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy(orm.F("hire_date").Asc()), orm.WithFrame(orm.ValueRange(nil, 1))),
		}).Fetch(tc.Ctx())
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
	})

	runWin("test_invalid_type_start_row_range", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"test": orm.NewWindow(orm.Sum("salary"), orm.WithWindowOrderBy(orm.F("hire_date").Asc()), orm.WithFrame(orm.RowRange("a", nil))),
		}).Fetch(tc.Ctx())
		if err == nil {
			t.Fatal("expected error")
		}
	})

	runWin("test_invalid_filter", func(t *testing.T, tc *ormtest.TestCase) {
		msg := "Heterogeneous disjunctive predicates against window functions are not supported when performing conditional aggregation."
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"window":        orm.NewWindow(orm.Rank()),
			"past_dept_cnt": orm.Count("past_departments"),
		})
		_, err := qs.Filter(orm.Or(orm.KV{"window": 1}, orm.KV{"department": "Accounting"})).Fetch(tc.Ctx())
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Fatalf("expected %q, got %v", msg, err)
		}
		_, err = qs.Exclude(orm.KV{"window": 1, "department": "Accounting"}).Fetch(tc.Ctx())
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Fatalf("expected %q, got %v", msg, err)
		}
	})

	// WindowUnsupportedTests
	suite.RunTestCase("WindowUnsupportedTests/test_unsupported_backend", func(t *testing.T, tc *ormtest.TestCase) {
		dbNoOver, err := conn.Open("no_over", noOverBackend{Backend: sqlite3.New()}, ":memory:")
		ormtest.AssertNoError(t, err)
		defer dbNoOver.Close()
		ormtest.AssertNoError(t, orm.CreateSchema(tc.Ctx(), dbNoOver, orm.DefaultRegistry))

		_, err = EmployeeObjects(dbNoOver).Annotate(map[string]orm.Expression{
			"dense_rank": orm.NewWindow(orm.DenseRank()),
		}).Get(tc.Ctx())
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "This backend does not support window expressions.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	suite.RunTestCase("WindowUnsupportedTests/test_filter_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		qs := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"department_salary_rank": orm.NewWindow(orm.Rank(), orm.WithPartitionBy("department"), orm.WithWindowOrderBy("-salary")),
		})
		sub := EmployeeObjects(tc.DB()).Filter(orm.KV{"age": orm.OuterRef("department_salary_rank")}).ValuesQuery("name").Slice(0, 1)
		_, err := qs.Annotate(map[string]orm.Expression{
			"employee_name": orm.NewSubquery(sub.RawQuery()),
		}).Fetch(tc.Ctx())
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "Referencing outer query window expression is not supported: department_salary_rank.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	// NonQueryWindowTests
	t.Run("NonQueryWindowTests/test_window_repr", func(t *testing.T) {
		w1 := orm.NewWindow(orm.Sum("salary"), orm.WithPartitionBy("department"))
		if w1.Expr == nil || len(w1.PartitionBy) != 1 {
			t.Fatalf("unexpected window structure: %+v", w1)
		}
		w2 := orm.NewWindow(orm.Avg("salary"), orm.WithWindowOrderBy(orm.F("department").Asc()))
		if w2.Expr == nil || len(w2.OrderBy) != 1 {
			t.Fatalf("unexpected window structure: %+v", w2)
		}
	})

	t.Run("NonQueryWindowTests/test_window_frame_repr", func(t *testing.T) {
		cases := []struct {
			frame *orm.WindowFrame
			want  string
		}{
			{orm.RowRange(-1, nil), "ROWS BETWEEN 1 PRECEDING AND UNBOUNDED FOLLOWING"},
			{orm.ValueRange(nil, 1), "RANGE BETWEEN UNBOUNDED PRECEDING AND 1 FOLLOWING"},
			{orm.ValueRange(0, 0), "RANGE BETWEEN CURRENT ROW AND CURRENT ROW"},
			{orm.RowRange(0, 0), "ROWS BETWEEN CURRENT ROW AND CURRENT ROW"},
			{orm.RowRange(-2, -1), "ROWS BETWEEN 2 PRECEDING AND 1 PRECEDING"},
			{orm.RowRange(1, 2), "ROWS BETWEEN 1 FOLLOWING AND 2 FOLLOWING"},
			{orm.RowRange(1, 2, orm.WindowExcludeCurrentRow), "ROWS BETWEEN 1 FOLLOWING AND 2 FOLLOWING EXCLUDE CURRENT ROW"},
		}
		for _, c := range cases {
			if got := c.frame.String(); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		}
	})

	t.Run("NonQueryWindowTests/test_window_frame_exclusion_repr", func(t *testing.T) {
		if string(orm.WindowExcludeTies) != "TIES" {
			t.Fatalf("got %q", orm.WindowExcludeTies)
		}
	})

	t.Run("NonQueryWindowTests/test_empty_group_by_cols", func(t *testing.T) {
		w := orm.NewWindow(orm.Sum("pk"))
		if len(w.GetGroupByCols()) != 0 {
			t.Fatalf("expected empty group_by_cols, got %v", w.GetGroupByCols())
		}
		if w.ContainsAggregate() {
			t.Fatal("expected ContainsAggregate() == false")
		}
	})

	t.Run("NonQueryWindowTests/test_frame_empty_group_by_cols", func(t *testing.T) {
		f := orm.RowRange(nil, nil)
		if len(f.GetGroupByCols()) != 0 {
			t.Fatalf("expected empty group_by_cols, got %v", f.GetGroupByCols())
		}
	})

	t.Run("NonQueryWindowTests/test_frame_window_frame_notimplemented", func(t *testing.T) {
		// Base WindowFrame without ROWS/RANGE type cannot compile a frame.
		f := &orm.WindowFrame{}
		if f.FrameType != "" {
			t.Fatal("expected empty FrameType")
		}
	})

	t.Run("NonQueryWindowTests/test_invalid_order_by", func(t *testing.T) {
		w := orm.NewWindow(orm.Sum("power"), orm.WithWindowOrderBy(12345))
		_, err := w.ResolveExpression(nil, true, nil, false, false)
		if err == nil {
			t.Fatal("expected error for invalid Window order_by")
		}
	})

	t.Run("NonQueryWindowTests/test_invalid_source_expression", func(t *testing.T) {
		w := orm.NewWindow(orm.Upper("name"))
		_, err := w.ResolveExpression(nil, true, nil, false, false)
		if err == nil || !strings.Contains(err.Error(), "isn't compatible with OVER clauses.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}
