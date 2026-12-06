package foreign_object

import (
	"context"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
)

var currentTranslationLang = "en"

func withTranslationLang(lang string, fn func()) {
	prev := currentTranslationLang
	currentTranslationLang = lang
	defer func() {
		currentTranslationLang = prev
	}()
	fn()
}

func wireForeignObjectHooks() {
	orm.RegisterDefault("foreign_object.Membership", "date_joined", func() any {
		return time.Now().UTC()
	})
	orm.RegisterDefault("foreign_object.membership", "date_joined", func() any {
		return time.Now().UTC()
	})

	wireActiveTranslation := func(fieldName string, useQ bool) {
		f, err := ArticleMeta.GetField(fieldName)
		if err != nil {
			return
		}
		fo, ok := f.(*orm.ForeignObject)
		if !ok {
			return
		}
		langField, lErr := ArticleTranslationMeta.GetField("lang")
		if lErr != nil {
			return
		}
		fo.SkipSetLocalFields = true
		fo.ExtraRestriction = func(tableAlias, _ string) (orm.Expression, error) {
			return orm.Exact(orm.NewCol(tableAlias, langField, langField), currentTranslationLang), nil
		}
		fo.ExtraDescriptorFilter = func(orm.Model) []any {
			if useQ {
				return []any{orm.Q(orm.KV{"lang": currentTranslationLang})}
			}
			return []any{orm.KV{"lang": currentTranslationLang}}
		}
	}
	wireActiveTranslation("active_translation", false)
	wireActiveTranslation("active_translation_q", true)

	directFalse := false
	slugField, sErr := SlugPageMeta.GetField("slug")
	if sErr == nil {
		if df, err := SlugPageMeta.GetField("descendants"); err == nil {
			if fo, ok := df.(*orm.ForeignObject); ok {
				fo.EmptyJoiningFields = true
				fo.ForwardPathDirect = &directFalse
				fo.ForwardTargetPK = true
				fo.ExtraRestriction = func(tableAlias, parentAlias string) (orm.Expression, error) {
					return orm.StartsWith(slugField.GetCol(tableAlias), slugField.GetCol(parentAlias)), nil
				}
				fo.ReverseExtraRestriction = func(tableAlias, parentAlias string) (orm.Expression, error) {
					return orm.StartsWith(slugField.GetCol(parentAlias), slugField.GetCol(tableAlias)), nil
				}
			}
		}
		if cf, err := SlugPageMeta.GetField("containers"); err == nil {
			if fo, ok := cf.(*orm.ForeignObject); ok {
				fo.EmptyJoiningFields = true
				fo.ForwardPathDirect = &directFalse
				fo.ForwardTargetPK = true
				fo.ExtraRestriction = nil
				fo.ReverseExtraRestriction = nil
			}
		}
	}
}

func init() {
	wireForeignObjectHooks()
}

func (m *Membership) GetPerson(ctx context.Context, db *conn.DB) (*Person, error) {
	res, err := orm.GetForeignObject(ctx, db, m, "person")
	if err != nil || res == nil {
		return nil, err
	}
	return res.(*Person), nil
}

func (m *Membership) GetGroup(ctx context.Context, db *conn.DB) (*Group, error) {
	res, err := orm.GetForeignObject(ctx, db, m, "group")
	if err != nil || res == nil {
		return nil, err
	}
	return res.(*Group), nil
}

func (p *Person) MembershipSet(db *conn.DB) (*orm.RelatedManager, error) {
	return orm.NewRelatedManagerByName(db, p, "membership_set")
}

func (f *Friendship) GetToFriend(ctx context.Context, db *conn.DB) (*Person, error) {
	res, err := orm.GetForeignObject(ctx, db, f, "to_friend")
	if err != nil || res == nil {
		return nil, err
	}
	return res.(*Person), nil
}

func (f *Friendship) GetFromFriend(ctx context.Context, db *conn.DB) (*Person, error) {
	res, err := orm.GetForeignObject(ctx, db, f, "from_friend")
	if err != nil || res == nil {
		return nil, err
	}
	return res.(*Person), nil
}

func (a *Article) GetActiveTranslation(ctx context.Context, db *conn.DB) (*ArticleTranslation, error) {
	res, err := orm.GetForeignObject(ctx, db, a, "active_translation")
	if err != nil || res == nil {
		return nil, err
	}
	return res.(*ArticleTranslation), nil
}

func (a *Article) GetActiveTranslationQ(ctx context.Context, db *conn.DB) (*ArticleTranslation, error) {
	res, err := orm.GetForeignObject(ctx, db, a, "active_translation_q")
	if err != nil || res == nil {
		return nil, err
	}
	return res.(*ArticleTranslation), nil
}

func (n *NewsArticle) GetActiveTranslation(ctx context.Context, db *conn.DB) (*ArticleTranslation, error) {
	res, err := orm.GetForeignObject(ctx, db, n, "active_translation")
	if err != nil || res == nil {
		return nil, err
	}
	return res.(*ArticleTranslation), nil
}

func (s *SlugPage) Descendants(db *conn.DB) *orm.QuerySet[*SlugPage] {
	return SlugPageObjects(db).Filter(orm.KV{"ascendants": s})
}

func (s *SlugPage) Ascendants(db *conn.DB) (*orm.RelatedManager, error) {
	return orm.NewRelatedManagerByName(db, s, "ascendants")
}
