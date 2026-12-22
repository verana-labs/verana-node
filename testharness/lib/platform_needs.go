package lib

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// Needs a journey may declare in its registry entry.
const (
	PlatformNeedCouncil    = "council"              // the keyring votes for enough council seats to pass a proposal
	PlatformNeedShortEpoch = "short-epoch"          // epoch_length is at most SHORT_EPOCH_MAX
	PlatformNeedLocal      = "local"                // NETWORK=local: local genesis keys and coins, or changes a shared network must not see
	PlatformNeedDeposit    = "registration-deposit" // vs_registration_deposit is positive, or council keys to set it
)

// PlatformStatus describes the chain and keys of a run.
type PlatformStatus struct {
	Network       string                `json:"network"`
	ChainID       string                `json:"chain_id"`
	NodeRPC       string                `json:"node_rpc"`
	NodeREST      string                `json:"node_rest"`
	HomeDir       string                `json:"home_dir"`
	Faucet        string                `json:"faucet"`
	FaucetAddress string                `json:"faucet_address"`
	FaucetBalance string                `json:"faucet_balance"`
	FaucetUvna    math.Int              `json:"-"`
	Council       PlatformCouncilStatus `json:"council"`
	EpochLength   string                `json:"epoch_length"`
	ShortEpochMax string                `json:"short_epoch_max"`
}

// PlatformPrepare checks the faucet and returns the status of the run.
func PlatformPrepare(ctx context.Context, client cosmosclient.Client) (PlatformStatus, error) {
	cfg := PlatformConfig()
	s := PlatformStatus{Network: cfg.Network, ChainID: client.Context().ChainID, NodeRPC: cfg.NodeAddress, NodeREST: cfg.NodeREST, HomeDir: cfg.HomeDir}
	faucet, addr, err := PlatformFaucet(client)
	if err != nil {
		return s, err
	}
	s.Faucet, s.FaucetAddress = faucet.Name, addr
	if s.FaucetUvna, err = BalanceOf(client, ctx, addr, "uvna"); err != nil {
		return s, err
	}
	s.FaucetBalance = Uvna(s.FaucetUvna).String()
	if !s.FaucetUvna.IsPositive() {
		return s, fmt.Errorf("faucet %s (%s) holds no uvna", faucet.Name, addr)
	}
	if s.Council, err = PlatformCouncil(ctx, client); err != nil {
		return s, err
	}
	p, err := GetTrustDepositParams(client, ctx)
	if err != nil {
		return s, err
	}
	max, err := PlatformShortEpochMax()
	if err != nil {
		return s, err
	}
	s.EpochLength, s.ShortEpochMax = p.EpochLength.String(), max.String()
	return s, nil
}

// PlatformFundSigner funds cooluser to PlatformSignerFloor when it is not the faucet: journeys sign
// with it as a funded account holding no authorization.
func PlatformFundSigner(ctx context.Context, client cosmosclient.Client) error {
	faucet, _, err := PlatformFaucet(client)
	if err != nil || faucet.Name == COOLUSER_NAME {
		return err
	}
	if err := PlatformTopUp(client, ctx, COOLUSER_NAME, math.NewInt(PlatformSignerFloor)); err != nil {
		return fmt.Errorf("fund the %s signer: %w", COOLUSER_NAME, err)
	}
	return nil
}

// PlatformUnmet returns why the chain and keyring do not meet need, or "" when they do.
func PlatformUnmet(ctx context.Context, client cosmosclient.Client, need string) string {
	switch need {
	case PlatformNeedCouncil:
		s, err := PlatformCouncil(ctx, client)
		if err != nil {
			return "council keys: " + err.Error()
		}
		if !s.Passes {
			return "council keys: " + s.String()
		}
	case PlatformNeedShortEpoch:
		p, err := GetTrustDepositParams(client, ctx)
		if err != nil {
			return "short epoch: " + err.Error()
		}
		max, err := PlatformShortEpochMax()
		if err != nil {
			return "short epoch: " + err.Error()
		}
		if p.EpochLength > max {
			return fmt.Sprintf("short epoch: epoch_length %s is above SHORT_EPOCH_MAX %s", p.EpochLength, max)
		}
	case PlatformNeedLocal:
		if !PlatformIsLocal() {
			return "a local chain: NETWORK is " + PlatformConfig().Network
		}
	case PlatformNeedDeposit:
		p, err := vstypes.NewQueryClient(client.Context()).Params(ctx, &vstypes.QueryParamsRequest{})
		if err != nil {
			return "registration deposit: " + err.Error()
		}
		if p.Params.VsRegistrationDeposit > 0 {
			return ""
		}
		if s, err := PlatformCouncil(ctx, client); err != nil || !s.Passes {
			return "council keys to set vs_registration_deposit, which is 0"
		}
	default:
		return "unknown need " + need
	}
	return ""
}

// platformWait is how long PlatformUnmet queries may take.
const platformWait = 30 * time.Second

// PlatformUnmetAll returns why needs are not met, the first unmet need first, or "".
func PlatformUnmetAll(ctx context.Context, client cosmosclient.Client, needs []string) string {
	for _, n := range needs {
		qctx, cancel := context.WithTimeout(ctx, platformWait)
		why := PlatformUnmet(qctx, client, n)
		cancel()
		if why != "" {
			return why
		}
	}
	return ""
}
