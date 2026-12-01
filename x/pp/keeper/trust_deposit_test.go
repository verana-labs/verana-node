package keeper_test

import (
	"testing"
	"time"

	errorsmod "cosmossdk.io/errors"
	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	"github.com/verana-labs/verana-node/x/pp/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// TestOnboardingTrustDepositEscrow: an onboarding deposit is escrowed with the
// fees, refunded on cancellation and spent to the pool at validation, together
// with the validator's matching deposit, which a barred validator cannot add.
func TestOnboardingTrustDepositEscrow(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, _, tdKeeper, bankKeeper := setupMsgServerWithTrustDeposit(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx).WithBlockTime(time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC))
	ctx = sdkCtx
	now := sdkCtx.BlockTime()
	past, future := now.Add(-time.Hour), now.AddDate(1, 0, 0)
	rate := sdkmath.LegacyMustNewDecFromStr("0.2")
	tdKeeper.Rate = &rate

	applicant := sdk.AccAddress([]byte("escrow_applicant___")).String()
	validator := sdk.AccAddress([]byte("escrow_validator___")).String()
	eco := trkKeeper.CreateMockEcosystem(validator, "did:example:escrow-eco")
	csKeeper.UpdateMockCredentialSchema(1, eco,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	validatorCorpID := trkKeeper.RegisterCorp(validator)
	trkKeeper.RegisterCorp(applicant)
	validatorID, err := k.CreateParticipant(sdkCtx, types.Participant{
		SchemaId: 1, Role: types.ParticipantRole_ISSUER_GRANTOR, Did: "did:example:escrow-validator",
		CorporationId: validatorCorpID, Created: &now, Modified: &now,
		OpState: types.OnboardingState_VALIDATED, EffectiveFrom: &past,
		ValidationFees: 1000,
	})
	require.NoError(t, err)

	uvna := func(n int64) sdk.Coins { return sdk.NewCoins(sdk.NewInt64Coin(types.BondDenom, n)) }
	start := func(did string) uint64 {
		resp, err := ms.StartParticipantOP(ctx, &types.MsgStartParticipantOP{
			Corporation: applicant, Signer: applicant, Role: types.ParticipantRole_ISSUER,
			ValidatorParticipantId: validatorID, Did: did,
		})
		require.NoError(t, err)
		return resp.ParticipantId
	}
	validate := func(id uint64) error {
		_, err := ms.SetParticipantOPToValidated(ctx, &types.MsgSetParticipantOPToValidated{
			Corporation: validator, Signer: validator, Id: id,
			EffectiveUntil: &future, OpSummaryDigest: "sha384-validDigest",
		})
		return err
	}
	applicantAddr, validatorAddr := sdk.MustAccAddressFromBech32(applicant), sdk.MustAccAddressFromBech32(validator)

	t.Run("start escrows the deposit and cancellation refunds it", func(t *testing.T) {
		sends, outflows := len(bankKeeper.ModuleSends), len(bankKeeper.ModuleOutflows)
		id := start("did:example:escrow-a")
		require.Contains(t, bankKeeper.ModuleSends[sends:], keepertest.ModuleSend{From: applicantAddr, Module: types.ModuleName, Coins: uvna(200)})
		require.NotContains(t, bankKeeper.ModuleSends[sends:], keepertest.ModuleSend{From: applicantAddr, Module: dstypes.ModuleName, Coins: uvna(200)})

		_, err := ms.CancelParticipantOPLastRequest(ctx, &types.MsgCancelParticipantOPLastRequest{Corporation: applicant, Signer: applicant, Id: id})
		require.NoError(t, err)
		require.Contains(t, bankKeeper.ModuleOutflows[outflows:], keepertest.ModuleOutflow{Module: types.ModuleName, To: applicantAddr, Coins: uvna(200)})
	})

	t.Run("validation spends the escrow and the validator's deposit, renewal escrows again", func(t *testing.T) {
		id := start("did:example:escrow-b")
		sends, outflows := len(bankKeeper.ModuleSends), len(bankKeeper.ModuleOutflows)
		require.NoError(t, validate(id))
		require.Contains(t, bankKeeper.ModuleOutflows[outflows:], keepertest.ModuleOutflow{Module: types.ModuleName, ToModule: dstypes.ModuleName, Coins: uvna(200)})
		require.Equal(t, []keepertest.ModuleSend{{From: validatorAddr, Module: dstypes.ModuleName, Coins: uvna(200)}}, bankKeeper.ModuleSends[sends:])
		p, err := k.GetParticipantByID(sdkCtx, id)
		require.NoError(t, err)
		require.Equal(t, uint64(200), p.OpValidatorDeposit)
		require.Zero(t, p.OpCurrentDeposit)

		sends = len(bankKeeper.ModuleSends)
		_, err = ms.RenewParticipantOP(ctx, &types.MsgRenewParticipantOP{Corporation: applicant, Signer: applicant, Id: id})
		require.NoError(t, err)
		require.Contains(t, bankKeeper.ModuleSends[sends:], keepertest.ModuleSend{From: applicantAddr, Module: types.ModuleName, Coins: uvna(200)})
	})

	t.Run("a barred validator cannot add its deposit", func(t *testing.T) {
		id := start("did:example:escrow-c")
		tdKeeper.BarredCorps = map[uint64]bool{validatorCorpID: true}
		requireCode(t, validate(id), tdtypes.ErrBarred)
		tdKeeper.BarredCorps = nil
	})
}

// requireCode checks that err reaches the client with want's codespace and code.
func requireCode(t *testing.T, err error, want *errorsmod.Error) {
	t.Helper()
	codespace, code, _ := errorsmod.ABCIInfo(err, false)
	require.Equal(t, want.Codespace(), codespace, err)
	require.Equal(t, want.ABCICode(), code, err)
}
