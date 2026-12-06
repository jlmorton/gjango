package orm

import (
	"fmt"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
)

// Site mirrors django.contrib.sites.models.Site.
type Site struct {
	BaseModel
	ID     int64
	Domain string
	Name   string
}

// SiteMeta holds the runtime ORM metadata for Site.
var SiteMeta = newSiteMeta()

func newSiteMeta() *ModelMeta {
	meta := &ModelMeta{
		AppLabel:   "sites",
		ModelName:  "site",
		ObjectName: "Site",
		DBTable:    "django_site",
		Managed:    true,
		ManagedSet: true,
		Ordering:   []string{"domain"},
		LocalFields: []Field{
			NewAutoField("id", WithPrimaryKey(), WithAutoCreated(), WithBlank(), WithUnique()),
			NewCharField("domain", WithMaxLength(100), WithUnique()),
			NewCharField("name", WithMaxLength(50)),
		},
		New: func() Model {
			m := &Site{}
			m.State().Adding = true
			return m
		},
	}
	meta.Normalize()
	return meta
}

// RegisterSite registers SiteMeta into reg (or DefaultRegistry if nil).
func RegisterSite(reg *Registry) error {
	if reg == nil {
		reg = DefaultRegistry
	}
	if _, ok := reg.GetModel("sites", "site"); ok {
		return nil
	}
	if reg == DefaultRegistry {
		return reg.Register(SiteMeta)
	}
	return reg.Register(newSiteMeta())
}

// SiteObjects returns a Manager for Site bound to db.
func SiteObjects(db *conn.DB) *Manager[*Site] {
	return NewManager[*Site](db, SiteMeta)
}

func (m *Site) ModelMeta() *ModelMeta { return SiteMeta }
func (m *Site) PK() any               { return m.ID }
func (m *Site) SetPK(val any) error   { return m.SetFieldValue("id", val) }

func (m *Site) GetFieldValue(attname string) (any, error) {
	switch attname {
	case "id":
		return m.ID, nil
	case "domain":
		return m.Domain, nil
	case "name":
		return m.Name, nil
	default:
		return nil, dberr.NewFieldDoesNotExistError("Site", attname, "", nil)
	}
}

func (m *Site) SetFieldValue(attname string, val any) error {
	switch attname {
	case "id":
		if val == nil {
			m.ID = 0
			return nil
		}
		v, err := toInt64Value(val)
		if err != nil {
			return err
		}
		m.ID = v
		return nil
	case "domain":
		if val == nil {
			m.Domain = ""
			return nil
		}
		m.Domain = fmt.Sprint(val)
		return nil
	case "name":
		if val == nil {
			m.Name = ""
			return nil
		}
		m.Name = fmt.Sprint(val)
		return nil
	default:
		return dberr.NewFieldDoesNotExistError("Site", attname, "", nil)
	}
}

// CheckMessage represents a Django system check Error/Warning (django.core.checks.CheckMessage).
type CheckMessage struct {
	ID      string
	Message string
	Hint    string
	Obj     any
}

// CurrentSiteManager mirrors django.contrib.sites.managers.CurrentSiteManager.
type CurrentSiteManager[T Model] struct {
	db        *conn.DB
	meta      *ModelMeta
	siteID    int64
	fieldName string
}

// NewCurrentSiteManager constructs a CurrentSiteManager filtering by siteID.
func NewCurrentSiteManager[T Model](db *conn.DB, meta *ModelMeta, siteID int64, fieldName ...string) *CurrentSiteManager[T] {
	var fn string
	if len(fieldName) > 0 {
		fn = fieldName[0]
	}
	return &CurrentSiteManager[T]{
		db:        db,
		meta:      meta,
		siteID:    siteID,
		fieldName: fn,
	}
}

func (m *CurrentSiteManager[T]) getFieldName() string {
	if m.fieldName != "" {
		return m.fieldName
	}
	if m.meta != nil {
		if _, err := m.meta.GetField("site"); err == nil {
			return "site"
		}
	}
	return "sites"
}

// Check validates that the target field exists and is a ForeignKey or ManyToManyField,
// returning sites.E001 or sites.E002 CheckMessages on mismatch.
func (m *CurrentSiteManager[T]) Check() []CheckMessage {
	if m.meta == nil {
		return nil
	}
	fieldName := m.getFieldName()
	f, err := m.meta.GetField(fieldName)
	if err != nil {
		return []CheckMessage{{
			ID:      "sites.E001",
			Message: fmt.Sprintf("CurrentSiteManager could not find a field named '%s'.", fieldName),
			Obj:     m,
		}}
	}
	if !f.IsManyToMany() {
		if _, isFK := asFK(f); !isFK {
			return []CheckMessage{{
				ID: "sites.E002",
				Message: fmt.Sprintf(
					"CurrentSiteManager cannot use '%s.%s' as it is not a foreign key or a many-to-many field.",
					m.meta.ObjectName, fieldName,
				),
				Obj: m,
			}}
		}
	}
	return nil
}

// GetQuerySet returns a QuerySet filtered to objects associated with m.siteID.
func (m *CurrentSiteManager[T]) GetQuerySet() *QuerySet[T] {
	qs := NewQuerySet[T](m.db, m.meta)
	fn := m.getFieldName()
	return qs.Filter(KV{fn + "__id": m.siteID})
}
