package mongodb

import (
	"context"
	"fmt"
	"strconv" // OPTIMIZATION: Zero-alloc conversion
	"strings"
	"time"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/rs/zerolog/log"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type MongoDBSource struct {
	client   *mongo.Client
	database string
	// OPTIMIZATION: Removed local batchPool to use global types.GetBatch()

	// AUDIT FIX #14: terminal stream error capture (see StreamErrTracker).
	adapter.StreamErrTracker
}

// Ensure compliance
var _ adapter.SourceAdapter = (*MongoDBSource)(nil)

// Capabilities definition for registration
var mongoCaps = adapter.SourceCapabilities{
	HasSchema:            false,
	HasDependencies:      false,
	SupportsCursors:      true,
	SupportsParallelRead: false,
	SupportsFilters:      true,
	StreamsOrdered:       true,
}

// AUDIT FIX #4: registration removed — the single init() lives in adapter.go.

func NewMongoDBSourceFactory(cfg adapter.AdapterConfig) (adapter.SourceAdapter, error) {
	src := &MongoDBSource{
		// OPTIMIZATION: No local pool initialization needed
	}
	if err := src.Connect(context.Background(), cfg); err != nil {
		return nil, err
	}
	return src, nil
}

func (m *MongoDBSource) Connect(ctx context.Context, cfg adapter.AdapterConfig) error {
	// Parse DSN: mongodb://user:pass@host:port/database
	clientOpts := options.Client().ApplyURI(cfg.DSN)

	// OPTIMIZATION: Check config option first (more robust), then fallback to DSN parsing
	if val, ok := cfg.Options["database"]; ok && val != "" {
		m.database = val
	} else {
		// Manual extraction for MVP robustness
		// Remove scheme
		trimmed := strings.TrimPrefix(cfg.DSN, "mongodb://")
		if strings.HasPrefix(cfg.DSN, "mongodb+srv://") {
			trimmed = strings.TrimPrefix(cfg.DSN, "mongodb+srv://")
		}

		// Find database part
		slashIdx := strings.LastIndex(trimmed, "/")
		if slashIdx == -1 {
			// Fallback default
			m.database = "test"
		} else {
			dbPart := trimmed[slashIdx+1:]
			// Strip query params
			if qIdx := strings.Index(dbPart, "?"); qIdx != -1 {
				dbPart = dbPart[:qIdx]
			}
			m.database = dbPart
		}
	}

	client, err := mongo.Connect(ctx, clientOpts)
	if err != nil {
		return fmt.Errorf("mongo connect failed: %w", err)
	}

	if err := client.Ping(ctx, nil); err != nil {
		// AUDIT FIX #13: release the client's monitor goroutines; ctx may be
		// cancelled so use a fresh background context (matches Close()).
		_ = client.Disconnect(context.Background())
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

func (m *MongoDBSource) EstimateResourceSize(ctx context.Context, resource string) (*adapter.ResourceEstimate, error) {
	collection := m.client.Database(m.database).Collection(resource)

	// 1. Get row count
	count, err := collection.EstimatedDocumentCount(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get row count for %s: %w", resource, err)
	}

	if count == 0 {
		return &adapter.ResourceEstimate{RowCount: 0, AvgRowSize: 0}, nil
	}

	// 2. Sample data to estimate average row size
	findOptions := options.Find().SetLimit(100)
	cursor, err := collection.Find(ctx, bson.D{}, findOptions)
	if err != nil {
		return nil, fmt.Errorf("failed to sample data for %s: %w", resource, err)
	}
	defer cursor.Close(ctx)

	var totalSize int64
	var sampledRows int64

	for cursor.Next(ctx) {
		sampledRows++

		// Get raw BSON size
		totalSize += int64(len(cursor.Current))

		// Add map overhead: MongoDB docs are complex, estimate ~1024 bytes for map structure
		totalSize += 1024
	}

	avgSize := int64(0)
	if sampledRows > 0 {
		avgSize = totalSize / sampledRows
	}

	return &adapter.ResourceEstimate{
		RowCount:   count,
		AvgRowSize: avgSize,
	}, nil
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
	return nil, nil
}

func (m *MongoDBSource) GetDependencies(ctx context.Context) ([]types.Dependency, error) {
	// MongoDB has no Foreign Keys. Return empty.
	return []types.Dependency{}, nil
}

func (m *MongoDBSource) StreamBatches(ctx context.Context, resource string, batchSize int, lastPK interface{}) (<-chan *types.GenericBatch, error) {
	out := make(chan *types.GenericBatch, 1)

	go func() {
		defer close(out)

		collection := m.client.Database(m.database).Collection(resource)

		filter := bson.D{}
		if lastPK != nil {
			// RESUME LOGIC: Start after last _id
			// Attempt to parse lastPK as ObjectID if it looks like one
			var pkVal interface{} = lastPK
			if s, ok := lastPK.(string); ok && len(s) == 24 {
				if oid, err := primitive.ObjectIDFromHex(s); err == nil {
					pkVal = oid
				}
			}
			filter = bson.D{{Key: "_id", Value: bson.D{{Key: "$gt", Value: pkVal}}}}
		}

		findOptions := options.Find().SetSort(bson.D{{Key: "_id", Value: 1}})
		cursor, err := collection.Find(ctx, filter, findOptions)
		if err != nil {
			log.Error().Err(err).Msgf("failed to query collection %s", resource)
			m.SetStreamErr(err)
			return
		}
		defer cursor.Close(ctx)

		batch := types.GetBatch()
		batch.Resource = resource
		now := time.Now()
		batch.BatchID = strconv.FormatInt(now.UnixNano(), 10)

		for cursor.Next(ctx) {
			data := types.GetMap()

			if err := cursor.Decode(&data); err != nil {
				log.Error().Err(err).Msg("failed to decode document")
				types.PutMap(data) // Return to pool on error
				continue
			}

			// IDENTIFIER: Use _id as the record ID
			recordID := data["_id"]

			// Handle ObjectId conversion for the data map itself (for destination compatibility)
			if oid, ok := data["_id"].(primitive.ObjectID); ok {
				data["_id"] = oid.Hex()
			}

			// Normalize BSON types recursively
			data = normalizeBSON(data)

			batch.Records = append(batch.Records, types.GenericRecord{
				ID:       recordID,
				Resource: resource,
				Data:     data,
				Metadata: types.RecordMeta{
					SourceTimestamp: now,
				},
			})

			if len(batch.Records) >= batchSize {
				select {
				case out <- batch:
				case <-ctx.Done():
					types.PutBatch(batch) // AUDIT FIX #24
					return
				}
				batch = types.GetBatch()
				batch.Resource = resource
				now = time.Now()
				batch.BatchID = strconv.FormatInt(now.UnixNano(), 10)
			}
		}

		if len(batch.Records) > 0 {
			select {
			case out <- batch:
			case <-ctx.Done():
				types.PutBatch(batch) // AUDIT FIX #24
				return
			}
		} else {
			types.PutBatch(batch)
		}
	}()

	return out, nil
}

func (m *MongoDBSource) Capabilities() adapter.SourceCapabilities {
	return mongoCaps
}

func normalizeBSON(data map[string]interface{}) map[string]interface{} {
	for k, v := range data {
		switch val := v.(type) {
		case primitive.ObjectID:
			data[k] = val.Hex()
		case primitive.DateTime:
			data[k] = val.Time().UTC()
		case primitive.Binary:
			data[k] = val.Data
		case bson.M:
			data[k] = normalizeBSON(map[string]interface{}(val))
		case bson.A:
			data[k] = val // Arrays passed through as-is for now
		default:
			data[k] = val
		}
	}
	return data
}