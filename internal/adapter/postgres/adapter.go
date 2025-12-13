package postgres

import (
	"context"
	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/rs/zerolog/log"
)

func init() {
	log.Debug().Msg("Registering PostgreSQL adapters")
	
	adapter.RegisterSource("postgres", "PostgreSQL", func(cfg adapter.AdapterConfig) (adapter.SourceAdapter, error) {
		src := NewPostgresSource()
		if val, ok := cfg.Options["allow_insecure"]; ok && val == "true" {
			src.allowInsecure = true
		}
		return src, src.Connect(context.Background(), cfg)
	})
	
	adapter.RegisterDestination("postgres", "PostgreSQL", NewPostgresDestinationFactory)
}