package conn

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/jlmorton/gjango/db/dberr"
)

var builtinBackendNames = []string{
	"mysql",
	"oracle",
	"postgresql",
	"sqlite3",
}

var (
	backendRegistryMu sync.RWMutex
	registeredEngines = map[string]func(settings map[string]any) error{
		"django.db.backends.dummy": func(map[string]any) error {
			return dberr.NewImproperlyConfiguredError(
				"settings.DATABASES is improperly configured. Please supply the ENGINE value. Check settings documentation for more details.",
				nil,
			)
		},
	}
)

// RegisterEngine registers an engine loader for ConnectionHandler/LoadBackend.
func RegisterEngine(name string, loader func(settings map[string]any) error) {
	if name == "" || loader == nil {
		return
	}
	backendRegistryMu.Lock()
	registeredEngines[name] = loader
	backendRegistryMu.Unlock()
}

// LoadBackend resolves a Django-style backend module path (e.g., "django.db.backends.sqlite3"),
// returning *dberr.ImproperlyConfiguredError for unknown backends.
func LoadBackend(backendName string) (string, error) {
	if backendName == "django.db.backends.postgresql_psycopg2" {
		backendName = "django.db.backends.postgresql"
	}
	backendRegistryMu.RLock()
	_, ok := registeredEngines[backendName]
	backendRegistryMu.RUnlock()
	if ok {
		return backendName, nil
	}
	for _, b := range builtinBackendNames {
		if backendName == "django.db.backends."+b {
			return backendName, nil
		}
	}
	quoted := make([]string, len(builtinBackendNames))
	sortedNames := append([]string(nil), builtinBackendNames...)
	sort.Strings(sortedNames)
	for i, name := range sortedNames {
		quoted[i] = "'" + name + "'"
	}
	cause := fmt.Errorf("No module named '%s'", backendName)
	msg := fmt.Sprintf(
		"'%s' isn't an available database backend or couldn't be imported. Check the above exception. To use one of the built-in backends, use 'django.db.backends.XXX', where XXX is one of:\n    %s",
		backendName,
		strings.Join(quoted, ", "),
	)
	return "", dberr.NewImproperlyConfiguredError(msg, cause)
}

// DatabaseConfigEntry represents a normalized database entry in ConnectionHandler.
type DatabaseConfigEntry struct {
	Alias        string
	SettingsDict map[string]any
}

// EnsureConnection verifies the configured engine can connect, matching Django's
// dummy backend behavior when ENGINE is missing or dummy.
func (e *DatabaseConfigEntry) EnsureConnection() error {
	if e == nil {
		return dberr.NewImproperlyConfiguredError("settings.DATABASES is improperly configured.", nil)
	}
	engine, _ := e.SettingsDict["ENGINE"].(string)
	if engine == "" || engine == "django.db.backends.dummy" {
		return dberr.NewImproperlyConfiguredError(
			"settings.DATABASES is improperly configured. Please supply the ENGINE value. Check settings documentation for more details.",
			nil,
		)
	}
	if _, err := LoadBackend(engine); err != nil {
		return err
	}
	backendRegistryMu.RLock()
	loader := registeredEngines[engine]
	backendRegistryMu.RUnlock()
	if loader != nil {
		return loader(e.SettingsDict)
	}
	return nil
}

// ConnectionHandler mirrors django.db.utils.ConnectionHandler for configuring
// and validating named database settings dictionaries.
type ConnectionHandler struct {
	mu         sync.Mutex
	raw        map[string]map[string]any
	configured bool
	settings   map[string]map[string]any
	configErr  error
	wrappers   map[string]*DatabaseConfigEntry
}

// NewConnectionHandler constructs a ConnectionHandler from raw DATABASES settings.
func NewConnectionHandler(databases map[string]map[string]any) *ConnectionHandler {
	copied := make(map[string]map[string]any, len(databases))
	for k, v := range databases {
		entry := make(map[string]any, len(v))
		for ek, ev := range v {
			entry[ek] = ev
		}
		copied[k] = entry
	}
	return &ConnectionHandler{
		raw:      copied,
		wrappers: make(map[string]*DatabaseConfigEntry),
	}
}

func (h *ConnectionHandler) configureSettingsLocked() error {
	if h.configured {
		return h.configErr
	}
	h.configured = true

	dbs := make(map[string]map[string]any, len(h.raw))
	for k, v := range h.raw {
		entry := make(map[string]any, len(v))
		for ek, ev := range v {
			entry[ek] = ev
		}
		dbs[k] = entry
	}
	if len(dbs) == 0 {
		dbs[DefaultAlias] = map[string]any{"ENGINE": "django.db.backends.dummy"}
	} else if _, hasDefault := dbs[DefaultAlias]; !hasDefault {
		h.configErr = dberr.NewImproperlyConfiguredError(
			fmt.Sprintf("You must define a '%s' database.", DefaultAlias),
			nil,
		)
		return h.configErr
	} else if len(dbs[DefaultAlias]) == 0 {
		dbs[DefaultAlias]["ENGINE"] = "django.db.backends.dummy"
	}

	for _, c := range dbs {
		if _, ok := c["ATOMIC_REQUESTS"]; !ok {
			c["ATOMIC_REQUESTS"] = false
		}
		if _, ok := c["AUTOCOMMIT"]; !ok {
			c["AUTOCOMMIT"] = true
		}
		eng, _ := c["ENGINE"].(string)
		if eng == "" || eng == "django.db.backends." {
			c["ENGINE"] = "django.db.backends.dummy"
		}
		if _, ok := c["CONN_MAX_AGE"]; !ok {
			c["CONN_MAX_AGE"] = 0
		}
		if _, ok := c["CONN_HEALTH_CHECKS"]; !ok {
			c["CONN_HEALTH_CHECKS"] = false
		}
		if _, ok := c["OPTIONS"]; !ok {
			c["OPTIONS"] = map[string]any{}
		}
		if _, ok := c["TIME_ZONE"]; !ok {
			c["TIME_ZONE"] = nil
		}
		for _, k := range []string{"NAME", "USER", "PASSWORD", "HOST", "PORT"} {
			if _, ok := c[k]; !ok {
				c[k] = ""
			}
		}
		if _, ok := c["TEST"]; !ok {
			c["TEST"] = map[string]any{
				"CHARSET":   nil,
				"COLLATION": nil,
				"MIGRATE":   true,
				"MIRROR":    nil,
				"NAME":      nil,
			}
		}
	}
	h.settings = dbs
	return nil
}

// Settings returns the configured DATABASES map.
func (h *ConnectionHandler) Settings() (map[string]map[string]any, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.configureSettingsLocked(); err != nil {
		return nil, err
	}
	return h.settings, nil
}

// Databases is a backwards-compatibility alias for Settings, matching Django's ConnectionHandler.databases.
func (h *ConnectionHandler) Databases() (map[string]map[string]any, error) {
	return h.Settings()
}

// Get retrieves the DatabaseConfigEntry for alias, returning ConnectionDoesNotExistError if missing.
func (h *ConnectionHandler) Get(alias string) (*DatabaseConfigEntry, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.configureSettingsLocked(); err != nil {
		return nil, err
	}
	if w, ok := h.wrappers[alias]; ok {
		return w, nil
	}
	cfg, ok := h.settings[alias]
	if !ok {
		return nil, dberr.NewConnectionDoesNotExistError(
			fmt.Sprintf("The connection '%s' doesn't exist.", alias),
			errors.New(alias),
		)
	}
	w := &DatabaseConfigEntry{
		Alias:        alias,
		SettingsDict: cfg,
	}
	h.wrappers[alias] = w
	return w, nil
}
