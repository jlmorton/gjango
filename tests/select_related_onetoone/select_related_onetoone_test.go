package select_related_onetoone

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func assertFieldErrorMessage(t *testing.T, err error, want string) {
	t.Helper()
	ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("expected error containing %q, got %q", want, err.Error())
	}
}

func TestReverseSelectRelatedTestCase(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	user, err := UserObjects(db).Create(ctx, orm.KV{"username": "test"})
	ormtest.AssertNoError(t, err)
	_, err = UserProfileObjects(db).Create(ctx, orm.KV{"user": user, "state": "KS", "city": "Lawrence"})
	ormtest.AssertNoError(t, err)
	results, err := UserStatResultObjects(db).Create(ctx, orm.KV{"results": "first results"})
	ormtest.AssertNoError(t, err)
	userstat, err := UserStatObjects(db).Create(ctx, orm.KV{"user": user, "posts": 150, "results": results})
	ormtest.AssertNoError(t, err)
	_, err = StatDetailsObjects(db).Create(ctx, orm.KV{"base_stats": userstat, "comments": 259})
	ormtest.AssertNoError(t, err)

	user2, err := UserObjects(db).Create(ctx, orm.KV{"username": "bob"})
	ormtest.AssertNoError(t, err)
	results2, err := UserStatResultObjects(db).Create(ctx, orm.KV{"results": "moar results"})
	ormtest.AssertNoError(t, err)
	advstat, err := AdvancedUserStatObjects(db).Create(ctx, orm.KV{"user": user2, "posts": 200, "karma": 5, "results": results2})
	ormtest.AssertNoError(t, err)
	_, err = StatDetailsObjects(db).Create(ctx, orm.KV{"base_stats": advstat.UserstatPtrID, "comments": 250})
	ormtest.AssertNoError(t, err)

	_, err = Parent1Objects(db).Create(ctx, orm.KV{"name1": "Only Parent1"})
	ormtest.AssertNoError(t, err)
	_, err = Child1Objects(db).Create(ctx, orm.KV{"name1": "Child1 Parent1", "name2": "Child1 Parent2", "value": 1})
	ormtest.AssertNoError(t, err)
	p2, err := Parent2Objects(db).Create(ctx, orm.KV{"name2": "Child2 Parent2"})
	ormtest.AssertNoError(t, err)
	_, err = Child2Objects(db).Create(ctx, orm.KV{"name1": "Child2 Parent1", "parent2": p2, "value": 2})
	ormtest.AssertNoError(t, err)

	tc.RunCtx("ReverseSelectRelatedTestCase/test_basic", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			u, err := UserObjects(db).SelectRelated("userprofile").Get(ctx, orm.KV{"username": "test"})
			if err != nil {
				return err
			}
			up, err := u.Userprofile(ctx, db)
			if err != nil {
				return err
			}
			if up.StateField != "KS" {
				return fmt.Errorf("expected KS, got %q", up.StateField)
			}
			return nil
		})
	})

	tc.RunCtx("ReverseSelectRelatedTestCase/test_follow_next_level", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			u, err := UserObjects(db).SelectRelated("userstat__results").Get(ctx, orm.KV{"username": "test"})
			if err != nil {
				return err
			}
			us, err := u.Userstat(ctx, db)
			if err != nil {
				return err
			}
			if us.Posts != 150 {
				return fmt.Errorf("expected posts=150, got %d", us.Posts)
			}
			res, err := us.Results(ctx, db)
			if err != nil {
				return err
			}
			if res.Results != "first results" {
				return fmt.Errorf("expected 'first results', got %q", res.Results)
			}
			return nil
		})
	})

	tc.RunCtx("ReverseSelectRelatedTestCase/test_follow_two", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			u, err := UserObjects(db).SelectRelated("userprofile", "userstat").Get(ctx, orm.KV{"username": "test"})
			if err != nil {
				return err
			}
			up, err := u.Userprofile(ctx, db)
			if err != nil {
				return err
			}
			if up.StateField != "KS" {
				return fmt.Errorf("expected KS, got %q", up.StateField)
			}
			us, err := u.Userstat(ctx, db)
			if err != nil {
				return err
			}
			if us.Posts != 150 {
				return fmt.Errorf("expected 150, got %d", us.Posts)
			}
			return nil
		})
	})

	tc.RunCtx("ReverseSelectRelatedTestCase/test_follow_two_next_level", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			u, err := UserObjects(db).SelectRelated("userstat__results", "userstat__statdetails").Get(ctx, orm.KV{"username": "test"})
			if err != nil {
				return err
			}
			us, err := u.Userstat(ctx, db)
			if err != nil {
				return err
			}
			res, err := us.Results(ctx, db)
			if err != nil {
				return err
			}
			if res.Results != "first results" {
				return fmt.Errorf("expected 'first results', got %q", res.Results)
			}
			sd, err := us.Statdetails(ctx, db)
			if err != nil {
				return err
			}
			if sd.Comments != 259 {
				return fmt.Errorf("expected 259, got %d", sd.Comments)
			}
			return nil
		})
	})

	tc.RunCtx("ReverseSelectRelatedTestCase/test_forward_and_back", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			stat, err := UserStatObjects(db).SelectRelated("user__userprofile").Get(ctx, orm.KV{"user__username": "test"})
			if err != nil {
				return err
			}
			u, err := stat.User(ctx, db)
			if err != nil {
				return err
			}
			up, err := u.Userprofile(ctx, db)
			if err != nil {
				return err
			}
			if up.StateField != "KS" {
				return fmt.Errorf("expected KS, got %q", up.StateField)
			}
			us, err := u.Userstat(ctx, db)
			if err != nil {
				return err
			}
			if us.Posts != 150 {
				return fmt.Errorf("expected 150, got %d", us.Posts)
			}
			return nil
		})
	})

	tc.RunCtx("ReverseSelectRelatedTestCase/test_back_and_forward", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			u, err := UserObjects(db).SelectRelated("userstat").Get(ctx, orm.KV{"username": "test"})
			if err != nil {
				return err
			}
			us, err := u.Userstat(ctx, db)
			if err != nil {
				return err
			}
			usUser, err := us.User(ctx, db)
			if err != nil {
				return err
			}
			if usUser.Username != "test" {
				return fmt.Errorf("expected test, got %q", usUser.Username)
			}
			return nil
		})
	})

	tc.RunCtx("ReverseSelectRelatedTestCase/test_not_followed_by_default", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			u, err := UserObjects(db).SelectRelated().Get(ctx, orm.KV{"username": "test"})
			if err != nil {
				return err
			}
			us, err := u.Userstat(ctx, db)
			if err != nil {
				return err
			}
			if us.Posts != 150 {
				return fmt.Errorf("expected 150, got %d", us.Posts)
			}
			return nil
		})
	})

	tc.RunCtx("ReverseSelectRelatedTestCase/test_follow_from_child_class", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			stat, err := AdvancedUserStatObjects(db).SelectRelated("user", "statdetails").Get(ctx, orm.KV{"posts": 200})
			if err != nil {
				return err
			}
			cachedSD, ok := stat.State().GetCachedField("statdetails")
			if !ok || cachedSD == nil {
				return fmt.Errorf("expected cached statdetails on AdvancedUserStat")
			}
			sd := cachedSD.(*StatDetails)
			if sd.Comments != 250 {
				return fmt.Errorf("expected 250, got %d", sd.Comments)
			}
			u, err := stat.User(ctx, db)
			if err != nil {
				return err
			}
			if u.Username != "bob" {
				return fmt.Errorf("expected bob, got %q", u.Username)
			}
			return nil
		})
	})

	tc.RunCtx("ReverseSelectRelatedTestCase/test_follow_inheritance", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var stat *UserStat
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			var err error
			stat, err = UserStatObjects(db).SelectRelated("user", "advanceduserstat").Get(ctx, orm.KV{"posts": 200})
			if err != nil {
				return err
			}
			adv, err := stat.Advanceduserstat(ctx, db)
			if err != nil {
				return err
			}
			if adv.Posts != 200 {
				return fmt.Errorf("expected 200, got %d", adv.Posts)
			}
			u, err := stat.User(ctx, db)
			if err != nil {
				return err
			}
			if u.Username != "bob" {
				return fmt.Errorf("expected bob, got %q", u.Username)
			}
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			adv, err := stat.Advanceduserstat(ctx, db)
			if err != nil {
				return err
			}
			u, err := adv.User(ctx, db)
			if err != nil {
				return err
			}
			if u.Username != "bob" {
				return fmt.Errorf("expected bob, got %q", u.Username)
			}
			return nil
		})
	})

	tc.RunCtx("ReverseSelectRelatedTestCase/test_nullable_relation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		im, err := ImageObjects(db).Create(ctx, orm.KV{"name": "imag1"})
		ormtest.AssertNoError(t, err)
		p1, err := ProductObjects(db).Create(ctx, orm.KV{"name": "Django Plushie", "image": im})
		ormtest.AssertNoError(t, err)
		p2, err := ProductObjects(db).Create(ctx, orm.KV{"name": "Talking Django Plushie"})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			result, err := ProductObjects(db).SelectRelated("image").Fetch(ctx)
			if err != nil {
				return err
			}
			slices.SortFunc(result, func(a, b *Product) int {
				return strings.Compare(a.Name, b.Name)
			})
			if len(result) != 2 || result[0].Name != "Django Plushie" || result[1].Name != "Talking Django Plushie" {
				return fmt.Errorf("unexpected products: %v", result)
			}
			p1Img, err := p1.Image(ctx, db)
			if err != nil {
				return err
			}
			if !orm.Equal(p1Img, im) {
				return fmt.Errorf("expected %v, got %v", im, p1Img)
			}
			p2Img, err := p2.Image(ctx, db)
			if err != nil {
				return err
			}
			if p2Img != nil {
				return fmt.Errorf("expected nil image, got %v", p2Img)
			}
			return nil
		})
	})

	tc.RunCtx("ReverseSelectRelatedTestCase/test_missing_reverse", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			u, err := UserObjects(db).SelectRelated("userprofile").Get(ctx, orm.KV{"username": "bob"})
			if err != nil {
				return err
			}
			_, err = u.Userprofile(ctx, db)
			ormtest.AssertDoesNotExist(t, err)
			return nil
		})
	})

	tc.RunCtx("ReverseSelectRelatedTestCase/test_nullable_missing_reverse", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := ImageObjects(db).Create(ctx, orm.KV{"name": "imag1"})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			img, err := ImageObjects(db).SelectRelated("product").Get(ctx)
			if err != nil {
				return err
			}
			_, err = img.Product(ctx, db)
			ormtest.AssertDoesNotExist(t, err)
			return nil
		})
	})

	tc.RunCtx("ReverseSelectRelatedTestCase/test_parent_only", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var p *Parent1
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			var err error
			p, err = Parent1Objects(db).SelectRelated("child1").Get(ctx, orm.KV{"name1": "Only Parent1"})
			return err
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			_, err := p.Child1(ctx, db)
			ormtest.AssertDoesNotExist(t, err)
			return nil
		})
	})

	tc.RunCtx("ReverseSelectRelatedTestCase/test_multiple_subclass", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			p, err := Parent1Objects(db).SelectRelated("child1").Get(ctx, orm.KV{"name1": "Child1 Parent1"})
			if err != nil {
				return err
			}
			c1, err := p.Child1(ctx, db)
			if err != nil {
				return err
			}
			if c1.Name2 != "Child1 Parent2" {
				return fmt.Errorf("expected 'Child1 Parent2', got %q", c1.Name2)
			}
			return nil
		})
	})

	tc.RunCtx("ReverseSelectRelatedTestCase/test_onetoone_with_subclass", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			p, err := Parent2Objects(db).SelectRelated("child2").Get(ctx, orm.KV{"name2": "Child2 Parent2"})
			if err != nil {
				return err
			}
			c2, err := p.Child2(ctx, db)
			if err != nil {
				return err
			}
			if c2.Name1 != "Child2 Parent1" {
				return fmt.Errorf("expected 'Child2 Parent1', got %q", c2.Name1)
			}
			return nil
		})
	})

	tc.RunCtx("ReverseSelectRelatedTestCase/test_onetoone_with_two_subclasses", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			p, err := Parent2Objects(db).SelectRelated("child2", "child2__child3").Get(ctx, orm.KV{"name2": "Child2 Parent2"})
			if err != nil {
				return err
			}
			c2, err := p.Child2(ctx, db)
			if err != nil {
				return err
			}
			if c2.Name1 != "Child2 Parent1" {
				return fmt.Errorf("expected 'Child2 Parent1', got %q", c2.Name1)
			}
			_, err = c2.Child3(ctx, db)
			ormtest.AssertDoesNotExist(t, err)
			return nil
		})

		p3, err := Parent2Objects(db).Create(ctx, orm.KV{"name2": "Child3 Parent2"})
		ormtest.AssertNoError(t, err)
		_, err = Child3Objects(db).Create(ctx, orm.KV{"name1": "Child3 Parent1", "parent2": p3, "value": 2, "value3": 3})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			p, err := Parent2Objects(db).SelectRelated("child2", "child2__child3").Get(ctx, orm.KV{"name2": "Child3 Parent2"})
			if err != nil {
				return err
			}
			c2, err := p.Child2(ctx, db)
			if err != nil {
				return err
			}
			if c2.Name1 != "Child3 Parent1" {
				return fmt.Errorf("expected 'Child3 Parent1', got %q", c2.Name1)
			}
			c3, err := c2.Child3(ctx, db)
			if err != nil {
				return err
			}
			if c3.Value3 != 3 || c3.Value != c2.Value || c3.Name1 != c2.Name1 {
				return fmt.Errorf("unexpected c3 fields: %+v vs c2: %+v", c3, c2)
			}
			return nil
		})
	})

	tc.RunCtx("ReverseSelectRelatedTestCase/test_multiinheritance_two_subclasses", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			p, err := Parent1Objects(db).SelectRelated("child1", "child1__child4").Get(ctx, orm.KV{"name1": "Child1 Parent1"})
			if err != nil {
				return err
			}
			c1, err := p.Child1(ctx, db)
			if err != nil {
				return err
			}
			if c1.Name2 != "Child1 Parent2" || c1.Name1 != p.Name1 {
				return fmt.Errorf("unexpected c1: %+v", c1)
			}
			_, err = c1.Child4(ctx, db)
			ormtest.AssertDoesNotExist(t, err)
			return nil
		})

		_, err := Child4Objects(db).Create(ctx, orm.KV{"name1": "n1", "name2": "n2", "value": 1, "value4": 4})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			p, err := Parent2Objects(db).SelectRelated("child1", "child1__child4").Get(ctx, orm.KV{"name2": "n2"})
			if err != nil {
				return err
			}
			if p.Name2 != "n2" {
				return fmt.Errorf("expected n2, got %q", p.Name2)
			}
			c1, err := p.Child1(ctx, db)
			if err != nil {
				return err
			}
			if c1.Name1 != "n1" || c1.Name2 != p.Name2 || c1.Value != 1 {
				return fmt.Errorf("unexpected c1: %+v", c1)
			}
			c4, err := c1.Child4(ctx, db)
			if err != nil {
				return err
			}
			if c4.Name1 != c1.Name1 || c4.Name2 != c1.Name2 || c4.Value != c1.Value || c4.Value4 != 4 {
				return fmt.Errorf("unexpected c4: %+v", c4)
			}
			return nil
		})
	})

	tc.RunCtx("ReverseSelectRelatedTestCase/test_inheritance_deferred", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c, err := Child4Objects(db).Create(ctx, orm.KV{"name1": "n1", "name2": "n2", "value": 1, "value4": 4})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			p, err := Parent2Objects(db).SelectRelated("child1").Only("id2", "child1__value").Get(ctx, orm.KV{"name2": "n2"})
			if err != nil {
				return err
			}
			if p.Id2 != c.Id2 {
				return fmt.Errorf("expected id2=%d, got %d", c.Id2, p.Id2)
			}
			c1, err := p.Child1(ctx, db)
			if err != nil {
				return err
			}
			if c1.Value != 1 {
				return fmt.Errorf("expected value=1, got %d", c1.Value)
			}
			return nil
		})

		p, err := Parent2Objects(db).SelectRelated("child1").Only("id2", "child1__value").Get(ctx, orm.KV{"name2": "n2"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			if !p.State().IsDeferred("name2") {
				return fmt.Errorf("expected p.name2 to be deferred")
			}
			if err := p.RefreshFromDB(ctx, db, orm.WithRefreshFields("name2")); err != nil {
				return err
			}
			if p.Name2 != "n2" {
				return fmt.Errorf("expected n2, got %q", p.Name2)
			}
			return nil
		})

		p, err = Parent2Objects(db).SelectRelated("child1").Only("id2", "child1__value").Get(ctx, orm.KV{"name2": "n2"})
		ormtest.AssertNoError(t, err)
		c1, err := p.Child1(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			if !c1.State().IsDeferred("name2") {
				return fmt.Errorf("expected c1.name2 to be deferred")
			}
			if err := c1.RefreshFromDB(ctx, db, orm.WithRefreshFields("name2")); err != nil {
				return err
			}
			if c1.Name2 != "n2" {
				return fmt.Errorf("expected n2, got %q", c1.Name2)
			}
			return nil
		})
	})

	tc.RunCtx("ReverseSelectRelatedTestCase/test_inheritance_deferred2", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c, err := Child4Objects(db).Create(ctx, orm.KV{"name1": "n1", "name2": "n2", "value": 1, "value4": 4})
		ormtest.AssertNoError(t, err)

		qs := Parent2Objects(db).SelectRelated("child1", "child1__child4").Only("id2", "child1__value", "child1__child4__value4")
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			p, err := qs.Get(ctx, orm.KV{"name2": "n2"})
			if err != nil {
				return err
			}
			if p.Id2 != c.Id2 {
				return fmt.Errorf("expected id2=%d, got %d", c.Id2, p.Id2)
			}
			c1, err := p.Child1(ctx, db)
			if err != nil {
				return err
			}
			if c1.Value != 1 {
				return fmt.Errorf("expected value=1, got %d", c1.Value)
			}
			c4, err := c1.Child4(ctx, db)
			if err != nil {
				return err
			}
			if c4.Value4 != 4 || c4.Id2 != c.Id2 {
				return fmt.Errorf("expected value4=4, id2=%d, got value4=%d, id2=%d", c.Id2, c4.Value4, c4.Id2)
			}
			return nil
		})

		p, err := qs.Get(ctx, orm.KV{"name2": "n2"})
		ormtest.AssertNoError(t, err)
		c1, err := p.Child1(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			if err := c1.RefreshFromDB(ctx, db, orm.WithRefreshFields("name2")); err != nil {
				return err
			}
			if c1.Name2 != "n2" {
				return fmt.Errorf("expected n2, got %q", c1.Name2)
			}
			return nil
		})

		p, err = qs.Get(ctx, orm.KV{"name2": "n2"})
		ormtest.AssertNoError(t, err)
		c1, err = p.Child1(ctx, db)
		ormtest.AssertNoError(t, err)
		c4, err := c1.Child4(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			if c1.Value != 1 || c4.Value4 != 4 {
				return fmt.Errorf("unexpected values: %d, %d", c1.Value, c4.Value4)
			}
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			if err := c1.RefreshFromDB(ctx, db, orm.WithRefreshFields("name1")); err != nil {
				return err
			}
			if err := c4.RefreshFromDB(ctx, db, orm.WithRefreshFields("name1")); err != nil {
				return err
			}
			if c1.Name1 != "n1" || c4.Name1 != "n1" {
				return fmt.Errorf("expected n1, got %q, %q", c1.Name1, c4.Name1)
			}
			return nil
		})
	})

	tc.RunCtx("ReverseSelectRelatedTestCase/test_self_relation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		item1, err := LinkedListObjects(db).Create(ctx, orm.KV{"name": "item1"})
		ormtest.AssertNoError(t, err)
		_, err = LinkedListObjects(db).Create(ctx, orm.KV{"name": "item2", "previous_item": item1})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			item1DB, err := LinkedListObjects(db).SelectRelated("next_item").Get(ctx, orm.KV{"name": "item1"})
			if err != nil {
				return err
			}
			next, err := item1DB.NextItem(ctx, db)
			if err != nil {
				return err
			}
			if next.Name != "item2" {
				return fmt.Errorf("expected item2, got %q", next.Name)
			}
			return nil
		})
	})
}

func TestReverseSelectRelatedValidationTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	const nonRelationalError = "Non-relational field given in select_related: '%s'. Choices are: %s"
	const invalidError = "Invalid field name(s) given in select_related: '%s'. Choices are: %s"

	tc.RunCtx("ReverseSelectRelatedValidationTests/test_reverse_related_validation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		fields := "userprofile, userstat"

		_, err := UserObjects(db).SelectRelated("foobar").Fetch(ctx)
		assertFieldErrorMessage(t, err, fmt.Sprintf(invalidError, "foobar", fields))

		_, err = UserObjects(db).SelectRelated("username").Fetch(ctx)
		assertFieldErrorMessage(t, err, fmt.Sprintf(nonRelationalError, "username", fields))
	})

	tc.RunCtx("ReverseSelectRelatedValidationTests/test_reverse_related_validation_with_filtered_relation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		fields := "userprofile, userstat, relation"
		_, err := UserObjects(db).Annotate(map[string]orm.Expression{
			"relation": orm.NewFilteredRelation("userprofile"),
		}).SelectRelated("foobar").Fetch(ctx)
		assertFieldErrorMessage(t, err, fmt.Sprintf(invalidError, "foobar", fields))
	})
}
