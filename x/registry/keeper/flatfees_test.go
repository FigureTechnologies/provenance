package keeper_test

import (
	sdk "github.com/cosmos/cosmos-sdk/types"

	flatfeestypes "github.com/provenance-io/provenance/x/flatfees/types"
	"github.com/provenance-io/provenance/x/registry/types"
)

// TestDefaultMsgFees_ValidAndInstallable verifies that every MsgFee returned by
// types.DefaultMsgFees() is valid, covers every new registry message type, and installs cleanly
// into x/flatfees so GetMsgFee resolves the configured musd costs.
func (s *KeeperTestSuite) TestDefaultMsgFees_ValidAndInstallable() {
	require := s.Require()

	fees := types.DefaultMsgFees()
	require.NotEmpty(fees)

	seen := make(map[string]bool, len(fees))
	for _, mf := range fees {
		require.NoError(mf.Validate(), "msg fee %s must be valid", mf.MsgTypeUrl)
		require.False(seen[mf.MsgTypeUrl], "duplicate msg fee for %s", mf.MsgTypeUrl)
		seen[mf.MsgTypeUrl] = true

		require.NoError(s.app.FlatFeesKeeper.SetMsgFee(s.ctx, *mf))
		got, err := s.app.FlatFeesKeeper.GetMsgFee(s.ctx, mf.MsgTypeUrl)
		require.NoError(err)
		require.NotNil(got)
		require.Equal(mf.Cost, got.Cost, "installed cost for %s", mf.MsgTypeUrl)
	}

	// Verify every new message (and reduced Grant/Revoke) has an explicit fee entry.
	expectedMsgs := []sdk.Msg{
		(*types.MsgAssociateRegistryClass)(nil),
		(*types.MsgGrantRole)(nil),
		(*types.MsgRevokeRole)(nil),
		(*types.MsgSetRoles)(nil),
		(*types.MsgProposeRoleChange)(nil),
		(*types.MsgApproveRoleChange)(nil),
		(*types.MsgCancelRoleChange)(nil),
		(*types.MsgBatchSetRoles)(nil),
		(*types.MsgBatchProposeRoleChange)(nil),
		(*types.MsgBatchApproveRoleChange)(nil),
		(*types.MsgCreateRegistryClass)(nil),
		(*types.MsgUpdateRegistryClassRoleAuthorization)(nil),
		(*types.MsgUpdateRegistryClassMaintainer)(nil),
		(*types.MsgGovUpdateRegistryClassMaintainer)(nil),
		(*types.MsgUpdateParams)(nil),
	}
	for _, m := range expectedMsgs {
		url := sdk.MsgTypeURL(m)
		require.True(seen[url], "DefaultMsgFees missing entry for %s", url)
	}

	// Confirm the expected low temporary musd rate on MsgAssociateRegistryClass (1musd = $0.001).
	assocFee, err := s.app.FlatFeesKeeper.GetMsgFee(s.ctx, sdk.MsgTypeURL((*types.MsgAssociateRegistryClass)(nil)))
	require.NoError(err)
	require.Equal(sdk.NewCoins(sdk.NewInt64Coin(flatfeestypes.DefaultFeeDefinitionDenom, 1)), assocFee.Cost)
}
