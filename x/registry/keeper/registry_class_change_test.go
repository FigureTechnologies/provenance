package keeper_test

import (
	"github.com/google/uuid"

	sdk "github.com/cosmos/cosmos-sdk/types"

	metadatatypes "github.com/provenance-io/provenance/x/metadata/types"
	"github.com/provenance-io/provenance/x/registry/keeper"
	"github.com/provenance-io/provenance/x/registry/types"
)

// setupClassChangeEntry creates two registry classes for the suite's NFT class, maintained by
// maintainer and otherMaintainer, and registers the suite NFT (owned by user1) under the first.
func (s *KeeperTestSuite) setupClassChangeEntry(maintainer, otherMaintainer string) *types.RegistryKey {
	servicerAuth := types.RoleAuthorization{
		Role: types.RegistryRole_REGISTRY_ROLE_SERVICER,
		Authorizations: []*types.Authorization{{
			Description: "NFT owner",
			Signatures: []*types.SignatureRequirement{{
				Type: types.SignatureType_SIGNATURE_TYPE_REQUIRED_ALL,
				Roles: []*types.RoleAssignment{{
					RoleSelector: &types.RoleAssignment_NftRole{NftRole: types.NftRole_NFT_ROLE_NFT_OWNER},
					Assignment:   types.Assignment_ASSIGNMENT_CURRENT,
				}},
			}},
		}},
	}
	for id, m := range map[string]string{"class-a": maintainer, "class-b": otherMaintainer} {
		s.Require().NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, types.RegistryClass{
			RegistryClassId:    id,
			AssetClassId:       s.validNFTClass.Id,
			Maintainer:         m,
			RoleAuthorizations: []types.RoleAuthorization{servicerAuth},
		}))
	}
	key := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}
	s.Require().NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{s.user2}},
	}, "class-a"))
	return key
}

func (s *KeeperTestSuite) requireRegistryClassID(key *types.RegistryKey, exp string) {
	entry, err := s.app.RegistryKeeper.GetRegistry(s.ctx, key)
	s.Require().NoError(err)
	s.Require().NotNil(entry)
	s.Require().Equal(exp, entry.RegistryClassId, "registry class id")
}

// TestRegistryBulkUpdate_ClassChangeRequiresMaintainer verifies that the NFT owner cannot remove or
// replace an entry's registry class with a bulk update, which would let them unregister the entry
// or change its roles outside the class's policies.
func (s *KeeperTestSuite) TestRegistryBulkUpdate_ClassChangeRequiresMaintainer() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	key := s.setupClassChangeEntry(genAddr(), s.user1)

	bulkUpdate := func(signer, registryClassID string) error {
		return s.runTx(func(ctx sdk.Context) error {
			_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
				Signer: signer,
				Entries: []types.RegistryEntry{{
					Key:             key,
					Roles:           []types.RolesEntry{{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{s.user2}}},
					RegistryClassId: registryClassID,
				}},
			})
			return err
		})
	}

	for _, registryClassID := range []string{"", "class-b"} {
		err := bulkUpdate(s.user1, registryClassID)
		require.ErrorContains(err, `is not the maintainer of registry class "class-a"`, "to %q", registryClassID)
		s.requireRegistryClassID(key, "class-a")
	}

	err := s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.UnregisterNFT(ctx, &types.MsgUnregisterNFT{Signer: s.user1, Key: key})
		return err
	})
	require.ErrorIs(err, types.ErrUnauthorized, "the NFT owner still cannot unregister the entry")

	require.NoError(bulkUpdate(s.user1, "class-a"), "an update that keeps the registry class is allowed")
}

// TestRegistryBulkUpdate_MaintainerCanChangeClass verifies that the class maintainer, as the NFT
// owner, can still move the entry to another class with a bulk update.
func (s *KeeperTestSuite) TestRegistryBulkUpdate_MaintainerCanChangeClass() {
	key := s.setupClassChangeEntry(s.user1, genAddr())
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)

	s.Require().NoError(s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
			Signer: s.user1,
			Reason: "class-migration",
			Entries: []types.RegistryEntry{{
				Key:             key,
				Roles:           []types.RolesEntry{{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{s.user2}}},
				RegistryClassId: "class-b",
			}},
		})
		return err
	}))
	s.requireRegistryClassID(key, "class-b")
}

// TestAssociateRegistryClass_ReplacingClassRequiresMaintainer verifies that only the current class's
// maintainer can replace an entry's registry class, even though the NFT owner can associate a class
// with an entry that has none.
func (s *KeeperTestSuite) TestAssociateRegistryClass_ReplacingClassRequiresMaintainer() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	maintainer := genAddr()
	key := s.setupClassChangeEntry(maintainer, s.user1)

	associate := func(signer, registryClassID string) error {
		return s.runTx(func(ctx sdk.Context) error {
			_, err := msgServer.AssociateRegistryClass(ctx, &types.MsgAssociateRegistryClass{
				Signer: signer, Key: key, RegistryClassId: registryClassID, Reason: "class-switch",
			})
			return err
		})
	}

	err := associate(s.user1, "class-b")
	require.ErrorContains(err, `is not the maintainer of registry class "class-a"`, "the NFT owner")
	s.requireRegistryClassID(key, "class-a")

	require.NoError(associate(s.user1, "class-a"), "the NFT owner can re-associate the same class")

	require.NoError(associate(maintainer, "class-b"), "the maintainer of the current class")
	s.requireRegistryClassID(key, "class-b")
}

// TestRegistryBulkUpdate_MismatchedScopeEntryCannotGetClass verifies that a bulk update cannot give a
// registry class to an existing scope entry whose asset class is not the scope's specification.
func (s *KeeperTestSuite) TestRegistryBulkUpdate_MismatchedScopeEntryCannotGetClass() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	scopeID, _ := s.newScopeOwnedBy(s.user1)
	otherSpecID := metadatatypes.ScopeSpecMetadataAddress(uuid.New()).String()
	key := &types.RegistryKey{AssetClassId: otherSpecID, NftId: scopeID}
	require.NoError(s.app.RegistryKeeper.SetRegistry(s.ctx, types.RegistryEntry{Key: key}))
	require.NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, types.RegistryClass{
		RegistryClassId: "other-spec-class", AssetClassId: otherSpecID, Maintainer: s.user2,
	}))

	err := s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
			Signer:  s.user1,
			Entries: []types.RegistryEntry{{Key: key, RegistryClassId: "other-spec-class"}},
		})
		return err
	})
	require.ErrorIs(err, types.ErrScopeAssetClassMismatch)
	s.requireRegistryClassID(key, "")
}
