package campaign

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// LoadFromFile reads and parses a CampaignConfig from a JSON file.
func LoadFromFile(path string) (*CampaignConfig, error) {
	bytes, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read campaign config file: %w", err)
	}

	var cfg CampaignConfig
	if err := json.Unmarshal(bytes, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse campaign config JSON: %w", err)
	}

	return &cfg, nil
}

// SaveToFile serializes and writes a CampaignConfig to a JSON file.
func SaveToFile(cfg *CampaignConfig, path string) error {
	// Generate CampaignID if not set
	if cfg.CampaignID == "" {
		cfg.CampaignID = generateUUID()
	}

	// Update metadata timestamps
	now := time.Now()
	if cfg.Metadata.CreatedAt.IsZero() {
		cfg.Metadata.CreatedAt = now
	}
	cfg.Metadata.UpdatedAt = now
	if cfg.Metadata.Version == "" {
		cfg.Metadata.Version = "1.0.0"
	}

	// Validate (which also normalizes)
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("validation failed before saving campaign config: %w", err)
	}

	bytes, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal campaign config to JSON: %w", err)
	}

	if err := os.WriteFile(path, bytes, 0644); err != nil {
		return fmt.Errorf("failed to write campaign config file: %w", err)
	}

	return nil
}

// generateUUID returns a cryptographically secure random UUID v4.
func generateUUID() string {
	b := make([]byte, 16)
	_, err := rand.Read(b)
	if err != nil {
		return ""
	}
	// set version to 4
	b[6] = (b[6] & 0x0f) | 0x40
	// set variant to 10
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
