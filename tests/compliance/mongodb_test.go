package compliance

import (
	"context"
	"fmt"
	"testing"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/adapter/mongodb"
	"github.com/anubhav-auth/synq/internal/types"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestMongoDBAdapter(t *testing.T) {
	// DSN matches docker-compose (user:password)
	dsn := "mongodb://user:password@localhost:27017/source_db?authSource=admin"
	collectionName := "compliance_test"

	suite := &AdapterTestSuite{
		Name:     "MongoDB",
		Resource: collectionName,
		Setup: func() (adapter.SourceAdapter, adapter.DestinationAdapter, error) {
			ctx := context.Background()
			cfg := adapter.AdapterConfig{DSN: dsn}

			// 1. Setup Clean Collection
			clientOpts := options.Client().ApplyURI(dsn)
			client, err := mongo.Connect(ctx, clientOpts)
			if err != nil { return nil, nil, fmt.Errorf("setup connect failed: %w", err) }
			defer func() {
				if err = client.Disconnect(ctx); err != nil {
					t.Logf("setup disconnect warning: %v", err)
				}
			}()

			dbName := "source_db"
			db := client.Database(dbName)
			
			// Drop existing collection to ensure clean slate
			if err := db.Collection(collectionName).Drop(ctx); err != nil {
				return nil, nil, fmt.Errorf("setup drop failed: %w", err)
			}

			// --- FIX START: Explicitly create the collection ---
			// This ensures 'DiscoverResources' finds it even before we write data
			if err := db.CreateCollection(ctx, collectionName); err != nil {
				return nil, nil, fmt.Errorf("setup create collection failed: %w", err)
			}
			// --- FIX END ---

			// 2. Create Adapters
			src, err := mongodb.NewMongoDBSourceFactory(cfg)
			if err != nil { return nil, nil, err }

			dest, err := mongodb.NewMongoDBDestinationFactory(cfg)
			if err != nil {
				src.Close()
				return nil, nil, err
			}

			return src, dest, nil
		},
		Teardown: func() {},
		SampleData: []types.GenericRecord{
			{
				ID: "1",
				Data: map[string]interface{}{
					"_id":  "1",
					"name": "Alice",
					"age":  int32(30), 
				},
			},
			{
				ID: "2",
				Data: map[string]interface{}{
					"_id":  "2",
					"name": "Bob",
					"age":  int32(25),
				},
			},
		},
	}

	suite.Run(t)
}