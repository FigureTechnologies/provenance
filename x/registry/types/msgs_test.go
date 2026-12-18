package types_test

import (
	"strings"
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/provenance-io/provenance/testutil"
	"github.com/provenance-io/provenance/testutil/assertions"

	. "github.com/provenance-io/provenance/x/registry/types"
)

func TestAllMsgsGetSigners(t *testing.T) {
	msgMakers := []testutil.MsgMaker{
		func(signer string) sdk.Msg { return &MsgRegisterNFT{Signer: signer} },
		func(signer string) sdk.Msg { return &MsgUnregisterNFT{Signer: signer} },
		func(signer string) sdk.Msg { return &MsgRegistryBulkUpdate{Signer: signer} },
		func(signer string) sdk.Msg { return &MsgProposeRoleChange{Signer: signer} },
		func(signer string) sdk.Msg { return &MsgApproveRoleChange{Signer: signer} },
		func(signer string) sdk.Msg { return &MsgCancelRoleChange{Signer: signer} },
		func(signer string) sdk.Msg { return &MsgAssociateRegistryClass{Signer: signer} },
		func(signer string) sdk.Msg { return &MsgGrantRole{Signer: signer} },
		func(signer string) sdk.Msg { return &MsgRevokeRole{Signer: signer} },
		func(signer string) sdk.Msg { return &MsgSetRoles{Signer: signer} },
		func(signer string) sdk.Msg { return &MsgCreateRegistryClass{Signer: signer} },
		func(signer string) sdk.Msg { return &MsgUpdateRegistryClassRoleAuthorization{Signer: signer} },
		func(signer string) sdk.Msg { return &MsgUpdateRegistryClassMaintainer{Signer: signer} },
		func(signer string) sdk.Msg { return &MsgGovUpdateRegistryClassMaintainer{Authority: signer} },
		func(signer string) sdk.Msg { return &MsgUpdateParams{Authority: signer} },
		func(signer string) sdk.Msg { return &MsgBatchSetRoles{Signer: signer} },
		func(signer string) sdk.Msg { return &MsgBatchProposeRoleChange{Signer: signer} },
		func(signer string) sdk.Msg { return &MsgBatchApproveRoleChange{Signer: signer} },
	}
	msgMakersMulti := []testutil.MsgMakerMulti{}

	testutil.RunGetSignersTests(t, AllRequestMsgs, msgMakers, msgMakersMulti)
}

func TestMsgRegisterNFT_ValidateBasic(t *testing.T) {
	validAddr := sdk.AccAddress("reg_signer____________").String()
	validKey := &RegistryKey{AssetClassId: "aclass", NftId: "nft1"}
	validRoles := []RolesEntry{{Role: RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{validAddr}}}

	tests := []struct {
		name string
		msg  MsgRegisterNFT
		exp  string
	}{
		{name: "valid", msg: MsgRegisterNFT{Signer: validAddr, Key: validKey, Roles: validRoles}},
		{name: "empty signer", msg: MsgRegisterNFT{Signer: "", Key: validKey, Roles: validRoles}, exp: "invalid signer: empty address"},
		{name: "bad signer", msg: MsgRegisterNFT{Signer: "bad", Key: validKey, Roles: validRoles}, exp: "invalid signer: decoding bech32"},
		{name: "nil key", msg: MsgRegisterNFT{Signer: validAddr, Key: nil, Roles: validRoles}, exp: "invalid key: registry key cannot be nil"},
		{name: "invalid key", msg: MsgRegisterNFT{Signer: validAddr, Key: &RegistryKey{AssetClassId: "", NftId: "nft1"}, Roles: validRoles}, exp: "invalid key: asset class id: must be between"},
		{name: "role unspecified", msg: MsgRegisterNFT{Signer: validAddr, Key: validKey, Roles: []RolesEntry{{Role: RegistryRole_REGISTRY_ROLE_UNSPECIFIED, Addresses: []string{validAddr}}}}, exp: "invalid role: role: cannot be unspecified"},
		{name: "role empty addresses", msg: MsgRegisterNFT{Signer: validAddr, Key: validKey, Roles: []RolesEntry{{Role: RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{}}}}, exp: "invalid role: addresses cannot be empty"},
		{name: "role bad address", msg: MsgRegisterNFT{Signer: validAddr, Key: validKey, Roles: []RolesEntry{{Role: RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{"bad"}}}}, exp: "invalid role: address[0]: decoding bech32"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.msg.ValidateBasic()
			if tc.exp == "" {
				assertions.RequireErrorContents(t, err, nil)
			} else {
				assertions.RequireErrorContents(t, err, []string{tc.exp})
			}
		})
	}
}

func TestMsgGrantRole_ValidateBasic(t *testing.T) {
	validAddr := sdk.AccAddress("grant_signer___________").String()
	otherAddr := sdk.AccAddress("other_addr____________").String()
	validKey := &RegistryKey{AssetClassId: "aclass", NftId: "nft1"}

	tests := []struct {
		name string
		msg  MsgGrantRole
		exp  string
	}{
		{name: "valid", msg: MsgGrantRole{Signer: validAddr, Key: validKey, Role: RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{otherAddr}}},
		{name: "empty signer", msg: MsgGrantRole{Signer: "", Key: validKey, Role: RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{otherAddr}}, exp: "invalid signer: empty address"},
		{name: "bad signer", msg: MsgGrantRole{Signer: "bad", Key: validKey, Role: RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{otherAddr}}, exp: "invalid signer: decoding bech32"},
		{name: "nil key", msg: MsgGrantRole{Signer: validAddr, Key: nil, Role: RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{otherAddr}}, exp: "invalid key: registry key cannot be nil"},
		{name: "invalid role", msg: MsgGrantRole{Signer: validAddr, Key: validKey, Role: RegistryRole_REGISTRY_ROLE_UNSPECIFIED, Addresses: []string{otherAddr}}, exp: "invalid role: cannot be unspecified"},
		{name: "no addresses", msg: MsgGrantRole{Signer: validAddr, Key: validKey, Role: RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{}}, exp: "invalid addresses: addresses cannot be empty"},
		{name: "bad address", msg: MsgGrantRole{Signer: validAddr, Key: validKey, Role: RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{"bad"}}, exp: "invalid addresses: decoding bech32"},
		{name: "duplicate address", msg: MsgGrantRole{Signer: validAddr, Key: validKey, Role: RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{otherAddr, validAddr, otherAddr}}, exp: "invalid addresses: duplicate address[2]: \"" + otherAddr + "\""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.msg.ValidateBasic()
			if tc.exp == "" {
				assertions.RequireErrorContents(t, err, nil)
			} else {
				assertions.RequireErrorContents(t, err, []string{tc.exp})
			}
		})
	}
}

func TestMsgRevokeRole_ValidateBasic(t *testing.T) {
	validAddr := sdk.AccAddress("revoke_signer__________").String()
	otherAddr := sdk.AccAddress("other_addr2___________").String()
	validKey := &RegistryKey{AssetClassId: "aclass", NftId: "nft1"}

	tests := []struct {
		name string
		msg  MsgRevokeRole
		exp  string
	}{
		{name: "valid", msg: MsgRevokeRole{Signer: validAddr, Key: validKey, Role: RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{otherAddr}}},
		{name: "empty signer", msg: MsgRevokeRole{Signer: "", Key: validKey, Role: RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{otherAddr}}, exp: "invalid signer: empty address"},
		{name: "bad signer", msg: MsgRevokeRole{Signer: "bad", Key: validKey, Role: RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{otherAddr}}, exp: "invalid signer: decoding bech32"},
		{name: "nil key", msg: MsgRevokeRole{Signer: validAddr, Key: nil, Role: RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{otherAddr}}, exp: "invalid key: registry key cannot be nil"},
		{name: "invalid role", msg: MsgRevokeRole{Signer: validAddr, Key: validKey, Role: RegistryRole_REGISTRY_ROLE_UNSPECIFIED, Addresses: []string{otherAddr}}, exp: "invalid role: cannot be unspecified"},
		{name: "no addresses", msg: MsgRevokeRole{Signer: validAddr, Key: validKey, Role: RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{}}, exp: "invalid addresses: addresses cannot be empty"},
		{name: "bad address", msg: MsgRevokeRole{Signer: validAddr, Key: validKey, Role: RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{"bad"}}, exp: "invalid addresses: decoding bech32"},
		{name: "duplicate address", msg: MsgRevokeRole{Signer: validAddr, Key: validKey, Role: RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{otherAddr, validAddr, otherAddr}}, exp: "invalid addresses: duplicate address[2]: \"" + otherAddr + "\""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.msg.ValidateBasic()
			if tc.exp == "" {
				assertions.RequireErrorContents(t, err, nil)
			} else {
				assertions.RequireErrorContents(t, err, []string{tc.exp})
			}
		})
	}
}

func TestMsgSetRoles_ValidateBasic(t *testing.T) {
	validAddr := sdk.AccAddress("setroles_signer________").String()
	otherAddr := sdk.AccAddress("other_addr3___________").String()
	validKey := &RegistryKey{AssetClassId: "aclass", NftId: "nft1"}
	validUpdate := RoleUpdate{Role: RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{otherAddr}}

	tests := []struct {
		name string
		msg  MsgSetRoles
		exp  string
	}{
		{name: "valid", msg: MsgSetRoles{Signer: validAddr, Key: validKey, RoleUpdates: []RoleUpdate{validUpdate}}},
		{name: "valid clear role", msg: MsgSetRoles{Signer: validAddr, Key: validKey, RoleUpdates: []RoleUpdate{{Role: RegistryRole_REGISTRY_ROLE_CONTROLLER}}}},
		{name: "empty signer", msg: MsgSetRoles{Signer: "", Key: validKey, RoleUpdates: []RoleUpdate{validUpdate}}, exp: "invalid signer: empty address"},
		{name: "bad signer", msg: MsgSetRoles{Signer: "bad", Key: validKey, RoleUpdates: []RoleUpdate{validUpdate}}, exp: "invalid signer: decoding bech32"},
		{name: "nil key", msg: MsgSetRoles{Signer: validAddr, Key: nil, RoleUpdates: []RoleUpdate{validUpdate}}, exp: "invalid key: registry key cannot be nil"},
		{name: "no role_updates", msg: MsgSetRoles{Signer: validAddr, Key: validKey, RoleUpdates: []RoleUpdate{}}, exp: "invalid role_updates: at least one role update is required"},
		{name: "unspecified role", msg: MsgSetRoles{Signer: validAddr, Key: validKey, RoleUpdates: []RoleUpdate{{Role: RegistryRole_REGISTRY_ROLE_UNSPECIFIED}}}, exp: "invalid role_updates: 0: role cannot be unspecified"},
		{name: "unknown role enum", msg: MsgSetRoles{Signer: validAddr, Key: validKey, RoleUpdates: []RoleUpdate{{Role: RegistryRole(999), Addresses: []string{otherAddr}}}}, exp: "invalid role_updates: 0: role unknown registry_role enum value: 999"},
		{name: "duplicate role", msg: MsgSetRoles{Signer: validAddr, Key: validKey, RoleUpdates: []RoleUpdate{{Role: RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{otherAddr}}, {Role: RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{validAddr}}}}, exp: "invalid role_updates: 1: duplicate role CONTROLLER"},
		{name: "duplicate address in update", msg: MsgSetRoles{Signer: validAddr, Key: validKey, RoleUpdates: []RoleUpdate{{Role: RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{otherAddr, otherAddr}}}}, exp: "invalid role_updates: 0: duplicate address"},
		{name: "bad address in update", msg: MsgSetRoles{Signer: validAddr, Key: validKey, RoleUpdates: []RoleUpdate{{Role: RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{"bad"}}}}, exp: "invalid role_updates: 0: invalid address"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.msg.ValidateBasic()
			if tc.exp == "" {
				assertions.RequireErrorContents(t, err, nil)
			} else {
				assertions.RequireErrorContents(t, err, []string{tc.exp})
			}
		})
	}
}

func TestMsgProposeRoleChange_ValidateBasic(t *testing.T) {
	validAddr := sdk.AccAddress("propose_signer_________").String()
	otherAddr := sdk.AccAddress("propose_target_________").String()
	validKey := &RegistryKey{AssetClassId: "aclass", NftId: "nft1"}
	validUpdate := RoleUpdate{Role: RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{otherAddr}}

	tests := []struct {
		name string
		msg  MsgProposeRoleChange
		exp  string
	}{
		{name: "valid", msg: MsgProposeRoleChange{Signer: validAddr, Key: validKey, RoleUpdates: []RoleUpdate{validUpdate}}},
		{name: "valid clear role", msg: MsgProposeRoleChange{Signer: validAddr, Key: validKey, RoleUpdates: []RoleUpdate{{Role: RegistryRole_REGISTRY_ROLE_CONTROLLER}}}},
		{name: "empty signer", msg: MsgProposeRoleChange{Signer: "", Key: validKey, RoleUpdates: []RoleUpdate{validUpdate}}, exp: "invalid signer: empty address"},
		{name: "bad signer", msg: MsgProposeRoleChange{Signer: "bad", Key: validKey, RoleUpdates: []RoleUpdate{validUpdate}}, exp: "invalid signer: decoding bech32"},
		{name: "nil key", msg: MsgProposeRoleChange{Signer: validAddr, Key: nil, RoleUpdates: []RoleUpdate{validUpdate}}, exp: "invalid key: registry key cannot be nil"},
		{name: "no role_updates", msg: MsgProposeRoleChange{Signer: validAddr, Key: validKey, RoleUpdates: []RoleUpdate{}}, exp: "invalid role_updates: at least one role update is required"},
		{name: "unspecified role", msg: MsgProposeRoleChange{Signer: validAddr, Key: validKey, RoleUpdates: []RoleUpdate{{Role: RegistryRole_REGISTRY_ROLE_UNSPECIFIED}}}, exp: "invalid role_updates: 0: role cannot be unspecified"},
		{name: "unknown role enum", msg: MsgProposeRoleChange{Signer: validAddr, Key: validKey, RoleUpdates: []RoleUpdate{{Role: RegistryRole(999), Addresses: []string{otherAddr}}}}, exp: "invalid role_updates: 0: role unknown registry_role enum value: 999"},
		{name: "duplicate role", msg: MsgProposeRoleChange{Signer: validAddr, Key: validKey, RoleUpdates: []RoleUpdate{{Role: RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{otherAddr}}, {Role: RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{validAddr}}}}, exp: "invalid role_updates: 1: duplicate role CONTROLLER"},
		{name: "duplicate address in update", msg: MsgProposeRoleChange{Signer: validAddr, Key: validKey, RoleUpdates: []RoleUpdate{{Role: RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{otherAddr, otherAddr}}}}, exp: "invalid role_updates: 0: duplicate address"},
		{name: "bad address in update", msg: MsgProposeRoleChange{Signer: validAddr, Key: validKey, RoleUpdates: []RoleUpdate{{Role: RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{"bad"}}}}, exp: "invalid role_updates: 0: invalid address"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.msg.ValidateBasic()
			if tc.exp == "" {
				assertions.RequireErrorContents(t, err, nil)
			} else {
				assertions.RequireErrorContents(t, err, []string{tc.exp})
			}
		})
	}
}

func TestMsgApproveRoleChange_ValidateBasic(t *testing.T) {
	validAddr := sdk.AccAddress("approve_signer_________").String()

	tests := []struct {
		name string
		msg  MsgApproveRoleChange
		exp  string
	}{
		{name: "valid", msg: MsgApproveRoleChange{Signer: validAddr, ChangeId: "abc123"}},
		{name: "empty signer", msg: MsgApproveRoleChange{Signer: "", ChangeId: "abc123"}, exp: "invalid signer: empty address"},
		{name: "bad signer", msg: MsgApproveRoleChange{Signer: "bad", ChangeId: "abc123"}, exp: "invalid signer: decoding bech32"},
		{name: "empty change_id", msg: MsgApproveRoleChange{Signer: validAddr, ChangeId: ""}, exp: "invalid change_id: change_id is required"},
		{name: "max length change_id", msg: MsgApproveRoleChange{Signer: validAddr, ChangeId: strings.Repeat("a", MaxLenPendingRoleChangeID)}},
		{name: "change_id too long", msg: MsgApproveRoleChange{Signer: validAddr, ChangeId: strings.Repeat("a", MaxLenPendingRoleChangeID+1)}, exp: "invalid change_id: must be between 1 and 64 characters"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.msg.ValidateBasic()
			if tc.exp == "" {
				assertions.RequireErrorContents(t, err, nil)
			} else {
				assertions.RequireErrorContents(t, err, []string{tc.exp})
			}
		})
	}
}

func TestMsgCancelRoleChange_ValidateBasic(t *testing.T) {
	validAddr := sdk.AccAddress("cancel_signer__________").String()

	tests := []struct {
		name string
		msg  MsgCancelRoleChange
		exp  string
	}{
		{name: "valid", msg: MsgCancelRoleChange{Signer: validAddr, ChangeId: "abc123"}},
		{name: "bad signer", msg: MsgCancelRoleChange{Signer: "bad", ChangeId: "abc123"}, exp: "invalid signer: decoding bech32"},
		{name: "empty change_id", msg: MsgCancelRoleChange{Signer: validAddr, ChangeId: ""}, exp: "invalid change_id: change_id is required"},
		{name: "max length change_id", msg: MsgCancelRoleChange{Signer: validAddr, ChangeId: strings.Repeat("a", MaxLenPendingRoleChangeID)}},
		{name: "change_id too long", msg: MsgCancelRoleChange{Signer: validAddr, ChangeId: strings.Repeat("a", MaxLenPendingRoleChangeID+1)}, exp: "invalid change_id: must be between 1 and 64 characters"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.msg.ValidateBasic()
			if tc.exp == "" {
				assertions.RequireErrorContents(t, err, nil)
			} else {
				assertions.RequireErrorContents(t, err, []string{tc.exp})
			}
		})
	}
}

func TestMsgAssociateRegistryClass_ValidateBasic(t *testing.T) {
	validAddr := sdk.AccAddress("assoc_signer___________").String()
	validKey := &RegistryKey{AssetClassId: "aclass", NftId: "nft1"}

	tests := []struct {
		name string
		msg  MsgAssociateRegistryClass
		exp  string
	}{
		{name: "valid", msg: MsgAssociateRegistryClass{Signer: validAddr, Key: validKey, RegistryClassId: "rclass"}},
		{name: "bad signer", msg: MsgAssociateRegistryClass{Signer: "bad", Key: validKey, RegistryClassId: "rclass"}, exp: "invalid signer: decoding bech32"},
		{name: "nil key", msg: MsgAssociateRegistryClass{Signer: validAddr, RegistryClassId: "rclass"}, exp: "invalid key: key is required"},
		{name: "invalid key", msg: MsgAssociateRegistryClass{Signer: validAddr, Key: &RegistryKey{AssetClassId: "aclass"}, RegistryClassId: "rclass"}, exp: "invalid key: nft id"},
		{name: "empty registry_class_id", msg: MsgAssociateRegistryClass{Signer: validAddr, Key: validKey}, exp: "invalid registry_class_id: registry_class_id is required"},
		{name: "max length registry_class_id", msg: MsgAssociateRegistryClass{Signer: validAddr, Key: validKey, RegistryClassId: strings.Repeat("r", MaxLenRegistryClassID)}},
		{name: "registry_class_id too long", msg: MsgAssociateRegistryClass{Signer: validAddr, Key: validKey, RegistryClassId: strings.Repeat("r", MaxLenRegistryClassID+1)}, exp: "invalid registry_class_id: must be between 1 and 128 characters"},
		{name: "registry_class_id with invalid characters", msg: MsgAssociateRegistryClass{Signer: validAddr, Key: validKey, RegistryClassId: "r_class"}, exp: "invalid registry_class_id: \"r_class\" must only contain alphanumeric"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.msg.ValidateBasic()
			if tc.exp == "" {
				assertions.RequireErrorContents(t, err, nil)
			} else {
				assertions.RequireErrorContents(t, err, []string{tc.exp})
			}
		})
	}
}

func TestMsgUpdateRegistryClassMaintainer_ValidateBasic(t *testing.T) {
	current := sdk.AccAddress("current_maintainer__").String()
	newMaintainer := sdk.AccAddress("new_maintainer______").String()

	tests := []struct {
		name string
		msg  MsgUpdateRegistryClassMaintainer
		exp  string
	}{
		{name: "valid", msg: MsgUpdateRegistryClassMaintainer{Signer: current, RegistryClassId: "rclass", NewMaintainer: newMaintainer, Reason: "key-rotation"}},
		{name: "blank reason", msg: MsgUpdateRegistryClassMaintainer{Signer: current, RegistryClassId: "rclass", NewMaintainer: newMaintainer, Reason: "   "}, exp: "invalid reason: reason is required"},
		{name: "bad signer", msg: MsgUpdateRegistryClassMaintainer{Signer: "bad", RegistryClassId: "rclass", NewMaintainer: newMaintainer}, exp: "invalid signer: decoding bech32"},
		{name: "empty registry_class_id", msg: MsgUpdateRegistryClassMaintainer{Signer: current, NewMaintainer: newMaintainer}, exp: "invalid registry_class_id: must be between 1 and 128 characters"},
		{name: "registry_class_id with invalid characters", msg: MsgUpdateRegistryClassMaintainer{Signer: current, RegistryClassId: "r_class", NewMaintainer: newMaintainer}, exp: "invalid registry_class_id: \"r_class\" must only contain alphanumeric"},
		{name: "empty new_maintainer", msg: MsgUpdateRegistryClassMaintainer{Signer: current, RegistryClassId: "rclass"}, exp: "invalid new_maintainer: empty address string is not allowed"},
		{name: "bad new_maintainer", msg: MsgUpdateRegistryClassMaintainer{Signer: current, RegistryClassId: "rclass", NewMaintainer: "bad"}, exp: "invalid new_maintainer: decoding bech32"},
		{name: "new_maintainer is the signer", msg: MsgUpdateRegistryClassMaintainer{Signer: current, RegistryClassId: "rclass", NewMaintainer: current}, exp: "invalid new_maintainer: new_maintainer must differ from the signer"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.msg.ValidateBasic()
			if tc.exp == "" {
				assertions.RequireErrorContents(t, err, nil)
			} else {
				assertions.RequireErrorContents(t, err, []string{tc.exp})
			}
		})
	}
}

func TestMsgGovUpdateRegistryClassMaintainer_ValidateBasic(t *testing.T) {
	authority := sdk.AccAddress("authority___________").String()
	newMaintainer := sdk.AccAddress("new_maintainer______").String()

	tests := []struct {
		name string
		msg  MsgGovUpdateRegistryClassMaintainer
		exp  string
	}{
		{name: "valid", msg: MsgGovUpdateRegistryClassMaintainer{Authority: authority, RegistryClassId: "rclass", NewMaintainer: newMaintainer}},
		{name: "bad authority", msg: MsgGovUpdateRegistryClassMaintainer{Authority: "bad", RegistryClassId: "rclass", NewMaintainer: newMaintainer}, exp: "invalid authority: decoding bech32"},
		{name: "empty registry_class_id", msg: MsgGovUpdateRegistryClassMaintainer{Authority: authority, NewMaintainer: newMaintainer}, exp: "invalid registry_class_id: must be between 1 and 128 characters"},
		{name: "bad new_maintainer", msg: MsgGovUpdateRegistryClassMaintainer{Authority: authority, RegistryClassId: "rclass", NewMaintainer: "bad"}, exp: "invalid new_maintainer: decoding bech32"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.msg.ValidateBasic()
			if tc.exp == "" {
				assertions.RequireErrorContents(t, err, nil)
			} else {
				assertions.RequireErrorContents(t, err, []string{tc.exp})
			}
		})
	}
}

func TestQueryPendingRoleChangeRequest_Validate(t *testing.T) {
	tests := []struct {
		name string
		req  QueryPendingRoleChangeRequest
		exp  string
	}{
		{name: "valid", req: QueryPendingRoleChangeRequest{Id: "abc123"}},
		{name: "empty id", req: QueryPendingRoleChangeRequest{}, exp: "invalid id: id cannot be empty"},
		{name: "id too long", req: QueryPendingRoleChangeRequest{Id: strings.Repeat("a", MaxLenPendingRoleChangeID+1)}, exp: "invalid id: must be between 1 and 64 characters"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.req.Validate()
			if tc.exp == "" {
				assertions.RequireErrorContents(t, err, nil)
			} else {
				assertions.RequireErrorContents(t, err, []string{tc.exp})
			}
		})
	}
}

func TestMsgUnregisterNFT_ValidateBasic(t *testing.T) {
	validAddr := sdk.AccAddress("unreg_signer___________").String()
	validKey := &RegistryKey{AssetClassId: "aclass", NftId: "nft1"}

	tests := []struct {
		name string
		msg  MsgUnregisterNFT
		exp  string
	}{
		{name: "valid", msg: MsgUnregisterNFT{Signer: validAddr, Key: validKey}},
		{name: "empty signer", msg: MsgUnregisterNFT{Signer: "", Key: validKey}, exp: "invalid signer: empty address"},
		{name: "bad signer", msg: MsgUnregisterNFT{Signer: "bad", Key: validKey}, exp: "invalid signer: decoding bech32"},
		{name: "nil key", msg: MsgUnregisterNFT{Signer: validAddr, Key: nil}, exp: "invalid key: registry key cannot be nil"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.msg.ValidateBasic()
			if tc.exp == "" {
				assertions.RequireErrorContents(t, err, nil)
			} else {
				assertions.RequireErrorContents(t, err, []string{tc.exp})
			}
		})
	}
}

func TestMsgRegistryBulkUpdate_ValidateBasic(t *testing.T) {
	validAddr := sdk.AccAddress("bulk_signer____________").String()
	entry := RegistryEntry{Key: &RegistryKey{AssetClassId: "aclass", NftId: "nft1"}, Roles: []RolesEntry{{Role: RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{validAddr}}}}

	// Build over-max entries
	over := make([]RegistryEntry, MaxRegistryBulkEntries+1)
	for i := range over {
		over[i] = entry
	}

	tests := []struct {
		name string
		msg  MsgRegistryBulkUpdate
		exp  string
	}{
		{name: "valid", msg: MsgRegistryBulkUpdate{Signer: validAddr, Entries: []RegistryEntry{entry}}},
		{name: "empty signer", msg: MsgRegistryBulkUpdate{Signer: "", Entries: []RegistryEntry{entry}}, exp: "invalid signer: empty address"},
		{name: "bad signer", msg: MsgRegistryBulkUpdate{Signer: "bad", Entries: []RegistryEntry{entry}}, exp: "invalid signer: decoding bech32"},
		{name: "no entries", msg: MsgRegistryBulkUpdate{Signer: validAddr, Entries: []RegistryEntry{}}, exp: "entries cannot be empty"},
		{name: "too many entries", msg: MsgRegistryBulkUpdate{Signer: validAddr, Entries: over}, exp: "entries cannot be empty or greater than"},
		{name: "invalid entry", msg: MsgRegistryBulkUpdate{Signer: validAddr, Entries: []RegistryEntry{{Key: nil}}}, exp: "invalid entry: 0: key: registry key cannot be nil"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.msg.ValidateBasic()
			if tc.exp == "" {
				assertions.RequireErrorContents(t, err, nil)
			} else {
				assertions.RequireErrorContents(t, err, []string{tc.exp})
			}
		})
	}
}

func TestQueryValidateRoleChangeRequest_Validate(t *testing.T) {
	validAddr := sdk.AccAddress("vrc_approver___________").String()
	otherAddr := sdk.AccAddress("vrc_other_addr_________").String()
	validKey := &RegistryKey{AssetClassId: "aclass", NftId: "nft1"}
	validUpdate := RoleUpdate{Role: RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{otherAddr}}

	tests := []struct {
		name string
		req  QueryValidateRoleChangeRequest
		exp  string
	}{
		{name: "valid", req: QueryValidateRoleChangeRequest{Key: validKey, RoleUpdates: []RoleUpdate{validUpdate}, Approvers: []string{validAddr}}},
		{name: "valid no approvers", req: QueryValidateRoleChangeRequest{Key: validKey, RoleUpdates: []RoleUpdate{validUpdate}}},
		{name: "nil key", req: QueryValidateRoleChangeRequest{Key: nil, RoleUpdates: []RoleUpdate{validUpdate}}, exp: "invalid key: key is required"},
		{name: "no role_updates", req: QueryValidateRoleChangeRequest{Key: validKey, RoleUpdates: []RoleUpdate{}}, exp: "invalid role_updates: at least one role update is required"},
		{name: "unspecified role", req: QueryValidateRoleChangeRequest{Key: validKey, RoleUpdates: []RoleUpdate{{Role: RegistryRole_REGISTRY_ROLE_UNSPECIFIED}}}, exp: "invalid role_updates: 0: role cannot be unspecified"},
		{name: "duplicate role", req: QueryValidateRoleChangeRequest{Key: validKey, RoleUpdates: []RoleUpdate{{Role: RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{otherAddr}}, {Role: RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{validAddr}}}}, exp: "invalid role_updates: 1: duplicate role CONTROLLER"},
		{name: "bad address in update", req: QueryValidateRoleChangeRequest{Key: validKey, RoleUpdates: []RoleUpdate{{Role: RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{"bad"}}}}, exp: "invalid role_updates: 0: invalid address"},
		{name: "bad approver", req: QueryValidateRoleChangeRequest{Key: validKey, RoleUpdates: []RoleUpdate{validUpdate}, Approvers: []string{"bad"}}, exp: "invalid approvers: invalid address"},
		{name: "duplicate approver", req: QueryValidateRoleChangeRequest{Key: validKey, RoleUpdates: []RoleUpdate{validUpdate}, Approvers: []string{validAddr, validAddr}}, exp: "invalid approvers: duplicate address"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.req.Validate()
			if tc.exp == "" {
				assertions.RequireErrorContents(t, err, nil)
			} else {
				assertions.RequireErrorContents(t, err, []string{tc.exp})
			}
		})
	}
}

func TestValidatePendingRoleChangeID_GeneratedID(t *testing.T) {
	key := &RegistryKey{AssetClassId: strings.Repeat("c", MaxLenAssetClassID), NftId: strings.Repeat("n", MaxLenNFTID)}
	updates := []RoleUpdate{{Role: RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{sdk.AccAddress("controller__________").String()}}}
	id := NewPendingRoleChangeID(key, updates)
	if len(id) != MaxLenPendingRoleChangeID {
		t.Fatalf("generated id length = %d, expected %d", len(id), MaxLenPendingRoleChangeID)
	}
	assertions.RequireErrorContents(t, ValidatePendingRoleChangeID(id), nil)
}

func TestValidateReasonAndMemo(t *testing.T) {
	assertions.RequireErrorContents(t, ValidateReason(""), nil)
	assertions.RequireErrorContents(t, ValidateReason("foreclosure:NOD-123"), nil)
	assertions.RequireErrorContents(t, ValidateReason("sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"), nil)
	assertions.RequireErrorContents(t, ValidateReason(strings.Repeat("a", MaxLenReason)), nil)
	assertions.RequireErrorContents(t, ValidateReason(strings.Repeat("a", MaxLenReason+1)), []string{"cannot exceed 512 bytes"})
	assertions.RequireErrorContents(t, ValidateReason("bad\x00reason"), []string{"null byte"})

	assertions.RequireErrorContents(t, ValidateRequiredReason(""), []string{"reason is required"})
	assertions.RequireErrorContents(t, ValidateRequiredReason("   \t\n "), []string{"reason is required"})
	assertions.RequireErrorContents(t, ValidateRequiredReason("ok"), nil)

	assertions.RequireErrorContents(t, ValidateMemo(""), nil)
	assertions.RequireErrorContents(t, ValidateMemo("settlement-tx:0x1234"), nil)
	assertions.RequireErrorContents(t, ValidateMemo(strings.Repeat("m", MaxLenMemo)), nil)
	assertions.RequireErrorContents(t, ValidateMemo(strings.Repeat("m", MaxLenMemo+1)), []string{"cannot exceed 256 bytes"})
	assertions.RequireErrorContents(t, ValidateMemo("bad\x00memo"), []string{"null byte"})
}

func TestBatchMsgs_ValidateBasic(t *testing.T) {
	signer := sdk.AccAddress("batch_signer________").String()
	addr := sdk.AccAddress("batch_holder________").String()
	key1 := &RegistryKey{AssetClassId: "class1", NftId: "nft1"}
	key2 := &RegistryKey{AssetClassId: "class1", NftId: "nft2"}
	item1 := BatchRoleUpdateItem{Key: key1, RoleUpdates: []RoleUpdate{{Role: RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{addr}}}}
	item2 := BatchRoleUpdateItem{Key: key2, RoleUpdates: []RoleUpdate{{Role: RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{addr}}}}
	id1 := NewPendingRoleChangeID(key1, item1.RoleUpdates)
	id2 := NewPendingRoleChangeID(key2, item2.RoleUpdates)

	assertions.RequireErrorContents(t, (MsgBatchSetRoles{Signer: signer, Items: []BatchRoleUpdateItem{item1, item2}}).ValidateBasic(), nil)
	assertions.RequireErrorContents(t, (MsgBatchSetRoles{Signer: signer}).ValidateBasic(), []string{"must contain between 1 and 100 items"})
	assertions.RequireErrorContents(t, (MsgBatchSetRoles{Signer: signer, Items: []BatchRoleUpdateItem{item1, item1}}).ValidateBasic(), []string{"duplicate key"})

	assertions.RequireErrorContents(t, (MsgBatchProposeRoleChange{Signer: signer, Items: []BatchRoleUpdateItem{item1, item2}}).ValidateBasic(), nil)
	assertions.RequireErrorContents(t, (MsgBatchProposeRoleChange{Signer: signer, Items: make([]BatchRoleUpdateItem, MaxBatchRoleChangeItems+1)}).ValidateBasic(), []string{"must contain between 1 and 100 items"})

	assertions.RequireErrorContents(t, (MsgBatchApproveRoleChange{Signer: signer, ChangeIds: []string{id1, id2}}).ValidateBasic(), nil)
	assertions.RequireErrorContents(t, (MsgBatchApproveRoleChange{Signer: signer}).ValidateBasic(), []string{"must contain between 1 and 100 items"})
	assertions.RequireErrorContents(t, (MsgBatchApproveRoleChange{Signer: signer, ChangeIds: []string{id1, id1}}).ValidateBasic(), []string{"duplicate change_id"})
}
