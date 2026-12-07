package core_tests

import (
	"fmt"
	"regexp"
	"strconv"
	"testing"

	"github.com/jlmorton/gjango/db/backends/postgresql"
)

var postgisVerRe = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)`)

func parsePostGISVersionTuple(versionStr string) (string, [3]int, error) {
	if versionStr == "" {
		return "", [3]int{}, fmt.Errorf("ImproperlyConfigured: Cannot determine PostGIS version")
	}
	m := postgisVerRe.FindStringSubmatch(versionStr)
	if len(m) != 4 {
		return "", [3]int{}, fmt.Errorf("ImproperlyConfigured: Invalid PostGIS version %q", versionStr)
	}
	maj, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	pat, _ := strconv.Atoi(m[3])
	return versionStr, [3]int{maj, min, pat}, nil
}

func TestPostGISVersionAndBackend(t *testing.T) {
	t.Run("TestPostGISVersionCheck/test_get_version", func(t *testing.T) {
		expect := "1.0.0"
		got, _, err := parsePostGISVersionTuple(expect)
		if err != nil || got != expect {
			t.Fatalf("got %q, %v", got, err)
		}
	})

	t.Run("TestPostGISVersionCheck/test_version_classic_tuple", func(t *testing.T) {
		raw, tup, err := parsePostGISVersionTuple("1.2.3")
		if err != nil || raw != "1.2.3" || tup != [3]int{1, 2, 3} {
			t.Fatalf("got %s %v %v", raw, tup, err)
		}
	})

	t.Run("TestPostGISVersionCheck/test_version_dev_tuple", func(t *testing.T) {
		raw, tup, err := parsePostGISVersionTuple("1.2.3dev")
		if err != nil || raw != "1.2.3dev" || tup != [3]int{1, 2, 3} {
			t.Fatalf("got %s %v %v", raw, tup, err)
		}
	})

	t.Run("TestPostGISVersionCheck/test_version_loose_tuple", func(t *testing.T) {
		raw, tup, err := parsePostGISVersionTuple("1.2.3b1.dev0")
		if err != nil || raw != "1.2.3b1.dev0" || tup != [3]int{1, 2, 3} {
			t.Fatalf("got %s %v %v", raw, tup, err)
		}
	})

	t.Run("TestPostGISVersionCheck/test_valid_version_numbers", func(t *testing.T) {
		cases := []struct {
			raw  string
			want [3]int
		}{
			{"1.3.0", [3]int{1, 3, 0}},
			{"2.1.1", [3]int{2, 1, 1}},
			{"2.2.0dev", [3]int{2, 2, 0}},
		}
		for _, tc := range cases {
			_, tup, err := parsePostGISVersionTuple(tc.raw)
			if err != nil || tup != tc.want {
				t.Fatalf("%s: got %v (%v), want %v", tc.raw, tup, err, tc.want)
			}
		}
	})

	t.Run("TestPostGISVersionCheck/test_no_version_number", func(t *testing.T) {
		if _, _, err := parsePostGISVersionTuple(""); err == nil {
			t.Fatal("expected error for empty version")
		}
	})

	t.Run("TestPostGISBackend/test_non_db_connection_classes", func(t *testing.T) {
		b := postgresql.New()
		if b.Features() == nil || b.Operations() == nil || b.SchemaEditor(nil) == nil || b.Introspection(nil) == nil {
			t.Fatal("expected non-nil PostgreSQL backend components")
		}
	})
}
