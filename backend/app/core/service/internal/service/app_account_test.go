package service

import (
	"context"
	"encoding/base64"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-kratos/kratos/v2/log"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	entCrud "github.com/tx7do/go-crud/entgo"
	"github.com/tx7do/go-utils/crypto"
	"github.com/tx7do/go-utils/trans"
	conf "github.com/tx7do/kratos-bootstrap/api/gen/go/conf/v1"
	"github.com/tx7do/kratos-bootstrap/bootstrap"
	_ "github.com/xiaoqidun/entps"
	"google.golang.org/protobuf/types/known/durationpb"

	auth "go-wind-cms/api/gen/go/authentication/service/v1"
	identity "go-wind-cms/api/gen/go/identity/service/v1"
	"go-wind-cms/app/core/service/internal/data"
	"go-wind-cms/app/core/service/internal/data/client"
	"go-wind-cms/app/core/service/internal/data/ent"
	"go-wind-cms/app/core/service/internal/data/ent/enttest"
	"go-wind-cms/app/core/service/internal/data/ent/permission"
	"go-wind-cms/app/core/service/internal/data/ent/role"
	"go-wind-cms/pkg/constants"
	appViewer "go-wind-cms/pkg/entgo/viewer"
)

// Exercise the real credential, RBAC and token stores without a tenant or a running CMS.
func TestAppAccountWithoutTenant(t *testing.T) {
	ctx := appViewer.NewSystemViewerContext(context.Background())
	drv, err := entCrud.CreateDriver("sqlite3", "file:"+t.Name()+"?mode=memory&cache=shared&_fk=1&_time_format=sqlite", false, false)
	require.NoError(t, err)
	db := enttest.NewClient(t, enttest.WithOptions(ent.Driver(drv)))
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	client.ApplyTimeDefaultHooks(db)
	store := entCrud.NewEntClient(db, drv)
	b := bootstrap.NewContextWithParam(ctx, &conf.AppInfo{}, &conf.Bootstrap{}, log.DefaultLogger)
	rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() { require.NoError(t, rdb.Close()) })
	ur := data.NewUserRoleRepo(b, store)
	users := data.NewUserRepo(b, store, ur, data.NewUserOrgUnitRepo(b, store), data.NewUserPositionRepo(b, store), nil)
	creds := data.NewUserCredentialRepo(b, store, data.NewPasswordCrypto(), nil)
	rp := data.NewRolePermissionRepo(b, store)
	perms := data.NewPermissionRepo(b, store, nil, nil, rp)
	roles := data.NewRoleRepo(b, store, rp, perms, data.NewRoleMetadataRepo(b, store), ur)
	options := func(key string) *auth.AuthenticatorOption_Auth {
		return &auth.AuthenticatorOption_Auth{Method: "HS256", Key: key, AccessTokenExpires: durationpb.New(time.Minute), RefreshTokenExpires: durationpb.New(time.Hour)}
	}
	tokens := data.NewAuthenticator(b, &auth.AuthenticatorOption{Admin: options("test-admin"), App: options("test-app")}, data.NewUserTokenCache(b, rdb))
	svc := NewAuthenticationService(b, tokens, creds, users, roles, nil, perms, rdb, nil, data.NewLoginPolicyRepo(b, store), nil)

	// Existing platform admin and its grants must be unchanged by a new or repeated seed.
	admin := db.Role.Create().SetTenantID(0).SetName("Admin").SetCode(constants.PlatformAdminRoleCode).SetType(role.TypeSystem).SaveX(ctx)
	backend := db.Permission.Create().SetName("Backend").SetCode(constants.SystemAccessBackendPermissionCode).SaveX(ctx)
	db.RolePermission.Create().SetRoleID(admin.ID).SetPermissionID(backend.ID).SaveX(ctx)
	require.NoError(t, roles.EnsureAppAccess(ctx))
	require.NoError(t, roles.EnsureAppAccess(ctx))
	require.Equal(t, 2, db.Role.Query().CountX(ctx))
	require.Equal(t, 2, db.RolePermission.Query().CountX(ctx))
	require.Zero(t, db.Tenant.Query().CountX(ctx))

	const password = "sample-login"
	encrypted, err := crypto.AesEncrypt([]byte(password), crypto.DefaultAESKey, nil)
	require.NoError(t, err)
	register := func(name string) (*auth.RegisterUserResponse, error) {
		return svc.RegisterUser(ctx, &auth.RegisterUserRequest{Username: name, Password: password, TenantCode: "ignored"})
	}
	login := func(name string, kind auth.ClientType, code string) (*auth.LoginResponse, error) {
		return svc.Login(ctx, &auth.LoginRequest{Identifier: &auth.LoginRequest_Username{Username: name},
			GrantType: auth.GrantType_password, Password: trans.Ptr(base64.StdEncoding.EncodeToString(encrypted)),
			TenantCode: &code, ClientType: &kind})
	}
	account, err := register("mobile")
	require.NoError(t, err)
	require.NotZero(t, account.UserId)
	require.Equal(t, int64(0), *db.User.GetX(ctx, account.UserId).TenantID)
	require.Equal(t, int64(0), *db.UserCredential.Query().OnlyX(ctx).TenantID)
	_, err = register("mobile")
	require.Error(t, err)
	require.Equal(t, 1, db.User.Query().CountX(ctx))
	require.Equal(t, 1, db.UserCredential.Query().CountX(ctx))
	require.Equal(t, 1, db.UserRole.Query().CountX(ctx))
	session, err := login("mobile", auth.ClientType_app, "ignored")
	require.NoError(t, err)
	require.NotEmpty(t, session.AccessToken)
	_, err = login("mobile", auth.ClientType_admin, "")
	require.True(t, auth.IsForbidden(err), "%v", err)

	// Backend users keep the ordinary RBAC path; they don't inherit App access.
	operator, err := users.Create(ctx, &identity.CreateUserRequest{Data: &identity.User{
		TenantId: trans.Ptr(int64(0)), Username: trans.Ptr("operator"), RoleId: &admin.ID, Status: identity.User_NORMAL.Enum(),
	}})
	require.NoError(t, err)
	require.NoError(t, creds.Create(ctx, &auth.CreateUserCredentialRequest{Data: &auth.UserCredential{
		UserId: operator.Id, TenantId: operator.TenantId, Identifier: operator.Username,
		IdentityType: auth.UserCredential_USERNAME.Enum(), CredentialType: auth.UserCredential_PASSWORD_HASH.Enum(),
		Credential: trans.Ptr(password), Status: auth.UserCredential_ENABLED.Enum(),
	}}))
	_, err = login("operator", auth.ClientType_admin, "")
	require.NoError(t, err)
	_, err = login("operator", auth.ClientType_app, "")
	require.True(t, auth.IsForbidden(err), "%v", err)

	// A tenant-only username must never be resolved by the App fallback.
	tenantID := int64(37)
	require.NoError(t, creds.Create(ctx, &auth.CreateUserCredentialRequest{Data: &auth.UserCredential{
		UserId: operator.Id, TenantId: &tenantID, Identifier: trans.Ptr("tenant_only"),
		IdentityType: auth.UserCredential_USERNAME.Enum(), CredentialType: auth.UserCredential_PASSWORD_HASH.Enum(),
		Credential: trans.Ptr(password), Status: auth.UserCredential_ENABLED.Enum(),
	}}))
	for _, code := range []string{"", "other"} {
		_, err = login("tenant_only", auth.ClientType_app, code)
		require.True(t, auth.IsInvalidPassword(err), "%v", err)
	}

	t.Setenv("OIDC_DEFAULT_ROLE_CODE", constants.PlatformAdminRoleCode)
	oidcID, err := svc.oidcProvisionUser(ctx, "test", &oidcUserInfo{Sub: "mobile_oidc", Email: "mobile@example.org"}, auth.ClientType_app)
	require.NoError(t, err)
	codes, err := roles.AppLoginRoles(ctx, oidcID)
	require.NoError(t, err)
	require.Equal(t, []string{constants.AppUserRoleCode}, codes)
	require.NoError(t, roles.EnsureAppAccess(ctx))

	appRole := db.Role.Query().Where(role.CodeEQ(constants.AppUserRoleCode)).OnlyX(ctx)
	appRole.Update().SetStatus(role.StatusOff).ExecX(ctx)
	require.NoError(t, roles.EnsureAppAccess(ctx))
	_, err = register("disabled")
	require.True(t, auth.IsServiceUnavailable(err))
	_, err = login("mobile", auth.ClientType_app, "")
	require.True(t, auth.IsForbidden(err))
	appRole.Update().SetStatus(role.StatusOn).ExecX(ctx)
	db.RolePermission.Create().SetRoleID(appRole.ID).SetPermissionID(backend.ID).SaveX(ctx)
	_, err = register("badrole")
	require.True(t, auth.IsServiceUnavailable(err))
	require.Equal(t, 3, db.User.Query().CountX(ctx))
	require.Equal(t, 1, db.Permission.Query().Where(permission.CodeEQ(constants.SystemAccessAppPermissionCode)).CountX(ctx))
}
