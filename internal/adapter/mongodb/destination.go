package mongodb

import (
	"context"
	"fmt"
	"strings"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type MongoDBDestination struct {
	client   *mongo.Client
	database string
}

var _ adapter.DestinationAdapter = (*MongoDBDestination)(nil)

func NewMongoDBDestinationFactory(cfg adapter.AdapterConfig) (adapter.DestinationAdapter, error) {
	dest := &MongoDBDestination{}
	if err := dest.Connect(context.Background(), cfg); err != nil {
		return nil, err
	}
	return dest, nil
}

func (m *MongoDBDestination) Connect(ctx context.Context, cfg adapter.AdapterConfig) error {
	clientOpts := options.Client().ApplyURI(cfg.DSN)

	// OPTIMIZATION: Check config option first, then fallback to DSN parsing
	if val, ok := cfg.Options["database"]; ok && val != "" {
		m.database = val
	} else {
		// User's parsing logic for DSN
		trimmed := strings.TrimPrefix(cfg.DSN, "mongodb://")
		if strings.HasPrefix(cfg.DSN, "mongodb+srv://") {
			trimmed = strings.TrimPrefix(cfg.DSN, "mongodb+srv://")
		}
		
		slashIdx := strings.LastIndex(trimmed, "/")
		if slashIdx == -1 {
			// Default if not found
			m.database = "test"
		} else {
			dbPart := trimmed[slashIdx+1:]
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

func (m *MongoDBDestination) Close() error {
	if m.client != nil {
		return m.client.Disconnect(context.Background())
	}
	return nil
}

func (m *MongoDBDestination) ValidateResource(ctx context.Context, resource string, schema *types.Schema) error {
	return nil
}

func (m *MongoDBDestination) PrepareResource(ctx context.Context, resource string, schema *types.Schema) error {
	return nil
}

func (m *MongoDBDestination) GetResourceSchema(ctx context.Context, resource string) (*types.Schema, error) {
	// MongoDB is schema-less, return a schema object with no fields to indicate existence but no structure
	return &types.Schema{ResourceName: resource, Fields: make(map[string]types.FieldType)}, nil
}

func (m *MongoDBDestination) AlterResource(ctx context.Context, resource string, schema *types.Schema) error {
	// MongoDB is schema-less, no-op
	return nil
}

func (m *MongoDBDestination) WriteBatch(ctx context.Context, batch types.GenericBatch) (*adapter.WriteResult, error) {
	if len(batch.Records) == 0 {
		return &adapter.WriteResult{}, nil
	}

	coll := m.client.Database(m.database).Collection(batch.Resource)

	// OPTIMIZATION: Use BulkWrite with InsertOneModel.
	// This aligns with standard bulk operations and prepares for potential upsert support later.
	models := make([]mongo.WriteModel, len(batch.Records))

	for i, rec := range batch.Records {
		// AUDIT FIX: convert _id WITHOUT mutating the pooled batch map.
		// The previous in-place string->ObjectID swap corrupted the batch on
		// retry/DLQ paths and risked cross-batch contamination via pool reuse.
		doc := rec.Data
		if val, ok := doc["_id"]; ok {
			if str, ok := val.(string); ok {
				// Convert Hex string back to ObjectID for Mongo destination
				if oid, err := primitive.ObjectIDFromHex(str); err == nil {
					cp := make(map[string]interface{}, len(doc))
					for k, v := range doc {
						cp[k] = v
					}
					cp["_id"] = oid
					doc = cp
				}
			}
		}

		models[i] = mongo.NewInsertOneModel().SetDocument(doc)
	}

	// OPTIMIZATION: SetOrdered(false) enables parallel writes on the server side.
	opts := options.BulkWrite().SetOrdered(false)
	
	res, err := coll.BulkWrite(ctx, models, opts)

	rowsWritten := int64(0)
	rowsFailed := int64(0)
	var errs []error

	if res != nil {
		rowsWritten = res.InsertedCount
	}

	if err != nil {
		if bulkErr, ok := err.(mongo.BulkWriteException); ok {
			// In unordered writes, some might succeed while others fail.
			// BulkWriteException contains the specific errors.
			rowsFailed = int64(len(bulkErr.WriteErrors))
			// If inserted count is not fully populated by driver on error, 
			// we can infer it: Total - Failed
			if rowsWritten == 0 {
				rowsWritten = int64(len(batch.Records)) - rowsFailed
			}
			errs = append(errs, err)
		} else {
			rowsFailed = int64(len(batch.Records))
			errs = append(errs, err)
		}
	}

	return &adapter.WriteResult{
		RowsWritten: rowsWritten,
		RowsFailed:  rowsFailed,
		Errors:      errs,
	}, err
}

func (m *MongoDBDestination) Commit(ctx context.Context) error {
	return nil
}

func (m *MongoDBDestination) Capabilities() adapter.DestinationCapabilities {
	return adapter.DestinationCapabilities{
		RequiresSchema:         false,
		SupportsTransactions:   false,
		SupportsBulkInsert:     true,
		SupportsSchemaCreation: true,
	}
}