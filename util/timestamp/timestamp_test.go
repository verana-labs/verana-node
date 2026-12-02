package timestamp_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/verana-labs/verana-node/util/timestamp"
)

func TestMaxUnix(t *testing.T) {
	last := time.Unix(timestamp.MaxUnix, 0).UTC()
	require.Equal(t, time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC), last)
	require.NoError(t, timestamppb.New(last).CheckValid())
	require.Error(t, timestamppb.New(last.Add(time.Second)).CheckValid())
}
