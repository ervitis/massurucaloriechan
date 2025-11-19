package config

import (
	"fmt"

	"github.com/kelseyhightower/envconfig"
)

type Telegram struct {
	WebhookUriPathBase string `envconfig:"WEBHOOK_URI_PATH_BASE" default:"localhost:8080"`
	Token              string `envconfig:"TOKEN" default:""`
}

type AI struct {
	GenAIKey string `envconfig:"GOOGLE_GEN_AI_API_KEY" default:""`
}

type Wearable struct {
	FitBitToken string `envconfig:"FITBIT_TOKEN" default:""`
}

type App struct {
	LoggerLevel   string `envconfig:"LOG_LEVEL" default:"INFO"`
	AllowedUserID int64  `envconfig:"ALLOWED_USER_ID" required:"true"`

	Environment string `envconfig:"ENVIRONMENT" default:"dev"`
	Port        string `envconfig:"PORT" default:"8080"`
}

type Config struct {
	App      App
	Wearable Wearable
	AI       AI
	Telegram Telegram
}

func Load() (*Config, error) {
	var t Config
	if err := envconfig.Process("TELEGRAM", &t.Telegram); err != nil {
		return nil, fmt.Errorf("cannot load telegram config: %w", err)
	}
	if err := envconfig.Process("AI", &t.AI); err != nil {
		return nil, fmt.Errorf("cannot load AI config: %w", err)
	}
	if err := envconfig.Process("WEARABLE", &t.Wearable); err != nil {
		return nil, fmt.Errorf("cannot load wearable config: %w", err)
	}
	if err := envconfig.Process("APP", &t.App); err != nil {
		return nil, fmt.Errorf("cannot load app config: %w", err)
	}
	return &t, nil
}

func (c Config) IsDevelopment() bool {
	return c.App.Environment == "dev"
}
