package update_only_fields

import (
	"context"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func TestUpdateOnlyFields(t *testing.T) {
	t.Run("UpdateOnlyFieldsTests", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
		errPrefix := "The following fields do not exist in this model, are m2m fields, primary keys, or are non-concrete fields: "

		tc.RunCtx("test_update_fields_basic", func(t *testing.T, ctx context.Context, db *conn.DB) {
			s, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Sara", "gender": "F"})
			ormtest.AssertNoError(t, err)
			if s.Gender != "F" {
				t.Fatalf("expected Gender='F', got %q", s.Gender)
			}

			s.Gender = "M"
			s.Name = "Ian"
			ormtest.AssertNoError(t, s.Save(ctx, db, orm.WithUpdateFields("name")))

			s2, err := PersonObjects(db).Get(ctx, orm.KV{"pk": s.PK()})
			ormtest.AssertNoError(t, err)
			if s2.Gender != "F" {
				t.Fatalf("expected Gender='F', got %q", s2.Gender)
			}
			if s2.Name != "Ian" {
				t.Fatalf("expected Name='Ian', got %q", s2.Name)
			}
		})

		tc.RunCtx("test_update_fields_deferred", func(t *testing.T, ctx context.Context, db *conn.DB) {
			s, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Sara", "gender": "F", "pid": 22})
			ormtest.AssertNoError(t, err)
			if s.Gender != "F" {
				t.Fatalf("expected Gender='F', got %q", s.Gender)
			}

			s1, err := PersonObjects(db).Defer("gender", "pid").Get(ctx, orm.KV{"pk": s.PK()})
			ormtest.AssertNoError(t, err)
			s1.Name = "Emily"
			s1.Gender = "M"

			ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
				return s1.Save(txCtx, db)
			})

			s2, err := PersonObjects(db).Get(ctx, orm.KV{"pk": s1.PK()})
			ormtest.AssertNoError(t, err)
			if s2.Name != "Emily" {
				t.Fatalf("expected Name='Emily', got %q", s2.Name)
			}
			if s2.Gender != "M" {
				t.Fatalf("expected Gender='M', got %q", s2.Gender)
			}
			if !s2.Pid.Valid || s2.Pid.V != 22 {
				t.Fatalf("expected Pid=22 preserved, got %+v", s2.Pid)
			}
		})

		tc.RunCtx("test_update_fields_only_1", func(t *testing.T, ctx context.Context, db *conn.DB) {
			s, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Sara", "gender": "F"})
			ormtest.AssertNoError(t, err)
			if s.Gender != "F" {
				t.Fatalf("expected Gender='F', got %q", s.Gender)
			}

			s1, err := PersonObjects(db).Only("name").Get(ctx, orm.KV{"pk": s.PK()})
			ormtest.AssertNoError(t, err)
			s1.Name = "Emily"
			s1.Gender = "M"

			ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
				return s1.Save(txCtx, db)
			})

			s2, err := PersonObjects(db).Get(ctx, orm.KV{"pk": s1.PK()})
			ormtest.AssertNoError(t, err)
			if s2.Name != "Emily" {
				t.Fatalf("expected Name='Emily', got %q", s2.Name)
			}
			if s2.Gender != "M" {
				t.Fatalf("expected Gender='M', got %q", s2.Gender)
			}
		})

		tc.RunCtx("test_update_fields_only_2", func(t *testing.T, ctx context.Context, db *conn.DB) {
			s, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Sara", "gender": "F", "pid": 22})
			ormtest.AssertNoError(t, err)
			if s.Gender != "F" {
				t.Fatalf("expected Gender='F', got %q", s.Gender)
			}

			s1, err := PersonObjects(db).Only("name").Get(ctx, orm.KV{"pk": s.PK()})
			ormtest.AssertNoError(t, err)
			s1.Name = "Emily"
			s1.Gender = "M"

			ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
				return s1.Save(txCtx, db, orm.WithUpdateFields("pid"))
			})

			s2, err := PersonObjects(db).Get(ctx, orm.KV{"pk": s1.PK()})
			ormtest.AssertNoError(t, err)
			if s2.Name != "Sara" {
				t.Fatalf("expected Name='Sara', got %q", s2.Name)
			}
			if s2.Gender != "F" {
				t.Fatalf("expected Gender='F', got %q", s2.Gender)
			}
		})

		tc.RunCtx("test_update_fields_only_repeated", func(t *testing.T, ctx context.Context, db *conn.DB) {
			s, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Sara", "gender": "F"})
			ormtest.AssertNoError(t, err)
			if s.Gender != "F" {
				t.Fatalf("expected Gender='F', got %q", s.Gender)
			}

			s1, err := PersonObjects(db).Only("name").Get(ctx, orm.KV{"pk": s.PK()})
			ormtest.AssertNoError(t, err)
			s1.Gender = "M"
			ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
				return s1.Save(txCtx, db)
			})

			// save() should not fetch deferred fields
			s1, err = PersonObjects(db).Only("name").Get(ctx, orm.KV{"pk": s.PK()})
			ormtest.AssertNoError(t, err)
			ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
				return s1.Save(txCtx, db)
			})
		})

		tc.RunCtx("test_update_fields_inheritance_defer", func(t *testing.T, ctx context.Context, db *conn.DB) {
			profileBoss, err := ProfileObjects(db).Create(ctx, orm.KV{"name": "Boss", "salary": 3000.0})
			ormtest.AssertNoError(t, err)
			e1, err := EmployeeObjects(db).Create(ctx, orm.KV{
				"name":         "Sara",
				"gender":       "F",
				"employee_num": 1,
				"profile":      profileBoss,
			})
			ormtest.AssertNoError(t, err)

			e1, err = EmployeeObjects(db).Only("name").Get(ctx, orm.KV{"pk": e1.PK()})
			ormtest.AssertNoError(t, err)
			e1.Name = "Linda"
			ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
				return e1.Save(txCtx, db)
			})

			reloaded, err := EmployeeObjects(db).Get(ctx, orm.KV{"pk": e1.PK()})
			ormtest.AssertNoError(t, err)
			if reloaded.Name != "Linda" {
				t.Fatalf("expected Name='Linda', got %q", reloaded.Name)
			}
		})

		tc.RunCtx("test_update_fields_fk_defer", func(t *testing.T, ctx context.Context, db *conn.DB) {
			profileBoss, err := ProfileObjects(db).Create(ctx, orm.KV{"name": "Boss", "salary": 3000.0})
			ormtest.AssertNoError(t, err)
			profileRec, err := ProfileObjects(db).Create(ctx, orm.KV{"name": "Receptionist", "salary": 1000.0})
			ormtest.AssertNoError(t, err)
			e1, err := EmployeeObjects(db).Create(ctx, orm.KV{
				"name":         "Sara",
				"gender":       "F",
				"employee_num": 1,
				"profile":      profileBoss,
			})
			ormtest.AssertNoError(t, err)

			e1, err = EmployeeObjects(db).Only("profile").Get(ctx, orm.KV{"pk": e1.PK()})
			ormtest.AssertNoError(t, err)
			e1.SetProfile(profileRec)
			ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
				return e1.Save(txCtx, db)
			})
			reloaded, err := EmployeeObjects(db).Get(ctx, orm.KV{"pk": e1.PK()})
			ormtest.AssertNoError(t, err)
			if !reloaded.ProfileID.Valid || reloaded.ProfileID.V != profileRec.ID {
				t.Fatalf("expected ProfileID=%d, got %+v", profileRec.ID, reloaded.ProfileID)
			}

			e1.ProfileID = types.Some(profileBoss.ID)
			ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
				return e1.Save(txCtx, db)
			})
			reloaded, err = EmployeeObjects(db).Get(ctx, orm.KV{"pk": e1.PK()})
			ormtest.AssertNoError(t, err)
			if !reloaded.ProfileID.Valid || reloaded.ProfileID.V != profileBoss.ID {
				t.Fatalf("expected ProfileID=%d, got %+v", profileBoss.ID, reloaded.ProfileID)
			}
		})

		tc.RunCtx("test_select_related_only_interaction", func(t *testing.T, ctx context.Context, db *conn.DB) {
			profileBoss, err := ProfileObjects(db).Create(ctx, orm.KV{"name": "Boss", "salary": 3000.0})
			ormtest.AssertNoError(t, err)
			e1, err := EmployeeObjects(db).Create(ctx, orm.KV{
				"name":         "Sara",
				"gender":       "F",
				"employee_num": 1,
				"profile":      profileBoss,
			})
			ormtest.AssertNoError(t, err)

			e1, err = EmployeeObjects(db).Only("profile__salary").SelectRelated("profile").Get(ctx, orm.KV{"pk": e1.PK()})
			ormtest.AssertNoError(t, err)
			profileBoss.Name = "Clerk"
			profileBoss.Salary = 1000.0
			ormtest.AssertNoError(t, profileBoss.Save(ctx, db))

			// The loaded salary of 3000 gets saved, the name of 'Clerk' isn't overwritten.
			cachedProf := e1.CachedProfile()
			if cachedProf == nil {
				t.Fatal("expected CachedProfile() to be populated from SelectRelated")
			}
			ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
				return cachedProf.Save(txCtx, db)
			})

			reloadedProfile, err := ProfileObjects(db).Get(ctx, orm.KV{"pk": profileBoss.PK()})
			ormtest.AssertNoError(t, err)
			if reloadedProfile.Name != profileBoss.Name {
				t.Fatalf("expected Name=%q, got %q", profileBoss.Name, reloadedProfile.Name)
			}
			if reloadedProfile.Salary != 3000.0 {
				t.Fatalf("expected Salary=3000, got %v", reloadedProfile.Salary)
			}
		})

		tc.RunCtx("test_update_fields_m2m", func(t *testing.T, ctx context.Context, db *conn.DB) {
			profileBoss, err := ProfileObjects(db).Create(ctx, orm.KV{"name": "Boss", "salary": 3000.0})
			ormtest.AssertNoError(t, err)
			e1, err := EmployeeObjects(db).Create(ctx, orm.KV{
				"name":         "Sara",
				"gender":       "F",
				"employee_num": 1,
				"profile":      profileBoss,
			})
			ormtest.AssertNoError(t, err)
			a1, err := AccountObjects(db).Create(ctx, orm.KV{"num": 1})
			ormtest.AssertNoError(t, err)
			a2, err := AccountObjects(db).Create(ctx, orm.KV{"num": 2})
			ormtest.AssertNoError(t, err)
			accts, err := e1.Accounts(db)
			ormtest.AssertNoError(t, err)
			ormtest.AssertNoError(t, accts.Set(ctx, []any{a1, a2}))

			err = e1.Save(ctx, db, orm.WithUpdateFields("accounts"))
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), errPrefix+"accounts") {
				t.Fatalf("unexpected error: %v", err)
			}
		})

		tc.RunCtx("test_update_fields_inheritance", func(t *testing.T, ctx context.Context, db *conn.DB) {
			profileBoss, err := ProfileObjects(db).Create(ctx, orm.KV{"name": "Boss", "salary": 3000.0})
			ormtest.AssertNoError(t, err)
			profileRec, err := ProfileObjects(db).Create(ctx, orm.KV{"name": "Receptionist", "salary": 1000.0})
			ormtest.AssertNoError(t, err)
			e1, err := EmployeeObjects(db).Create(ctx, orm.KV{
				"name":         "Sara",
				"gender":       "F",
				"employee_num": 1,
				"profile":      profileBoss,
			})
			ormtest.AssertNoError(t, err)

			e1.Name = "Ian"
			e1.Gender = "M"
			ormtest.AssertNoError(t, e1.Save(ctx, db, orm.WithUpdateFields("name")))

			e2, err := EmployeeObjects(db).Get(ctx, orm.KV{"pk": e1.PK()})
			ormtest.AssertNoError(t, err)
			if e2.Name != "Ian" || e2.Gender != "F" || !e2.ProfileID.Valid || e2.ProfileID.V != profileBoss.ID {
				t.Fatalf("unexpected e2: %+v", e2)
			}

			e2.SetProfile(profileRec)
			e2.Name = "Sara"
			ormtest.AssertNoError(t, e2.Save(ctx, db, orm.WithUpdateFields("profile")))

			e3, err := EmployeeObjects(db).Get(ctx, orm.KV{"pk": e1.PK()})
			ormtest.AssertNoError(t, err)
			if e3.Name != "Ian" || !e3.ProfileID.Valid || e3.ProfileID.V != profileRec.ID {
				t.Fatalf("unexpected e3: %+v", e3)
			}

			ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
				e3.SetProfile(profileBoss)
				return e3.Save(txCtx, db, orm.WithUpdateFields("profile_id"))
			})

			e4, err := EmployeeObjects(db).Get(ctx, orm.KV{"pk": e3.PK()})
			ormtest.AssertNoError(t, err)
			if !e4.ProfileID.Valid || e4.ProfileID.V != profileBoss.ID {
				t.Fatalf("expected ProfileID=%d, got %+v", profileBoss.ID, e4.ProfileID)
			}
		})

		tc.RunCtx("test_update_fields_inheritance_with_proxy_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
			profileBoss, err := ProfileObjects(db).Create(ctx, orm.KV{"name": "Boss", "salary": 3000.0})
			ormtest.AssertNoError(t, err)
			profileRec, err := ProfileObjects(db).Create(ctx, orm.KV{"name": "Receptionist", "salary": 1000.0})
			ormtest.AssertNoError(t, err)
			e1, err := ProxyEmployeeObjects(db).Create(ctx, orm.KV{
				"name":         "Sara",
				"gender":       "F",
				"employee_num": 1,
				"profile":      profileBoss,
			})
			ormtest.AssertNoError(t, err)

			e1.Name = "Ian"
			e1.Gender = "M"
			ormtest.AssertNoError(t, e1.Save(ctx, db, orm.WithUpdateFields("name")))

			e2, err := ProxyEmployeeObjects(db).Get(ctx, orm.KV{"pk": e1.PK()})
			ormtest.AssertNoError(t, err)
			if e2.Name != "Ian" || e2.Gender != "F" || !e2.ProfileID.Valid || e2.ProfileID.V != profileBoss.ID {
				t.Fatalf("unexpected e2: %+v", e2)
			}

			e2.SetProfile(profileRec)
			e2.Name = "Sara"
			ormtest.AssertNoError(t, e2.Save(ctx, db, orm.WithUpdateFields("profile")))

			e3, err := ProxyEmployeeObjects(db).Get(ctx, orm.KV{"pk": e1.PK()})
			ormtest.AssertNoError(t, err)
			if e3.Name != "Ian" || !e3.ProfileID.Valid || e3.ProfileID.V != profileRec.ID {
				t.Fatalf("unexpected e3: %+v", e3)
			}
		})

		tc.RunCtx("test_update_fields_signals", func(t *testing.T, ctx context.Context, db *conn.DB) {
			p, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Sara", "gender": "F"})
			ormtest.AssertNoError(t, err)

			var preSaveData [][]string
			var postSaveData [][]string
			origBefore := PersonMeta.BeforeSave
			origAfter := PersonMeta.AfterSave
			t.Cleanup(func() {
				PersonMeta.BeforeSave = origBefore
				PersonMeta.AfterSave = origAfter
			})
			PersonMeta.BeforeSave = func(ctx context.Context, model orm.Model, adding bool) error {
				preSaveData = append(preSaveData, append([]string(nil), model.State().UpdateFields...))
				return nil
			}
			PersonMeta.AfterSave = func(ctx context.Context, model orm.Model, created bool) error {
				postSaveData = append(postSaveData, append([]string(nil), model.State().UpdateFields...))
				return nil
			}

			ormtest.AssertNoError(t, p.Save(ctx, db, orm.WithUpdateFields("name")))
			if len(preSaveData) != 1 || len(preSaveData[0]) != 1 || preSaveData[0][0] != "name" {
				t.Fatalf("unexpected pre_save update_fields: %v", preSaveData)
			}
			if len(postSaveData) != 1 || len(postSaveData[0]) != 1 || postSaveData[0][0] != "name" {
				t.Fatalf("unexpected post_save update_fields: %v", postSaveData)
			}
		})

		tc.RunCtx("test_update_fields_incorrect_params", func(t *testing.T, ctx context.Context, db *conn.DB) {
			s, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Sara", "gender": "F"})
			ormtest.AssertNoError(t, err)

			err = s.Save(ctx, db, orm.WithUpdateFields("first_name"))
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), errPrefix+"first_name") {
				t.Fatalf("unexpected error: %v", err)
			}

			// Passing characters of "name" separately (mirroring Python's update_fields="name" iterable pitfall)
			err = s.Save(ctx, db, orm.WithUpdateFields("n", "a", "m", "e"))
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), errPrefix) {
				t.Fatalf("unexpected error: %v", err)
			}
		})

		tc.RunCtx("test_empty_update_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
			s, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Sara", "gender": "F"})
			ormtest.AssertNoError(t, err)

			var preCount, postCount int
			origBefore := PersonMeta.BeforeSave
			origAfter := PersonMeta.AfterSave
			t.Cleanup(func() {
				PersonMeta.BeforeSave = origBefore
				PersonMeta.AfterSave = origAfter
			})
			PersonMeta.BeforeSave = func(ctx context.Context, model orm.Model, adding bool) error {
				preCount++
				return nil
			}
			PersonMeta.AfterSave = func(ctx context.Context, model orm.Model, created bool) error {
				postCount++
				return nil
			}

			ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(txCtx context.Context) error {
				return s.Save(txCtx, db, orm.WithUpdateFields())
			})
			if preCount != 0 || postCount != 0 {
				t.Fatalf("expected 0 signal invocations, got pre=%d post=%d", preCount, postCount)
			}
		})

		tc.RunCtx("test_empty_update_fields_positional_save", func(t *testing.T, ctx context.Context, db *conn.DB) {
			s, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Sara", "gender": "F"})
			ormtest.AssertNoError(t, err)
			s.Name = "Other"

			ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(txCtx context.Context) error {
				return s.Save(txCtx, db, orm.WithUpdateFields())
			})
			ormtest.AssertNoError(t, s.RefreshFromDB(ctx, db))
			if s.Name != "Sara" {
				t.Fatalf("expected Name='Sara' (save skipped), got %q", s.Name)
			}
		})

		tc.RunCtx("test_empty_update_fields_positional_asave", func(t *testing.T, ctx context.Context, db *conn.DB) {
			s, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Sara", "gender": "F"})
			ormtest.AssertNoError(t, err)
			s.Name = "Other"

			done := make(chan error, 1)
			go func() {
				done <- s.Save(ctx, db, orm.WithUpdateFields())
			}()
			ormtest.AssertNoError(t, <-done)

			ormtest.AssertNoError(t, s.RefreshFromDB(ctx, db))
			if s.Name != "Sara" {
				t.Fatalf("expected Name='Sara' (async save skipped), got %q", s.Name)
			}
		})

		tc.RunCtx("test_num_queries_inheritance", func(t *testing.T, ctx context.Context, db *conn.DB) {
			s, err := EmployeeObjects(db).Create(ctx, orm.KV{"name": "Sara", "gender": "F"})
			ormtest.AssertNoError(t, err)
			s.EmployeeNum = 1
			s.Name = "Emily"
			ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
				return s.Save(txCtx, db, orm.WithUpdateFields("employee_num"))
			})
			s, err = EmployeeObjects(db).Get(ctx, orm.KV{"pk": s.PK()})
			ormtest.AssertNoError(t, err)
			if s.EmployeeNum != 1 || s.Name != "Sara" {
				t.Fatalf("unexpected s: %+v", s)
			}

			s.EmployeeNum = 2
			s.Name = "Emily"
			ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
				return s.Save(txCtx, db, orm.WithUpdateFields("name"))
			})
			s, err = EmployeeObjects(db).Get(ctx, orm.KV{"pk": s.PK()})
			ormtest.AssertNoError(t, err)
			if s.Name != "Emily" || s.EmployeeNum != 1 {
				t.Fatalf("unexpected s: %+v", s)
			}

			empCnt, err := EmployeeObjects(db).Count(ctx)
			ormtest.AssertNoError(t, err)
			persCnt, err := PersonObjects(db).Count(ctx)
			ormtest.AssertNoError(t, err)
			if empCnt != 1 || persCnt != 1 {
				t.Fatalf("expected empCnt=1, persCnt=1, got %d, %d", empCnt, persCnt)
			}

			ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(txCtx context.Context) error {
				return s.Save(txCtx, db, orm.WithUpdateFields("name", "employee_num"))
			})
		})

		tc.RunCtx("test_update_non_concrete_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
			profileBoss, err := ProfileObjects(db).Create(ctx, orm.KV{"name": "Boss", "salary": 3000.0})
			ormtest.AssertNoError(t, err)
			err = profileBoss.Save(ctx, db, orm.WithUpdateFields("non_concrete"))
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), errPrefix+"non_concrete") {
				t.Fatalf("unexpected error: %v", err)
			}
		})

		tc.RunCtx("test_update_pk_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
			personBoss, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Boss", "gender": "F"})
			ormtest.AssertNoError(t, err)
			err = personBoss.Save(ctx, db, orm.WithUpdateFields("id"))
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), errPrefix+"id") {
				t.Fatalf("unexpected error: %v", err)
			}
		})

		tc.RunCtx("test_update_inherited_pk_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
			employeeBoss, err := EmployeeObjects(db).Create(ctx, orm.KV{"name": "Boss", "gender": "F"})
			ormtest.AssertNoError(t, err)
			err = employeeBoss.Save(ctx, db, orm.WithUpdateFields("id"))
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), errPrefix+"id") {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	})
}
