package types_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/di/types"
)

func TestGenesisState_Validate(t *testing.T) {
	created := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	frac := created.Add(time.Millisecond)
	epoch := time.Unix(0, 0).UTC()
	d := func(seed byte, mut func(*types.Digest)) types.Digest {
		v := types.Digest{Digest: bytes.Repeat([]byte{seed}, 48), VsId: 1, SchemaId: 2, Created: created, Revoked: &created, Expires: &created}
		if mut != nil {
			mut(&v)
		}
		return v
	}
	tests := []struct {
		name    string
		digests []types.Digest
		err     string
	}{
		{"default", nil, ""},
		{"valid", []types.Digest{d(1, nil), d(2, func(v *types.Digest) { v.Digest = make([]byte, 64); v.SchemaId = 0; v.Revoked = nil; v.Expires = nil })}, ""},
		{"duplicate", []types.Digest{d(1, nil), d(1, nil)}, "duplicate"},
		{"short digest", []types.Digest{d(1, func(v *types.Digest) { v.Digest = v.Digest[:32] })}, "48 or 64 bytes"},
		{"no vs_id", []types.Digest{d(1, func(v *types.Digest) { v.VsId = 0 })}, "vs_id"},
		{"fractional created", []types.Digest{d(1, func(v *types.Digest) { v.Created = frac })}, "created"},
		{"created at the epoch", []types.Digest{d(1, func(v *types.Digest) { v.Created = epoch })}, "created"},
		{"fractional revoked", []types.Digest{d(1, func(v *types.Digest) { v.Revoked = &frac })}, "revoked"},
		{"expires at the epoch", []types.Digest{d(1, func(v *types.Digest) { v.Expires = &epoch })}, "expires"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := types.GenesisState{Digests: tc.digests}.Validate()
			if tc.err == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tc.err)
		})
	}
}

func TestDigestRecordRoundTrip(t *testing.T) {
	created := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	exp := created.Add(time.Hour)
	d := types.Digest{Digest: bytes.Repeat([]byte{1}, 64), VsId: 3, SchemaId: 4, Created: created, Expires: &exp}
	r := d.Record()
	require.Equal(t, types.DigestRecord{VsId: 3, SchemaId: 4, Created: created.Unix(), Expires: exp.Unix()}, r)
	require.Equal(t, d, r.Digest(d.Digest))
}
