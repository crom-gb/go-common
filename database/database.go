package database

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ── Sentinel errors ───────────────────────────────────────────────────────────

// ErrNotFound is returned by FindOne and FindOneAndUpdate when no document
// matches the given filter. Compare with errors.Is(err, ErrNotFound).
var ErrNotFound = errors.New("database: document not found")

// ErrDuplicateKey is returned when an insert or update violates a unique index.
var ErrDuplicateKey = errors.New("database: duplicate key")

// ── Primary interfaces ────────────────────────────────────────────────────────

// NoSQLDatabase represents a connection to a document-oriented database.
// Implementations are expected to be safe for concurrent use.
//
// Typical usage:
//
//	db, err := database.NewMongoDatabase(
//	    database.WithURI("mongodb://localhost:27017"),
//	    database.WithDatabaseName("myapp"),
//	)
//	if err != nil { ... }
//	if err := db.Open(ctx); err != nil { ... }
//	defer db.Disconnect(ctx)
//
//	users := db.Collection("users")
//	id, err := users.InsertOne(ctx, bson.D{{Key: "name", Value: "alice"}})
type NoSQLDatabase interface {
	// Open establishes the connection to the database server and verifies it
	// with a ping. Must be called before any Collection operations.
	Open(ctx context.Context) error

	// Collection returns a handle for the named collection.
	Collection(name string) Collection

	// Ping verifies the connection to the database is alive.
	Ping(ctx context.Context) error

	// Disconnect closes all connections and releases resources.
	// It should be called once on application exit (typically via defer in main).
	Disconnect(ctx context.Context) error
}

// Collection represents a named collection of documents within a database.
// All operations are context-aware and safe for concurrent use.
type Collection interface {
	// InsertOne inserts a single document and returns its inserted ID.
	InsertOne(ctx context.Context, document any) (any, error)

	// InsertMany inserts multiple documents and returns their inserted IDs.
	InsertMany(ctx context.Context, documents []any) ([]any, error)

	// FindOne returns the first document matching filter decoded into result.
	// Returns ErrNotFound if no document matches.
	FindOne(ctx context.Context, filter any, result any) error

	// Find returns a Cursor over all documents matching filter.
	// The caller must always call Cursor.Close when done.
	Find(ctx context.Context, filter any) (Cursor, error)

	// UpdateOne updates the first document matching filter and returns the result.
	UpdateOne(ctx context.Context, filter any, update any) (UpdateResult, error)

	// UpdateMany updates all documents matching filter and returns the result.
	UpdateMany(ctx context.Context, filter any, update any) (UpdateResult, error)

	// DeleteOne deletes the first document matching filter.
	// Returns the number of documents deleted (0 or 1).
	DeleteOne(ctx context.Context, filter any) (int64, error)

	// DeleteMany deletes all documents matching filter.
	// Returns the number of documents deleted.
	DeleteMany(ctx context.Context, filter any) (int64, error)

	// CountDocuments returns the number of documents matching filter.
	CountDocuments(ctx context.Context, filter any) (int64, error)

	// FindOneAndUpdate atomically finds the first document matching filter,
	// applies update, and decodes the updated document into result.
	// Returns ErrNotFound if no document matches.
	FindOneAndUpdate(ctx context.Context, filter any, update any, result any) error

	// Aggregate executes an aggregation pipeline and returns a Cursor over
	// the results. The caller must always call Cursor.Close when done.
	Aggregate(ctx context.Context, pipeline any) (Cursor, error)

	// CreateIndex creates an index described by keys and returns its name.
	// Use WithUniqueIndex or WithTTLIndex to tune the index further.
	CreateIndex(ctx context.Context, keys any, opts ...IndexOption) (string, error)
}

// Cursor is an iterator over a result set returned by Find or Aggregate.
// Always call Close to release server-side resources, even on error.
type Cursor interface {
	// Next advances the cursor to the next document.
	// Returns false when the result set is exhausted or an error occurs.
	Next(ctx context.Context) bool

	// Decode decodes the current document into result.
	// Must only be called after a successful Next.
	Decode(result any) error

	// All decodes all remaining documents into result.
	// result must be a pointer to a slice (e.g. *[]MyStruct).
	All(ctx context.Context, result any) error

	// Close closes the cursor and releases server-side resources.
	// It is safe to call multiple times.
	Close(ctx context.Context) error

	// Err returns the first error encountered during iteration, if any.
	Err() error
}

// UpdateResult holds the counts returned by an update operation.
type UpdateResult struct {
	// MatchedCount is the number of documents that matched the filter.
	MatchedCount int64
	// ModifiedCount is the number of documents actually modified.
	ModifiedCount int64
	// UpsertedCount is 1 if an upsert was performed, otherwise 0.
	UpsertedCount int64
	// UpsertedID is the _id of the upserted document, or nil if no upsert occurred.
	UpsertedID any
}

// ── Index options ─────────────────────────────────────────────────────────────

type indexConfig struct {
	Unique bool
	TTL    time.Duration
}

// IndexOption configures an index during creation.
type IndexOption func(*indexConfig)

// WithUniqueIndex enforces a uniqueness constraint on the indexed field(s).
func WithUniqueIndex(unique bool) IndexOption {
	return func(c *indexConfig) { c.Unique = unique }
}

// WithTTLIndex instructs MongoDB to automatically remove documents after the
// specified duration. Only valid for single-field date indexes. A TTL of 0 is ignored.
func WithTTLIndex(ttl time.Duration) IndexOption {
	return func(c *indexConfig) { c.TTL = ttl }
}

// ── Global instance ───────────────────────────────────────────────────────────

var (
	globalMu sync.RWMutex
	globalDB NoSQLDatabase = noopDatabase{}
)

// SetDefault registers db as the process-wide default NoSQLDatabase.
// Intended to be called once during application startup after Open succeeds.
// Library code can then call Default() without a direct dependency on the
// database instance.
func SetDefault(db NoSQLDatabase) {
	globalMu.Lock()
	defer globalMu.Unlock()
	globalDB = db
}

// Default returns the process-wide NoSQLDatabase set by SetDefault.
// Returns a no-op NoSQLDatabase if SetDefault has not been called.
func Default() NoSQLDatabase {
	globalMu.RLock()
	defer globalMu.RUnlock()
	return globalDB
}

// ── Noop implementation ───────────────────────────────────────────────────────

// noopDatabase is a NoSQLDatabase that discards every operation. It is the
// default global database before SetDefault is called, so library code never panics.
type noopDatabase struct{}

func (noopDatabase) Open(_ context.Context) error       { return nil }
func (noopDatabase) Collection(_ string) Collection     { return noopCollection{} }
func (noopDatabase) Ping(_ context.Context) error       { return nil }
func (noopDatabase) Disconnect(_ context.Context) error { return nil }

type noopCollection struct{}

func (noopCollection) InsertOne(_ context.Context, _ any) (any, error)      { return nil, nil }
func (noopCollection) InsertMany(_ context.Context, _ []any) ([]any, error) { return nil, nil }
func (noopCollection) FindOne(_ context.Context, _ any, _ any) error        { return ErrNotFound }
func (noopCollection) Find(_ context.Context, _ any) (Cursor, error)        { return noopCursor{}, nil }
func (noopCollection) UpdateOne(_ context.Context, _ any, _ any) (UpdateResult, error) {
	return UpdateResult{}, nil
}
func (noopCollection) UpdateMany(_ context.Context, _ any, _ any) (UpdateResult, error) {
	return UpdateResult{}, nil
}
func (noopCollection) DeleteOne(_ context.Context, _ any) (int64, error)      { return 0, nil }
func (noopCollection) DeleteMany(_ context.Context, _ any) (int64, error)     { return 0, nil }
func (noopCollection) CountDocuments(_ context.Context, _ any) (int64, error) { return 0, nil }
func (noopCollection) FindOneAndUpdate(_ context.Context, _ any, _ any, _ any) error {
	return ErrNotFound
}
func (noopCollection) Aggregate(_ context.Context, _ any) (Cursor, error) { return noopCursor{}, nil }
func (noopCollection) CreateIndex(_ context.Context, _ any, _ ...IndexOption) (string, error) {
	return "", nil
}

type noopCursor struct{}

func (noopCursor) Next(_ context.Context) bool        { return false }
func (noopCursor) Decode(_ any) error                 { return ErrNotFound }
func (noopCursor) All(_ context.Context, _ any) error { return nil }
func (noopCursor) Close(_ context.Context) error      { return nil }
func (noopCursor) Err() error                         { return nil }
