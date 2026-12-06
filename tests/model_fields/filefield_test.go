package model_fields

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestModelFieldsFileField(t *testing.T) {
	suite := newModelFieldsSuite(t)
	tc := suite.TestCase(t)

	saveFormData := func(m *Document, data any) {
		switch v := data.(type) {
		case bool:
			if !v {
				m.Myfile = ""
			}
		case nil:
			// unchanged
		default:
			m.Myfile = strOrEmpty(v)
		}
	}

	t.Run("FileFieldTests/test_clearable", func(t *testing.T) {
		d := NewDocument()
		d.Myfile = "something.txt"
		if d.Myfile != "something.txt" {
			t.Fatal("expected something.txt")
		}
		saveFormData(d, false)
		if d.Myfile != "" {
			t.Fatalf("got %q, want empty", d.Myfile)
		}
	})

	t.Run("FileFieldTests/test_unchanged", func(t *testing.T) {
		d := NewDocument()
		d.Myfile = "something.txt"
		saveFormData(d, nil)
		if d.Myfile != "something.txt" {
			t.Fatalf("got %q, want something.txt", d.Myfile)
		}
	})

	t.Run("FileFieldTests/test_changed", func(t *testing.T) {
		d := NewDocument()
		d.Myfile = "something.txt"
		saveFormData(d, "else.txt")
		if d.Myfile != "else.txt" {
			t.Fatalf("got %q, want else.txt", d.Myfile)
		}
	})

	tc.RunCtx("FileFieldTests/test_delete_when_file_unset", func(t *testing.T, ctx context.Context, db *conn.DB) {
		storage := newTestStorage(t.TempDir())
		d := NewDocument()
		f := lookupField(DocumentMeta, "myfile")
		ff := newFieldFile(d, f, storage, "", false)
		ormtest.AssertNoError(t, ff.delete(ctx, db, false))
	})

	tc.RunCtx("FileFieldTests/test_refresh_from_db", func(t *testing.T, ctx context.Context, db *conn.DB) {
		storage := newTestStorage(t.TempDir())
		d, err := DocumentObjects(db).Create(ctx, map[string]any{"myfile": "something.txt"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, d.RefreshFromDB(ctx, db))
		ff := newFieldFile(d, lookupField(DocumentMeta, "myfile"), storage, d.Myfile, true)
		if ff.instance != d {
			t.Fatal("expected FieldFile instance to reference d")
		}
	})

	tc.RunCtx("FileFieldTests/test_save_without_name", func(t *testing.T, ctx context.Context, db *conn.DB) {
		storage := newTestStorage(t.TempDir())
		tmpF, err := os.CreateTemp(t.TempDir(), "no_name_*.txt")
		ormtest.AssertNoError(t, err)
		tmpName := tmpF.Name()
		_ = tmpF.Close()

		doc, err := DocumentObjects(db).Create(ctx, map[string]any{"myfile": "something.txt"})
		ormtest.AssertNoError(t, err)
		ff := newFieldFile(doc, lookupField(DocumentMeta, "myfile"), storage, doc.Myfile, true)
		err = ff.save(ctx, db, "", &testMemFile{tempPath: tmpName}, true)
		if err == nil || !errors.Is(err, errSuspiciousFileOp) || !strings.Contains(err.Error(), "Detected path traversal attempt") {
			t.Fatalf("expected SuspiciousFileOperation, got %v", err)
		}
	})

	tc.RunCtx("FileFieldTests/test_save_content_file_without_name", func(t *testing.T, ctx context.Context, db *conn.DB) {
		storage := newTestStorage(t.TempDir())
		d := NewDocument()
		ff := newFieldFile(d, lookupField(DocumentMeta, "myfile"), storage, "", false)
		err := ff.save(ctx, db, "", &testMemFile{data: []byte{}}, true)
		want := "File for myfile must have the name attribute specified to be saved."
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("got %v, want %q", err, want)
		}
	})

	tc.RunCtx("FileFieldTests/test_delete_content_file", func(t *testing.T, ctx context.Context, db *conn.DB) {
		storage := newTestStorage(t.TempDir())
		d := NewDocument()
		ff := newFieldFile(d, lookupField(DocumentMeta, "myfile"), storage, "", false)
		ormtest.AssertNoError(t, ff.save(ctx, db, "foo", &testMemFile{name: "foo", data: []byte{}}, true))
		ormtest.AssertNoError(t, ff.delete(ctx, db, true))
		if ff.hasName || ff.name != "" {
			t.Fatalf("expected cleared file name, got (%q, %v)", ff.name, ff.hasName)
		}
		_, err := ff.open()
		want := "The 'myfile' attribute has no file associated with it."
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("got %v, want %q", err, want)
		}
	})

	tc.RunCtx("FileFieldTests/test_defer", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := DocumentObjects(db).Create(ctx, map[string]any{"myfile": "something.txt"})
		ormtest.AssertNoError(t, err)
		rows, err := DocumentObjects(db).Defer("myfile").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if !rows[0].State().IsDeferred("myfile") {
			t.Fatal("expected myfile deferred")
		}
		ormtest.AssertNoError(t, rows[0].RefreshFromDB(ctx, db, orm.WithRefreshFields("myfile")))
		if rows[0].Myfile != "something.txt" {
			t.Fatalf("got %q, want something.txt", rows[0].Myfile)
		}
	})

	tc.RunCtx("FileFieldTests/test_unique_when_same_filename", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := DocumentObjects(db).Create(ctx, map[string]any{"myfile": "something.txt"})
		ormtest.AssertNoError(t, err)
		err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, cerr := DocumentObjects(db).Create(txCtx, map[string]any{"myfile": "something.txt"})
			return cerr
		})
		if err == nil || !errors.Is(err, dberr.ErrIntegrity) {
			t.Fatalf("expected IntegrityError on duplicate unique myfile, got %v", err)
		}
	})

	tc.RunCtx("FileFieldTests/test_move_temporary_file", func(t *testing.T, ctx context.Context, db *conn.DB) {
		storage := newTestStorage(t.TempDir())
		tmpF, err := os.CreateTemp(t.TempDir(), "upload_*.txt")
		ormtest.AssertNoError(t, err)
		tmpPath := tmpF.Name()
		_ = tmpF.Close()

		d := NewDocument()
		ff := newFieldFile(d, lookupField(DocumentMeta, "myfile"), storage, "", false)
		ormtest.AssertNoError(t, ff.save(ctx, db, "something.txt", &testMemFile{
			name:         "something.txt",
			data:         []byte{},
			tempPath:     tmpPath,
			removeOnSave: true,
		}, true))
		if _, statErr := os.Stat(tmpPath); !os.IsNotExist(statErr) {
			t.Fatalf("temporary file still exists: %s", tmpPath)
		}
	})

	tc.RunCtx("FileFieldTests/test_open_returns_self", func(t *testing.T, ctx context.Context, db *conn.DB) {
		storage := newTestStorage(t.TempDir())
		d, err := DocumentObjects(db).Create(ctx, map[string]any{"myfile": "something.txt"})
		ormtest.AssertNoError(t, err)
		ff := newFieldFile(d, lookupField(DocumentMeta, "myfile"), storage, d.Myfile, true)
		ff.memFile = &testMemFile{name: "bla", data: []byte{}}
		opened, err := ff.open()
		ormtest.AssertNoError(t, err)
		if opened != ff {
			t.Fatal("expected open() to return self")
		}
	})

	tc.RunCtx("FileFieldTests/test_media_root_pathlib", func(t *testing.T, ctx context.Context, db *conn.DB) {
		root := t.TempDir()
		storage := newTestStorage(root)
		d := NewDocument()
		ff := newFieldFile(d, lookupField(DocumentMeta, "myfile"), storage, "", false)
		ormtest.AssertNoError(t, ff.save(ctx, db, "foo.txt", &testMemFile{name: "foo.txt", data: []byte("x")}, true))
		if !storage.exists(filepath.Join("unused", "foo.txt")) {
			t.Fatal("expected unused/foo.txt in temp media root")
		}
	})

	t.Run("FileFieldTests/test_pickle", func(t *testing.T) {
		storage := newTestStorage(t.TempDir())
		d := NewDocument()
		f := lookupField(DocumentMeta, "myfile")
		ff := newFieldFile(d, f, storage, "", false)
		ormtest.AssertNoError(t, ff.save(context.Background(), nil, "test_file.py", &testMemFile{name: "test_file.py", data: []byte("abc")}, false))
		defer func() { _ = ff.delete(context.Background(), nil, false) }()

		type fileSnap struct {
			Name string
			URL  string
		}
		var buf bytes.Buffer
		ormtest.AssertNoError(t, gob.NewEncoder(&buf).Encode(fileSnap{Name: ff.name, URL: ff.url()}))
		var decoded fileSnap
		ormtest.AssertNoError(t, gob.NewDecoder(&buf).Decode(&decoded))
		if decoded.Name != ff.name || decoded.URL != ff.url() {
			t.Fatalf("decoded=%+v, want name=%q url=%q", decoded, ff.name, ff.url())
		}
	})

	t.Run("FileFieldTests/test_abstract_filefield_model", func(t *testing.T) {
		reg := orm.NewRegistry()
		f := orm.NewFileField("myfile", orm.WithUploadTo("unused"))
		concMeta := &orm.ModelMeta{
			AppLabel: "model_fields", ModelName: "abs_mydocument", ObjectName: "MyDocument",
			LocalFields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), f},
		}
		ormtest.AssertNoError(t, reg.Register(concMeta))
		ormtest.AssertNoError(t, reg.Finalize())
		if f.ModelMeta() != concMeta {
			t.Fatalf("got %v, want %v", f.ModelMeta(), concMeta)
		}
	})
}
