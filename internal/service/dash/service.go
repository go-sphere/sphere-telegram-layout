package dash

import (
	"slices"

	"github.com/go-sphere/sphere-telegram-layout/internal/pkg/dao"
	"github.com/go-sphere/sphere-telegram-layout/internal/pkg/render"
	"github.com/go-sphere/sphere/cache"
	"github.com/go-sphere/sphere/server/auth/authorizer"
	"github.com/go-sphere/sphere/server/auth/jwtauth"
	"github.com/go-sphere/sphere/server/middleware/auth"
	"github.com/go-sphere/sphere/storage"
)

const (
	PermissionAll   = "all"
	PermissionAdmin = "admin"
)

type TokenAuthorizer = authorizer.TokenAuthorizer[int64, jwtauth.RBACClaims[int64]]

type Service struct {
	authorizer.ContextUtils[int64]

	db     *dao.Dao
	render *render.Render

	cache   cache.ByteCache
	storage storage.CDNStorage

	authorizer    TokenAuthorizer
	authRefresher TokenAuthorizer
	access        auth.AccessControl
}

func NewService(db *dao.Dao, cache cache.ByteCache, store storage.CDNStorage) *Service {
	return &Service{
		db:      db,
		render:  render.NewRender(db, store, true),
		cache:   cache,
		storage: store,
	}
}

// Init sets what the server builds at startup. access is the ACL that guards
// the routes; logging in and refreshing report the permissions it grants.
func (s *Service) Init(authorizer TokenAuthorizer, authRefresher TokenAuthorizer, access auth.AccessControl) {
	s.authorizer = authorizer
	s.authRefresher = authRefresher
	s.access = access
}

// Permissions lists every permission a route can require. A new one belongs
// here, or clients never learn that a user has it.
func Permissions() []string {
	return []string{PermissionAdmin}
}

// permissionsOf returns the permissions that any of roles grants.
func (s *Service) permissionsOf(roles []string) []string {
	return slices.DeleteFunc(Permissions(), func(permission string) bool {
		return !slices.ContainsFunc(roles, func(role string) bool {
			return s.access.IsAllowed(role, permission)
		})
	})
}
