package types

import (
	sdk "github.com/cosmos/cosmos-sdk/types"

	flatfeestypes "github.com/provenance-io/provenance/x/flatfees/types"
)

// DefaultMsgFees returns the default flat-fee schedule (in musd, where 1musd = $0.001) for
// registry module messages. The app gives these to the x/flatfees keeper, which uses them for any of
// these messages that has no fee in state. Amounts can be adjusted through governance via x/flatfees.
//
// Note: MsgBatchSetRoles, MsgBatchProposeRoleChange, and MsgBatchApproveRoleChange charge their
// own outer fee once, and consume an additional MsgSetRoles / MsgProposeRoleChange /
// MsgApproveRoleChange fee for each extra item in the batch via antewrapper.ConsumeMsg.
func DefaultMsgFees() []*flatfeestypes.MsgFee {
	musd := func(amount int64) sdk.Coin {
		return sdk.NewInt64Coin(flatfeestypes.DefaultFeeDefinitionDenom, amount)
	}
	return []*flatfeestypes.MsgFee{
		flatfeestypes.NewMsgFee(sdk.MsgTypeURL((*MsgAssociateRegistryClass)(nil)), musd(1)),
		flatfeestypes.NewMsgFee(sdk.MsgTypeURL((*MsgGrantRole)(nil)), musd(5)),
		flatfeestypes.NewMsgFee(sdk.MsgTypeURL((*MsgRevokeRole)(nil)), musd(5)),
		flatfeestypes.NewMsgFee(sdk.MsgTypeURL((*MsgSetRoles)(nil)), musd(5)),
		flatfeestypes.NewMsgFee(sdk.MsgTypeURL((*MsgProposeRoleChange)(nil)), musd(5)),
		flatfeestypes.NewMsgFee(sdk.MsgTypeURL((*MsgApproveRoleChange)(nil)), musd(2)),
		flatfeestypes.NewMsgFee(sdk.MsgTypeURL((*MsgCancelRoleChange)(nil)), musd(2)),
		flatfeestypes.NewMsgFee(sdk.MsgTypeURL((*MsgBatchSetRoles)(nil)), musd(5)),
		flatfeestypes.NewMsgFee(sdk.MsgTypeURL((*MsgBatchProposeRoleChange)(nil)), musd(5)),
		flatfeestypes.NewMsgFee(sdk.MsgTypeURL((*MsgBatchApproveRoleChange)(nil)), musd(2)),
		flatfeestypes.NewMsgFee(sdk.MsgTypeURL((*MsgCreateRegistryClass)(nil)), musd(100)),
		flatfeestypes.NewMsgFee(sdk.MsgTypeURL((*MsgUpdateRegistryClassRoleAuthorization)(nil)), musd(50)),
		flatfeestypes.NewMsgFee(sdk.MsgTypeURL((*MsgUpdateRegistryClassMaintainer)(nil)), musd(50)),
		flatfeestypes.NewMsgFee(sdk.MsgTypeURL((*MsgGovUpdateRegistryClassMaintainer)(nil))),
		flatfeestypes.NewMsgFee(sdk.MsgTypeURL((*MsgUpdateParams)(nil))),
	}
}
