package dash

import (
	"context"

	dashv1 "github.com/go-sphere/sphere-telegram-layout/api/dash/v1"
	"github.com/go-sphere/sphere-telegram-layout/internal/pkg/dao"
	"github.com/go-sphere/sphere-telegram-layout/internal/pkg/database/ent"
	"github.com/go-sphere/sphere/utils/secure"
)

var _ dashv1.AccountServiceHTTPServer = (*Service)(nil)

func (s *Service) GetAccount(ctx context.Context, _ *dashv1.GetAccountRequest) (*dashv1.GetAccountResponse, error) {
	id, err := s.GetCurrentID(ctx)
	if err != nil {
		return nil, err
	}
	administrator, err := s.db.Admin.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return &dashv1.GetAccountResponse{Admin: s.render.Admin(administrator)}, nil
}

func (s *Service) UpdateAccount(ctx context.Context, request *dashv1.UpdateAccountRequest) (*dashv1.UpdateAccountResponse, error) {
	id, err := s.GetCurrentID(ctx)
	if err != nil {
		return nil, err
	}
	administrator, err := s.db.Admin.UpdateOneID(id).
		SetNickname(request.Nickname).
		SetAvatar(s.storage.ExtractKeyFromURL(request.Avatar)).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	return &dashv1.UpdateAccountResponse{Admin: s.render.Admin(administrator)}, nil
}

// ChangePassword revokes every refresh session of the caller and starts a new
// one. Access tokens of other devices stay valid until they expire.
func (s *Service) ChangePassword(ctx context.Context, request *dashv1.ChangePasswordRequest) (*dashv1.ChangePasswordResponse, error) {
	id, err := s.GetCurrentID(ctx)
	if err != nil {
		return nil, err
	}
	token, err := dao.WithTx(ctx, s.db.Client, func(ctx context.Context, client *ent.Client) (*AdminToken, error) {
		administrator, err := client.Admin.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		if !secure.IsPasswordMatch(request.OldPassword, administrator.Password) {
			return nil, dashv1.AccountError_ACCOUNT_ERROR_WRONG_PASSWORD
		}
		hashed, err := secure.CryptPassword(request.NewPassword)
		if err != nil {
			return nil, err
		}
		administrator, err = administrator.Update().SetPassword(hashed).Save(ctx)
		if err != nil {
			return nil, err
		}
		if err := revokeAdminSessions(ctx, client, id); err != nil {
			return nil, err
		}
		return s.createAdminToken(ctx, client, administrator)
	})
	if err != nil {
		return nil, err
	}
	setAuthCookie(ctx, token.AccessToken, int(AuthTokenValidDuration.Seconds()))
	return &dashv1.ChangePasswordResponse{
		AccessToken:  token.AccessToken,
		RefreshToken: token.RefreshToken,
		ExpiresAt:    token.ExpiresAt,
		Permissions:  s.permissionsOf(token.Admin.Roles),
	}, nil
}
