package lib

import (
	"context"
	"crypto/sha512"
	"fmt"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// Ecosystem is a controller corporation with an ecosystem on its service entry, a schema and its root accreditation.
type Ecosystem struct {
	*Corporation
	ID       uint64
	SchemaID uint64
	RootID   uint64
}

// NewEcosystem creates ecosystem name; schema adjusts the schema, a nil root skips the root accreditation,
// and msgTypes add to the delegate's authorization.
func NewEcosystem(client cosmosclient.Client, ctx context.Context, name string, schema func(*cstypes.MsgCreateCredentialSchema), root *actypes.MsgCreateRootAccreditation, msgTypes ...detypes.MsgType) (*Ecosystem, error) {
	c, err := NewCorporation(client, ctx, name, append([]detypes.MsgType{
		detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM,
		detypes.MsgType_MSG_TYPE_CREATE_CREDENTIAL_SCHEMA,
		detypes.MsgType_MSG_TYPE_CREATE_ROOT_ACCREDITATION,
	}, msgTypes...)...)
	if err != nil {
		return nil, err
	}
	e := &Ecosystem{Corporation: c}
	if e.ID, err = c.CreateEcosystem(client, ctx); err != nil {
		return nil, err
	}
	if e.SchemaID, err = c.CreateSchema(client, ctx, e.ID, schema); err != nil {
		return nil, err
	}
	if root != nil {
		root.SchemaId = e.SchemaID
		if e.RootID, err = c.CreateRoot(client, ctx, root); err != nil {
			return nil, err
		}
	}
	fmt.Printf("ecosystem %s: corporation %d, ecosystem %d, schema %d, root %d\n", name, c.ID, e.ID, e.SchemaID, e.RootID)
	return e, nil
}

// NewParticipant creates corporation name, which accepted the governance framework of ecosystem ecoID.
func NewParticipant(client cosmosclient.Client, ctx context.Context, name string, ecoID uint64, msgTypes ...detypes.MsgType) (*Corporation, error) {
	c, err := NewCorporation(client, ctx, name, append([]detypes.MsgType{
		detypes.MsgType_MSG_TYPE_ACCEPT_GOVERNANCE_FRAMEWORK_VERSION,
		detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE,
	}, msgTypes...)...)
	if err != nil {
		return nil, err
	}
	return c, c.AcceptEcosystem(client, ctx, ecoID)
}

// NewVSAccount registers a service of the corporation run by a new VS account named after name, allowed msgTypes
// within an hourly budget, and returns the service id and the account.
func (c *Corporation) NewVSAccount(client cosmosclient.Client, ctx context.Context, name string, budget sdk.Coins, msgTypes ...detypes.MsgType) (uint64, cosmosaccount.Account, string, error) {
	acct, addr, err := Account(client, ctx, Unique(name))
	if err != nil {
		return 0, acct, "", err
	}
	hour := time.Hour
	vsID, err := c.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{
		VsAccount: addr, VsAccountMsgTypes: msgTypes, VsAccountPeriod: &hour, VsAccountSpendLimit: budget,
	})
	return vsID, acct, addr, err
}

// Digest returns the SHA-384 digest of seed.
func Digest(seed string) []byte {
	h := sha512.Sum384([]byte(seed))
	return h[:]
}

// ExchangeID returns a UUID unique to this run of the harness.
func ExchangeID() string {
	n := time.Now().UnixNano()
	return fmt.Sprintf("%08x-0000-4000-8000-%012x", uint32(n>>32), uint64(n)&0xffffffffffff)
}
