package mongodb

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"github.com/rs/zerolog/log"
)

type MongoDBSource struct {
	client    *mongo.Client
	database  string
	batchPool *types.BatchPool
}

// Ensure compliance
var _ adapter.SourceAdapter = (*MongoDBSource)(nil)

func NewMongoDBSourceFactory(cfg adapter.AdapterConfig) (adapter.SourceAdapter, error) {
	src := &MongoDBSource{
		batchPool: types.NewBatchPool(),
	}
	if err := src.Connect(context.Background(), cfg); err != nil {
		return nil, err
	}
	return src, nil
}

func (m *MongoDBSource) Connect(ctx context.Context, cfg adapter.AdapterConfig) error {
	// Parse DSN: mongodb://user:pass@host:port/database
	clientOpts := options.Client().ApplyURI(cfg.DSN)
	
	// Manual extraction for MVP robustness
	// Remove scheme
	trimmed := strings.TrimPrefix(cfg.DSN, "mongodb://")
	// Find database part
	slashIdx := strings.LastIndex(trimmed, "/")
	if slashIdx == -1 {
		return fmt.Errorf("database name missing in DSN (mongodb://host/dbname)")
	}
	dbPart := trimmed[slashIdx+1:]
	// Strip query params
	if qIdx := strings.Index(dbPart, "?"); qIdx != -1 {
		dbPart = dbPart[:qIdx]
	}
	m.database = dbPart

	client, err := mongo.Connect(ctx, clientOpts)
	if err != nil {
		return fmt.Errorf("mongo connect failed: %w", err)
	}

	if err := client.Ping(ctx, nil); err != nil {
		return fmt.Errorf("mongo ping failed: %w", err)
	}

	m.client = client
	return nil
}

func (m *MongoDBSource) Close() error {
	if m.client != nil {
		return m.client.Disconnect(context.Background())
	}
	return nil
}

func (m *MongoDBSource) DiscoverResources(ctx context.Context) ([]types.Resource, error) {
	db := m.client.Database(m.database)
	cols, err := db.ListCollectionNames(ctx, bson.D{})
	if err != nil {
		return nil, err
	}

	var resources []types.Resource
	for _, name := range cols {
		// Filter system collections
		if strings.HasPrefix(name, "system.") {
			continue
		}
		resources = append(resources, types.Resource{
			Name: name,
			Type: "collection",
		})
	}
	return resources, nil
}

func (m *MongoDBSource) GetResourceSchema(ctx context.Context, resource string) (*types.Schema, error) {
	// MongoDB is schema-less. Return nil or a dummy schema.
	// Returning nil tells the pipeline there is no strict schema to validate against.
	return nil, nil
}

func (m *MongoDBSource) GetDependencies(ctx context.Context) ([]types.Dependency, error) {
	// MongoDB has no Foreign Keys. Return empty.
	return []types.Dependency{}, nil
}

func (m *MongoDBSource) StreamBatches(ctx context.Context, resource string, batchSize int) (<-chan types.GenericBatch, error) {
	out := make(chan types.GenericBatch, 1)

	go func() {
		defer close(out)

		collection := m.db.Collection(resource)
		// Find all documents
		cursor, err := collection.Find(ctx, bson.D{})
		if err != nil {
			log.Error().Err(err).Msgf("failed to query collection %s", resource)
			return
		}
		defer cursor.Close(ctx)

		batch := m.batchPool.Get()
		batch.Resource = resource
		batch.BatchID = fmt.Sprintf("%d", time.Now().UnixNano())

		for cursor.Next(ctx) {
			// OPTIMIZATION: Get map from pool
			// Note: We scan into a temporary bson.M or map first, 
			// or directly into the pooled map if the driver supports it.
			// The official mongo driver can decode into map[string]interface{}.
			
			data := types.GetMap()
			
			if err := cursor.Decode(&data); err != nil {
				log.Error().Err(err).Msg("failed to decode document")
				// Return map to pool on failure to avoid leak
				types.PutMap(data) 
				continue
			}

			// Handle ObjectId conversion if necessary (e.g., _id to string)
			if oid, ok := data["_id"].(interface{ Hex() string }); ok {
				data["_id"] = oid.Hex()
			}

			batch.Records = append(batch.Records, types.GenericRecord{
				Resource: resource,
				Data:     data,
				Metadata: types.RecordMeta{
					SourceTimestamp: time.Now(),
				},
			})

			if len(batch.Records) >= batchSize {
				select {
				case out <- *batch:
				case <-ctx.Done():
					return
				}
				batch = m.batchPool.Get()
				batch.Resource = resource
				batch.BatchID = fmt.Sprintf("%d", time.Now().UnixNano())
			}
		}

		if len(batch.Records) > 0 {
			select {
			case out <- *batch:
			case <-ctx.Done():
				return
			}
		} else {
			m.batchPool.Put(batch)
		}
	}()

	return out, nil
}

func (m *MongoDBSource) Capabilities() adapter.SourceCapabilities {
	return adapter.SourceCapabilities{
		HasSchema:       false,
		HasDependencies: false,
		SupportsCursors: true,
	}
}

// normalizeBSON converts MongoDB specific types to standard JSON-compatible types
func normalizeBSON(data map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(data))
	for k, v := range data {
		switch val := v.(type) {
		case primitive.ObjectID:
			out[k] = val.Hex()
		case primitive.DateTime:
			out[k] = val.Time().UTC()
		case bson.M: // Nested Map
			out[k] = normalizeBSON(val)
		case bson.A: // Array
			// Simplify array handling for MVP
			out[k] = val
		default:
			out[k] = val
		}
	}
	return out
}