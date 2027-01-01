package journeys

import (
	"context"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	gogoproto "github.com/cosmos/gogoproto/proto"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
)

func init() {
	Register(Journey{ID: 1007, Area: "qry", Name: "Queries: Get Digest", Run: RunQryDigestJourney})
}

// RunQryDigestJourney covers Get Digest [MOD-DI-QRY-1] over REST and gRPC: the base64 digest parameter, the entry
// of a stored, a revoked and an expiring digest, not found, an empty or malformed digest.
func RunQryDigestJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	diQ := ditypes.NewQueryClient(client.Context())
	co, err := lib.NewCorporation(client, ctx, lib.Unique("qdi"), detypes.MsgType_MSG_TYPE_STORE_DIGEST, detypes.MsgType_MSG_TYPE_REVOKE_DIGEST)
	if err != nil {
		return err
	}
	store := func(d []byte, expires *time.Time) error {
		_, err := co.Send(client, ctx, &ditypes.MsgStoreDigest{Corporation: co.Policy, Signer: co.DelegateAddr, Digest: d, VsId: co.VsID, Expires: expires})
		return err
	}
	get := func(param string) *lib.QryResponse {
		r, err := lib.QryGet(ctx, "/di/v1/get", lib.QryParams("digest", param))
		if err != nil {
			c.Check("REST query answered", false, err)
		}
		return r
	}
	b64 := base64.StdEncoding.EncodeToString

	// A sha384 digest whose base64 form holds '+' or '/', with an expiry.
	var d384 []byte
	for i := 0; ; i++ {
		d384 = lib.Digest(lib.Unique(fmt.Sprintf("qdi-%d", i)))
		if s := b64(d384); strings.ContainsAny(s, "+/") {
			break
		}
	}
	expires := lib.ChainNow(client, ctx).Add(time.Hour).Truncate(time.Second)
	if err := store(d384, &expires); err != nil {
		return err
	}
	h := sha512.Sum512([]byte(lib.Unique("qdi-512")))
	d512 := h[:]
	if err := store(d512, nil); err != nil {
		return err
	}
	after, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}

	r := get(b64(d384))
	c.Check("Get Digest: 200 JSON", r.OK(), r)
	err = lib.QrySameAsGRPC(client, ctx, r, func(ctx context.Context) (gogoproto.Message, error) {
		return diQ.GetDigest(ctx, &ditypes.QueryGetDigestRequest{Digest: d384})
	})
	c.Check("Get Digest: REST equals gRPC", err == nil, err)
	kinds := map[string]string{"digest.digest": "str", "digest.vs_id": "u64", "digest.schema_id": "u64", "digest.created": "time", "digest.revoked": "time?",
		"digest.expires": "time?"}
	c.Check("Get Digest: field encodings", len(lib.QryKinds(r.JSON, kinds)) == 0, lib.QryKinds(r.JSON, kinds))
	c.Check("Get Digest: snake_case keys", len(lib.QryNonSnake(r.JSON)) == 0, lib.QryNonSnake(r.JSON))
	c.Check("Get Digest: the digest returned in base64", r.Str("digest.digest") == b64(d384), r.Str("digest.digest"), " != ", b64(d384))
	c.Check("Get Digest: anchored under the service, no schema (a notarization)", r.U64("digest.vs_id") == co.VsID && r.U64("digest.schema_id") == 0, r)
	c.Check("Get Digest: created, not revoked, its expiry", !lib.QryTime(r.At("digest.created")).After(after) && r.At("digest.revoked") == nil &&
		lib.QryTime(r.At("digest.expires")).Equal(expires), r)
	r = get(base64.URLEncoding.EncodeToString(d384))
	c.Check("Get Digest: the URL-safe base64 form resolves the same entry", r.OK() && r.Str("digest.digest") == b64(d384), r)
	r = get(b64(d512))
	c.Check("Get Digest: a sha512 digest, no expiry", r.OK() && r.Str("digest.digest") == b64(d512) && r.At("digest.expires") == nil, r)

	// Revocation shows on the entry.
	_, err = co.Send(client, ctx, &ditypes.MsgRevokeDigest{Corporation: co.Policy, Signer: co.DelegateAddr, Digest: d512})
	c.Check("revoke the sha512 digest", err == nil, err)
	r = get(b64(d512))
	revoked := lib.QryTime(r.At("digest.revoked"))
	c.Check("Get Digest: revoked set, the entry kept", r.OK() && !revoked.IsZero() && !revoked.Before(lib.QryTime(r.At("digest.created"))), r)

	// An expired digest is gone [MOD-DI-QRY-1-3].
	short := lib.Digest(lib.Unique("qdi-short"))
	soon := lib.BlockTimeIn(client, ctx, 12*time.Second).Truncate(time.Second)
	if err := store(short, &soon); err != nil {
		return err
	}
	c.Check("Get Digest before its expiry", get(b64(short)).OK())
	if err := lib.WaitForBlockTime(client, ctx, soon.Add(time.Second)); err != nil {
		return err
	}
	r = get(b64(short))
	c.Check("Get Digest after its expiry: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)

	// Not found and invalid digests [MOD-DI-QRY-1-2].
	r = get(b64(lib.Digest(lib.Unique("qdi-none"))))
	c.Check("Get Digest of an unknown digest: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	_, err = diQ.GetDigest(ctx, &ditypes.QueryGetDigestRequest{Digest: lib.Digest(lib.Unique("qdi-none"))})
	c.Check("Get Digest not found: gRPC NotFound", qryCode(err) == codes.NotFound, err)
	r, _ = lib.QryGet(ctx, "/di/v1/get", nil)
	c.Check("Get Digest without digest: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	r = get("")
	c.Check("Get Digest with an empty digest: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	_, err = diQ.GetDigest(ctx, &ditypes.QueryGetDigestRequest{})
	c.Check("Get Digest empty: gRPC InvalidArgument", qryCode(err) == codes.InvalidArgument, err)
	r = get("not base64!")
	c.Check("Get Digest with a digest that is not base64: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	r = get(b64([]byte("short")))
	c.Check("Get Digest of a digest of another size: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	return c.Err()
}
