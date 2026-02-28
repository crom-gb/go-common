package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// ── Config ────────────────────────────────────────────────────────────────────

// Config holds all configuration for the MongoDB client.
type Config struct {
	// URI is the MongoDB connection string. Defaults to "mongodb://localhost:27017".
	URI string
	// DatabaseName is the name of the database. Defaults to "default".
	DatabaseName string
	// ConnectTimeout is the timeout for the initial connection and ping. Defaults to 10s.
	ConnectTimeout time.Duration
	// MaxPoolSize is the maximum number of connections in the pool. Defaults to 100.
	MaxPoolSize uint64
	// MinPoolSize is the minimum number of connections the driver maintains. Defaults to 5.
	MinPoolSize uint64
}

func defaultConfig() Config {
	return Config{
		URI:            "mongodb://localhost:27017",
		DatabaseName:   "default",
		ConnectTimeout: 10 * time.Second,
		MaxPoolSize:    100,
		MinPoolSize:    5,
	}
}

// Option is a functional option for configuring a MongoDB connection.
type Option func(*Config)

// WithURI sets the MongoDB connection URI.
func WithURI(uri string) Option { return func(c *Config) { c.URI = uri } }

// WithDatabaseName sets the name of the database to connect to.
func WithDatabaseName(name string) Option { return func(c *Config) { c.DatabaseName = name } }

// WithConnectTimeout sets the timeout for the initial connection and ping.
func WithConnectTimeout(d time.Duration) Option { return func(c *Config) { c.ConnectTimeout = d } }

// WithMaxPoolSize sets the maximum number of connections in the pool.
func WithMaxPoolSize(size uint64) Option { return func(c *Config) { c.MaxPoolSize = size } }

// WithMinPoolSize sets the minimum number of connections the driver maintains.
func WithMinPoolSize(size uint64) Option { return func(c *Config) { c.MinPoolSize = size } }

// ── Constructor ───────────────────────────────────────────────────────────────

type mongoDatabase struct {
	cfg    Config
	client *mongo.Client
	db     *mongo.Database
}

// NewMongoDatabase creates a new MongoDB-backed NoSQLDatabase with the given
// options but does NOT establish a connection. Call Open(ctx) to connect.
//
// Typical usage:
//
//	db, err := database.NewMongoDatabase(
//	    database.WithURI("mongodb://localhost:27017"),
//	    database.WithDatabaseName("myapp"),
//	)
//	if err != nil { log.Fatal(err) }
//	if err := db.Open(ctx); err != nil { log.Fatal(err) }
//	defer db.Disconnect(ctx)
//	database.SetDefault(db)
func NewMongoDatabase(opts ...Option) (NoSQLDatabase, error) {
	cfg := defaultConfig()
	for _, o := range opts {
		o(&cfg)
	}
	return &mongoDatabase{cfg: cfg}, nil
}

// Open establishes the connection to MongoDB and verifies it with a ping.
// It must be called before any Collection operations.
func (d *mongoDatabase) Open(ctx context.Context) error {
	clientOpts := options.Client().
		ApplyURI(d.cfg.URI).
		SetMaxPoolSize(d.cfg.MaxPoolSize).
		SetMinPoolSize(d.cfg.MinPoolSize)

	client, err := mongo.Connect(clientOpts)
	if err != nil {
		return fmt.Errorf("database: connect: %w", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		return fmt.Errorf("database: ping: %w", err)
	}
	d.client = client
	d.db = client.Database(d.cfg.DatabaseName)
	return nil
}

func (d *mongoDatabase) Collection(name string) Collection {
	return &mongoCollection{coll: d.db.Collection(name)}
}

func (d *mongoDatabase) Ping(ctx context.Context) error {
	if err := d.client.Ping(ctx, nil); err != nil {
		return fmt.Errorf("database: ping: %w", err)
	}
	return nil
}

func (d *mongoDatabase) Disconnect(ctx context.Context) error {
	if err := d.client.Disconnect(ctx); err != nil {
		return fmt.Errorf("database: disconnect: %w", err)
	}
	return nil
}

// ── mongoCollection ───────────────────────────────────────────────────────────

type mongoCollection struct {
	coll *mongo.Collection
}

func (c *mongoCollection) InsertOne(ctx context.Context, document any) (any, error) {
	res, err := c.coll.InsertOne(ctx, document)
	if err != nil {
		return nil, wrapMongoError("insert_one", err)
	}
	return res.InsertedID, nil
}

func (c *mongoCollection) InsertMany(ctx context.Context, documents []any) ([]any, error) {
	res, err := c.coll.InsertMany(ctx, documents)
	if err != nil {
		return nil, wrapMongoError("insert_many", err)
	}
	return res.InsertedIDs, nil
}

func (c *mongoCollection) FindOne(ctx context.Context, filter any, result any) error {
	sr := c.coll.FindOne(ctx, filter)
	if err := sr.Err(); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return ErrNotFound
		}
		return fmt.Errorf("database: find_one: %w", err)
	}
	if err := sr.Decode(result); err != nil {
		return fmt.Errorf("database: find_one decode: %w", err)
	}
	return nil
}

func (c *mongoCollection) Find(ctx context.Context, filter any) (Cursor, error) {
	cur, err := c.coll.Find(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("database: find: %w", err)
	}
	return &mongoCursor{inner: cur}, nil
}

func (c *mongoCollection) UpdateOne(ctx context.Context, filter any, update any) (UpdateResult, error) {
	res, err := c.coll.UpdateOne(ctx, filter, update)
	if err != nil {
		return UpdateResult{}, wrapMongoError("update_one", err)
	}
	return fromMongoUpdateResult(res), nil
}

func (c *mongoCollection) UpdateMany(ctx context.Context, filter any, update any) (UpdateResult, error) {
	res, err := c.coll.UpdateMany(ctx, filter, update)
	if err != nil {
		return UpdateResult{}, wrapMongoError("update_many", err)
	}
	return fromMongoUpdateResult(res), nil
}

func (c *mongoCollection) DeleteOne(ctx context.Context, filter any) (int64, error) {
	res, err := c.coll.DeleteOne(ctx, filter)
	if err != nil {
		return 0, fmt.Errorf("database: delete_one: %w", err)
	}
	return res.DeletedCount, nil
}

func (c *mongoCollection) DeleteMany(ctx context.Context, filter any) (int64, error) {
	res, err := c.coll.DeleteMany(ctx, filter)
	if err != nil {
		return 0, fmt.Errorf("database: delete_many: %w", err)
	}
	return res.DeletedCount, nil
}

func (c *mongoCollection) CountDocuments(ctx context.Context, filter any) (int64, error) {
	n, err := c.coll.CountDocuments(ctx, filter)
	if err != nil {
		return 0, fmt.Errorf("database: count_documents: %w", err)
	}
	return n, nil
}

func (c *mongoCollection) FindOneAndUpdate(ctx context.Context, filter any, update any, result any) error {
	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	sr := c.coll.FindOneAndUpdate(ctx, filter, update, opts)
	if err := sr.Err(); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return ErrNotFound
		}
		return fmt.Errorf("database: find_one_and_update: %w", err)
	}
	if err := sr.Decode(result); err != nil {
		return fmt.Errorf("database: find_one_and_update decode: %w", err)
	}
	return nil
}

func (c *mongoCollection) Aggregate(ctx context.Context, pipeline any) (Cursor, error) {
	cur, err := c.coll.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, fmt.Errorf("database: aggregate: %w", err)
	}
	return &mongoCursor{inner: cur}, nil
}

func (c *mongoCollection) CreateIndex(ctx context.Context, keys any, opts ...IndexOption) (string, error) {
	cfg := &indexConfig{}
	for _, o := range opts {
		o(cfg)
	}

	idxOpts := options.Index()
	if cfg.Unique {
		idxOpts.SetUnique(true)
	}
	if cfg.TTL > 0 {
		idxOpts.SetExpireAfterSeconds(int32(cfg.TTL.Seconds()))
	}

	name, err := c.coll.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    keys,
		Options: idxOpts,
	})
	if err != nil {
		return "", fmt.Errorf("database: create_index: %w", err)
	}
	return name, nil
}

// ── mongoCursor ───────────────────────────────────────────────────────────────

type mongoCursor struct {
	inner *mongo.Cursor
}

func (c *mongoCursor) Next(ctx context.Context) bool             { return c.inner.Next(ctx) }
func (c *mongoCursor) Decode(result any) error                   { return c.inner.Decode(result) }
func (c *mongoCursor) All(ctx context.Context, result any) error { return c.inner.All(ctx, result) }
func (c *mongoCursor) Close(ctx context.Context) error           { return c.inner.Close(ctx) }
func (c *mongoCursor) Err() error                                { return c.inner.Err() }

// ── helpers ───────────────────────────────────────────────────────────────────

func fromMongoUpdateResult(r *mongo.UpdateResult) UpdateResult {
	return UpdateResult{
		MatchedCount:  r.MatchedCount,
		ModifiedCount: r.ModifiedCount,
		UpsertedCount: r.UpsertedCount,
		UpsertedID:    r.UpsertedID,
	}
}

// wrapMongoError maps well-known MongoDB errors to package-level sentinels.
func wrapMongoError(op string, err error) error {
	if mongo.IsDuplicateKeyError(err) {
		return ErrDuplicateKey
	}
	return fmt.Errorf("database: %s: %w", op, err)
}
