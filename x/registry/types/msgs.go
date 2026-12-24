package types

import (
	"errors"
	"fmt"
	"strings"

	sdk "github.com/cosmos/cosmos-sdk/types"
)

// MaxLenReason is the maximum length in bytes of the reason field on registry messages.
const MaxLenReason = 512

// MaxLenMemo is the maximum length in bytes of the memo field on registry messages.
const MaxLenMemo = 256

// ValidateReason validates an optional reason field (plain reference or hash/checksum).
func ValidateReason(reason string) error {
	if len(reason) > MaxLenReason {
		return NewErrCodeInvalidField("reason", "cannot exceed %d bytes, got %d", MaxLenReason, len(reason))
	}
	if strings.Contains(reason, "\x00") {
		return NewErrCodeInvalidField("reason", "cannot contain a null byte")
	}
	return nil
}

// ValidateRequiredReason validates that reason is non-blank and within bounds.
func ValidateRequiredReason(reason string) error {
	if strings.TrimSpace(reason) == "" {
		return NewErrCodeInvalidField("reason", "reason is required and cannot be blank")
	}
	return ValidateReason(reason)
}

// ValidateMemo validates an optional memo field (e.g. settlement transaction cross-reference).
func ValidateMemo(memo string) error {
	if len(memo) > MaxLenMemo {
		return NewErrCodeInvalidField("memo", "cannot exceed %d bytes, got %d", MaxLenMemo, len(memo))
	}
	if strings.Contains(memo, "\x00") {
		return NewErrCodeInvalidField("memo", "cannot contain a null byte")
	}
	return nil
}

func validateReasonAndMemo(reason, memo string, requireReason bool) []error {
	var errs []error
	if requireReason {
		if err := ValidateRequiredReason(reason); err != nil {
			errs = append(errs, err)
		}
	} else if err := ValidateReason(reason); err != nil {
		errs = append(errs, err)
	}
	if err := ValidateMemo(memo); err != nil {
		errs = append(errs, err)
	}
	return errs
}

// MaxBatchRoleChangeItems is the maximum number of items allowed in a single batch role-change message.
// It keeps a full batch under the gas limit for a tx, even if each item changes several roles and has the
// longest reason and memo. TestFullBatchFitsInTxGasLimit checks that.
const MaxBatchRoleChangeItems = 40

var AllRequestMsgs = []sdk.Msg{
	(*MsgRegisterNFT)(nil),
	(*MsgGrantRole)(nil),
	(*MsgRevokeRole)(nil),
	(*MsgUnregisterNFT)(nil),
	(*MsgRegistryBulkUpdate)(nil),
	(*MsgSetRoles)(nil),
	(*MsgProposeRoleChange)(nil),
	(*MsgApproveRoleChange)(nil),
	(*MsgCancelRoleChange)(nil),
	(*MsgAssociateRegistryClass)(nil),
	(*MsgCreateRegistryClass)(nil),
	(*MsgUpdateRegistryClassRoleAuthorization)(nil),
	(*MsgUpdateRegistryClassMaintainer)(nil),
	(*MsgGovUpdateRegistryClassMaintainer)(nil),
	(*MsgUpdateParams)(nil),
	(*MsgBatchSetRoles)(nil),
	(*MsgBatchProposeRoleChange)(nil),
	(*MsgBatchApproveRoleChange)(nil),
}

// ValidateBasic validates the MsgRegisterNFT message
func (m MsgRegisterNFT) ValidateBasic() error {
	var errs []error
	// Verify the signer is a valid address
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		errs = append(errs, NewErrCodeInvalidField("signer", "%s", err))
	}

	if err := m.Key.Validate(); err != nil {
		errs = append(errs, NewErrCodeInvalidField("key", "%s", err))
	}

	// Validate roles
	for _, err := range ValidateRolesEntries(m.Roles) {
		errs = append(errs, NewErrCodeInvalidField("role", "%s", err))
	}

	// registry_class_id is optional; validate format only when set.
	if m.RegistryClassId != "" {
		if err := ValidateRegistryClassID(m.RegistryClassId); err != nil {
			errs = append(errs, NewErrCodeInvalidField("registry_class_id", "%s", err))
		}
	}

	errs = append(errs, validateReasonAndMemo(m.Reason, m.Memo, false)...)

	return errors.Join(errs...)
}

// ValidateBasic validates the MsgGrantRole message
func (m MsgGrantRole) ValidateBasic() error {
	var errs []error
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		errs = append(errs, NewErrCodeInvalidField("signer", "%s", err))
	}

	if err := m.Key.Validate(); err != nil {
		errs = append(errs, NewErrCodeInvalidField("key", "%s", err))
	}

	if err := m.Role.Validate(); err != nil {
		errs = append(errs, NewErrCodeInvalidField("role", "%s", err))
	}

	if err := validateAddresses(m.Addresses); err != nil {
		errs = append(errs, NewErrCodeInvalidField("addresses", "%s", err))
	}

	errs = append(errs, validateReasonAndMemo(m.Reason, m.Memo, false)...)

	return errors.Join(errs...)
}

// ValidateBasic validates the MsgRevokeRole message
func (m MsgRevokeRole) ValidateBasic() error {
	var errs []error
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		errs = append(errs, NewErrCodeInvalidField("signer", "%s", err))
	}

	if err := m.Key.Validate(); err != nil {
		errs = append(errs, NewErrCodeInvalidField("key", "%s", err))
	}

	if err := m.Role.Validate(); err != nil {
		errs = append(errs, NewErrCodeInvalidField("role", "%s", err))
	}

	if err := validateAddresses(m.Addresses); err != nil {
		errs = append(errs, NewErrCodeInvalidField("addresses", "%s", err))
	}

	errs = append(errs, validateReasonAndMemo(m.Reason, m.Memo, false)...)

	return errors.Join(errs...)
}

// ValidateBasic validates the MsgSetRoles message
func (m MsgSetRoles) ValidateBasic() error {
	var errs []error
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		errs = append(errs, NewErrCodeInvalidField("signer", "%s", err))
	}

	if err := m.Key.Validate(); err != nil {
		errs = append(errs, NewErrCodeInvalidField("key", "%s", err))
	}

	errs = append(errs, validateRoleUpdates(m.RoleUpdates)...)
	errs = append(errs, validateReasonAndMemo(m.Reason, m.Memo, false)...)

	return errors.Join(errs...)
}

// ValidateBasic validates the MsgProposeRoleChange message
func (m MsgProposeRoleChange) ValidateBasic() error {
	var errs []error
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		errs = append(errs, NewErrCodeInvalidField("signer", "%s", err))
	}

	if err := m.Key.Validate(); err != nil {
		errs = append(errs, NewErrCodeInvalidField("key", "%s", err))
	}

	errs = append(errs, validateRoleUpdates(m.RoleUpdates)...)
	errs = append(errs, validateReasonAndMemo(m.Reason, m.Memo, false)...)

	return errors.Join(errs...)
}

// validateRoleUpdates validates a batch of desired-state role updates. Each role must be a known,
// specified enum value and may appear at most once across the batch (the batch is a desired-state
// map, so a repeated role is ambiguous). Addresses within an update must be valid and free of
// duplicates, matching the invariants enforced by RolesEntry.Validate once the batch is applied.
func validateRoleUpdates(updates []RoleUpdate) []error {
	if len(updates) == 0 {
		return []error{NewErrCodeInvalidField("role_updates", "at least one role update is required")}
	}

	var errs []error
	seenRoles := make(map[RegistryRole]bool, len(updates))
	for i, update := range updates {
		if err := update.Role.Validate(); err != nil {
			errs = append(errs, NewErrCodeInvalidField("role_updates", "%d: role %s", i, err))
		} else if seenRoles[update.Role] {
			errs = append(errs, NewErrCodeInvalidField("role_updates", "%d: duplicate role %s", i, update.Role.ShortString()))
		} else {
			seenRoles[update.Role] = true
		}

		seenAddrs := make(map[string]bool, len(update.Addresses))
		for _, addr := range update.Addresses {
			if _, err := sdk.AccAddressFromBech32(addr); err != nil {
				errs = append(errs, NewErrCodeInvalidField("role_updates", "%d: invalid address: %s", i, err))
				continue
			}
			if seenAddrs[strings.ToLower(addr)] {
				errs = append(errs, NewErrCodeInvalidField("role_updates", "%d: duplicate address: %s", i, addr))
				continue
			}
			seenAddrs[strings.ToLower(addr)] = true
		}
	}
	return errs
}

// ValidateBasic validates the MsgApproveRoleChange message
func (m MsgApproveRoleChange) ValidateBasic() error {
	var errs []error
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		errs = append(errs, NewErrCodeInvalidField("signer", "%s", err))
	}

	if len(m.ChangeId) == 0 {
		errs = append(errs, NewErrCodeInvalidField("change_id", "change_id is required"))
	} else if err := ValidatePendingRoleChangeID(m.ChangeId); err != nil {
		errs = append(errs, NewErrCodeInvalidField("change_id", "%s", err))
	}

	errs = append(errs, validateReasonAndMemo(m.Reason, m.Memo, false)...)

	return errors.Join(errs...)
}

// ValidateBasic validates the MsgCancelRoleChange message
func (m MsgCancelRoleChange) ValidateBasic() error {
	var errs []error
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		errs = append(errs, NewErrCodeInvalidField("signer", "%s", err))
	}

	if len(m.ChangeId) == 0 {
		errs = append(errs, NewErrCodeInvalidField("change_id", "change_id is required"))
	} else if err := ValidatePendingRoleChangeID(m.ChangeId); err != nil {
		errs = append(errs, NewErrCodeInvalidField("change_id", "%s", err))
	}

	errs = append(errs, validateReasonAndMemo(m.Reason, m.Memo, false)...)

	return errors.Join(errs...)
}

// ValidateBasic validates the MsgAssociateRegistryClass message.
func (m MsgAssociateRegistryClass) ValidateBasic() error {
	var errs []error
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		errs = append(errs, NewErrCodeInvalidField("signer", "%s", err))
	}

	if m.Key == nil {
		errs = append(errs, NewErrCodeInvalidField("key", "key is required"))
	} else if err := m.Key.Validate(); err != nil {
		errs = append(errs, NewErrCodeInvalidField("key", "%s", err))
	}

	if len(m.RegistryClassId) == 0 {
		errs = append(errs, NewErrCodeInvalidField("registry_class_id", "registry_class_id is required"))
	} else if err := ValidateRegistryClassID(m.RegistryClassId); err != nil {
		errs = append(errs, NewErrCodeInvalidField("registry_class_id", "%s", err))
	}

	errs = append(errs, validateReasonAndMemo(m.Reason, m.Memo, false)...)

	return errors.Join(errs...)
}

// ValidateBasic validates the MsgCreateRegistryClass message
func (m MsgCreateRegistryClass) ValidateBasic() error {
	var errs []error
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		errs = append(errs, NewErrCodeInvalidField("signer", "%s", err))
	}

	if _, err := sdk.AccAddressFromBech32(m.Maintainer); err != nil {
		errs = append(errs, NewErrCodeInvalidField("maintainer", "%s", err))
	}

	// The signer must be the maintainer being set.
	if m.Signer != m.Maintainer {
		errs = append(errs, NewErrCodeInvalidField("signer", "signer %q must match maintainer %q", m.Signer, m.Maintainer))
	}

	if err := ValidateRegistryClassID(m.RegistryClassId); err != nil {
		errs = append(errs, NewErrCodeInvalidField("registry_class_id", "%s", err))
	}

	if err := ValidateClassID(m.AssetClassId); err != nil {
		errs = append(errs, NewErrCodeInvalidField("asset_class_id", "%s", err))
	}

	errs = append(errs, validateRoleAuthorizations(m.RoleAuthorizations)...)
	errs = append(errs, validateReasonAndMemo(m.Reason, m.Memo, false)...)

	return errors.Join(errs...)
}

// ValidateBasic validates the MsgUpdateRegistryClassRoleAuthorization message
func (m MsgUpdateRegistryClassRoleAuthorization) ValidateBasic() error {
	var errs []error
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		errs = append(errs, NewErrCodeInvalidField("signer", "%s", err))
	}

	if err := ValidateRegistryClassID(m.RegistryClassId); err != nil {
		errs = append(errs, NewErrCodeInvalidField("registry_class_id", "%s", err))
	}

	errs = append(errs, validateRoleAuthorizations(m.RoleAuthorizations)...)
	errs = append(errs, validateReasonAndMemo(m.Reason, m.Memo, true)...)

	return errors.Join(errs...)
}

// ValidateBasic validates the MsgUpdateRegistryClassMaintainer message
func (m MsgUpdateRegistryClassMaintainer) ValidateBasic() error {
	var errs []error
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		errs = append(errs, NewErrCodeInvalidField("signer", "%s", err))
	}

	errs = append(errs, validateMaintainerUpdate(m.RegistryClassId, m.NewMaintainer)...)

	if strings.EqualFold(m.Signer, m.NewMaintainer) {
		errs = append(errs, NewErrCodeInvalidField("new_maintainer", "new_maintainer must differ from the signer"))
	}

	errs = append(errs, validateReasonAndMemo(m.Reason, m.Memo, true)...)

	return errors.Join(errs...)
}

// ValidateBasic validates the MsgGovUpdateRegistryClassMaintainer message
func (m MsgGovUpdateRegistryClassMaintainer) ValidateBasic() error {
	var errs []error
	if _, err := sdk.AccAddressFromBech32(m.Authority); err != nil {
		errs = append(errs, NewErrCodeInvalidField("authority", "%s", err))
	}

	errs = append(errs, validateMaintainerUpdate(m.RegistryClassId, m.NewMaintainer)...)
	errs = append(errs, validateReasonAndMemo(m.Reason, m.Memo, false)...)

	return errors.Join(errs...)
}

// validateMaintainerUpdate validates the fields shared by the maintainer update messages.
func validateMaintainerUpdate(registryClassID, newMaintainer string) []error {
	var errs []error
	if err := ValidateRegistryClassID(registryClassID); err != nil {
		errs = append(errs, NewErrCodeInvalidField("registry_class_id", "%s", err))
	}

	if _, err := sdk.AccAddressFromBech32(newMaintainer); err != nil {
		errs = append(errs, NewErrCodeInvalidField("new_maintainer", "%s", err))
	}

	return errs
}

// ValidateBasic validates the MsgUpdateParams message
func (m MsgUpdateParams) ValidateBasic() error {
	var errs []error
	if _, err := sdk.AccAddressFromBech32(m.Authority); err != nil {
		errs = append(errs, NewErrCodeInvalidField("authority", "%s", err))
	}

	if err := m.Params.Validate(); err != nil {
		errs = append(errs, NewErrCodeInvalidField("params", "%s", err))
	}

	errs = append(errs, validateReasonAndMemo(m.Reason, m.Memo, false)...)

	return errors.Join(errs...)
}

// ValidateBasic validates the MsgUnregisterNFT message
func (m MsgUnregisterNFT) ValidateBasic() error {
	var errs []error
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		errs = append(errs, NewErrCodeInvalidField("signer", "%s", err))
	}

	if err := m.Key.Validate(); err != nil {
		errs = append(errs, NewErrCodeInvalidField("key", "%s", err))
	}

	errs = append(errs, validateReasonAndMemo(m.Reason, m.Memo, false)...)

	return errors.Join(errs...)
}

// ValidateBasic validates the MsgRegistryBulkUpdate message
func (m MsgRegistryBulkUpdate) ValidateBasic() error {
	var errs []error
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		errs = append(errs, NewErrCodeInvalidField("signer", "%s", err))
	}

	if len(m.Entries) == 0 || len(m.Entries) > MaxRegistryBulkEntries {
		errs = append(errs, fmt.Errorf("entries cannot be empty or greater than %d", MaxRegistryBulkEntries))
	}

	for i, entry := range m.Entries {
		if err := entry.Validate(); err != nil {
			errs = append(errs, NewErrCodeInvalidField("entry", "%d: %s", i, err))
		}
		if len(entry.Roles) == 0 {
			errs = append(errs, NewErrCodeInvalidField("entry", "%d: roles cannot be empty", i))
		}
	}

	errs = append(errs, validateReasonAndMemo(m.Reason, m.Memo, false)...)

	return errors.Join(errs...)
}

// ValidateBasic validates the MsgBatchSetRoles message.
func (m MsgBatchSetRoles) ValidateBasic() error {
	var errs []error
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		errs = append(errs, NewErrCodeInvalidField("signer", "%s", err))
	}
	errs = append(errs, validateBatchRoleUpdateItems(m.Items)...)
	errs = append(errs, validateReasonAndMemo(m.Reason, m.Memo, false)...)
	return errors.Join(errs...)
}

// ValidateBasic validates the MsgBatchProposeRoleChange message.
func (m MsgBatchProposeRoleChange) ValidateBasic() error {
	var errs []error
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		errs = append(errs, NewErrCodeInvalidField("signer", "%s", err))
	}
	errs = append(errs, validateBatchRoleUpdateItems(m.Items)...)
	errs = append(errs, validateReasonAndMemo(m.Reason, m.Memo, false)...)
	return errors.Join(errs...)
}

// ValidateBasic validates the MsgBatchApproveRoleChange message.
func (m MsgBatchApproveRoleChange) ValidateBasic() error {
	var errs []error
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		errs = append(errs, NewErrCodeInvalidField("signer", "%s", err))
	}
	if len(m.ChangeIds) == 0 || len(m.ChangeIds) > MaxBatchRoleChangeItems {
		errs = append(errs, NewErrCodeInvalidField("change_ids", "must contain between 1 and %d items, got %d", MaxBatchRoleChangeItems, len(m.ChangeIds)))
	}
	seen := make(map[string]bool, len(m.ChangeIds))
	for i, id := range m.ChangeIds {
		if err := ValidatePendingRoleChangeID(id); err != nil {
			errs = append(errs, NewErrCodeInvalidField("change_ids", "%d: %s", i, err))
			continue
		}
		if seen[id] {
			errs = append(errs, NewErrCodeInvalidField("change_ids", "%d: duplicate change_id %q", i, id))
			continue
		}
		seen[id] = true
	}
	errs = append(errs, validateReasonAndMemo(m.Reason, m.Memo, false)...)
	return errors.Join(errs...)
}

func validateBatchRoleUpdateItems(items []BatchRoleUpdateItem) []error {
	if len(items) == 0 || len(items) > MaxBatchRoleChangeItems {
		return []error{NewErrCodeInvalidField("items", "must contain between 1 and %d items, got %d", MaxBatchRoleChangeItems, len(items))}
	}
	var errs []error
	seenKeys := make(map[string]bool, len(items))
	for i, item := range items {
		if item.Key == nil {
			errs = append(errs, NewErrCodeInvalidField("items", "%d: key is required", i))
		} else if err := item.Key.Validate(); err != nil {
			errs = append(errs, NewErrCodeInvalidField("items", "%d: key: %s", i, err))
		} else if keyStr := item.Key.String(); seenKeys[keyStr] {
			errs = append(errs, NewErrCodeInvalidField("items", "%d: duplicate key %q", i, keyStr))
		} else {
			seenKeys[keyStr] = true
		}
		for _, err := range validateRoleUpdates(item.RoleUpdates) {
			errs = append(errs, NewErrCodeInvalidField("items", "%d: %s", i, err))
		}
	}
	return errs
}

func validateAddresses(addrs []string) error {
	var errs []error
	// Validate addresses
	if len(addrs) == 0 {
		errs = append(errs, fmt.Errorf("addresses cannot be empty"))
	}
	seen := make(map[string]bool, len(addrs))
	for i, address := range addrs {
		k := strings.ToLower(address)
		if seen[k] {
			errs = append(errs, fmt.Errorf("duplicate address[%d]: %q", i, address))
			continue
		}
		seen[k] = true
		if _, err := sdk.AccAddressFromBech32(address); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// Validate validates the QueryGetRegistryRequest
func (m QueryGetRegistryRequest) Validate() error {
	var errs []error
	if err := m.Key.Validate(); err != nil {
		errs = append(errs, err)
	}

	return errors.Join(errs...)
}

// Validate validates the QueryGetRegistriesRequest
func (m QueryGetRegistriesRequest) Validate() error {
	// The AssetClassId is optional, and there's nothing to validate on it.
	// There's nothing to validate with the pagination either.
	return nil
}

// Validate validates the QueryHasRoleRequest
func (m QueryHasRoleRequest) Validate() error {
	var errs []error
	if err := m.Key.Validate(); err != nil {
		errs = append(errs, err)
	}

	if _, err := sdk.AccAddressFromBech32(m.Address); err != nil {
		errs = append(errs, err)
	}

	if err := m.Role.Validate(); err != nil {
		errs = append(errs, err)
	}

	return errors.Join(errs...)
}

// Validate validates the QueryPendingRoleChangeRequest
func (m QueryPendingRoleChangeRequest) Validate() error {
	if len(m.Id) == 0 {
		return NewErrCodeInvalidField("id", "id cannot be empty")
	}
	if err := ValidatePendingRoleChangeID(m.Id); err != nil {
		return NewErrCodeInvalidField("id", "%v", err)
	}
	return nil
}

// Validate validates the QueryPendingRoleChangesRequest
func (m QueryPendingRoleChangesRequest) Validate() error {
	// The key is optional; validate it only when provided.
	if m.Key != nil {
		return m.Key.Validate()
	}
	return nil
}

// Validate validates the QueryRegistryClassRequest
func (m QueryRegistryClassRequest) Validate() error {
	if len(m.RegistryClassId) == 0 {
		return NewErrCodeInvalidField("registry_class_id", "registry_class_id cannot be empty")
	}
	if err := ValidateRegistryClassID(m.RegistryClassId); err != nil {
		return NewErrCodeInvalidField("registry_class_id", "%v", err)
	}
	return nil
}

// Validate validates the QueryRegistryClassesRequest
func (m QueryRegistryClassesRequest) Validate() error {
	// There's nothing to validate; pagination is optional.
	return nil
}

// Validate validates the QueryValidateRoleChangeRequest. Beyond requiring a key and at least one
// role update, it applies the same role-update invariants as MsgSetRoles/MsgProposeRoleChange
// (known/specified roles, no duplicate roles, valid and non-duplicate addresses) and verifies that
// each approver is a valid bech32 address, so malformed requests fail fast with a precise error
// rather than surfacing as a confusing authorization or policy-evaluation failure later.
func (m QueryValidateRoleChangeRequest) Validate() error {
	var errs []error
	if m.Key == nil {
		errs = append(errs, NewErrCodeInvalidField("key", "key is required"))
	} else if err := m.Key.Validate(); err != nil {
		errs = append(errs, NewErrCodeInvalidField("key", "%s", err))
	}

	errs = append(errs, validateRoleUpdates(m.RoleUpdates)...)

	seenApprovers := make(map[string]bool, len(m.Approvers))
	for _, approver := range m.Approvers {
		if _, err := sdk.AccAddressFromBech32(approver); err != nil {
			errs = append(errs, NewErrCodeInvalidField("approvers", "invalid address: %s", err))
			continue
		}
		if seenApprovers[strings.ToLower(approver)] {
			errs = append(errs, NewErrCodeInvalidField("approvers", "duplicate address: %s", approver))
			continue
		}
		seenApprovers[strings.ToLower(approver)] = true
	}

	return errors.Join(errs...)
}

// ValidateStringLength checks several conditions in order:
//  1. length is not between the minimum and maximum length returns an ErrCodeInvalidField error.
//  2. contains whitespace returns an ErrCodeInvalidField error.
//  3. contains a null byte returns an ErrCodeInvalidField error.
//
// returns nil if all conditions are met.
func ValidateStringLength(str string, minLength int, maxLength int) error {
	var errs []error

	if len(str) > maxLength || len(str) < minLength {
		errs = append(errs, fmt.Errorf("must be between %d and %d characters", minLength, maxLength))
	}

	// cannot contain whitespace
	if len(str) != len(strings.TrimSpace(str)) {
		errs = append(errs, fmt.Errorf("cannot contain whitespace"))
	}

	// cannot contain a null byte
	if strings.Contains(str, "\x00") {
		errs = append(errs, fmt.Errorf("cannot contain a null byte"))
	}

	return errors.Join(errs...)
}
