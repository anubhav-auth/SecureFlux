package mongodb

import "github.com/anubhav-auth/synq/internal/adapter"

func init() {
	adapter.RegisterSource("mongodb", "MongoDB", NewMongoDBSourceFactory)
	adapter.RegisterDestination("mongodb", "MongoDB", NewMongoDBDestinationFactory)
}