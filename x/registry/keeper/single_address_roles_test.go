package keeper_test

import (
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/provenance-io/provenance/x/registry/keeper"
	"github.com/provenance-io/provenance/x/registry/types"
)

const singleAddressClassID = "single-address-class"

func registryRoleAssignment(role types.RegistryRole, assignment types.Assignment) *types.RoleAssignment {
	return &types.RoleAssignment{
		RoleSelector: &types.RoleAssignment_RegistryRole{RegistryRole: role},
		Assignment:   assignment,
	}
}

// servicerTransferPolicy requires the current controller, the current servicer (if set) and the new
// servicer (if any) to sign a SERVICER change. It reads CONTROLLER and SERVICER with ASSIGNMENT_CURRENT.
func servicerTransferPolicy() types.RoleAuthorization {
	return types.RoleAuthorization{
		Role: types.RegistryRole_REGISTRY_ROLE_SERVICER,
		Authorizations: []*types.Authorization{{
			Description: "controller, current servicer and new servicer",
			Signatures: []*types.SignatureRequirement{
				{
					Type: types.SignatureType_SIGNATURE_TYPE_REQUIRED_ALL,
					Roles: []*types.RoleAssignment{
						registryRoleAssignment(types.RegistryRole_REGISTRY_ROLE_CONTROLLER, types.Assignment_ASSIGNMENT_CURRENT),
					},
				},
				{
					Type: types.SignatureType_SIGNATURE_TYPE_REQUIRED_ALL_IF_SET,
					Roles: []*types.RoleAssignment{
						registryRoleAssignment(types.RegistryRole_REGISTRY_ROLE_SERVICER, types.Assignment_ASSIGNMENT_CURRENT),
						registryRoleAssignment(types.RegistryRole_REGISTRY_ROLE_SERVICER, types.Assignment_ASSIGNMENT_NEW),
					},
				},
			},
		}},
	}
}

// setupSingleAddressClass creates a registry class with servicerTransferPolicy for the suite's NFT
// class and returns the key of the suite NFT, which is not yet registered.
func (s *KeeperTestSuite) setupSingleAddressClass() *types.RegistryKey {
	s.Require().NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, types.RegistryClass{
		RegistryClassId:    singleAddressClassID,
		AssetClassId:       s.validNFTClass.Id,
		Maintainer:         genAddr(),
		RoleAuthorizations: []types.RoleAuthorization{servicerTransferPolicy()},
	}))
	return &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}
}

func (s *KeeperTestSuite) requireServicers(key *types.RegistryKey, exp ...string) {
	entry, err := s.app.RegistryKeeper.GetRegistry(s.ctx, key)
	s.Require().NoError(err)
	s.Require().NotNil(entry)
	s.Require().Equal(exp, entry.GetRoleAddrs(types.RegistryRole_REGISTRY_ROLE_SERVICER), "servicers")
}

// TestSingleAddressRoles_RejectedOnEveryWritePath verifies that no write path can leave a role that the
// entry's policies read with ASSIGNMENT_CURRENT holding more than one address.
func (s *KeeperTestSuite) TestSingleAddressRoles_RejectedOnEveryWritePath() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	key := s.setupSingleAddressClass()
	controller, servicer, newServicer := s.user2, genAddr(), genAddr()
	twoServicers := []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{controller}},
		{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{servicer, newServicer}},
	}

	err := s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.RegisterNFT(ctx, &types.MsgRegisterNFT{
			Signer: s.user1, Key: key, Roles: twoServicers, RegistryClassId: singleAddressClassID,
		})
		return err
	})
	require.ErrorContains(err, "role SERVICER has 2 addresses", "RegisterNFT")

	err = s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
			Signer:  "pb1q3xhmqrjukjuhmccy4p6xza6q0uxwclled4wrf",
			Entries: []types.RegistryEntry{{Key: key, Roles: twoServicers, RegistryClassId: singleAddressClassID}},
		})
		return err
	})
	require.ErrorContains(err, "role SERVICER has 2 addresses", "RegistryBulkUpdate by an authority address")

	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{controller}},
		{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{servicer}},
	}, singleAddressClassID))

	err = s.app.RegistryKeeper.GrantRole(s.ctx, key, types.RegistryRole_REGISTRY_ROLE_SERVICER, []string{newServicer})
	require.ErrorContains(err, "role SERVICER has 2 addresses", "GrantRole")

	// Keeping the old servicer while adding a new one satisfies the policy, but must be rejected
	// before any approval is recorded.
	keepAndAdd := []types.RoleUpdate{{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{servicer, newServicer}}}
	err = s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.ProposeRoleChange(ctx, &types.MsgProposeRoleChange{Signer: controller, Key: key, RoleUpdates: keepAndAdd})
		return err
	})
	require.ErrorContains(err, "role SERVICER has 2 addresses", "ProposeRoleChange")
	changes, _, err := s.app.RegistryKeeper.GetPendingRoleChanges(s.ctx, nil, key)
	require.NoError(err)
	require.Empty(changes, "a rejected proposal must not leave a pending change")

	err = s.app.RegistryKeeper.EvaluateRoleChange(s.ctx, key, keepAndAdd, []string{controller, servicer, newServicer})
	require.ErrorContains(err, "role SERVICER has 2 addresses", "ValidateRoleChange query")

	err = s.app.RegistryKeeper.SetRoles(s.ctx, key, keepAndAdd)
	require.ErrorContains(err, "role SERVICER has 2 addresses", "SetRoles")
	s.requireServicers(key, servicer)

	// Replacing the servicer is still possible.
	replace := []types.RoleUpdate{{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{newServicer}}}
	var changeID string
	require.NoError(s.runTx(func(ctx sdk.Context) error {
		resp, err := msgServer.ProposeRoleChange(ctx, &types.MsgProposeRoleChange{Signer: controller, Key: key, RoleUpdates: replace})
		if err == nil {
			changeID = resp.ChangeId
		}
		return err
	}))
	for _, approver := range []string{servicer, newServicer} {
		require.NoError(s.runTx(func(ctx sdk.Context) error {
			_, err := msgServer.ApproveRoleChange(ctx, &types.MsgApproveRoleChange{Signer: approver, ChangeId: changeID})
			return err
		}), "approval by %s", approver)
	}
	s.requireServicers(key, newServicer)
}

// TestSingleAddressRoles_AssociateRegistryClass verifies that a legacy entry cannot be given a registry
// class whose policies its current roles could never satisfy.
func (s *KeeperTestSuite) TestSingleAddressRoles_AssociateRegistryClass() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	key := s.setupSingleAddressClass()
	servicer, otherServicer := genAddr(), genAddr()

	// Without a policy that reads SERVICER, a role may hold several addresses.
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{servicer, otherServicer}},
	}, ""))

	err := s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.AssociateRegistryClass(ctx, &types.MsgAssociateRegistryClass{
			Signer: s.user1, Key: key, RegistryClassId: singleAddressClassID,
		})
		return err
	})
	require.ErrorContains(err, "role SERVICER has 2 addresses")

	entry, err := s.app.RegistryKeeper.GetRegistry(s.ctx, key)
	require.NoError(err)
	require.Empty(entry.RegistryClassId, "the registry class must not be associated")
}
