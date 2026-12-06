package fixtures_model_package

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestFixturesModelPackage(t *testing.T) {
	reg := orm.NewRegistry()
	if err := RegisterModels(reg); err != nil {
		t.Fatalf("RegisterModels: %v", err)
	}

	suite := ormtest.NewSuite(t, ormtest.Config{Registry: reg})
	appDirs := map[string]string{
		"fixtures_model_package": filepath.Join(".", "fixtures"),
	}

	assertHeadlines := func(t *testing.T, tc *ormtest.TestCase, want []string) {
		t.Helper()
		articles, err := ArticleObjects(tc.DB()).All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		got := make([]string, len(articles))
		for i, a := range articles {
			got[i] = a.Headline
		}
		if len(got) != len(want) {
			t.Fatalf("Article headlines = %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("Article headlines[%d] = %q, want %q (all=%v)", i, got[i], want[i], got)
			}
		}
	}

	suite.RunTestCase("SampleTestCase/test_class_fixtures", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"model_package_fixture1.json", "model_package_fixture2.json"},
			AppFixtureDirs: appDirs,
			Verbosity:      0,
			VerbositySet:   true,
		})
		ormtest.AssertNoError(t, err)
		assertHeadlines(t, tc, []string{
			"Django conquers world!",
			"Copyright is fine the way it is",
			"Poker has no place on ESPN",
		})
	})

	suite.RunTestCase("FixtureTestCase/test_loaddata", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"model_package_fixture1.json"},
			AppFixtureDirs: appDirs,
			Verbosity:      0,
			VerbositySet:   true,
		})
		ormtest.AssertNoError(t, err)
		assertHeadlines(t, tc, []string{
			"Time to reform copyright",
			"Poker has no place on ESPN",
		})

		_, err = orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"model_package_fixture2.json"},
			AppFixtureDirs: appDirs,
			Verbosity:      0,
			VerbositySet:   true,
		})
		ormtest.AssertNoError(t, err)
		assertHeadlines(t, tc, []string{
			"Django conquers world!",
			"Copyright is fine the way it is",
			"Poker has no place on ESPN",
		})

		_, err = orm.LoadData(tc.Ctx(), tc.DB(), orm.LoadDataOptions{
			Registry:       suite.Registry(),
			FixtureLabels:  []string{"unknown.json"},
			AppFixtureDirs: appDirs,
			Verbosity:      0,
			VerbositySet:   true,
		})
		if !errors.Is(err, orm.ErrCommandError) || !strings.Contains(err.Error(), "No fixture named 'unknown' found.") {
			t.Fatalf("expected CommandError No fixture named 'unknown' found., got %v", err)
		}

		assertHeadlines(t, tc, []string{
			"Django conquers world!",
			"Copyright is fine the way it is",
			"Poker has no place on ESPN",
		})
	})
}
