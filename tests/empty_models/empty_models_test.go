package empty_models

import (
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestCoreCommandsNoOutputTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{})

	suite.RunTestCase("CoreCommandsNoOutputTests/test_sqlflush_no_tables", func(t *testing.T, tc *ormtest.TestCase) {
		reg := orm.NewRegistry()
		out, errOut, err := orm.SQLFlush(tc.Ctx(), tc.DB(), reg)
		ormtest.AssertNoError(t, err)
		if out != "" {
			t.Fatalf("got stdout %q, want empty", out)
		}
		if errOut != "No tables found.\n" {
			t.Fatalf("got stderr %q, want %q", errOut, "No tables found.\n")
		}
	})

	suite.RunTestCase("CoreCommandsNoOutputTests/test_sqlsequencereset_no_sequences", func(t *testing.T, tc *ormtest.TestCase) {
		reg := orm.NewRegistry()
		out, errOut, err := orm.SQLSequenceReset(tc.Ctx(), tc.DB(), reg, "empty_models")
		ormtest.AssertNoError(t, err)
		if out != "" {
			t.Fatalf("got stdout %q, want empty", out)
		}
		if errOut != "No sequences found.\n" {
			t.Fatalf("got stderr %q, want %q", errOut, "No sequences found.\n")
		}
	})
}
