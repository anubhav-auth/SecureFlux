package main

import (
	"github.com/anubhav-auth/synq/internal/cli"
	
	// Register Adapters
	_ "github.com/anubhav-auth/synq/internal/adapter/postgres"
	// _ "github.com/anubhav-auth/synq/internal/adapter/mysql" // Will be added in Phase 16
)

func main() {
	cli.Execute()
}