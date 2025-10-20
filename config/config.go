package config

import (
	"encoding/json"
	"fmt"
	"os"
)

// Config holds the application configuration
type Config struct {
	APIKey       string `json:"apiKey"`
	BaseURL      string `json:"baseUrl"`
	DefaultModel string `json:"defaultModel"`
}

// LoadConfig loads configuration from a JSON file
func LoadConfig(filepath string) (*Config, error) {
	data, err := os.ReadFile(filepath)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var config Config
	err = json.Unmarshal(data, &config)
	if err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	// Validate required fields
	if config.APIKey == "" {
		return nil, fmt.Errorf("apiKey is required in config file")
	}
	if config.BaseURL == "" {
		return nil, fmt.Errorf("baseUrl is required in config file")
	}
	if config.DefaultModel == "" {
		return nil, fmt.Errorf("defaultModel is required in config file")
	}

	return &config, nil
}

// GetDefaultConfigPath returns the default config file path
func GetDefaultConfigPath() string {
	return "config.json"
}
