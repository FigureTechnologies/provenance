package keeper_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/suite"

	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"

	"cosmossdk.io/x/nft"
	nftkeeper "cosmossdk.io/x/nft/keeper"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/provenance-io/provenance/app"
	metadatatypes "github.com/provenance-io/provenance/x/metadata/types"
	"github.com/provenance-io/provenance/x/registry/keeper"
	"github.com/provenance-io/provenance/x/registry/types"
)

// ParticipantRolePoliciesAcceptanceTestSuite proves that the example participant role policies
// are expressible as ordinary RegistryClass.role_authorizations data and are correctly evaluated by
// the policy engine — without any hard-coded, per-role chain logic. The same policies double as the
// example fixture shipped in x/registry/spec/examples/example_registry_class.json.
type ParticipantRolePoliciesAcceptanceTestSuite struct {
	suite.Suite

	app *app.App
	ctx sdk.Context

	registryKeeper keeper.Keeper
	nftKeeper      nftkeeper.Keeper
	msgServer      types.MsgServer

	nftClass nft.Class

	maintainer string
	nftOwner   string
}

func TestParticipantRolePoliciesAcceptanceTestSuite(t *testing.T) {
	suite.Run(t, new(ParticipantRolePoliciesAcceptanceTestSuite))
}

const exampleClassID = "loan-registry-v1"

func (s *ParticipantRolePoliciesAcceptanceTestSuite) SetupTest() {
	s.app = app.Setup(s.T())
	s.ctx = s.app.BaseApp.NewContextLegacy(false, cmtproto.Header{Time: time.Now()}).WithBlockTime(time.Now())

	s.nftKeeper = s.app.NFTKeeper
	s.registryKeeper = s.app.RegistryKeeper
	s.msgServer = keeper.NewMsgServer(s.registryKeeper)

	s.maintainer = genAddr()
	s.nftOwner = genAddr()

	s.nftClass = nft.Class{Id: "participant-roles-test-nft-class"}
	s.nftKeeper.SaveClass(s.ctx, s.nftClass)

	// Install the full participant registry class so every classed entry is governed by these policies.
	_, err := s.msgServer.CreateRegistryClass(s.ctx, &types.MsgCreateRegistryClass{
		Signer:             s.maintainer,
		RegistryClassId:    exampleClassID,
		AssetClassId:       s.nftClass.Id,
		Maintainer:         s.maintainer,
		RoleAuthorizations: participantRoleAuthorizations(),
	})
	s.Require().NoError(err)
}

// registerWithRoles mints an NFT owned by s.nftOwner, registers it under the participant class, and
// seeds the given initial roles. It returns the registry key.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) registerWithRoles(id string, roles []types.RolesEntry) *types.RegistryKey {
	n := nft.NFT{ClassId: s.nftClass.Id, Id: id}
	ownerAddr, err := sdk.AccAddressFromBech32(s.nftOwner)
	s.Require().NoError(err)
	s.Require().NoError(s.nftKeeper.Mint(s.ctx, n, ownerAddr))

	key := &types.RegistryKey{AssetClassId: s.nftClass.Id, NftId: id}
	s.Require().NoError(s.registryKeeper.CreateRegistry(s.ctx, key, roles, exampleClassID))
	return key
}

// propose opens a pending role change and returns the change id and whether it applied immediately.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) propose(key *types.RegistryKey, signer string, role types.RegistryRole, addrs []string) (string, bool) {
	return s.proposeWithReason(key, signer, role, addrs, "")
}

func (s *ParticipantRolePoliciesAcceptanceTestSuite) proposeWithReason(key *types.RegistryKey, signer string, role types.RegistryRole, addrs []string, reason string) (string, bool) {
	resp, err := s.msgServer.ProposeRoleChange(s.ctx, &types.MsgProposeRoleChange{
		Signer:      signer,
		Key:         key,
		RoleUpdates: []types.RoleUpdate{{Role: role, Addresses: addrs}},
		Reason:      reason,
	})
	s.Require().NoError(err)
	return resp.ChangeId, resp.Applied
}

// proposeErr attempts a proposal expected to be rejected and returns the error.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) proposeErr(key *types.RegistryKey, signer string, role types.RegistryRole, addrs []string, reason string) error {
	_, err := s.msgServer.ProposeRoleChange(s.ctx, &types.MsgProposeRoleChange{
		Signer:      signer,
		Key:         key,
		RoleUpdates: []types.RoleUpdate{{Role: role, Addresses: addrs}},
		Reason:      reason,
	})
	return err
}

// approve records an approval for a pending change and returns whether it applied.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) approve(changeID, signer string) bool {
	return s.approveWithReason(changeID, signer, "")
}

func (s *ParticipantRolePoliciesAcceptanceTestSuite) approveWithReason(changeID, signer, reason string) bool {
	resp, err := s.msgServer.ApproveRoleChange(s.ctx, &types.MsgApproveRoleChange{
		Signer:   signer,
		ChangeId: changeID,
		Reason:   reason,
	})
	s.Require().NoError(err)
	return resp.Applied
}

// roleAddresses returns the addresses currently assigned to role on the entry.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) roleAddresses(key *types.RegistryKey, role types.RegistryRole) []string {
	entry, err := s.registryKeeper.GetRegistry(s.ctx, key)
	s.Require().NoError(err)
	s.Require().NotNil(entry)
	for _, re := range entry.Roles {
		if re.Role == role {
			return re.Addresses
		}
	}
	return nil
}

// --- Consent-matrix tests -----------------------------------------------------------------------

// TestOriginator: an originator update requires the current originator plus the incoming new
// originator, or the maintainer (with reason) plus the incoming new originator. There is no
// NFT-owner fallback when originator is unset.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) TestOriginator() {
	role := types.RegistryRole_REGISTRY_ROLE_ORIGINATOR
	currentOriginator := genAddr()
	newOriginator := genAddr()

	s.Run("current + new originator approve", func() {
		key := s.registerWithRoles("orig-happy", []types.RolesEntry{{Role: role, Addresses: []string{currentOriginator}}})

		changeID, applied := s.propose(key, currentOriginator, role, []string{newOriginator})
		s.Require().False(applied, "current originator alone is not sufficient")

		applied = s.approve(changeID, newOriginator)
		s.Require().True(applied, "current + new originator satisfy the policy")
		s.Require().Equal([]string{newOriginator}, s.roleAddresses(key, role))
	})

	s.Run("NFT owner cannot populate empty originator without maintainer", func() {
		key := s.registerWithRoles("orig-no-fallback", nil)

		err := s.proposeErr(key, s.nftOwner, role, []string{newOriginator}, "")
		s.Require().Error(err)
	})

	s.Run("maintainer + new originator onboarding error correction", func() {
		key := s.registerWithRoles("orig-correct", []types.RolesEntry{{Role: role, Addresses: []string{currentOriginator}}})

		err := s.proposeErr(key, s.maintainer, role, []string{newOriginator}, "")
		s.Require().ErrorContains(err, "reason is required")

		changeID, applied := s.proposeWithReason(key, s.maintainer, role, []string{newOriginator}, "correction:onboarding-orig")
		s.Require().False(applied, "new originator must also consent")

		applied = s.approve(changeID, newOriginator)
		s.Require().True(applied)
		s.Require().Equal([]string{newOriginator}, s.roleAddresses(key, role))
	})
}

// TestLienOwnerStandard: a standard lien owner transfer requires the current lien owner, the current
// Secured Party for Lien (if set), and the new lien owner. After deactivation (empty role), the NFT
// owner cannot silently re-activate it.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) TestLienOwnerStandard() {
	lienOwner := types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER
	securedParty := types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_LIEN

	currentLienOwner := genAddr()
	sp := genAddr()
	newLienOwner := genAddr()

	baseRoles := func() []types.RolesEntry {
		return []types.RolesEntry{
			{Role: lienOwner, Addresses: []string{currentLienOwner}},
			{Role: securedParty, Addresses: []string{sp}},
		}
	}

	s.Run("current lien owner + secured party + new lien owner", func() {
		key := s.registerWithRoles("lien-happy", baseRoles())

		changeID, applied := s.propose(key, currentLienOwner, lienOwner, []string{newLienOwner})
		s.Require().False(applied)

		applied = s.approve(changeID, sp)
		s.Require().False(applied, "still missing the new lien owner")

		applied = s.approve(changeID, newLienOwner)
		s.Require().True(applied)
		s.Require().Equal([]string{newLienOwner}, s.roleAddresses(key, lienOwner))
	})

	s.Run("incomplete: missing secured party approval", func() {
		key := s.registerWithRoles("lien-no-sp", baseRoles())

		changeID, _ := s.propose(key, currentLienOwner, lienOwner, []string{newLienOwner})
		applied := s.approve(changeID, newLienOwner)
		s.Require().False(applied, "secured party for lien must also approve")
		s.Require().Equal([]string{currentLienOwner}, s.roleAddresses(key, lienOwner))
	})

	s.Run("deactivated lien cannot be re-activated by NFT owner", func() {
		key := s.registerWithRoles("lien-deactivated", []types.RolesEntry{
			{Role: lienOwner, Addresses: []string{currentLienOwner}},
		})

		// Current lien owner clears the role (deactivation).
		_, err := s.msgServer.SetRoles(s.ctx, &types.MsgSetRoles{
			Signer:      currentLienOwner,
			Key:         key,
			RoleUpdates: []types.RoleUpdate{{Role: lienOwner, Addresses: nil}},
		})
		s.Require().NoError(err)
		s.Require().Empty(s.roleAddresses(key, lienOwner))

		// NFT owner cannot silently re-activate it.
		err = s.proposeErr(key, s.nftOwner, lienOwner, []string{newLienOwner}, "")
		s.Require().Error(err, "NFT owner has no fallback on empty LIEN_OWNER")
	})
}

// TestLienOwnerForeclosure: foreclosure requires the current Secured Party for Lien, the registry
// class maintainer (with non-blank reason), and the new Lien Owner. Neither Secured Party alone nor
// Maintainer alone can foreclose.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) TestLienOwnerForeclosure() {
	lienOwner := types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER
	securedParty := types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_LIEN

	currentLienOwner := genAddr()
	sp := genAddr()

	s.Run("secured party + maintainer (with reason) + new lien owner forecloses", func() {
		key := s.registerWithRoles("lien-foreclose", []types.RolesEntry{
			{Role: lienOwner, Addresses: []string{currentLienOwner}},
			{Role: securedParty, Addresses: []string{sp}},
		})

		// Secured party alone cannot foreclose.
		changeID, applied := s.propose(key, sp, lienOwner, []string{sp})
		s.Require().False(applied, "secured party alone must not foreclose without maintainer")

		// Maintainer approval without reason is rejected.
		_, err := s.msgServer.ApproveRoleChange(s.ctx, &types.MsgApproveRoleChange{
			Signer:   s.maintainer,
			ChangeId: changeID,
		})
		s.Require().ErrorContains(err, "reason is required")

		// Maintainer approval with reason completes the foreclosure.
		applied = s.approveWithReason(changeID, s.maintainer, "foreclosure:NOD-lien-1")
		s.Require().True(applied)
		s.Require().Equal([]string{sp}, s.roleAddresses(key, lienOwner))
	})

	s.Run("maintainer alone cannot unilaterally seize lien owner", func() {
		key := s.registerWithRoles("lien-foreclose-maint-only", []types.RolesEntry{
			{Role: lienOwner, Addresses: []string{currentLienOwner}},
			{Role: securedParty, Addresses: []string{sp}},
		})

		_, err := s.msgServer.SetRoles(s.ctx, &types.MsgSetRoles{
			Signer:      s.maintainer,
			Key:         key,
			RoleUpdates: []types.RoleUpdate{{Role: lienOwner, Addresses: []string{sp}}},
			Reason:      "attempted-unilateral",
		})
		s.Require().Error(err, "maintainer alone cannot set LIEN_OWNER without new holder co-signing")
	})
}

// TestControllerForeclosure: foreclosure requires the current Secured Party for eNote, the
// maintainer (with non-blank reason), and the incoming Controller.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) TestControllerForeclosure() {
	controller := types.RegistryRole_REGISTRY_ROLE_CONTROLLER
	securedParty := types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_ENOTE

	currentController := genAddr()
	sp := genAddr()
	thirdPartyBuyer := genAddr()

	key := s.registerWithRoles("ctrl-foreclose", []types.RolesEntry{
		{Role: controller, Addresses: []string{currentController}},
		{Role: securedParty, Addresses: []string{sp}},
	})

	// Secured party proposes foreclosure transfer to a third-party buyer.
	changeID, applied := s.propose(key, sp, controller, []string{thirdPartyBuyer})
	s.Require().False(applied, "secured party alone cannot foreclose")

	// Maintainer co-signs with reason; still awaits third-party buyer's acceptance.
	applied = s.approveWithReason(changeID, s.maintainer, "foreclosure:NOD-enote-1")
	s.Require().False(applied, "incoming third-party controller must still sign")

	applied = s.approve(changeID, thirdPartyBuyer)
	s.Require().True(applied)
	s.Require().Equal([]string{thirdPartyBuyer}, s.roleAddresses(key, controller))
}

// TestControllerAndLienOwnerRecovery verifies the mistaken-transfer recovery path: Maintainer
// (with non-blank reason) + incoming rightful holder can recover without the refusing current holder.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) TestControllerAndLienOwnerRecovery() {
	for _, role := range []types.RegistryRole{
		types.RegistryRole_REGISTRY_ROLE_CONTROLLER,
		types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER,
	} {
		s.Run(role.ShortString(), func() {
			refusingHolder := genAddr()
			rightfulHolder := genAddr()
			key := s.registerWithRoles("recover-"+role.ShortString(), []types.RolesEntry{
				{Role: role, Addresses: []string{refusingHolder}},
			})

			changeID, applied := s.proposeWithReason(key, s.maintainer, role, []string{rightfulHolder}, "correction:sha256:abc123")
			s.Require().False(applied, "maintainer alone must not apply recovery")

			applied = s.approve(changeID, rightfulHolder)
			s.Require().True(applied, "maintainer + rightful holder satisfies recovery without refusing holder")
			s.Require().Equal([]string{rightfulHolder}, s.roleAddresses(key, role))
		})
	}
}

// TestSecuredPartyCorrection verifies that Secured Party for Lien and Secured Party for eNote each
// support Maintainer error-correction paths requiring a non-blank reason.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) TestSecuredPartyCorrection() {
	for _, role := range []types.RegistryRole{
		types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_LIEN,
		types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_ENOTE,
	} {
		s.Run(role.ShortString(), func() {
			wrongSP := genAddr()
			rightSP := genAddr()
			key := s.registerWithRoles("sp-correct-"+role.ShortString(), []types.RolesEntry{
				{Role: role, Addresses: []string{wrongSP}},
			})

			// Clearing a mistaken secured party via maintainer requires non-blank reason.
			_, err := s.msgServer.SetRoles(s.ctx, &types.MsgSetRoles{
				Signer:      s.maintainer,
				Key:         key,
				RoleUpdates: []types.RoleUpdate{{Role: role, Addresses: nil}},
			})
			s.Require().ErrorContains(err, "reason is required")

			_, err = s.msgServer.SetRoles(s.ctx, &types.MsgSetRoles{
				Signer:      s.maintainer,
				Key:         key,
				RoleUpdates: []types.RoleUpdate{{Role: role, Addresses: nil}},
				Reason:      "correction:clear-wrong-sp",
			})
			s.Require().NoError(err)
			s.Require().Empty(s.roleAddresses(key, role))

			// Reassigning requires maintainer (with reason) + new secured party.
			changeID, applied := s.proposeWithReason(key, s.maintainer, role, []string{rightSP}, "correction:assign-right-sp")
			s.Require().False(applied)
			applied = s.approve(changeID, rightSP)
			s.Require().True(applied)
			s.Require().Equal([]string{rightSP}, s.roleAddresses(key, role))
		})
	}
}

// TestServicerAndSubservicer exercises standard and recovery paths for SERVICER and SUBSERVICER,
// including recovery when the outgoing servicer is unresponsive (both unencumbered and encumbered).
func (s *ParticipantRolePoliciesAcceptanceTestSuite) TestServicerAndSubservicer() {
	servicer := types.RegistryRole_REGISTRY_ROLE_SERVICER
	subservicer := types.RegistryRole_REGISTRY_ROLE_SUBSERVICER
	controller := types.RegistryRole_REGISTRY_ROLE_CONTROLLER
	spEnote := types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_ENOTE

	currentController := genAddr()
	sp := genAddr()
	oldServicer := genAddr()
	newServicer := genAddr()
	newSub := genAddr()

	s.Run("standard: controller + secured party + new servicer", func() {
		key := s.registerWithRoles("svc-happy", []types.RolesEntry{
			{Role: controller, Addresses: []string{currentController}},
			{Role: spEnote, Addresses: []string{sp}},
		})

		changeID, applied := s.propose(key, currentController, servicer, []string{newServicer})
		s.Require().False(applied)

		applied = s.approve(changeID, sp)
		s.Require().False(applied, "still missing the new servicer")

		applied = s.approve(changeID, newServicer)
		s.Require().True(applied)
		s.Require().Equal([]string{newServicer}, s.roleAddresses(key, servicer))
	})

	s.Run("unresponsive servicer recovery (encumbered): controller + SP + maintainer + new servicer", func() {
		key := s.registerWithRoles("svc-recover-enc", []types.RolesEntry{
			{Role: controller, Addresses: []string{currentController}},
			{Role: spEnote, Addresses: []string{sp}},
			{Role: servicer, Addresses: []string{oldServicer}},
		})

		changeID, applied := s.propose(key, currentController, servicer, []string{newServicer})
		s.Require().False(applied)
		applied = s.approve(changeID, sp)
		s.Require().False(applied)
		applied = s.approve(changeID, newServicer)
		s.Require().False(applied, "missing outgoing servicer or maintainer")

		applied = s.approveWithReason(changeID, s.maintainer, "servicer-recovery:TICKET-55")
		s.Require().True(applied, "recovery succeeds without unresponsive oldServicer")
		s.Require().Equal([]string{newServicer}, s.roleAddresses(key, servicer))
	})

	s.Run("unresponsive servicer recovery (unencumbered): controller + maintainer + new servicer", func() {
		key := s.registerWithRoles("svc-recover-unenc", []types.RolesEntry{
			{Role: controller, Addresses: []string{currentController}},
			{Role: servicer, Addresses: []string{oldServicer}},
		})

		changeID, applied := s.propose(key, currentController, servicer, []string{newServicer})
		s.Require().False(applied)
		applied = s.approve(changeID, newServicer)
		s.Require().False(applied)
		applied = s.approveWithReason(changeID, s.maintainer, "servicer-recovery:TICKET-56")
		s.Require().True(applied, "secured party is IF_SET so unencumbered recovery succeeds")
		s.Require().Equal([]string{newServicer}, s.roleAddresses(key, servicer))
	})

	s.Run("sub-servicer standard path requires current servicer", func() {
		key := s.registerWithRoles("subsvc-needs-svc", []types.RolesEntry{
			{Role: controller, Addresses: []string{currentController}},
		})

		// Without a servicer set, controller + newSub alone cannot satisfy the standard path.
		changeID, applied := s.propose(key, currentController, subservicer, []string{newSub})
		s.Require().False(applied)
		applied = s.approve(changeID, newSub)
		s.Require().False(applied, "standard sub-servicer path requires current SERVICER to exist and sign")
	})
}

// TestPooledLoanWaterfall verifies the [Controller, Lien Owner, NFT_ROLE_NFT_OWNER] role_priority
// waterfall across pooled eNote loans, pooled HELOC (lien-only) loans, and unpooled loans with
// neither set, using a non-signing marker/pool address as the scope value owner.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) TestPooledLoanWaterfall() {
	specID := metadatatypes.ScopeSpecMetadataAddress(uuid.New())
	poolMarkerAddr := genAddr() // stands in for a non-signing pool marker address

	_, err := s.msgServer.CreateRegistryClass(s.ctx, &types.MsgCreateRegistryClass{
		Signer:             s.maintainer,
		RegistryClassId:    "scope-loan-class",
		AssetClassId:       specID.String(),
		Maintainer:         s.maintainer,
		RoleAuthorizations: participantRoleAuthorizations(),
	})
	s.Require().NoError(err)

	newScopeKey := func(valueOwner string, roles []types.RolesEntry) *types.RegistryKey {
		scopeID := metadatatypes.ScopeMetadataAddress(uuid.New())
		dataOwner := genAddr()
		scope := metadatatypes.Scope{
			ScopeId:           scopeID,
			SpecificationId:   specID,
			Owners:            []metadatatypes.Party{{Address: dataOwner, Role: metadatatypes.PartyType_PARTY_TYPE_ORIGINATOR, Optional: false}},
			ValueOwnerAddress: valueOwner,
		}
		s.app.MetadataKeeper.SetScope(s.ctx, scope)
		key := &types.RegistryKey{AssetClassId: specID.String(), NftId: scopeID.String()}
		s.Require().NoError(s.registryKeeper.CreateRegistry(s.ctx, key, roles, "scope-loan-class"))
		return key
	}

	s.Run("pooled HELOC (lien-only): Lien Owner approves Servicer and Pledgee without marker signing", func() {
		lienOwner := genAddr()
		newServicer := genAddr()
		pledgee := genAddr()
		key := newScopeKey(poolMarkerAddr, []types.RolesEntry{
			{Role: types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER, Addresses: []string{lienOwner}},
		})

		cid, applied := s.propose(key, lienOwner, types.RegistryRole_REGISTRY_ROLE_SERVICER, []string{newServicer})
		s.Require().False(applied)
		s.Require().True(s.approve(cid, newServicer))
		s.Require().Equal([]string{newServicer}, s.roleAddresses(key, types.RegistryRole_REGISTRY_ROLE_SERVICER))

		cid, applied = s.propose(key, lienOwner, types.RegistryRole_REGISTRY_ROLE_PLEDGEE, []string{pledgee})
		s.Require().False(applied)
		s.Require().True(s.approve(cid, pledgee))
		s.Require().Equal([]string{pledgee}, s.roleAddresses(key, types.RegistryRole_REGISTRY_ROLE_PLEDGEE))
	})

	s.Run("unpooled entry with neither Controller nor Lien Owner falls back to NFT_ROLE_NFT_OWNER", func() {
		walletOwner := genAddr()
		newServicer := genAddr()
		key := newScopeKey(walletOwner, nil)

		cid, applied := s.propose(key, walletOwner, types.RegistryRole_REGISTRY_ROLE_SERVICER, []string{newServicer})
		s.Require().False(applied)
		s.Require().True(s.approve(cid, newServicer))
		s.Require().Equal([]string{newServicer}, s.roleAddresses(key, types.RegistryRole_REGISTRY_ROLE_SERVICER))
	})
}

// TestBehaviorsCombinedPaydownSaleRewarehouse executes a 4-party atomic multi-role proposal
// (paydown WL1 + sale Inv1->Inv2 + re-warehouse with WL2) in one proposal. The outgoing warehouse opens
// it, since it is the only counterparty with existing authority over all three roles.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) TestBehaviorsCombinedPaydownSaleRewarehouse() {
	inv1, inv2, wl1, wl2 := genAddr(), genAddr(), genAddr(), genAddr()
	key := s.registerWithRoles("combined-4party", []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER, Addresses: []string{inv1}},
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{wl1}},
		{Role: types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_LIEN, Addresses: []string{wl1}},
	})

	msg := &types.MsgProposeRoleChange{
		Signer: inv1,
		Key:    key,
		RoleUpdates: []types.RoleUpdate{
			{Role: types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER, Addresses: []string{inv2}},
			{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{wl2}},
			{Role: types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_LIEN, Addresses: []string{wl2}},
		},
		Memo: "settlement:combined-deal-1",
	}
	_, err := s.msgServer.ProposeRoleChange(s.ctx, msg)
	s.Require().ErrorContains(err, "no existing authority over role CONTROLLER")
	msg.Signer = wl1
	resp, err := s.msgServer.ProposeRoleChange(s.ctx, msg)
	s.Require().NoError(err)
	s.Require().False(resp.Applied)

	s.Require().False(s.approve(resp.ChangeId, inv1))
	s.Require().False(s.approve(resp.ChangeId, inv2))
	s.Require().True(s.approve(resp.ChangeId, wl2))

	s.Require().Equal([]string{inv2}, s.roleAddresses(key, types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER))
	s.Require().Equal([]string{wl2}, s.roleAddresses(key, types.RegistryRole_REGISTRY_ROLE_CONTROLLER))
	s.Require().Equal([]string{wl2}, s.roleAddresses(key, types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_LIEN))
}

// TestAllParticipantPoliciesCoexist confirms the full set validates and persists together.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) TestAllParticipantPoliciesCoexist() {
	got, err := s.registryKeeper.GetRegistryClass(s.ctx, exampleClassID)
	s.Require().NoError(err)
	s.Require().NotNil(got)
	s.Require().Len(got.RoleAuthorizations, len(participantRoleAuthorizations()))
}

// TestMalformedPolicyRejected verifies the deepened create-time validation rejects malformed
// authorization paths instead of letting them fail closed only at evaluation time.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) TestMalformedPolicyRejected() {
	cases := []struct {
		name    string
		auth    types.RoleAuthorization
		errPart string
	}{
		{
			name: "nft_role with NEW assignment",
			auth: types.RoleAuthorization{
				Role: types.RegistryRole_REGISTRY_ROLE_SERVICER,
				Authorizations: []*types.Authorization{{
					Description: "bad",
					Signatures: []*types.SignatureRequirement{
						sigReqAll(raNft(types.NftRole_NFT_ROLE_NFT_OWNER, types.Assignment_ASSIGNMENT_NEW)),
					},
				}},
			},
			errPart: "nft_role may only be used with a CURRENT*",
		},
		{
			name: "missing role selector",
			auth: types.RoleAuthorization{
				Role: types.RegistryRole_REGISTRY_ROLE_SERVICER,
				Authorizations: []*types.Authorization{{
					Description: "bad",
					Signatures: []*types.SignatureRequirement{
						{Type: types.SignatureType_SIGNATURE_TYPE_REQUIRED_ALL, Roles: []*types.RoleAssignment{
							{Assignment: types.Assignment_ASSIGNMENT_CURRENT},
						}},
					},
				}},
			},
			errPart: "a role selector",
		},
		{
			name: "unspecified signature type",
			auth: types.RoleAuthorization{
				Role: types.RegistryRole_REGISTRY_ROLE_SERVICER,
				Authorizations: []*types.Authorization{{
					Description: "bad",
					Signatures: []*types.SignatureRequirement{
						{Roles: []*types.RoleAssignment{raRegistry(types.RegistryRole_REGISTRY_ROLE_CONTROLLER, types.Assignment_ASSIGNMENT_CURRENT)}},
					},
				}},
			},
			errPart: "type",
		},
		{
			name: "authorization path with no signature requirements",
			auth: types.RoleAuthorization{
				Role:           types.RegistryRole_REGISTRY_ROLE_SERVICER,
				Authorizations: []*types.Authorization{{Description: "empty"}},
			},
			errPart: "at least one signature requirement",
		},
	}

	for _, tc := range cases {
		s.Run(tc.name, func() {
			_, err := s.msgServer.CreateRegistryClass(s.ctx, &types.MsgCreateRegistryClass{
				Signer:             s.maintainer,
				RegistryClassId:    "bad-" + tc.name,
				AssetClassId:       s.nftClass.Id,
				Maintainer:         s.maintainer,
				RoleAuthorizations: []types.RoleAuthorization{tc.auth},
			})
			s.Require().Error(err)
			s.Require().ErrorContains(err, tc.errPart)
		})
	}
}

// TestExampleFixtureInSync verifies the committed example fixture proto-JSON decodes to exactly the
// participant policies built in code. Set REGEN_EXAMPLE_FIXTURE=1 to (re)generate the fixture file.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) TestExampleFixtureInSync() {
	path := filepath.Join("..", "spec", "examples", "example_registry_class.json")

	want := types.RegistryClass{
		RegistryClassId:    exampleClassID,
		AssetClassId:       "loan.asset",
		Maintainer:         "pb1maintainerplaceholder0000000000000000000",
		RoleAuthorizations: participantRoleAuthorizations(),
	}

	if os.Getenv("REGEN_EXAMPLE_FIXTURE") == "1" {
		bz, err := s.app.AppCodec().MarshalJSON(&want)
		s.Require().NoError(err)
		s.Require().NoError(os.WriteFile(path, append(bz, '\n'), 0o644))
	}

	bz, err := os.ReadFile(path)
	s.Require().NoError(err, "example fixture missing; run with REGEN_EXAMPLE_FIXTURE=1 to generate")

	var got types.RegistryClass
	s.Require().NoError(s.app.AppCodec().UnmarshalJSON(bz, &got))
	s.Require().Equal(want.RoleAuthorizations, got.RoleAuthorizations,
		"example fixture is out of sync with code; run with REGEN_EXAMPLE_FIXTURE=1 to regenerate")
}

// --- Participant policy builders (match the target production signing matrix) --------------------

// participantRoleAuthorizations returns the full set of target participant role policies:
//   - No unilateral maintainer paths on Controller or Lien Owner.
//   - Co-signed foreclosure (Secured Party + Maintainer + New Holder).
//   - Co-signed recovery for Servicer / Sub-servicer, Controller, Lien Owner, and Secured Parties.
//   - 3-step waterfall [Controller, Lien Owner, NFT_ROLE_NFT_OWNER] on Servicer, Sub-servicer, and Pledgee.
//   - No NFT-owner fallback on empty Originator, Lien Owner, Controller, or Secured Parties.
func participantRoleAuthorizations() []types.RoleAuthorization {
	return []types.RoleAuthorization{
		originatorPolicy(),
		lienOwnerPolicy(),
		controllerPolicy(),
		securedPartyForLienPolicy(),
		securedPartyForEnotePolicy(),
		pledgeePolicy(),
		servicerPolicy(),
		subservicerPolicy(),
	}
}

func controllerLienOrOwnerPriority() *types.RoleAssignment {
	return raPriority(types.Assignment_ASSIGNMENT_CURRENT,
		rpRegistry(types.RegistryRole_REGISTRY_ROLE_CONTROLLER),
		rpRegistry(types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER),
		rpNft(types.NftRole_NFT_ROLE_NFT_OWNER),
	)
}

func originatorPolicy() types.RoleAuthorization {
	return types.RoleAuthorization{
		Role: types.RegistryRole_REGISTRY_ROLE_ORIGINATOR,
		Authorizations: []*types.Authorization{
			{
				Description: "Assign originator (requires current and new originator approval)",
				Signatures: []*types.SignatureRequirement{
					sigReqAll(raRegistry(types.RegistryRole_REGISTRY_ROLE_ORIGINATOR, types.Assignment_ASSIGNMENT_CURRENT)),
					sigReqAllIfSet(raRegistry(types.RegistryRole_REGISTRY_ROLE_ORIGINATOR, types.Assignment_ASSIGNMENT_NEW)),
				},
			},
			{
				Description: "Onboarding error correction (maintainer + new originator if setting)",
				Signatures: []*types.SignatureRequirement{
					sigReqAll(raRegistryClass(types.RegistryClassRole_REGISTRY_CLASS_ROLE_MAINTAINER, types.Assignment_ASSIGNMENT_CURRENT)),
					sigReqAllIfSet(raRegistry(types.RegistryRole_REGISTRY_ROLE_ORIGINATOR, types.Assignment_ASSIGNMENT_NEW)),
				},
			},
		},
	}
}

func lienOwnerPolicy() types.RoleAuthorization {
	return types.RoleAuthorization{
		Role: types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER,
		Authorizations: []*types.Authorization{
			{
				Description: "Transfer requiring current lien owner approval",
				Signatures: []*types.SignatureRequirement{
					sigReqAll(raRegistry(types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER, types.Assignment_ASSIGNMENT_CURRENT)),
					sigReqAllIfSet(
						raRegistry(types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_LIEN, types.Assignment_ASSIGNMENT_CURRENT),
						raRegistry(types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER, types.Assignment_ASSIGNMENT_NEW),
					),
				},
			},
			{
				Description: "Foreclosure: Secured Party for Lien + Maintainer + New Lien Owner",
				Signatures: []*types.SignatureRequirement{
					sigReqAll(
						raRegistry(types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_LIEN, types.Assignment_ASSIGNMENT_CURRENT),
						raRegistryClass(types.RegistryClassRole_REGISTRY_CLASS_ROLE_MAINTAINER, types.Assignment_ASSIGNMENT_CURRENT),
						raRegistry(types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER, types.Assignment_ASSIGNMENT_NEW),
					),
				},
			},
			{
				Description: "Recovery / mistaken transfer correction: Maintainer + New Lien Owner",
				Signatures: []*types.SignatureRequirement{
					sigReqAll(
						raRegistryClass(types.RegistryClassRole_REGISTRY_CLASS_ROLE_MAINTAINER, types.Assignment_ASSIGNMENT_CURRENT),
						raRegistry(types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER, types.Assignment_ASSIGNMENT_NEW),
					),
				},
			},
		},
	}
}

func controllerPolicy() types.RoleAuthorization {
	return types.RoleAuthorization{
		Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER,
		Authorizations: []*types.Authorization{
			{
				Description: "Transfer requiring current controller approval",
				Signatures: []*types.SignatureRequirement{
					sigReqAll(raRegistry(types.RegistryRole_REGISTRY_ROLE_CONTROLLER, types.Assignment_ASSIGNMENT_CURRENT)),
					sigReqAllIfSet(
						raRegistry(types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_ENOTE, types.Assignment_ASSIGNMENT_CURRENT),
						raRegistry(types.RegistryRole_REGISTRY_ROLE_CONTROLLER, types.Assignment_ASSIGNMENT_NEW),
					),
				},
			},
			{
				Description: "Foreclosure: Secured Party for eNote + Maintainer + New Controller",
				Signatures: []*types.SignatureRequirement{
					sigReqAll(
						raRegistry(types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_ENOTE, types.Assignment_ASSIGNMENT_CURRENT),
						raRegistryClass(types.RegistryClassRole_REGISTRY_CLASS_ROLE_MAINTAINER, types.Assignment_ASSIGNMENT_CURRENT),
						raRegistry(types.RegistryRole_REGISTRY_ROLE_CONTROLLER, types.Assignment_ASSIGNMENT_NEW),
					),
				},
			},
			{
				Description: "Recovery / mistaken transfer correction: Maintainer + New Controller",
				Signatures: []*types.SignatureRequirement{
					sigReqAll(
						raRegistryClass(types.RegistryClassRole_REGISTRY_CLASS_ROLE_MAINTAINER, types.Assignment_ASSIGNMENT_CURRENT),
						raRegistry(types.RegistryRole_REGISTRY_ROLE_CONTROLLER, types.Assignment_ASSIGNMENT_NEW),
					),
				},
			},
		},
	}
}

func securedPartyForLienPolicy() types.RoleAuthorization {
	return types.RoleAuthorization{
		Role: types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_LIEN,
		Authorizations: []*types.Authorization{
			{
				Description: "Update by current lien owner",
				Signatures: []*types.SignatureRequirement{
					sigReqAll(raRegistry(types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER, types.Assignment_ASSIGNMENT_CURRENT)),
					sigReqAllIfSet(
						raRegistry(types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_LIEN, types.Assignment_ASSIGNMENT_CURRENT),
						raRegistry(types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_LIEN, types.Assignment_ASSIGNMENT_NEW),
					),
				},
			},
			{
				Description: "Update by current secured party for lien",
				Signatures: []*types.SignatureRequirement{
					sigReqAll(raRegistry(types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_LIEN, types.Assignment_ASSIGNMENT_CURRENT)),
					sigReqAllIfSet(raRegistry(types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_LIEN, types.Assignment_ASSIGNMENT_NEW)),
				},
			},
			{
				Description: "Recovery / mistaken assignment correction: Maintainer + New Secured Party for Lien (if setting)",
				Signatures: []*types.SignatureRequirement{
					sigReqAll(raRegistryClass(types.RegistryClassRole_REGISTRY_CLASS_ROLE_MAINTAINER, types.Assignment_ASSIGNMENT_CURRENT)),
					sigReqAllIfSet(raRegistry(types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_LIEN, types.Assignment_ASSIGNMENT_NEW)),
				},
			},
		},
	}
}

func securedPartyForEnotePolicy() types.RoleAuthorization {
	return types.RoleAuthorization{
		Role: types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_ENOTE,
		Authorizations: []*types.Authorization{
			{
				Description: "Update by current controller",
				Signatures: []*types.SignatureRequirement{
					sigReqAll(raRegistry(types.RegistryRole_REGISTRY_ROLE_CONTROLLER, types.Assignment_ASSIGNMENT_CURRENT)),
					sigReqAllIfSet(
						raRegistry(types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_ENOTE, types.Assignment_ASSIGNMENT_CURRENT),
						raRegistry(types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_ENOTE, types.Assignment_ASSIGNMENT_NEW),
					),
				},
			},
			{
				Description: "Update by current secured party for eNote",
				Signatures: []*types.SignatureRequirement{
					sigReqAll(raRegistry(types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_ENOTE, types.Assignment_ASSIGNMENT_CURRENT)),
					sigReqAllIfSet(raRegistry(types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_ENOTE, types.Assignment_ASSIGNMENT_NEW)),
				},
			},
			{
				Description: "Recovery / mistaken assignment correction: Maintainer + New Secured Party for eNote (if setting)",
				Signatures: []*types.SignatureRequirement{
					sigReqAll(raRegistryClass(types.RegistryClassRole_REGISTRY_CLASS_ROLE_MAINTAINER, types.Assignment_ASSIGNMENT_CURRENT)),
					sigReqAllIfSet(raRegistry(types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_ENOTE, types.Assignment_ASSIGNMENT_NEW)),
				},
			},
		},
	}
}

func pledgeePolicy() types.RoleAuthorization {
	return types.RoleAuthorization{
		Role: types.RegistryRole_REGISTRY_ROLE_PLEDGEE,
		Authorizations: []*types.Authorization{{
			Description: "Update pledgee with controller, lien owner, or NFT owner approval",
			Signatures: []*types.SignatureRequirement{
				sigReqAll(controllerLienOrOwnerPriority()),
				sigReqAllIfSet(
					raRegistry(types.RegistryRole_REGISTRY_ROLE_PLEDGEE, types.Assignment_ASSIGNMENT_CURRENT),
					raRegistry(types.RegistryRole_REGISTRY_ROLE_PLEDGEE, types.Assignment_ASSIGNMENT_NEW),
				),
			},
		}},
	}
}

func servicerPolicy() types.RoleAuthorization {
	return types.RoleAuthorization{
		Role: types.RegistryRole_REGISTRY_ROLE_SERVICER,
		Authorizations: []*types.Authorization{
			{
				Description: "Update servicer with controller/lien owner/NFT owner approval",
				Signatures: []*types.SignatureRequirement{
					sigReqAll(controllerLienOrOwnerPriority()),
					sigReqAllIfSet(
						raPriority(types.Assignment_ASSIGNMENT_CURRENT,
							rpRegistry(types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_ENOTE),
							rpRegistry(types.RegistryRole_REGISTRY_ROLE_PLEDGEE),
						),
						raRegistry(types.RegistryRole_REGISTRY_ROLE_SERVICER, types.Assignment_ASSIGNMENT_CURRENT),
						raRegistry(types.RegistryRole_REGISTRY_ROLE_SERVICER, types.Assignment_ASSIGNMENT_NEW),
					),
				},
			},
			{
				Description: "Recovery of unresponsive/terminated servicer (authority + secured party if set + maintainer + new servicer)",
				Signatures: []*types.SignatureRequirement{
					sigReqAll(
						controllerLienOrOwnerPriority(),
						raRegistryClass(types.RegistryClassRole_REGISTRY_CLASS_ROLE_MAINTAINER, types.Assignment_ASSIGNMENT_CURRENT),
					),
					sigReqAllIfSet(
						raPriority(types.Assignment_ASSIGNMENT_CURRENT,
							rpRegistry(types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_ENOTE),
							rpRegistry(types.RegistryRole_REGISTRY_ROLE_PLEDGEE),
						),
						raRegistry(types.RegistryRole_REGISTRY_ROLE_SERVICER, types.Assignment_ASSIGNMENT_NEW),
					),
				},
			},
		},
	}
}

func subservicerPolicy() types.RoleAuthorization {
	return types.RoleAuthorization{
		Role: types.RegistryRole_REGISTRY_ROLE_SUBSERVICER,
		Authorizations: []*types.Authorization{
			{
				Description: "Update sub-servicer with controller/lien owner/NFT owner and servicer approval",
				Signatures: []*types.SignatureRequirement{
					sigReqAll(
						controllerLienOrOwnerPriority(),
						raRegistry(types.RegistryRole_REGISTRY_ROLE_SERVICER, types.Assignment_ASSIGNMENT_CURRENT),
					),
					sigReqAllIfSet(
						raPriority(types.Assignment_ASSIGNMENT_CURRENT,
							rpRegistry(types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_ENOTE),
							rpRegistry(types.RegistryRole_REGISTRY_ROLE_PLEDGEE),
						),
						raRegistry(types.RegistryRole_REGISTRY_ROLE_SUBSERVICER, types.Assignment_ASSIGNMENT_CURRENT),
						raRegistry(types.RegistryRole_REGISTRY_ROLE_SUBSERVICER, types.Assignment_ASSIGNMENT_NEW),
					),
				},
			},
			{
				Description: "Recovery of unresponsive servicer/sub-servicer (authority + secured party if set + maintainer + new sub-servicer)",
				Signatures: []*types.SignatureRequirement{
					sigReqAll(
						controllerLienOrOwnerPriority(),
						raRegistryClass(types.RegistryClassRole_REGISTRY_CLASS_ROLE_MAINTAINER, types.Assignment_ASSIGNMENT_CURRENT),
					),
					sigReqAllIfSet(
						raPriority(types.Assignment_ASSIGNMENT_CURRENT,
							rpRegistry(types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_ENOTE),
							rpRegistry(types.RegistryRole_REGISTRY_ROLE_PLEDGEE),
						),
						raRegistry(types.RegistryRole_REGISTRY_ROLE_SUBSERVICER, types.Assignment_ASSIGNMENT_NEW),
					),
				},
			},
		},
	}
}

// --- terse builder helpers ----------------------------------------------------------------------

func sigReqAll(roles ...*types.RoleAssignment) *types.SignatureRequirement {
	return &types.SignatureRequirement{Type: types.SignatureType_SIGNATURE_TYPE_REQUIRED_ALL, Roles: roles}
}

func sigReqAllIfSet(roles ...*types.RoleAssignment) *types.SignatureRequirement {
	return &types.SignatureRequirement{Type: types.SignatureType_SIGNATURE_TYPE_REQUIRED_ALL_IF_SET, Roles: roles}
}

func raRegistry(role types.RegistryRole, assignment types.Assignment) *types.RoleAssignment {
	return &types.RoleAssignment{
		RoleSelector: &types.RoleAssignment_RegistryRole{RegistryRole: role},
		Assignment:   assignment,
	}
}

func raNft(nftRole types.NftRole, assignment types.Assignment) *types.RoleAssignment {
	return &types.RoleAssignment{
		RoleSelector: &types.RoleAssignment_NftRole{NftRole: nftRole},
		Assignment:   assignment,
	}
}

func raPriority(assignment types.Assignment, entries ...*types.RolePriorityEntry) *types.RoleAssignment {
	return &types.RoleAssignment{
		RoleSelector: &types.RoleAssignment_RolePriority{RolePriority: &types.RolePriority{Entries: entries}},
		Assignment:   assignment,
	}
}

func raRegistryClass(classRole types.RegistryClassRole, assignment types.Assignment) *types.RoleAssignment {
	return &types.RoleAssignment{
		RoleSelector: &types.RoleAssignment_RegistryClassRole{RegistryClassRole: classRole},
		Assignment:   assignment,
	}
}

func rpRegistry(role types.RegistryRole) *types.RolePriorityEntry {
	return &types.RolePriorityEntry{Role: &types.RolePriorityEntry_RegistryRole{RegistryRole: role}}
}

func rpNft(nftRole types.NftRole) *types.RolePriorityEntry {
	return &types.RolePriorityEntry{Role: &types.RolePriorityEntry_NftRole{NftRole: nftRole}}
}
