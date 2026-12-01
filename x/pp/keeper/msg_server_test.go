package keeper_test

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	errorsmod "cosmossdk.io/errors"
	"github.com/google/uuid"

	sdk "github.com/cosmos/cosmos-sdk/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"

	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/pp/keeper"
	"github.com/verana-labs/verana-node/x/pp/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func setupMsgServer(t testing.TB) (keeper.Keeper, types.MsgServer, *keepertest.MockCredentialSchemaKeeper, *keepertest.MockParticipantEcosystemKeeper, context.Context) {
	k, csKeeper, trkKeeper, _, ctx, _ := keepertest.ParticipantKeeper(t)
	return k, keeper.NewMsgServerImpl(k), csKeeper, trkKeeper, ctx
}

func setupMsgServerWithDelegation(t testing.TB) (keeper.Keeper, types.MsgServer, *keepertest.MockCredentialSchemaKeeper, *keepertest.MockParticipantEcosystemKeeper, context.Context, *keepertest.MockDelegationKeeper) {
	k, csKeeper, trkKeeper, _, ctx, delKeeper := keepertest.ParticipantKeeper(t)
	return k, keeper.NewMsgServerImpl(k), csKeeper, trkKeeper, ctx, delKeeper
}

func setupMsgServerWithTrustDeposit(t testing.TB) (keeper.Keeper, types.MsgServer, *keepertest.MockCredentialSchemaKeeper, *keepertest.MockParticipantEcosystemKeeper, context.Context, *keepertest.MockDelegationKeeper, *keepertest.MockTrustDepositKeeper, *keepertest.MockBankKeeper) {
	k, csKeeper, trkKeeper, _, ctx, delKeeper, tdKeeper, bankKeeper := keepertest.ParticipantKeeperWithTrustDeposit(t)
	return k, keeper.NewMsgServerImpl(k), csKeeper, trkKeeper, ctx, delKeeper, tdKeeper, bankKeeper
}

func TestMsgServer(t *testing.T) {
	k, ms, _, _, ctx := setupMsgServer(t)
	require.NotNil(t, ms)
	require.NotNil(t, ctx)
	require.NotEmpty(t, k)
}

// Test for StartParticipantOP
func TestStartParticipantVP(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx := setupMsgServer(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	// Set specific block time for consistent testing
	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	creator := sdk.AccAddress([]byte("test_creator")).String()
	creator2 := sdk.AccAddress([]byte("test_creator_two")).String()
	creator3 := sdk.AccAddress([]byte("test_creator_thr")).String()
	creator4 := sdk.AccAddress([]byte("test_creator_fou")).String()
	validDid := "did:example:123456789abcdefghi"

	// First create a trust registry for our credential schema
	trID := trkKeeper.CreateMockEcosystem(creator, validDid)

	// Create mock credential schema with specific participant management modes
	csKeeper.UpdateMockCredentialSchema(1, trID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	// Create validator participant (ISSUER_GRANTOR)
	now := sdkCtx.BlockTime()

	pastTime := now.Add(-1 * time.Hour) // Set effective_from to past relative to block time to make it ACTIVE
	// This should be VALIDATED as it's a prerequisite
	validatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(creator),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED, // validator must be validated
		EffectiveFrom: &pastTime,                       // Required for ACTIVE state
	}

	validatorParticipantID, err := k.CreateParticipant(sdkCtx, validatorParticipant)
	require.NoError(t, err)

	// Create another validator participant (VERIFIER_GRANTOR with different country)
	verifierGrantorParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_VERIFIER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(creator),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime, // Required for ACTIVE state
	}
	verifierGrantorParticipantID, err := k.CreateParticipant(sdkCtx, verifierGrantorParticipant)
	require.NoError(t, err)

	// Create a validator participant without country (for testing optional country)
	validatorParticipantNoCountry := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(creator),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime, // Required for ACTIVE state
	}
	validatorParticipantNoCountryID, err := k.CreateParticipant(sdkCtx, validatorParticipantNoCountry)
	require.NoError(t, err)

	testCases := []struct {
		name                     string
		msg                      *types.MsgStartParticipantOP
		err                      string
		checkFees                bool
		expectedValidationFees   uint64
		expectedIssuanceFees     uint64
		expectedVerificationFees uint64
	}{
		{
			name: "Valid ISSUER Participant Request",
			msg: &types.MsgStartParticipantOP{
				Corporation:            creator,
				Signer:                 creator,
				Role:                   types.ParticipantRole_ISSUER,
				ValidatorParticipantId: validatorParticipantID,
				Did:                    validDid,
			},
			err:       "",
			checkFees: false,
		},
		{
			name: "Valid ISSUER Participant Request with optional fees",
			msg: &types.MsgStartParticipantOP{
				Corporation:            creator2,
				Signer:                 creator2,
				Role:                   types.ParticipantRole_ISSUER,
				ValidatorParticipantId: validatorParticipantID,
				Did:                    "did:example:start-fees-optional",
				ValidationFees:         &types.OptionalUInt64{Value: 100},
				IssuanceFees:           &types.OptionalUInt64{Value: 50},
				VerificationFees:       &types.OptionalUInt64{Value: 25},
			},
			err:                      "",
			checkFees:                true,
			expectedValidationFees:   100,
			expectedIssuanceFees:     50,
			expectedVerificationFees: 25,
		},
		{
			name: "Valid ISSUER Participant Request with partial fees",
			msg: &types.MsgStartParticipantOP{
				Corporation:            creator3,
				Signer:                 creator3,
				Role:                   types.ParticipantRole_ISSUER,
				ValidatorParticipantId: validatorParticipantID,
				Did:                    "did:example:start-fees-partial",
				ValidationFees:         &types.OptionalUInt64{Value: 75},
			},
			err:                      "",
			checkFees:                true,
			expectedValidationFees:   75,
			expectedIssuanceFees:     0,
			expectedVerificationFees: 0,
		},
		{
			name: "Valid ISSUER Participant Request with zero fees",
			msg: &types.MsgStartParticipantOP{
				Corporation:            creator4,
				Signer:                 creator4,
				Role:                   types.ParticipantRole_ISSUER,
				ValidatorParticipantId: validatorParticipantID,
				Did:                    "did:example:start-fees-zero",
				ValidationFees:         &types.OptionalUInt64{Value: 0},
				IssuanceFees:           &types.OptionalUInt64{Value: 0},
				VerificationFees:       &types.OptionalUInt64{Value: 0},
			},
			err:                      "",
			checkFees:                true,
			expectedValidationFees:   0,
			expectedIssuanceFees:     0,
			expectedVerificationFees: 0,
		},
		{
			name: "Valid ISSUER Participant Request without country on validator",
			msg: &types.MsgStartParticipantOP{
				Corporation:            creator,
				Signer:                 creator,
				Role:                   types.ParticipantRole_ISSUER,
				ValidatorParticipantId: validatorParticipantNoCountryID,
				Did:                    validDid,
			},
			err:       "",
			checkFees: false,
		},
		{
			name: "Non-existent Validator Participant",
			msg: &types.MsgStartParticipantOP{
				Corporation:            creator,
				Signer:                 creator,
				Role:                   types.ParticipantRole_ISSUER,
				ValidatorParticipantId: 999,
				Did:                    validDid,
			},
			err:       "validator participant not found",
			checkFees: false,
		},
		{
			name: "Invalid Participant Type Combination - ISSUER with wrong validator",
			msg: &types.MsgStartParticipantOP{
				Corporation:            creator,
				Signer:                 creator,
				Role:                   types.ParticipantRole_ISSUER,
				ValidatorParticipantId: verifierGrantorParticipantID, // Wrong validator type
				Did:                    validDid,
			},
			err:       "issuer participant requires ISSUER_GRANTOR validator",
			checkFees: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := ms.StartParticipantOP(ctx, tc.msg)
			if tc.err != "" {
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.err)
				require.Nil(t, resp)
			} else {
				require.NoError(t, err)
				require.NotNil(t, resp)
				require.Greater(t, resp.ParticipantId, uint64(0))

				// Verify created participant
				participant, err := k.GetParticipantByID(sdkCtx, resp.ParticipantId)
				require.NoError(t, err)
				require.Equal(t, tc.msg.Role, participant.Role)
				require.NotZero(t, participant.CorporationId)
				require.Equal(t, tc.msg.ValidatorParticipantId, participant.ValidatorParticipantId)
				require.Equal(t, types.OnboardingState_PENDING, participant.OpState)
				require.NotNil(t, participant.Created)
				require.NotNil(t, participant.Modified)
				require.NotNil(t, participant.OpLastStateChange)

				// Verify requested fees if provided
				if tc.checkFees {
					require.Equal(t, tc.expectedValidationFees, participant.ValidationFees, "Validation fees should match requested value")
					require.Equal(t, tc.expectedIssuanceFees, participant.IssuanceFees, "Issuance fees should match requested value")
					require.Equal(t, tc.expectedVerificationFees, participant.VerificationFees, "Verification fees should match requested value")
				} else {
					// If fees were not provided, they should be 0
					require.Equal(t, uint64(0), participant.ValidationFees, "Validation fees should be 0 when not provided")
					require.Equal(t, uint64(0), participant.IssuanceFees, "Issuance fees should be 0 when not provided")
					require.Equal(t, uint64(0), participant.VerificationFees, "Verification fees should be 0 when not provided")
				}
			}
		})
	}
}

func TestRenewParticipantVP(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx := setupMsgServer(t)
	_ = trkKeeper
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	// Set specific block time for consistent testing
	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	creator := sdk.AccAddress([]byte("test_creator")).String()

	// Create mock credential schema
	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	// Create validator participant
	now := sdkCtx.BlockTime()

	pastTime := now.Add(-1 * time.Hour) // Set effective_from to past relative to block time to make it ACTIVE
	validatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          3, // ISSUER_GRANTOR
		CorporationId: trkKeeper.RegisterCorp(creator),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime, // Required for ACTIVE state
	}

	validatorParticipantID, err := k.CreateParticipant(sdkCtx, validatorParticipant)

	require.NoError(t, err)

	// Create applicant participant
	applicantParticipant := types.Participant{
		SchemaId:               1,
		Role:                   1, // ISSUER
		CorporationId:          trkKeeper.RegisterCorp(creator),
		Created:                &now,
		Adjusted:               &now,
		Modified:               &now,
		ValidatorParticipantId: validatorParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		EffectiveFrom:          &pastTime,
	}
	applicantParticipantID, err := k.CreateParticipant(sdk.UnwrapSDKContext(ctx), applicantParticipant)
	require.NoError(t, err)

	testCases := []struct {
		name string
		msg  *types.MsgRenewParticipantOP
		err  string
	}{
		{
			name: "Non-existent Participant",
			msg: &types.MsgRenewParticipantOP{
				Corporation: creator,
				Signer:      creator,
				Id:          999,
			},
			err: "participant not found",
		},
		{
			name: "Wrong Authority",
			msg: &types.MsgRenewParticipantOP{
				Corporation: sdk.AccAddress([]byte("wrong_creator")).String(),
				Signer:      sdk.AccAddress([]byte("wrong_creator")).String(),
				Id:          applicantParticipantID,
			},
			err: "corporation is not the participant's corporation",
		},
		{
			name: "Successful Renewal",
			msg: &types.MsgRenewParticipantOP{
				Corporation: creator,
				Signer:      creator,
				Id:          applicantParticipantID,
			},
			err: "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := ms.RenewParticipantOP(ctx, tc.msg)
			if tc.err != "" {
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.err)
				require.Nil(t, resp)
			} else {
				require.NoError(t, err)
				require.NotNil(t, resp)

				// Verify updated participant
				participant, err := k.GetParticipantByID(sdk.UnwrapSDKContext(ctx), tc.msg.Id)
				require.NoError(t, err)
				require.Equal(t, types.OnboardingState_PENDING, participant.OpState)
				require.NotNil(t, participant.OpLastStateChange)
			}
		})
	}
}

func TestRenewParticipantVP_AuthzCheck(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, mockDelegation := setupMsgServerWithDelegation(t)
	_ = trkKeeper

	sdkCtx := sdk.UnwrapSDKContext(ctx)
	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	creator := sdk.AccAddress([]byte("test_creator")).String()
	delegate := sdk.AccAddress([]byte("test_delegate")).String()

	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)

	validatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          3,
		CorporationId: trkKeeper.RegisterCorp(creator),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime,
	}
	validatorParticipantID, err := k.CreateParticipant(sdkCtx, validatorParticipant)
	require.NoError(t, err)

	applicantParticipant := types.Participant{
		SchemaId:               1,
		Role:                   1,
		CorporationId:          trkKeeper.RegisterCorp(creator),
		Created:                &now,
		Modified:               &now,
		ValidatorParticipantId: validatorParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		EffectiveFrom:          &pastTime,
	}
	applicantParticipantID, err := k.CreateParticipant(sdkCtx, applicantParticipant)
	require.NoError(t, err)

	t.Run("AUTHZ-CHECK failure blocks renewal", func(t *testing.T) {
		mockDelegation.ErrToReturn = detypes.ErrAuthzNotFound
		resp, err := ms.RenewParticipantOP(ctx, &types.MsgRenewParticipantOP{
			Corporation: creator,
			Signer:      delegate,
			Id:          applicantParticipantID,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "authorization check failed")
		requireCode(t, err, detypes.ErrAuthzNotFound)
		require.Nil(t, resp)
	})

	t.Run("a spend refusal keeps the delegation module's code", func(t *testing.T) {
		mockDelegation.ErrToReturn = nil
		mockDelegation.SpendErr = detypes.ErrAuthzSpendLimitExceeded
		defer func() { mockDelegation.SpendErr = nil }()
		_, err := ms.RenewParticipantOP(ctx, &types.MsgRenewParticipantOP{
			Corporation: creator,
			Signer:      delegate,
			Id:          applicantParticipantID,
		})
		require.ErrorContains(t, err, "spend limit exceeded")
		requireCode(t, err, detypes.ErrAuthzSpendLimitExceeded)
	})

	t.Run("AUTHZ-CHECK success allows renewal", func(t *testing.T) {
		mockDelegation.ErrToReturn = nil
		resp, err := ms.RenewParticipantOP(ctx, &types.MsgRenewParticipantOP{
			Corporation: creator,
			Signer:      delegate,
			Id:          applicantParticipantID,
		})
		require.NoError(t, err)
		require.NotNil(t, resp)

		participant, err := k.GetParticipantByID(sdkCtx, applicantParticipantID)
		require.NoError(t, err)
		require.Equal(t, types.OnboardingState_PENDING, participant.OpState)
	})
}

func TestRenewParticipantVP_VpStatePrecondition(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx := setupMsgServer(t)
	_ = trkKeeper
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	creator := sdk.AccAddress([]byte("test_creator")).String()

	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)

	validatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          3,
		CorporationId: trkKeeper.RegisterCorp(creator),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime,
	}
	validatorParticipantID, err := k.CreateParticipant(sdkCtx, validatorParticipant)
	require.NoError(t, err)

	t.Run("Renewing PENDING participant is blocked (prevents fee accounting loss)", func(t *testing.T) {
		pendingParticipant := types.Participant{
			SchemaId:               1,
			Role:                   1,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
			OpCurrentFees:          1000, // funds already in escrow
			OpCurrentDeposit:       500,
		}
		pendingParticipantID, err := k.CreateParticipant(sdkCtx, pendingParticipant)
		require.NoError(t, err)

		resp, err := ms.RenewParticipantOP(ctx, &types.MsgRenewParticipantOP{
			Corporation: creator,
			Signer:      creator,
			Id:          pendingParticipantID,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "op_state must be VALIDATED to renew")
		require.Nil(t, resp)

		// Verify the participant was NOT modified (fees still intact)
		participant, err := k.GetParticipantByID(sdkCtx, pendingParticipantID)
		require.NoError(t, err)
		require.Equal(t, types.OnboardingState_PENDING, participant.OpState)
		require.Equal(t, uint64(1000), participant.OpCurrentFees)
		require.Equal(t, uint64(500), participant.OpCurrentDeposit)
	})

	t.Run("Renewing UNSPECIFIED op_state participant is blocked", func(t *testing.T) {
		unspecParticipant := types.Participant{
			SchemaId:               1,
			Role:                   1,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_ONBOARDING_STATE_UNSPECIFIED,
		}
		unspecParticipantID, err := k.CreateParticipant(sdkCtx, unspecParticipant)
		require.NoError(t, err)

		resp, err := ms.RenewParticipantOP(ctx, &types.MsgRenewParticipantOP{
			Corporation: creator,
			Signer:      creator,
			Id:          unspecParticipantID,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "op_state must be VALIDATED to renew")
		require.Nil(t, resp)
	})

	t.Run("Renewing VALIDATED participant succeeds", func(t *testing.T) {
		validatedParticipant := types.Participant{
			SchemaId:               1,
			Role:                   1,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_VALIDATED,
			EffectiveFrom:          &pastTime,
		}
		validatedParticipantID, err := k.CreateParticipant(sdkCtx, validatedParticipant)
		require.NoError(t, err)

		resp, err := ms.RenewParticipantOP(ctx, &types.MsgRenewParticipantOP{
			Corporation: creator,
			Signer:      creator,
			Id:          validatedParticipantID,
		})
		require.NoError(t, err)
		require.NotNil(t, resp)

		participant, err := k.GetParticipantByID(sdkCtx, validatedParticipantID)
		require.NoError(t, err)
		require.Equal(t, types.OnboardingState_PENDING, participant.OpState)
		require.NotNil(t, participant.OpLastStateChange)
		require.Equal(t, now, *participant.OpLastStateChange)
		require.Equal(t, now, *participant.Modified)
	})
}

func TestRenewParticipantVP_ValidatorParticipantChecks(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx := setupMsgServer(t)
	_ = trkKeeper
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	creator := sdk.AccAddress([]byte("test_creator")).String()

	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)

	t.Run("Renewal blocked when validator participant is revoked", func(t *testing.T) {
		revokedTime := now.Add(-30 * time.Minute)
		revokedValidatorParticipant := types.Participant{
			SchemaId:      1,
			Role:          3,
			CorporationId: trkKeeper.RegisterCorp(creator),
			Created:       &now,
			Modified:      &now,
			OpState:       types.OnboardingState_VALIDATED,
			EffectiveFrom: &pastTime,
			Revoked:       &revokedTime,
		}
		revokedValParticipantID, err := k.CreateParticipant(sdkCtx, revokedValidatorParticipant)
		require.NoError(t, err)

		applicantParticipant := types.Participant{
			SchemaId:               1,
			Role:                   1,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Modified:               &now,
			ValidatorParticipantId: revokedValParticipantID,
			OpState:                types.OnboardingState_VALIDATED,
			EffectiveFrom:          &pastTime,
		}
		applicantParticipantID, err := k.CreateParticipant(sdkCtx, applicantParticipant)
		require.NoError(t, err)

		resp, err := ms.RenewParticipantOP(ctx, &types.MsgRenewParticipantOP{
			Corporation: creator,
			Signer:      creator,
			Id:          applicantParticipantID,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "validator participant is not valid")
		require.Nil(t, resp)
	})

	t.Run("Renewal blocked when validator participant is expired", func(t *testing.T) {
		expiredTime := now.Add(-10 * time.Minute)
		expiredValidatorParticipant := types.Participant{
			SchemaId:       1,
			Role:           3,
			CorporationId:  trkKeeper.RegisterCorp(creator),
			Created:        &now,
			Modified:       &now,
			OpState:        types.OnboardingState_VALIDATED,
			EffectiveFrom:  &pastTime,
			EffectiveUntil: &expiredTime,
		}
		expiredValParticipantID, err := k.CreateParticipant(sdkCtx, expiredValidatorParticipant)
		require.NoError(t, err)

		applicantParticipant := types.Participant{
			SchemaId:               1,
			Role:                   1,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Modified:               &now,
			ValidatorParticipantId: expiredValParticipantID,
			OpState:                types.OnboardingState_VALIDATED,
			EffectiveFrom:          &pastTime,
		}
		applicantParticipantID, err := k.CreateParticipant(sdkCtx, applicantParticipant)
		require.NoError(t, err)

		resp, err := ms.RenewParticipantOP(ctx, &types.MsgRenewParticipantOP{
			Corporation: creator,
			Signer:      creator,
			Id:          applicantParticipantID,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "validator participant is not valid")
		require.Nil(t, resp)
	})

	t.Run("Renewal blocked when validator participant is INACTIVE (no effective_from)", func(t *testing.T) {
		inactiveValidatorParticipant := types.Participant{
			SchemaId:      1,
			Role:          3,
			CorporationId: trkKeeper.RegisterCorp(creator),
			Created:       &now,
			Modified:      &now,
			OpState:       types.OnboardingState_VALIDATED,
			// EffectiveFrom is nil => INACTIVE
		}
		inactiveValParticipantID, err := k.CreateParticipant(sdkCtx, inactiveValidatorParticipant)
		require.NoError(t, err)

		applicantParticipant := types.Participant{
			SchemaId:               1,
			Role:                   1,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Modified:               &now,
			ValidatorParticipantId: inactiveValParticipantID,
			OpState:                types.OnboardingState_VALIDATED,
			EffectiveFrom:          &pastTime,
		}
		applicantParticipantID, err := k.CreateParticipant(sdkCtx, applicantParticipant)
		require.NoError(t, err)

		resp, err := ms.RenewParticipantOP(ctx, &types.MsgRenewParticipantOP{
			Corporation: creator,
			Signer:      creator,
			Id:          applicantParticipantID,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "validator participant is not valid")
		require.Nil(t, resp)
	})

	t.Run("Renewal blocked when validator participant does not exist", func(t *testing.T) {
		applicantParticipant := types.Participant{
			SchemaId:               1,
			Role:                   1,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Modified:               &now,
			ValidatorParticipantId: 99999, // non-existent
			OpState:                types.OnboardingState_VALIDATED,
			EffectiveFrom:          &pastTime,
		}
		applicantParticipantID, err := k.CreateParticipant(sdkCtx, applicantParticipant)
		require.NoError(t, err)

		resp, err := ms.RenewParticipantOP(ctx, &types.MsgRenewParticipantOP{
			Corporation: creator,
			Signer:      creator,
			Id:          applicantParticipantID,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "validator participant not found")
		require.Nil(t, resp)
	})
}

func TestRenewParticipantVP_FeeAndDepositAccumulation(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx := setupMsgServer(t)
	_ = trkKeeper
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	creator := sdk.AccAddress([]byte("test_creator")).String()

	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	// MockTrustRegistryKeeper returns trust_unit_price=1 by default
	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)

	validatorParticipant := types.Participant{
		SchemaId:       1,
		Role:           3,
		CorporationId:  trkKeeper.RegisterCorp(creator),
		Created:        &now,
		Adjusted:       &now,
		Modified:       &now,
		OpState:        types.OnboardingState_VALIDATED,
		EffectiveFrom:  &pastTime,
		ValidationFees: 50, // 50 trust units * 1 price = 50 denom fees
	}
	validatorParticipantID, err := k.CreateParticipant(sdkCtx, validatorParticipant)
	require.NoError(t, err)

	t.Run("Deposit accumulates on renewal", func(t *testing.T) {
		initialDeposit := uint64(100)
		applicantParticipant := types.Participant{
			SchemaId:               1,
			Role:                   1,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_VALIDATED,
			EffectiveFrom:          &pastTime,
			Deposit:                initialDeposit,
		}
		applicantParticipantID, err := k.CreateParticipant(sdkCtx, applicantParticipant)
		require.NoError(t, err)

		msg := &types.MsgRenewParticipantOP{
			Corporation: creator,
			Signer:      creator,
			Id:          applicantParticipantID,
		}
		resp, err := ms.RenewParticipantOP(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)
		keepertest.RequireEventMsg(t, ctx, types.EventTypeRenewParticipantOP, msg)

		participant, err := k.GetParticipantByID(sdkCtx, applicantParticipantID)
		require.NoError(t, err)
		require.Equal(t, types.OnboardingState_PENDING, participant.OpState)
		// Deposit should accumulate: initialDeposit + new deposit
		require.True(t, participant.Deposit >= initialDeposit, "deposit should accumulate, got %d", participant.Deposit)
		require.True(t, participant.OpCurrentFees > 0 || participant.OpCurrentDeposit > 0 || validatorParticipant.ValidationFees == 0,
			"current fees or deposit should be set based on validator fees")
	})

	t.Run("Different delegate than authority is allowed", func(t *testing.T) {
		delegate := sdk.AccAddress([]byte("different_oper")).String()
		applicantParticipant := types.Participant{
			SchemaId:               1,
			Role:                   1,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_VALIDATED,
			EffectiveFrom:          &pastTime,
		}
		applicantParticipantID, err := k.CreateParticipant(sdkCtx, applicantParticipant)
		require.NoError(t, err)

		resp, err := ms.RenewParticipantOP(ctx, &types.MsgRenewParticipantOP{
			Corporation: creator,
			Signer:      delegate,
			Id:          applicantParticipantID,
		})
		require.NoError(t, err)
		require.NotNil(t, resp)

		participant, err := k.GetParticipantByID(sdkCtx, applicantParticipantID)
		require.NoError(t, err)
		require.Equal(t, types.OnboardingState_PENDING, participant.OpState)
	})
}

func TestRenewParticipantVP_ValidateBasic(t *testing.T) {
	testCases := []struct {
		name string
		msg  *types.MsgRenewParticipantOP
		err  string
	}{
		{
			name: "Empty authority address",
			msg: &types.MsgRenewParticipantOP{
				Corporation: "",
				Signer:      sdk.AccAddress([]byte("test_delegate")).String(),
				Id:          1,
			},
			err: "invalid corporation address",
		},
		{
			name: "Invalid authority address",
			msg: &types.MsgRenewParticipantOP{
				Corporation: "invalid_address",
				Signer:      sdk.AccAddress([]byte("test_delegate")).String(),
				Id:          1,
			},
			err: "invalid corporation address",
		},
		{
			name: "Empty delegate address",
			msg: &types.MsgRenewParticipantOP{
				Corporation: sdk.AccAddress([]byte("test_authority")).String(),
				Signer:      "",
				Id:          1,
			},
			err: "invalid signer address",
		},
		{
			name: "Invalid delegate address",
			msg: &types.MsgRenewParticipantOP{
				Corporation: sdk.AccAddress([]byte("test_authority")).String(),
				Signer:      "invalid_address",
				Id:          1,
			},
			err: "invalid signer address",
		},
		{
			name: "Zero participant ID",
			msg: &types.MsgRenewParticipantOP{
				Corporation: sdk.AccAddress([]byte("test_authority")).String(),
				Signer:      sdk.AccAddress([]byte("test_delegate")).String(),
				Id:          0,
			},
			err: "participant ID cannot be 0",
		},
		{
			name: "Valid message",
			msg: &types.MsgRenewParticipantOP{
				Corporation: sdk.AccAddress([]byte("test_authority")).String(),
				Signer:      sdk.AccAddress([]byte("test_delegate")).String(),
				Id:          1,
			},
			err: "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.msg.ValidateBasic()
			if tc.err != "" {
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestRenewParticipantVP_ModeRoleChecks(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx := setupMsgServer(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	creator := sdk.AccAddress([]byte("test_creator")).String()
	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)

	newParticipant := func(schemaID uint64, role types.ParticipantRole, validatorID uint64) uint64 {
		p := types.Participant{
			SchemaId:               schemaID,
			Role:                   role,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Did:                    "did:example:applicant",
			Created:                &now,
			Modified:               &now,
			ValidatorParticipantId: validatorID,
			OpState:                types.OnboardingState_VALIDATED,
			OpLastStateChange:      &now,
			EffectiveFrom:          &pastTime,
		}
		id, err := k.CreateParticipant(sdkCtx, p)
		require.NoError(t, err)
		return id
	}

	t.Run("self-created ISSUER (OPEN mode) cannot renew", func(t *testing.T) {
		csKeeper.CreateMockCredentialSchema(10,
			cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN,
			cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN)
		ecoID := newParticipant(10, types.ParticipantRole_ECOSYSTEM, 0)
		selfID := newParticipant(10, types.ParticipantRole_ISSUER, ecoID)

		resp, err := ms.RenewParticipantOP(ctx, &types.MsgRenewParticipantOP{
			Corporation: creator,
			Signer:      creator,
			Id:          selfID,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "not supported with current schema")
		require.Nil(t, resp)

		p, err := k.GetParticipantByID(sdkCtx, selfID)
		require.NoError(t, err)
		require.Equal(t, types.OnboardingState_VALIDATED, p.OpState)
		require.Equal(t, uint64(0), p.OpCurrentFees)
		require.Equal(t, uint64(0), p.OpCurrentDeposit)
	})

	t.Run("self-created VERIFIER (OPEN mode) cannot renew", func(t *testing.T) {
		csKeeper.CreateMockCredentialSchema(11,
			cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN,
			cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN)
		ecoID := newParticipant(11, types.ParticipantRole_ECOSYSTEM, 0)
		selfID := newParticipant(11, types.ParticipantRole_VERIFIER, ecoID)

		resp, err := ms.RenewParticipantOP(ctx, &types.MsgRenewParticipantOP{
			Corporation: creator,
			Signer:      creator,
			Id:          selfID,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "not supported with current schema")
		require.Nil(t, resp)
	})

	t.Run("synthetic state: role outside the onboarding tree cannot renew", func(t *testing.T) {
		csKeeper.CreateMockCredentialSchema(12,
			cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
			cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
		ecoID := newParticipant(12, types.ParticipantRole_ECOSYSTEM, 0)
		oddID := newParticipant(12, types.ParticipantRole_ECOSYSTEM, ecoID)

		resp, err := ms.RenewParticipantOP(ctx, &types.MsgRenewParticipantOP{
			Corporation: creator,
			Signer:      creator,
			Id:          oddID,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "cannot run an onboarding process")
		require.Nil(t, resp)
	})

	t.Run("OP-managed ISSUER (ECOSYSTEM mode) still renews", func(t *testing.T) {
		csKeeper.CreateMockCredentialSchema(13,
			cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS,
			cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)
		ecoID := newParticipant(13, types.ParticipantRole_ECOSYSTEM, 0)
		opManagedID := newParticipant(13, types.ParticipantRole_ISSUER, ecoID)

		resp, err := ms.RenewParticipantOP(ctx, &types.MsgRenewParticipantOP{
			Corporation: creator,
			Signer:      creator,
			Id:          opManagedID,
		})
		require.NoError(t, err)
		require.NotNil(t, resp)

		p, err := k.GetParticipantByID(sdkCtx, opManagedID)
		require.NoError(t, err)
		require.Equal(t, types.OnboardingState_PENDING, p.OpState)
	})
}

func TestSetParticipantVPToValidated(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx := setupMsgServer(t)
	_ = trkKeeper
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	// Set specific block time for consistent testing
	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	creator := sdk.AccAddress([]byte("test_creator")).String()
	validatorAddr := sdk.AccAddress([]byte("test_validator")).String()
	otherAddr := sdk.AccAddress([]byte("other_user")).String()

	// Create mock credential schema
	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()

	futureTime := now.Add(365 * 24 * time.Hour)
	pastTime := now.Add(-1 * time.Hour) // Set effective_from to past relative to block time to make it ACTIVE

	// Create validator participant
	validatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(validatorAddr),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime, // Required for ACTIVE state
	}

	validatorParticipantID, err := k.CreateParticipant(sdkCtx, validatorParticipant)
	require.NoError(t, err)

	// 1. Test with new participant (not renewal case)
	t.Run("Valid new participant validation", func(t *testing.T) {
		// Create a new participant in PENDING state
		newParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
		}
		newParticipantID, err := k.CreateParticipant(sdkCtx, newParticipant)
		require.NoError(t, err)

		// Set participant to validated
		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:             validatorAddr,
			Signer:                  validatorAddr,
			Id:                      newParticipantID,
			ValidationFees:          10,
			IssuanceFees:            5,
			VerificationFees:        3,
			EffectiveUntil:          &futureTime,
			OpSummaryDigest:         "sha384-validDigest",
			IssuanceFeeDiscount:     0, // Default no discount
			VerificationFeeDiscount: 0, // Default no discount
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)

		// Verify participant was updated correctly
		updatedParticipant, err := k.GetParticipantByID(sdkCtx, newParticipantID)
		require.NoError(t, err)
		require.Equal(t, types.OnboardingState_VALIDATED, updatedParticipant.OpState)
		require.Equal(t, msg.ValidationFees, updatedParticipant.ValidationFees)
		require.Equal(t, msg.IssuanceFees, updatedParticipant.IssuanceFees)
		require.Equal(t, msg.VerificationFees, updatedParticipant.VerificationFees)
		require.Equal(t, msg.IssuanceFeeDiscount, updatedParticipant.IssuanceFeeDiscount)
		require.Equal(t, msg.VerificationFeeDiscount, updatedParticipant.VerificationFeeDiscount)
		require.NotNil(t, updatedParticipant.EffectiveFrom)
		require.Equal(t, now.Unix(), updatedParticipant.EffectiveFrom.Unix()) // First time: set to now
		require.NotNil(t, updatedParticipant.EffectiveUntil)
		require.Equal(t, futureTime.Unix(), updatedParticipant.EffectiveUntil.Unix())
		require.Equal(t, msg.OpSummaryDigest, updatedParticipant.OpSummaryDigest)
		// Execution assertions
		require.NotNil(t, updatedParticipant.Modified)
		require.Equal(t, now.Unix(), updatedParticipant.Modified.Unix())
		require.NotNil(t, updatedParticipant.OpLastStateChange)
		require.Equal(t, now.Unix(), updatedParticipant.OpLastStateChange.Unix())
		require.Equal(t, uint64(0), updatedParticipant.OpCurrentFees)    // Reset to 0
		require.Equal(t, uint64(0), updatedParticipant.OpCurrentDeposit) // Reset to 0
	})

	// 2. Test renewal case - participant already has EffectiveFrom
	t.Run("Renewal participant validation", func(t *testing.T) {
		renewalAddr := sdk.AccAddress([]byte("renewal_creator")).String()
		// Create a participant that already has EffectiveFrom set (renewal)
		effectiveFrom := now.Add(-90 * 24 * time.Hour) // 90 days ago
		currentEffectiveUntil := now.Add(-1 * time.Hour)
		renewalParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(renewalAddr),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
			EffectiveFrom:          &effectiveFrom,
			EffectiveUntil:         &currentEffectiveUntil,
			ValidationFees:         10,
			IssuanceFees:           5,
			VerificationFees:       3,
		}
		renewalParticipantID, err := k.CreateParticipant(sdkCtx, renewalParticipant)
		require.NoError(t, err)

		// Set participant to validated with same fees
		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:             validatorAddr,
			Signer:                  validatorAddr,
			Id:                      renewalParticipantID,
			ValidationFees:          10, // Same as existing
			IssuanceFees:            5,  // Same as existing
			VerificationFees:        3,  // Same as existing
			EffectiveUntil:          &futureTime,
			OpSummaryDigest:         "sha384-renewalDigest",
			IssuanceFeeDiscount:     0,
			VerificationFeeDiscount: 0,
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)

		// Verify participant was updated correctly
		updatedParticipant, err := k.GetParticipantByID(sdkCtx, renewalParticipantID)
		require.NoError(t, err)
		require.Equal(t, types.OnboardingState_VALIDATED, updatedParticipant.OpState)
		// Fees should remain unchanged (renewal doesn't overwrite)
		require.Equal(t, renewalParticipant.ValidationFees, updatedParticipant.ValidationFees)
		require.Equal(t, renewalParticipant.IssuanceFees, updatedParticipant.IssuanceFees)
		require.Equal(t, renewalParticipant.VerificationFees, updatedParticipant.VerificationFees)
		// EffectiveFrom should NOT change on renewal
		require.Equal(t, effectiveFrom.Unix(), updatedParticipant.EffectiveFrom.Unix())
		require.NotNil(t, updatedParticipant.EffectiveUntil)
		require.Equal(t, futureTime.Unix(), updatedParticipant.EffectiveUntil.Unix())
	})

	// 3. Test validation error - Invalid Participant ID
	t.Run("Invalid Participant ID", func(t *testing.T) {
		msg := &types.MsgSetParticipantOPToValidated{
			Corporation: validatorAddr,
			Signer:      validatorAddr,
			Id:          9999, // Non-existent ID
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "participant not found")
		require.Nil(t, resp)
	})

	// 4. Test validation error - Not in PENDING state
	t.Run("Not in PENDING state", func(t *testing.T) {
		// Create a participant that's not in PENDING state
		notPendingParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_VALIDATED, // Not PENDING
		}
		notPendingParticipantID, err := k.CreateParticipant(sdkCtx, notPendingParticipant)
		require.NoError(t, err)

		msg := &types.MsgSetParticipantOPToValidated{
			Corporation: validatorAddr,
			Signer:      validatorAddr,
			Id:          notPendingParticipantID,
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "participant must be in PENDING state")
		require.Nil(t, resp)
	})

	// 5. Test validation error - Wrong validator
	t.Run("Wrong validator", func(t *testing.T) {
		// Create a new participant in PENDING state
		pendingParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
		}
		pendingParticipantID, err := k.CreateParticipant(sdkCtx, pendingParticipant)
		require.NoError(t, err)

		msg := &types.MsgSetParticipantOPToValidated{
			Corporation: otherAddr, // Not the validator
			Signer:      otherAddr,
			Id:          pendingParticipantID,
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "corporation must be the validator participant's corporation")
		require.Nil(t, resp)
	})

	// 6. Test validation error - HOLDER with digest SRI
	t.Run("HOLDER type with digest SRI", func(t *testing.T) {
		// Create a HOLDER participant in PENDING state
		holderParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_HOLDER,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
		}
		holderParticipantID, err := k.CreateParticipant(sdkCtx, holderParticipant)
		require.NoError(t, err)

		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:             validatorAddr,
			Signer:                  validatorAddr,
			Id:                      holderParticipantID,
			ValidationFees:          10,
			IssuanceFees:            5,
			VerificationFees:        3,
			OpSummaryDigest:         "sha384-someDigest", // Should be empty for HOLDER
			IssuanceFeeDiscount:     0,
			VerificationFeeDiscount: 0,
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "op_summary_digest must be null for HOLDER type")
		require.Nil(t, resp)
	})

	// 7. Test discount validation - ISSUER_GRANTOR with valid discount
	t.Run("ISSUER_GRANTOR with valid discount", func(t *testing.T) {
		// Create ISSUER_GRANTOR participant in PENDING state
		grantorParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER_GRANTOR,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
		}
		grantorParticipantID, err := k.CreateParticipant(sdkCtx, grantorParticipant)
		require.NoError(t, err)

		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:             validatorAddr,
			Signer:                  validatorAddr,
			Id:                      grantorParticipantID,
			ValidationFees:          10,
			IssuanceFees:            5,
			VerificationFees:        3,
			EffectiveUntil:          &futureTime,
			OpSummaryDigest:         "sha384-validDigest",
			IssuanceFeeDiscount:     5000, // 50% discount
			VerificationFeeDiscount: 0,
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)

		updatedParticipant, err := k.GetParticipantByID(sdkCtx, grantorParticipantID)
		require.NoError(t, err)
		require.Equal(t, uint64(5000), updatedParticipant.IssuanceFeeDiscount)
	})

	// 8. Test discount validation - ISSUER in GRANTOR mode with discount within validator's limit
	t.Run("ISSUER in GRANTOR mode with valid discount", func(t *testing.T) {
		// First create a validator with a discount
		validatorWithDiscount := types.Participant{
			SchemaId:            1,
			Role:                types.ParticipantRole_ISSUER_GRANTOR,
			CorporationId:       trkKeeper.RegisterCorp(validatorAddr),
			Created:             &now,
			Adjusted:            &now,
			Modified:            &now,
			OpState:             types.OnboardingState_VALIDATED,
			IssuanceFeeDiscount: 7000,      // 70% discount
			EffectiveFrom:       &pastTime, // Required for ACTIVE state
		}
		validatorWithDiscountID, err := k.CreateParticipant(sdkCtx, validatorWithDiscount)
		require.NoError(t, err)

		// Create ISSUER participant with this validator
		issuerParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorWithDiscountID,
			OpState:                types.OnboardingState_PENDING,
		}
		issuerParticipantID, err := k.CreateParticipant(sdkCtx, issuerParticipant)
		require.NoError(t, err)

		// Can set discount up to validator's discount (7000)
		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:             validatorAddr,
			Signer:                  validatorAddr,
			Id:                      issuerParticipantID,
			ValidationFees:          10,
			IssuanceFees:            5,
			VerificationFees:        3,
			EffectiveUntil:          &futureTime,
			OpSummaryDigest:         "sha384-validDigest",
			IssuanceFeeDiscount:     5000, // 50% discount (within validator's 70%)
			VerificationFeeDiscount: 0,
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)

		updatedParticipant, err := k.GetParticipantByID(sdkCtx, issuerParticipantID)
		require.NoError(t, err)
		require.Equal(t, uint64(5000), updatedParticipant.IssuanceFeeDiscount)
	})

	// 9. Test discount validation - ISSUER in GRANTOR mode exceeding validator's discount
	t.Run("ISSUER in GRANTOR mode exceeding validator discount", func(t *testing.T) {
		// Create ISSUER participant with validator that has 50% discount
		validatorWithDiscount := types.Participant{
			SchemaId:            1,
			Role:                types.ParticipantRole_ISSUER_GRANTOR,
			CorporationId:       trkKeeper.RegisterCorp(validatorAddr),
			Created:             &now,
			Adjusted:            &now,
			Modified:            &now,
			OpState:             types.OnboardingState_VALIDATED,
			IssuanceFeeDiscount: 5000,      // 50% discount
			EffectiveFrom:       &pastTime, // Required for ACTIVE state
		}
		validatorWithDiscountID, err := k.CreateParticipant(sdkCtx, validatorWithDiscount)
		require.NoError(t, err)

		issuerParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorWithDiscountID,
			OpState:                types.OnboardingState_PENDING,
		}
		issuerParticipantID, err := k.CreateParticipant(sdkCtx, issuerParticipant)
		require.NoError(t, err)

		// Try to set discount exceeding validator's discount
		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:             validatorAddr,
			Signer:                  validatorAddr,
			Id:                      issuerParticipantID,
			ValidationFees:          10,
			IssuanceFees:            5,
			VerificationFees:        3,
			EffectiveUntil:          &futureTime,
			OpSummaryDigest:         "sha384-validDigest",
			IssuanceFeeDiscount:     6000, // 60% discount (exceeds validator's 50%)
			VerificationFeeDiscount: 0,
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "cannot exceed validator's discount")
		require.Nil(t, resp)
	})

	// 10. Test discount validation - discount exceeds maximum
	t.Run("Discount exceeds maximum", func(t *testing.T) {
		grantorParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER_GRANTOR,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
		}
		grantorParticipantID, err := k.CreateParticipant(sdkCtx, grantorParticipant)
		require.NoError(t, err)

		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:             validatorAddr,
			Signer:                  validatorAddr,
			Id:                      grantorParticipantID,
			ValidationFees:          10,
			IssuanceFees:            5,
			VerificationFees:        3,
			EffectiveUntil:          &futureTime,
			OpSummaryDigest:         "sha384-validDigest",
			IssuanceFeeDiscount:     10001, // Exceeds maximum of 10000
			VerificationFeeDiscount: 0,
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "cannot exceed")
		require.Nil(t, resp)
	})

	// 11. Test renewal with discount - must match existing discount
	t.Run("Renewal with discount must match existing", func(t *testing.T) {
		effectiveFrom := now.Add(-90 * 24 * time.Hour) // 90 days ago
		renewalParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER_GRANTOR,
			CorporationId:          trkKeeper.RegisterCorp(otherAddr), // Use different authority to avoid overlap with test 7
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
			EffectiveFrom:          &effectiveFrom,
			ValidationFees:         10,
			IssuanceFees:           5,
			VerificationFees:       3,
			IssuanceFeeDiscount:    3000, // 30% discount set initially
		}
		renewalParticipantID, err := k.CreateParticipant(sdkCtx, renewalParticipant)
		require.NoError(t, err)

		// Try to change discount during renewal
		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:             validatorAddr,
			Signer:                  validatorAddr,
			Id:                      renewalParticipantID,
			ValidationFees:          10, // Must match
			IssuanceFees:            5,  // Must match
			VerificationFees:        3,  // Must match
			EffectiveUntil:          &futureTime,
			OpSummaryDigest:         "sha384-validDigest",
			IssuanceFeeDiscount:     4000, // Different from existing 3000
			VerificationFeeDiscount: 0,
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "cannot be changed during renewal")
		require.Nil(t, resp)

		// Try with matching discount
		msg.IssuanceFeeDiscount = 3000 // Match existing
		resp, err = ms.SetParticipantOPToValidated(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)

		updatedParticipant, err := k.GetParticipantByID(sdkCtx, renewalParticipantID)
		require.NoError(t, err)
		require.Equal(t, uint64(3000), updatedParticipant.IssuanceFeeDiscount)
	})

	// 12. Test ECOSYSTEM mode - ISSUER with discount
	t.Run("ISSUER in ECOSYSTEM mode with discount", func(t *testing.T) {
		// Create schema with ECOSYSTEM mode
		csKeeper.CreateMockCredentialSchema(2,
			cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS,
			cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)

		// Create ECOSYSTEM validator
		ecosystemValidator := types.Participant{
			SchemaId:      2,
			Role:          types.ParticipantRole_ECOSYSTEM,
			CorporationId: trkKeeper.RegisterCorp(validatorAddr),
			Created:       &now,
			Adjusted:      &now,
			Modified:      &now,
			OpState:       types.OnboardingState_VALIDATED,
			EffectiveFrom: &pastTime, // Required for ACTIVE state
		}
		ecosystemValidatorID, err := k.CreateParticipant(sdkCtx, ecosystemValidator)
		require.NoError(t, err)

		// Create ISSUER participant with ECOSYSTEM validator
		issuerParticipant := types.Participant{
			SchemaId:               2,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: ecosystemValidatorID,
			OpState:                types.OnboardingState_PENDING,
		}
		issuerParticipantID, err := k.CreateParticipant(sdkCtx, issuerParticipant)
		require.NoError(t, err)

		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:             validatorAddr,
			Signer:                  validatorAddr,
			Id:                      issuerParticipantID,
			ValidationFees:          10,
			IssuanceFees:            5,
			VerificationFees:        3,
			EffectiveUntil:          &futureTime,
			OpSummaryDigest:         "sha384-validDigest",
			IssuanceFeeDiscount:     8000, // 80% discount (allowed in ECOSYSTEM mode)
			VerificationFeeDiscount: 0,
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)

		updatedParticipant, err := k.GetParticipantByID(sdkCtx, issuerParticipantID)
		require.NoError(t, err)
		require.Equal(t, uint64(8000), updatedParticipant.IssuanceFeeDiscount)
	})

	// 13. Test effective_until <= now (first time) should fail
	t.Run("effective_until must be greater than now for first time", func(t *testing.T) {
		euAddr := sdk.AccAddress([]byte("eu_now_creator")).String()
		pendingParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(euAddr),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
		}
		participantID, err := k.CreateParticipant(sdkCtx, pendingParticipant)
		require.NoError(t, err)

		pastEffUntil := now.Add(-1 * time.Hour) // in the past
		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:      validatorAddr,
			Signer:           validatorAddr,
			Id:               participantID,
			ValidationFees:   10,
			IssuanceFees:     5,
			VerificationFees: 3,
			EffectiveUntil:   &pastEffUntil,
			OpSummaryDigest:  "sha384-validDigest",
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "effective_until must be greater than current timestamp")
		require.Nil(t, resp)
	})

	// 14. Test effective_until > op_exp should fail
	t.Run("effective_until must be lower or equal to op_exp", func(t *testing.T) {
		// Create schema with validity period so vpExp is calculated
		csKeeper.CreateMockCredentialSchemaFull(cstypes.CredentialSchema{
			Id:                             3,
			IssuerOnboardingMode:           cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
			VerifierOnboardingMode:         cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
			IssuerValidationValidityPeriod: 30, // 30 days
		})

		// Create validator for schema 3
		vpAddr := sdk.AccAddress([]byte("op_exp_validator")).String()
		vpValidator := types.Participant{
			SchemaId:      3,
			Role:          types.ParticipantRole_ISSUER_GRANTOR,
			CorporationId: trkKeeper.RegisterCorp(vpAddr),
			Created:       &now,
			Adjusted:      &now,
			Modified:      &now,
			OpState:       types.OnboardingState_VALIDATED,
			EffectiveFrom: &pastTime,
		}
		vpValidatorID, err := k.CreateParticipant(sdkCtx, vpValidator)
		require.NoError(t, err)

		vpTestAddr := sdk.AccAddress([]byte("op_exp_creator")).String()
		pendingParticipant := types.Participant{
			SchemaId:               3,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(vpTestAddr),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: vpValidatorID,
			OpState:                types.OnboardingState_PENDING,
		}
		participantID, err := k.CreateParticipant(sdkCtx, pendingParticipant)
		require.NoError(t, err)

		// vpExp will be now + 30 days. Set effective_until to now + 60 days (beyond vpExp)
		farFuture := now.Add(60 * 24 * time.Hour)
		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:      vpAddr,
			Signer:           vpAddr,
			Id:               participantID,
			ValidationFees:   10,
			IssuanceFees:     5,
			VerificationFees: 3,
			EffectiveUntil:   &farFuture,
			OpSummaryDigest:  "sha384-validDigest",
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "effective_until must be lower or equal to op_exp")
		require.Nil(t, resp)
	})

	// 15. Test effective_until nil resolves to vpExp
	t.Run("effective_until nil resolves to op_exp", func(t *testing.T) {
		// Schema 3 already has 30-day validity period from test 14
		vpAddr := sdk.AccAddress([]byte("op_exp_validator")).String()
		// Find the validator participant ID for schema 3
		vpNilAddr := sdk.AccAddress([]byte("vp_nil_creator")).String()

		// Create validator for schema 3 (separate to avoid overlap)
		vpValidator2 := types.Participant{
			SchemaId:      3,
			Role:          types.ParticipantRole_ISSUER_GRANTOR,
			CorporationId: trkKeeper.RegisterCorp(vpAddr),
			Created:       &now,
			Adjusted:      &now,
			Modified:      &now,
			OpState:       types.OnboardingState_VALIDATED,
			EffectiveFrom: &pastTime,
		}
		vpValidator2ID, err := k.CreateParticipant(sdkCtx, vpValidator2)
		require.NoError(t, err)

		pendingParticipant := types.Participant{
			SchemaId:               3,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(vpNilAddr),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: vpValidator2ID,
			OpState:                types.OnboardingState_PENDING,
		}
		participantID, err := k.CreateParticipant(sdkCtx, pendingParticipant)
		require.NoError(t, err)

		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:      vpAddr,
			Signer:           vpAddr,
			Id:               participantID,
			ValidationFees:   10,
			IssuanceFees:     5,
			VerificationFees: 3,
			EffectiveUntil:   nil, // nil should resolve to vpExp
			OpSummaryDigest:  "sha384-validDigest",
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)

		updatedParticipant, err := k.GetParticipantByID(sdkCtx, participantID)
		require.NoError(t, err)
		// effective_until should equal vpExp (now + 30 days)
		expectedVpExp := now.AddDate(0, 0, 30)
		require.NotNil(t, updatedParticipant.OpExp)
		require.Equal(t, expectedVpExp.Unix(), updatedParticipant.OpExp.Unix())
		require.NotNil(t, updatedParticipant.EffectiveUntil)
		require.Equal(t, expectedVpExp.Unix(), updatedParticipant.EffectiveUntil.Unix())
	})

	// 16. Test renewal effective_until must be greater than current effective_until
	t.Run("Renewal effective_until must be greater than current", func(t *testing.T) {
		renewAddr := sdk.AccAddress([]byte("renew_eu_creator")).String()
		effectiveFrom := now.Add(-90 * 24 * time.Hour)
		currentEffUntil := now.Add(30 * 24 * time.Hour) // 30 days in future
		renewalParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(renewAddr),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
			EffectiveFrom:          &effectiveFrom,
			EffectiveUntil:         &currentEffUntil,
			ValidationFees:         10,
			IssuanceFees:           5,
			VerificationFees:       3,
		}
		participantID, err := k.CreateParticipant(sdkCtx, renewalParticipant)
		require.NoError(t, err)

		// Try with effective_until <= current effective_until
		smallerEffUntil := now.Add(10 * 24 * time.Hour)
		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:      validatorAddr,
			Signer:           validatorAddr,
			Id:               participantID,
			ValidationFees:   10,
			IssuanceFees:     5,
			VerificationFees: 3,
			EffectiveUntil:   &smallerEffUntil,
			OpSummaryDigest:  "sha384-validDigest",
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "effective_until must be greater than current effective_until")
		require.Nil(t, resp)
	})

	// 17. Test renewal validation_fees mismatch
	t.Run("Renewal validation_fees must match", func(t *testing.T) {
		rvfAddr := sdk.AccAddress([]byte("ren_valfees_addr")).String()
		effectiveFrom := now.Add(-90 * 24 * time.Hour)
		currentEffUntil := now.Add(-1 * time.Hour)
		renewalParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(rvfAddr),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
			EffectiveFrom:          &effectiveFrom,
			EffectiveUntil:         &currentEffUntil,
			ValidationFees:         10,
			IssuanceFees:           5,
			VerificationFees:       3,
		}
		participantID, err := k.CreateParticipant(sdkCtx, renewalParticipant)
		require.NoError(t, err)

		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:      validatorAddr,
			Signer:           validatorAddr,
			Id:               participantID,
			ValidationFees:   20, // Different from existing 10
			IssuanceFees:     5,
			VerificationFees: 3,
			EffectiveUntil:   &futureTime,
			OpSummaryDigest:  "sha384-validDigest",
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "validation_fees cannot be changed during renewal")
		require.Nil(t, resp)
	})

	// 18. Test renewal issuance_fees mismatch
	t.Run("Renewal issuance_fees must match", func(t *testing.T) {
		rifAddr := sdk.AccAddress([]byte("ren_issfees_addr")).String()
		effectiveFrom := now.Add(-90 * 24 * time.Hour)
		currentEffUntil := now.Add(-1 * time.Hour)
		renewalParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(rifAddr),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
			EffectiveFrom:          &effectiveFrom,
			EffectiveUntil:         &currentEffUntil,
			ValidationFees:         10,
			IssuanceFees:           5,
			VerificationFees:       3,
		}
		participantID, err := k.CreateParticipant(sdkCtx, renewalParticipant)
		require.NoError(t, err)

		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:      validatorAddr,
			Signer:           validatorAddr,
			Id:               participantID,
			ValidationFees:   10,
			IssuanceFees:     99, // Different from existing 5
			VerificationFees: 3,
			EffectiveUntil:   &futureTime,
			OpSummaryDigest:  "sha384-validDigest",
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "issuance_fees cannot be changed during renewal")
		require.Nil(t, resp)
	})

	// 19. Test renewal verification_fees mismatch
	t.Run("Renewal verification_fees must match", func(t *testing.T) {
		rvAddr := sdk.AccAddress([]byte("ren_verfees_addr")).String()
		effectiveFrom := now.Add(-90 * 24 * time.Hour)
		currentEffUntil := now.Add(-1 * time.Hour)
		renewalParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(rvAddr),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
			EffectiveFrom:          &effectiveFrom,
			EffectiveUntil:         &currentEffUntil,
			ValidationFees:         10,
			IssuanceFees:           5,
			VerificationFees:       3,
		}
		participantID, err := k.CreateParticipant(sdkCtx, renewalParticipant)
		require.NoError(t, err)

		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:      validatorAddr,
			Signer:           validatorAddr,
			Id:               participantID,
			ValidationFees:   10,
			IssuanceFees:     5,
			VerificationFees: 99, // Different from existing 3
			EffectiveUntil:   &futureTime,
			OpSummaryDigest:  "sha384-validDigest",
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "verification_fees cannot be changed during renewal")
		require.Nil(t, resp)
	})

	// 20. Test overlap - existing participant never expires (nil effective_until)
	t.Run("Overlap with never-expiring participant", func(t *testing.T) {
		overlapAddr := sdk.AccAddress([]byte("overlap_never_addr")).String()
		// Create an existing validated participant with nil effective_until (never expires)
		existingParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			Did:                    "did:example:overlap-never",
			CorporationId:          trkKeeper.RegisterCorp(overlapAddr),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_VALIDATED,
			EffectiveFrom:          &pastTime,
			EffectiveUntil:         nil, // Never expires
		}
		_, err := k.CreateParticipant(sdkCtx, existingParticipant)
		require.NoError(t, err)

		// Try to create a new validated participant with same (schema, type, validator, authority)
		newParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			Did:                    "did:example:overlap-never",
			CorporationId:          trkKeeper.RegisterCorp(overlapAddr),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
		}
		newParticipantID, err := k.CreateParticipant(sdkCtx, newParticipant)
		require.NoError(t, err)

		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:      validatorAddr,
			Signer:           validatorAddr,
			Id:               newParticipantID,
			ValidationFees:   10,
			IssuanceFees:     5,
			VerificationFees: 3,
			EffectiveUntil:   &futureTime,
			OpSummaryDigest:  "sha384-validDigest",
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "overlap check failed")
		require.Contains(t, err.Error(), "never expires")
		require.Nil(t, resp)
	})

	// 21. Test overlap - existing participant's effective_until after new participant's effective_from
	t.Run("Overlap with active participant time range", func(t *testing.T) {
		overlapAddr2 := sdk.AccAddress([]byte("overlap_range_addr")).String()
		// Create an existing validated participant that's still active (effective_until in the future)
		existingEffUntil := now.Add(30 * 24 * time.Hour) // 30 days from now
		existingParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			Did:                    "did:example:overlap-range",
			CorporationId:          trkKeeper.RegisterCorp(overlapAddr2),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_VALIDATED,
			EffectiveFrom:          &pastTime,
			EffectiveUntil:         &existingEffUntil,
		}
		_, err := k.CreateParticipant(sdkCtx, existingParticipant)
		require.NoError(t, err)

		// Try to validate a new participant — effective_from will be set to now, which is before existing's effective_until
		newParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			Did:                    "did:example:overlap-range",
			CorporationId:          trkKeeper.RegisterCorp(overlapAddr2),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
		}
		newParticipantID, err := k.CreateParticipant(sdkCtx, newParticipant)
		require.NoError(t, err)

		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:      validatorAddr,
			Signer:           validatorAddr,
			Id:               newParticipantID,
			ValidationFees:   10,
			IssuanceFees:     5,
			VerificationFees: 3,
			EffectiveUntil:   &futureTime,
			OpSummaryDigest:  "sha384-validDigest",
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "overlap check failed")
		require.Nil(t, resp)
	})

	// 22. Test validator participant not active (revoked)
	t.Run("Validator participant is revoked", func(t *testing.T) {
		revokedTime := now.Add(-1 * time.Hour)
		revokedValidator := types.Participant{
			SchemaId:      1,
			Role:          types.ParticipantRole_ISSUER_GRANTOR,
			CorporationId: trkKeeper.RegisterCorp(validatorAddr),
			Created:       &now,
			Adjusted:      &now,
			Modified:      &now,
			OpState:       types.OnboardingState_VALIDATED,
			EffectiveFrom: &pastTime,
			Revoked:       &revokedTime,
		}
		revokedValidatorID, err := k.CreateParticipant(sdkCtx, revokedValidator)
		require.NoError(t, err)

		rvAddr := sdk.AccAddress([]byte("revoked_val_addr")).String()
		pendingParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(rvAddr),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: revokedValidatorID,
			OpState:                types.OnboardingState_PENDING,
		}
		participantID, err := k.CreateParticipant(sdkCtx, pendingParticipant)
		require.NoError(t, err)

		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:      validatorAddr,
			Signer:           validatorAddr,
			Id:               participantID,
			ValidationFees:   10,
			IssuanceFees:     5,
			VerificationFees: 3,
			EffectiveUntil:   &futureTime,
			OpSummaryDigest:  "sha384-validDigest",
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "validator participant is not valid")
		require.Nil(t, resp)
	})

	// 23. Test with OpCurrentFees and OpCurrentDeposit > 0 (execution: fee transfer + trust deposit)
	t.Run("Execution with fees and trust deposit", func(t *testing.T) {
		feeAddr := sdk.AccAddress([]byte("fee_exec_creator")).String()
		newParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(feeAddr),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
			OpCurrentFees:          100, // Has fees to transfer
			OpCurrentDeposit:       50,  // Has deposit to transfer
		}
		participantID, err := k.CreateParticipant(sdkCtx, newParticipant)
		require.NoError(t, err)

		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:      validatorAddr,
			Signer:           validatorAddr,
			Id:               participantID,
			ValidationFees:   10,
			IssuanceFees:     5,
			VerificationFees: 3,
			EffectiveUntil:   &futureTime,
			OpSummaryDigest:  "sha384-validDigest",
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)

		updatedParticipant, err := k.GetParticipantByID(sdkCtx, participantID)
		require.NoError(t, err)
		require.Equal(t, uint64(0), updatedParticipant.OpCurrentFees)       // Reset to 0
		require.Equal(t, uint64(0), updatedParticipant.OpCurrentDeposit)    // Reset to 0
		require.Equal(t, uint64(50), updatedParticipant.OpValidatorDeposit) // Accumulated
	})

	// 24. Test VERIFIER_GRANTOR with verification_fee_discount
	t.Run("VERIFIER_GRANTOR with verification_fee_discount", func(t *testing.T) {
		// Create schema with GRANTOR_VALIDATION for verifier mode
		csKeeper.CreateMockCredentialSchemaFull(cstypes.CredentialSchema{
			Id:                     4,
			IssuerOnboardingMode:   cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
			VerifierOnboardingMode: cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		})

		vgAddr := sdk.AccAddress([]byte("ver_grantor_vali")).String()
		vgValidator := types.Participant{
			SchemaId:      4,
			Role:          types.ParticipantRole_VERIFIER_GRANTOR,
			CorporationId: trkKeeper.RegisterCorp(vgAddr),
			Created:       &now,
			Adjusted:      &now,
			Modified:      &now,
			OpState:       types.OnboardingState_VALIDATED,
			EffectiveFrom: &pastTime,
		}
		vgValidatorID, err := k.CreateParticipant(sdkCtx, vgValidator)
		require.NoError(t, err)

		// Create VERIFIER_GRANTOR participant (can set its own verification_fee_discount)
		vgParticipant := types.Participant{
			SchemaId:               4,
			Role:                   types.ParticipantRole_VERIFIER_GRANTOR,
			CorporationId:          trkKeeper.RegisterCorp(sdk.AccAddress([]byte("vg_participant_creator")).String()),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: vgValidatorID,
			OpState:                types.OnboardingState_PENDING,
		}
		vgParticipantID, err := k.CreateParticipant(sdkCtx, vgParticipant)
		require.NoError(t, err)

		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:             vgAddr,
			Signer:                  vgAddr,
			Id:                      vgParticipantID,
			ValidationFees:          10,
			IssuanceFees:            5,
			VerificationFees:        3,
			EffectiveUntil:          &futureTime,
			OpSummaryDigest:         "sha384-validDigest",
			IssuanceFeeDiscount:     0,
			VerificationFeeDiscount: 6000, // 60% discount
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)

		updatedParticipant, err := k.GetParticipantByID(sdkCtx, vgParticipantID)
		require.NoError(t, err)
		require.Equal(t, uint64(6000), updatedParticipant.VerificationFeeDiscount)
	})

	// 25. Test VERIFIER in GRANTOR mode exceeding validator's verification_fee_discount
	t.Run("VERIFIER exceeding validator verification_fee_discount", func(t *testing.T) {
		// Create validator with verification_fee_discount
		vgAddr2 := sdk.AccAddress([]byte("vg_disc_validato")).String()
		vgValidator2 := types.Participant{
			SchemaId:                4,
			Role:                    types.ParticipantRole_VERIFIER_GRANTOR,
			CorporationId:           trkKeeper.RegisterCorp(vgAddr2),
			Created:                 &now,
			Adjusted:                &now,
			Modified:                &now,
			OpState:                 types.OnboardingState_VALIDATED,
			VerificationFeeDiscount: 5000, // 50% discount
			EffectiveFrom:           &pastTime,
		}
		vgValidator2ID, err := k.CreateParticipant(sdkCtx, vgValidator2)
		require.NoError(t, err)

		verParticipant := types.Participant{
			SchemaId:               4,
			Role:                   types.ParticipantRole_VERIFIER,
			CorporationId:          trkKeeper.RegisterCorp(sdk.AccAddress([]byte("ver_exceed_addr")).String()),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: vgValidator2ID,
			OpState:                types.OnboardingState_PENDING,
		}
		verParticipantID, err := k.CreateParticipant(sdkCtx, verParticipant)
		require.NoError(t, err)

		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:             vgAddr2,
			Signer:                  vgAddr2,
			Id:                      verParticipantID,
			ValidationFees:          10,
			IssuanceFees:            5,
			VerificationFees:        3,
			EffectiveUntil:          &futureTime,
			OpSummaryDigest:         "sha384-validDigest",
			IssuanceFeeDiscount:     0,
			VerificationFeeDiscount: 7000, // 70% exceeds validator's 50%
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "cannot exceed validator's discount")
		require.Nil(t, resp)
	})

	// 26. Test overlap check skips revoked participants
	t.Run("Overlap check skips revoked participants", func(t *testing.T) {
		skipAddr := sdk.AccAddress([]byte("overlap_skip_addr")).String()
		revokedTime := now.Add(-1 * time.Hour)
		// Create a revoked participant (should be skipped in overlap check)
		revokedParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(skipAddr),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_VALIDATED,
			EffectiveFrom:          &pastTime,
			EffectiveUntil:         nil, // Never expires, but it's revoked
			Revoked:                &revokedTime,
		}
		_, err := k.CreateParticipant(sdkCtx, revokedParticipant)
		require.NoError(t, err)

		// This new participant should NOT conflict with the revoked one
		newParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(skipAddr),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
		}
		newParticipantID, err := k.CreateParticipant(sdkCtx, newParticipant)
		require.NoError(t, err)

		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:      validatorAddr,
			Signer:           validatorAddr,
			Id:               newParticipantID,
			ValidationFees:   10,
			IssuanceFees:     5,
			VerificationFees: 3,
			EffectiveUntil:   &futureTime,
			OpSummaryDigest:  "sha384-validDigest",
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)
	})

	// 27. Test verification_fee_discount exceeds maximum
	t.Run("Verification_fee_discount exceeds maximum", func(t *testing.T) {
		vfdAddr := sdk.AccAddress([]byte("vfd_max_creator")).String()
		grantorParticipant := types.Participant{
			SchemaId:      4,
			Role:          types.ParticipantRole_VERIFIER_GRANTOR,
			CorporationId: trkKeeper.RegisterCorp(vfdAddr),
			Created:       &now,
			Adjusted:      &now,
			Modified:      &now,
			ValidatorParticipantId: func() uint64 {
				// Reuse a schema 4 validator
				vAddr := sdk.AccAddress([]byte("vfd_max_validato")).String()
				v := types.Participant{
					SchemaId:      4,
					Role:          types.ParticipantRole_VERIFIER_GRANTOR,
					CorporationId: trkKeeper.RegisterCorp(vAddr),
					Created:       &now,
					Adjusted:      &now,
					Modified:      &now,
					OpState:       types.OnboardingState_VALIDATED,
					EffectiveFrom: &pastTime,
				}
				id, _ := k.CreateParticipant(sdkCtx, v)
				return id
			}(),
			OpState: types.OnboardingState_PENDING,
		}
		grantorParticipantID, err := k.CreateParticipant(sdkCtx, grantorParticipant)
		require.NoError(t, err)

		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:             sdk.AccAddress([]byte("vfd_max_validato")).String(),
			Signer:                  sdk.AccAddress([]byte("vfd_max_validato")).String(),
			Id:                      grantorParticipantID,
			ValidationFees:          10,
			IssuanceFees:            5,
			VerificationFees:        3,
			EffectiveUntil:          &futureTime,
			OpSummaryDigest:         "sha384-validDigest",
			IssuanceFeeDiscount:     0,
			VerificationFeeDiscount: 10001, // Exceeds maximum
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "cannot exceed")
		require.Nil(t, resp)
	})

	// 28. Test renewal discount for verification_fee_discount must match
	t.Run("Renewal verification_fee_discount must match existing", func(t *testing.T) {
		rvdAddr := sdk.AccAddress([]byte("ren_vfd_creator")).String()
		effectiveFrom := now.Add(-90 * 24 * time.Hour)
		currentEffUntil := now.Add(-1 * time.Hour)
		renewalParticipant := types.Participant{
			SchemaId:      4,
			Role:          types.ParticipantRole_VERIFIER_GRANTOR,
			CorporationId: trkKeeper.RegisterCorp(rvdAddr),
			Created:       &now,
			Adjusted:      &now,
			Modified:      &now,
			ValidatorParticipantId: func() uint64 {
				vAddr := sdk.AccAddress([]byte("rvd_validator_ad")).String()
				v := types.Participant{
					SchemaId:      4,
					Role:          types.ParticipantRole_VERIFIER_GRANTOR,
					CorporationId: trkKeeper.RegisterCorp(vAddr),
					Created:       &now,
					Adjusted:      &now,
					Modified:      &now,
					OpState:       types.OnboardingState_VALIDATED,
					EffectiveFrom: &pastTime,
				}
				id, _ := k.CreateParticipant(sdkCtx, v)
				return id
			}(),
			OpState:                 types.OnboardingState_PENDING,
			EffectiveFrom:           &effectiveFrom,
			EffectiveUntil:          &currentEffUntil,
			ValidationFees:          10,
			IssuanceFees:            5,
			VerificationFees:        3,
			VerificationFeeDiscount: 4000, // Existing 40%
		}
		participantID, err := k.CreateParticipant(sdkCtx, renewalParticipant)
		require.NoError(t, err)

		msg := &types.MsgSetParticipantOPToValidated{
			Corporation:             sdk.AccAddress([]byte("rvd_validator_ad")).String(),
			Signer:                  sdk.AccAddress([]byte("rvd_validator_ad")).String(),
			Id:                      participantID,
			ValidationFees:          10,
			IssuanceFees:            5,
			VerificationFees:        3,
			EffectiveUntil:          &futureTime,
			OpSummaryDigest:         "sha384-validDigest",
			IssuanceFeeDiscount:     0,
			VerificationFeeDiscount: 6000, // Different from existing 4000
		}

		resp, err := ms.SetParticipantOPToValidated(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "verification_fee_discount cannot be changed during renewal")
		require.Nil(t, resp)
	})
}

// Test AUTHZ-CHECK failure for SetParticipantOPToValidated
func TestSetParticipantVPToValidated_AuthzCheckFailure(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, delKeeper := setupMsgServerWithDelegation(t)
	_ = trkKeeper
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	validatorAddr := sdk.AccAddress([]byte("test_validator")).String()
	delegateAddr := sdk.AccAddress([]byte("test_delegate")).String()
	creatorAddr := sdk.AccAddress([]byte("test_creator")).String()

	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)
	futureTime := now.Add(365 * 24 * time.Hour)

	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	// Create validator participant
	validatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(validatorAddr),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime,
	}
	validatorParticipantID, err := k.CreateParticipant(sdkCtx, validatorParticipant)
	require.NoError(t, err)

	// Create participant to validate
	pendingParticipant := types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(creatorAddr),
		Created:                &now,
		Adjusted:               &now,
		Modified:               &now,
		ValidatorParticipantId: validatorParticipantID,
		OpState:                types.OnboardingState_PENDING,
	}
	participantID, err := k.CreateParticipant(sdkCtx, pendingParticipant)
	require.NoError(t, err)

	// Set delegation keeper to return error
	delKeeper.ErrToReturn = detypes.ErrAuthzNotFound

	msg := &types.MsgSetParticipantOPToValidated{
		Corporation:      validatorAddr,
		Signer:           delegateAddr,
		Id:               participantID,
		ValidationFees:   10,
		IssuanceFees:     5,
		VerificationFees: 3,
		EffectiveUntil:   &futureTime,
		OpSummaryDigest:  "sha384-validDigest",
	}

	resp, err := ms.SetParticipantOPToValidated(ctx, msg)
	require.Error(t, err)
	require.Contains(t, err.Error(), "authorization check failed")
	requireCode(t, err, detypes.ErrAuthzNotFound)
	require.Nil(t, resp)

	// Reset to allow and verify it works
	delKeeper.ErrToReturn = nil

	// Need to use validatorAddr as authority (not creatorAddr) since validator participant authority check
	resp, err = ms.SetParticipantOPToValidated(ctx, msg)
	require.NoError(t, err)
	require.NotNil(t, resp)
}

// On the group-proposal path the validator corporation validates alone: no
// delegate or VS operator check, no spend.
func TestSetParticipantVPToValidated_GroupPath(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, delKeeper := setupMsgServerWithDelegation(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx).WithBlockTime(time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC))
	ctx = sdkCtx
	validatorAddr := sdk.AccAddress([]byte("test_validator")).String()
	creatorAddr := sdk.AccAddress([]byte("test_creator")).String()
	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)
	futureTime := now.Add(365 * 24 * time.Hour)

	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	validatorID, err := k.CreateParticipant(sdkCtx, types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(validatorAddr),
		Created:       &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime,
	})
	require.NoError(t, err)
	participantID, err := k.CreateParticipant(sdkCtx, types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(creatorAddr),
		Created:                &now,
		Modified:               &now,
		ValidatorParticipantId: validatorID,
		OpState:                types.OnboardingState_PENDING,
		OpCurrentDeposit:       10,
	})
	require.NoError(t, err)

	delKeeper.DelegateAuthErr = fmt.Errorf("delegate not authorized")
	delKeeper.VSOperatorAuthErr = fmt.Errorf("not a vs operator")
	msg := &types.MsgSetParticipantOPToValidated{
		Corporation:     validatorAddr,
		Signer:          validatorAddr,
		Id:              participantID,
		EffectiveUntil:  &futureTime,
		OpSummaryDigest: "sha384-validDigest",
	}
	_, err = ms.SetParticipantOPToValidated(ctx, msg)
	require.NoError(t, err)
	require.Empty(t, delKeeper.DelegateAuthCorpIDs)
	require.Empty(t, delKeeper.VSOACheckMsgTypes)
	require.Empty(t, delKeeper.DelegateSpendCalls)
	keepertest.RequireEventMsg(t, ctx, types.EventTypeSetParticipantOPToValidated, msg)
}

// TestMsgServerCreateRootParticipant is superseded by TestCreateRootParticipant which has
// comprehensive coverage of all spec checks including overlap and AUTHZ.
// Keeping as a simple smoke test with updated field names.
func TestMsgServerCreateRootParticipant(t *testing.T) {
	k, ms, mockCsKeeper, trkKeeper, ctx := setupMsgServer(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	authority := sdk.AccAddress([]byte("test_creator________")).String()
	delegate := authority
	validDid := "did:example:123456789abcdefghi"

	trID := trkKeeper.CreateMockEcosystem(authority, validDid)
	mockCsKeeper.UpdateMockCredentialSchema(1, trID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	blockTime := time.Date(2023, 6, 1, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	now := sdkCtx.BlockTime()
	futureTime := now.Add(1 * time.Hour)
	farFuture := now.Add(24 * time.Hour)

	// Valid creation
	resp, err := ms.CreateRootParticipant(ctx, &types.MsgCreateRootParticipant{
		Corporation: authority, Signer: delegate,
		SchemaId: 1, Did: validDid,
		ValidationFees: 100, IssuanceFees: 50, VerificationFees: 25,
		EffectiveFrom: &futureTime, EffectiveUntil: &farFuture,
	})
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.Equal(t, uint64(1), resp.Id)

	participant, err := k.GetParticipantByID(sdkCtx, resp.Id)
	require.NoError(t, err)
	require.Equal(t, uint64(1), participant.SchemaId)
	require.Equal(t, validDid, participant.Did)
	require.NotZero(t, participant.CorporationId)
	// [MOD-PP-MSG-7-3] spec: participant.type is hardcoded to ECOSYSTEM.
	require.Equal(t, types.ParticipantRole_ECOSYSTEM, participant.Role)
	require.Equal(t, uint64(100), participant.ValidationFees)
	require.Equal(t, uint64(50), participant.IssuanceFees)
	require.Equal(t, uint64(25), participant.VerificationFees)
	require.Equal(t, uint64(0), participant.Deposit)
	require.NotNil(t, participant.Created)
	require.NotNil(t, participant.Modified)
}

func TestCancelParticipantVPLastRequest(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx := setupMsgServer(t)
	_ = trkKeeper
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	// Set specific block time for consistent testing
	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	creator := sdk.AccAddress([]byte("test_creator")).String()
	validatorAddr := sdk.AccAddress([]byte("test_validator")).String()
	otherAddr := sdk.AccAddress([]byte("other_user")).String()

	// Create mock credential schema
	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()

	// Create validator participant
	validatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(validatorAddr),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
	}
	validatorParticipantID, err := k.CreateParticipant(sdkCtx, validatorParticipant)
	require.NoError(t, err)

	// [MOD-PP-MSG-6-3] spec: when op_exp is null (never validated),
	// set op_state to TERMINATED. The participant row is retained.
	t.Run("Valid cancellation - never validated before", func(t *testing.T) {
		neverAddr := sdk.AccAddress([]byte("never_val_cancel")).String()
		neverValidatedParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(neverAddr),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
			OpCurrentFees:          0,
			OpCurrentDeposit:       0,
		}
		participantID, err := k.CreateParticipant(sdkCtx, neverValidatedParticipant)
		require.NoError(t, err)

		msg := &types.MsgCancelParticipantOPLastRequest{
			Corporation: neverAddr,
			Signer:      neverAddr,
			Id:          participantID,
		}

		resp, err := ms.CancelParticipantOPLastRequest(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)
		keepertest.RequireEventMsg(t, ctx, types.EventTypeCancelParticipantOPLastRequest, msg)

		// Participant is retained and transitioned to TERMINATED.
		got, err := k.GetParticipantByID(sdkCtx, participantID)
		require.NoError(t, err)
		require.Equal(t, types.OnboardingState_TERMINATED, got.OpState)
	})

	// 2. Valid cancellation - previously validated (renewal: EffectiveFrom set → VALIDATED)
	t.Run("Valid cancellation - previously validated", func(t *testing.T) {
		prevAddr := sdk.AccAddress([]byte("prev_val_cancel")).String()
		pastTime := now.Add(-1 * time.Hour)
		futureTime := now.Add(24 * time.Hour)
		previouslyValidatedParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(prevAddr),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
			OpExp:                  &futureTime, // Has a previous validation
			EffectiveFrom:          &pastTime,   // Renewal: was previously activated
			OpCurrentFees:          0,
			OpCurrentDeposit:       0,
		}
		participantID, err := k.CreateParticipant(sdkCtx, previouslyValidatedParticipant)
		require.NoError(t, err)

		msg := &types.MsgCancelParticipantOPLastRequest{
			Corporation: prevAddr,
			Signer:      prevAddr,
			Id:          participantID,
		}

		resp, err := ms.CancelParticipantOPLastRequest(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)

		participant, err := k.GetParticipantByID(sdkCtx, participantID)
		require.NoError(t, err)
		require.Equal(t, types.OnboardingState_VALIDATED, participant.OpState)
		require.Equal(t, uint64(0), participant.OpCurrentFees)
		require.Equal(t, uint64(0), participant.OpCurrentDeposit)
	})

	// 3. Invalid - participant not found
	t.Run("Invalid - participant not found", func(t *testing.T) {
		msg := &types.MsgCancelParticipantOPLastRequest{
			Corporation: creator,
			Signer:      creator,
			Id:          9999,
		}

		resp, err := ms.CancelParticipantOPLastRequest(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "participant not found")
		require.Nil(t, resp)
	})

	// 4. Invalid - wrong authority
	t.Run("Invalid - wrong authority", func(t *testing.T) {
		wrongAuthParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
		}
		participantID, err := k.CreateParticipant(sdkCtx, wrongAuthParticipant)
		require.NoError(t, err)

		msg := &types.MsgCancelParticipantOPLastRequest{
			Corporation: otherAddr, // Not the participant authority
			Signer:      otherAddr,
			Id:          participantID,
		}

		resp, err := ms.CancelParticipantOPLastRequest(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "corporation is not the participant's corporation")
		require.Nil(t, resp)
	})

	// 5. Invalid - not in PENDING state
	t.Run("Invalid - not in PENDING state", func(t *testing.T) {
		notPendingParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_VALIDATED,
		}
		participantID, err := k.CreateParticipant(sdkCtx, notPendingParticipant)
		require.NoError(t, err)

		msg := &types.MsgCancelParticipantOPLastRequest{
			Corporation: creator,
			Signer:      creator,
			Id:          participantID,
		}

		resp, err := ms.CancelParticipantOPLastRequest(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "participant must be in PENDING state")
		require.Nil(t, resp)
	})

	// 6. Invalid - slashed and not repaid
	t.Run("Invalid - slashed and not repaid", func(t *testing.T) {
		slashedTime := now.Add(-1 * time.Hour)
		slashedParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(creator),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
			Slashed:                &slashedTime, // Slashed
			// Repaid is nil (not repaid)
		}
		participantID, err := k.CreateParticipant(sdkCtx, slashedParticipant)
		require.NoError(t, err)

		msg := &types.MsgCancelParticipantOPLastRequest{
			Corporation: creator,
			Signer:      creator,
			Id:          participantID,
		}

		resp, err := ms.CancelParticipantOPLastRequest(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "slashed and not repaid")
		require.Nil(t, resp)
	})

	// 7. Valid - slashed but repaid (allowed), first-time VP → participant deleted
	t.Run("Valid - slashed and repaid is allowed", func(t *testing.T) {
		repaidAddr := sdk.AccAddress([]byte("repaid_cancel_ad")).String()
		slashedTime := now.Add(-2 * time.Hour)
		repaidTime := now.Add(-1 * time.Hour)
		repaidParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(repaidAddr),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
			Slashed:                &slashedTime,
			Repaid:                 &repaidTime, // Repaid
			OpCurrentFees:          0,
			OpCurrentDeposit:       0,
		}
		participantID, err := k.CreateParticipant(sdkCtx, repaidParticipant)
		require.NoError(t, err)

		msg := &types.MsgCancelParticipantOPLastRequest{
			Corporation: repaidAddr,
			Signer:      repaidAddr,
			Id:          participantID,
		}

		resp, err := ms.CancelParticipantOPLastRequest(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)

		// [MOD-PP-MSG-6-3] Never-validated participant transitions to TERMINATED; row retained.
		got, err := k.GetParticipantByID(sdkCtx, participantID)
		require.NoError(t, err)
		require.Equal(t, types.OnboardingState_TERMINATED, got.OpState)
	})

	// 8. Valid cancellation with zero fees (no transfer needed)
	t.Run("Valid cancellation with zero fees", func(t *testing.T) {
		zeroFeesAddr := sdk.AccAddress([]byte("zero_fees_cancel")).String()
		zeroFeesParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(zeroFeesAddr),
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
			OpCurrentFees:          0,
			OpCurrentDeposit:       0,
		}
		participantID, err := k.CreateParticipant(sdkCtx, zeroFeesParticipant)
		require.NoError(t, err)

		msg := &types.MsgCancelParticipantOPLastRequest{
			Corporation: zeroFeesAddr,
			Signer:      zeroFeesAddr,
			Id:          participantID,
		}

		resp, err := ms.CancelParticipantOPLastRequest(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)
	})
}

// TestCancelParticipantVPLastRequest_AuthzCheckFailure tests AUTHZ-CHECK for CancelParticipantOPLastRequest
func TestCancelParticipantVPLastRequest_AuthzCheckFailure(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, delKeeper := setupMsgServerWithDelegation(t)
	_ = trkKeeper
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	creatorAddr := sdk.AccAddress([]byte("test_creator")).String()
	delegateAddr := sdk.AccAddress([]byte("test_delegate")).String()
	validatorAddr := sdk.AccAddress([]byte("test_validator")).String()

	now := sdkCtx.BlockTime()

	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	validatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(validatorAddr),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
	}
	validatorParticipantID, err := k.CreateParticipant(sdkCtx, validatorParticipant)
	require.NoError(t, err)

	pendingParticipant := types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(creatorAddr),
		Created:                &now,
		Adjusted:               &now,
		Modified:               &now,
		ValidatorParticipantId: validatorParticipantID,
		OpState:                types.OnboardingState_PENDING,
	}
	participantID, err := k.CreateParticipant(sdkCtx, pendingParticipant)
	require.NoError(t, err)

	// Set delegation keeper to return error
	delKeeper.ErrToReturn = fmt.Errorf("delegate not authorized")

	msg := &types.MsgCancelParticipantOPLastRequest{
		Corporation: creatorAddr,
		Signer:      delegateAddr,
		Id:          participantID,
	}

	resp, err := ms.CancelParticipantOPLastRequest(ctx, msg)
	require.Error(t, err)
	require.Contains(t, err.Error(), "authorization check failed")
	require.Contains(t, err.Error(), "delegate not authorized")
	require.Nil(t, resp)

	// Reset and verify it works
	delKeeper.ErrToReturn = nil
	resp, err = ms.CancelParticipantOPLastRequest(ctx, msg)
	require.NoError(t, err)
	require.NotNil(t, resp)
}

// TestAdjustParticipant tests the SetParticipantEffectiveUntil message server function
func TestAdjustParticipant(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx := setupMsgServer(t)
	_ = trkKeeper
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	// Set specific block time for consistent testing
	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	authority := sdk.AccAddress([]byte("test_authority__")).String()
	delegateAddr := sdk.AccAddress([]byte("test_delegate___")).String()
	validatorAddr := sdk.AccAddress([]byte("test_validator__")).String()
	ecosystemAddr := sdk.AccAddress([]byte("trust_registry__")).String()
	wrongAddr := sdk.AccAddress([]byte("wrong_authority_")).String()

	// Create distinct mock credential schemas to avoid overlap between test participants.
	// Each participant uses a unique schema_id so the overlap check doesn't fire across test cases.
	for i := uint64(1); i <= 10; i++ {
		csKeeper.CreateMockCredentialSchema(i,
			cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
			cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	}

	now := sdkCtx.BlockTime()
	currentEffectiveUntil := now.Add(30 * 24 * time.Hour) // 30 days in the future
	futureVpExp := now.Add(365 * 24 * time.Hour)          // 1 year in the future
	pastTime := now.Add(-1 * time.Hour)                   // Set effective_from to past to make it ACTIVE

	// Create validator participant (ISSUER_GRANTOR) — schema 1
	validatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(validatorAddr),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime,
	}
	validatorParticipantID, err := k.CreateParticipant(sdkCtx, validatorParticipant)
	require.NoError(t, err)

	// Create a VP managed participant to adjust — schema 2
	applicantParticipant := types.Participant{
		SchemaId:               2,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(authority),
		Created:                &now,
		Adjusted:               &now,
		Modified:               &now,
		EffectiveUntil:         &currentEffectiveUntil,
		ValidatorParticipantId: validatorParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		OpExp:                  &futureVpExp,
		EffectiveFrom:          &pastTime,
	}
	applicantParticipantID, err := k.CreateParticipant(sdkCtx, applicantParticipant)
	require.NoError(t, err)

	// Create an ECOSYSTEM participant — schema 3
	ecosystemParticipant := types.Participant{
		SchemaId:       3,
		Role:           types.ParticipantRole_ECOSYSTEM,
		CorporationId:  trkKeeper.RegisterCorp(ecosystemAddr),
		Created:        &now,
		Adjusted:       &now,
		Modified:       &now,
		EffectiveUntil: &currentEffectiveUntil,
		OpState:        types.OnboardingState_VALIDATED,
		EffectiveFrom:  &pastTime,
	}
	ecosystemParticipantID, err := k.CreateParticipant(sdkCtx, ecosystemParticipant)
	require.NoError(t, err)

	// Create a participant for the "wrong authority" test — schema 4
	wrongAuthTestParticipant := types.Participant{
		SchemaId:               4,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(authority),
		Created:                &now,
		Adjusted:               &now,
		Modified:               &now,
		EffectiveUntil:         &currentEffectiveUntil,
		ValidatorParticipantId: validatorParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		OpExp:                  &futureVpExp,
		EffectiveFrom:          &pastTime,
	}
	wrongAuthTestParticipantID, err := k.CreateParticipant(sdkCtx, wrongAuthTestParticipant)
	require.NoError(t, err)

	// Create a participant with NULL effective_until — schema 5
	nullEffectiveUntilParticipant := types.Participant{
		SchemaId:               5,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(authority),
		Created:                &now,
		Adjusted:               &now,
		Modified:               &now,
		EffectiveUntil:         nil,
		ValidatorParticipantId: validatorParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		OpExp:                  &futureVpExp,
		EffectiveFrom:          &pastTime,
	}
	nullEffectiveUntilParticipantID, err := k.CreateParticipant(sdkCtx, nullEffectiveUntilParticipant)
	require.NoError(t, err)

	// Create an ecosystem participant with NULL effective_until — schema 6
	nullEffectiveUntilEcosystemParticipant := types.Participant{
		SchemaId:       6,
		Role:           types.ParticipantRole_ECOSYSTEM,
		CorporationId:  trkKeeper.RegisterCorp(ecosystemAddr),
		Created:        &now,
		Adjusted:       &now,
		Modified:       &now,
		EffectiveUntil: nil,
		OpState:        types.OnboardingState_VALIDATED,
		EffectiveFrom:  &pastTime,
	}
	nullEffectiveUntilEcosystemParticipantID, err := k.CreateParticipant(sdkCtx, nullEffectiveUntilEcosystemParticipant)
	require.NoError(t, err)

	// Create participant for past effective_until test — schema 7
	nullEffUntilPastTestParticipant := types.Participant{
		SchemaId:               7,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(authority),
		Created:                &now,
		Adjusted:               &now,
		Modified:               &now,
		EffectiveUntil:         nil,
		ValidatorParticipantId: validatorParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		OpExp:                  &futureVpExp,
		EffectiveFrom:          &pastTime,
	}
	nullEffUntilPastTestParticipantID, err := k.CreateParticipant(sdkCtx, nullEffUntilPastTestParticipant)
	require.NoError(t, err)

	// Create participant for reduce effective_until test — schema 8
	reduceParticipant := types.Participant{
		SchemaId:               8,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(authority),
		Created:                &now,
		Modified:               &now,
		EffectiveUntil:         &currentEffectiveUntil, // 30 days
		ValidatorParticipantId: validatorParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		OpExp:                  &futureVpExp,
		EffectiveFrom:          &pastTime,
	}
	reduceParticipantID, err := k.CreateParticipant(sdkCtx, reduceParticipant)
	require.NoError(t, err)

	newEffectiveUntil := now.Add(60 * 24 * time.Hour)     // 60 days in the future
	pastEffectiveUntil := now.Add(-1 * 24 * time.Hour)    // 1 day in the past
	tooFarEffectiveUntil := now.Add(500 * 24 * time.Hour) // Past VP expiration
	equalToNowEffectiveUntil := now                       // Equal to now (should fail)
	reducedEffectiveUntil := now.Add(15 * 24 * time.Hour) // 15 days — less than current 30 days

	testCases := []struct {
		name       string
		msg        *types.MsgSetParticipantEffectiveUntil
		expectErr  bool
		errMessage string
	}{
		{
			name: "Valid adjustment by validator authority (VP managed)",
			msg: &types.MsgSetParticipantEffectiveUntil{
				Corporation:    validatorAddr,
				Signer:         delegateAddr,
				Id:             applicantParticipantID,
				EffectiveUntil: &newEffectiveUntil,
			},
			expectErr: false,
		},
		{
			name: "Valid adjustment by ecosystem authority",
			msg: &types.MsgSetParticipantEffectiveUntil{
				Corporation:    ecosystemAddr,
				Signer:         delegateAddr,
				Id:             ecosystemParticipantID,
				EffectiveUntil: &newEffectiveUntil,
			},
			expectErr: false,
		},
		{
			name: "Invalid - participant not found",
			msg: &types.MsgSetParticipantEffectiveUntil{
				Corporation:    validatorAddr,
				Signer:         delegateAddr,
				Id:             9999,
				EffectiveUntil: &newEffectiveUntil,
			},
			expectErr:  true,
			errMessage: "participant not found",
		},
		{
			name: "Invalid - effective_until in the past",
			msg: &types.MsgSetParticipantEffectiveUntil{
				Corporation:    validatorAddr,
				Signer:         delegateAddr,
				Id:             applicantParticipantID,
				EffectiveUntil: &pastEffectiveUntil,
			},
			expectErr:  true,
			errMessage: "effective_until must be greater than current timestamp",
		},
		{
			name: "Invalid - effective_until equal to now",
			msg: &types.MsgSetParticipantEffectiveUntil{
				Corporation:    validatorAddr,
				Signer:         delegateAddr,
				Id:             applicantParticipantID,
				EffectiveUntil: &equalToNowEffectiveUntil,
			},
			expectErr:  true,
			errMessage: "effective_until must be greater than current timestamp",
		},
		{
			name: "Invalid - effective_until beyond validation expiration (VP managed)",
			msg: &types.MsgSetParticipantEffectiveUntil{
				Corporation:    validatorAddr,
				Signer:         delegateAddr,
				Id:             applicantParticipantID,
				EffectiveUntil: &tooFarEffectiveUntil,
			},
			expectErr:  true,
			errMessage: "effective_until cannot be after validation expiration",
		},
		{
			name: "Invalid - wrong authority (VP managed)",
			msg: &types.MsgSetParticipantEffectiveUntil{
				Corporation:    wrongAddr,
				Signer:         delegateAddr,
				Id:             wrongAuthTestParticipantID,
				EffectiveUntil: &newEffectiveUntil,
			},
			expectErr:  true,
			errMessage: "corporation is not the validator participant's corporation",
		},
		{
			name: "Valid - adjust participant with NULL effective_until (VP managed)",
			msg: &types.MsgSetParticipantEffectiveUntil{
				Corporation:    validatorAddr,
				Signer:         delegateAddr,
				Id:             nullEffectiveUntilParticipantID,
				EffectiveUntil: &newEffectiveUntil,
			},
			expectErr: false,
		},
		{
			name: "Valid - adjust participant with NULL effective_until (ecosystem)",
			msg: &types.MsgSetParticipantEffectiveUntil{
				Corporation:    ecosystemAddr,
				Signer:         delegateAddr,
				Id:             nullEffectiveUntilEcosystemParticipantID,
				EffectiveUntil: &newEffectiveUntil,
			},
			expectErr: false,
		},
		{
			name: "Invalid - effective_until in the past (NULL current effective_until)",
			msg: &types.MsgSetParticipantEffectiveUntil{
				Corporation:    validatorAddr,
				Signer:         delegateAddr,
				Id:             nullEffUntilPastTestParticipantID,
				EffectiveUntil: &pastEffectiveUntil,
			},
			expectErr:  true,
			errMessage: "effective_until must be greater than current timestamp",
		},
		{
			name: "Valid - reduce effective_until (v4 allows reduction)",
			msg: &types.MsgSetParticipantEffectiveUntil{
				Corporation:    validatorAddr,
				Signer:         delegateAddr,
				Id:             reduceParticipantID,
				EffectiveUntil: &reducedEffectiveUntil,
			},
			expectErr: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := ms.SetParticipantEffectiveUntil(ctx, tc.msg)

			if tc.expectErr {
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.errMessage)
				require.Nil(t, resp)
			} else {
				require.NoError(t, err)
				require.NotNil(t, resp)

				// Verify participant was adjusted
				participant, err := k.GetParticipantByID(sdkCtx, tc.msg.Id)
				require.NoError(t, err)
				require.Equal(t, tc.msg.EffectiveUntil.Unix(), participant.EffectiveUntil.Unix())
				require.NotNil(t, participant.Adjusted)
				require.NotNil(t, participant.Modified)
			}
		})
	}
}

// TestRevokeParticipant tests the RevokeParticipant message server function
func TestRevokeParticipant(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx := setupMsgServer(t)
	_ = trkKeeper
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	// Set specific block time for consistent testing
	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	authority := sdk.AccAddress([]byte("test_authority__")).String()
	delegateAddr := sdk.AccAddress([]byte("test_delegate___")).String()
	validatorAddr := sdk.AccAddress([]byte("test_validator__")).String()
	wrongAddr := sdk.AccAddress([]byte("wrong_authority_")).String()

	// Create mock credential schema
	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	csKeeper.CreateMockCredentialSchema(2,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour) // Set effective_from to past relative to block time to make it ACTIVE

	// Create validator participant — schema 1
	validatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(validatorAddr),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime,
	}
	validatorParticipantID, err := k.CreateParticipant(sdkCtx, validatorParticipant)
	require.NoError(t, err)

	// Create a participant to revoke — schema 2
	applicantParticipant := types.Participant{
		SchemaId:               2,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(authority),
		Created:                &now,
		Adjusted:               &now,
		Modified:               &now,
		ValidatorParticipantId: validatorParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		EffectiveFrom:          &pastTime,
	}
	applicantParticipantID, err := k.CreateParticipant(sdkCtx, applicantParticipant)
	require.NoError(t, err)

	// Create another participant for the wrong-authority test — schema 2
	wrongAuthParticipant := types.Participant{
		SchemaId:               2,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(authority),
		Created:                &now,
		Adjusted:               &now,
		Modified:               &now,
		ValidatorParticipantId: validatorParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		EffectiveFrom:          &pastTime,
	}
	wrongAuthParticipantID, err := k.CreateParticipant(sdkCtx, wrongAuthParticipant)
	require.NoError(t, err)

	testCases := []struct {
		name       string
		msg        *types.MsgRevokeParticipant
		expectErr  bool
		errMessage string
	}{
		{
			name: "Valid revocation by validator ancestor",
			msg: &types.MsgRevokeParticipant{
				Corporation: validatorAddr,
				Signer:      delegateAddr,
				Id:          applicantParticipantID,
			},
			expectErr: false,
		},
		{
			name: "Invalid - participant not found",
			msg: &types.MsgRevokeParticipant{
				Corporation: validatorAddr,
				Signer:      delegateAddr,
				Id:          9999,
			},
			expectErr:  true,
			errMessage: "participant not found",
		},
		{
			name: "Invalid - wrong authority (not validator, not self, not TR controller)",
			msg: &types.MsgRevokeParticipant{
				Corporation: wrongAddr,
				Signer:      delegateAddr,
				Id:          wrongAuthParticipantID,
			},
			expectErr:  true,
			errMessage: "corporation is not authorized to revoke this participant",
		},
		{
			name: "Valid self revocation through the group-proposal path",
			msg: &types.MsgRevokeParticipant{
				Corporation: authority,
				Signer:      authority,
				Id:          wrongAuthParticipantID,
			},
			expectErr: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := ms.RevokeParticipant(ctx, tc.msg)

			if tc.expectErr {
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.errMessage)
				require.Nil(t, resp)
			} else {
				require.NoError(t, err)
				require.NotNil(t, resp)

				// Verify participant was revoked
				participant, err := k.GetParticipantByID(sdkCtx, tc.msg.Id)
				require.NoError(t, err)
				require.NotNil(t, participant.Revoked)
				if tc.msg.Signer == tc.msg.Corporation {
					keepertest.RequireEventMsg(t, ctx, types.EventTypeRevokeParticipant, tc.msg)
				} else {
					keepertest.RequireEventMsg(t, ctx, types.EventTypeRevokeParticipant, nil)
				}
			}
		})
	}
}

func TestCreateOrUpdateParticipantSession(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, delKeeper := setupMsgServerWithDelegation(t)
	_ = trkKeeper
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	// Set specific block time for consistent testing
	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	authority := sdk.AccAddress([]byte("test_authority")).String()
	delegate := sdk.AccAddress([]byte("test_delegate")).String()
	otherAuthority := sdk.AccAddress([]byte("other_authority")).String()
	otherDelegate := sdk.AccAddress([]byte("other_delegate")).String()
	sessionUUID := uuid.New().String()

	// Create mock credential schema
	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour) // Set effective_from to past to make it ACTIVE

	// Create trust registry / ecosystem participant
	trustParticipant := types.Participant{
		SchemaId:         1,
		Role:             types.ParticipantRole_ECOSYSTEM,
		CorporationId:    trkKeeper.RegisterCorp(authority),
		Created:          &now,
		Adjusted:         &now,
		Modified:         &now,
		OpState:          types.OnboardingState_VALIDATED,
		ValidationFees:   10,
		IssuanceFees:     5,
		VerificationFees: 3,
		EffectiveFrom:    &pastTime,
	}
	trustParticipantID, err := k.CreateParticipant(sdkCtx, trustParticipant)
	require.NoError(t, err)

	issuerParticipant := types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(authority),
		VsOperator:             delegate,
		Created:                &now,
		Adjusted:               &now,
		Modified:               &now,
		ValidatorParticipantId: trustParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		EffectiveFrom:          &pastTime,
	}
	issuerParticipantID, err := k.CreateParticipant(sdkCtx, issuerParticipant)
	require.NoError(t, err)

	issuerParticipantNoAuthz := types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(authority),
		VsOperator:             delegate,
		Created:                &now,
		Adjusted:               &now,
		Modified:               &now,
		ValidatorParticipantId: trustParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		EffectiveFrom:          &pastTime,
	}
	issuerParticipantNoAuthzID, err := k.CreateParticipant(sdkCtx, issuerParticipantNoAuthz)
	require.NoError(t, err)

	// Create issuer participant with different vs_operator
	issuerParticipantDiffOp := types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(authority),
		VsOperator:             otherDelegate,
		Created:                &now,
		Adjusted:               &now,
		Modified:               &now,
		ValidatorParticipantId: trustParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		EffectiveFrom:          &pastTime,
	}
	issuerParticipantDiffOpID, err := k.CreateParticipant(sdkCtx, issuerParticipantDiffOp)
	require.NoError(t, err)

	// Create issuer participant with different authority
	issuerParticipantDiffAuth := types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(otherAuthority),
		VsOperator:             delegate,
		Created:                &now,
		Adjusted:               &now,
		Modified:               &now,
		ValidatorParticipantId: trustParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		EffectiveFrom:          &pastTime,
	}
	issuerParticipantDiffAuthID, err := k.CreateParticipant(sdkCtx, issuerParticipantDiffAuth)
	require.NoError(t, err)

	// Create expired issuer participant with different authority
	issuerParticipantExpired := issuerParticipantDiffAuth
	issuerParticipantExpired.EffectiveUntil = &pastTime
	issuerParticipantExpiredID, err := k.CreateParticipant(sdkCtx, issuerParticipantExpired)
	require.NoError(t, err)

	// Create verifier participant
	verifierParticipant := types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_VERIFIER,
		CorporationId:          trkKeeper.RegisterCorp(authority),
		VsOperator:             delegate,
		Created:                &now,
		Adjusted:               &now,
		Modified:               &now,
		ValidatorParticipantId: trustParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		EffectiveFrom:          &pastTime,
	}
	verifierParticipantID, err := k.CreateParticipant(sdkCtx, verifierParticipant)
	require.NoError(t, err)

	// Create verifier participant with different vs_operator
	verifierParticipantDiffOp := verifierParticipant
	verifierParticipantDiffOp.VsOperator = otherDelegate
	verifierParticipantDiffOpID, err := k.CreateParticipant(sdkCtx, verifierParticipantDiffOp)
	require.NoError(t, err)

	// Create verifier participant with different authority
	verifierParticipantDiffAuth := verifierParticipant
	verifierParticipantDiffAuth.CorporationId = trkKeeper.RegisterCorp(otherAuthority)
	verifierParticipantDiffAuthID, err := k.CreateParticipant(sdkCtx, verifierParticipantDiffAuth)
	require.NoError(t, err)

	// Create verifier and agent participants of another schema
	csKeeper.CreateMockCredentialSchema(2,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	otherSchemaVerifier := verifierParticipant
	otherSchemaVerifier.SchemaId = 2
	otherSchemaVerifierID, err := k.CreateParticipant(sdkCtx, otherSchemaVerifier)
	require.NoError(t, err)

	otherSchemaAgent := types.Participant{
		SchemaId:      2,
		Role:          types.ParticipantRole_ISSUER,
		CorporationId: trkKeeper.RegisterCorp(otherAuthority),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime,
	}
	otherSchemaAgentID, err := k.CreateParticipant(sdkCtx, otherSchemaAgent)
	require.NoError(t, err)

	// Create agent participant
	agentParticipant := types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(authority),
		Created:                &now,
		Adjusted:               &now,
		Modified:               &now,
		ValidatorParticipantId: issuerParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		EffectiveFrom:          &pastTime,
	}
	agentParticipantID, err := k.CreateParticipant(sdkCtx, agentParticipant)
	require.NoError(t, err)

	// Create wallet agent participant
	walletAgentParticipant := types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(authority),
		Created:                &now,
		Adjusted:               &now,
		Modified:               &now,
		ValidatorParticipantId: issuerParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		EffectiveFrom:          &pastTime,
	}
	walletAgentParticipantID, err := k.CreateParticipant(sdkCtx, walletAgentParticipant)
	require.NoError(t, err)

	testCases := []struct {
		name       string
		msg        *types.MsgCreateOrUpdateParticipantSession
		setupErr   error // set on delKeeper.ErrToReturn before test
		expectErr  bool
		errMessage string
	}{
		{
			name: "Happy path with issuer",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              authority,
				Signer:                   delegate,
				Id:                       sessionUUID,
				IssuerParticipantId:      issuerParticipantID,
				VerifierParticipantId:    0,
				AgentParticipantId:       agentParticipantID,
				WalletAgentParticipantId: walletAgentParticipantID,
			},
			expectErr: false,
		},
		{
			name: "Happy path with verifier",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              authority,
				Signer:                   delegate,
				Id:                       uuid.New().String(),
				IssuerParticipantId:      0,
				VerifierParticipantId:    verifierParticipantID,
				AgentParticipantId:       agentParticipantID,
				WalletAgentParticipantId: walletAgentParticipantID,
			},
			expectErr: false,
		},
		{
			name: "AUTHZ check failure",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              authority,
				Signer:                   delegate,
				Id:                       uuid.New().String(),
				IssuerParticipantId:      issuerParticipantID,
				VerifierParticipantId:    0,
				AgentParticipantId:       agentParticipantID,
				WalletAgentParticipantId: walletAgentParticipantID,
			},
			setupErr:   detypes.ErrVSOperatorAuthzNotFound,
			expectErr:  true,
			errMessage: "VS operator authorization check failed",
		},
		// Note: Invalid UUID is caught by ValidateBasic at SDK level, not in the handler
		{
			name: "Both participants missing",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              authority,
				Signer:                   delegate,
				Id:                       uuid.New().String(),
				IssuerParticipantId:      0,
				VerifierParticipantId:    0,
				AgentParticipantId:       agentParticipantID,
				WalletAgentParticipantId: walletAgentParticipantID,
			},
			expectErr:  true,
			errMessage: "at least one of issuer_participant_id or verifier_participant_id must be provided",
		},
		{
			name: "Issuer participant not found",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              authority,
				Signer:                   delegate,
				Id:                       uuid.New().String(),
				IssuerParticipantId:      9999,
				VerifierParticipantId:    0,
				AgentParticipantId:       agentParticipantID,
				WalletAgentParticipantId: walletAgentParticipantID,
			},
			expectErr:  true,
			errMessage: "issuer participant not found",
		},
		{
			name: "Issuer wrong type",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              authority,
				Signer:                   delegate,
				Id:                       uuid.New().String(),
				IssuerParticipantId:      trustParticipantID, // ECOSYSTEM type, not ISSUER
				VerifierParticipantId:    0,
				AgentParticipantId:       agentParticipantID,
				WalletAgentParticipantId: walletAgentParticipantID,
			},
			expectErr:  true,
			errMessage: "issuer participant must be ISSUER type",
		},
		{
			name: "Issuer vs_operator mismatch",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              authority,
				Signer:                   delegate, // does not match issuerParticipantDiffOp.VsOperator
				Id:                       uuid.New().String(),
				IssuerParticipantId:      issuerParticipantDiffOpID,
				VerifierParticipantId:    0,
				AgentParticipantId:       agentParticipantID,
				WalletAgentParticipantId: walletAgentParticipantID,
			},
			expectErr:  true,
			errMessage: "issuer participant vs_operator does not match vs_account",
		},
		{
			name: "Issuer authority mismatch",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              authority, // does not match issuerParticipantDiffAuth.Authority
				Signer:                   delegate,
				Id:                       uuid.New().String(),
				IssuerParticipantId:      issuerParticipantDiffAuthID,
				VerifierParticipantId:    0,
				AgentParticipantId:       agentParticipantID,
				WalletAgentParticipantId: walletAgentParticipantID,
			},
			expectErr:  true,
			errMessage: "issuer participant corporation does not match the message's corporation",
		},
		{
			name: "VS operator authz check fails on participant",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              authority,
				Signer:                   delegate,
				Id:                       uuid.New().String(),
				IssuerParticipantId:      issuerParticipantNoAuthzID,
				VerifierParticipantId:    0,
				AgentParticipantId:       agentParticipantID,
				WalletAgentParticipantId: walletAgentParticipantID,
			},
			setupErr:   fmt.Errorf("no VSOA record for participant"),
			expectErr:  true,
			errMessage: "VS operator authorization check failed",
		},
		{
			name: "Agent participant not found",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              authority,
				Signer:                   delegate,
				Id:                       uuid.New().String(),
				IssuerParticipantId:      issuerParticipantID,
				VerifierParticipantId:    0,
				AgentParticipantId:       9999,
				WalletAgentParticipantId: walletAgentParticipantID,
			},
			expectErr:  true,
			errMessage: "agent participant not found",
		},
		{
			name: "Wallet agent participant not found",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              authority,
				Signer:                   delegate,
				Id:                       uuid.New().String(),
				IssuerParticipantId:      issuerParticipantID,
				VerifierParticipantId:    0,
				AgentParticipantId:       agentParticipantID,
				WalletAgentParticipantId: 9999,
			},
			expectErr:  true,
			errMessage: "wallet agent participant not found",
		},
		{
			name: "Session update - authority mismatch",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              otherAuthority, // different from session creator
				Signer:                   delegate,
				Id:                       sessionUUID, // same ID as first test case (already created)
				IssuerParticipantId:      issuerParticipantDiffAuthID,
				VerifierParticipantId:    0,
				AgentParticipantId:       agentParticipantID,
				WalletAgentParticipantId: walletAgentParticipantID,
			},
			expectErr:  true,
			errMessage: "session corporation does not match",
		},
		{
			name: "Valid update of existing session",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              authority,
				Signer:                   delegate,
				Id:                       sessionUUID, // same ID as first test case (already created)
				IssuerParticipantId:      issuerParticipantID,
				VerifierParticipantId:    0,
				AgentParticipantId:       agentParticipantID,
				WalletAgentParticipantId: walletAgentParticipantID,
			},
			expectErr: false,
		},
		{
			name: "Happy path with issuer and verifier",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              authority,
				Signer:                   delegate,
				Id:                       uuid.New().String(),
				IssuerParticipantId:      issuerParticipantID,
				VerifierParticipantId:    verifierParticipantID,
				AgentParticipantId:       agentParticipantID,
				WalletAgentParticipantId: walletAgentParticipantID,
			},
			expectErr: false,
		},
		{
			name: "Verification with issuer of another vs_operator",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              authority,
				Signer:                   delegate,
				Id:                       uuid.New().String(),
				IssuerParticipantId:      issuerParticipantDiffOpID,
				VerifierParticipantId:    verifierParticipantID,
				AgentParticipantId:       agentParticipantID,
				WalletAgentParticipantId: walletAgentParticipantID,
			},
			expectErr: false,
		},
		{
			name: "Verification with issuer of another authority",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              authority,
				Signer:                   delegate,
				Id:                       uuid.New().String(),
				IssuerParticipantId:      issuerParticipantDiffAuthID,
				VerifierParticipantId:    verifierParticipantID,
				AgentParticipantId:       agentParticipantID,
				WalletAgentParticipantId: walletAgentParticipantID,
			},
			expectErr: false,
		},
		{
			name: "Verification with expired issuer of another authority",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              authority,
				Signer:                   delegate,
				Id:                       uuid.New().String(),
				IssuerParticipantId:      issuerParticipantExpiredID,
				VerifierParticipantId:    verifierParticipantID,
				AgentParticipantId:       agentParticipantID,
				WalletAgentParticipantId: walletAgentParticipantID,
			},
			expectErr:  true,
			errMessage: "issuer participant is not valid",
		},
		{
			name: "Verifier vs_operator mismatch",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              authority,
				Signer:                   delegate, // does not match verifierParticipantDiffOp.VsOperator
				Id:                       uuid.New().String(),
				IssuerParticipantId:      issuerParticipantID,
				VerifierParticipantId:    verifierParticipantDiffOpID,
				AgentParticipantId:       agentParticipantID,
				WalletAgentParticipantId: walletAgentParticipantID,
			},
			expectErr:  true,
			errMessage: "verifier participant vs_operator does not match vs_account",
		},
		{
			name: "Verifier authority mismatch",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              authority, // not the corporation of verifierParticipantDiffAuth
				Signer:                   delegate,
				Id:                       uuid.New().String(),
				IssuerParticipantId:      issuerParticipantID,
				VerifierParticipantId:    verifierParticipantDiffAuthID,
				AgentParticipantId:       agentParticipantID,
				WalletAgentParticipantId: walletAgentParticipantID,
			},
			expectErr:  true,
			errMessage: "verifier participant corporation does not match the message's corporation",
		},
		{
			name: "Issuer and verifier schema mismatch",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              authority,
				Signer:                   delegate,
				Id:                       uuid.New().String(),
				IssuerParticipantId:      issuerParticipantID,
				VerifierParticipantId:    otherSchemaVerifierID,
				AgentParticipantId:       agentParticipantID,
				WalletAgentParticipantId: walletAgentParticipantID,
			},
			expectErr:  true,
			errMessage: "verifier participant schema does not match issuer participant schema",
		},
		{
			name: "Agent participants of another schema",
			msg: &types.MsgCreateOrUpdateParticipantSession{
				Corporation:              authority,
				Signer:                   delegate,
				Id:                       uuid.New().String(),
				IssuerParticipantId:      issuerParticipantID,
				VerifierParticipantId:    verifierParticipantID,
				AgentParticipantId:       otherSchemaAgentID,
				WalletAgentParticipantId: otherSchemaAgentID,
			},
			expectErr: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Configure delegation keeper error for this test case
			delKeeper.ErrToReturn = tc.setupErr
			defer func() { delKeeper.ErrToReturn = nil }()

			resp, err := ms.CreateOrUpdateParticipantSession(ctx, tc.msg)

			if tc.expectErr {
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.errMessage)
				if registered, ok := tc.setupErr.(*errorsmod.Error); ok {
					requireCode(t, err, registered)
				}
				require.Nil(t, resp)
			} else {
				require.NoError(t, err)
				require.NotNil(t, resp)
				require.Equal(t, tc.msg.Id, resp.Id)

				// Verify session was created/updated
				session, err := k.ParticipantSession.Get(sdkCtx, tc.msg.Id)
				require.NoError(t, err)
				require.Equal(t, tc.msg.AgentParticipantId, session.SessionRecords[len(session.SessionRecords)-1].AgentParticipantId)
				require.NotZero(t, session.CorporationId)
				require.Equal(t, tc.msg.Signer, session.VsOperator)

				// Check that the session contains an appropriate session record
				foundRecord := false
				for _, rec := range session.SessionRecords {
					if rec.IssuerParticipantId == tc.msg.IssuerParticipantId &&
						rec.VerifierParticipantId == tc.msg.VerifierParticipantId &&
						rec.WalletAgentParticipantId == tc.msg.WalletAgentParticipantId {
						foundRecord = true
						break
					}
				}
				require.True(t, foundRecord, "Session doesn't contain the expected session record")
			}
		})
	}

	// Executed through a proposal, the session message is carried in the event.
	for _, tc := range testCases {
		if tc.expectErr {
			continue
		}
		proposal := events.WithProposal(sdkCtx)
		_, err := ms.CreateOrUpdateParticipantSession(proposal, tc.msg)
		require.NoError(t, err)
		keepertest.RequireEventMsg(t, proposal, types.EventTypeCreateOrUpdateParticipantSession, tc.msg)

		// The VS operator may sign in any bech32 spelling.
		upper := *tc.msg
		upper.Signer = strings.ToUpper(tc.msg.Signer)
		_, err = ms.CreateOrUpdateParticipantSession(ctx, &upper)
		require.NoError(t, err)
		break
	}
}

// TestDiscountApplicationInFeeCalculation tests that discounts are correctly applied when calculating fees
func TestDiscountApplicationInFeeCalculation(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, _ := setupMsgServerWithDelegation(t)
	_ = trkKeeper
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	// Set specific block time for consistent testing
	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	authority := sdk.AccAddress([]byte("test_authority")).String()
	delegate := sdk.AccAddress([]byte("test_delegate")).String()

	// Create mock credential schema
	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()

	pastTime := now.Add(-1 * time.Hour) // Set effective_from to past relative to block time to make it ACTIVE

	// Create validator participant (ISSUER_GRANTOR) with issuance fees
	validatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(authority),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		IssuanceFees:  100, // 100 trust units
		EffectiveFrom: &pastTime,
	}
	validatorParticipantID, err := k.CreateParticipant(sdkCtx, validatorParticipant)
	require.NoError(t, err)

	// Create ISSUER participant with discount set (per Issue #94: use discount instead of exemption)
	issuerParticipant := types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(authority),
		VsOperator:             delegate,
		Created:                &now,
		Adjusted:               &now,
		Modified:               &now,
		ValidatorParticipantId: validatorParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		IssuanceFeeDiscount:    5000, // 50% discount
		EffectiveFrom:          &pastTime,
	}
	issuerParticipantID, err := k.CreateParticipant(sdkCtx, issuerParticipant)
	require.NoError(t, err)

	// Create agent participant
	agentParticipant := types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(authority),
		Created:                &now,
		Adjusted:               &now,
		Modified:               &now,
		ValidatorParticipantId: issuerParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		EffectiveFrom:          &pastTime,
	}
	agentParticipantID, err := k.CreateParticipant(sdkCtx, agentParticipant)
	require.NoError(t, err)

	walletAgentParticipantID := agentParticipantID // Use same for simplicity

	t.Run("Discount applied to beneficiary fees", func(t *testing.T) {
		// When creating a session with issuerParticipantID:
		// 1. Sum fees from found_participant_set (validatorParticipant with IssuanceFees=100)
		// 2. Apply exemption from issuerParticipant: beneficiary_fees = 100 * (1 - 0.5) = 50
		// Expected: beneficiary_fees = 50

		msg := &types.MsgCreateOrUpdateParticipantSession{
			Corporation:              authority,
			Signer:                   delegate,
			Id:                       uuid.New().String(),
			IssuerParticipantId:      issuerParticipantID,
			VerifierParticipantId:    0,
			AgentParticipantId:       agentParticipantID,
			WalletAgentParticipantId: walletAgentParticipantID,
		}

		resp, err := ms.CreateOrUpdateParticipantSession(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)
		require.Equal(t, msg.Id, resp.Id)
	})

	t.Run("Discount applied in execution", func(t *testing.T) {
		// Create another issuer participant with different discount
		issuerParticipant2 := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(authority),
			VsOperator:             delegate,
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_VALIDATED,
			IssuanceFeeDiscount:    3000, // 30% discount
			EffectiveFrom:          &pastTime,
		}
		issuerParticipant2ID, err := k.CreateParticipant(sdkCtx, issuerParticipant2)
		require.NoError(t, err)

		// Expected: fees from validatorParticipant (100) * (1 - 0.3) = 70
		msg := &types.MsgCreateOrUpdateParticipantSession{
			Corporation:              authority,
			Signer:                   delegate,
			Id:                       uuid.New().String(),
			IssuerParticipantId:      issuerParticipant2ID,
			VerifierParticipantId:    0,
			AgentParticipantId:       agentParticipantID,
			WalletAgentParticipantId: walletAgentParticipantID,
		}

		resp, err := ms.CreateOrUpdateParticipantSession(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)
	})

	t.Run("Multiple discounts applied", func(t *testing.T) {
		// Create validator with discount
		validatorWithDiscount := types.Participant{
			SchemaId:            1,
			Role:                types.ParticipantRole_ISSUER_GRANTOR,
			CorporationId:       trkKeeper.RegisterCorp(authority),
			Created:             &now,
			Adjusted:            &now,
			Modified:            &now,
			OpState:             types.OnboardingState_VALIDATED,
			IssuanceFees:        200,  // 200 trust units
			IssuanceFeeDiscount: 2000, // 20% discount
			EffectiveFrom:       &pastTime,
		}
		validatorWithDiscountID, err := k.CreateParticipant(sdkCtx, validatorWithDiscount)
		require.NoError(t, err)

		// Create issuer with discount (per Issue #94: use discount instead of exemption)
		issuerWithDiscount := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(authority),
			VsOperator:             delegate,
			Created:                &now,
			Adjusted:               &now,
			Modified:               &now,
			ValidatorParticipantId: validatorWithDiscountID,
			OpState:                types.OnboardingState_VALIDATED,
			IssuanceFeeDiscount:    3000, // 30% discount
			EffectiveFrom:          &pastTime,
		}
		issuerWithDiscountID, err := k.CreateParticipant(sdkCtx, issuerWithDiscount)
		require.NoError(t, err)

		require.NoError(t, err)

		// Expected calculation:
		// 1. Apply issuer discount: 200 * (1 - 0.3) = 140
		// Final beneficiary_fees = 140

		msg := &types.MsgCreateOrUpdateParticipantSession{
			Corporation:              authority,
			Signer:                   delegate,
			Id:                       uuid.New().String(),
			IssuerParticipantId:      issuerWithDiscountID,
			VerifierParticipantId:    0,
			AgentParticipantId:       agentParticipantID,
			WalletAgentParticipantId: walletAgentParticipantID,
		}

		resp, err := ms.CreateOrUpdateParticipantSession(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)
	})
}

// TestGetParticipantByID tests the GetParticipantByID function
func TestGetParticipantByID(t *testing.T) {
	k, _, trkKeeper, _, ctx, _ := keepertest.ParticipantKeeper(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	creator := sdk.AccAddress([]byte("test_creator")).String()
	now := time.Now()

	// Create a test participant
	testParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER,
		CorporationId: trkKeeper.RegisterCorp(creator),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
	}
	participantID, err := k.CreateParticipant(sdkCtx, testParticipant)
	require.NoError(t, err)

	// Test getting the participant
	retrievedParticipant, err := k.GetParticipantByID(sdkCtx, participantID)
	require.NoError(t, err, "GetParticipantByID should not return an error for a valid ID")
	require.Equal(t, participantID, retrievedParticipant.Id, "Participant ID should match")
	require.Equal(t, testParticipant.SchemaId, retrievedParticipant.SchemaId, "Schema ID should match")
	require.Equal(t, testParticipant.Role, retrievedParticipant.Role, "Type should match")
	require.Equal(t, testParticipant.CorporationId, retrievedParticipant.CorporationId, "Corporation should match")

	// Test getting a non-existent participant
	_, err = k.GetParticipantByID(sdkCtx, 9999)
	require.Error(t, err, "GetParticipantByID should return an error for an invalid ID")
}

// TestCreateAndUpdateParticipant tests the CreateParticipant and UpdateParticipant functions
func TestCreateAndUpdateParticipant(t *testing.T) {
	k, _, trkKeeper, _, ctx, _ := keepertest.ParticipantKeeper(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	creator := sdk.AccAddress([]byte("test_creator")).String()
	now := time.Now()

	// Test CreateParticipant
	testParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER,
		CorporationId: trkKeeper.RegisterCorp(creator),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
	}

	participantID, err := k.CreateParticipant(sdkCtx, testParticipant)
	require.NoError(t, err, "CreateParticipant should not return an error")
	require.Greater(t, participantID, uint64(0), "Participant ID should be greater than 0")

	// Retrieve the created participant
	retrievedParticipant, err := k.GetParticipantByID(sdkCtx, participantID)
	require.NoError(t, err)
	require.Equal(t, participantID, retrievedParticipant.Id, "Created participant ID should match")
	require.Equal(t, testParticipant.SchemaId, retrievedParticipant.SchemaId, "Created participant schema ID should match")

	// Test UpdateParticipant
	futureTime := now.Add(24 * time.Hour)
	retrievedParticipant.EffectiveUntil = &futureTime

	err = k.UpdateParticipant(sdkCtx, retrievedParticipant)
	require.NoError(t, err, "UpdateParticipant should not return an error")

	// Retrieve the updated participant
	updatedParticipant, err := k.GetParticipantByID(sdkCtx, participantID)
	require.NoError(t, err)
	require.Equal(t, futureTime.Unix(), updatedParticipant.EffectiveUntil.Unix(), "EffectiveUntil should be updated")
}

// TestQueryParticipants tests the query functions for participants
func TestQueryParticipants(t *testing.T) {
	k, _, csKeeper, trkKeeper, ctx := setupMsgServer(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	// Set specific block time for consistent testing
	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	creator := sdk.AccAddress([]byte("test_creator")).String()
	validDid := "did:example:123456789abcdefghi"

	// Create a trust registry
	trID := trkKeeper.CreateMockEcosystem(creator, validDid)

	// Create mock credential schema
	csKeeper.UpdateMockCredentialSchema(1, trID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()

	pastTime := now.Add(-1 * time.Hour) // Set effective_from to past relative to block time to make it ACTIVE

	// Create several participants for testing
	// Trust Registry participant
	trustParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ECOSYSTEM,
		Did:           validDid,
		CorporationId: trkKeeper.RegisterCorp(creator),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime,
	}
	trustParticipantID, err := k.CreateParticipant(sdkCtx, trustParticipant)
	require.NoError(t, err)

	// Issuer participant
	issuerParticipant := types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_ISSUER,
		Did:                    validDid,
		CorporationId:          trkKeeper.RegisterCorp(creator),
		Created:                &now,
		Adjusted:               &now,
		Modified:               &now,
		ValidatorParticipantId: trustParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		EffectiveFrom:          &pastTime,
	}
	issuerParticipantID, err := k.CreateParticipant(sdkCtx, issuerParticipant)
	require.NoError(t, err)

	// Verifier participant
	verifierParticipant := types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_VERIFIER,
		Did:                    validDid,
		CorporationId:          trkKeeper.RegisterCorp(creator),
		Created:                &now,
		Adjusted:               &now,
		Modified:               &now,
		ValidatorParticipantId: trustParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		EffectiveFrom:          &pastTime,
	}
	verifierParticipantID, err := k.CreateParticipant(sdkCtx, verifierParticipant)

	require.NoError(t, err)

	// Create a session for testing
	sessionID := uuid.New().String()
	session := types.ParticipantSession{
		Id:            sessionID,
		CorporationId: trkKeeper.RegisterCorp(creator),
		VsOperator:    creator,
		Created:       &now,
		Modified:      &now,
		SessionRecords: []*types.ParticipantSessionRecord{
			{
				Id:                    1,
				IssuerParticipantId:   issuerParticipantID,
				VerifierParticipantId: verifierParticipantID,
				AgentParticipantId:    issuerParticipantID, // Using issuer as agent for simplicity in test
			},
		},
	}
	err = k.ParticipantSession.Set(sdkCtx, sessionID, session)
	require.NoError(t, err)

	// Test GetParticipant query
	getParticipantReq := &types.QueryGetParticipantRequest{
		Id: issuerParticipantID,
	}
	getParticipantResp, err := k.GetParticipant(ctx, getParticipantReq)
	require.NoError(t, err)
	require.NotNil(t, getParticipantResp)
	require.Equal(t, issuerParticipantID, getParticipantResp.Participant.Id)
	require.Equal(t, validDid, getParticipantResp.Participant.Did)

	// Test ListParticipants query
	listParticipantReq := &types.QueryListParticipantsRequest{
		ResponseMaxSize: 10,
	}
	listParticipantResp, err := k.ListParticipants(ctx, listParticipantReq)
	require.NoError(t, err)
	require.NotNil(t, listParticipantResp)
	require.GreaterOrEqual(t, len(listParticipantResp.Participants), 3) // At least the 3 we created

	// Test GetParticipantSession query
	getSessionReq := &types.QueryGetParticipantSessionRequest{
		Id: sessionID,
	}
	getSessionResp, err := k.GetParticipantSession(ctx, getSessionReq)
	require.NoError(t, err)
	require.NotNil(t, getSessionResp)
	require.Equal(t, sessionID, getSessionResp.ParticipantSession.Id)
	require.NotZero(t, getSessionResp.ParticipantSession.CorporationId)

	// Test ListParticipantSessions query
	listSessionsReq := &types.QueryListParticipantSessionsRequest{
		ResponseMaxSize: 10,
	}
	listSessionsResp, err := k.ListParticipantSessions(ctx, listSessionsReq)
	require.NoError(t, err)
	require.NotNil(t, listSessionsResp)
	require.GreaterOrEqual(t, len(listSessionsResp.ParticipantSessions), 1) // At least the one we created

	// Test FindBeneficiaries query
	findBenefReq := &types.QueryFindBeneficiariesRequest{
		IssuerParticipantId:   issuerParticipantID,
		VerifierParticipantId: verifierParticipantID,
	}
	findBenefResp, err := k.FindBeneficiaries(ctx, findBenefReq)
	require.NoError(t, err)
	require.NotNil(t, findBenefResp)
	require.GreaterOrEqual(t, len(findBenefResp.Participants), 1) // Should find the trust participant at minimum

	// Find the trust participant in the response
	foundTrustParticipant := false
	for _, participant := range findBenefResp.Participants {
		if participant.Id == trustParticipantID {
			foundTrustParticipant = true
			break
		}
	}
	require.True(t, foundTrustParticipant, "Trust registry participant should be in beneficiaries")
}

func TestSlashParticipantTrustDeposit(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, delKeeper := setupMsgServerWithDelegation(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	// Set specific block time for consistent testing
	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	authority := sdk.AccAddress([]byte("test_authority__")).String()
	delegate := sdk.AccAddress([]byte("test_delegate___")).String()
	validatorAddr := sdk.AccAddress([]byte("test_validator__")).String()
	trControllerAddr := sdk.AccAddress([]byte("test_tr_ctrl____")).String()
	applicantAuthority := sdk.AccAddress([]byte("test_applicant__")).String()
	unauthorizedAddr := sdk.AccAddress([]byte("unauthorized_____")).String()

	// Create trust registry with trControllerAddr as controller
	validDid := "did:example:123456789abcdefghi"
	trID := trkKeeper.CreateMockEcosystem(trControllerAddr, validDid)

	// Create mock credential schema linked to the TR
	csKeeper.UpdateMockCredentialSchema(1, trID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)

	// Create validator participant (ISSUER_GRANTOR) owned by validatorAddr
	validatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(validatorAddr),
		Created:       &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime,
	}
	validatorParticipantID, err := k.CreateParticipant(sdkCtx, validatorParticipant)
	require.NoError(t, err)

	// Create applicant participant (ISSUER) with deposit, vs_operator set
	applicantParticipant := types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(applicantAuthority),
		Created:                &now,
		Modified:               &now,
		ValidatorParticipantId: validatorParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		Deposit:                1000,
		EffectiveFrom:          &pastTime,
		VsOperator:             delegate,
	}
	applicantParticipantID, err := k.CreateParticipant(sdkCtx, applicantParticipant)
	require.NoError(t, err)

	// Create a VERIFIER participant to test VS operator revocation
	verifierParticipant := types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_VERIFIER,
		CorporationId:          trkKeeper.RegisterCorp(applicantAuthority),
		Created:                &now,
		Modified:               &now,
		ValidatorParticipantId: validatorParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		Deposit:                500,
		EffectiveFrom:          &pastTime,
		VsOperator:             delegate,
	}
	verifierParticipantID, err := k.CreateParticipant(sdkCtx, verifierParticipant)
	require.NoError(t, err)

	// Create an ECOSYSTEM participant (no VS operator revocation for non-ISSUER/VERIFIER)
	ecosystemParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ECOSYSTEM,
		CorporationId: trkKeeper.RegisterCorp(applicantAuthority),
		Created:       &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		Deposit:       300,
		EffectiveFrom: &pastTime,
	}
	ecosystemParticipantID, err := k.CreateParticipant(sdkCtx, ecosystemParticipant)
	require.NoError(t, err)

	// Create expired participant (still slashable per spec)
	expiredTime := now.Add(-2 * time.Hour)
	expiredUntil := now.Add(-1 * time.Hour)
	expiredParticipant := types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(applicantAuthority),
		Created:                &expiredTime,
		Modified:               &expiredTime,
		ValidatorParticipantId: validatorParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		Deposit:                200,
		EffectiveFrom:          &expiredTime,
		EffectiveUntil:         &expiredUntil,
	}
	expiredParticipantID, err := k.CreateParticipant(sdkCtx, expiredParticipant)
	require.NoError(t, err)

	// Create revoked participant (still slashable per spec)
	revokedParticipant := types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(applicantAuthority),
		Created:                &now,
		Modified:               &now,
		ValidatorParticipantId: validatorParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		Deposit:                200,
		EffectiveFrom:          &pastTime,
		Revoked:                &now,
	}
	revokedParticipantID, err := k.CreateParticipant(sdkCtx, revokedParticipant)
	require.NoError(t, err)

	t.Run("AUTHZ check - delegate authorization failure", func(t *testing.T) {
		delKeeper.ErrToReturn = fmt.Errorf("delegate authorization not found")
		resp, err := ms.SlashParticipantTrustDeposit(ctx, &types.MsgSlashParticipantTrustDeposit{
			Corporation: validatorAddr,
			Signer:      delegate,
			Id:          applicantParticipantID,
			Amount:      100,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "authorization check failed")
		require.Nil(t, resp)
		delKeeper.ErrToReturn = nil // Reset
	})

	t.Run("Valid slash by validator ancestor", func(t *testing.T) {
		resp, err := ms.SlashParticipantTrustDeposit(ctx, &types.MsgSlashParticipantTrustDeposit{
			Corporation: validatorAddr,
			Signer:      delegate,
			Id:          applicantParticipantID,
			Amount:      100,
		})
		require.NoError(t, err)
		require.NotNil(t, resp)

		participant, err := k.GetParticipantByID(sdkCtx, applicantParticipantID)
		require.NoError(t, err)
		require.NotNil(t, participant.Slashed)
		require.Equal(t, uint64(100), participant.SlashedDeposit)
	})

	t.Run("Valid slash by TR controller", func(t *testing.T) {
		resp, err := ms.SlashParticipantTrustDeposit(ctx, &types.MsgSlashParticipantTrustDeposit{
			Corporation: trControllerAddr,
			Signer:      delegate,
			Id:          applicantParticipantID,
			Amount:      100,
		})
		require.NoError(t, err)
		require.NotNil(t, resp)

		participant, err := k.GetParticipantByID(sdkCtx, applicantParticipantID)
		require.NoError(t, err)
		require.Equal(t, uint64(200), participant.SlashedDeposit) // cumulative: 100 + 100
	})

	t.Run("Valid slash on expired participant (still slashable per spec)", func(t *testing.T) {
		resp, err := ms.SlashParticipantTrustDeposit(ctx, &types.MsgSlashParticipantTrustDeposit{
			Corporation: validatorAddr,
			Signer:      delegate,
			Id:          expiredParticipantID,
			Amount:      50,
		})
		require.NoError(t, err)
		require.NotNil(t, resp)

		participant, err := k.GetParticipantByID(sdkCtx, expiredParticipantID)
		require.NoError(t, err)
		require.NotNil(t, participant.Slashed)
		require.Equal(t, uint64(50), participant.SlashedDeposit)
	})

	t.Run("Valid slash on revoked participant (still slashable per spec)", func(t *testing.T) {
		resp, err := ms.SlashParticipantTrustDeposit(ctx, &types.MsgSlashParticipantTrustDeposit{
			Corporation: validatorAddr,
			Signer:      delegate,
			Id:          revokedParticipantID,
			Amount:      50,
		})
		require.NoError(t, err)
		require.NotNil(t, resp)

		participant, err := k.GetParticipantByID(sdkCtx, revokedParticipantID)
		require.NoError(t, err)
		require.NotNil(t, participant.Slashed)
	})

	t.Run("VS operator revocation on VERIFIER participant", func(t *testing.T) {
		resp, err := ms.SlashParticipantTrustDeposit(ctx, &types.MsgSlashParticipantTrustDeposit{
			Corporation: validatorAddr,
			Signer:      delegate,
			Id:          verifierParticipantID,
			Amount:      50,
		})
		require.NoError(t, err)
		require.NotNil(t, resp)
	})

	t.Run("No VS operator revocation on ECOSYSTEM participant", func(t *testing.T) {
		resp, err := ms.SlashParticipantTrustDeposit(ctx, &types.MsgSlashParticipantTrustDeposit{
			Corporation: trControllerAddr,
			Signer:      delegate,
			Id:          ecosystemParticipantID,
			Amount:      50,
		})
		require.NoError(t, err)
		require.NotNil(t, resp)
	})

	t.Run("Participant not found", func(t *testing.T) {
		resp, err := ms.SlashParticipantTrustDeposit(ctx, &types.MsgSlashParticipantTrustDeposit{
			Corporation: validatorAddr,
			Signer:      delegate,
			Id:          9999,
			Amount:      100,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "participant not found")
		require.Nil(t, resp)
	})

	t.Run("Amount exceeds deposit", func(t *testing.T) {
		resp, err := ms.SlashParticipantTrustDeposit(ctx, &types.MsgSlashParticipantTrustDeposit{
			Corporation: validatorAddr,
			Signer:      delegate,
			Id:          applicantParticipantID,
			Amount:      999999,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "amount exceeds available deposit")
		require.Nil(t, resp)
	})

	t.Run("Unauthorized authority - not validator ancestor, not TR controller", func(t *testing.T) {
		resp, err := ms.SlashParticipantTrustDeposit(ctx, &types.MsgSlashParticipantTrustDeposit{
			Corporation: unauthorizedAddr,
			Signer:      delegate,
			Id:          applicantParticipantID,
			Amount:      10,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "corporation is not authorized to slash this participant")
		require.Nil(t, resp)
	})

	t.Run("Wrong authority - applicant own authority cannot slash", func(t *testing.T) {
		// Unlike revoke, slash does NOT have Option #3 (self-authority)
		resp, err := ms.SlashParticipantTrustDeposit(ctx, &types.MsgSlashParticipantTrustDeposit{
			Corporation: applicantAuthority,
			Signer:      delegate,
			Id:          applicantParticipantID,
			Amount:      10,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "corporation is not authorized to slash this participant")
		require.Nil(t, resp)
	})

	_ = authority // suppress unused
}

func TestSlashParticipantTrustDeposit_CumulativeBound(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, _, _, _ := setupMsgServerWithTrustDeposit(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx).WithBlockTime(time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC))
	ctx = sdk.WrapSDKContext(sdkCtx)

	controller := sdk.AccAddress([]byte("test_tr_ctrl____")).String()
	delegate := sdk.AccAddress([]byte("test_delegate___")).String()
	corp := sdk.AccAddress([]byte("test_applicant__")).String()

	trID := trkKeeper.CreateMockEcosystem(controller, "did:example:123456789abcdefghi")
	csKeeper.UpdateMockCredentialSchema(1, trID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)
	corpID := trkKeeper.RegisterCorp(corp)

	create := func(deposit, slashed, repaid uint64) uint64 {
		p := types.Participant{
			SchemaId:       1,
			Role:           types.ParticipantRole_ISSUER,
			CorporationId:  corpID,
			Created:        &now,
			Modified:       &now,
			OpState:        types.OnboardingState_VALIDATED,
			EffectiveFrom:  &pastTime,
			Deposit:        deposit,
			SlashedDeposit: slashed,
			RepaidDeposit:  repaid,
		}
		if slashed > 0 {
			p.Slashed = &pastTime
		}
		if repaid > 0 {
			p.Repaid = &pastTime
		}
		id, err := k.CreateParticipant(sdkCtx, p)
		require.NoError(t, err)
		return id
	}
	slash := func(id, amount uint64) error {
		_, err := ms.SlashParticipantTrustDeposit(ctx, &types.MsgSlashParticipantTrustDeposit{
			Corporation: controller,
			Signer:      delegate,
			Id:          id,
			Amount:      amount,
		})
		return err
	}
	get := func(id uint64) types.Participant {
		p, err := k.GetParticipantByID(sdkCtx, id)
		require.NoError(t, err)
		return p
	}

	t.Run("Second full slash rejected", func(t *testing.T) {
		id := create(100, 0, 0)
		require.NoError(t, slash(id, 100))
		err := slash(id, 100)
		require.ErrorContains(t, err, "amount exceeds available deposit: 100 > 0")
		require.Equal(t, uint64(100), get(id).SlashedDeposit)
	})

	t.Run("Partial slashes stop at the deposit", func(t *testing.T) {
		id := create(100, 0, 0)
		require.NoError(t, slash(id, 60))
		require.ErrorContains(t, slash(id, 41), "amount exceeds available deposit: 41 > 40")
		require.NoError(t, slash(id, 40))
		require.ErrorContains(t, slash(id, 1), "amount exceeds available deposit: 1 > 0")
		require.Equal(t, uint64(100), get(id).SlashedDeposit)
	})

	t.Run("Repay makes the deposit slashable again", func(t *testing.T) {
		id := create(100, 0, 0)
		require.NoError(t, slash(id, 100))
		_, err := ms.RepayParticipantSlashedTrustDeposit(ctx, &types.MsgRepayParticipantSlashedTrustDeposit{
			Corporation: corp,
			Signer:      delegate,
			Id:          id,
		})
		require.NoError(t, err)
		require.NoError(t, slash(id, 100))
		require.ErrorContains(t, slash(id, 1), "amount exceeds available deposit: 1 > 0")
		p := get(id)
		require.Equal(t, uint64(200), p.SlashedDeposit)
		require.Equal(t, uint64(100), p.RepaidDeposit)
	})

	t.Run("Existing over-slashed entry", func(t *testing.T) {
		id := create(100, 300, 0)
		require.ErrorContains(t, slash(id, 1), "amount exceeds available deposit: 1 > 0")
		require.Equal(t, uint64(300), get(id).SlashedDeposit)
	})

	t.Run("Existing partly repaid entry", func(t *testing.T) {
		id := create(100, 150, 100)
		require.ErrorContains(t, slash(id, 51), "amount exceeds available deposit: 51 > 50")
		require.NoError(t, slash(id, 50))
		require.Equal(t, uint64(200), get(id).SlashedDeposit)
	})

	t.Run("Repaid above slashed counts as nothing outstanding", func(t *testing.T) {
		id := create(100, 50, 80)
		require.ErrorContains(t, slash(id, 101), "amount exceeds available deposit: 101 > 100")
		require.NoError(t, slash(id, 100))
	})
}

func TestRepayParticipantSlashedTrustDeposit(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, delKeeper, _, bankKeeper := setupMsgServerWithTrustDeposit(t)
	_ = trkKeeper
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	// Set specific block time for consistent testing
	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	authority := sdk.AccAddress([]byte("test_authority_addr")).String()
	delegate := sdk.AccAddress([]byte("test_delegate_addr")).String()
	validatorAddr := sdk.AccAddress([]byte("test_validator")).String()
	otherAuthority := sdk.AccAddress([]byte("other_authority_ad")).String()

	// Create mock credential schema
	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)

	// Create ecosystem participant
	ecosystemParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ECOSYSTEM,
		CorporationId: trkKeeper.RegisterCorp(authority),
		Created:       &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime,
	}
	_, err := k.CreateParticipant(sdkCtx, ecosystemParticipant)
	require.NoError(t, err)

	// Create validator participant
	validatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(validatorAddr),
		Created:       &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime,
	}
	validatorParticipantID, err := k.CreateParticipant(sdkCtx, validatorParticipant)
	require.NoError(t, err)

	// Create applicant participant owned by authority with initial deposit
	applicantParticipant := types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(authority),
		Created:                &now,
		Modified:               &now,
		ValidatorParticipantId: validatorParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		Deposit:                1000,
		EffectiveFrom:          &pastTime,
	}
	applicantParticipantID, err := k.CreateParticipant(sdkCtx, applicantParticipant)
	require.NoError(t, err)

	// Create unslashed participant (for negative test)
	unslashedParticipant := types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(authority),
		Created:                &now,
		Modified:               &now,
		ValidatorParticipantId: validatorParticipantID,
		OpState:                types.OnboardingState_VALIDATED,
		Deposit:                500,
		EffectiveFrom:          &pastTime,
	}
	unslashedParticipantID, err := k.CreateParticipant(sdkCtx, unslashedParticipant)
	require.NoError(t, err)

	// Slash the applicant participant first
	slashMsg := &types.MsgSlashParticipantTrustDeposit{
		Corporation: validatorAddr,
		Signer:      validatorAddr,
		Id:          applicantParticipantID,
		Amount:      500,
	}
	_, err = ms.SlashParticipantTrustDeposit(ctx, slashMsg)
	require.NoError(t, err)

	// Verify slashed state
	slashedParticipant, err := k.GetParticipantByID(sdkCtx, applicantParticipantID)
	require.NoError(t, err)
	require.Equal(t, uint64(500), slashedParticipant.SlashedDeposit)

	t.Run("AUTHZ check - delegate authorization failure", func(t *testing.T) {
		delKeeper.ErrToReturn = fmt.Errorf("delegate authorization not found")
		resp, err := ms.RepayParticipantSlashedTrustDeposit(ctx, &types.MsgRepayParticipantSlashedTrustDeposit{
			Corporation: authority,
			Signer:      delegate,
			Id:          applicantParticipantID,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "authorization check failed")
		require.Nil(t, resp)
		delKeeper.ErrToReturn = nil
	})

	t.Run("Valid repayment by owner authority", func(t *testing.T) {
		resp, err := ms.RepayParticipantSlashedTrustDeposit(ctx, &types.MsgRepayParticipantSlashedTrustDeposit{
			Corporation: authority,
			Signer:      delegate,
			Id:          applicantParticipantID,
		})
		require.NoError(t, err)
		require.NotNil(t, resp)

		// Verify participant was updated correctly
		participant, err := k.GetParticipantByID(sdkCtx, applicantParticipantID)
		require.NoError(t, err)
		require.NotNil(t, participant.Repaid)
		require.NotNil(t, participant.Modified)
		require.Equal(t, uint64(500), participant.RepaidDeposit)
	})

	t.Run("Invalid - already fully repaid", func(t *testing.T) {
		resp, err := ms.RepayParticipantSlashedTrustDeposit(ctx, &types.MsgRepayParticipantSlashedTrustDeposit{
			Corporation: authority,
			Signer:      delegate,
			Id:          applicantParticipantID,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "slashed deposit already fully repaid")
		require.Nil(t, resp)
	})

	t.Run("Invalid - participant not found", func(t *testing.T) {
		resp, err := ms.RepayParticipantSlashedTrustDeposit(ctx, &types.MsgRepayParticipantSlashedTrustDeposit{
			Corporation: authority,
			Signer:      delegate,
			Id:          9999,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "participant not found")
		require.Nil(t, resp)
	})

	t.Run("Invalid - wrong authority (not owner)", func(t *testing.T) {
		// Slash a new participant for this test
		newParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(otherAuthority),
			Created:                &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_VALIDATED,
			Deposit:                300,
			EffectiveFrom:          &pastTime,
		}
		otherParticipantID, err := k.CreateParticipant(sdkCtx, newParticipant)
		require.NoError(t, err)
		// Slash it
		slash := &types.MsgSlashParticipantTrustDeposit{
			Corporation: validatorAddr,
			Signer:      validatorAddr,
			Id:          otherParticipantID,
			Amount:      100,
		}
		_, err = ms.SlashParticipantTrustDeposit(ctx, slash)
		require.NoError(t, err)
		keepertest.RequireEventMsg(t, ctx, types.EventTypeSlashParticipantTrustDeposit, slash)

		// Try to repay with wrong authority
		resp, err := ms.RepayParticipantSlashedTrustDeposit(ctx, &types.MsgRepayParticipantSlashedTrustDeposit{
			Corporation: authority, // wrong - participant belongs to otherAuthority
			Signer:      delegate,
			Id:          otherParticipantID,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "corporation is not the owner of this participant")
		require.Nil(t, resp)
	})

	t.Run("Invalid - no slashed deposit to repay", func(t *testing.T) {
		resp, err := ms.RepayParticipantSlashedTrustDeposit(ctx, &types.MsgRepayParticipantSlashedTrustDeposit{
			Corporation: authority,
			Signer:      delegate,
			Id:          unslashedParticipantID,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "no slashed timestamp")
		require.Nil(t, resp)
	})

	t.Run("Second slash charges only the outstanding amount", func(t *testing.T) {
		participant, err := k.GetParticipantByID(sdkCtx, applicantParticipantID)
		require.NoError(t, err)
		participant.SlashedDeposit = 700 // second slash of 200 after the full 500 repay
		require.NoError(t, k.UpdateParticipant(sdkCtx, participant))

		// a balance of exactly the outstanding amount must be enough
		cap := sdk.NewInt64Coin(types.BondDenom, 200)
		bankKeeper.HasBalanceCap = &cap

		sendsBefore := len(bankKeeper.ModuleSends)
		spendsBefore := len(delKeeper.DelegateSpendCalls)
		resp, err := ms.RepayParticipantSlashedTrustDeposit(ctx, &types.MsgRepayParticipantSlashedTrustDeposit{
			Corporation: authority, Signer: delegate, Id: applicantParticipantID,
		})
		require.NoError(t, err)
		require.NotNil(t, resp)
		bankKeeper.HasBalanceCap = nil

		require.Equal(t, sendsBefore+1, len(bankKeeper.ModuleSends))
		require.Equal(t, sdk.NewCoins(sdk.NewInt64Coin(types.BondDenom, 200)), bankKeeper.ModuleSends[sendsBefore].Coins,
			"transfer must be the outstanding amount")
		require.Equal(t, dstypes.ModuleName, bankKeeper.ModuleSends[sendsBefore].Module)
		require.Equal(t, spendsBefore+1, len(delKeeper.DelegateSpendCalls))
		require.Equal(t, sdk.NewCoins(sdk.NewInt64Coin(types.BondDenom, 200)),
			delKeeper.DelegateSpendCalls[spendsBefore], "delegate spend must be the outstanding amount")

		participant, err = k.GetParticipantByID(sdkCtx, applicantParticipantID)
		require.NoError(t, err)
		require.Equal(t, uint64(700), participant.RepaidDeposit)

		var repaidAttr string
		for _, ev := range sdkCtx.EventManager().Events() {
			if ev.Type != types.EventTypeRepayParticipantSlashedTrustDeposit {
				continue
			}
			for _, attr := range ev.Attributes {
				if attr.Key == types.AttributeKeyRepaidAmount {
					repaidAttr = attr.Value
				}
			}
		}
		require.Equal(t, "200", repaidAttr, "event must carry the outstanding amount")
	})

	t.Run("Insufficient balance for the outstanding amount", func(t *testing.T) {
		participant, err := k.GetParticipantByID(sdkCtx, applicantParticipantID)
		require.NoError(t, err)
		participant.SlashedDeposit = 800 // third slash of 100, outstanding 100
		require.NoError(t, k.UpdateParticipant(sdkCtx, participant))

		cap := sdk.NewInt64Coin(types.BondDenom, 50)
		bankKeeper.HasBalanceCap = &cap
		defer func() { bankKeeper.HasBalanceCap = nil }()

		_, err = ms.RepayParticipantSlashedTrustDeposit(ctx, &types.MsgRepayParticipantSlashedTrustDeposit{
			Corporation: authority, Signer: delegate, Id: applicantParticipantID,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "required 100")
	})

	t.Run("Group-proposal path consumes no delegate spend", func(t *testing.T) {
		participant, err := k.GetParticipantByID(sdkCtx, applicantParticipantID)
		require.NoError(t, err)
		participant.SlashedDeposit = participant.RepaidDeposit + 100
		require.NoError(t, k.UpdateParticipant(sdkCtx, participant))

		spendsBefore := len(delKeeper.DelegateSpendCalls)
		msg := &types.MsgRepayParticipantSlashedTrustDeposit{Corporation: authority, Signer: authority, Id: applicantParticipantID}
		_, err = ms.RepayParticipantSlashedTrustDeposit(ctx, msg)
		require.NoError(t, err)
		require.Len(t, delKeeper.DelegateSpendCalls, spendsBefore)
		keepertest.RequireEventMsg(t, ctx, types.EventTypeRepayParticipantSlashedTrustDeposit, msg)
	})
}

func TestCreateParticipant(t *testing.T) {
	k, ms, mockCsKeeper, trkKeeper, ctx, delKeeper := setupMsgServerWithDelegation(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	authority := sdk.AccAddress([]byte("test_authority_addr")).String()
	delegate := sdk.AccAddress([]byte("test_delegate_addr")).String()
	otherAuthority := sdk.AccAddress([]byte("other_authority_ad")).String()
	validDid := "did:example:123456789abcdefghi"
	now := sdkCtx.BlockTime()

	trID := trkKeeper.CreateMockEcosystem(authority, validDid)
	mockCsKeeper.UpdateMockCredentialSchema(1, trID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN)

	pastTime := now.Add(-1 * time.Hour)
	futureTime := now.Add(24 * time.Hour)
	farFuture := now.Add(360 * 24 * time.Hour)

	// Create ecosystem participant (active, with effective_until)
	ecosystemParticipant := types.Participant{
		SchemaId:       1,
		Role:           types.ParticipantRole_ECOSYSTEM,
		Did:            validDid,
		CorporationId:  trkKeeper.RegisterCorp(authority),
		Created:        &now,
		Modified:       &now,
		OpState:        types.OnboardingState_VALIDATED,
		EffectiveFrom:  &pastTime,
		EffectiveUntil: &farFuture,
	}
	ecosystemParticipantID, err := k.CreateParticipant(sdkCtx, ecosystemParticipant)
	require.NoError(t, err)

	// Create ecosystem participant without effective_until (never expires)
	neverExpireParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ECOSYSTEM,
		Did:           validDid,
		CorporationId: trkKeeper.RegisterCorp(authority),
		Created:       &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime,
	}
	neverExpireParticipantID, err := k.CreateParticipant(sdkCtx, neverExpireParticipant)
	require.NoError(t, err)

	t.Run("AUTHZ check - delegate authorization failure", func(t *testing.T) {
		delKeeper.ErrToReturn = fmt.Errorf("delegate authorization not found")
		resp, err := ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation:            authority,
			Signer:                 delegate,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: ecosystemParticipantID,
			Did:                    validDid,
			EffectiveFrom:          &futureTime,
			EffectiveUntil:         &farFuture,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "authorization check failed")
		require.Nil(t, resp)
		delKeeper.ErrToReturn = nil
	})

	t.Run("Valid ISSUER participant", func(t *testing.T) {
		resp, err := ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation:            authority,
			Signer:                 delegate,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: ecosystemParticipantID,
			Did:                    validDid,
			EffectiveFrom:          &futureTime,
			EffectiveUntil:         &farFuture,
			VerificationFees:       100,
			ValidationFees:         50,
		})
		require.NoError(t, err)
		require.NotNil(t, resp)

		participant, err := k.GetParticipantByID(sdkCtx, resp.Id)
		require.NoError(t, err)
		require.Equal(t, types.ParticipantRole_ISSUER, participant.Role)
		require.NotZero(t, participant.CorporationId)
		require.Equal(t, validDid, participant.Did)
		require.Equal(t, ecosystemParticipantID, participant.ValidatorParticipantId)
		require.Equal(t, uint64(1), participant.SchemaId) // inherited from validator_participant
		require.Equal(t, uint64(100), participant.VerificationFees)
		require.Equal(t, uint64(50), participant.ValidationFees)
		require.Equal(t, uint64(0), participant.IssuanceFees)
		require.Equal(t, uint64(0), participant.Deposit)
		require.NotNil(t, participant.Created)
		require.NotNil(t, participant.Modified)
	})

	t.Run("Valid VERIFIER participant", func(t *testing.T) {
		futureTime2 := futureTime.Add(1 * time.Hour)
		resp, err := ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation:            authority,
			Signer:                 delegate,
			Role:                   types.ParticipantRole_VERIFIER,
			ValidatorParticipantId: ecosystemParticipantID,
			Did:                    "did:example:verifier1",
			EffectiveFrom:          &futureTime2,
			EffectiveUntil:         &farFuture,
		})
		require.NoError(t, err)
		require.NotNil(t, resp)

		participant, err := k.GetParticipantByID(sdkCtx, resp.Id)
		require.NoError(t, err)
		require.Equal(t, types.ParticipantRole_VERIFIER, participant.Role)
		require.Equal(t, uint64(0), participant.VerificationFees)
		require.Equal(t, uint64(0), participant.ValidationFees)
	})

	t.Run("Invalid - validator participant not found", func(t *testing.T) {
		resp, err := ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation:            authority,
			Signer:                 delegate,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: 9999,
			Did:                    validDid,
			EffectiveFrom:          &futureTime,
			EffectiveUntil:         &farFuture,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "validator participant not found")
		require.Nil(t, resp)
	})

	t.Run("Invalid - validator participant not ECOSYSTEM", func(t *testing.T) {
		// Create a non-ecosystem participant
		issuerParticipant := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(authority),
			Created:                &now,
			Modified:               &now,
			ValidatorParticipantId: ecosystemParticipantID,
			OpState:                types.OnboardingState_VALIDATED,
			EffectiveFrom:          &pastTime,
		}
		issuerParticipantID, err := k.CreateParticipant(sdkCtx, issuerParticipant)
		require.NoError(t, err)

		resp, err := ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation:            authority,
			Signer:                 delegate,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: issuerParticipantID,
			Did:                    validDid,
			EffectiveFrom:          &futureTime,
			EffectiveUntil:         &farFuture,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "ECOSYSTEM participant")
		require.Nil(t, resp)
	})

	t.Run("Invalid - effective_from before block time", func(t *testing.T) {
		resp, err := ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation:            authority,
			Signer:                 delegate,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: ecosystemParticipantID,
			Did:                    validDid,
			EffectiveFrom:          &pastTime,
			EffectiveUntil:         &farFuture,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "effective_from must not be before the current block time")
		require.Nil(t, resp)
	})

	t.Run("Invalid - effective_until before effective_from", func(t *testing.T) {
		beforeFuture := futureTime.Add(-1 * time.Minute)
		resp, err := ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation:            authority,
			Signer:                 delegate,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: ecosystemParticipantID,
			Did:                    validDid,
			EffectiveFrom:          &futureTime,
			EffectiveUntil:         &beforeFuture,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "effective_until must be greater than effective_from")
		require.Nil(t, resp)
	})

	t.Run("Invalid - effective_until exceeds validator_participant", func(t *testing.T) {
		wayFuture := farFuture.Add(24 * time.Hour)
		resp, err := ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation:            authority,
			Signer:                 delegate,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: ecosystemParticipantID,
			Did:                    validDid,
			EffectiveFrom:          &futureTime,
			EffectiveUntil:         &wayFuture,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "effective_until must be <= validator_participant.effective_until")
		require.Nil(t, resp)
	})

	t.Run("Invalid - effective_until null but validator_participant has effective_until", func(t *testing.T) {
		resp, err := ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation:            authority,
			Signer:                 delegate,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: ecosystemParticipantID,
			Did:                    validDid,
			EffectiveFrom:          &futureTime,
			// EffectiveUntil nil
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "effective_until must be set when validator_participant has effective_until")
		require.Nil(t, resp)
	})

	t.Run("Valid - both effective_until null when validator_participant never expires", func(t *testing.T) {
		resp, err := ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation:            otherAuthority,
			Signer:                 delegate,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: neverExpireParticipantID,
			Did:                    "did:example:neverexpire",
			EffectiveFrom:          &futureTime,
			// EffectiveUntil nil - OK because validator_participant also has nil
		})
		require.NoError(t, err)
		require.NotNil(t, resp)
	})

	t.Run("Invalid - VERIFIER with validation_fees", func(t *testing.T) {
		resp, err := ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation:            authority,
			Signer:                 delegate,
			Role:                   types.ParticipantRole_VERIFIER,
			ValidatorParticipantId: ecosystemParticipantID,
			Did:                    "did:example:verifier2",
			EffectiveFrom:          &futureTime,
			EffectiveUntil:         &farFuture,
			ValidationFees:         100,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "validation_fees")
		require.Nil(t, resp)
	})

	t.Run("Invalid - non-OPEN management mode", func(t *testing.T) {
		mockCsKeeper.UpdateMockCredentialSchema(2, trID,
			cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
			cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

		// Create ecosystem participant for schema 2
		ecoParticipantS2 := types.Participant{
			SchemaId:       2,
			Role:           types.ParticipantRole_ECOSYSTEM,
			CorporationId:  trkKeeper.RegisterCorp(authority),
			Created:        &now,
			Modified:       &now,
			OpState:        types.OnboardingState_VALIDATED,
			EffectiveFrom:  &pastTime,
			EffectiveUntil: &farFuture,
		}
		ecoParticipantS2ID, err := k.CreateParticipant(sdkCtx, ecoParticipantS2)
		require.NoError(t, err)

		resp, err := ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation:            authority,
			Signer:                 delegate,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: ecoParticipantS2ID,
			Did:                    validDid,
			EffectiveFrom:          &futureTime,
			EffectiveUntil:         &farFuture,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "not OPEN")
		require.Nil(t, resp)
	})
}

func TestSelfCreateParticipant_EffectiveFromResolution(t *testing.T) {
	k, ms, mockCsKeeper, trkKeeper, ctx, _ := setupMsgServerWithDelegation(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	authority := sdk.AccAddress([]byte("test_authority_addr")).String()
	delegate := sdk.AccAddress([]byte("test_delegate_addr")).String()
	validDid := "did:example:123456789abcdefghi"
	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)
	futureTime := now.Add(1 * time.Hour)
	farFuture := now.Add(24 * time.Hour)

	trID := trkKeeper.CreateMockEcosystem(authority, validDid)
	mockCsKeeper.UpdateMockCredentialSchema(1, trID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN)

	corpID := trkKeeper.RegisterCorp(authority)
	activeValidator := types.Participant{
		SchemaId: 1, Role: types.ParticipantRole_ECOSYSTEM, Did: validDid,
		CorporationId: corpID, Created: &now, Modified: &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime, EffectiveUntil: &farFuture,
	}
	activeValidatorID, err := k.CreateParticipant(sdkCtx, activeValidator)
	require.NoError(t, err)

	futureValidator := types.Participant{
		SchemaId: 1, Role: types.ParticipantRole_ECOSYSTEM, Did: validDid,
		CorporationId: corpID, Created: &now, Modified: &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &futureTime, EffectiveUntil: &farFuture,
	}
	futureValidatorID, err := k.CreateParticipant(sdkCtx, futureValidator)
	require.NoError(t, err)

	t.Run("nil effective_from resolves to block time", func(t *testing.T) {
		resp, err := ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation: authority, Signer: delegate,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: activeValidatorID,
			Did:                    validDid,
			EffectiveUntil:         &farFuture,
		})
		require.NoError(t, err)
		participant, err := k.GetParticipantByID(sdkCtx, resp.Id)
		require.NoError(t, err)
		require.NotNil(t, participant.EffectiveFrom)
		require.Equal(t, now.Unix(), participant.EffectiveFrom.Unix())
		require.NoError(t, keeper.IsValidParticipant(participant, now),
			"participant must be active in its creation block")

		var found bool
		for _, ev := range sdkCtx.EventManager().Events() {
			if ev.Type != types.EventTypeCreateParticipant {
				continue
			}
			for _, attr := range ev.Attributes {
				if attr.Key == types.AttributeKeyEffectiveFrom {
					require.Equal(t, now.String(), attr.Value)
					found = true
				}
			}
		}
		require.True(t, found, "event must carry the resolved effective_from")
	})

	t.Run("effective_from equal to block time accepted", func(t *testing.T) {
		resp, err := ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation: authority, Signer: delegate,
			Role:                   types.ParticipantRole_VERIFIER,
			ValidatorParticipantId: activeValidatorID,
			Did:                    validDid,
			EffectiveFrom:          &now,
			EffectiveUntil:         &farFuture,
		})
		require.NoError(t, err)
		participant, err := k.GetParticipantByID(sdkCtx, resp.Id)
		require.NoError(t, err)
		require.Equal(t, now.Unix(), participant.EffectiveFrom.Unix())
		require.NoError(t, keeper.IsValidParticipant(participant, now),
			"participant must be active in its creation block")
	})

	t.Run("nil effective_from with validator starting at block time accepted", func(t *testing.T) {
		boundaryValidator := types.Participant{
			SchemaId: 1, Role: types.ParticipantRole_ECOSYSTEM, Did: validDid,
			CorporationId: corpID, Created: &now, Modified: &now,
			OpState:       types.OnboardingState_VALIDATED,
			EffectiveFrom: &now,
		}
		boundaryValidatorID, err := k.CreateParticipant(sdkCtx, boundaryValidator)
		require.NoError(t, err)

		resp, err := ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation: authority, Signer: delegate,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: boundaryValidatorID,
			Did:                    validDid,
		})
		require.NoError(t, err)
		participant, err := k.GetParticipantByID(sdkCtx, resp.Id)
		require.NoError(t, err)
		require.Equal(t, now.Unix(), participant.EffectiveFrom.Unix())
		require.Nil(t, participant.EffectiveUntil)
	})

	t.Run("effective_from before block time rejected", func(t *testing.T) {
		_, err := ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation: authority, Signer: delegate,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: activeValidatorID,
			Did:                    validDid,
			EffectiveFrom:          &pastTime,
			EffectiveUntil:         &farFuture,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "effective_from must not be before the current block time")
	})

	t.Run("nil effective_from with future validator rejected", func(t *testing.T) {
		_, err := ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation: authority, Signer: delegate,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: futureValidatorID,
			Did:                    validDid,
			EffectiveUntil:         &farFuture,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "effective_from must be >= validator_participant.effective_from")
	})

	t.Run("nil effective_from with effective_until at block time rejected", func(t *testing.T) {
		_, err := ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation: authority, Signer: delegate,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: activeValidatorID,
			Did:                    "did:example:untilnow",
			EffectiveUntil:         &now,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "effective_until must be greater than effective_from")
	})
}

// =============================================================================
// CreateRootParticipant - effective_from resolution [MOD-PP-MSG-7-2-1]
// =============================================================================
// effective_from is optional; if present it must not be before the block time,
// if absent it resolves to the block time at execution.

func TestCreateRootParticipant(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx := setupMsgServer(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	validDid := "did:example:123456789abcdefghi"
	authority := sdk.AccAddress([]byte("test_authority______")).String()
	delegate := authority // self-delegation
	otherAddr := sdk.AccAddress([]byte("other_address_______")).String()

	// Create trust registry where authority is the controller
	trID := trkKeeper.CreateMockEcosystem(authority, validDid)

	// Create credential schema linked to the trust registry
	csKeeper.UpdateMockCredentialSchema(1, trID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()
	futureTime := now.Add(1 * time.Hour)
	pastTime := now.Add(-1 * time.Hour)
	farFutureTime := now.Add(24 * time.Hour)
	veryFarFuture := now.Add(48 * time.Hour)

	testCases := []struct {
		name      string
		msg       *types.MsgCreateRootParticipant
		expectErr bool
		errMsg    string
	}{
		// === Basic checks [MOD-PP-MSG-7-2-1] ===
		{
			name: "2. Reject past effective_from",
			msg: &types.MsgCreateRootParticipant{
				Corporation: authority, Signer: delegate,
				SchemaId: 1, Did: validDid,

				EffectiveFrom: &pastTime,
			},
			expectErr: true,
			errMsg:    "effective_from must not be before the current block time",
		},
		{
			name: "4. Reject effective_until <= effective_from",
			msg: &types.MsgCreateRootParticipant{
				Corporation: authority, Signer: delegate,
				SchemaId: 1, Did: validDid,

				EffectiveFrom:  &futureTime,
				EffectiveUntil: &futureTime, // equal, not greater
			},
			expectErr: true,
			errMsg:    "effective_until must be greater than effective_from",
		},
		{
			name: "5. Reject invalid schema ID (not found)",
			msg: &types.MsgCreateRootParticipant{
				Corporation: authority, Signer: delegate,
				SchemaId: 999, Did: validDid,
				EffectiveFrom: &futureTime,
			},
			expectErr: true,
			errMsg:    "credential schema not found",
		},
		// === Participant checks [MOD-PP-MSG-7-2-2] ===
		{
			name: "6. Reject authority not TR controller",
			msg: &types.MsgCreateRootParticipant{
				Corporation: otherAddr, Signer: otherAddr,
				SchemaId: 1, Did: validDid,

				EffectiveFrom:  &futureTime,
				EffectiveUntil: &farFutureTime,
			},
			expectErr: true,
			errMsg:    "does not control",
		},
		// === Happy path [MOD-PP-MSG-7-3] ===
		{
			name: "7. Happy path with effective_until",
			msg: &types.MsgCreateRootParticipant{
				Corporation: authority, Signer: delegate,
				SchemaId: 1, Did: validDid,
				EffectiveFrom:    &futureTime,
				EffectiveUntil:   &farFutureTime,
				ValidationFees:   100,
				IssuanceFees:     200,
				VerificationFees: 300,
			},
			expectErr: false,
		},
		{
			name: "8. Happy path with nil effective_until (never expires)",
			msg: &types.MsgCreateRootParticipant{
				Corporation: authority, Signer: delegate,
				SchemaId: 1, Did: "did:example:second",
				EffectiveFrom:  &veryFarFuture,
				EffectiveUntil: nil,
			},
			expectErr: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := ms.CreateRootParticipant(ctx, tc.msg)

			if tc.expectErr {
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.errMsg)
				require.Nil(t, resp)
			} else {
				require.NoError(t, err)
				require.NotNil(t, resp)

				// [MOD-PP-MSG-7-3] verify created participant per spec:
				// participant.type is hardcoded to ECOSYSTEM, and participant.vs_operator is not set by this message.
				participant, err := k.GetParticipantByID(sdkCtx, resp.Id)
				require.NoError(t, err)
				require.Equal(t, tc.msg.SchemaId, participant.SchemaId)
				require.Equal(t, types.ParticipantRole_ECOSYSTEM, participant.Role,
					"Create Root Participant MUST hardcode participant.type to ECOSYSTEM per spec [MOD-PP-MSG-7-3]")
				require.Empty(t, participant.VsOperator,
					"Create Root Participant MUST NOT set participant.vs_operator per spec [MOD-PP-MSG-7-3]")
				require.Equal(t, tc.msg.Did, participant.Did)
				require.NotZero(t, participant.CorporationId)
				require.Equal(t, now, *participant.Created)
				require.Equal(t, now, *participant.Modified)
				require.Equal(t, tc.msg.EffectiveFrom.Unix(), participant.EffectiveFrom.Unix())
				if tc.msg.EffectiveUntil != nil {
					require.Equal(t, tc.msg.EffectiveUntil.Unix(), participant.EffectiveUntil.Unix())
				} else {
					require.Nil(t, participant.EffectiveUntil)
				}
				require.Equal(t, tc.msg.ValidationFees, participant.ValidationFees)
				require.Equal(t, tc.msg.IssuanceFees, participant.IssuanceFees)
				require.Equal(t, tc.msg.VerificationFees, participant.VerificationFees)
				require.Equal(t, uint64(0), participant.Deposit)
			}
		})
	}
}

func TestCreateRootParticipant_EffectiveFromResolution(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx := setupMsgServer(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	validDid := "did:example:123456789abcdefghi"
	authority := sdk.AccAddress([]byte("test_authority______")).String()
	trID := trkKeeper.CreateMockEcosystem(authority, validDid)

	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)
	farFuture := now.Add(24 * time.Hour)

	// one schema per creation to keep the overlap check out of the way
	// (except the final subtest, which deliberately reuses schema 1)
	for i := uint64(1); i <= 5; i++ {
		csKeeper.UpdateMockCredentialSchema(i, trID,
			cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
			cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	}

	t.Run("nil effective_from resolves to block time", func(t *testing.T) {
		resp, err := ms.CreateRootParticipant(ctx, &types.MsgCreateRootParticipant{
			Corporation: authority, Signer: authority,
			SchemaId: 1, Did: validDid,
			EffectiveUntil: &farFuture,
		})
		require.NoError(t, err)
		participant, err := k.GetParticipantByID(sdkCtx, resp.Id)
		require.NoError(t, err)
		require.NotNil(t, participant.EffectiveFrom)
		require.Equal(t, now.Unix(), participant.EffectiveFrom.Unix())
		require.NoError(t, keeper.IsValidParticipant(participant, now),
			"participant must be active in its creation block")

		var found bool
		for _, ev := range sdkCtx.EventManager().Events() {
			if ev.Type != types.EventTypeCreateRootParticipant {
				continue
			}
			for _, attr := range ev.Attributes {
				if attr.Key == types.AttributeKeyEffectiveFrom {
					require.Equal(t, now.String(), attr.Value)
					found = true
				}
			}
		}
		require.True(t, found, "event must carry the resolved effective_from")
	})

	t.Run("effective_from equal to block time accepted", func(t *testing.T) {
		resp, err := ms.CreateRootParticipant(ctx, &types.MsgCreateRootParticipant{
			Corporation: authority, Signer: authority,
			SchemaId: 2, Did: validDid,
			EffectiveFrom: &now, EffectiveUntil: &farFuture,
		})
		require.NoError(t, err)
		participant, err := k.GetParticipantByID(sdkCtx, resp.Id)
		require.NoError(t, err)
		require.Equal(t, now.Unix(), participant.EffectiveFrom.Unix())
		require.NoError(t, keeper.IsValidParticipant(participant, now))
	})

	t.Run("effective_from before block time rejected", func(t *testing.T) {
		_, err := ms.CreateRootParticipant(ctx, &types.MsgCreateRootParticipant{
			Corporation: authority, Signer: authority,
			SchemaId: 3, Did: validDid,
			EffectiveFrom: &pastTime, EffectiveUntil: &farFuture,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "effective_from must not be before the current block time")
	})

	t.Run("nil effective_from with effective_until at block time rejected", func(t *testing.T) {
		_, err := ms.CreateRootParticipant(ctx, &types.MsgCreateRootParticipant{
			Corporation: authority, Signer: authority,
			SchemaId: 4, Did: validDid,
			EffectiveUntil: &now,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "effective_until must be greater than effective_from")
	})

	t.Run("nil effective_from and nil effective_until never expires", func(t *testing.T) {
		resp, err := ms.CreateRootParticipant(ctx, &types.MsgCreateRootParticipant{
			Corporation: authority, Signer: authority,
			SchemaId: 5, Did: validDid,
		})
		require.NoError(t, err)
		participant, err := k.GetParticipantByID(sdkCtx, resp.Id)
		require.NoError(t, err)
		require.Equal(t, now.Unix(), participant.EffectiveFrom.Unix())
		require.Nil(t, participant.EffectiveUntil)
	})

	t.Run("nil effective_from runs the overlap check on the resolved value", func(t *testing.T) {
		// schema 1 already holds the participant from the first subtest
		// (effective until farFuture), so the resolved block-time value overlaps it
		later := now.Add(48 * time.Hour)
		_, err := ms.CreateRootParticipant(ctx, &types.MsgCreateRootParticipant{
			Corporation: authority, Signer: authority,
			SchemaId: 1, Did: validDid,
			EffectiveUntil: &later,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "overlap")
	})
}

func TestCreateRootParticipant_OverlapChecks(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx := setupMsgServer(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	validDid := "did:example:overlap_test"
	authority := sdk.AccAddress([]byte("test_authority______")).String()
	delegate := authority

	trID := trkKeeper.CreateMockEcosystem(authority, validDid)
	csKeeper.UpdateMockCredentialSchema(1, trID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()

	// Create an existing participant: effective_from=+1h, effective_until=+24h
	existingFrom := now.Add(1 * time.Hour)
	existingUntil := now.Add(24 * time.Hour)
	resp, err := ms.CreateRootParticipant(ctx, &types.MsgCreateRootParticipant{
		Corporation: authority, Signer: delegate,
		SchemaId: 1, Did: validDid,

		EffectiveFrom:  &existingFrom,
		EffectiveUntil: &existingUntil,
	})
	require.NoError(t, err)
	require.NotNil(t, resp)

	t.Run("1. Overlap: new effective_from before existing effective_until", func(t *testing.T) {
		// new effective_from = +12h, existing effective_until = +24h
		// existing.effective_until > new.effective_from → abort
		newFrom := now.Add(12 * time.Hour)
		newUntil := now.Add(48 * time.Hour)
		_, err := ms.CreateRootParticipant(ctx, &types.MsgCreateRootParticipant{
			Corporation: authority, Signer: delegate,
			SchemaId: 1, Did: validDid,

			EffectiveFrom:  &newFrom,
			EffectiveUntil: &newUntil,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "overlap")
	})

	t.Run("2. No overlap: new window starts after existing ends", func(t *testing.T) {
		// new window [+25h, +48h) is disjoint from existing [+1h, +24h)
		newFrom := now.Add(25 * time.Hour)
		newUntil := now.Add(48 * time.Hour)
		resp, err := ms.CreateRootParticipant(ctx, &types.MsgCreateRootParticipant{
			Corporation: authority, Signer: delegate,
			SchemaId: 1, Did: validDid,

			EffectiveFrom:  &newFrom,
			EffectiveUntil: &newUntil,
		})
		require.NoError(t, err)
		require.NotNil(t, resp)
	})

	t.Run("3. Overlap: existing participant with nil effective_until (never expires)", func(t *testing.T) {
		// Create a new schema to test with nil effective_until
		csKeeper.UpdateMockCredentialSchema(2, trID,
			cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
			cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

		neverExpiresFrom := now.Add(1 * time.Hour)
		resp2, err := ms.CreateRootParticipant(ctx, &types.MsgCreateRootParticipant{
			Corporation: authority, Signer: delegate,
			SchemaId: 2, Did: validDid,

			EffectiveFrom:  &neverExpiresFrom,
			EffectiveUntil: nil, // Never expires
		})
		require.NoError(t, err)
		require.NotNil(t, resp2)

		// Now try to create another one → should fail because existing never expires
		newFrom := now.Add(48 * time.Hour)
		newUntil := now.Add(72 * time.Hour)
		_, err = ms.CreateRootParticipant(ctx, &types.MsgCreateRootParticipant{
			Corporation: authority, Signer: delegate,
			SchemaId: 2, Did: validDid,

			EffectiveFrom:  &newFrom,
			EffectiveUntil: &newUntil,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "never expires")
		require.Contains(t, err.Error(), "SetParticipantEffectiveUntil")
	})

	t.Run("4. Revoked/slashed/repaid participants excluded from overlap", func(t *testing.T) {
		// Create a new schema to test with
		csKeeper.UpdateMockCredentialSchema(3, trID,
			cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
			cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

		revokedFrom := now.Add(1 * time.Hour)
		revokedUntil := now.Add(100 * time.Hour)
		resp3, err := ms.CreateRootParticipant(ctx, &types.MsgCreateRootParticipant{
			Corporation: authority, Signer: delegate,
			SchemaId: 3, Did: validDid,

			EffectiveFrom:  &revokedFrom,
			EffectiveUntil: &revokedUntil,
		})
		require.NoError(t, err)

		// Mark the participant as revoked
		participant, err := k.GetParticipantByID(sdkCtx, resp3.Id)
		require.NoError(t, err)
		revokedTime := now
		participant.Revoked = &revokedTime
		err = k.Participant.Set(sdkCtx, participant.Id, participant)
		require.NoError(t, err)

		// Now create a new participant that would overlap if the revoked one was active → should succeed
		newFrom := now.Add(2 * time.Hour)
		newUntil := now.Add(50 * time.Hour)
		_, err = ms.CreateRootParticipant(ctx, &types.MsgCreateRootParticipant{
			Corporation: authority, Signer: delegate,
			SchemaId: 3, Did: validDid,

			EffectiveFrom:  &newFrom,
			EffectiveUntil: &newUntil,
		})
		require.NoError(t, err)
	})

	t.Run("5. No overlap: successor window after existing ends", func(t *testing.T) {
		csKeeper.UpdateMockCredentialSchema(4, trID,
			cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
			cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

		firstFrom := now.Add(1 * time.Hour)
		firstUntil := now.Add(5 * time.Hour)
		_, err := ms.CreateRootParticipant(ctx, &types.MsgCreateRootParticipant{
			Corporation: authority, Signer: delegate,
			SchemaId: 4, Did: validDid,

			EffectiveFrom:  &firstFrom,
			EffectiveUntil: &firstUntil,
		})
		require.NoError(t, err)

		// successor window [+6h, +10h) starts after the existing [+1h, +5h) ends
		secondFrom := now.Add(6 * time.Hour)
		secondUntil := now.Add(10 * time.Hour)
		resp, err := ms.CreateRootParticipant(ctx, &types.MsgCreateRootParticipant{
			Corporation: authority, Signer: delegate,
			SchemaId: 4, Did: validDid,

			EffectiveFrom:  &secondFrom,
			EffectiveUntil: &secondUntil,
		})
		require.NoError(t, err)
		require.NotNil(t, resp)
	})
}

func TestCreateRootParticipant_AuthzCheck(t *testing.T) {
	_, ms, csKeeper, trkKeeper, ctx, delKeeper := setupMsgServerWithDelegation(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	validDid := "did:example:authzcheck"
	authority := sdk.AccAddress([]byte("test_authority______")).String()
	delegate := sdk.AccAddress([]byte("test_delegate_______")).String()

	trID := trkKeeper.CreateMockEcosystem(authority, validDid)
	csKeeper.UpdateMockCredentialSchema(1, trID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	futureTime := sdkCtx.BlockTime().Add(1 * time.Hour)
	farFuture := sdkCtx.BlockTime().Add(24 * time.Hour)

	t.Run("AUTHZ-CHECK failure aborts", func(t *testing.T) {
		delKeeper.ErrToReturn = fmt.Errorf("delegate authorization not found")
		defer func() { delKeeper.ErrToReturn = nil }()

		_, err := ms.CreateRootParticipant(ctx, &types.MsgCreateRootParticipant{
			Corporation: authority, Signer: delegate,
			SchemaId: 1, Did: validDid,

			EffectiveFrom:  &futureTime,
			EffectiveUntil: &farFuture,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "authorization check failed")
	})

	t.Run("AUTHZ-CHECK success allows creation", func(t *testing.T) {
		resp, err := ms.CreateRootParticipant(ctx, &types.MsgCreateRootParticipant{
			Corporation: authority, Signer: delegate,
			SchemaId: 1, Did: validDid,

			EffectiveFrom:  &futureTime,
			EffectiveUntil: &farFuture,
		})
		require.NoError(t, err)
		require.NotNil(t, resp)
	})
}

// =============================================================================
// ISSUE #193: StartParticipantOP - Validator participant must be ACTIVE
// =============================================================================
// This test validates that StartParticipantOP requires the validator participant
// to be ACTIVE (not INACTIVE, REVOKED, EXPIRED, etc). Per spec:
// - validator_participant must be a valid participant
// - If effective_from is null or in the future, participant is INACTIVE/FUTURE
// - If revoked, slashed, or expired, participant is invalid

func TestStartParticipantVP_ValidatorMustBeActive(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx := setupMsgServer(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	// Set specific block time for consistent testing
	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	creator := sdk.AccAddress([]byte("test_creator")).String()
	validDid := "did:example:123456789abcdefghi"

	// Create trust registry
	trID := trkKeeper.CreateMockEcosystem(creator, validDid)

	// Create mock credential schema
	csKeeper.UpdateMockCredentialSchema(1, trID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)     // In the past - for ACTIVE participants
	futureTime := now.Add(1 * time.Hour)    // In the future - for FUTURE/INACTIVE participants
	expiredTime := now.Add(-24 * time.Hour) // Far in the past - for EXPIRED participants

	// Create an ACTIVE validator participant (valid case for comparison)
	activeValidatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(creator),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime, // In the past = ACTIVE
	}
	activeValidatorParticipantID, err := k.CreateParticipant(sdkCtx, activeValidatorParticipant)
	require.NoError(t, err)

	// Issue #193: Create a validator participant with NO effective_from (INACTIVE)
	inactiveValidatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(creator),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: nil, // NULL effective_from = INACTIVE
	}
	inactiveValidatorParticipantID, err := k.CreateParticipant(sdkCtx, inactiveValidatorParticipant)
	require.NoError(t, err)

	// Issue #193: Create a validator participant with FUTURE effective_from
	futureValidatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(creator),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &futureTime, // Future effective_from = not yet ACTIVE
	}
	futureValidatorParticipantID, err := k.CreateParticipant(sdkCtx, futureValidatorParticipant)
	require.NoError(t, err)

	// Issue #193: Create an EXPIRED validator participant
	expiredValidatorParticipant := types.Participant{
		SchemaId:       1,
		Role:           types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId:  trkKeeper.RegisterCorp(creator),
		Created:        &now,
		Adjusted:       &now,
		Modified:       &now,
		OpState:        types.OnboardingState_VALIDATED,
		EffectiveFrom:  &expiredTime,
		EffectiveUntil: &pastTime, // Already expired
	}
	expiredValidatorParticipantID, err := k.CreateParticipant(sdkCtx, expiredValidatorParticipant)
	require.NoError(t, err)

	testCases := []struct {
		name      string
		msg       *types.MsgStartParticipantOP
		expectErr bool
		errMsg    string
	}{
		{
			// Baseline: Active validator should work
			name: "Issue #193: Accept ACTIVE validator - valid case",
			msg: &types.MsgStartParticipantOP{
				Corporation:            creator,
				Signer:                 creator,
				Role:                   types.ParticipantRole_ISSUER,
				ValidatorParticipantId: activeValidatorParticipantID,
				Did:                    validDid,
			},
			expectErr: false,
			errMsg:    "",
		},
		{
			// Issue #193: Validator with null effective_from should be rejected
			name: "Issue #193: Reject INACTIVE validator - effective_from is null",
			msg: &types.MsgStartParticipantOP{
				Corporation:            creator,
				Signer:                 creator,
				Role:                   types.ParticipantRole_ISSUER,
				ValidatorParticipantId: inactiveValidatorParticipantID,
				Did:                    validDid,
			},
			expectErr: true,
			errMsg:    "validator participant is not valid",
		},
		{
			// Issue #193: Validator with future effective_from should be rejected
			name: "Issue #193: Reject FUTURE validator - effective_from is in the future",
			msg: &types.MsgStartParticipantOP{
				Corporation:            creator,
				Signer:                 creator,
				Role:                   types.ParticipantRole_ISSUER,
				ValidatorParticipantId: futureValidatorParticipantID,
				Did:                    validDid,
			},
			expectErr: true,
			errMsg:    "validator participant is not valid",
		},
		{
			// Issue #193: Expired validator should be rejected
			name: "Issue #193: Reject EXPIRED validator - effective_until has passed",
			msg: &types.MsgStartParticipantOP{
				Corporation:            creator,
				Signer:                 creator,
				Role:                   types.ParticipantRole_ISSUER,
				ValidatorParticipantId: expiredValidatorParticipantID,
				Did:                    validDid,
			},
			expectErr: true,
			errMsg:    "validator participant is not valid",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := ms.StartParticipantOP(ctx, tc.msg)

			if tc.expectErr {
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.errMsg)
				require.Nil(t, resp)
			} else {
				require.NoError(t, err)
				require.NotNil(t, resp)
			}
		})
	}
}

// =============================================================================
// ISSUE #196: RevokeParticipant - Allow revoking not-yet-active participants
// =============================================================================
// This test validates that RevokeParticipant allows revoking participants that
// are not yet active (e.g., effective_from is in the future or null).
// Per spec, no IsValidParticipant check is required for revocation.

// TestRevokeParticipant_RequiresActiveParticipant tests that v4 spec requires
// applicant_participant to be an active participant (reverting Issue #196 relaxation).
func TestRevokeParticipant_RequiresActiveParticipant(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx := setupMsgServer(t)
	_ = trkKeeper
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	// Set specific block time for consistent testing
	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	authority := sdk.AccAddress([]byte("test_authority__")).String()
	delegateAddr := sdk.AccAddress([]byte("test_delegate___")).String()

	// Create mock credential schema
	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)
	futureTime := now.Add(1 * time.Hour)

	// Create an ACTIVE participant (for comparison)
	activeParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(authority),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime, // ACTIVE
	}
	activeParticipantID, err := k.CreateParticipant(sdkCtx, activeParticipant)
	require.NoError(t, err)

	// Create a participant with FUTURE effective_from (not yet active)
	futureParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(authority),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &futureTime, // FUTURE - not yet active
	}
	futureParticipantID, err := k.CreateParticipant(sdkCtx, futureParticipant)
	require.NoError(t, err)

	// Create a participant with NULL effective_from (inactive)
	inactiveParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(authority),
		Created:       &now,
		Adjusted:      &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: nil, // INACTIVE - no effective_from
	}
	inactiveParticipantID, err := k.CreateParticipant(sdkCtx, inactiveParticipant)
	require.NoError(t, err)

	testCases := []struct {
		name      string
		msg       *types.MsgRevokeParticipant
		expectErr bool
		errMsg    string
	}{
		{
			// Baseline: Revoking an ACTIVE participant should work
			name: "Revoke ACTIVE participant - valid case",
			msg: &types.MsgRevokeParticipant{
				Corporation: authority,
				Signer:      delegateAddr,
				Id:          activeParticipantID,
			},
			expectErr: false,
			errMsg:    "",
		},
		{
			// v4 spec: FUTURE participant (not yet active) should be rejected
			name: "Revoke FUTURE participant - not yet active should be rejected",
			msg: &types.MsgRevokeParticipant{
				Corporation: authority,
				Signer:      delegateAddr,
				Id:          futureParticipantID,
			},
			expectErr: true,
			errMsg:    "applicant participant is not active",
		},
		{
			// v4 spec: INACTIVE participant (null effective_from) should be rejected
			name: "Revoke INACTIVE participant - null effective_from should be rejected",
			msg: &types.MsgRevokeParticipant{
				Corporation: authority,
				Signer:      delegateAddr,
				Id:          inactiveParticipantID,
			},
			expectErr: true,
			errMsg:    "applicant participant is not active",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := ms.RevokeParticipant(ctx, tc.msg)

			if tc.expectErr {
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.errMsg)
				require.Nil(t, resp)
			} else {
				require.NoError(t, err)
				require.NotNil(t, resp)

				// Verify the participant was revoked
				participant, err := k.GetParticipantByID(sdkCtx, tc.msg.Id)
				require.NoError(t, err)
				require.NotNil(t, participant.Revoked, "Participant should be revoked")
			}
		})
	}
}

// TestRevokeParticipant_KeepsDeposit tests [MOD-PP-MSG-9-3]: revoke leaves the deposit locked and slashable.
func TestRevokeParticipant_KeepsDeposit(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, _, _, bankKeeper := setupMsgServerWithTrustDeposit(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx).WithBlockTime(time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC))
	ctx = sdkCtx

	owner := sdk.AccAddress([]byte("test_authority__")).String()
	delegate := sdk.AccAddress([]byte("test_delegate___")).String()
	ecoCtrl := sdk.AccAddress([]byte("test_eco_ctrl___")).String()

	ecID := trkKeeper.CreateMockEcosystem(ecoCtrl, "did:example:ecosystem")
	csKeeper.UpdateMockCredentialSchema(1, ecID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)
	create := func(p types.Participant) uint64 {
		p.SchemaId = 1
		p.Role = types.ParticipantRole_ISSUER
		p.CorporationId = trkKeeper.RegisterCorp(owner)
		p.Created, p.Modified, p.EffectiveFrom = &now, &now, &past
		id, err := k.CreateParticipant(sdkCtx, p)
		require.NoError(t, err)
		return id
	}
	get := func(id uint64) types.Participant {
		p, err := k.GetParticipantByID(sdkCtx, id)
		require.NoError(t, err)
		return p
	}
	revoke := func(id uint64) error {
		_, err := ms.RevokeParticipant(ctx, &types.MsgRevokeParticipant{Corporation: owner, Signer: delegate, Id: id})
		return err
	}
	cancel := func(id uint64) error {
		_, err := ms.CancelParticipantOPLastRequest(ctx, &types.MsgCancelParticipantOPLastRequest{Corporation: owner, Signer: delegate, Id: id})
		return err
	}
	slash := func(id, amount uint64) error {
		_, err := ms.SlashParticipantTrustDeposit(ctx, &types.MsgSlashParticipantTrustDeposit{
			Corporation: ecoCtrl, Signer: delegate, Id: id, Amount: amount, Reason: "fraud",
		})
		return err
	}

	t.Run("revoke does not touch the trust deposit", func(t *testing.T) {
		id := create(types.Participant{OpState: types.OnboardingState_VALIDATED, Deposit: 1000})
		sends := len(bankKeeper.ModuleSends)

		require.NoError(t, revoke(id))

		require.Len(t, bankKeeper.ModuleSends, sends)
		p := get(id)
		require.Equal(t, uint64(1000), p.Deposit)
		require.Equal(t, now, *p.Revoked)
		require.Equal(t, now, *p.Modified)
	})

	t.Run("self-revoked participant can still be slashed up to its deposit", func(t *testing.T) {
		id := create(types.Participant{OpState: types.OnboardingState_VALIDATED, Deposit: 1000})
		require.NoError(t, revoke(id))

		require.ErrorContains(t, slash(id, 1001), "amount exceeds available deposit: 1001 > 1000")
		require.NoError(t, slash(id, 1000))
		require.Equal(t, uint64(1000), get(id).SlashedDeposit)
	})

	t.Run("deposit above max int64 does not block revoke", func(t *testing.T) {
		id := create(types.Participant{OpState: types.OnboardingState_VALIDATED, Deposit: math.MaxUint64})

		require.NoError(t, revoke(id))
		require.Equal(t, uint64(math.MaxUint64), get(id).Deposit)
	})

	pendingRenewal := types.Participant{
		OpState: types.OnboardingState_PENDING, OpExp: &future, Deposit: 150, OpCurrentDeposit: 50,
	}

	refund := keepertest.ModuleOutflow{Module: types.ModuleName, To: sdk.MustAccAddressFromBech32(owner), Coins: sdk.NewCoins(sdk.NewInt64Coin(types.BondDenom, 50))}
	t.Run("renewal deposit is refunded once when revoke follows cancel", func(t *testing.T) {
		id := create(pendingRenewal)
		outflows := len(bankKeeper.ModuleOutflows)

		require.NoError(t, cancel(id))
		require.NoError(t, revoke(id))

		require.Equal(t, []keepertest.ModuleOutflow{refund}, bankKeeper.ModuleOutflows[outflows:])
		require.Zero(t, get(id).OpCurrentDeposit)
		require.Equal(t, uint64(150), get(id).Deposit)
	})

	t.Run("renewal deposit is refunded once when cancel follows revoke", func(t *testing.T) {
		id := create(pendingRenewal)
		outflows := len(bankKeeper.ModuleOutflows)

		require.NoError(t, revoke(id))
		require.NoError(t, cancel(id))

		require.Equal(t, []keepertest.ModuleOutflow{refund}, bankKeeper.ModuleOutflows[outflows:])
		p := get(id)
		require.Equal(t, uint64(150), p.Deposit)
		require.Zero(t, p.OpCurrentDeposit)
	})
}

// TestStartParticipantVP_OverlapCheck tests [MOD-PP-MSG-1-2-4]: a second onboarding
// process in the same (validator_participant_id, role, corporation_id, did) context
// is blocked while one is PENDING, and by a never-expiring VALIDATED entry.
func TestStartParticipantVP_OverlapCheck(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx := setupMsgServer(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	creator := sdk.AccAddress([]byte("test_creator")).String()
	validDid := "did:example:123456789abcdefghi"

	trID := trkKeeper.CreateMockEcosystem(creator, validDid)
	csKeeper.UpdateMockCredentialSchema(1, trID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)
	validatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(creator),
		Created:       &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime,
	}
	validatorParticipantID, err := k.CreateParticipant(sdkCtx, validatorParticipant)
	require.NoError(t, err)

	// First VP should succeed
	msg := &types.MsgStartParticipantOP{
		Corporation:            creator,
		Signer:                 creator,
		Role:                   types.ParticipantRole_ISSUER,
		ValidatorParticipantId: validatorParticipantID,
		Did:                    validDid,
	}
	resp, err := ms.StartParticipantOP(ctx, msg)
	require.NoError(t, err)
	require.NotNil(t, resp)

	// Second OP for the same (validator, role, corporation, did) context must fail
	t.Run("Duplicate PENDING OP in same context", func(t *testing.T) {
		msg2 := &types.MsgStartParticipantOP{
			Corporation:            creator,
			Signer:                 creator,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: validatorParticipantID,
			Did:                    validDid,
		}
		resp2, err := ms.StartParticipantOP(ctx, msg2)
		require.Error(t, err)
		require.Contains(t, err.Error(), "overlap check failed")
		require.Contains(t, err.Error(), "an onboarding process is already running")
		require.Nil(t, resp2)
	})

	// Same validator, same role, different did: a corporation onboards a second service
	t.Run("Same validator different did no overlap", func(t *testing.T) {
		msg2 := &types.MsgStartParticipantOP{
			Corporation:            creator,
			Signer:                 creator,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: validatorParticipantID,
			Did:                    "did:example:different-did",
		}
		resp2, err := ms.StartParticipantOP(ctx, msg2)
		require.NoError(t, err)
		require.NotNil(t, resp2)
	})

	// Different authority should succeed (no overlap)
	t.Run("Different authority no overlap", func(t *testing.T) {
		otherCreator := sdk.AccAddress([]byte("other_creator")).String()
		msg3 := &types.MsgStartParticipantOP{
			Corporation:            otherCreator,
			Signer:                 otherCreator,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: validatorParticipantID,
			Did:                    "did:example:overlap-other-authority",
		}
		resp3, err := ms.StartParticipantOP(ctx, msg3)
		require.NoError(t, err)
		require.NotNil(t, resp3)
	})

	// Different type should succeed (no overlap)
	t.Run("Different type no overlap", func(t *testing.T) {
		// Need a VERIFIER_GRANTOR validator for VERIFIER type
		csKeeper.UpdateMockCredentialSchema(1, trID,
			cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
			cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

		verifierGrantorParticipant := types.Participant{
			SchemaId:      1,
			Role:          types.ParticipantRole_VERIFIER_GRANTOR,
			CorporationId: trkKeeper.RegisterCorp(creator),
			Created:       &now,
			Modified:      &now,
			OpState:       types.OnboardingState_VALIDATED,
			EffectiveFrom: &pastTime,
		}
		vgParticipantID, err := k.CreateParticipant(sdkCtx, verifierGrantorParticipant)
		require.NoError(t, err)

		msg4 := &types.MsgStartParticipantOP{
			Corporation:            creator,
			Signer:                 creator,
			Role:                   types.ParticipantRole_VERIFIER,
			ValidatorParticipantId: vgParticipantID,
			Did:                    validDid,
		}
		resp4, err := ms.StartParticipantOP(ctx, msg4)
		require.NoError(t, err)
		require.NotNil(t, resp4)
	})

	// Same did and role through a second validator: concurrent OPs are allowed
	t.Run("Different validator same did and role no overlap", func(t *testing.T) {
		secondValidator := types.Participant{
			SchemaId:      1,
			Role:          types.ParticipantRole_ISSUER_GRANTOR,
			Did:           validDid,
			CorporationId: trkKeeper.RegisterCorp(creator),
			Created:       &now,
			Modified:      &now,
			OpState:       types.OnboardingState_VALIDATED,
			EffectiveFrom: &pastTime,
		}
		secondValidatorID, err := k.CreateParticipant(sdkCtx, secondValidator)
		require.NoError(t, err)

		msg5 := &types.MsgStartParticipantOP{
			Corporation:            creator,
			Signer:                 creator,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: secondValidatorID,
			Did:                    validDid,
		}
		resp5, err := ms.StartParticipantOP(ctx, msg5)
		require.NoError(t, err)
		require.NotNil(t, resp5)
	})

	// A completed process with an expiry does not block a new one
	t.Run("Expiring VALIDATED entry does not block new OP", func(t *testing.T) {
		expCorp := sdk.AccAddress([]byte("expiring_corp_addr")).String()
		expired := now.Add(-1 * time.Minute)
		entry := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			Did:                    "did:example:expiring-entry",
			CorporationId:          trkKeeper.RegisterCorp(expCorp),
			Created:                &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_VALIDATED,
			EffectiveFrom:          &pastTime,
			EffectiveUntil:         &expired,
		}
		_, err := k.CreateParticipant(sdkCtx, entry)
		require.NoError(t, err)

		msg6 := &types.MsgStartParticipantOP{
			Corporation:            expCorp,
			Signer:                 expCorp,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: validatorParticipantID,
			Did:                    "did:example:expiring-entry",
		}
		resp6, err := ms.StartParticipantOP(ctx, msg6)
		require.NoError(t, err)
		require.NotNil(t, resp6)
	})

	// A completed process that never expires blocks until effective_until is set
	t.Run("Never-expiring VALIDATED entry blocks new OP", func(t *testing.T) {
		nevCorp := sdk.AccAddress([]byte("neverexp_corp_addr")).String()
		entry := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			Did:                    "did:example:never-entry",
			CorporationId:          trkKeeper.RegisterCorp(nevCorp),
			Created:                &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_VALIDATED,
			EffectiveFrom:          &pastTime,
		}
		_, err := k.CreateParticipant(sdkCtx, entry)
		require.NoError(t, err)

		msg7 := &types.MsgStartParticipantOP{
			Corporation:            nevCorp,
			Signer:                 nevCorp,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: validatorParticipantID,
			Did:                    "did:example:never-entry",
		}
		resp7, err := ms.StartParticipantOP(ctx, msg7)
		require.Error(t, err)
		require.Contains(t, err.Error(), "never expires")
		require.Contains(t, err.Error(), "SetParticipantEffectiveUntil")
		require.Nil(t, resp7)
	})

	// A completed process still in effect does not block its successor either:
	// starting the next OP before the current entry expires is the renewal flow
	t.Run("Still-effective VALIDATED entry does not block new OP", func(t *testing.T) {
		stillCorp := sdk.AccAddress([]byte("stilleff_corp_addr")).String()
		future := now.Add(24 * time.Hour)
		entry := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			Did:                    "did:example:still-entry",
			CorporationId:          trkKeeper.RegisterCorp(stillCorp),
			Created:                &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_VALIDATED,
			EffectiveFrom:          &pastTime,
			EffectiveUntil:         &future,
		}
		_, err := k.CreateParticipant(sdkCtx, entry)
		require.NoError(t, err)

		resp, err := ms.StartParticipantOP(ctx, &types.MsgStartParticipantOP{
			Corporation:            stillCorp,
			Signer:                 stillCorp,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: validatorParticipantID,
			Did:                    "did:example:still-entry",
		})
		require.NoError(t, err)
		require.NotNil(t, resp)
	})

	// A cancelled, never-validated process does not trigger the never-expires guard
	t.Run("TERMINATED entry does not block new OP", func(t *testing.T) {
		termCorp := sdk.AccAddress([]byte("terminat_corp_addr")).String()
		entry := types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			Did:                    "did:example:terminated-entry",
			CorporationId:          trkKeeper.RegisterCorp(termCorp),
			Created:                &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_TERMINATED,
		}
		_, err := k.CreateParticipant(sdkCtx, entry)
		require.NoError(t, err)

		resp, err := ms.StartParticipantOP(ctx, &types.MsgStartParticipantOP{
			Corporation:            termCorp,
			Signer:                 termCorp,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: validatorParticipantID,
			Did:                    "did:example:terminated-entry",
		})
		require.NoError(t, err)
		require.NotNil(t, resp)
	})

	// Role is its own context dimension: under ECOSYSTEM onboarding both ISSUER
	// and VERIFIER OPs share one ECOSYSTEM validator and must not collide
	t.Run("Same validator and did different role no overlap", func(t *testing.T) {
		csKeeper.UpdateMockCredentialSchema(2, trID,
			cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS,
			cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)

		roleCorp := sdk.AccAddress([]byte("rolectx_corp_addr_")).String()
		ecoValidator := types.Participant{
			SchemaId:      2,
			Role:          types.ParticipantRole_ECOSYSTEM,
			Did:           "did:example:role-validator",
			CorporationId: trkKeeper.RegisterCorp(creator),
			Created:       &now,
			Modified:      &now,
			OpState:       types.OnboardingState_VALIDATED,
			EffectiveFrom: &pastTime,
		}
		ecoValidatorID, err := k.CreateParticipant(sdkCtx, ecoValidator)
		require.NoError(t, err)

		issuerResp, err := ms.StartParticipantOP(ctx, &types.MsgStartParticipantOP{
			Corporation:            roleCorp,
			Signer:                 roleCorp,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: ecoValidatorID,
			Did:                    "did:example:role-entry",
		})
		require.NoError(t, err)
		require.NotNil(t, issuerResp)

		verifierResp, err := ms.StartParticipantOP(ctx, &types.MsgStartParticipantOP{
			Corporation:            roleCorp,
			Signer:                 roleCorp,
			Role:                   types.ParticipantRole_VERIFIER,
			ValidatorParticipantId: ecoValidatorID,
			Did:                    "did:example:role-entry",
		})
		require.NoError(t, err)
		require.NotNil(t, verifierResp)
	})

	// Overlap is corp-scoped: a foreign corp with the same did fails on DID ownership
	t.Run("Foreign corporation with same did fails on DID ownership not overlap", func(t *testing.T) {
		foreignCorp := sdk.AccAddress([]byte("foreign_corp_addr_")).String()
		_, err := ms.StartParticipantOP(ctx, &types.MsgStartParticipantOP{
			Corporation:            foreignCorp,
			Signer:                 foreignCorp,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: validatorParticipantID,
			Did:                    validDid,
		})
		require.Error(t, err)
		require.NotContains(t, err.Error(), "overlap check failed")
		require.Contains(t, err.Error(), "is controlled by corporation")
	})

	// When a context holds both a PENDING and a never-expiring VALIDATED entry,
	// the running-process error takes precedence
	t.Run("PENDING message wins over never-expiring message", func(t *testing.T) {
		bothCorp := sdk.AccAddress([]byte("both_corp_address_")).String()
		bothCorpID := trkKeeper.RegisterCorp(bothCorp)
		validated := types.Participant{
			SchemaId: 1, Role: types.ParticipantRole_ISSUER, Did: "did:example:both-entry",
			CorporationId: bothCorpID, Created: &now, Modified: &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_VALIDATED,
			EffectiveFrom:          &pastTime,
		}
		_, err := k.CreateParticipant(sdkCtx, validated)
		require.NoError(t, err)
		pending := types.Participant{
			SchemaId: 1, Role: types.ParticipantRole_ISSUER, Did: "did:example:both-entry",
			CorporationId: bothCorpID, Created: &now, Modified: &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
		}
		_, err = k.CreateParticipant(sdkCtx, pending)
		require.NoError(t, err)

		_, err = ms.StartParticipantOP(ctx, &types.MsgStartParticipantOP{
			Corporation:            bothCorp,
			Signer:                 bothCorp,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: validatorParticipantID,
			Did:                    "did:example:both-entry",
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "an onboarding process is already running")
	})
}

// TestStartParticipantVP_OverlapCheck_ExcludesInactive tests [MOD-PP-MSG-1-2-4]:
// revoked and slashed participants must not block a new onboarding process in
// the same (validator_participant_id, role, corporation_id, did) context.
func TestStartParticipantVP_OverlapCheck_ExcludesInactive(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx := setupMsgServer(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	creator := sdk.AccAddress([]byte("test_creator")).String()
	validDid := "did:example:123456789abcdefghi"

	trID := trkKeeper.CreateMockEcosystem(creator, validDid)
	csKeeper.UpdateMockCredentialSchema(1, trID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)
	validatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(creator),
		Created:       &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime,
	}
	validatorParticipantID, err := k.CreateParticipant(sdkCtx, validatorParticipant)
	require.NoError(t, err)

	testCases := []struct {
		name     string
		corp     string
		did      string
		inactive func(p *types.Participant)
	}{
		{
			name: "Revoked participant does not block re-onboarding",
			corp: sdk.AccAddress([]byte("revoked_corp_addr")).String(),
			did:  "did:example:overlap-revoked",
			inactive: func(p *types.Participant) {
				p.Revoked = &pastTime
			},
		},
		{
			name: "Slashed participant does not block re-onboarding",
			corp: sdk.AccAddress([]byte("slashed_corp_addr")).String(),
			did:  "did:example:overlap-slashed",
			inactive: func(p *types.Participant) {
				p.Slashed = &pastTime
			},
		},
		{
			name: "Slashed and repaid participant does not block re-onboarding",
			corp: sdk.AccAddress([]byte("repaid_corp_addr__")).String(),
			did:  "did:example:overlap-repaid",
			inactive: func(p *types.Participant) {
				p.Slashed = &pastTime
				p.Repaid = &pastTime
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Existing VALIDATED participant in this context that is no longer active
			deadParticipant := types.Participant{
				SchemaId:               1,
				Role:                   types.ParticipantRole_ISSUER,
				Did:                    tc.did,
				CorporationId:          trkKeeper.RegisterCorp(tc.corp),
				Created:                &now,
				Modified:               &now,
				ValidatorParticipantId: validatorParticipantID,
				OpState:                types.OnboardingState_VALIDATED,
				EffectiveFrom:          &pastTime,
			}
			tc.inactive(&deadParticipant)
			_, err := k.CreateParticipant(sdkCtx, deadParticipant)
			require.NoError(t, err)

			// A new onboarding process in the same context must succeed
			msg := &types.MsgStartParticipantOP{
				Corporation:            tc.corp,
				Signer:                 tc.corp,
				Role:                   types.ParticipantRole_ISSUER,
				ValidatorParticipantId: validatorParticipantID,
				Did:                    tc.did,
			}
			resp, err := ms.StartParticipantOP(ctx, msg)
			require.NoError(t, err)
			require.NotNil(t, resp)
		})
	}
}

// TestStartParticipantVP_AuthzCheck tests that the AUTHZ-CHECK via DelegationKeeper
// is properly enforced when the keeper is present.
func TestStartParticipantVP_AuthzCheck(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, delKeeper := setupMsgServerWithDelegation(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	creator := sdk.AccAddress([]byte("test_creator")).String()
	validDid := "did:example:123456789abcdefghi"

	trID := trkKeeper.CreateMockEcosystem(creator, validDid)
	csKeeper.UpdateMockCredentialSchema(1, trID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)
	validatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(creator),
		Created:       &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime,
	}
	_, err := k.CreateParticipant(sdkCtx, validatorParticipant)
	require.NoError(t, err)

	t.Run("AUTHZ-CHECK failure blocks StartParticipantOP", func(t *testing.T) {
		delKeeper.ErrToReturn = fmt.Errorf("delegate not authorized for authority")
		defer func() { delKeeper.ErrToReturn = nil }()

		msg := &types.MsgStartParticipantOP{
			Corporation:            creator,
			Signer:                 sdk.AccAddress([]byte("unauthorized_op")).String(),
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: 1,
			Did:                    validDid,
		}
		resp, err := ms.StartParticipantOP(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "authorization check failed")
		require.Contains(t, err.Error(), "delegate not authorized")
		require.Nil(t, resp)
	})

	t.Run("AUTHZ-CHECK success allows StartParticipantOP", func(t *testing.T) {
		delKeeper.ErrToReturn = nil

		msg := &types.MsgStartParticipantOP{
			Corporation:            creator,
			Signer:                 creator,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: 1,
			Did:                    validDid,
		}
		resp, err := ms.StartParticipantOP(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)
	})
}

// [AUTHZ-CHECK-1] step 3: the consumed amount carries the fee in its own denom;
// the group-proposal path consumes nothing.
func TestStartParticipantVP_ConsumedAmount(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, delKeeper := setupMsgServerWithDelegation(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx).WithBlockTime(time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC))
	ctx = sdkCtx
	creator := sdk.AccAddress([]byte("test_creator")).String()
	delegate := sdk.AccAddress([]byte("test_delegate")).String()

	trID := trkKeeper.CreateMockEcosystem(creator, "did:example:consumed")
	csKeeper.CreateMockCredentialSchemaFull(cstypes.CredentialSchema{
		Id:                     1,
		EcosystemId:            trID,
		IssuerOnboardingMode:   cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		VerifierOnboardingMode: cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		PricingAssetType:       cstypes.PricingAssetType_COIN,
		PricingAsset:           "uusdc",
	})
	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)
	_, err := k.CreateParticipant(sdkCtx, types.Participant{
		SchemaId:       1,
		Role:           types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId:  trkKeeper.RegisterCorp(creator),
		Created:        &now,
		Modified:       &now,
		OpState:        types.OnboardingState_VALIDATED,
		EffectiveFrom:  &pastTime,
		ValidationFees: 50,
	})
	require.NoError(t, err)

	start := func(signer, did string) {
		_, err := ms.StartParticipantOP(ctx, &types.MsgStartParticipantOP{
			Corporation: creator, Signer: signer, Role: types.ParticipantRole_ISSUER, ValidatorParticipantId: 1, Did: did,
		})
		require.NoError(t, err)
	}

	start(delegate, "did:example:delegate-path")
	require.Len(t, delKeeper.DelegateSpendCalls, 1)
	require.Equal(t, int64(50), delKeeper.DelegateSpendCalls[0].AmountOf("uusdc").Int64())

	start(creator, "did:example:group-path")
	require.Len(t, delKeeper.DelegateSpendCalls, 1)
}

// TestStartParticipantVP_VsOperatorAndFields tests that vs_operator fields and DID are correctly
// persisted, and that empty DID is rejected at the keeper level.
func TestStartParticipantVP_VsOperatorAndFields(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx := setupMsgServer(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	creator := sdk.AccAddress([]byte("test_creator")).String()
	vsOperator := sdk.AccAddress([]byte("vs_operator_acct")).String()
	validDid := "did:example:123456789abcdefghi"

	trID := trkKeeper.CreateMockEcosystem(creator, validDid)
	csKeeper.UpdateMockCredentialSchema(1, trID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)
	validatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(creator),
		Created:       &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime,
	}
	validatorParticipantID, err := k.CreateParticipant(sdkCtx, validatorParticipant)
	require.NoError(t, err)

	t.Run("vs_operator fields propagated to stored participant", func(t *testing.T) {
		delegate := sdk.AccAddress([]byte("diff_delegate_aa")).String()
		msg := &types.MsgStartParticipantOP{
			Corporation:            creator,
			Signer:                 delegate,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: validatorParticipantID,
			Did:                    validDid,
			VsOperator:             vsOperator,
		}
		resp, err := ms.StartParticipantOP(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)

		participant, err := k.GetParticipantByID(sdkCtx, resp.ParticipantId)
		require.NoError(t, err)
		require.Equal(t, validDid, participant.Did, "DID should be stored")
		require.NotZero(t, participant.CorporationId, "Corporation should be set")
		require.Equal(t, vsOperator, participant.VsOperator, "VsOperator should be stored")
		require.Equal(t, uint64(1), participant.SchemaId, "SchemaId should be derived from validator perm")
		require.Equal(t, types.OnboardingState_PENDING, participant.OpState)
	})

	t.Run("VERIFIER with VERIFIER_GRANTOR validator", func(t *testing.T) {
		vgParticipant := types.Participant{
			SchemaId:      1,
			Role:          types.ParticipantRole_VERIFIER_GRANTOR,
			CorporationId: trkKeeper.RegisterCorp(creator),
			Created:       &now,
			Modified:      &now,
			OpState:       types.OnboardingState_VALIDATED,
			EffectiveFrom: &pastTime,
		}
		vgParticipantID, err := k.CreateParticipant(sdkCtx, vgParticipant)
		require.NoError(t, err)

		verifierCreator := sdk.AccAddress([]byte("verifier_creator")).String()
		msg := &types.MsgStartParticipantOP{
			Corporation:            verifierCreator,
			Signer:                 verifierCreator,
			Role:                   types.ParticipantRole_VERIFIER,
			ValidatorParticipantId: vgParticipantID,
			Did:                    "did:example:verifier-did-123",
		}
		resp, err := ms.StartParticipantOP(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)

		participant, err := k.GetParticipantByID(sdkCtx, resp.ParticipantId)
		require.NoError(t, err)
		require.Equal(t, types.ParticipantRole_VERIFIER, participant.Role)
		require.Equal(t, vgParticipantID, participant.ValidatorParticipantId)
	})

	t.Run("HOLDER with ISSUER validator", func(t *testing.T) {
		csKeeper.SetHolderOnboardingMode(1, cstypes.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_ISSUER_ONBOARDING_PROCESS)
		// Create ISSUER participant to serve as validator for HOLDER
		issuerParticipant := types.Participant{
			SchemaId:      1,
			Role:          types.ParticipantRole_ISSUER,
			CorporationId: trkKeeper.RegisterCorp(creator),
			Created:       &now,
			Modified:      &now,
			OpState:       types.OnboardingState_VALIDATED,
			EffectiveFrom: &pastTime,
		}
		issuerParticipantID, err := k.CreateParticipant(sdkCtx, issuerParticipant)
		require.NoError(t, err)

		holderCreator := sdk.AccAddress([]byte("holder_creator_a")).String()
		msg := &types.MsgStartParticipantOP{
			Corporation:            holderCreator,
			Signer:                 holderCreator,
			Role:                   types.ParticipantRole_HOLDER,
			ValidatorParticipantId: issuerParticipantID,
			Did:                    "did:example:holder-did-456",
		}
		resp, err := ms.StartParticipantOP(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)

		participant, err := k.GetParticipantByID(sdkCtx, resp.ParticipantId)
		require.NoError(t, err)
		require.Equal(t, types.ParticipantRole_HOLDER, participant.Role)
		require.Equal(t, issuerParticipantID, participant.ValidatorParticipantId)
	})

	t.Run("HOLDER with wrong validator type rejects", func(t *testing.T) {
		csKeeper.SetHolderOnboardingMode(1, cstypes.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_ISSUER_ONBOARDING_PROCESS)
		holderCreator := sdk.AccAddress([]byte("holder_bad_val_a")).String()
		msg := &types.MsgStartParticipantOP{
			Corporation:            holderCreator,
			Signer:                 holderCreator,
			Role:                   types.ParticipantRole_HOLDER,
			ValidatorParticipantId: validatorParticipantID, // ISSUER_GRANTOR, not ISSUER
			Did:                    "did:example:holder-bad-val",
		}
		resp, err := ms.StartParticipantOP(ctx, msg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "holder participant requires ISSUER validator")
		require.Nil(t, resp)
	})

	t.Run("ECOSYSTEM type combination - ISSUER_GRANTOR with ECOSYSTEM validator", func(t *testing.T) {
		// Create schema with ECOSYSTEM mode for issuer
		csKeeper.UpdateMockCredentialSchema(2, trID,
			cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
			cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

		ecosystemParticipant := types.Participant{
			SchemaId:      2,
			Role:          types.ParticipantRole_ECOSYSTEM,
			CorporationId: trkKeeper.RegisterCorp(creator),
			Created:       &now,
			Modified:      &now,
			OpState:       types.OnboardingState_VALIDATED,
			EffectiveFrom: &pastTime,
		}
		ecoParticipantID, err := k.CreateParticipant(sdkCtx, ecosystemParticipant)
		require.NoError(t, err)

		grantorCreator := sdk.AccAddress([]byte("grantor_eco_crea")).String()
		msg := &types.MsgStartParticipantOP{
			Corporation:            grantorCreator,
			Signer:                 grantorCreator,
			Role:                   types.ParticipantRole_ISSUER_GRANTOR,
			ValidatorParticipantId: ecoParticipantID,
			Did:                    "did:example:issuer-grantor-eco",
		}
		resp, err := ms.StartParticipantOP(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)

		participant, err := k.GetParticipantByID(sdkCtx, resp.ParticipantId)
		require.NoError(t, err)
		require.Equal(t, types.ParticipantRole_ISSUER_GRANTOR, participant.Role)
	})
}

// =============================================================================
// VSOA wiring: MSG-1 creates a disabled record via MOD-DE-MSG-5;
// MSG-3 activates it via MOD-DE-MSG-9. These assert the new DelegationKeeper.
// =============================================================================

func vsoaValidator(t *testing.T, k keeper.Keeper, sdkCtx sdk.Context, trkKeeper interface{ RegisterCorp(string) uint64 }, corp string, now, past time.Time) uint64 {
	t.Helper()
	id, err := k.CreateParticipant(sdkCtx, types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(corp),
		Created:       &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &past,
	})
	require.NoError(t, err)
	return id
}

func TestVSOA_StartParticipantOPGrantsDisabledRecord(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, delKeeper := setupMsgServerWithDelegation(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx).WithBlockTime(time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC))
	ctx = sdk.WrapSDKContext(sdkCtx)
	now := sdkCtx.BlockTime()
	past := now.Add(-1 * time.Hour)

	creator := sdk.AccAddress([]byte("vsoa_creator________")).String()
	vsOperator := sdk.AccAddress([]byte("vsoa_vs_operator____")).String()
	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	validatorPermID := vsoaValidator(t, k, sdkCtx, trkKeeper, creator, now, past)
	delKeeper.Reset()

	resp, err := ms.StartParticipantOP(ctx, &types.MsgStartParticipantOP{
		Corporation:             creator,
		Signer:                  creator,
		Role:                    types.ParticipantRole_ISSUER,
		ValidatorParticipantId:  validatorPermID,
		Did:                     "did:example:vsoa-issuer",
		VsOperator:              vsOperator,
		VsOperatorAuthzMsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE},
	})
	require.NoError(t, err)

	require.Len(t, delKeeper.GrantVSOACalls, 1)
	require.Equal(t, vsOperator, delKeeper.GrantVSOACalls[0].VsOperator)
	require.Equal(t, resp.ParticipantId, delKeeper.GrantVSOACalls[0].Record.ParticipantId)
	require.Nil(t, delKeeper.GrantVSOACalls[0].Record.Expiration, "no cycle before validation; step 1 disables the record")
}

func TestVSOA_StartParticipantOPSkipsWithoutMsgTypes(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, delKeeper := setupMsgServerWithDelegation(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx).WithBlockTime(time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC))
	ctx = sdk.WrapSDKContext(sdkCtx)
	now := sdkCtx.BlockTime()
	past := now.Add(-1 * time.Hour)

	creator := sdk.AccAddress([]byte("vsoa_creator2_______")).String()
	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	validatorPermID := vsoaValidator(t, k, sdkCtx, trkKeeper, creator, now, past)
	delKeeper.Reset()

	start := &types.MsgStartParticipantOP{
		Corporation:            creator,
		Signer:                 creator,
		Role:                   types.ParticipantRole_ISSUER,
		ValidatorParticipantId: validatorPermID,
		Did:                    "did:example:vsoa-issuer2",
	}
	_, err := ms.StartParticipantOP(ctx, start)
	require.NoError(t, err)
	require.Len(t, delKeeper.GrantVSOACalls, 0)
	keepertest.RequireEventMsg(t, ctx, types.EventTypeStartParticipantOP, start)
}

func TestVSOA_ValidatedSyncsRecord(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, delKeeper := setupMsgServerWithDelegation(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx).WithBlockTime(time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC))
	ctx = sdk.WrapSDKContext(sdkCtx)
	now := sdkCtx.BlockTime()
	past := now.Add(-1 * time.Hour)
	future := now.Add(365 * 24 * time.Hour)

	validatorAddr := sdk.AccAddress([]byte("vsoa_validator______")).String()
	applicantAddr := sdk.AccAddress([]byte("vsoa_applicant______")).String()
	vsOperator := sdk.AccAddress([]byte("vsoa_vsop___________")).String()
	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	validatorPermID := vsoaValidator(t, k, sdkCtx, trkKeeper, validatorAddr, now, past)
	applicantPermID, err := k.CreateParticipant(sdkCtx, types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(applicantAddr),
		Created:                &now,
		Modified:               &now,
		ValidatorParticipantId: validatorPermID,
		OpState:                types.OnboardingState_PENDING,
		VsOperator:             vsOperator,
	})
	require.NoError(t, err)
	delKeeper.Reset()

	_, err = ms.SetParticipantOPToValidated(ctx, &types.MsgSetParticipantOPToValidated{
		Corporation:      validatorAddr,
		Signer:           validatorAddr,
		Id:               applicantPermID,
		ValidationFees:   10,
		IssuanceFees:     5,
		VerificationFees: 3,
		EffectiveUntil:   &future,
		OpSummaryDigest:  "sha384-validDigest",
	})
	require.NoError(t, err)

	require.Equal(t, []uint64{applicantPermID}, delKeeper.SyncVSOACalls)
}

// [MOD-PP-MSG-8] SetParticipantEffectiveUntil syncs the VSOA record.
func TestVSOA_SetEffectiveUntilSyncsRecord(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, delKeeper := setupMsgServerWithDelegation(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx).WithBlockTime(time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC))
	ctx = sdk.WrapSDKContext(sdkCtx)
	now := sdkCtx.BlockTime()
	past := now.Add(-1 * time.Hour)
	future := now.Add(365 * 24 * time.Hour)
	future2 := now.Add(200 * 24 * time.Hour)

	validatorAddr := sdk.AccAddress([]byte("vsoa_validator__se__")).String()
	applicantAddr := sdk.AccAddress([]byte("vsoa_applicant__se__")).String()
	vsOperator := sdk.AccAddress([]byte("vsoa_vsop_______se__")).String()
	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	validatorPermID := vsoaValidator(t, k, sdkCtx, trkKeeper, validatorAddr, now, past)
	applicantPermID, err := k.CreateParticipant(sdkCtx, types.Participant{
		SchemaId:               1,
		Role:                   types.ParticipantRole_ISSUER,
		CorporationId:          trkKeeper.RegisterCorp(applicantAddr),
		Created:                &now,
		Modified:               &now,
		ValidatorParticipantId: validatorPermID,
		OpState:                types.OnboardingState_PENDING,
		VsOperator:             vsOperator,
	})
	require.NoError(t, err)

	_, err = ms.SetParticipantOPToValidated(ctx, &types.MsgSetParticipantOPToValidated{
		Corporation: validatorAddr, Signer: validatorAddr, Id: applicantPermID,
		ValidationFees: 10, IssuanceFees: 5, VerificationFees: 3,
		EffectiveUntil: &future, OpSummaryDigest: "sha384-validDigest",
	})
	require.NoError(t, err)
	delKeeper.Reset()

	setUntil := &types.MsgSetParticipantEffectiveUntil{
		Corporation: validatorAddr, Signer: validatorAddr, Id: applicantPermID, EffectiveUntil: &future2,
	}
	_, err = ms.SetParticipantEffectiveUntil(ctx, setUntil)
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, ctx, types.EventTypeSetParticipantEffectiveUntil, setUntil)

	require.Equal(t, []uint64{applicantPermID}, delKeeper.SyncVSOACalls)
}

// [MOD-PP-MSG-14] SelfCreateParticipant (OPEN) creates a VSOA record when
// msg_types are given (no period: no cycle), and none otherwise.
func TestVSOA_SelfCreateActiveRecord(t *testing.T) {
	k, ms, mockCsKeeper, trkKeeper, ctx, delKeeper := setupMsgServerWithDelegation(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx).WithBlockTime(time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC))
	ctx = sdk.WrapSDKContext(sdkCtx)
	now := sdkCtx.BlockTime()
	past := now.Add(-1 * time.Hour)
	future := now.Add(1 * time.Hour)
	farFuture := now.Add(360 * 24 * time.Hour)

	ecoDid := "did:example:vsoa-self-eco"
	authority := sdk.AccAddress([]byte("vsoa_self_eco_auth__")).String()
	trID := trkKeeper.CreateMockEcosystem(authority, ecoDid)
	mockCsKeeper.UpdateMockCredentialSchema(1, trID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN)
	ecosystemPermID, err := k.CreateParticipant(sdkCtx, types.Participant{
		SchemaId: 1, Role: types.ParticipantRole_ECOSYSTEM, Did: ecoDid,
		CorporationId: trkKeeper.RegisterCorp(authority), Created: &now, Modified: &now,
		OpState: types.OnboardingState_VALIDATED, EffectiveFrom: &past, EffectiveUntil: &farFuture,
	})
	require.NoError(t, err)

	t.Run("active record with msg_types", func(t *testing.T) {
		delKeeper.Reset()
		corp := sdk.AccAddress([]byte("vsoa_self_issuer_a__")).String()
		trkKeeper.RegisterCorp(corp)
		vsOp := sdk.AccAddress([]byte("vsoa_self_vsop_a____")).String()
		resp, err := ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation: corp, Signer: corp, Role: types.ParticipantRole_ISSUER,
			ValidatorParticipantId: ecosystemPermID, Did: "did:example:vsoa-self-a",
			EffectiveFrom: &future, EffectiveUntil: &farFuture, VerificationFees: 100, ValidationFees: 50,
			VsOperator: vsOp, VsOperatorAuthzMsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE},
		})
		require.NoError(t, err)
		require.Len(t, delKeeper.GrantVSOACalls, 1)
		require.Equal(t, vsOp, delKeeper.GrantVSOACalls[0].VsOperator)
		require.Equal(t, resp.Id, delKeeper.GrantVSOACalls[0].Record.ParticipantId)
		require.Nil(t, delKeeper.GrantVSOACalls[0].Record.Expiration, "no period: no cycle")
	})

	t.Run("no record without msg_types", func(t *testing.T) {
		delKeeper.Reset()
		corp := sdk.AccAddress([]byte("vsoa_self_issuer_b__")).String()
		trkKeeper.RegisterCorp(corp)
		msg := &types.MsgSelfCreateParticipant{
			Corporation: corp, Signer: corp, Role: types.ParticipantRole_ISSUER,
			ValidatorParticipantId: ecosystemPermID, Did: "did:example:vsoa-self-b",
			EffectiveFrom: &future, EffectiveUntil: &farFuture, VerificationFees: 100, ValidationFees: 50,
		}
		_, err := ms.SelfCreateParticipant(ctx, msg)
		require.NoError(t, err)
		require.Len(t, delKeeper.GrantVSOACalls, 0)
		keepertest.RequireEventMsg(t, ctx, types.EventTypeCreateParticipant, msg)
	})
}

// [MOD-PP-MSG-7] CreateRootParticipant with msg_types creates a VSOA record whose
// operation cycle starts at creation, and assigns vs_operator.
func TestVSOA_CreateRootActiveRecord(t *testing.T) {
	_, ms, mockCsKeeper, trkKeeper, ctx, delKeeper := setupMsgServerWithDelegation(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx).WithBlockTime(time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC))
	ctx = sdk.WrapSDKContext(sdkCtx)
	now := sdkCtx.BlockTime()
	future := now.Add(1 * time.Hour)
	farFuture := now.Add(24 * time.Hour)

	authority := sdk.AccAddress([]byte("vsoa_root_auth_a____")).String()
	did := "did:example:vsoa-root-a"
	trID := trkKeeper.CreateMockEcosystem(authority, did)
	mockCsKeeper.UpdateMockCredentialSchema(1, trID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	trkKeeper.RegisterCorp(authority)
	delKeeper.Reset()

	vsOp := sdk.AccAddress([]byte("vsoa_root_vsop_a____")).String()
	period := 30 * 24 * time.Hour
	msg := &types.MsgCreateRootParticipant{
		Corporation: authority, Signer: authority, SchemaId: 1, Did: did,
		ValidationFees: 100, IssuanceFees: 50, VerificationFees: 25,
		EffectiveFrom: &future, EffectiveUntil: &farFuture,
		VsOperator: vsOp, VsOperatorAuthzMsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING},
		VsOperatorAuthzSpendLimit: sdk.NewCoins(sdk.NewInt64Coin(types.BondDenom, 1000)),
		VsOperatorAuthzPeriod:     &period,
	}
	resp, err := ms.CreateRootParticipant(ctx, msg)
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, ctx, types.EventTypeCreateRootParticipant, msg)
	require.Len(t, delKeeper.GrantVSOACalls, 1)
	require.Equal(t, vsOp, delKeeper.GrantVSOACalls[0].VsOperator)
	require.Equal(t, resp.Id, delKeeper.GrantVSOACalls[0].Record.ParticipantId)
	require.True(t, delKeeper.GrantVSOACalls[0].Record.Expiration.Equal(now.Add(period)),
		"cycle starts at creation: expiration == now + period")
}

// [MOD-PP-MSG-7] CreateRootParticipant without msg_types creates no VSOA record.
func TestVSOA_CreateRootSkipsWithoutMsgTypes(t *testing.T) {
	_, ms, mockCsKeeper, trkKeeper, ctx, delKeeper := setupMsgServerWithDelegation(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx).WithBlockTime(time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC))
	ctx = sdk.WrapSDKContext(sdkCtx)
	now := sdkCtx.BlockTime()
	future := now.Add(1 * time.Hour)
	farFuture := now.Add(24 * time.Hour)

	authority := sdk.AccAddress([]byte("vsoa_root_auth_b____")).String()
	did := "did:example:vsoa-root-b"
	trID := trkKeeper.CreateMockEcosystem(authority, did)
	mockCsKeeper.UpdateMockCredentialSchema(1, trID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	trkKeeper.RegisterCorp(authority)
	delKeeper.Reset()

	_, err := ms.CreateRootParticipant(ctx, &types.MsgCreateRootParticipant{
		Corporation: authority, Signer: authority, SchemaId: 1, Did: did,
		ValidationFees: 100, IssuanceFees: 50, VerificationFees: 25,
		EffectiveFrom: &future, EffectiveUntil: &farFuture,
	})
	require.NoError(t, err)
	require.Len(t, delKeeper.GrantVSOACalls, 0)
}

// ownPolicyVsOperators are the encodings of corp's own policy_address.
func ownPolicyVsOperators(corp string) map[string]string {
	return map[string]string{"policy address": corp, "upper case": strings.ToUpper(corp)}
}

// [MOD-PP-MSG-1-2-1] vs_operator MUST NOT be the corporation's own policy_address.
func TestStartParticipantVP_VsOperatorOwnPolicy(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, delKeeper := setupMsgServerWithDelegation(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx).WithBlockTime(time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC))
	ctx = sdk.WrapSDKContext(sdkCtx)
	now := sdkCtx.BlockTime()
	past := now.Add(-1 * time.Hour)

	corp := sdk.AccAddress([]byte("own_policy_start____")).String()
	delegate := sdk.AccAddress([]byte("own_policy_start_op_")).String()
	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	validatorID := vsoaValidator(t, k, sdkCtx, trkKeeper, corp, now, past)
	delKeeper.Reset()

	for name, vsOp := range ownPolicyVsOperators(corp) {
		for _, msgTypes := range [][]detypes.MsgType{nil, {detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE}} {
			t.Run(fmt.Sprintf("%s/%d msg types", name, len(msgTypes)), func(t *testing.T) {
				msg := &types.MsgStartParticipantOP{
					Corporation: corp, Signer: delegate, Role: types.ParticipantRole_ISSUER,
					ValidatorParticipantId: validatorID, Did: "did:example:own-policy-start",
					VsOperator: vsOp, VsOperatorAuthzMsgTypes: msgTypes,
				}
				require.NoError(t, msg.ValidateBasic())
				_, err := ms.StartParticipantOP(ctx, msg)
				require.ErrorIs(t, err, detypes.ErrOwnPolicyAddress)
				require.Empty(t, delKeeper.GrantVSOACalls)
				_, err = k.GetParticipantByID(sdkCtx, validatorID+1)
				require.Error(t, err)
			})
		}
	}
}

// [MOD-PP-MSG-7-2-1] vs_operator MUST NOT be the corporation's own policy_address.
func TestCreateRootParticipant_VsOperatorOwnPolicy(t *testing.T) {
	k, ms, mockCsKeeper, trkKeeper, ctx, delKeeper := setupMsgServerWithDelegation(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx).WithBlockTime(time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC))
	ctx = sdk.WrapSDKContext(sdkCtx)

	corp := sdk.AccAddress([]byte("own_policy_root_____")).String()
	delegate := sdk.AccAddress([]byte("own_policy_root_op__")).String()
	did := "did:example:own-policy-root"
	trID := trkKeeper.CreateMockEcosystem(corp, did)
	mockCsKeeper.UpdateMockCredentialSchema(1, trID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	trkKeeper.RegisterCorp(corp)
	delKeeper.Reset()

	for name, vsOp := range ownPolicyVsOperators(corp) {
		for _, msgTypes := range [][]detypes.MsgType{nil, {detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING}} {
			t.Run(fmt.Sprintf("%s/%d msg types", name, len(msgTypes)), func(t *testing.T) {
				msg := &types.MsgCreateRootParticipant{
					Corporation: corp, Signer: delegate, SchemaId: 1, Did: did,
					VsOperator: vsOp, VsOperatorAuthzMsgTypes: msgTypes,
				}
				require.NoError(t, msg.ValidateBasic())
				_, err := ms.CreateRootParticipant(ctx, msg)
				require.ErrorIs(t, err, detypes.ErrOwnPolicyAddress)
				require.Empty(t, delKeeper.GrantVSOACalls)
				_, err = k.GetParticipantByID(sdkCtx, 1)
				require.Error(t, err)
			})
		}
	}
}

// [MOD-PP-MSG-14-2-1] vs_operator MUST NOT be the corporation's own policy_address.
func TestSelfCreateParticipant_VsOperatorOwnPolicy(t *testing.T) {
	k, ms, mockCsKeeper, trkKeeper, ctx, delKeeper := setupMsgServerWithDelegation(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx).WithBlockTime(time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC))
	ctx = sdk.WrapSDKContext(sdkCtx)
	now := sdkCtx.BlockTime()
	past := now.Add(-1 * time.Hour)

	ecoDid := "did:example:own-policy-eco"
	ecoCorp := sdk.AccAddress([]byte("own_policy_eco______")).String()
	trID := trkKeeper.CreateMockEcosystem(ecoCorp, ecoDid)
	mockCsKeeper.UpdateMockCredentialSchema(1, trID,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN)
	rootID, err := k.CreateParticipant(sdkCtx, types.Participant{
		SchemaId: 1, Role: types.ParticipantRole_ECOSYSTEM, Did: ecoDid,
		CorporationId: trkKeeper.RegisterCorp(ecoCorp), Created: &now, Modified: &now,
		OpState: types.OnboardingState_VALIDATED, EffectiveFrom: &past,
	})
	require.NoError(t, err)
	corp := sdk.AccAddress([]byte("own_policy_self_____")).String()
	delegate := sdk.AccAddress([]byte("own_policy_self_op__")).String()
	trkKeeper.RegisterCorp(corp)
	delKeeper.Reset()

	for name, vsOp := range ownPolicyVsOperators(corp) {
		for _, msgTypes := range [][]detypes.MsgType{nil, {detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE}} {
			t.Run(fmt.Sprintf("%s/%d msg types", name, len(msgTypes)), func(t *testing.T) {
				msg := &types.MsgSelfCreateParticipant{
					Corporation: corp, Signer: delegate, Role: types.ParticipantRole_ISSUER,
					ValidatorParticipantId: rootID, Did: "did:example:own-policy-self",
					VsOperator: vsOp, VsOperatorAuthzMsgTypes: msgTypes,
				}
				require.NoError(t, msg.ValidateBasic())
				_, err := ms.SelfCreateParticipant(ctx, msg)
				require.ErrorIs(t, err, detypes.ErrOwnPolicyAddress)
				require.Empty(t, delKeeper.GrantVSOACalls)
				_, err = k.GetParticipantByID(sdkCtx, rootID+1)
				require.Error(t, err)
			})
		}
	}
}

// TestSetParticipantVPToValidated_ViaVSOperatorDelegation covers the dual
// authorization in [MOD-PP-MSG-3-2-1]: when the caller is not an authorized
// delegate of the corporation, validation still succeeds if it is a VS operator
// delegated on the validator participant ([AUTHZ-CHECK-3]); if neither path
// holds, it aborts.
func TestSetParticipantVPToValidated_ViaVSOperatorDelegation(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, delKeeper := setupMsgServerWithDelegation(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)
	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)
	now := sdkCtx.BlockTime()

	validatorAddr := sdk.AccAddress([]byte("vso_validator_______")).String()
	applicantAddr := sdk.AccAddress([]byte("vso_applicant_______")).String()
	vsOperator := sdk.AccAddress([]byte("vso_operator________")).String()

	csKeeper.CreateMockCredentialSchema(1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	pastTime := now.Add(-1 * time.Hour)
	futureTime := now.Add(365 * 24 * time.Hour)

	validatorParticipant := types.Participant{
		SchemaId:      1,
		Role:          types.ParticipantRole_ISSUER_GRANTOR,
		CorporationId: trkKeeper.RegisterCorp(validatorAddr),
		Created:       &now,
		Modified:      &now,
		OpState:       types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime,
	}
	validatorParticipantID, err := k.CreateParticipant(sdkCtx, validatorParticipant)
	require.NoError(t, err)

	newApplicant := func() uint64 {
		id, err := k.CreateParticipant(sdkCtx, types.Participant{
			SchemaId:               1,
			Role:                   types.ParticipantRole_ISSUER,
			CorporationId:          trkKeeper.RegisterCorp(applicantAddr),
			Created:                &now,
			Modified:               &now,
			ValidatorParticipantId: validatorParticipantID,
			OpState:                types.OnboardingState_PENDING,
		})
		require.NoError(t, err)
		return id
	}

	msgFor := func(id uint64) *types.MsgSetParticipantOPToValidated {
		return &types.MsgSetParticipantOPToValidated{
			Corporation:      validatorAddr,
			Signer:           vsOperator,
			Id:               id,
			ValidationFees:   10,
			IssuanceFees:     5,
			VerificationFees: 3,
			EffectiveUntil:   &futureTime,
			OpSummaryDigest:  "sha384-validDigest",
		}
	}

	t.Run("delegate path fails, vs-operator delegation succeeds", func(t *testing.T) {
		delKeeper.DelegateAuthErr = fmt.Errorf("delegate not authorized")
		defer func() { delKeeper.DelegateAuthErr = nil }()

		id := newApplicant()
		resp, err := ms.SetParticipantOPToValidated(ctx, msgFor(id))
		require.NoError(t, err)
		require.NotNil(t, resp)

		p, err := k.GetParticipantByID(sdkCtx, id)
		require.NoError(t, err)
		require.Equal(t, types.OnboardingState_VALIDATED, p.OpState)
	})

	t.Run("both paths fail, aborts", func(t *testing.T) {
		delKeeper.DelegateAuthErr = fmt.Errorf("delegate not authorized")
		delKeeper.VSOperatorAuthErr = fmt.Errorf("not a vs operator")
		defer func() { delKeeper.DelegateAuthErr = nil; delKeeper.VSOperatorAuthErr = nil }()

		id := newApplicant()
		_, err := ms.SetParticipantOPToValidated(ctx, msgFor(id))
		require.Error(t, err)
	})
}

func TestStartParticipantOP_UnrepaidSlashGate(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, _, tdKeeper, _ := setupMsgServerWithTrustDeposit(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	authority := sdk.AccAddress([]byte("gate_authority_addr")).String()
	validatorAddr := sdk.AccAddress([]byte("gate_validator_addr")).String()
	otherAddr := sdk.AccAddress([]byte("gate_other_eco_addr")).String()
	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)

	eco1 := trkKeeper.CreateMockEcosystem(validatorAddr, "did:example:gate-eco1")
	csKeeper.UpdateMockCredentialSchema(1, eco1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	eco2 := trkKeeper.CreateMockEcosystem(otherAddr, "did:example:gate-eco2")
	csKeeper.UpdateMockCredentialSchema(2, eco2,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	v1ID, err := k.CreateParticipant(sdkCtx, types.Participant{
		SchemaId: 1, Role: types.ParticipantRole_ISSUER_GRANTOR, Did: "did:example:gate-v1",
		CorporationId: trkKeeper.RegisterCorp(validatorAddr), Created: &now, Modified: &now,
		OpState: types.OnboardingState_VALIDATED, EffectiveFrom: &pastTime,
	})
	require.NoError(t, err)
	v2ID, err := k.CreateParticipant(sdkCtx, types.Participant{
		SchemaId: 2, Role: types.ParticipantRole_ISSUER_GRANTOR, Did: "did:example:gate-v2",
		CorporationId: trkKeeper.RegisterCorp(otherAddr), Created: &now, Modified: &now,
		OpState: types.OnboardingState_VALIDATED, EffectiveFrom: &pastTime,
	})
	require.NoError(t, err)

	authorityCorpID := trkKeeper.RegisterCorp(authority)
	slashedID, err := k.CreateParticipant(sdkCtx, types.Participant{
		SchemaId: 1, Role: types.ParticipantRole_ISSUER, Did: "did:example:gate-slashed",
		CorporationId: authorityCorpID, Created: &now, Modified: &now,
		ValidatorParticipantId: v1ID, OpState: types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime, Slashed: &pastTime, SlashedDeposit: 100,
	})
	require.NoError(t, err)

	startOP := func(corp string, validatorID uint64, did string) (*types.MsgStartParticipantOPResponse, error) {
		return ms.StartParticipantOP(ctx, &types.MsgStartParticipantOP{
			Corporation: corp, Signer: corp,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: validatorID,
			Did:                    did,
		})
	}

	t.Run("unrepaid ecosystem slash blocks new OP", func(t *testing.T) {
		_, err := startOP(authority, v1ID, "did:example:gate-a")
		require.Error(t, err)
		require.Contains(t, err.Error(), "unrepaid slash on participant")
		require.Contains(t, err.Error(), "RepayParticipantSlashedTrustDeposit")
	})

	t.Run("other corporations are not affected", func(t *testing.T) {
		cleanAddr := sdk.AccAddress([]byte("gate_clean_corp_add")).String()
		trkKeeper.RegisterCorp(cleanAddr)
		resp, err := startOP(cleanAddr, v1ID, "did:example:gate-clean")
		require.NoError(t, err)
		require.NotNil(t, resp)
	})

	t.Run("slashed deposit without slashed timestamp does not block", func(t *testing.T) {
		nilSlashAddr := sdk.AccAddress([]byte("gate_nilslash_corp_")).String()
		_, err := k.CreateParticipant(sdkCtx, types.Participant{
			SchemaId: 1, Role: types.ParticipantRole_ISSUER, Did: "did:example:gate-nilslash-old",
			CorporationId: trkKeeper.RegisterCorp(nilSlashAddr), Created: &now, Modified: &now,
			ValidatorParticipantId: v1ID, OpState: types.OnboardingState_TERMINATED,
			SlashedDeposit: 100,
		})
		require.NoError(t, err)
		resp, err := startOP(nilSlashAddr, v1ID, "did:example:gate-nilslash")
		require.NoError(t, err)
		require.NotNil(t, resp)
	})

	t.Run("slash in another ecosystem does not block", func(t *testing.T) {
		resp, err := startOP(authority, v2ID, "did:example:gate-b")
		require.NoError(t, err)
		require.NotNil(t, resp)
	})

	t.Run("fully repaid slash does not block", func(t *testing.T) {
		slashed, err := k.GetParticipantByID(sdkCtx, slashedID)
		require.NoError(t, err)
		slashed.RepaidDeposit = 100
		slashed.Repaid = &pastTime
		require.NoError(t, k.UpdateParticipant(sdkCtx, slashed))

		resp, err := startOP(authority, v1ID, "did:example:gate-a")
		require.NoError(t, err)
		require.NotNil(t, resp)

		// terminate the created OP so later subtests reach the gate again
		created, err := k.GetParticipantByID(sdkCtx, resp.ParticipantId)
		require.NoError(t, err)
		created.OpState = types.OnboardingState_TERMINATED
		require.NoError(t, k.UpdateParticipant(sdkCtx, created))
	})

	t.Run("second slash after repay blocks again", func(t *testing.T) {
		slashed, err := k.GetParticipantByID(sdkCtx, slashedID)
		require.NoError(t, err)
		slashed.SlashedDeposit = 150
		require.NoError(t, k.UpdateParticipant(sdkCtx, slashed))

		_, err = startOP(authority, v1ID, "did:example:gate-c")
		require.Error(t, err)
		require.Contains(t, err.Error(), "unrepaid slash on participant")
	})

	t.Run("barred corporation blocks new OP", func(t *testing.T) {
		slashed, err := k.GetParticipantByID(sdkCtx, slashedID)
		require.NoError(t, err)
		slashed.RepaidDeposit = 150
		require.NoError(t, k.UpdateParticipant(sdkCtx, slashed))

		tdKeeper.BarredCorps = map[uint64]bool{authorityCorpID: true}
		_, err = startOP(authority, v1ID, "did:example:gate-c")
		require.Error(t, err)
		requireCode(t, err, tdtypes.ErrBarred)

		tdKeeper.BarredCorps[authorityCorpID] = false
		resp, err := startOP(authority, v1ID, "did:example:gate-c")
		require.NoError(t, err)
		require.NotNil(t, resp)
	})
}

func TestRenewParticipantOP_UnrepaidSlashGate(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, _, tdKeeper, _ := setupMsgServerWithTrustDeposit(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	authority := sdk.AccAddress([]byte("gate_authority_addr")).String()
	validatorAddr := sdk.AccAddress([]byte("gate_validator_addr")).String()
	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)
	future := now.Add(24 * time.Hour)

	eco1 := trkKeeper.CreateMockEcosystem(validatorAddr, "did:example:gate-eco1")
	csKeeper.UpdateMockCredentialSchema(1, eco1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)

	v1ID, err := k.CreateParticipant(sdkCtx, types.Participant{
		SchemaId: 1, Role: types.ParticipantRole_ISSUER_GRANTOR, Did: "did:example:gate-v1",
		CorporationId: trkKeeper.RegisterCorp(validatorAddr), Created: &now, Modified: &now,
		OpState: types.OnboardingState_VALIDATED, EffectiveFrom: &pastTime,
	})
	require.NoError(t, err)

	authorityCorpID := trkKeeper.RegisterCorp(authority)
	applicantID, err := k.CreateParticipant(sdkCtx, types.Participant{
		SchemaId: 1, Role: types.ParticipantRole_ISSUER, Did: "did:example:gate-applicant",
		CorporationId: authorityCorpID, Created: &now, Modified: &now,
		ValidatorParticipantId: v1ID, OpState: types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime, EffectiveUntil: &future,
	})
	require.NoError(t, err)

	slashedID, err := k.CreateParticipant(sdkCtx, types.Participant{
		SchemaId: 1, Role: types.ParticipantRole_VERIFIER, Did: "did:example:gate-slashed",
		CorporationId: authorityCorpID, Created: &now, Modified: &now,
		ValidatorParticipantId: v1ID, OpState: types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime, Slashed: &pastTime, SlashedDeposit: 100,
	})
	require.NoError(t, err)

	renew := func() error {
		_, err := ms.RenewParticipantOP(ctx, &types.MsgRenewParticipantOP{
			Corporation: authority, Signer: authority, Id: applicantID,
		})
		return err
	}
	resetApplicant := func() {
		applicant, err := k.GetParticipantByID(sdkCtx, applicantID)
		require.NoError(t, err)
		applicant.OpState = types.OnboardingState_VALIDATED
		require.NoError(t, k.UpdateParticipant(sdkCtx, applicant))
	}

	t.Run("unrepaid ecosystem slash blocks renewal", func(t *testing.T) {
		err := renew()
		require.Error(t, err)
		require.Contains(t, err.Error(), "unrepaid slash on participant")
		require.Contains(t, err.Error(), "RepayParticipantSlashedTrustDeposit")
	})

	t.Run("fully repaid slash does not block renewal", func(t *testing.T) {
		slashed, err := k.GetParticipantByID(sdkCtx, slashedID)
		require.NoError(t, err)
		slashed.RepaidDeposit = 100
		slashed.Repaid = &pastTime
		require.NoError(t, k.UpdateParticipant(sdkCtx, slashed))

		require.NoError(t, renew())
		resetApplicant()
	})

	t.Run("barred corporation blocks renewal", func(t *testing.T) {
		tdKeeper.BarredCorps = map[uint64]bool{authorityCorpID: true}
		err := renew()
		require.Error(t, err)
		requireCode(t, err, tdtypes.ErrBarred)

		tdKeeper.BarredCorps[authorityCorpID] = false
		require.NoError(t, renew())
	})
}

func TestSelfCreateParticipant_UnrepaidSlashGate(t *testing.T) {
	k, ms, csKeeper, trkKeeper, ctx, _, tdKeeper, _ := setupMsgServerWithTrustDeposit(t)
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	blockTime := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	sdkCtx = sdkCtx.WithBlockTime(blockTime)
	ctx = sdk.WrapSDKContext(sdkCtx)

	authority := sdk.AccAddress([]byte("gate_authority_addr")).String()
	validatorAddr := sdk.AccAddress([]byte("gate_validator_addr")).String()
	now := sdkCtx.BlockTime()
	pastTime := now.Add(-1 * time.Hour)
	futureTime := now.Add(1 * time.Hour)

	eco1 := trkKeeper.CreateMockEcosystem(validatorAddr, "did:example:gate-eco1")
	csKeeper.UpdateMockCredentialSchema(1, eco1,
		cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN,
		cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN)

	v1ID, err := k.CreateParticipant(sdkCtx, types.Participant{
		SchemaId: 1, Role: types.ParticipantRole_ECOSYSTEM, Did: "did:example:gate-v1",
		CorporationId: trkKeeper.RegisterCorp(validatorAddr), Created: &now, Modified: &now,
		OpState: types.OnboardingState_VALIDATED, EffectiveFrom: &pastTime,
	})
	require.NoError(t, err)

	authorityCorpID := trkKeeper.RegisterCorp(authority)
	slashedID, err := k.CreateParticipant(sdkCtx, types.Participant{
		SchemaId: 1, Role: types.ParticipantRole_VERIFIER, Did: "did:example:gate-slashed",
		CorporationId: authorityCorpID, Created: &now, Modified: &now,
		ValidatorParticipantId: v1ID, OpState: types.OnboardingState_VALIDATED,
		EffectiveFrom: &pastTime, Slashed: &pastTime, SlashedDeposit: 100,
	})
	require.NoError(t, err)

	selfCreate := func() (*types.MsgSelfCreateParticipantResponse, error) {
		return ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation: authority, Signer: authority,
			Role:                   types.ParticipantRole_ISSUER,
			ValidatorParticipantId: v1ID,
			Did:                    "did:example:gate-sc",
			EffectiveFrom:          &futureTime,
		})
	}

	t.Run("unrepaid ecosystem slash blocks self-create", func(t *testing.T) {
		_, err := selfCreate()
		require.Error(t, err)
		require.Contains(t, err.Error(), "unrepaid slash on participant")
		require.Contains(t, err.Error(), "RepayParticipantSlashedTrustDeposit")
	})

	t.Run("fully repaid slash does not block self-create", func(t *testing.T) {
		slashed, err := k.GetParticipantByID(sdkCtx, slashedID)
		require.NoError(t, err)
		slashed.RepaidDeposit = 100
		slashed.Repaid = &pastTime
		require.NoError(t, k.UpdateParticipant(sdkCtx, slashed))

		resp, err := selfCreate()
		require.NoError(t, err)
		require.NotNil(t, resp)

		// revoke the created entry so later subtests reach the gate again
		created, err := k.GetParticipantByID(sdkCtx, resp.Id)
		require.NoError(t, err)
		created.Revoked = &pastTime
		require.NoError(t, k.UpdateParticipant(sdkCtx, created))
	})

	t.Run("barred corporation blocks self-create", func(t *testing.T) {
		tdKeeper.BarredCorps = map[uint64]bool{authorityCorpID: true}
		_, err := selfCreate()
		require.Error(t, err)
		requireCode(t, err, tdtypes.ErrBarred)

		tdKeeper.BarredCorps[authorityCorpID] = false
		resp, err := selfCreate()
		require.NoError(t, err)
		require.NotNil(t, resp)
	})
}

// A registered x/de error from a VS operator authorization call reaches the
// client with its module code, whichever participant handler made the call.
func TestVSOA_DelegationErrorKeepsModuleCode(t *testing.T) {
	injected := errorsmod.Wrap(detypes.ErrFeeAllowanceNotOwned, "granter a, grantee b")
	requireCode := func(t *testing.T, err error) {
		t.Helper()
		require.ErrorIs(t, err, detypes.ErrFeeAllowanceNotOwned)
		codespace, code, _ := errorsmod.ABCIInfo(err, false)
		require.Equal(t, detypes.ModuleName, codespace)
		require.Equal(t, detypes.ErrFeeAllowanceNotOwned.ABCICode(), code)
	}
	setup := func(t *testing.T) (keeper.Keeper, types.MsgServer, *keepertest.MockCredentialSchemaKeeper, *keepertest.MockParticipantEcosystemKeeper, sdk.Context, *keepertest.MockDelegationKeeper) {
		k, ms, cs, eco, ctx, del := setupMsgServerWithDelegation(t)
		sdkCtx := sdk.UnwrapSDKContext(ctx).WithBlockTime(time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC))
		cs.CreateMockCredentialSchema(1,
			cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
			cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
		return k, ms, cs, eco, sdkCtx, del
	}
	vsOp := sdk.AccAddress([]byte("vsoa_code_vsop______")).String()
	msgTypes := []detypes.MsgType{detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE}
	validator := sdk.AccAddress([]byte("vsoa_code_validator_")).String()
	applicant := sdk.AccAddress([]byte("vsoa_code_applicant_")).String()
	// applicantOf stores an ISSUER of applicant under validator, in state st.
	applicantOf := func(t *testing.T, k keeper.Keeper, ctx sdk.Context, eco *keepertest.MockParticipantEcosystemKeeper, st types.OnboardingState) (uint64, uint64) {
		now := ctx.BlockTime()
		past := now.Add(-time.Hour)
		vid := vsoaValidator(t, k, ctx, eco, validator, now, past)
		p := types.Participant{
			SchemaId: 1, Role: types.ParticipantRole_ISSUER, CorporationId: eco.RegisterCorp(applicant),
			Created: &now, Modified: &now, ValidatorParticipantId: vid, OpState: st, VsOperator: vsOp,
		}
		if st == types.OnboardingState_VALIDATED {
			p.EffectiveFrom, p.Deposit = &past, 100
		}
		id, err := k.CreateParticipant(ctx, p)
		require.NoError(t, err)
		return vid, id
	}

	t.Run("start onboarding", func(t *testing.T) {
		k, ms, _, eco, ctx, del := setup(t)
		now := ctx.BlockTime()
		vid := vsoaValidator(t, k, ctx, eco, applicant, now, now.Add(-time.Hour))
		del.Reset()
		del.ErrToReturn = injected
		_, err := ms.StartParticipantOP(ctx, &types.MsgStartParticipantOP{
			Corporation: applicant, Signer: applicant, Role: types.ParticipantRole_ISSUER, ValidatorParticipantId: vid,
			Did: "did:example:vsoa-code-start", VsOperator: vsOp, VsOperatorAuthzMsgTypes: msgTypes,
		})
		require.Len(t, del.GrantVSOACalls, 1)
		requireCode(t, err)
	})

	t.Run("create root", func(t *testing.T) {
		_, ms, cs, eco, ctx, del := setup(t)
		now := ctx.BlockTime()
		from, until := now.Add(time.Hour), now.Add(24*time.Hour)
		did := "did:example:vsoa-code-root"
		cs.UpdateMockCredentialSchema(1, eco.CreateMockEcosystem(validator, did),
			cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
			cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
		eco.RegisterCorp(validator)
		del.Reset()
		del.ErrToReturn = injected
		_, err := ms.CreateRootParticipant(ctx, &types.MsgCreateRootParticipant{
			Corporation: validator, Signer: validator, SchemaId: 1, Did: did, EffectiveFrom: &from, EffectiveUntil: &until,
			VsOperator: vsOp, VsOperatorAuthzMsgTypes: msgTypes,
		})
		require.Len(t, del.GrantVSOACalls, 1)
		requireCode(t, err)
	})

	t.Run("validate", func(t *testing.T) {
		k, ms, _, eco, ctx, del := setup(t)
		_, id := applicantOf(t, k, ctx, eco, types.OnboardingState_PENDING)
		until := ctx.BlockTime().Add(365 * 24 * time.Hour)
		del.Reset()
		del.ErrToReturn = injected
		_, err := ms.SetParticipantOPToValidated(ctx, &types.MsgSetParticipantOPToValidated{
			Corporation: validator, Signer: validator, Id: id, EffectiveUntil: &until, OpSummaryDigest: "sha384-validDigest",
		})
		require.Equal(t, []uint64{id}, del.SyncVSOACalls)
		requireCode(t, err)
	})

	t.Run("cancel", func(t *testing.T) {
		k, ms, _, eco, ctx, del := setup(t)
		_, id := applicantOf(t, k, ctx, eco, types.OnboardingState_PENDING)
		del.Reset()
		del.ErrToReturn = injected
		_, err := ms.CancelParticipantOPLastRequest(ctx, &types.MsgCancelParticipantOPLastRequest{Corporation: applicant, Signer: applicant, Id: id})
		require.Equal(t, []uint64{id}, del.RevokeVSOACalls)
		requireCode(t, err)
	})

	t.Run("set effective until", func(t *testing.T) {
		k, ms, _, eco, ctx, del := setup(t)
		_, id := applicantOf(t, k, ctx, eco, types.OnboardingState_PENDING)
		until := ctx.BlockTime().Add(365 * 24 * time.Hour)
		_, err := ms.SetParticipantOPToValidated(ctx, &types.MsgSetParticipantOPToValidated{
			Corporation: validator, Signer: validator, Id: id, EffectiveUntil: &until, OpSummaryDigest: "sha384-validDigest",
		})
		require.NoError(t, err)
		del.Reset()
		del.ErrToReturn = injected
		sooner := ctx.BlockTime().Add(200 * 24 * time.Hour)
		_, err = ms.SetParticipantEffectiveUntil(ctx, &types.MsgSetParticipantEffectiveUntil{Corporation: validator, Signer: validator, Id: id, EffectiveUntil: &sooner})
		require.Equal(t, []uint64{id}, del.SyncVSOACalls)
		requireCode(t, err)
	})

	t.Run("slash", func(t *testing.T) {
		k, ms, cs, eco, ctx, del := setup(t)
		controller := sdk.AccAddress([]byte("vsoa_code_controller")).String()
		cs.UpdateMockCredentialSchema(1, eco.CreateMockEcosystem(controller, "did:example:vsoa-code-eco"),
			cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
			cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
		_, id := applicantOf(t, k, ctx, eco, types.OnboardingState_VALIDATED)
		del.Reset()
		del.ErrToReturn = injected
		_, err := ms.SlashParticipantTrustDeposit(ctx, &types.MsgSlashParticipantTrustDeposit{Corporation: controller, Signer: controller, Id: id, Amount: 10, Reason: "fraud"})
		require.Equal(t, []uint64{id}, del.RevokeVSOACalls)
		requireCode(t, err)
	})

	t.Run("self create", func(t *testing.T) {
		k, ms, cs, eco, ctx, del := setup(t)
		now := ctx.BlockTime()
		past, from, until := now.Add(-time.Hour), now.Add(time.Hour), now.Add(360*24*time.Hour)
		did := "did:example:vsoa-code-open"
		cs.UpdateMockCredentialSchema(1, eco.CreateMockEcosystem(validator, did),
			cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN, cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN)
		root, err := k.CreateParticipant(ctx, types.Participant{
			SchemaId: 1, Role: types.ParticipantRole_ECOSYSTEM, Did: did, CorporationId: eco.RegisterCorp(validator),
			Created: &now, Modified: &now, OpState: types.OnboardingState_VALIDATED, EffectiveFrom: &past, EffectiveUntil: &until,
		})
		require.NoError(t, err)
		eco.RegisterCorp(applicant)
		del.Reset()
		del.ErrToReturn = injected
		_, err = ms.SelfCreateParticipant(ctx, &types.MsgSelfCreateParticipant{
			Corporation: applicant, Signer: applicant, Role: types.ParticipantRole_ISSUER, ValidatorParticipantId: root,
			Did: "did:example:vsoa-code-self", EffectiveFrom: &from, EffectiveUntil: &until, VerificationFees: 100, ValidationFees: 50,
			VsOperator: vsOp, VsOperatorAuthzMsgTypes: msgTypes,
		})
		require.Len(t, del.GrantVSOACalls, 1)
		requireCode(t, err)
	})

	t.Run("revoke", func(t *testing.T) {
		k, ms, _, eco, ctx, del := setup(t)
		_, id := applicantOf(t, k, ctx, eco, types.OnboardingState_VALIDATED)
		del.Reset()
		del.ErrToReturn = injected
		_, err := ms.RevokeParticipant(ctx, &types.MsgRevokeParticipant{Corporation: validator, Signer: validator, Id: id})
		require.Equal(t, []uint64{id}, del.RevokeVSOACalls)
		requireCode(t, err)
	})
}
