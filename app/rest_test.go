package app_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"cosmossdk.io/log/v2"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/codec"
	"github.com/cosmos/cosmos-sdk/server/api"
	"github.com/cosmos/cosmos-sdk/server/config"
	grpctypes "github.com/cosmos/cosmos-sdk/types/grpc"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// restCS knows schema 1 and records the block height each call asked for.
type restCS struct {
	cstypes.UnimplementedQueryServer
	height string
}

func (s *restCS) RenderJsonSchema(ctx context.Context, req *cstypes.QueryRenderJsonSchemaRequest) (*cstypes.QueryRenderJsonSchemaResponse, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	s.height = strings.Join(md.Get(grpctypes.GRPCBlockHeightHeader), ",")
	if req.Id != 1 {
		return nil, status.Error(codes.NotFound, "credential schema not found")
	}
	if s.height != "" {
		_ = grpc.SetHeader(ctx, metadata.Pairs(grpctypes.GRPCBlockHeightHeader, s.height))
	}
	return &cstypes.QueryRenderJsonSchemaResponse{Schema: `{"type":"object"}`}, nil
}

func (s *restCS) GetCredentialSchema(_ context.Context, req *cstypes.QueryGetCredentialSchemaRequest) (*cstypes.QueryGetCredentialSchemaResponse, error) {
	return &cstypes.QueryGetCredentialSchemaResponse{Schema: cstypes.CredentialSchema{Id: req.Id}}, nil
}

// restXR records the request of each call.
type restXR struct {
	xrtypes.UnimplementedQueryServer
	req string
}

func (s *restXR) GetExchangeRate(_ context.Context, req *xrtypes.QueryGetExchangeRateRequest) (*xrtypes.QueryGetExchangeRateResponse, error) {
	s.req = strings.TrimSpace(req.String())
	return &xrtypes.QueryGetExchangeRateResponse{}, nil
}

// newRESTRouter serves the app's REST routes, with cs and xr queries answered by fakes.
func newRESTRouter(t *testing.T, cs cstypes.QueryServer, xr xrtypes.QueryServer) http.Handler {
	t.Helper()
	a := newTestApp(t)
	cdc := codec.NewProtoCodec(a.InterfaceRegistry()).GRPCCodec()

	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer(grpc.ForceServerCodec(cdc))
	cstypes.RegisterQueryServer(srv, cs)
	xrtypes.RegisterQueryServer(srv, xr)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.ForceCodec(cdc)))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	clientCtx := client.Context{}.WithInterfaceRegistry(a.InterfaceRegistry()).WithCodec(a.AppCodec()).WithGRPCClient(conn)
	apiSvr := api.New(clientCtx, log.NewNopLogger(), nil)
	a.RegisterAPIRoutes(apiSvr, config.APIConfig{})
	apiSvr.Router.PathPrefix("/").Handler(apiSvr.GRPCGatewayRouter)
	return apiSvr.Router
}

func restGet(router http.Handler, path, height string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if height != "" {
		req.Header.Set(grpctypes.GRPCBlockHeightHeader, height)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestRenderJsonSchemaRoute_JSONErrors(t *testing.T) {
	router := newRESTRouter(t, &restCS{}, &restXR{})
	for path, want := range map[string]struct {
		status int
		code   codes.Code
	}{
		"/cs/v1/js/999": {http.StatusNotFound, codes.NotFound},
		"/cs/v1/js/x":   {http.StatusBadRequest, codes.InvalidArgument},
	} {
		rec := restGet(router, path, "")
		require.Equal(t, want.status, rec.Code, path)
		require.Equal(t, "application/json", rec.Header().Get("Content-Type"), path)
		var body struct {
			Code    codes.Code `json:"code"`
			Message string     `json:"message"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), "%s: %s", path, rec.Body)
		require.Equal(t, want.code, body.Code, path)
		require.NotEmpty(t, body.Message, path)
	}
}

func TestRenderJsonSchemaRoute_BlockHeightHeader(t *testing.T) {
	cs := &restCS{}
	router := newRESTRouter(t, cs, &restXR{})

	rec := restGet(router, "/cs/v1/js/1", "5")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "5", cs.height)
	require.Equal(t, "5", rec.Header().Get(grpctypes.GRPCBlockHeightHeader))
	require.Equal(t, "application/schema+json", rec.Header().Get("Content-Type"))
	require.Equal(t, `{"type":"object"}`, rec.Body.String())

	rec = restGet(router, "/cs/v1/js/1", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Empty(t, cs.height)
}

func TestGetCredentialSchemaRoute_IdQueryParameter(t *testing.T) {
	router := newRESTRouter(t, &restCS{}, &restXR{})
	for _, path := range []string{"/cs/v1/get?id=7", "/cs/v1/get/7"} {
		rec := restGet(router, path, "")
		require.Equal(t, http.StatusOK, rec.Code, "%s: %s", path, rec.Body)
		var body struct {
			Schema struct {
				Id string `json:"id"`
			} `json:"schema"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), path)
		require.Equal(t, "7", body.Schema.Id, path)
	}
}

func TestGetExchangeRateRoute_BooleanState(t *testing.T) {
	xr := &restXR{}
	router := newRESTRouter(t, &restCS{}, xr)
	for query, want := range map[string]string{
		"id=1&state=true":  "id:1 state:true",
		"id=1&state=false": "id:1 state:false",
		"id=1":             "id:1",
	} {
		rec := restGet(router, "/xr/v1/get?"+query, "")
		require.Equal(t, http.StatusOK, rec.Code, "%s: %s", query, rec.Body)
		require.Equal(t, want, xr.req, query)
	}
	rec := restGet(router, "/xr/v1/get?id=1&state=enabled", "")
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
}
