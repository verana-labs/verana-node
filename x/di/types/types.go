package types

import (
	"fmt"
	"time"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
)

// ValidateDigest checks the raw length of a sha384 or sha512 digest.
func ValidateDigest(digest []byte) error {
	if len(digest) != 48 && len(digest) != 64 {
		return errorsmod.Wrapf(ErrInvalidDigest, "got %d bytes", len(digest))
	}
	return nil
}

func validateAccounts(corporation, signer string) error {
	if _, err := sdk.AccAddressFromBech32(corporation); err != nil {
		return fmt.Errorf("invalid corporation address: %w", err)
	}
	if _, err := sdk.AccAddressFromBech32(signer); err != nil {
		return fmt.Errorf("invalid signer address: %w", err)
	}
	return nil
}

// ValidateBasic performs stateless validation on MsgStoreDigest.
func (msg *MsgStoreDigest) ValidateBasic() error {
	if err := validateAccounts(msg.Corporation, msg.Signer); err != nil {
		return err
	}
	if msg.VsId == 0 {
		return fmt.Errorf("vs_id is required")
	}
	if msg.Expires != nil && msg.Expires.Nanosecond() != 0 {
		return errorsmod.Wrap(ErrInvalidExpires, "expires must be a whole second")
	}
	return ValidateDigest(msg.Digest)
}

// ValidateBasic performs stateless validation on MsgRevokeDigest.
func (msg *MsgRevokeDigest) ValidateBasic() error {
	if err := validateAccounts(msg.Corporation, msg.Signer); err != nil {
		return err
	}
	return ValidateDigest(msg.Digest)
}

// unixCeil is t in Unix seconds, rounded up so an entry is never swept before t.
func unixCeil(t time.Time) int64 {
	s := t.Unix()
	if t.Nanosecond() != 0 {
		s++
	}
	return s
}

func unixOpt(t *time.Time) int64 {
	if t == nil {
		return 0
	}
	return unixCeil(*t)
}

func timeOpt(s int64) *time.Time {
	if s == 0 {
		return nil
	}
	t := time.Unix(s, 0).UTC()
	return &t
}

// NewDigestRecord is the stored form of a new entry created at now.
func NewDigestRecord(vsID, schemaID uint64, now time.Time, expires *time.Time) DigestRecord {
	return DigestRecord{VsId: vsID, SchemaId: schemaID, Created: now.Unix(), Expires: unixOpt(expires)}
}

// Digest returns the API form of r, the entry of digest.
func (r *DigestRecord) Digest(digest []byte) Digest {
	return Digest{
		Digest:   digest,
		VsId:     r.VsId,
		SchemaId: r.SchemaId,
		Created:  time.Unix(r.Created, 0).UTC(),
		Revoked:  timeOpt(r.Revoked),
		Expires:  timeOpt(r.Expires),
	}
}

// Record returns the stored form of d.
func (d *Digest) Record() DigestRecord {
	return DigestRecord{
		VsId:     d.VsId,
		SchemaId: d.SchemaId,
		Created:  d.Created.Unix(),
		Revoked:  unixOpt(d.Revoked),
		Expires:  unixOpt(d.Expires),
	}
}
