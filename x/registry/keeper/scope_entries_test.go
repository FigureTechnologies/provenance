package keeper_test

import (
	"strings"

	"github.com/google/uuid"

	sdk "github.com/cosmos/cosmos-sdk/types"

	metadatatypes "github.com/provenance-io/provenance/x/metadata/types"
	"github.com/provenance-io/provenance/x/registry/keeper"
	"github.com/provenance-io/provenance/x/registry/types"
)

// scopeRegistrars returns the ways to create a registry entry, by name.
func (s *KeeperTestSuite) scopeRegistrars() map[string]func(key *types.RegistryKey, controller string) error {
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	return map[string]func(key *types.RegistryKey, controller string) error{
		"RegisterNFT": func(key *types.RegistryKey, controller string) error {
			return s.runTx(func(ctx sdk.Context) error {
				_, err := msgServer.RegisterNFT(ctx, &types.MsgRegisterNFT{
					Signer: s.user1, Key: key, Roles: []types.RolesEntry{rolesEntry(roleController, controller)},
				})
				return err
			})
		},
		"RegistryBulkUpdate": func(key *types.RegistryKey, controller string) error {
			return s.runTx(func(ctx sdk.Context) error {
				_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
					Signer: s.user1, Entries: []types.RegistryEntry{{Key: key, Roles: []types.RolesEntry{rolesEntry(roleController, controller)}}},
				})
				return err
			})
		},
	}
}

// setScopeSpec changes the specification of an existing scope, and returns the new specification id.
func (s *KeeperTestSuite) setScopeSpec(scopeID string) string {
	addr, err := metadatatypes.MetadataAddressFromBech32(scopeID)
	s.Require().NoError(err)
	scope, found := s.app.MetadataKeeper.GetScope(s.ctx, addr)
	s.Require().True(found)
	scope.SpecificationId = metadatatypes.ScopeSpecMetadataAddress(uuid.New())
	s.Require().NoError(s.app.MetadataKeeper.SetScope(s.ctx, scope))
	return scope.SpecificationId.String()
}

// TestScopeIDsMustBeCanonical verifies that a scope cannot be registered using uppercase ids, which are
// valid bech32 but would be stored as a separate entry.
func (s *KeeperTestSuite) TestScopeIDsMustBeCanonical() {
	for name, register := range s.scopeRegistrars() {
		s.Run(name, func() {
			scopeID, specID := s.newScopeOwnedBy(s.user1)
			s.Require().ErrorContains(register(&types.RegistryKey{AssetClassId: specID, NftId: strings.ToUpper(scopeID)}, s.user1), "must be the canonical scope id")
			s.Require().ErrorIs(register(&types.RegistryKey{AssetClassId: strings.ToUpper(specID), NftId: scopeID}, s.user1), types.ErrScopeAssetClassMismatch)
			s.Require().NoError(register(&types.RegistryKey{AssetClassId: specID, NftId: scopeID}, s.user1))
		})
	}
}

// TestScopeHasOneEntryAfterSpecChange verifies that a scope's entry stays in force when the scope's
// specification changes, and that the scope can only be registered again after it is unregistered.
func (s *KeeperTestSuite) TestScopeHasOneEntryAfterSpecChange() {
	k := s.app.RegistryKeeper
	for name, register := range s.scopeRegistrars() {
		s.Run(name, func() {
			scopeID, specID := s.newScopeOwnedBy(s.user1)
			oldKey := &types.RegistryKey{AssetClassId: specID, NftId: scopeID}
			s.Require().NoError(register(oldKey, s.user2))

			newKey := &types.RegistryKey{AssetClassId: s.setScopeSpec(scopeID), NftId: scopeID}
			s.Require().ErrorIs(register(newKey, s.user1), types.ErrRegistryAlreadyExists)

			entry, err := k.GetRegistry(s.ctx, newKey)
			s.Require().NoError(err)
			s.Require().Nil(entry)
			for _, key := range []*types.RegistryKey{oldKey, newKey, {AssetClassId: specID, NftId: strings.ToUpper(scopeID)}} {
				entry, err = k.GetRegistryForNFT(s.ctx, key)
				s.Require().NoError(err)
				s.Require().NotNil(entry)
				s.Require().Equal(oldKey, entry.Key)
				s.Require().Equal([]string{s.user2}, entry.GetRoleAddrs(roleController))
			}

			s.Require().NoError(k.DeleteRegistry(s.ctx, oldKey))
			entry, err = k.GetRegistryForNFT(s.ctx, oldKey)
			s.Require().NoError(err)
			s.Require().Nil(entry)
			s.Require().NoError(register(newKey, s.user1))
		})
	}
}

// TestScopeEntriesRebuilt verifies that the scope index is built from entries that were stored without
// it, by both the migration and genesis, and that duplicates are kept but resolved predictably.
func (s *KeeperTestSuite) TestScopeEntriesRebuilt() {
	k := s.app.RegistryKeeper
	singleID, singleSpec := s.newScopeOwnedBy(s.user1)
	dupID, dupSpec := s.newScopeOwnedBy(s.user1)
	single := &types.RegistryKey{AssetClassId: singleSpec, NftId: singleID}
	current := &types.RegistryKey{AssetClassId: dupSpec, NftId: dupID}
	// "a..." sorts before "scopespec1...", so this checks that the current specification is preferred.
	stale := &types.RegistryKey{AssetClassId: "another-asset-class", NftId: dupID}
	for _, key := range []*types.RegistryKey{single, current, stale} {
		s.Require().NoError(k.SetRegistry(s.ctx, types.RegistryEntry{Key: key}))
	}
	unknown := func(nftID string) *types.RegistryKey {
		return &types.RegistryKey{AssetClassId: "not-a-real-key", NftId: nftID}
	}
	requireRebuilt := func() {
		for exp, nftID := range map[*types.RegistryKey]string{single: singleID, current: dupID} {
			entry, err := k.GetRegistryForNFT(s.ctx, unknown(nftID))
			s.Require().NoError(err)
			s.Require().NotNil(entry)
			s.Require().Equal(exp, entry.Key)
		}
		entry, err := k.GetRegistryForNFT(s.ctx, stale)
		s.Require().NoError(err)
		s.Require().Equal(current, entry.Key, "the exact key of a duplicate must not take precedence")
		entry, err = k.GetRegistry(s.ctx, stale)
		s.Require().NoError(err)
		s.Require().NotNil(entry, "duplicates must not be deleted")
	}

	entry, err := k.GetRegistryForNFT(s.ctx, unknown(singleID))
	s.Require().NoError(err)
	s.Require().Nil(entry, "the entries must not be indexed yet")
	s.Require().NoError(keeper.NewMigrator(k).Migrate1to2(s.ctx))
	requireRebuilt()

	genState := k.ExportGenesis(s.ctx)
	s.Require().NoError(k.ScopeEntries.Clear(s.ctx, nil))
	k.InitGenesis(s.ctx, genState)
	requireRebuilt()

	// Removing the entry that isn't indexed leaves the index alone.
	s.Require().NoError(k.DeleteRegistry(s.ctx, stale))
	entry, err = k.GetRegistryForNFT(s.ctx, unknown(dupID))
	s.Require().NoError(err)
	s.Require().NotNil(entry)
}
