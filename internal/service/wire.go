package service

import (
	"github.com/go-sphere/sphere-telegram-layout/internal/service/bot"
	"github.com/go-sphere/sphere-telegram-layout/internal/service/dash"
	wire "github.com/wireinject/silk"
)

var ProviderSet = wire.NewSet(
	dash.NewService,
	bot.NewService,
)
