package types

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
)

// NewPendingRoleChangeID computes the deterministic identifier for a pending role change.
//
// The id is a hash of the registry key and the (order-independent) set of role updates, each
// reduced to its role and the order-independent set of desired addresses. Two proposals describing
// the same batch of role updates therefore collapse onto the same pending change, so their
// approvals accumulate together.
func NewPendingRoleChangeID(key *RegistryKey, roleUpdates []RoleUpdate) string {
	// Reduce each update to a canonical "role|sortedAddrs" line, then sort the lines so the id is
	// independent of both address order within a role and role order across the batch.
	lines := make([]string, len(roleUpdates))
	for i, update := range roleUpdates {
		sorted := slices.Clone(update.Addresses)
		slices.Sort(sorted)
		sorted = slices.Compact(sorted)
		lines[i] = strconv.Itoa(int(update.Role)) + "|" + strings.Join(sorted, ",")
	}
	slices.Sort(lines)

	var b strings.Builder
	b.WriteString(key.AssetClassId)
	b.WriteByte(0)
	b.WriteString(key.NftId)
	b.WriteByte(0)
	b.WriteString(strings.Join(lines, "\n"))

	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// NewPendingRoleChangeBaseHash returns a hash of the current holders of the roles in roleUpdates. The hash
// does not depend on the order of the roles or addresses. The registration count tells apart entries that
// were registered at different times under the same key.
func NewPendingRoleChangeBaseHash(entry *RegistryEntry, roleUpdates []RoleUpdate, registrationCount uint64) []byte {
	lines := make([]string, len(roleUpdates))
	for i, update := range roleUpdates {
		holders := slices.Clone(entry.GetRoleAddrs(update.Role))
		slices.Sort(holders)
		lines[i] = strconv.Itoa(int(update.Role)) + "|" + strings.Join(holders, ",")
	}
	slices.Sort(lines)
	sum := sha256.Sum256([]byte(strconv.FormatUint(registrationCount, 10) + "\n" + strings.Join(lines, "\n")))
	return sum[:]
}

// IsExpired reports whether this pending change has an expiry and the given block time is at or after it.
func (m *PendingRoleChange) IsExpired(blockTime time.Time) bool {
	return m != nil && !m.ExpiresAt.IsZero() && !blockTime.Before(m.ExpiresAt)
}

// MaintainerReasonFrom returns the audit reason that the given registry class maintainer gave for this
// change, or an empty string if that maintainer has not given one.
func (m *PendingRoleChange) MaintainerReasonFrom(maintainer string) string {
	if m == nil || maintainer == "" || m.MaintainerReasonBy != maintainer {
		return ""
	}
	return m.MaintainerReason
}

// validateMaintainerReason checks that the maintainer reason and its author are both set, or neither is.
func (m *PendingRoleChange) validateMaintainerReason() []error {
	if m.MaintainerReason == "" && m.MaintainerReasonBy == "" {
		return nil
	}
	var errs []error
	if err := ValidateRequiredReason(m.MaintainerReason); err != nil {
		errs = append(errs, fmt.Errorf("maintainer_reason: %w", err))
	}
	if _, err := sdk.AccAddressFromBech32(m.MaintainerReasonBy); err != nil {
		errs = append(errs, NewErrCodeInvalidField("maintainer_reason_by", "%s", err))
	}
	return errs
}

// MaxLenPendingRoleChangeID is the maximum length of a pending role change id. Ids are the
// hex-encoded sha256 hash produced by NewPendingRoleChangeID, which is always this length.
const MaxLenPendingRoleChangeID = 64

// ValidatePendingRoleChangeID validates the format of a pending role change id.
func ValidatePendingRoleChangeID(id string) error {
	return ValidateStringLength(id, 1, MaxLenPendingRoleChangeID)
}

// Validate validates the PendingRoleChange. Its key, role updates, proposer, and approvals must be
// well-formed, and its id must be the deterministic id of its key and role updates.
func (m *PendingRoleChange) Validate() error {
	if m == nil {
		return fmt.Errorf("pending role change cannot be nil")
	}

	var errs []error
	keyErr := m.Key.Validate()
	if keyErr != nil {
		errs = append(errs, fmt.Errorf("key: %w", keyErr))
	}

	updateErrs := validateRoleUpdates(m.RoleUpdates)
	errs = append(errs, updateErrs...)

	if keyErr == nil && len(updateErrs) == 0 {
		if expID := NewPendingRoleChangeID(m.Key, m.RoleUpdates); m.Id != expID {
			errs = append(errs, NewErrCodeInvalidField("id", "%q does not match the key and role updates (expected %q)", m.Id, expID))
		}
	}

	if _, err := sdk.AccAddressFromBech32(m.Proposer); err != nil {
		errs = append(errs, NewErrCodeInvalidField("proposer", "%s", err))
	}

	seenApprovals := make(map[string]bool, len(m.Approvals))
	for _, approver := range m.Approvals {
		if _, err := sdk.AccAddressFromBech32(approver); err != nil {
			errs = append(errs, NewErrCodeInvalidField("approvals", "invalid address: %s", err))
			continue
		}
		if seenApprovals[strings.ToLower(approver)] {
			errs = append(errs, NewErrCodeInvalidField("approvals", "duplicate address: %s", approver))
			continue
		}
		seenApprovals[strings.ToLower(approver)] = true
	}

	errs = append(errs, validateReasonAndMemo(m.Reason, m.Memo, false)...)
	errs = append(errs, m.validateMaintainerReason()...)

	return errors.Join(errs...)
}
