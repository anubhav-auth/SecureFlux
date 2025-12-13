package main

import (
	"github.com/anubhav-auth/synq/internal/cli"
	
	// Register Adapters
	_ "github.com/anubhav-auth/synq/internal/adapter/postgres"
	_ "github.com/anubhav-auth/synq/internal/adapter/mysql"
    // Add these lines:
	_ "github.com/anubhav-auth/synq/internal/adapter/sqlite"
	_ "github.com/anubhav-auth/synq/internal/adapter/mongodb"
)

func main() {
	cli.Execute()
}