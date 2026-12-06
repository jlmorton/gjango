package model_fields

import (
	"bytes"
	"context"
	"encoding/gob"
	"os"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestModelFieldsImageField(t *testing.T) {
	suite := newModelFieldsSuite(t)
	tc := suite.TestCase(t)

	png4x8 := makePNGBytes(4, 8)
	png8x4 := makePNGBytes(8, 4)

	checkDimensions := func(t *testing.T, inst orm.Model, ff *testFieldFile, wantW, wantH *int64) {
		t.Helper()
		w, h, err := ff.readImageDimensions()
		if wantW == nil && wantH == nil {
			if err == nil {
				t.Fatalf("expected error reading missing image dimensions")
			}
		} else {
			ormtest.AssertNoError(t, err)
			if int64(w) != *wantW || int64(h) != *wantH {
				t.Fatalf("ff dims = (%d,%d), want (%d,%d)", w, h, *wantW, *wantH)
			}
		}
		if _, err := inst.ModelMeta().GetField(ff.field.Name() + "_width"); err == nil {
			v, _ := inst.GetFieldValue(ff.field.Name() + "_width")
			if wantW == nil {
				if v != nil {
					if g, ok := v.(interface{ IsValid() bool }); ok && g.IsValid() {
						t.Fatalf("expected nil width field, got %v", v)
					}
				}
			} else if toInt, err := toInt64Val(v); err != nil || toInt != *wantW {
				t.Fatalf("model width = %v, want %d", v, *wantW)
			}
		}
		if _, err := inst.ModelMeta().GetField(ff.field.Name() + "_height"); err == nil {
			v, _ := inst.GetFieldValue(ff.field.Name() + "_height")
			if wantH == nil {
				if v != nil {
					if g, ok := v.(interface{ IsValid() bool }); ok && g.IsValid() {
						t.Fatalf("expected nil height field, got %v", v)
					}
				}
			} else if toInt, err := toInt64Val(v); err != nil || toInt != *wantH {
				t.Fatalf("model height = %v, want %d", v, *wantH)
			}
		}
	}

	i64 := func(v int64) *int64 { return &v }

	// ImageFieldTests (6 tests)
	tc.RunCtx("ImageFieldTests/test_equal_notequal_hash", func(t *testing.T, ctx context.Context, db *conn.DB) {
		storage := newTestStorage(t.TempDir())
		mgr := orm.NewManager[orm.Model](db, PersonWithHeightAndWidthMeta)
		mugField := lookupField(PersonWithHeightAndWidthMeta, "mugshot")

		p1 := PersonWithHeightAndWidthMeta.New()
		_ = p1.SetFieldValue("name", "Joe")
		ff1 := newFieldFile(p1, mugField, storage, "", false)
		ormtest.AssertNoError(t, ff1.save(ctx, db, "mug", &testMemFile{name: "mug", data: png4x8}, true))

		p2 := PersonWithHeightAndWidthMeta.New()
		_ = p2.SetFieldValue("name", "Bob")
		ff2 := newFieldFile(p2, mugField, storage, "", false)
		ormtest.AssertNoError(t, ff2.save(ctx, db, "mug", &testMemFile{name: "mug", data: png8x4}, true))

		if ff1.equal(ff2) {
			t.Fatal("expected mugshots with mangled distinct paths not equal")
		}
		p1DB, err := mgr.Get(ctx, orm.KV{"name": "Joe"})
		ormtest.AssertNoError(t, err)
		dbName, _ := p1DB.GetFieldValue("mugshot")
		ff1DB := newFieldFile(p1DB, mugField, storage, strOrEmpty(dbName), true)
		if ff1DB.equal(ff2) || !ff1DB.equal(ff1) || ff1DB.hashCode() != ff1.hashCode() {
			t.Fatal("expected db mugshot equal and matching hash with p1")
		}
	})

	tc.RunCtx("ImageFieldTests/test_instantiate_missing", func(t *testing.T, ctx context.Context, db *conn.DB) {
		storage := newTestStorage(t.TempDir())
		mgr := orm.NewManager[orm.Model](db, PersonWithHeightAndWidthMeta)
		p := PersonWithHeightAndWidthMeta.New()
		_ = p.SetFieldValue("name", "Joan")
		ff := newFieldFile(p, lookupField(PersonWithHeightAndWidthMeta, "mugshot"), storage, "", false)
		ormtest.AssertNoError(t, ff.save(ctx, db, "shot", &testMemFile{name: "shot", data: png4x8}, true))
		ormtest.AssertNoError(t, os.Rename(ff.path(), ff.path()+".moved"))
		_, err := mgr.Get(ctx, orm.KV{"name": "Joan"})
		ormtest.AssertNoError(t, err)
	})

	tc.RunCtx("ImageFieldTests/test_delete_when_missing", func(t *testing.T, ctx context.Context, db *conn.DB) {
		storage := newTestStorage(t.TempDir())
		p := PersonWithHeightAndWidthMeta.New()
		_ = p.SetFieldValue("name", "Fred")
		ff := newFieldFile(p, lookupField(PersonWithHeightAndWidthMeta, "mugshot"), storage, "", false)
		ormtest.AssertNoError(t, ff.save(ctx, db, "shot", &testMemFile{name: "shot", data: png4x8}, true))
		_ = os.Remove(ff.path())
		_, _, err := orm.DeleteWithOptions(ctx, db, []orm.Model{p})
		ormtest.AssertNoError(t, err)
	})

	tc.RunCtx("ImageFieldTests/test_size_method", func(t *testing.T, ctx context.Context, db *conn.DB) {
		storage := newTestStorage(t.TempDir())
		mgr := orm.NewManager[orm.Model](db, PersonWithHeightAndWidthMeta)
		p := PersonWithHeightAndWidthMeta.New()
		_ = p.SetFieldValue("name", "Joan")
		ff := newFieldFile(p, lookupField(PersonWithHeightAndWidthMeta, "mugshot"), storage, "", false)
		ormtest.AssertNoError(t, ff.save(ctx, db, "shot", &testMemFile{name: "shot", data: png4x8}, true))

		loaded, err := mgr.Get(ctx, orm.KV{"name": "Joan"})
		ormtest.AssertNoError(t, err)
		dbName, _ := loaded.GetFieldValue("mugshot")
		loadedFF := newFieldFile(loaded, lookupField(PersonWithHeightAndWidthMeta, "mugshot"), storage, strOrEmpty(dbName), true)
		if !loadedFF.closed {
			t.Fatal("expected closed initially")
		}
		sz, err := loadedFF.size()
		ormtest.AssertNoError(t, err)
		if sz == 0 || !loadedFF.closed {
			t.Fatalf("size=%d closed=%v", sz, loadedFF.closed)
		}
	})

	tc.RunCtx("ImageFieldTests/test_pickle", func(t *testing.T, ctx context.Context, db *conn.DB) {
		storage := newTestStorage(t.TempDir())
		p := PersonWithHeightAndWidthMeta.New()
		_ = p.SetFieldValue("name", "Joe")
		ff := newFieldFile(p, lookupField(PersonWithHeightAndWidthMeta, "mugshot"), storage, "", false)
		ormtest.AssertNoError(t, ff.save(ctx, db, "mug", &testMemFile{name: "mug", data: png4x8}, true))
		defer func() { _ = ff.delete(ctx, db, false) }()

		type imgSnap struct {
			Name string
			W, H int
		}
		w, h, err := ff.readImageDimensions()
		ormtest.AssertNoError(t, err)
		var buf bytes.Buffer
		ormtest.AssertNoError(t, gob.NewEncoder(&buf).Encode(imgSnap{Name: ff.name, W: w, H: h}))
		var out imgSnap
		ormtest.AssertNoError(t, gob.NewDecoder(&buf).Decode(&out))
		if out.Name != ff.name || out.W != 4 || out.H != 8 {
			t.Fatalf("unpickled = %+v", out)
		}
	})

	tc.RunCtx("ImageFieldTests/test_defer", func(t *testing.T, ctx context.Context, db *conn.DB) {
		storage := newTestStorage(t.TempDir())
		mgr := orm.NewManager[orm.Model](db, PersonWithHeightAndWidthMeta)
		p := PersonWithHeightAndWidthMeta.New()
		_ = p.SetFieldValue("name", "Joe")
		ff := newFieldFile(p, lookupField(PersonWithHeightAndWidthMeta, "mugshot"), storage, "", false)
		ormtest.AssertNoError(t, ff.save(ctx, db, "mug", &testMemFile{name: "mug", data: png4x8}, true))

		got, err := mgr.Only("name").Get(ctx, orm.KV{"name": "Joe"})
		ormtest.AssertNoError(t, err)
		if !got.State().IsDeferred("mugshot") {
			t.Fatal("expected mugshot deferred")
		}
		ormtest.AssertNoError(t, orm.RefreshFromDB(ctx, db, got, orm.WithRefreshFields("mugshot")))
		nameVal, _ := got.GetFieldValue("mugshot")
		if strOrEmpty(nameVal) == "" {
			t.Fatal("expected populated mugshot after refresh")
		}
	})

	// Shared suite for TwoDimensions subclasses
	dimVariants := []struct {
		className string
		meta      *orm.ModelMeta
		noDims    bool
		oneDim    bool
	}{
		{"ImageFieldNoDimensionsTests", PersonImageMeta, true, false},
		{"ImageFieldOneDimensionTests", PersonWithHeightMeta, false, true},
		{"ImageFieldTwoDimensionsTests", PersonWithHeightAndWidthMeta, false, false},
		{"ImageFieldDimensionsFirstTests", PersonDimensionsFirstMeta, false, false},
		{"ImageFieldUsingFileTests", PersonWithHeightAndWidthMeta, false, false},
	}

	for _, dv := range dimVariants {
		dv := dv
		mugField := lookupField(dv.meta, "mugshot")
		mgr := func(db *conn.DB) *orm.Manager[orm.Model] {
			return orm.NewManager[orm.Model](db, dv.meta)
		}

		tc.RunCtx(dv.className+"/test_constructor", func(t *testing.T, ctx context.Context, db *conn.DB) {
			storage := newTestStorage(t.TempDir())
			p := dv.meta.New()
			_ = p.SetFieldValue("name", "Joe")
			ff := newFieldFile(p, mugField, storage, "", false)
			ormtest.AssertNoError(t, ff.assignFile(&testMemFile{name: "mug", data: png4x8}))
			checkDimensions(t, p, ff, i64(4), i64(8))
			ormtest.AssertNoError(t, ff.save(ctx, db, "mug", ff.memFile, true))
			checkDimensions(t, p, ff, i64(4), i64(8))
		})

		tc.RunCtx(dv.className+"/test_image_after_constructor", func(t *testing.T, ctx context.Context, db *conn.DB) {
			storage := newTestStorage(t.TempDir())
			p := dv.meta.New()
			_ = p.SetFieldValue("name", "Joe")
			ff := newFieldFile(p, mugField, storage, "", false)
			ormtest.AssertNoError(t, ff.save(ctx, db, "mug", &testMemFile{name: "mug", data: png4x8}, true))
			loaded, err := mgr(db).Get(ctx, orm.KV{"name": "Joe"})
			ormtest.AssertNoError(t, err)
			dbName, _ := loaded.GetFieldValue("mugshot")
			loadedFF := newFieldFile(loaded, mugField, storage, strOrEmpty(dbName), true)
			checkDimensions(t, loaded, loadedFF, i64(4), i64(8))
		})

		tc.RunCtx(dv.className+"/test_create", func(t *testing.T, ctx context.Context, db *conn.DB) {
			storage := newTestStorage(t.TempDir())
			p := dv.meta.New()
			_ = p.SetFieldValue("name", "Joe")
			ff := newFieldFile(p, mugField, storage, "", false)
			ormtest.AssertNoError(t, ff.save(ctx, db, "mug", &testMemFile{name: "mug", data: png4x8}, true))
			checkDimensions(t, p, ff, i64(4), i64(8))
		})

		tc.RunCtx(dv.className+"/test_default_value", func(t *testing.T, ctx context.Context, db *conn.DB) {
			storage := newTestStorage(t.TempDir())
			p := dv.meta.New()
			ff := newFieldFile(p, mugField, storage, "", false)
			if ff.hasName {
				t.Fatal("expected unset image field")
			}
			checkDimensions(t, p, ff, nil, nil)
		})

		tc.RunCtx(dv.className+"/test_assignment_to_None", func(t *testing.T, ctx context.Context, db *conn.DB) {
			storage := newTestStorage(t.TempDir())
			p := dv.meta.New()
			_ = p.SetFieldValue("name", "Joe")
			ff := newFieldFile(p, mugField, storage, "", false)
			ormtest.AssertNoError(t, ff.assignFile(&testMemFile{name: "mug", data: png4x8}))
			checkDimensions(t, p, ff, i64(4), i64(8))
			ormtest.AssertNoError(t, ff.assignFile(nil))
			checkDimensions(t, p, ff, nil, nil)
		})

		tc.RunCtx(dv.className+"/test_field_save_and_delete_methods", func(t *testing.T, ctx context.Context, db *conn.DB) {
			storage := newTestStorage(t.TempDir())
			p := dv.meta.New()
			_ = p.SetFieldValue("name", "Joe")
			ff := newFieldFile(p, mugField, storage, "", false)
			ormtest.AssertNoError(t, ff.save(ctx, db, "mug", &testMemFile{name: "mug", data: png4x8}, true))
			checkDimensions(t, p, ff, i64(4), i64(8))
			ormtest.AssertNoError(t, ff.delete(ctx, db, false))
			checkDimensions(t, p, ff, nil, nil)
		})

		tc.RunCtx(dv.className+"/test_dimensions", func(t *testing.T, ctx context.Context, db *conn.DB) {
			storage := newTestStorage(t.TempDir())
			p := dv.meta.New()
			_ = p.SetFieldValue("name", "Joe")
			ff := newFieldFile(p, mugField, storage, "", false)
			ormtest.AssertNoError(t, ff.save(ctx, db, "mug", &testMemFile{name: "mug", data: png4x8}, true))
			checkDimensions(t, p, ff, i64(4), i64(8))

			loaded, err := mgr(db).Get(ctx, orm.KV{"name": "Joe"})
			ormtest.AssertNoError(t, err)
			dbName, _ := loaded.GetFieldValue("mugshot")
			loadedFF := newFieldFile(loaded, mugField, storage, strOrEmpty(dbName), true)
			if loadedFF.wasOpened {
				t.Fatal("expected not opened on load from DB")
			}
			checkDimensions(t, loaded, loadedFF, i64(4), i64(8))
			if !loadedFF.wasOpened {
				t.Fatal("expected opened after computing dimensions")
			}
			loadedFF.wasOpened = false
			checkDimensions(t, loaded, loadedFF, i64(4), i64(8))
			if loadedFF.wasOpened {
				t.Fatal("expected dimensions cached without re-opening")
			}
			ormtest.AssertNoError(t, loadedFF.assignFile(&testMemFile{name: "mug2", data: png8x4}))
			checkDimensions(t, loaded, loadedFF, i64(8), i64(4))
		})
	}

	t.Run("ImageFieldNoDimensionsTests/test_post_init_not_connected", func(t *testing.T) {
		imgF := lookupField(PersonImageMeta, "mugshot").(*orm.ImageField)
		if imgF.WidthField != "" || imgF.HeightField != "" {
			t.Fatal("expected no dimension fields on PersonImage")
		}
	})

	tc.RunCtx("ImageFieldNoDimensionsTests/test_save_does_not_close_file", func(t *testing.T, ctx context.Context, db *conn.DB) {
		storage := newTestStorage(t.TempDir())
		p := PersonImageMeta.New()
		_ = p.SetFieldValue("name", "Joe")
		mf := &testMemFile{name: "mug", data: png4x8}
		ff := newFieldFile(p, lookupField(PersonImageMeta, "mugshot"), storage, "", false)
		ormtest.AssertNoError(t, ff.save(ctx, db, "mug", mf, true))
		if mf.closed {
			t.Fatal("expected caller file not closed")
		}
	})

	// TwoImageFieldTests (5 tests)
	twoMgr := func(db *conn.DB) *orm.Manager[orm.Model] {
		return orm.NewManager[orm.Model](db, PersonTwoImagesMeta)
	}
	mugF := lookupField(PersonTwoImagesMeta, "mugshot")
	headF := lookupField(PersonTwoImagesMeta, "headshot")

	tc.RunCtx("TwoImageFieldTests/test_constructor", func(t *testing.T, ctx context.Context, db *conn.DB) {
		storage := newTestStorage(t.TempDir())
		p := PersonTwoImagesMeta.New()
		ff1 := newFieldFile(p, mugF, storage, "", false)
		ff2 := newFieldFile(p, headF, storage, "", false)
		ormtest.AssertNoError(t, ff1.save(ctx, db, "mug", &testMemFile{name: "mug", data: png4x8}, false))
		ormtest.AssertNoError(t, ff2.save(ctx, db, "head", &testMemFile{name: "head", data: png8x4}, true))
		checkDimensions(t, p, ff1, i64(4), i64(8))
		checkDimensions(t, p, ff2, i64(8), i64(4))
	})

	tc.RunCtx("TwoImageFieldTests/test_create", func(t *testing.T, ctx context.Context, db *conn.DB) {
		storage := newTestStorage(t.TempDir())
		p := PersonTwoImagesMeta.New()
		ff1 := newFieldFile(p, mugF, storage, "", false)
		ff2 := newFieldFile(p, headF, storage, "", false)
		ormtest.AssertNoError(t, ff1.save(ctx, db, "mug", &testMemFile{name: "mug", data: png4x8}, false))
		ormtest.AssertNoError(t, ff2.save(ctx, db, "head", &testMemFile{name: "head", data: png8x4}, true))
		checkDimensions(t, p, ff1, i64(4), i64(8))
		checkDimensions(t, p, ff2, i64(8), i64(4))
	})

	t.Run("TwoImageFieldTests/test_assignment", func(t *testing.T) {
		storage := newTestStorage(t.TempDir())
		p := PersonTwoImagesMeta.New()
		ff1 := newFieldFile(p, mugF, storage, "", false)
		ff2 := newFieldFile(p, headF, storage, "", false)
		checkDimensions(t, p, ff1, nil, nil)
		checkDimensions(t, p, ff2, nil, nil)

		ormtest.AssertNoError(t, ff1.assignFile(&testMemFile{name: "mug", data: png4x8}))
		checkDimensions(t, p, ff1, i64(4), i64(8))
		checkDimensions(t, p, ff2, nil, nil)

		ormtest.AssertNoError(t, ff2.assignFile(&testMemFile{name: "head", data: png8x4}))
		checkDimensions(t, p, ff1, i64(4), i64(8))
		checkDimensions(t, p, ff2, i64(8), i64(4))

		ormtest.AssertNoError(t, ff1.assignFile(nil))
		checkDimensions(t, p, ff1, nil, nil)
		checkDimensions(t, p, ff2, i64(8), i64(4))

		ormtest.AssertNoError(t, ff2.assignFile(nil))
		checkDimensions(t, p, ff1, nil, nil)
		checkDimensions(t, p, ff2, nil, nil)
	})

	tc.RunCtx("TwoImageFieldTests/test_field_save_and_delete_methods", func(t *testing.T, ctx context.Context, db *conn.DB) {
		storage := newTestStorage(t.TempDir())
		p := PersonTwoImagesMeta.New()
		_ = p.SetFieldValue("name", "Joe")
		ff1 := newFieldFile(p, mugF, storage, "", false)
		ff2 := newFieldFile(p, headF, storage, "", false)
		ormtest.AssertNoError(t, ff1.save(ctx, db, "mug", &testMemFile{name: "mug", data: png4x8}, true))
		checkDimensions(t, p, ff1, i64(4), i64(8))
		checkDimensions(t, p, ff2, nil, nil)

		ormtest.AssertNoError(t, ff2.save(ctx, db, "head", &testMemFile{name: "head", data: png8x4}, true))
		checkDimensions(t, p, ff1, i64(4), i64(8))
		checkDimensions(t, p, ff2, i64(8), i64(4))

		ormtest.AssertNoError(t, ff2.delete(ctx, db, true))
		checkDimensions(t, p, ff1, i64(4), i64(8))
		checkDimensions(t, p, ff2, nil, nil)

		ormtest.AssertNoError(t, ff1.delete(ctx, db, false))
		checkDimensions(t, p, ff1, nil, nil)
		checkDimensions(t, p, ff2, nil, nil)
	})

	tc.RunCtx("TwoImageFieldTests/test_dimensions", func(t *testing.T, ctx context.Context, db *conn.DB) {
		storage := newTestStorage(t.TempDir())
		p := PersonTwoImagesMeta.New()
		_ = p.SetFieldValue("name", "Joe")
		ff1 := newFieldFile(p, mugF, storage, "", false)
		ff2 := newFieldFile(p, headF, storage, "", false)
		ormtest.AssertNoError(t, ff1.save(ctx, db, "mug", &testMemFile{name: "mug", data: png4x8}, false))
		ormtest.AssertNoError(t, ff2.save(ctx, db, "head", &testMemFile{name: "head", data: png8x4}, true))
		checkDimensions(t, p, ff1, i64(4), i64(8))
		checkDimensions(t, p, ff2, i64(8), i64(4))

		loaded, err := twoMgr(db).Get(ctx, orm.KV{"name": "Joe"})
		ormtest.AssertNoError(t, err)
		n1, _ := loaded.GetFieldValue("mugshot")
		n2, _ := loaded.GetFieldValue("headshot")
		l1 := newFieldFile(loaded, mugF, storage, strOrEmpty(n1), true)
		l2 := newFieldFile(loaded, headF, storage, strOrEmpty(n2), true)
		if l1.wasOpened || l2.wasOpened {
			t.Fatal("expected lazy load without opening")
		}
		checkDimensions(t, loaded, l1, i64(4), i64(8))
		checkDimensions(t, loaded, l2, i64(8), i64(4))
		if !l1.wasOpened || !l2.wasOpened {
			t.Fatal("expected opened after computing dimensions")
		}
		l1.wasOpened, l2.wasOpened = false, false
		checkDimensions(t, loaded, l1, i64(4), i64(8))
		checkDimensions(t, loaded, l2, i64(8), i64(4))
		if l1.wasOpened || l2.wasOpened {
			t.Fatal("expected cached dimensions")
		}
		ormtest.AssertNoError(t, l1.assignFile(&testMemFile{name: "mug2", data: png8x4}))
		ormtest.AssertNoError(t, l2.assignFile(&testMemFile{name: "head2", data: png4x8}))
		checkDimensions(t, loaded, l1, i64(8), i64(4))
		checkDimensions(t, loaded, l2, i64(4), i64(8))
	})

	// NoReadTests (1 test)
	tc.RunCtx("NoReadTests/test_width_height_correct_name_mangling_correct", func(t *testing.T, ctx context.Context, db *conn.DB) {
		storage := newTestStorage(t.TempDir())
		storage.allowRead = false
		nrMug := lookupField(PersonNoReadImageMeta, "mugshot")

		i1 := PersonNoReadImageMeta.New()
		ff1 := newFieldFile(i1, nrMug, storage, "", false)
		ormtest.AssertNoError(t, ff1.save(ctx, db, "mug", &testMemFile{name: "mug", data: png4x8}, true))
		w1, _ := i1.GetFieldValue("mugshot_width")
		h1, _ := i1.GetFieldValue("mugshot_height")
		if w1 != int64(4) || h1 != int64(8) {
			t.Fatalf("i1 dims = (%v, %v), want (4, 8)", w1, h1)
		}

		i2 := PersonNoReadImageMeta.New()
		ff2 := newFieldFile(i2, nrMug, storage, "", false)
		ormtest.AssertNoError(t, ff2.save(ctx, db, "mug", &testMemFile{name: "mug", data: png4x8}, true))
		if ff1.name == ff2.name {
			t.Fatalf("expected mangled distinct file names, both %q", ff1.name)
		}
		w2, _ := i2.GetFieldValue("mugshot_width")
		h2, _ := i2.GetFieldValue("mugshot_height")
		if w1 != w2 || h1 != h2 {
			t.Fatalf("dims mismatch: (%v,%v) vs (%v,%v)", w1, h1, w2, h2)
		}
	})
}
