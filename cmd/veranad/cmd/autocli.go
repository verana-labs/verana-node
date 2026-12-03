package cmd

import (
	"context"

	"cosmossdk.io/client/v2/autocli"
	"cosmossdk.io/client/v2/autocli/flag"
	"cosmossdk.io/math"
	"github.com/cosmos/cosmos-sdk/client"
	sdkflags "github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/gogoproto/proto"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// decScalar marks a LegacyDec field that the CLI reads as a decimal, such as
// 0.5, and that amino json signs in its 18-decimal integer wire form.
const decScalar = "verana.Dec"

// enhanceRootCommand is autocli's EnhanceRootCommand with the decScalar flag type.
func enhanceRootCommand(opts autocli.AppOptions, rootCmd *cobra.Command) error {
	var files flag.FileResolver
	files, err := proto.MergedRegistry()
	if err != nil {
		files = opts.ClientCtx.InterfaceRegistry
	}
	builder := &autocli.Builder{
		Builder: flag.Builder{
			TypeResolver:          protoregistry.GlobalTypes,
			FileResolver:          files,
			AddressCodec:          opts.AddressCodec,
			ValidatorAddressCodec: opts.ValidatorAddressCodec,
			ConsensusAddressCodec: opts.ConsensusAddressCodec,
		},
		GetClientConn: func(cmd *cobra.Command) (grpc.ClientConnInterface, error) {
			return client.GetClientQueryContext(cmd)
		},
		AddQueryConnFlags: func(c *cobra.Command) {
			sdkflags.AddQueryFlagsToCmd(c)
			sdkflags.AddKeyringFlags(c.Flags())
		},
		AddTxConnFlags: sdkflags.AddTxFlagsToCmd,
	}
	builder.DefineScalarFlagType(decScalar, decimalType{})
	return opts.EnhanceRootCommandWithBuilder(rootCmd, builder)
}

type decimalType struct{}

func (decimalType) NewValue(*context.Context, *flag.Builder) flag.Value { return &decimalValue{} }

func (decimalType) DefaultValue() string { return "0" }

// decimalValue holds the wire form of the decimal it was set to.
type decimalValue struct{ wire string }

func (v *decimalValue) Get(protoreflect.Value) (protoreflect.Value, error) {
	return protoreflect.ValueOfString(v.wire), nil
}

func (v *decimalValue) String() string { return v.wire }

func (v *decimalValue) Set(s string) error {
	d, err := math.LegacyNewDecFromStr(s)
	if err != nil {
		return err
	}
	v.wire = d.BigInt().String()
	return nil
}

func (*decimalValue) Type() string { return "decimal" }
