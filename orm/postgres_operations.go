package orm

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
)

// ConnectionCreatedEvent carries the connection info for ConnectionCreated signal listeners.
type ConnectionCreatedEvent struct {
	Ctx context.Context
	DB  *conn.DB
}

// ConnectionCreated is fired when a database connection is initialized.
var ConnectionCreated = &Signal[ConnectionCreatedEvent]{}

type oidCacheEntry struct {
	oids      []int64
	arrayOIDs []int64
}

var (
	oidCacheMu     sync.RWMutex
	hstoreOIDCache = make(map[string]oidCacheEntry)
	citextOIDCache = make(map[string]oidCacheEntry)
)

// ClearHStoreOIDCache clears the cached hstore OIDs.
func ClearHStoreOIDCache() {
	oidCacheMu.Lock()
	clear(hstoreOIDCache)
	oidCacheMu.Unlock()
}

// ClearCITextOIDCache clears the cached citext OIDs.
func ClearCITextOIDCache() {
	oidCacheMu.Lock()
	clear(citextOIDCache)
	oidCacheMu.Unlock()
}

// ClearOIDCache clears both hstore and citext OID caches.
func ClearOIDCache() {
	oidCacheMu.Lock()
	clear(hstoreOIDCache)
	clear(citextOIDCache)
	oidCacheMu.Unlock()
}

// GetTypeOIDs queries pg_type for oid and typarray matching typeName.
func GetTypeOIDs(ctx context.Context, db *conn.DB, typeName string) ([]int64, []int64, error) {
	if db == nil {
		return nil, nil, nil
	}
	rows, err := db.QueryContext(ctx, "SELECT oid, typarray FROM pg_type WHERE typname = $1", typeName)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var oids []int64
	var arrayOIDs []int64
	for rows.Next() {
		var oid, arrayOID int64
		if err := rows.Scan(&oid, &arrayOID); err != nil {
			return nil, nil, err
		}
		oids = append(oids, oid)
		arrayOIDs = append(arrayOIDs, arrayOID)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return oids, arrayOIDs, nil
}

func getCachedTypeOIDs(ctx context.Context, db *conn.DB, typeName string, cache map[string]oidCacheEntry) ([]int64, []int64, error) {
	if db == nil {
		return nil, nil, nil
	}
	alias := db.Alias()
	if alias == "" {
		alias = conn.DefaultAlias
	}
	oidCacheMu.RLock()
	if entry, ok := cache[alias]; ok {
		oids := append([]int64(nil), entry.oids...)
		arr := append([]int64(nil), entry.arrayOIDs...)
		oidCacheMu.RUnlock()
		return oids, arr, nil
	}
	oidCacheMu.RUnlock()

	oids, arr, err := GetTypeOIDs(ctx, db, typeName)
	if err != nil {
		return nil, nil, err
	}
	oidCacheMu.Lock()
	cache[alias] = oidCacheEntry{
		oids:      append([]int64(nil), oids...),
		arrayOIDs: append([]int64(nil), arr...),
	}
	oidCacheMu.Unlock()
	return oids, arr, nil
}

// GetHStoreOIDs returns cached (hstore OIDs, hstore[] OIDs) for db's alias.
func GetHStoreOIDs(ctx context.Context, db *conn.DB) ([]int64, []int64, error) {
	return getCachedTypeOIDs(ctx, db, "hstore", hstoreOIDCache)
}

// GetCITextOIDs returns cached (citext OIDs, citext[] OIDs) for db's alias.
func GetCITextOIDs(ctx context.Context, db *conn.DB) ([]int64, []int64, error) {
	return getCachedTypeOIDs(ctx, db, "citext", citextOIDCache)
}

// RegisterTypeHandlers ensures hstore and citext OIDs are loaded for PostgreSQL connections.
// Calling this on non-PostgreSQL or "_nodb" connections is a no-op.
func RegisterTypeHandlers(ctx context.Context, db *conn.DB) error {
	if db == nil || db.Backend() == nil || db.Backend().Vendor() != "postgresql" || db.Alias() == "_nodb" {
		return nil
	}
	if _, _, err := GetHStoreOIDs(ctx, db); err != nil {
		return err
	}
	if _, _, err := GetCITextOIDs(ctx, db); err != nil {
		return err
	}
	return nil
}

func postgresConnectionCreatedReceiver(ev ConnectionCreatedEvent) (any, error) {
	return nil, RegisterTypeHandlers(ev.Ctx, ev.DB)
}

const postgresTypeHandlersReceiverKey = "django.contrib.postgres.signals.register_type_handlers"

// ConnectPostgresTypeHandlers connects RegisterTypeHandlers to ConnectionCreated.
func ConnectPostgresTypeHandlers() {
	ConnectionCreated.Connect(postgresTypeHandlersReceiverKey, postgresConnectionCreatedReceiver)
}

// DisconnectPostgresTypeHandlers disconnects RegisterTypeHandlers from ConnectionCreated.
func DisconnectPostgresTypeHandlers() bool {
	return ConnectionCreated.Disconnect(postgresTypeHandlersReceiverKey)
}

// CreateExtensionSQL formats CREATE EXTENSION IF NOT EXISTS <quotedName>.
func CreateExtensionSQL(quoteName func(string) string, name string) string {
	qName := name
	if quoteName != nil {
		qName = quoteName(name)
	}
	return "CREATE EXTENSION IF NOT EXISTS " + qName
}

// DropExtensionSQL formats DROP EXTENSION IF EXISTS <quotedName>.
func DropExtensionSQL(quoteName func(string) string, name string) string {
	qName := name
	if quoteName != nil {
		qName = quoteName(name)
	}
	return "DROP EXTENSION IF EXISTS " + qName
}

// ExtensionExists checks pg_extension for an installed extension named name.
func ExtensionExists(ctx context.Context, db *conn.DB, name string) (bool, error) {
	if db == nil {
		return false, nil
	}
	var one int
	err := db.QueryRowContext(ctx, "SELECT 1 FROM pg_extension WHERE extname = $1", name).Scan(&one)
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			return false, nil
		}
		return false, err
	}
	return one == 1, nil
}

// CreateExtension installs a PostgreSQL extension on db and clears/reloads OID caches.
func CreateExtension(ctx context.Context, db *conn.DB, name string) error {
	if db == nil || db.Backend() == nil || db.Backend().Vendor() != "postgresql" {
		return nil
	}
	exists, err := ExtensionExists(ctx, db, name)
	if err != nil {
		return err
	}
	if !exists {
		qName := db.Backend().Operations().QuoteName(name)
		if _, err := db.ExecContext(ctx, "CREATE EXTENSION IF NOT EXISTS "+qName); err != nil {
			return err
		}
	}
	ClearOIDCache()
	return RegisterTypeHandlers(ctx, db)
}

// DropExtension removes a PostgreSQL extension from db and clears OID caches.
func DropExtension(ctx context.Context, db *conn.DB, name string) error {
	if db == nil || db.Backend() == nil || db.Backend().Vendor() != "postgresql" {
		return nil
	}
	exists, err := ExtensionExists(ctx, db, name)
	if err != nil {
		return err
	}
	if exists {
		qName := db.Backend().Operations().QuoteName(name)
		if _, err := db.ExecContext(ctx, "DROP EXTENSION IF EXISTS "+qName); err != nil {
			return err
		}
	}
	ClearOIDCache()
	return nil
}

// CreateCollationSQL builds CREATE COLLATION SQL matching Django's CollationOperation.create_collation.
func CreateCollationSQL(quoteName func(string) string, name, locale, provider string, deterministic *bool) string {
	qn := func(s string) string {
		if quoteName != nil {
			return quoteName(s)
		}
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	args := []string{"locale=" + qn(locale)}
	if provider != "" && provider != "libc" {
		args = append(args, "provider="+qn(provider))
	}
	if deterministic != nil && !*deterministic {
		args = append(args, "deterministic=false")
	}
	return fmt.Sprintf("CREATE COLLATION %s (%s)", qn(name), strings.Join(args, ", "))
}

// DropCollationSQL builds DROP COLLATION SQL matching Django's CollationOperation.remove_collation.
func DropCollationSQL(quoteName func(string) string, name string) string {
	qn := name
	if quoteName != nil {
		qn = quoteName(name)
	}
	return "DROP COLLATION " + qn
}

// CollationExists checks pg_collation for a collation named name.
func CollationExists(ctx context.Context, db *conn.DB, name string) (bool, error) {
	if db == nil {
		return false, nil
	}
	var one int
	err := db.QueryRowContext(ctx, "SELECT 1 FROM pg_collation WHERE collname = $1", name).Scan(&one)
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			return false, nil
		}
		return false, err
	}
	return one == 1, nil
}

// ValidateConstraintSQL formats ALTER TABLE <table> VALIDATE CONSTRAINT <constraint>.
func ValidateConstraintSQL(quoteName func(string) string, tableName, constraintName string) string {
	qn := func(s string) string {
		if quoteName != nil {
			return quoteName(s)
		}
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return fmt.Sprintf("ALTER TABLE %s VALIDATE CONSTRAINT %s", qn(tableName), qn(constraintName))
}

// EnsurePostgresIndexWithConcurrently sets idx.Concurrently = true cleanly for SchemaEditor callers.
func EnsurePostgresIndexConcurrently(spec backend.IndexSpec) backend.IndexSpec {
	spec.Concurrently = true
	return spec
}
