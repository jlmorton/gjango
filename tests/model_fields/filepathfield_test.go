package model_fields

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jlmorton/gjango/orm"
)

func TestModelFieldsFilePath(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	dir := filepath.Dir(file)

	t.Run("FilePathFieldTests/test_path", func(t *testing.T) {
		f := orm.NewFilePathField("fp", orm.WithFilePath(dir))
		if f.Path != dir {
			t.Fatalf("got %q, want %q", f.Path, dir)
		}
	})

	t.Run("FilePathFieldTests/test_callable_path", func(t *testing.T) {
		genPath := func() string { return dir }
		f := orm.NewFilePathField("fp", orm.WithFilePath(genPath()))
		if f.Path != dir {
			t.Fatalf("got %q, want %q", f.Path, dir)
		}
	})
}
