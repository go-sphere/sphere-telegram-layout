package config

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"

	"github.com/go-sphere/confstore"
	"github.com/go-sphere/confstore/codec"
	"github.com/go-sphere/confstore/provider"
	"github.com/go-sphere/confstore/provider/file"
	"github.com/go-sphere/sphere-telegram-layout/internal/pkg/database/client"
	"github.com/go-sphere/sphere-telegram-layout/internal/server/bot"
	"github.com/go-sphere/sphere-telegram-layout/internal/server/dash"
	"github.com/go-sphere/sphere/log/zapx"
	spherefile "github.com/go-sphere/sphere/server/service/file"
	"github.com/go-sphere/sphere/utils/secure"
)

var BuildVersion = "dev"

type Config struct {
	Log      zapx.Config                       `json:"log" yaml:"log"`
	Database client.Config                     `json:"database" yaml:"database"`
	Dash     dash.Config                       `json:"dash" yaml:"dash"`
	Local    spherefile.LocalFileServiceConfig `json:"local" yaml:"local"`
	Bot      bot.Config                        `json:"bot" yaml:"bot"`
}

func NewEmptyConfig() *Config {
	return &Config{
		Log: zapx.Config{
			File: zapx.FileConfig{
				FileName:   "./var/log/sphere.log",
				MaxSize:    10,
				MaxBackups: 10,
				MaxAge:     10,
			},
			Console: zapx.ConsoleConfig{},
			Level:   "info",
		},
		Database: client.Config{
			Type:  "sqlite3",
			Path:  "file:./var/data.db?cache=shared&mode=rwc",
			Debug: false,
		},
		Dash: dash.Config{
			AuthJWT:    secure.RandString(32),
			RefreshJWT: secure.RandString(32),
			HTTP: dash.HTTPConfig{
				Address: "0.0.0.0:8800",
				Cors:    nil,
				Static:  "",
			},
			SeedUser: dash.SeedUserConfig{
				Username: dash.DefaultSeedUsername,
				Password: secure.RandString(16),
			},
		},
		Local: spherefile.LocalFileServiceConfig{
			RootDir:    "./var/file",
			PublicBase: "http://localhost:8800/files",
		},
		Bot: bot.Config{
			Token: "YOUR_TELEGRAM_BOT_TOKEN",
		},
	}
}

// NewConfig loads the JSON file at path. ${NAME} in it is replaced by the
// environment variable NAME; one that is not set is an error.
func NewConfig(path string) (*Config, error) {
	config, err := confstore.Load[Config](provider.NewExpandEnv(file.New(path)), codec.JsonCodec())
	if err != nil {
		return nil, err
	}
	if config.Log.Level == "" {
		config.Log.Level = "info"
	}
	config.Dash.SeedUser.Username = cmp.Or(config.Dash.SeedUser.Username, dash.DefaultSeedUsername)
	if config.Dash.AuthJWT == "" || config.Dash.RefreshJWT == "" {
		return nil, fmt.Errorf("dash auth_jwt and refresh_jwt must be non-empty")
	}
	if config.Dash.AuthJWT == config.Dash.RefreshJWT {
		return nil, fmt.Errorf("dash auth_jwt and refresh_jwt must be different")
	}
	if err := config.Dash.HTTP.Validate(); err != nil {
		return nil, fmt.Errorf("dash http: %w", err)
	}
	return config, nil
}

// CheckUnknownFields returns an error that names a key in the JSON file at path
// which Config does not have, such as a misspelled one. NewConfig ignores such
// keys, so that a file with keys of an older version still loads.
func CheckUnknownFields(path string) error {
	strict := codec.NewCodec(json.Marshal, func(data []byte, val any) error {
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		return decoder.Decode(val)
	})
	_, err := confstore.Load[Config](provider.NewExpandEnv(file.New(path)), strict)
	return err
}
