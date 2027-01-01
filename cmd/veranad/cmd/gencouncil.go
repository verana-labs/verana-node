package cmd

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"time"

	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/crypto/keyring"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	"github.com/cosmos/cosmos-sdk/server"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/genutil"
	genutiltypes "github.com/cosmos/cosmos-sdk/x/genutil/types"
	"github.com/spf13/cobra"

	"github.com/verana-labs/verana-node/app"
	poatypes "github.com/verana-labs/verana-node/x/poa/types"
)

const (
	flagPercentage    = "percentage"
	flagVotingPeriod  = "voting-period"
	flagMinExecPeriod = "min-execution-period"
	flagCouncilMeta   = "metadata"
	flagMaxValidators = "max-validators"
	flagUnbondingTime = "unbonding-time"
	flagEvidenceAge   = "evidence-max-age-duration"
	flagEvidenceAgeN  = "evidence-max-age-num-blocks"
)

type councilFile struct {
	NetworkFramework *struct {
		Language     string `json:"language"`
		DocURL       string `json:"doc_url"`
		DocDigestSRI string `json:"doc_digest_sri"`
	} `json:"network_framework"`
	Corporations []struct {
		Vid                string   `json:"vid"`
		Language           string   `json:"language"`
		DocURL             string   `json:"doc_url"`
		DocDigestSRI       string   `json:"doc_digest_sri"`
		Members            []string `json:"members"`
		Threshold          string   `json:"threshold"`
		VotingPeriod       string   `json:"voting_period"`
		MinExecutionPeriod string   `json:"min_execution_period"`
		Funds              string   `json:"funds"`
		Validator          *struct {
			Moniker string          `json:"moniker"`
			PubKey  json.RawMessage `json:"pubkey"`
		} `json:"validator"`
	} `json:"corporations"`
}

// parseCouncilFile decodes a council file, refusing unknown keys.
func parseCouncilFile(raw []byte) (councilFile, error) {
	var file councilFile
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	err := dec.Decode(&file)
	return file, err
}

func AddCouncilCmd(defaultNodeHome string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "add-council [council.json]",
		Short: "Seat the council of corporations in genesis",
		Long: `Seat the council in genesis from a JSON file listing at least three corporations:
{"network_framework":{"language":"en","doc_url":"https://...","doc_digest_sri":"sha384-..."},
"corporations":[{"vid":"did:...","language":"en","doc_url":"https://...","doc_digest_sri":"sha384-...",
"members":["key-or-address"],"threshold":"1","voting_period":"72h","min_execution_period":"24h","funds":"10000000uvna",
"validator":{"moniker":"node1","pubkey":<output of 'veranad comet show-validator'>}}]}
network_framework is the document of version 1 of the network governance framework; a first genesis refuses the
placeholder of the default genesis.
Each corporation gets its own group and policy, whose account is its policy_address and holds the given funds,
a Corporation entry, the VerifiableService entry of its vid, and version 1 of its governance framework, active from
the genesis time, with the document doc_url in its language. Threshold defaults to 1, voting_period to the council's, min_execution_period to 0.
A corporation with a validator operates it from its policy address, bonded from the genesis supply; no gentx is used.
The council is a self-administered 2/3 group of the corporations' policy addresses; slashing fractions are set to 0.
Its voting period is between 30s and 720h, its min execution period is at least 10s, and at least 168h must remain to
execute an accepted proposal.
A genesis without a block gas limit gets consensus block max_gas 100000000.
The staking unbonding_time must be at least the consensus evidence max_age_duration, and max_age_num_blocks at least
` + fmt.Sprint(poatypes.MinEvidenceMaxAgeNumBlocks) + `: evidence against a removed validator must expire before its record does.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientCtx := client.GetClientContextFromCmd(cmd)
			cdc := clientCtx.Codec
			serverCtx := server.GetServerContextFromCmd(cmd)
			config := serverCtx.Config
			config.SetRoot(clientCtx.HomeDir)

			raw, err := os.ReadFile(args[0])
			if err != nil {
				return err
			}
			file, err := parseCouncilFile(raw)
			if err != nil {
				return fmt.Errorf("parse %s: %w", args[0], err)
			}

			keyringBackend, _ := cmd.Flags().GetString(flags.FlagKeyringBackend)
			kb, err := keyring.New(sdk.KeyringServiceName(), keyringBackend, clientCtx.HomeDir, bufio.NewReader(cmd.InOrStdin()), cdc)
			if err != nil {
				return err
			}
			resolve := func(raw string) (string, error) {
				if addr, err := sdk.AccAddressFromBech32(raw); err == nil {
					return addr.String(), nil
				}
				info, err := kb.Key(raw)
				if err != nil {
					return "", fmt.Errorf("member %q is neither an address nor a key: %w", raw, err)
				}
				addr, err := info.GetAddress()
				if err != nil {
					return "", err
				}
				return addr.String(), nil
			}

			spec := app.GenesisCouncil{}
			spec.Percentage, _ = cmd.Flags().GetString(flagPercentage)
			spec.VotingPeriod, _ = cmd.Flags().GetDuration(flagVotingPeriod)
			spec.MinExecutionPeriod, _ = cmd.Flags().GetDuration(flagMinExecPeriod)
			spec.Metadata, _ = cmd.Flags().GetString(flagCouncilMeta)
			spec.MaxValidators, _ = cmd.Flags().GetUint32(flagMaxValidators)
			spec.UnbondingTime, _ = cmd.Flags().GetDuration(flagUnbondingTime)
			if n := file.NetworkFramework; n != nil {
				spec.NetworkFramework = &app.GenesisDocument{Language: n.Language, URL: n.DocURL, DigestSRI: n.DocDigestSRI}
			}
			for _, c := range file.Corporations {
				gc := app.GenesisCorporation{Vid: c.Vid, Language: c.Language, DocURL: c.DocURL, DocDigestSRI: c.DocDigestSRI, Threshold: c.Threshold}
				if gc.VotingPeriod, err = optionalDuration(c.VotingPeriod); err != nil {
					return fmt.Errorf("corporation %s: voting_period: %w", c.Vid, err)
				}
				if gc.MinExecutionPeriod, err = optionalDuration(c.MinExecutionPeriod); err != nil {
					return fmt.Errorf("corporation %s: min_execution_period: %w", c.Vid, err)
				}
				if c.Funds != "" {
					if gc.Funds, err = sdk.ParseCoinsNormalized(c.Funds); err != nil {
						return fmt.Errorf("corporation %s: funds: %w", c.Vid, err)
					}
				}
				for _, m := range c.Members {
					addr, err := resolve(m)
					if err != nil {
						return err
					}
					gc.Members = append(gc.Members, addr)
				}
				if c.Validator != nil {
					var pk cryptotypes.PubKey
					if err := cdc.UnmarshalInterfaceJSON(c.Validator.PubKey, &pk); err != nil {
						return fmt.Errorf("corporation %s: validator pubkey: %w", c.Vid, err)
					}
					gc.Validator = &app.GenesisValidator{Moniker: c.Validator.Moniker, PubKey: pk}
				}
				spec.Corporations = append(spec.Corporations, gc)
			}

			genFile := config.GenesisFile()
			appState, genDoc, err := genutiltypes.GenesisStateFromGenFile(genFile)
			if err != nil {
				return fmt.Errorf("failed to unmarshal genesis state: %w", err)
			}
			if err := app.SetGenesisCouncil(cdc, appState, spec, genDoc.GenesisTime); err != nil {
				return err
			}
			setBlockMaxGas(genDoc)
			evidence := &genDoc.Consensus.Params.Evidence
			if d, _ := cmd.Flags().GetDuration(flagEvidenceAge); d > 0 {
				evidence.MaxAgeDuration = d
			}
			if n, _ := cmd.Flags().GetInt64(flagEvidenceAgeN); n > 0 {
				evidence.MaxAgeNumBlocks = n
			}
			if err := app.CheckGenesisEvidence(cdc, appState, &cmtproto.EvidenceParams{
				MaxAgeNumBlocks: evidence.MaxAgeNumBlocks, MaxAgeDuration: evidence.MaxAgeDuration, MaxBytes: evidence.MaxBytes,
			}); err != nil {
				return fmt.Errorf("%w: set --%s to at most the unbonding_time and --%s to at least %d", err, flagEvidenceAge, flagEvidenceAgeN, poatypes.MinEvidenceMaxAgeNumBlocks)
			}
			appStateJSON, err := json.Marshal(appState)
			if err != nil {
				return err
			}
			genDoc.AppState = appStateJSON
			if err := genutil.ExportGenesisFile(genDoc, genFile); err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "council %s\n", app.CouncilAuthority)
			for i, c := range spec.Corporations {
				fmt.Fprintf(out, "corporation %s %s\n", c.Vid, poatypes.GroupPolicyAddress(uint64(i+2)))
			}
			return nil
		},
	}

	cmd.Flags().String(flags.FlagHome, defaultNodeHome, "The application home directory")
	cmd.Flags().String(flags.FlagKeyringBackend, flags.DefaultKeyringBackend, "Select keyring's backend (os|file|kwallet|pass|test)")
	cmd.Flags().String(flagPercentage, poatypes.CouncilPercentage, "yes-vote share of seated corporations required to pass, at least "+poatypes.CouncilPercentage)
	cmd.Flags().Duration(flagVotingPeriod, 14*24*time.Hour, "ballot window of the council and of the genesis corporations")
	cmd.Flags().Duration(flagMinExecPeriod, 48*time.Hour, "earliest council execution after submission")
	cmd.Flags().String(flagCouncilMeta, "Verana Council", "council group and policy metadata")
	cmd.Flags().Uint32(flagMaxValidators, 25, "staking max_validators")
	cmd.Flags().Duration(flagUnbondingTime, 0, "staking unbonding_time; 0 keeps the default")
	cmd.Flags().Duration(flagEvidenceAge, 0, "consensus evidence max_age_duration, at most unbonding_time; 0 keeps the genesis value")
	cmd.Flags().Int64(flagEvidenceAgeN, 0, "consensus evidence max_age_num_blocks; 0 keeps the genesis value")
	return cmd
}

func optionalDuration(s string) (time.Duration, error) {
	if s == "" {
		return 0, nil
	}
	return time.ParseDuration(s)
}
