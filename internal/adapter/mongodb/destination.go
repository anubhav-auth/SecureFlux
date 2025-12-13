package mongodb

import (
	"context"
	"fmt"
	"strings"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	"go.mongodb.org/mongo-driver/bson"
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
	
	// Simple parsing logic for DB name
	trimmed := strings.TrimPrefix(cfg.DSN, "mongodb://")
	slashIdx := strings.LastIndex(trimmed, "/")
	if slashIdx == -1 {
		return fmt.Errorf("database name missing in DSN")
	}
	dbPart := trimmed[slashIdx+1:]
	if qIdx := strings.Index(dbPart, "?"); qIdx != -1 {
		dbPart = dbPart[:qIdx]
	}
	m.database = dbPart

	client, err := mongo.Connect(ctx, clientOpts)
	if err != nil {
		return fmt.Errorf("mongo connect failed: %w", err)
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

func (m *MongoDBDestination) WriteBatch(ctx context.Context, batch types.GenericBatch) (*adapter.WriteResult, error) {
	if len(batch.Records) == 0 {
		return &adapter.WriteResult{}, nil
	}

	coll := m.client.Database(m.database).Collection(batch.Resource)
	
	docs := make([]interface{}, len(batch.Records))
	for i, rec := range batch.Records {
		docs[i] = denormalizeData(rec.Data)
	}

	opts := options.InsertMany().SetOrdered(false)
	res, err := coll.InsertMany(ctx, docs, opts)
	
	rowsWritten := int64(0)
	rowsFailed := int64(0)
	var errs []error

	if res != nil {
		rowsWritten = int64(len(res.InsertedIDs))
	}

	if err != nil {
		if bulkErr, ok := err.(mongo.BulkWriteException); ok {
			rowsFailed = int64(len(bulkErr.WriteErrors))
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
		RequiresSchema:       false,
		SupportsTransactions: false,
		SupportsBulkInsert:   true,
		SupportsSchemaCreation: true,
	}
}

func denormalizeData(data map[string]interface{}) bson.M {
	out := make(bson.M, len(data))
	for k, v := range data {
		if k == "_id" {
			if str, ok := v.(string); ok {
				if oid, err := primitive.ObjectIDFromHex(str); err == nil {
					out[k] = oid
					continue
				}
			}
		}
		out[k] = v
	}
	return out
}