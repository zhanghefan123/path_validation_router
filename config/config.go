package config

import (
	"encoding/json"
	"fmt"
	"os"
)

// Route defines a simple routing rule selecting an output interface and optional gateway.
type Route struct {
	Network      string `json:"network"`
	OutInterface string `json:"out_interface"`
	Gateway      string `json:"gateway,omitempty"`
}

// Config groups the router configuration loaded from JSON.
type Config struct {
	Interfaces []string `json:"interfaces"`
	Routes     []Route  `json:"routes"`
}

// Load reads the JSON configuration from the given path.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	return &cfg, nil
}
