package queries

import (
	"fmt"
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestSQLCompiler(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: newQueriesRegistry()})

	suite.RunTestCase("SQLCompilerTest/test_repr", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		query := orm.NewQuery(ItemMeta)
		compiler := orm.NewSQLCompiler(query, db.Backend())
		expected := fmt.Sprintf(
			"<SQLCompiler model=Item connection=<DatabaseWrapper vendor='%s' alias='default'> using='default'>",
			db.Backend().Vendor(),
		)
		if got := compiler.String(); got != expected {
			t.Fatalf("unexpected compiler.String():\n  got:  %q\n  want: %q", got, expected)
		}
	})
}
