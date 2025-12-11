package config

import (
	"strings"

	"github.com/spf13/viper"
)

type Transformation struct {
	Column string                 `mapstructure:"column"`
	Action string                 `mapstructure:"action"`
	Params map[string]interface{} `mapstructure:"params"`
}

type TableMapping struct {
	Table           string           `mapstructure:"table"`
	Transformations []Transformation `mapstructure:"transformations"`
}

// TableFilter defines include/exclude rules
type TableFilter struct {
	Include []string `mapstructure:"include"`
	Exclude []string `mapstructure:"exclude"`
}

type Config struct {
	SourceDSN      string         `mapstructure:"source"`
	DestDSN        string         `mapstructure:"dest"`
	BatchSize      int            `mapstructure:"batch_size"`
	Workers        int            `mapstructure:"workers"`
	ErrorThreshold float64        `mapstructure:"error_threshold"`
	DLQPath        string         `mapstructure:"dlq_path"`
	Mappings       []TableMapping `mapstructure:"mappings"`
	
	OutputPath string `mapstructure:"output"`
	Quiet      bool   `mapstructure:"quiet"`
	LogLevel   string `mapstructure:"log_level"`
    AllowInsecure bool `mapstructure:"allow_insecure"`
	
    // FIX: Add Table Filtering
	Tables TableFilter `mapstructure:"tables"`
}

func LoadConfig(cfgFile string) (*Config, error) {
	viper.SetDefault("batch_size", 5000)
	viper.SetDefault("workers", 4)
	viper.SetDefault("error_threshold", 0.0)
	viper.SetDefault("dlq_path", "failures.jsonl")
	viper.SetDefault("output", "migration_report.json")
	viper.SetDefault("quiet", false)
	viper.SetDefault("log_level", "info")
    viper.SetDefault("allow_insecure", false)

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