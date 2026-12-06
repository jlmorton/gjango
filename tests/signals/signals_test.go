package signals

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func signalCounts() [4]int {
	return [4]int{
		orm.PreSave.ReceiverCount(),
		orm.PostSave.ReceiverCount(),
		orm.PreDelete.ReceiverCount(),
		orm.PostDelete.ReceiverCount(),
	}
}

func assertSignalCountsUnchanged(t *testing.T, before [4]int) {
	t.Helper()
	after := signalCounts()
	if before != after {
		t.Fatalf("signal receiver leak: before=%v, after=%v", before, after)
	}
}

func TestSignalTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{
			PersonMeta, CarMeta, AuthorMeta, BookMeta, BookAuthorsMeta, PageMeta,
		},
	})

	suite.RunTestCase("SignalTests/test_model_pre_init_and_post_init", func(t *testing.T, tc *ormtest.TestCase) {
		before := signalCounts()
		defer assertSignalCountsUnchanged(t, before)

		var data []any
		ormtest.AssertNoError(t, orm.PreInit.Connect("pre_init_cb", func(ev orm.PreInitEvent) (any, error) {
			data = append(data, ev.Kwargs)
			return nil, nil
		}))
		defer orm.PreInit.Disconnect("pre_init_cb")

		ormtest.AssertNoError(t, orm.PostInit.Connect("post_init_cb", func(ev orm.PostInitEvent) (any, error) {
			data = append(data, ev.Instance)
			return nil, nil
		}))
		defer orm.PostInit.Disconnect("post_init_cb")

		p1, err := orm.InitModel(PersonMeta, orm.KV{"first_name": "John", "last_name": "Doe"})
		ormtest.AssertNoError(t, err)
		if len(data) != 2 {
			t.Fatalf("got len=%d, want 2: %#v", len(data), data)
		}
		kw, ok := data[0].(orm.KV)
		if !ok || kw["first_name"] != "John" || kw["last_name"] != "Doe" {
			t.Fatalf("data[0] = %#v", data[0])
		}
		if data[1] != p1 {
			t.Fatalf("data[1] = %v, want %v", data[1], p1)
		}
	})

	suite.RunTestCase("SignalTests/test_save_signals", func(t *testing.T, tc *ormtest.TestCase) {
		before := signalCounts()
		defer assertSignalCountsUnchanged(t, before)

		ctx := tc.Ctx()
		db := tc.DB()

		type entry struct {
			instance orm.Model
			sender   *orm.ModelMeta
			created  *bool
			raw      bool
		}
		var data []entry

		ormtest.AssertNoError(t, orm.PreSave.Connect("pre_save", func(ev orm.PreSaveEvent) (any, error) {
			data = append(data, entry{instance: ev.Instance, sender: ev.Sender, raw: ev.Raw})
			return nil, nil
		}))
		defer orm.PreSave.Disconnect("pre_save")

		ormtest.AssertNoError(t, orm.PostSave.Connect("post_save", func(ev orm.PostSaveEvent) (any, error) {
			c := ev.Created
			data = append(data, entry{instance: ev.Instance, sender: ev.Sender, created: &c, raw: ev.Raw})
			return nil, nil
		}))
		defer orm.PostSave.Disconnect("post_save")

		p1, err := PersonObjects(db).Create(ctx, orm.KV{"first_name": "John", "last_name": "Smith"})
		ormtest.AssertNoError(t, err)
		if len(data) != 2 || data[0].instance != p1 || data[0].sender != PersonMeta || data[0].raw != false ||
			data[1].instance != p1 || data[1].sender != PersonMeta || *data[1].created != true || data[1].raw != false {
			t.Fatalf("create signals mismatch: %+v", data)
		}
		data = nil

		p1.FirstName = "Tom"
		ormtest.AssertNoError(t, p1.Save(ctx, db))
		if len(data) != 2 || *data[1].created != false || data[1].raw != false {
			t.Fatalf("update signals mismatch: %+v", data)
		}
		data = nil

		ormtest.AssertNoError(t, orm.SaveBase(ctx, db, p1, orm.WithRaw()))
		if len(data) != 2 || data[0].raw != true || *data[1].created != false || data[1].raw != true {
			t.Fatalf("raw save signals mismatch: %+v", data)
		}
		data = nil

		p2 := NewPerson()
		p2.FirstName = "James"
		p2.LastName = "Jones"
		p2.ID = 99999
		ormtest.AssertNoError(t, p2.Save(ctx, db))
		if len(data) != 2 || *data[1].created != true || data[1].raw != false {
			t.Fatalf("explicit pk 99999 signals mismatch: %+v", data)
		}
		data = nil

		p2.ID = 99998
		ormtest.AssertNoError(t, p2.Save(ctx, db))
		if len(data) != 2 || *data[1].created != true || data[1].raw != false {
			t.Fatalf("explicit pk 99998 signals mismatch: %+v", data)
		}
		data = nil

		p3, err := PersonObjects(db).Defer("first_name").Get(ctx, orm.KV{"pk": p1.PK()})
		ormtest.AssertNoError(t, err)
		p3.LastName = "Reese"
		ormtest.AssertNoError(t, p3.Save(ctx, db))
		if len(data) != 2 || data[0].sender != PersonMeta || *data[1].created != false || data[1].sender != PersonMeta {
			t.Fatalf("deferred save signals mismatch: %+v", data)
		}
	})

	suite.RunTestCase("SignalTests/test_delete_signals", func(t *testing.T, tc *ormtest.TestCase) {
		before := signalCounts()
		defer assertSignalCountsUnchanged(t, before)

		ctx := tc.Ctx()
		db := tc.DB()

		type entry struct {
			instance orm.Model
			sender   *orm.ModelMeta
			idIsZero bool
			origin   any
		}
		var data []entry

		ormtest.AssertNoError(t, orm.PreDelete.Connect("pre_del", func(ev orm.PreDeleteEvent) (any, error) {
			data = append(data, entry{ev.Instance, ev.Sender, ev.Instance.PK() == int64(0), ev.Origin})
			return nil, nil
		}))
		defer orm.PreDelete.Disconnect("pre_del")

		ormtest.AssertNoError(t, orm.PostDelete.Connect("post_del", func(ev orm.PostDeleteEvent) (any, error) {
			data = append(data, entry{ev.Instance, ev.Sender, ev.Instance.PK() == int64(0), ev.Origin})
			return nil, nil
		}))
		defer orm.PostDelete.Disconnect("post_del")

		p1, err := PersonObjects(db).Create(ctx, orm.KV{"first_name": "John", "last_name": "Smith"})
		ormtest.AssertNoError(t, err)
		_, _, err = p1.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		if len(data) != 2 || data[0].instance != p1 || data[0].origin != p1 || data[1].instance != p1 || data[1].origin != p1 || data[0].idIsZero || data[1].idIsZero {
			t.Fatalf("p1 delete signals mismatch: %+v", data)
		}
		data = nil

		p2 := NewPerson()
		p2.FirstName = "James"
		p2.LastName = "Jones"
		p2.ID = 99999
		ormtest.AssertNoError(t, p2.Save(ctx, db))
		p2.ID = 99998
		ormtest.AssertNoError(t, p2.Save(ctx, db))
		_, _, err = p2.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		if len(data) != 2 || data[0].instance != p2 || data[0].origin != p2 || data[1].instance != p2 || data[1].origin != p2 {
			t.Fatalf("p2 delete signals mismatch: %+v", data)
		}

		ormtest.AssertQuerySetEqualTransform(t, ctx, PersonObjects(db).All(), []string{"James Jones"}, func(p *Person) string {
			return p.FirstName + " " + p.LastName
		})
	})

	suite.RunTestCase("SignalTests/test_delete_signals_origin_model", func(t *testing.T, tc *ormtest.TestCase) {
		before := signalCounts()
		defer assertSignalCountsUnchanged(t, before)

		ctx := tc.Ctx()
		db := tc.DB()

		type pair struct {
			sender *orm.ModelMeta
			origin any
		}
		var data []pair

		person, err := PersonObjects(db).Create(ctx, orm.KV{"first_name": "John", "last_name": "Smith"})
		ormtest.AssertNoError(t, err)
		book, err := BookObjects(db).Create(ctx, orm.KV{"name": "Rayuela"})
		ormtest.AssertNoError(t, err)
		_, err = PageObjects(db).Create(ctx, orm.KV{"text": "Page 1", "book": book})
		ormtest.AssertNoError(t, err)
		_, err = PageObjects(db).Create(ctx, orm.KV{"text": "Page 2", "book": book})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNoError(t, orm.PreDelete.Connect("pre_del_org", func(ev orm.PreDeleteEvent) (any, error) {
			data = append(data, pair{ev.Sender, ev.Origin})
			return nil, nil
		}))
		defer orm.PreDelete.Disconnect("pre_del_org")
		ormtest.AssertNoError(t, orm.PostDelete.Connect("post_del_org", func(ev orm.PostDeleteEvent) (any, error) {
			data = append(data, pair{ev.Sender, ev.Origin})
			return nil, nil
		}))
		defer orm.PostDelete.Disconnect("post_del_org")

		_, _, err = person.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		wantPerson := []pair{{PersonMeta, person}, {PersonMeta, person}}
		if !reflect.DeepEqual(data, wantPerson) {
			t.Fatalf("person delete: got %+v, want %+v", data, wantPerson)
		}
		data = nil

		_, _, err = book.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		wantBook := []pair{
			{PageMeta, book}, {PageMeta, book}, {BookMeta, book},
			{PageMeta, book}, {PageMeta, book}, {BookMeta, book},
		}
		if !reflect.DeepEqual(data, wantBook) {
			t.Fatalf("book cascade delete:\n  got:  %+v\n  want: %+v", data, wantBook)
		}
	})

	suite.RunTestCase("SignalTests/test_delete_signals_origin_queryset", func(t *testing.T, tc *ormtest.TestCase) {
		before := signalCounts()
		defer assertSignalCountsUnchanged(t, before)

		ctx := tc.Ctx()
		db := tc.DB()

		type pair struct {
			sender *orm.ModelMeta
			origin any
		}
		var data []pair

		_, err := PersonObjects(db).Create(ctx, orm.KV{"first_name": "John", "last_name": "Smith"})
		ormtest.AssertNoError(t, err)
		book, err := BookObjects(db).Create(ctx, orm.KV{"name": "Rayuela"})
		ormtest.AssertNoError(t, err)
		_, err = PageObjects(db).Create(ctx, orm.KV{"text": "Page 1", "book": book})
		ormtest.AssertNoError(t, err)
		_, err = PageObjects(db).Create(ctx, orm.KV{"text": "Page 2", "book": book})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNoError(t, orm.PreDelete.Connect("pre_del_qs", func(ev orm.PreDeleteEvent) (any, error) {
			data = append(data, pair{ev.Sender, ev.Origin})
			return nil, nil
		}))
		defer orm.PreDelete.Disconnect("pre_del_qs")
		ormtest.AssertNoError(t, orm.PostDelete.Connect("post_del_qs", func(ev orm.PostDeleteEvent) (any, error) {
			data = append(data, pair{ev.Sender, ev.Origin})
			return nil, nil
		}))
		defer orm.PostDelete.Disconnect("post_del_qs")

		qsPerson := PersonObjects(db).All()
		_, _, err = qsPerson.Delete(ctx)
		ormtest.AssertNoError(t, err)
		wantPerson := []pair{{PersonMeta, qsPerson}, {PersonMeta, qsPerson}}
		if !reflect.DeepEqual(data, wantPerson) {
			t.Fatalf("qsPerson delete: got %+v, want %+v", data, wantPerson)
		}
		data = nil

		qsBook := BookObjects(db).All()
		_, _, err = qsBook.Delete(ctx)
		ormtest.AssertNoError(t, err)
		wantBook := []pair{
			{PageMeta, qsBook}, {PageMeta, qsBook}, {BookMeta, qsBook},
			{PageMeta, qsBook}, {PageMeta, qsBook}, {BookMeta, qsBook},
		}
		if !reflect.DeepEqual(data, wantBook) {
			t.Fatalf("qsBook delete:\n  got:  %+v\n  want: %+v", data, wantBook)
		}
	})

	suite.RunTestCase("SignalTests/test_decorators", func(t *testing.T, tc *ormtest.TestCase) {
		before := signalCounts()
		defer assertSignalCountsUnchanged(t, before)

		var data []orm.Model
		ormtest.AssertNoError(t, orm.PreSave.Connect("dec1", func(ev orm.PreSaveEvent) (any, error) {
			data = append(data, ev.Instance)
			return nil, nil
		}))
		defer orm.PreSave.Disconnect("dec1")

		ormtest.AssertNoError(t, orm.PreSave.Connect("dec2", func(ev orm.PreSaveEvent) (any, error) {
			data = append(data, ev.Instance)
			return nil, nil
		}, orm.WithSender(CarMeta)))
		defer orm.PreSave.Disconnect("dec2", orm.WithSender(CarMeta))

		c1, err := CarObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"make": "Volkswagen", "model": "Passat"})
		ormtest.AssertNoError(t, err)
		if len(data) != 2 || data[0] != c1 || data[1] != c1 {
			t.Fatalf("got %+v, want [%v, %v]", data, c1, c1)
		}
	})

	suite.RunTestCase("SignalTests/test_save_and_delete_signals_with_m2m", func(t *testing.T, tc *ormtest.TestCase) {
		before := signalCounts()
		defer assertSignalCountsUnchanged(t, before)

		ctx := tc.Ctx()
		db := tc.DB()
		var data []string

		nameOf := func(m orm.Model) string {
			if v, err := m.GetFieldValue("name"); err == nil {
				return fmt.Sprint(v)
			}
			return ""
		}

		ormtest.AssertNoError(t, orm.PreSave.Connect("m2m_presave", func(ev orm.PreSaveEvent) (any, error) {
			data = append(data, "pre_save signal, "+nameOf(ev.Instance))
			if ev.Raw {
				data = append(data, "Is raw")
			}
			return nil, nil
		}))
		defer orm.PreSave.Disconnect("m2m_presave")

		ormtest.AssertNoError(t, orm.PostSave.Connect("m2m_postsave", func(ev orm.PostSaveEvent) (any, error) {
			data = append(data, "post_save signal, "+nameOf(ev.Instance))
			if ev.Created {
				data = append(data, "Is created")
			} else {
				data = append(data, "Is updated")
			}
			if ev.Raw {
				data = append(data, "Is raw")
			}
			return nil, nil
		}))
		defer orm.PostSave.Disconnect("m2m_postsave")

		ormtest.AssertNoError(t, orm.PreDelete.Connect("m2m_predel", func(ev orm.PreDeleteEvent) (any, error) {
			data = append(data, "pre_delete signal, "+nameOf(ev.Instance))
			return nil, nil
		}))
		defer orm.PreDelete.Disconnect("m2m_predel")

		ormtest.AssertNoError(t, orm.PostDelete.Connect("m2m_postdel", func(ev orm.PostDeleteEvent) (any, error) {
			data = append(data, "post_delete signal, "+nameOf(ev.Instance))
			return nil, nil
		}))
		defer orm.PostDelete.Disconnect("m2m_postdel")

		a1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Neal Stephenson"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, data, []string{
			"pre_save signal, Neal Stephenson",
			"post_save signal, Neal Stephenson",
			"Is created",
		})
		data = nil

		b1, err := BookObjects(db).Create(ctx, orm.KV{"name": "Snow Crash"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, data, []string{
			"pre_save signal, Snow Crash",
			"post_save signal, Snow Crash",
			"Is created",
		})
		data = nil

		authorsMgr, err := b1.Authors(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, authorsMgr.Set(ctx, []any{a1}))
		ormtest.AssertValuesEqual(t, data, []string(nil))
		ormtest.AssertNoError(t, authorsMgr.Set(ctx, nil))
		ormtest.AssertValuesEqual(t, data, []string(nil))
	})

	suite.RunTestCase("SignalTests/test_disconnect_in_dispatch", func(t *testing.T, tc *ormtest.TestCase) {
		before := signalCounts()
		defer assertSignalCountsUnchanged(t, before)

		aRun := false
		bRun := false
		ormtest.AssertNoError(t, orm.PostSave.Connect("handler_a", func(ev orm.PostSaveEvent) (any, error) {
			aRun = true
			orm.PostSave.Disconnect("handler_a", orm.WithSender(ev.Sender))
			return nil, nil
		}, orm.WithSender(PersonMeta)))

		ormtest.AssertNoError(t, orm.PostSave.Connect("handler_b", func(ev orm.PostSaveEvent) (any, error) {
			bRun = true
			orm.PostSave.Disconnect("handler_b", orm.WithSender(ev.Sender))
			return nil, nil
		}, orm.WithSender(PersonMeta)))

		_, err := PersonObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"first_name": "John", "last_name": "Smith"})
		ormtest.AssertNoError(t, err)
		if !aRun || !bRun {
			t.Fatalf("expected both handlers to run: aRun=%v bRun=%v", aRun, bRun)
		}
		if orm.PostSave.ReceiverCount() != 0 {
			t.Fatalf("expected 0 receivers remaining, got %d", orm.PostSave.ReceiverCount())
		}
	})

	suite.RunTestCase("SignalTests/test_lazy_model_signal", func(t *testing.T, tc *ormtest.TestCase) {
		before := signalCounts()
		defer assertSignalCountsUnchanged(t, before)

		ormtest.AssertNoError(t, orm.PreInit.Connect("weak_cb", func(orm.PreInitEvent) (any, error) { return nil, nil }, orm.WithWeak(true)))
		if !orm.PreInit.Disconnect("weak_cb") {
			t.Fatal("expected disconnect weak_cb to return true")
		}
		ormtest.AssertNoError(t, orm.PreInit.Connect("strong_cb", func(orm.PreInitEvent) (any, error) { return nil, nil }, orm.WithWeak(false)))
		if !orm.PreInit.Disconnect("strong_cb") {
			t.Fatal("expected disconnect strong_cb to return true")
		}
	})

	suite.RunTestCase("SignalTests/test_disconnect_model", func(t *testing.T, tc *ormtest.TestCase) {
		before := signalCounts()
		defer assertSignalCountsUnchanged(t, before)

		reg := orm.NewRegistry()
		createdMeta := &orm.ModelMeta{AppLabel: "signals", ModelName: "created", ObjectName: "Created"}
		ormtest.AssertNoError(t, reg.Register(createdMeta))

		var received []orm.PostInitEvent
		ormtest.AssertNoError(t, orm.PostInit.Connect("disc_model", func(ev orm.PostInitEvent) (any, error) {
			received = append(received, ev)
			return nil, nil
		}, orm.WithSender(createdMeta), orm.WithSignalRegistry(reg)))

		if !orm.PostInit.Disconnect("disc_model", orm.WithSender(createdMeta), orm.WithSignalRegistry(reg)) {
			t.Fatal("expected first Disconnect to return true")
		}
		if orm.PostInit.Disconnect("disc_model", orm.WithSender(createdMeta), orm.WithSignalRegistry(reg)) {
			t.Fatal("expected second Disconnect to return false")
		}
		_, err := orm.InitModel(createdMeta, nil)
		ormtest.AssertNoError(t, err)
		if len(received) != 0 {
			t.Fatalf("expected 0 events, got %d", len(received))
		}
	})
}

func TestLazyModelRefTests(t *testing.T) {
	t.Run("LazyModelRefTests/test_invalid_sender_model_name", func(t *testing.T) {
		before := signalCounts()
		defer assertSignalCountsUnchanged(t, before)

		err := orm.PostInit.Connect("bad_lazy", func(orm.PostInitEvent) (any, error) { return nil, nil }, orm.WithSenderLabel("invalid"))
		want := "Invalid model reference 'invalid'. String model references must be of the form 'app_label.ModelName'."
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("got err = %v, want %q", err, want)
		}
	})

	t.Run("LazyModelRefTests/test_already_loaded_model", func(t *testing.T) {
		before := signalCounts()
		defer assertSignalCountsUnchanged(t, before)

		reg := orm.NewRegistry()
		ormtest.AssertNoError(t, RegisterModels(reg))
		var received []orm.PostInitEvent
		ormtest.AssertNoError(t, orm.PostInit.Connect("loaded_book", func(ev orm.PostInitEvent) (any, error) {
			received = append(received, ev)
			return nil, nil
		}, orm.WithSenderLabel("signals.Book"), orm.WithSignalRegistry(reg)))
		defer orm.PostInit.Disconnect("loaded_book", orm.WithSender(BookMeta))

		inst, err := orm.InitModel(BookMeta, nil)
		ormtest.AssertNoError(t, err)
		if len(received) != 1 || received[0].Sender != BookMeta || received[0].Instance != inst {
			t.Fatalf("got %+v", received)
		}
	})

	t.Run("LazyModelRefTests/test_not_loaded_model", func(t *testing.T) {
		before := signalCounts()
		defer assertSignalCountsUnchanged(t, before)

		reg := orm.NewRegistry()
		var received []orm.PostInitEvent
		ormtest.AssertNoError(t, orm.PostInit.Connect("not_loaded", func(ev orm.PostInitEvent) (any, error) {
			received = append(received, ev)
			return nil, nil
		}, orm.WithSenderLabel("signals.Created"), orm.WithSignalRegistry(reg)))

		createdMeta := &orm.ModelMeta{AppLabel: "signals", ModelName: "created", ObjectName: "Created"}
		ormtest.AssertNoError(t, reg.Register(createdMeta))
		defer orm.PostInit.Disconnect("not_loaded", orm.WithSender(createdMeta))

		inst, err := orm.InitModel(createdMeta, nil)
		ormtest.AssertNoError(t, err)
		if len(received) != 1 || received[0].Sender != createdMeta || received[0].Instance != inst {
			t.Fatalf("got %+v", received)
		}
	})

	t.Run("LazyModelRefTests/test_disconnect_registered_model", func(t *testing.T) {
		before := signalCounts()
		defer assertSignalCountsUnchanged(t, before)

		reg := orm.NewRegistry()
		createdMeta := &orm.ModelMeta{AppLabel: "signals", ModelName: "created", ObjectName: "Created"}
		ormtest.AssertNoError(t, reg.Register(createdMeta))

		var received []orm.PostInitEvent
		ormtest.AssertNoError(t, orm.PostInit.Connect("disc_reg", func(ev orm.PostInitEvent) (any, error) {
			received = append(received, ev)
			return nil, nil
		}, orm.WithSenderLabel("signals.Created"), orm.WithSignalRegistry(reg)))

		if !orm.PostInit.Disconnect("disc_reg", orm.WithSenderLabel("signals.Created"), orm.WithSignalRegistry(reg)) {
			t.Fatal("expected Disconnect to return true")
		}
		if orm.PostInit.Disconnect("disc_reg", orm.WithSenderLabel("signals.Created"), orm.WithSignalRegistry(reg)) {
			t.Fatal("expected second Disconnect to return false")
		}
		_, err := orm.InitModel(createdMeta, nil)
		ormtest.AssertNoError(t, err)
		if len(received) != 0 {
			t.Fatalf("expected 0 events, got %d", len(received))
		}
	})

	t.Run("LazyModelRefTests/test_disconnect_unregistered_model", func(t *testing.T) {
		before := signalCounts()
		defer assertSignalCountsUnchanged(t, before)

		reg := orm.NewRegistry()
		var received []orm.PostInitEvent
		ormtest.AssertNoError(t, orm.PostInit.Connect("disc_unreg", func(ev orm.PostInitEvent) (any, error) {
			received = append(received, ev)
			return nil, nil
		}, orm.WithSenderLabel("signals.Created"), orm.WithSignalRegistry(reg)))

		orm.PostInit.Disconnect("disc_unreg", orm.WithSenderLabel("signals.Created"), orm.WithSignalRegistry(reg))
		orm.PostInit.Disconnect("disc_unreg", orm.WithSenderLabel("signals.Created"), orm.WithSignalRegistry(reg))

		createdMeta := &orm.ModelMeta{AppLabel: "signals", ModelName: "created", ObjectName: "Created"}
		ormtest.AssertNoError(t, reg.Register(createdMeta))

		_, err := orm.InitModel(createdMeta, nil)
		ormtest.AssertNoError(t, err)
		if len(received) != 0 {
			t.Fatalf("expected 0 events, got %d", len(received))
		}
	})

	t.Run("LazyModelRefTests/test_register_model_class_senders_immediately", func(t *testing.T) {
		before := signalCounts()
		defer assertSignalCountsUnchanged(t, before)

		reg2 := orm.NewRegistry()
		ormtest.AssertNoError(t, orm.PostInit.Connect("imm_book", func(orm.PostInitEvent) (any, error) {
			return nil, nil
		}, orm.WithSender(BookMeta), orm.WithSignalRegistry(reg2)))
		defer orm.PostInit.Disconnect("imm_book", orm.WithSender(BookMeta))

		if reg2.PendingSignalOpsCount() != 0 {
			t.Fatalf("PendingSignalOpsCount = %d, want 0", reg2.PendingSignalOpsCount())
		}
	})
}

func TestAsyncReceiversTests(t *testing.T) {
	t.Run("AsyncReceiversTests/test_asend", func(t *testing.T) {
		sig := orm.NewSignal[struct{}]()
		syncParam := 0
		asyncParam := 0
		ormtest.AssertNoError(t, sig.Connect("sync", func(struct{}) (any, error) {
			syncParam++
			return syncParam, nil
		}))
		ormtest.AssertNoError(t, sig.Connect("async", func(struct{}) (any, error) {
			asyncParam++
			return asyncParam, nil
		}, orm.WithAsync()))

		res, err := sig.ASend(context.Background(), nil, struct{}{})
		ormtest.AssertNoError(t, err)
		want := []orm.SignalResult{{Receiver: "sync", Value: 1}, {Receiver: "async", Value: 1}}
		if !reflect.DeepEqual(res, want) {
			t.Fatalf("got %+v, want %+v", res, want)
		}
	})

	t.Run("AsyncReceiversTests/test_send", func(t *testing.T) {
		sig := orm.NewSignal[struct{}]()
		syncParam := 0
		asyncParam := 0
		ormtest.AssertNoError(t, sig.Connect("sync", func(struct{}) (any, error) {
			syncParam++
			return syncParam, nil
		}))
		ormtest.AssertNoError(t, sig.Connect("async", func(struct{}) (any, error) {
			asyncParam++
			return asyncParam, nil
		}, orm.WithAsync()))

		res, err := sig.Send(nil, struct{}{})
		ormtest.AssertNoError(t, err)
		want := []orm.SignalResult{{Receiver: "sync", Value: 1}, {Receiver: "async", Value: 1}}
		if !reflect.DeepEqual(res, want) {
			t.Fatalf("got %+v, want %+v", res, want)
		}
	})

	t.Run("AsyncReceiversTests/test_send_robust", func(t *testing.T) {
		sig := orm.NewSignal[struct{}]()
		recErr := errors.New("receiver exception")
		syncParam := 0
		asyncParam := 0
		ormtest.AssertNoError(t, sig.Connect("failing_async", func(struct{}) (any, error) {
			return nil, recErr
		}, orm.WithAsync()))
		ormtest.AssertNoError(t, sig.Connect("async", func(struct{}) (any, error) {
			asyncParam++
			return asyncParam, nil
		}, orm.WithAsync()))
		ormtest.AssertNoError(t, sig.Connect("sync", func(struct{}) (any, error) {
			syncParam++
			return syncParam, nil
		}))

		res := sig.SendRobust(nil, struct{}{})
		want := []orm.SignalResult{
			{Receiver: "sync", Value: 1, Err: nil},
			{Receiver: "failing_async", Value: nil, Err: recErr},
			{Receiver: "async", Value: 1, Err: nil},
		}
		if !reflect.DeepEqual(res, want) {
			t.Fatalf("got %+v, want %+v", res, want)
		}
	})

	t.Run("AsyncReceiversTests/test_asend_robust", func(t *testing.T) {
		sig := orm.NewSignal[struct{}]()
		recErr := errors.New("receiver exception")
		syncParam := 0
		asyncParam := 0
		ormtest.AssertNoError(t, sig.Connect("failing_async", func(struct{}) (any, error) {
			return nil, recErr
		}, orm.WithAsync()))
		ormtest.AssertNoError(t, sig.Connect("async", func(struct{}) (any, error) {
			asyncParam++
			return asyncParam, nil
		}, orm.WithAsync()))
		ormtest.AssertNoError(t, sig.Connect("sync", func(struct{}) (any, error) {
			syncParam++
			return syncParam, nil
		}))

		res := sig.ASendRobust(context.Background(), nil, struct{}{})
		want := []orm.SignalResult{
			{Receiver: "sync", Value: 1, Err: nil},
			{Receiver: "failing_async", Value: nil, Err: recErr},
			{Receiver: "async", Value: 1, Err: nil},
		}
		if !reflect.DeepEqual(res, want) {
			t.Fatalf("got %+v, want %+v", res, want)
		}
	})

	t.Run("AsyncReceiversTests/test_asend_only_async_receivers", func(t *testing.T) {
		sig := orm.NewSignal[struct{}]()
		asyncParam := 0
		ormtest.AssertNoError(t, sig.Connect("async", func(struct{}) (any, error) {
			asyncParam++
			return asyncParam, nil
		}, orm.WithAsync()))

		res, err := sig.ASend(context.Background(), nil, struct{}{})
		ormtest.AssertNoError(t, err)
		want := []orm.SignalResult{{Receiver: "async", Value: 1}}
		if !reflect.DeepEqual(res, want) {
			t.Fatalf("got %+v, want %+v", res, want)
		}
	})

	t.Run("AsyncReceiversTests/test_asend_robust_only_async_receivers", func(t *testing.T) {
		sig := orm.NewSignal[struct{}]()
		asyncParam := 0
		ormtest.AssertNoError(t, sig.Connect("async", func(struct{}) (any, error) {
			asyncParam++
			return asyncParam, nil
		}, orm.WithAsync()))

		res := sig.ASendRobust(context.Background(), nil, struct{}{})
		want := []orm.SignalResult{{Receiver: "async", Value: 1}}
		if !reflect.DeepEqual(res, want) {
			t.Fatalf("got %+v, want %+v", res, want)
		}
	})
}
