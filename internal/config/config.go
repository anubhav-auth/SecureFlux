package config

import (
	"strings"

	"github.com/spf13/viper"
)

// Transformation defines a single rule for a column
type Transformation struct {
	Column string                 `mapstructure:"column"`
	Action string                 `mapstructure:"action"` // lowercase, uppercase, drop, default
	Params map[string]interface{} `mapstructure:"params"` // e.g., { "value": "default_val" }
}

// TableMapping defines rules for a specific table
type TableMapping struct {
	Table           string           `mapstructure:"table"`
	Transformations []Transformation `mapstructure:"transformations"`
}

type Config struct {
	SourceDSN      string         `mapstructure:"source"`
	DestDSN        string         `mapstructure:"dest"`
	BatchSize      int            `mapstructure:"batch_size"`
	Workers        int            `mapstructure:"workers"`
	ErrorThreshold float64        `mapstructure:"error_threshold"`
	DLQPath        string         `mapstructure:"dlq_path"`
	Mappings       []TableMapping `mapstructure:"mappings"`
	
	// Phase 7 New Fields
	OutputPath string `mapstructure:"output"`
	Quiet      bool   `mapstructure:"quiet"`
	LogLevel   string `mapstructure:"log_level"`

    // FIX 2: Security Field
    AllowInsecure bool `mapstructure:"allow_insecure"`
}

func LoadConfig(cfgFile string) (*Config, error) {
	// 1. Set Defaults
	viper.SetDefault("batch_size", 5000)
	viper.SetDefault("workers", 4)
	viper.SetDefault("error_threshold", 0.0)
	viper.SetDefault("dlq_path", "failures.jsonl")
	viper.SetDefault("output", "migration_report.json")
	viper.SetDefault("quiet", false)
	viper.SetDefault("log_level", "info")
    // Secure by default
    viper.SetDefault("allow_insecure", false) 

	// 2. Load from Config File (if provided)
	if cfgFile != "" {
		viper.SetConfigFile(cfgFile)
		if err := viper.ReadInConfig(); err != nil {
			return nil, err
		}
	} else {
		viper.AddConfigPath(".")
		viper.SetConfigName("flux_config")
		viper.SetConfigType("yaml")
		_ = viper.ReadInConfig() 
	}

	// 3. Environment Variables
	viper.SetEnvPrefix("SYNQ")
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))
	viper.AutomaticEnv()

	_ = viper.BindEnv("source", "SYNQ_SOURCE_DSN")
	_ = viper.BindEnv("dest", "SYNQ_DEST_DSN")

	var cfg Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}