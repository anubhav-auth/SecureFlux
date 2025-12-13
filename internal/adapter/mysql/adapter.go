package mysql

import (
	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/rs/zerolog/log"
)

func init() {
	log.Debug().Msg("Registering MySQL adapters")

	adapter.RegisterSource("mysql", "MySQL", NewMySQLSourceFactory)
	adapter.RegisterDestination("mysql", "MySQL", NewMySQLDestinationFactory)
}