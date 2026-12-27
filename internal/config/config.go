// Package config loads runtime settings.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

const SessionLifetime = 14 * 24 * time.Hour

// Config contains the server settings.
type Config struct {
	Listen                    string `env:"WOODQUILL_LISTEN" envDefault:":8080"`
	ServerURL                 string `env:"WOODQUILL_URL" envDefault:"http://127.0.0.1:8277"`
	DatabaseURL               string `env:"WOODQUILL_DATABASE_URL"`
	LogLevel                  string `env:"WOODQUILL_LOG_LEVEL" envDefault:"info"`
	StorageFileRoot           string `env:"WOODQUILL_STORAGE_FILE_ROOT" envDefault:"data/storage"`
	StorageCapabilityKey      string `env:"WOODQUILL_STORAGE_CAPABILITY_KEY"`
	OIDCIssuerURL             string `env:"WOODQUILL_OIDC_ISSUER_URL"`
	OIDCClientID              string `env:"WOODQUILL_OIDC_CLIENT_ID"`
	OIDCClientSecret          string `env:"WOODQUILL_OIDC_CLIENT_SECRET"`
	Instructions              string `env:"WOODQUILL_INSTRUCTIONS"`
	OpenAIKey                 string `env:"OPENAI_API_KEY"`
	OpenAIModel               string `env:"OPENAI_MODEL" envDefault:"gpt-6.1-terra"`
	OpenAIReasoningEffort     string `env:"OPENAI_REASONING_EFFORT" envDefault:"high"`
	OpenAITitleModel          string `env:"OPENAI_TITLE_MODEL" envDefault:"gpt-6-luna"`
	OpenAIImageModel          string `env:"OPENAI_IMAGE_MODEL" envDefault:"gpt-image-2.6-flare"`
	AnthropicKey              string `env:"ANTHROPIC_API_KEY"`
	AnthropicModel            string `env:"ANTHROPIC_MODEL" envDefault:"claude-sonnet-5-6"`
	AnthropicTitleModel       string `env:"ANTHROPIC_TITLE_MODEL" envDefault:"claude-sonnet-5-6"`
	CompatibleURL             string `env:"COMPATIBLE_BASE_URL"`
	CompatibleKey             string `env:"COMPATIBLE_API_KEY"`
	CompatibleModel           string `env:"COMPATIBLE_MODEL"`
	CompatibleReasoningEffort string `env:"COMPATIBLE_REASONING_EFFORT"`
	CompatibleTitleModel      string `env:"COMPATIBLE_TITLE_MODEL"`
	CompatibleVision          bool   `env:"COMPATIBLE_VISION"`
	CompatibleModerationKey   string `env:"COMPATIBLE_OPENAI_MODERATION_KEY"`
}

func Load() (Config, error) {
	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return Config{}, fmt.Errorf("parse configuration: %w", err)
	}
	cfg.ServerURL = strings.TrimRight(cfg.ServerURL, "/")
	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	if cfg.StorageCapabilityKey == "" {
		// Only short-lived, in-flight uploads need to survive a key change.
		var key [32]byte
		if _, err := rand.Read(key[:]); err != nil {
			return Config{}, fmt.Errorf("generate storage key: %w", err)
		}
		cfg.StorageCapabilityKey = hex.EncodeToString(key[:])
	}
	if cfg.OpenAIImageModel == "off" {
		cfg.OpenAIImageModel = ""
	}
	if len(cfg.Instructions) > 12000 {
		return Config{}, errors.New("WOODQUILL_INSTRUCTIONS exceeds 12000 bytes")
	}
	return cfg, nil
}

func (cfg Config) validate() error {
	origin, err := url.Parse(cfg.ServerURL)
	if err != nil || origin.Host == "" || origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" ||
		(origin.Scheme != "https" && (origin.Scheme != "http" || origin.Hostname() != "127.0.0.1" && origin.Hostname() != "localhost")) {
		return errors.New("WOODQUILL_URL must be an HTTPS origin or a local HTTP origin")
	}
	if cfg.DatabaseURL == "" {
		return errors.New("WOODQUILL_DATABASE_URL is required")
	}
	if cfg.OIDCIssuerURL != "" || cfg.OIDCClientID != "" || cfg.OIDCClientSecret != "" {
		issuer, err := url.Parse(cfg.OIDCIssuerURL)
		if err != nil || issuer.Scheme != "https" || issuer.Host == "" || cfg.OIDCClientID == "" || cfg.OIDCClientSecret == "" {
			return errors.New("OIDC requires an HTTPS issuer, client ID and client secret")
		}
	}
	return cfg.validateCompatible()
}

func (cfg Config) validateCompatible() error {
	if cfg.CompatibleURL != "" || cfg.CompatibleModel != "" || cfg.CompatibleKey != "" || cfg.CompatibleVision ||
		cfg.CompatibleModerationKey != "" || cfg.CompatibleReasoningEffort != "" {
		endpoint, err := url.Parse(cfg.CompatibleURL)
		if err != nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") || endpoint.Host == "" ||
			endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" || cfg.CompatibleModel == "" {
			return errors.New("set COMPATIBLE_BASE_URL to a server URL and COMPATIBLE_MODEL to an installed model")
		}
	}
	return nil
}
