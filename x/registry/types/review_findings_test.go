package types_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/provenance-io/provenance/x/registry/types"
)

func registryRoleSelector(role types.RegistryRole, assignment types.Assignment) *types.RoleAssignment {
	return &types.RoleAssignment{
		RoleSelector: &types.RoleAssignment_RegistryRole{RegistryRole: role},
		Assignment:   assignment,
	}
}

func priorityRoleSelector(assignment types.Assignment, entries ...*types.RolePriorityEntry) *types.RoleAssignment {
	return &types.RoleAssignment{
		RoleSelector: &types.RoleAssignment_RolePriority{RolePriority: &types.RolePriority{Entries: entries}},
		Assignment:   assignment,
	}
}

func priorityEntry(role types.RegistryRole) *types.RolePriorityEntry {
	return &types.RolePriorityEntry{Role: &types.RolePriorityEntry_RegistryRole{RegistryRole: role}}
}

// classWithServicerSelector returns a valid registry class whose SERVICER policy requires the given
// role selector.
func classWithServicerSelector(ra *types.RoleAssignment) *types.RegistryClass {
	class := validRegistryClass()
	class.RoleAuthorizations[0].Authorizations[0].Signatures[0].Roles = []*types.RoleAssignment{ra}
	return class
}

func TestRegistryClass_Validate_NewAssignmentRole(t *testing.T) {
	servicer := types.RegistryRole_REGISTRY_ROLE_SERVICER
	controller := types.RegistryRole_REGISTRY_ROLE_CONTROLLER

	tests := []struct {
		name   string
		ra     *types.RoleAssignment
		expErr string
	}{
		{name: "NEW for the policy's role", ra: registryRoleSelector(servicer, types.Assignment_ASSIGNMENT_NEW)},
		{name: "NEW_ALL for the policy's role", ra: registryRoleSelector(servicer, types.Assignment_ASSIGNMENT_NEW_ALL)},
		{name: "CURRENT for another role", ra: registryRoleSelector(controller, types.Assignment_ASSIGNMENT_CURRENT)},
		{
			name:   "NEW for another role",
			ra:     registryRoleSelector(controller, types.Assignment_ASSIGNMENT_NEW),
			expErr: "registry_role CONTROLLER cannot be used with ASSIGNMENT_NEW in the policy for SERVICER",
		},
		{
			name:   "NEW_ANY for another role",
			ra:     registryRoleSelector(controller, types.Assignment_ASSIGNMENT_NEW_ANY),
			expErr: "registry_role CONTROLLER cannot be used with ASSIGNMENT_NEW_ANY in the policy for SERVICER",
		},
		{
			name: "NEW priority chain of the policy's role",
			ra:   priorityRoleSelector(types.Assignment_ASSIGNMENT_NEW, priorityEntry(servicer)),
		},
		{
			name:   "NEW priority chain with another role",
			ra:     priorityRoleSelector(types.Assignment_ASSIGNMENT_NEW, priorityEntry(servicer), priorityEntry(controller)),
			expErr: "role_priority entry 1: registry_role CONTROLLER cannot be used with ASSIGNMENT_NEW in the policy for SERVICER",
		},
		{
			name: "CURRENT priority chain with another role",
			ra:   priorityRoleSelector(types.Assignment_ASSIGNMENT_CURRENT, priorityEntry(controller), priorityEntry(servicer)),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := classWithServicerSelector(tc.ra).Validate()
			if tc.expErr == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tc.expErr)
			}
		})
	}

	t.Run("UNSPECIFIED assignment with another role reports only assignment error", func(t *testing.T) {
		for _, ra := range []*types.RoleAssignment{
			registryRoleSelector(controller, types.Assignment_ASSIGNMENT_UNSPECIFIED),
			priorityRoleSelector(types.Assignment_ASSIGNMENT_UNSPECIFIED, priorityEntry(controller)),
		} {
			err := classWithServicerSelector(ra).Validate()
			require.ErrorContains(t, err, "assignment cannot be unspecified")
			require.NotContains(t, err.Error(), "resolves the addresses being assigned")
		}
	})
}

func TestRegistryClass_Validate_NilRolePriorityEntry(t *testing.T) {
	class := classWithServicerSelector(priorityRoleSelector(types.Assignment_ASSIGNMENT_CURRENT,
		priorityEntry(types.RegistryRole_REGISTRY_ROLE_CONTROLLER), nil))

	var err error
	require.NotPanics(t, func() { err = class.Validate() })
	require.ErrorContains(t, err, "role_priority entry 1: a role (registry_role or nft_role) must be set")

	require.NotPanics(t, func() {
		types.SingleAddressRoles(types.RoleAuthorizationMapFrom(class.RoleAuthorizations))
	})
}

func TestRegistryEntry_Validate_Roles(t *testing.T) {
	addr1 := sdk.AccAddress("entry_addr_1________").String()
	addr2 := sdk.AccAddress("entry_addr_2________").String()
	key := &types.RegistryKey{AssetClassId: "class1", NftId: "nft1"}
	controller := types.RegistryRole_REGISTRY_ROLE_CONTROLLER

	tests := []struct {
		name   string
		roles  []types.RolesEntry
		expErr string
	}{
		{name: "no roles"},
		{
			name: "duplicate role",
			roles: []types.RolesEntry{
				{Role: controller, Addresses: []string{addr1}},
				{Role: controller, Addresses: []string{addr2}},
			},
			expErr: "roles[1]: duplicate role CONTROLLER",
		},
		{
			name:   "same address in upper and lower case",
			roles:  []types.RolesEntry{{Role: controller, Addresses: []string{addr1, strings.ToUpper(addr1)}}},
			expErr: "duplicate address[1]",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			entry := types.RegistryEntry{Key: key, Roles: tc.roles}
			msg := types.MsgRegisterNFT{Signer: addr1, Key: key, Roles: tc.roles}
			if tc.expErr == "" {
				require.NoError(t, entry.Validate(), "RegistryEntry.Validate")
				require.NoError(t, msg.ValidateBasic(), "MsgRegisterNFT.ValidateBasic")
				return
			}
			require.ErrorContains(t, entry.Validate(), tc.expErr, "RegistryEntry.Validate")
			require.ErrorContains(t, msg.ValidateBasic(), tc.expErr, "MsgRegisterNFT.ValidateBasic")
		})
	}
}

func TestMsgRegistryBulkUpdate_ValidateBasic_EmptyRoles(t *testing.T) {
	msg := types.MsgRegistryBulkUpdate{
		Signer:  sdk.AccAddress("bulk_signer_________").String(),
		Entries: []types.RegistryEntry{{Key: &types.RegistryKey{AssetClassId: "class1", NftId: "nft1"}}},
	}
	require.ErrorContains(t, msg.ValidateBasic(), "invalid entry: 0: roles cannot be empty")
}

func TestGenesisState_Validate_DuplicateEntries(t *testing.T) {
	entry := types.RegistryEntry{Key: &types.RegistryKey{AssetClassId: "class1", NftId: "nft1"}}
	genesis := types.GenesisState{Entries: []types.RegistryEntry{entry, entry}}
	require.ErrorContains(t, genesis.Validate(), "duplicate registry entry")
}

func TestDuplicateAddressChecksIgnoreCase(t *testing.T) {
	addr := sdk.AccAddress("case_addr___________").String()
	upper := strings.ToUpper(addr)
	key := &types.RegistryKey{AssetClassId: "class1", NftId: "nft1"}
	updates := []types.RoleUpdate{{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{addr, upper}}}

	setRoles := types.MsgSetRoles{Signer: addr, Key: key, RoleUpdates: updates}
	require.ErrorContains(t, setRoles.ValidateBasic(), "duplicate address")

	query := types.QueryValidateRoleChangeRequest{Key: key, RoleUpdates: []types.RoleUpdate{
		{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{addr}},
	}, Approvers: []string{addr, upper}}
	require.ErrorContains(t, query.Validate(), "duplicate")

	change := types.PendingRoleChange{Key: key, Proposer: addr, Approvals: []string{addr, upper}, RoleUpdates: []types.RoleUpdate{
		{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{addr}},
	}}
	change.Id = types.NewPendingRoleChangeID(key, change.RoleUpdates)
	require.ErrorContains(t, change.Validate(), "duplicate")

	updateMaintainer := types.MsgUpdateRegistryClassMaintainer{
		Signer:          addr,
		RegistryClassId: "class-1",
		NewMaintainer:   upper,
	}
	require.ErrorContains(t, updateMaintainer.ValidateBasic(), "new_maintainer must differ from the signer")
}
