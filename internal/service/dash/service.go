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

// Permissions, one for each service that not every admin may use.
const (
	// PermissionAdmins covers the accounts of other admins and their roles, so
	// whoever has it can get every other permission.
	PermissionAdmins    = "admins"
	PermissionSystem    = "system"
	PermissionKeyValues = "key-values"
)

const (
	RoleAll    = "all"
	RoleAdmin  = "admin"
	RoleEditor = "editor"
)

// Role is a name for the permissions it grants.
type Role struct {
	Name        string
	Permissions []string
}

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
	return []string{PermissionAdmins, PermissionSystem, PermissionKeyValues}
}

// Roles lists the roles an admin can have. RoleAll and RoleAdmin grant
// everything; RoleEditor is an example of one that does not.
func Roles() []Role {
	return []Role{
		{Name: RoleAll, Permissions: Permissions()},
		{Name: RoleAdmin, Permissions: Permissions()},
		{Name: RoleEditor, Permissions: []string{PermissionKeyValues}},
	}
}

// permissionsOf returns the permissions that any of roles grants.
func (s *Service) permissionsOf(roles []string) []string {
	return slices.DeleteFunc(Permissions(), func(permission string) bool {
		return !slices.ContainsFunc(roles, func(role string) bool {
			return s.access.IsAllowed(role, permission)
		})
	})
}
