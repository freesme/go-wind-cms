package service

import (
	"context"
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tx7do/go-utils/crypto"
	"google.golang.org/grpc"

	auth "go-wind-cms/api/gen/go/authentication/service/v1"
)

type mobileAuthClient struct {
	auth.AuthenticationServiceClient
	registration *auth.RegisterUserRequest
	login        *auth.LoginRequest
}

func (c *mobileAuthClient) RegisterUser(_ context.Context, in *auth.RegisterUserRequest, _ ...grpc.CallOption) (*auth.RegisterUserResponse, error) {
	c.registration = in
	return &auth.RegisterUserResponse{UserId: 1}, nil
}

func (c *mobileAuthClient) Login(_ context.Context, in *auth.LoginRequest, _ ...grpc.CallOption) (*auth.LoginResponse, error) {
	c.login = in
	return &auth.LoginResponse{}, nil
}

func TestAppAuthIgnoresTenantAndClientType(t *testing.T) {
	core := &mobileAuthClient{}
	svc := AuthenticationService{authenticationServiceClient: core}
	ctx := context.Background() // no HTTP Host or tenant resolver
	ciphertext, err := crypto.AesEncrypt([]byte("example-password"), crypto.DefaultAESKey, nil)
	require.NoError(t, err)
	password := base64.StdEncoding.EncodeToString(ciphertext)
	code := "not-a-tenant"
	_, err = svc.Register(ctx, &auth.RegisterUserRequest{
		Username: "mobile", Password: password, TenantCode: code, ClientType: auth.ClientType_admin.Enum(),
	})
	require.NoError(t, err)
	require.Empty(t, core.registration.TenantCode)
	require.Equal(t, auth.ClientType_app, core.registration.GetClientType())
	require.Equal(t, "example-password", core.registration.Password)
	_, err = svc.Login(ctx, &auth.LoginRequest{
		GrantType: auth.GrantType_password, Identifier: &auth.LoginRequest_Username{Username: "mobile"},
		Password: &password, TenantCode: &code, ClientType: auth.ClientType_admin.Enum(),
	})
	require.NoError(t, err)
	require.Nil(t, core.login.TenantCode)
	require.Equal(t, auth.ClientType_app, core.login.GetClientType())
	require.Equal(t, password, core.login.GetPassword())
}
