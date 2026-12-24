package server

import (
	"github.com/go-sphere/sphere-telegram-layout/internal/server/bot"
	"github.com/go-sphere/sphere-telegram-layout/internal/server/dash"
	wire "github.com/wireinject/silk"
)

var ProviderSet = wire.NewSet(
	dash.NewWebServer,
	bot.NewApp,
)
