package pkg

import (
	"github.com/go-sphere/sphere-telegram-layout/internal/pkg/dao"
	"github.com/go-sphere/sphere-telegram-layout/internal/pkg/database/client"
	wire "github.com/wireinject/silk"
)

var ProviderSet = wire.NewSet(
	dao.NewDao,
	client.NewDataBaseClient,
)
