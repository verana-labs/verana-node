package types

import (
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

// maxExpires is the last second a protobuf Timestamp holds.
var maxExpires = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)

// ValidateExpires checks that expires is a whole second within the Timestamp range, as stored.
func ValidateExpires(expires time.Time) error {
	if expires.Nanosecond() != 0 || expires.After(maxExpires) {
		return errorsmod.Wrapf(ErrInvalidExpires, "expires must be a whole second no later than %s, got %s",
			maxExpires.Format(time.RFC3339), expires.Format(time.RFC3339Nano))
	}
	return nil
}

func validateAccounts(corporation, signer string) error {
	if _, err := sdk.AccAddressFromBech32(corporation); err != nil {
		return errorsmod.Wrapf(ErrInvalidRequest, "invalid corporation address: %s", err)
	}
	if _, err := sdk.AccAddressFromBech32(signer); err != nil {
		return errorsmod.Wrapf(ErrInvalidRequest, "invalid signer address: %s", err)
	}
	return nil
}

// ValidateBasic performs stateless validation on MsgStoreDigest.
func (msg *MsgStoreDigest) ValidateBasic() error {
	if err := validateAccounts(msg.Corporation, msg.Signer); err != nil {
		return err
	}
	if msg.VsId == 0 {
		return errorsmod.Wrap(ErrInvalidRequest, "vs_id is required")
	}
	if msg.Expires != nil {
		if err := ValidateExpires(*msg.Expires); err != nil {
			return err
		}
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

func unixOpt(t *time.Time) int64 {
	if t == nil {
		return 0
	}
	return t.Unix()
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

// Due reports an entry the expiry sweep deletes at now, which every read treats as absent.
func (r *DigestRecord) Due(now time.Time) bool {
	return r.Expires != 0 && r.Expires <= now.Unix()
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
