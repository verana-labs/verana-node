package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"

	"cosmossdk.io/log/v2"
	abci "github.com/cometbft/cometbft/abci/types"
	cmttypes "github.com/cometbft/cometbft/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/baseapp"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/server"
	"github.com/cosmos/cosmos-sdk/types/module"
	genutilcli "github.com/cosmos/cosmos-sdk/x/genutil/client/cli"
	genutiltypes "github.com/cosmos/cosmos-sdk/x/genutil/types"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/verana-labs/verana-node/app"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// ValidateGenesisCmd runs the module checks of the SDK command, then the node's InitChain on the file, which
// holds the cross-module genesis checks.
func ValidateGenesisCmd(mbm module.BasicManager) *cobra.Command {
	cmd := genutilcli.ValidateGenesisCmd(mbm)
	moduleChecks := cmd.RunE
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		out := cmd.OutOrStdout()
		var report bytes.Buffer
		cmd.SetOut(&report)
		err := moduleChecks(cmd, args)
		cmd.SetOut(out)
		if err != nil {
			return err
		}
		genFile := server.GetServerContextFromCmd(cmd).Config.GenesisFile()
		if len(args) > 0 {
			genFile = args[0]
		}
		exported, err := initChain(genFile)
		if err != nil {
			return fmt.Errorf("error validating genesis file %s: %s", genFile, err.Error())
		}
		if exported {
			report.WriteString("Validated as an exported genesis: it carries network_gas_price_native\n")
		} else {
			report.WriteString("Validated as the first genesis of a network: it carries no network_gas_price_native\n")
		}
		_, err = out.Write(report.Bytes())
		return err
	}
	return cmd
}

// initChain runs InitChain on genFile in a throwaway in-memory app and reports whether the file is an export.
func initChain(genFile string) (exported bool, err error) {
	genesis, err := genutiltypes.AppGenesisFromFile(genFile)
	if err != nil {
		return false, err
	}
	if err := genesis.ValidateAndComplete(); err != nil {
		return false, err
	}
	var state map[string]json.RawMessage
	if err := json.Unmarshal(genesis.AppState, &state); err != nil {
		return false, err
	}
	home, err := os.MkdirTemp("", "veranad-validate")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(home)
	opts := viper.New()
	opts.Set(flags.FlagHome, home)
	a, err := app.New(log.NewNopLogger(), dbm.NewMemDB(), true, opts, baseapp.SetChainID(genesis.ChainID))
	if err != nil {
		return false, err
	}
	var td tdtypes.GenesisState
	if err := a.AppCodec().UnmarshalJSON(state[tdtypes.ModuleName], &td); err != nil {
		return false, err
	}
	validators := make([]*cmttypes.Validator, len(genesis.Consensus.Validators))
	for i, v := range genesis.Consensus.Validators {
		validators[i] = cmttypes.NewValidator(v.PubKey, v.Power)
	}
	params := genesis.Consensus.Params.ToProto()
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	_, err = a.InitChain(&abci.RequestInitChain{
		Time:            genesis.GenesisTime,
		ChainId:         genesis.ChainID,
		InitialHeight:   genesis.InitialHeight,
		ConsensusParams: &params,
		Validators:      cmttypes.TM2PB.ValidatorUpdates(cmttypes.NewValidatorSet(validators)),
		AppStateBytes:   genesis.AppState,
	})
	return td.NetworkGasPriceNative != nil, err
}
