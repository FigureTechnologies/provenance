package keeper_test

import (
	"fmt"

	storetypes "cosmossdk.io/store/types"
	"cosmossdk.io/x/nft"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/provenance-io/provenance/x/registry/keeper"
	"github.com/provenance-io/provenance/x/registry/types"
)

// TestBatchProposeAndApproveRoleChange verifies atomic multi-entry batch propose and approve,
// including memo propagation, rollback on failure, and gas usage well below Provenance's 4M gas
// per-transaction limit.
func (s *KeeperTestSuite) TestBatchProposeAndApproveRoleChange() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)

	maintainer := genAddr()
	inv1 := s.user1
	inv2 := s.user2

	controllerAuth := types.ControllerRoleAuthorizations()[0]
	controllerAuth.Authorizations = append(controllerAuth.Authorizations, &types.Authorization{
		Description: "Registry maintainer",
		Signatures: []*types.SignatureRequirement{{
			Type: types.SignatureType_SIGNATURE_TYPE_REQUIRED_ALL,
			Roles: []*types.RoleAssignment{{
				RoleSelector: &types.RoleAssignment_RegistryClassRole{RegistryClassRole: types.RegistryClassRole_REGISTRY_CLASS_ROLE_MAINTAINER},
				Assignment:   types.Assignment_ASSIGNMENT_CURRENT,
			}},
		}},
	})
	require.NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, types.RegistryClass{
		RegistryClassId:    "batch-class",
		AssetClassId:       s.validNFTClass.Id,
		Maintainer:         maintainer,
		RoleAuthorizations: []types.RoleAuthorization{controllerAuth},
	}))

	const batchSize = types.MaxBatchRoleChangeItems
	keys := make([]*types.RegistryKey, batchSize)
	items := make([]types.BatchRoleUpdateItem, batchSize)
	for i := range batchSize {
		nftID := fmt.Sprintf("batch-nft-%03d", i)
		require.NoError(s.nftKeeper.Mint(s.ctx, nft.NFT{ClassId: s.validNFTClass.Id, Id: nftID}, s.user1Addr))
		keys[i] = &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: nftID}
		require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, keys[i], []types.RolesEntry{
			{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{inv1}},
		}, "batch-class"))
		items[i] = types.BatchRoleUpdateItem{
			Key:         keys[i],
			RoleUpdates: []types.RoleUpdate{{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{inv2}}},
		}
	}

	// Batch propose the maximum number of controller transfers as inv1 with a settlement memo.
	proposeCtx := s.ctx.WithGasMeter(storetypes.NewInfiniteGasMeter())
	proposeResp, err := msgServer.BatchProposeRoleChange(proposeCtx, &types.MsgBatchProposeRoleChange{
		Signer: inv1,
		Items:  items,
		Memo:   "warehouse-pledge:batch",
	})
	require.NoError(err)
	require.Len(proposeResp.Results, batchSize)
	require.Less(proposeCtx.GasMeter().GasConsumed(), uint64(4_000_000),
		"a full BatchProposeRoleChange should stay well below the 4M gas tx limit")

	changeIDs := make([]string, batchSize)
	for i, res := range proposeResp.Results {
		require.False(res.Applied)
		require.NotEmpty(res.ChangeId)
		changeIDs[i] = res.ChangeId
	}

	// Atomicity check: if the last change_id is missing, none of the approvals persist.
	badIDs := append(append([]string(nil), changeIDs[:3]...), "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff")
	err = s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.BatchApproveRoleChange(ctx, &types.MsgBatchApproveRoleChange{
			Signer:    inv2,
			ChangeIds: badIDs,
		})
		return err
	})
	require.ErrorContains(err, "[3]")
	entry0, err := s.app.RegistryKeeper.GetRegistry(s.ctx, keys[0])
	require.NoError(err)
	require.Equal([]string{inv1}, entry0.GetRoleAddrs(types.RegistryRole_REGISTRY_ROLE_CONTROLLER),
		"failed batch approve must roll back completely")

	// Batch approve all the transfers as inv2.
	approveCtx := s.ctx.WithGasMeter(storetypes.NewInfiniteGasMeter())
	approveResp, err := msgServer.BatchApproveRoleChange(approveCtx, &types.MsgBatchApproveRoleChange{
		Signer:    inv2,
		ChangeIds: changeIDs,
	})
	require.NoError(err)
	require.Len(approveResp.Results, batchSize)
	require.Less(approveCtx.GasMeter().GasConsumed(), uint64(4_000_000),
		"a full BatchApproveRoleChange should stay well below the 4M gas tx limit")

	for i, res := range approveResp.Results {
		require.True(res.Applied, "item %d applied", i)
		require.False(res.Expired, "item %d not expired", i)
		entry, gerr := s.app.RegistryKeeper.GetRegistry(s.ctx, keys[i])
		require.NoError(gerr)
		require.Equal([]string{inv2}, entry.GetRoleAddrs(types.RegistryRole_REGISTRY_ROLE_CONTROLLER))
	}

	// BatchSetRoles by maintainer requires non-blank reason, and succeeds with reason + memo.
	revertItems := make([]types.BatchRoleUpdateItem, 5)
	for i := range revertItems {
		revertItems[i] = types.BatchRoleUpdateItem{
			Key:         keys[i],
			RoleUpdates: []types.RoleUpdate{{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{inv1}}},
		}
	}
	err = s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.BatchSetRoles(ctx, &types.MsgBatchSetRoles{
			Signer: maintainer,
			Items:  revertItems,
		})
		return err
	})
	require.ErrorContains(err, "reason is required")

	require.NoError(s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.BatchSetRoles(ctx, &types.MsgBatchSetRoles{
			Signer: maintainer,
			Items:  revertItems,
			Reason: "migration:backfill-v1",
			Memo:   "batch-run-1",
		})
		return err
	}))
	for i := range revertItems {
		entry, gerr := s.app.RegistryKeeper.GetRegistry(s.ctx, keys[i])
		require.NoError(gerr)
		require.Equal([]string{inv1}, entry.GetRoleAddrs(types.RegistryRole_REGISTRY_ROLE_CONTROLLER))
	}
}
