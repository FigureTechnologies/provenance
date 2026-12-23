package keeper

import (
	"context"
	"fmt"
	"strings"

	"github.com/provenance-io/provenance/x/registry/types"
)

// resolveRegistryRoleAddresses returns the addresses for a registry role under the given
// assignment. CURRENT* variants resolve the addresses currently held for the role; NEW* variants
// resolve the incoming new addresses.
//
// The singular ASSIGNMENT_CURRENT and ASSIGNMENT_NEW variants are documented to resolve exactly
// one address and return an error if more than one would resolve.
func (k Keeper) resolveRegistryRoleAddresses(entry *types.RegistryEntry, role types.RegistryRole, assignment types.Assignment, newAddrs []string) ([]string, bool, error) {
	switch assignment {
	case types.Assignment_ASSIGNMENT_CURRENT,
		types.Assignment_ASSIGNMENT_CURRENT_ALL,
		types.Assignment_ASSIGNMENT_CURRENT_ANY:
		var current []string
		for _, re := range entry.Roles {
			if re.Role == role {
				current = re.Addresses
				break
			}
		}
		if assignment == types.Assignment_ASSIGNMENT_CURRENT && len(current) > 1 {
			return nil, false, types.NewErrCodeUnauthorized(
				fmt.Sprintf("ASSIGNMENT_CURRENT for role %s resolved to %d addresses, expected exactly one", role.ShortString(), len(current)),
			)
		}
		return current, len(current) > 0, nil
	case types.Assignment_ASSIGNMENT_NEW,
		types.Assignment_ASSIGNMENT_NEW_ALL,
		types.Assignment_ASSIGNMENT_NEW_ANY:
		if assignment == types.Assignment_ASSIGNMENT_NEW && len(newAddrs) > 1 {
			return nil, false, types.NewErrCodeUnauthorized(
				fmt.Sprintf("ASSIGNMENT_NEW for role %s resolved to %d addresses, expected exactly one", role.ShortString(), len(newAddrs)),
			)
		}
		return newAddrs, len(newAddrs) > 0, nil
	default:
		// Fail closed: an unspecified/unknown assignment is a policy misconfiguration and must not
		// silently skip a required signature check.
		return nil, false, types.NewErrCodeUnauthorized(
			fmt.Sprintf("unsupported assignment %s for role %s", assignment.String(), role.ShortString()),
		)
	}
}

// resolveNFTRoleAddresses returns the address(es) for an NFT-module role (e.g. the NFT owner).
// NftRole is read-only from the registry's perspective and may only be used with the
// ASSIGNMENT_CURRENT* variants; any other assignment is a policy misconfiguration and returns an
// error.
func (k Keeper) resolveNFTRoleAddresses(ctx context.Context, entry *types.RegistryEntry, nftRole types.NftRole, assignment types.Assignment) ([]string, bool, error) {
	switch assignment {
	case types.Assignment_ASSIGNMENT_CURRENT,
		types.Assignment_ASSIGNMENT_CURRENT_ALL,
		types.Assignment_ASSIGNMENT_CURRENT_ANY:
		// NftRole is only valid with the CURRENT* assignment variants.
	default:
		return nil, false, types.NewErrCodeUnauthorized(
			fmt.Sprintf("NftRole may only be used with ASSIGNMENT_CURRENT* variants, got %s", assignment.String()),
		)
	}

	switch nftRole {
	case types.NftRole_NFT_ROLE_NFT_OWNER:
		owner := k.GetNFTOwner(ctx, &entry.Key.AssetClassId, &entry.Key.NftId)
		if len(owner) == 0 {
			return nil, false, nil
		}
		return []string{owner.String()}, true, nil
	default:
		// Fail closed: an unspecified/unknown NftRole is a policy misconfiguration and must not
		// silently skip a required signature check.
		return nil, false, types.NewErrCodeUnauthorized(
			fmt.Sprintf("unsupported NftRole %s", nftRole.String()),
		)
	}
}

// resolveRegistryClassRoleAddresses returns the address for a registry class role (e.g. the
// maintainer of the entry's registry class). RegistryClassRole is read-only from the registry's
// perspective and may only be used with the ASSIGNMENT_CURRENT* variants. Resolution fails closed:
// an entry without a resolvable registry class (or maintainer) returns an error rather than
// resolving to no address, so it can never be skipped by an *_IF_SET requirement.
func (k Keeper) resolveRegistryClassRoleAddresses(ctx context.Context, entry *types.RegistryEntry, classRole types.RegistryClassRole, assignment types.Assignment) ([]string, bool, error) {
	if !assignment.IsCurrent() {
		return nil, false, types.NewErrCodeUnauthorized(
			fmt.Sprintf("RegistryClassRole may only be used with ASSIGNMENT_CURRENT* variants, got %s", assignment.String()),
		)
	}

	switch classRole {
	case types.RegistryClassRole_REGISTRY_CLASS_ROLE_MAINTAINER:
		maintainer, err := k.registryClassMaintainer(ctx, entry)
		if err != nil {
			return nil, false, err
		}
		return []string{maintainer}, true, nil
	default:
		// Fail closed: an unspecified/unknown RegistryClassRole is a policy misconfiguration and must
		// not silently skip a required signature check.
		return nil, false, types.NewErrCodeUnauthorized(
			fmt.Sprintf("unsupported RegistryClassRole %s", classRole.String()),
		)
	}
}

// resolveRolePriorityAddresses iterates priority entries and returns addresses from the first
// non-empty role that exists, implementing the "first match wins" fallback chain.
func (k Keeper) resolveRolePriorityAddresses(ctx context.Context, entry *types.RegistryEntry, rp *types.RolePriority, assignment types.Assignment, newAddrs []string) ([]string, bool, error) {
	if rp == nil {
		// Fail closed: a missing chain is a policy misconfiguration and must not be skipped.
		return nil, false, types.NewErrCodeUnauthorized("role_priority is not set")
	}
	for _, e := range rp.Entries {
		switch r := e.GetRole().(type) {
		case *types.RolePriorityEntry_RegistryRole:
			addrs, exists, err := k.resolveRegistryRoleAddresses(entry, r.RegistryRole, assignment, newAddrs)
			if err != nil {
				return nil, false, err
			}
			if exists {
				return addrs, true, nil
			}
		case *types.RolePriorityEntry_NftRole:
			addrs, exists, err := k.resolveNFTRoleAddresses(ctx, entry, r.NftRole, assignment)
			if err != nil {
				return nil, false, err
			}
			if exists {
				return addrs, true, nil
			}
		default:
			return nil, false, types.NewErrCodeUnauthorized("role_priority entry has no role set")
		}
	}
	return nil, false, nil
}

// resolveRoleAssignmentAddresses dispatches to the correct resolver based on the role selector type.
func (k Keeper) resolveRoleAssignmentAddresses(ctx context.Context, entry *types.RegistryEntry, ra *types.RoleAssignment, newAddrs []string) ([]string, bool, error) {
	if ra == nil {
		return nil, false, types.NewErrCodeUnauthorized("role assignment is not set")
	}
	switch r := ra.RoleSelector.(type) {
	case *types.RoleAssignment_RegistryRole:
		return k.resolveRegistryRoleAddresses(entry, r.RegistryRole, ra.Assignment, newAddrs)
	case *types.RoleAssignment_NftRole:
		return k.resolveNFTRoleAddresses(ctx, entry, r.NftRole, ra.Assignment)
	case *types.RoleAssignment_RolePriority:
		return k.resolveRolePriorityAddresses(ctx, entry, r.RolePriority, ra.Assignment, newAddrs)
	case *types.RoleAssignment_RegistryClassRole:
		return k.resolveRegistryClassRoleAddresses(ctx, entry, r.RegistryClassRole, ra.Assignment)
	default:
		// Fail closed: an unset/unknown role selector is a policy misconfiguration and must not
		// silently skip a required signature check.
		return nil, false, types.NewErrCodeUnauthorized("role assignment has no role selector set")
	}
}

// assignmentNeedsAnyAddress reports whether an assignment is satisfied by a signature from any one
// of the role's resolved addresses (the *_ANY variants). Every other assignment needs a signature from
// each resolved address; the singular ASSIGNMENT_CURRENT and ASSIGNMENT_NEW resolve at most one.
func assignmentNeedsAnyAddress(assignment types.Assignment) bool {
	return assignment == types.Assignment_ASSIGNMENT_CURRENT_ANY || assignment == types.Assignment_ASSIGNMENT_NEW_ANY
}

// signedRoleAddresses evaluates a role's assignment-level condition against the signers. It returns
// the resolved addresses that signed and whether the condition is satisfied: for the *_ANY
// assignments at least one address must have signed, otherwise every address must have signed. A
// role that resolves to no addresses is never satisfied.
func signedRoleAddresses(addrs []string, assignment types.Assignment, signerSet map[string]bool) ([]string, bool) {
	var signed []string
	for _, addr := range addrs {
		if signerSet[addr] {
			signed = append(signed, addr)
		}
	}
	if assignmentNeedsAnyAddress(assignment) {
		return signed, len(signed) > 0
	}
	return signed, len(addrs) > 0 && len(signed) == len(addrs)
}

// roleAssignmentSignedError returns nil if a role's assignment-level condition is satisfied, or an
// error describing the missing signature(s) otherwise.
func roleAssignmentSignedError(addrs []string, assignment types.Assignment, signerSet map[string]bool) error {
	if _, ok := signedRoleAddresses(addrs, assignment, signerSet); ok {
		return nil
	}
	if assignmentNeedsAnyAddress(assignment) {
		return types.NewErrCodeUnauthorized(fmt.Sprintf("missing required signature from any of %q", addrs))
	}
	var missing []string
	for _, addr := range addrs {
		if !signerSet[addr] {
			missing = append(missing, addr)
		}
	}
	if len(missing) == 1 {
		return types.NewErrCodeUnauthorized(fmt.Sprintf("missing required signature for %q", missing[0]))
	}
	if len(missing) > 1 {
		return types.NewErrCodeUnauthorized(fmt.Sprintf("missing required signatures for %q", missing))
	}
	return types.NewErrCodeUnauthorized("required role resolved to no addresses")
}

// evaluateSignatureRequirement checks whether a single SignatureRequirement is satisfied. Each role
// assignment is first evaluated on its own: an *_ANY assignment needs a signature from at least one
// of the role's addresses, and every other assignment needs signatures from all of them. The
// signature type then combines those per-role results:
//
//   - REQUIRED_ALL: every role must resolve to addresses and be satisfied.
//   - REQUIRED_ALL_IF_SET: every role that resolves to addresses must be satisfied; roles that
//     resolve to no addresses are skipped.
//   - REQUIRED_ANY: at least one role must resolve to addresses and be satisfied.
//   - REQUIRED_ANY_IF_SET: same as REQUIRED_ANY, but passes if no role resolves to any addresses.
//
// For the ANY types, a role that cannot be resolved counts as present but not satisfied, so another
// role in the requirement can still satisfy it; the error is returned only if none does.
// For the ALL types, every failing role is reported in the returned error.
func (k Keeper) evaluateSignatureRequirement(ctx context.Context, entry *types.RegistryEntry, req *types.SignatureRequirement, newAddrs []string, signerSet map[string]bool) error {
	if req == nil {
		// Fail closed: a missing requirement is a policy misconfiguration and must not pass.
		return types.NewErrCodeUnauthorized("signature requirement is not set")
	}
	switch req.Type {
	case types.SignatureType_SIGNATURE_TYPE_REQUIRED_ALL,
		types.SignatureType_SIGNATURE_TYPE_REQUIRED_ALL_IF_SET:
		var errs []error
		for _, ra := range req.Roles {
			addrs, exists, err := k.resolveRoleAssignmentAddresses(ctx, entry, ra, newAddrs)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if !exists || len(addrs) == 0 {
				if req.Type == types.SignatureType_SIGNATURE_TYPE_REQUIRED_ALL_IF_SET {
					continue
				}
				errs = append(errs, types.NewErrCodeUnauthorized("required role resolved to no addresses"))
				continue
			}
			if err = roleAssignmentSignedError(addrs, ra.Assignment, signerSet); err != nil {
				errs = append(errs, err)
			}
		}
		if len(errs) == 1 {
			return errs[0]
		}
		if len(errs) > 1 {
			formats := make([]string, len(errs))
			args := make([]any, len(errs))
			for i, err := range errs {
				formats[i] = "%w"
				args[i] = err
			}
			return fmt.Errorf(strings.Join(formats, "; "), args...)
		}

	case types.SignatureType_SIGNATURE_TYPE_REQUIRED_ANY,
		types.SignatureType_SIGNATURE_TYPE_REQUIRED_ANY_IF_SET:
		hasAnyRole := false
		var firstErr error
		for _, ra := range req.Roles {
			addrs, exists, err := k.resolveRoleAssignmentAddresses(ctx, entry, ra, newAddrs)
			if err != nil {
				hasAnyRole = true
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			if !exists || len(addrs) == 0 {
				continue
			}
			hasAnyRole = true
			if _, ok := signedRoleAddresses(addrs, ra.Assignment, signerSet); ok {
				return nil
			}
		}
		if !hasAnyRole && req.Type == types.SignatureType_SIGNATURE_TYPE_REQUIRED_ANY_IF_SET {
			return nil
		}
		if firstErr != nil {
			return firstErr
		}
		return types.NewErrCodeUnauthorized("no required signature found in any role")

	default:
		// Fail closed: an unspecified/unknown signature type must not be treated as satisfied.
		return types.NewErrCodeUnauthorized(
			fmt.Sprintf("unsupported signature requirement type %s", req.Type.String()),
		)
	}
	return nil
}

// evaluateAuthorization checks whether every SignatureRequirement in an authorization path is
// satisfied. Returns nil if all requirements pass, or an error describing every requirement that
// failed, so a client can see everything missing from the path at once.
func (k Keeper) evaluateAuthorization(ctx context.Context, entry *types.RegistryEntry, auth *types.Authorization, newAddrs []string, signerSet map[string]bool) error {
	if auth == nil {
		// Fail closed: a missing path is a policy misconfiguration and must not authorize anything.
		return types.NewErrCodeUnauthorized("authorization path is not set")
	}
	if len(auth.Signatures) == 0 {
		return types.NewErrCodeUnauthorized("authorization path has no signature requirements")
	}
	var formats []string
	var args []any
	for i, req := range auth.Signatures {
		if err := k.evaluateSignatureRequirement(ctx, entry, req, newAddrs, signerSet); err != nil {
			formats = append(formats, "signature requirement %d: %w")
			args = append(args, i, err)
		}
	}
	if len(formats) == 0 {
		return nil
	}
	// Each failure is wrapped with %w, so errors.Is still matches every one of them.
	return fmt.Errorf(strings.Join(formats, "; "), args...)
}

// ValidateRoleChangeAuthorization validates that the provided signers are authorized to update a
// role on the given entry. It tries each authorization path in the RoleAuthorization; the
// operation is approved as soon as any single path is fully satisfied.
//
// newAddrs contains the addresses being assigned to the role (used for ASSIGNMENT_NEW checks).
// For revoke operations, newAddrs should be nil or empty.
func (k Keeper) ValidateRoleChangeAuthorization(ctx context.Context, roleAuth types.RoleAuthorization, entry *types.RegistryEntry, newAddrs []string, signers []string) error {
	signerSet := make(map[string]bool, len(signers))
	for _, s := range signers {
		signerSet[s] = true
	}

	var pathErrors []string
	for _, auth := range roleAuth.Authorizations {
		if err := k.evaluateAuthorization(ctx, entry, auth, newAddrs, signerSet); err == nil {
			return nil
		} else {
			desc := auth.GetDescription()
			if desc == "" {
				desc = fmt.Sprintf("path %d", len(pathErrors)+1)
			}
			pathErrors = append(pathErrors, fmt.Sprintf("%s: %v", desc, err))
		}
	}

	return types.NewErrCodeUnauthorized(
		fmt.Sprintf("no valid authorization path found for %s: %s", roleAuth.Role.ShortString(), strings.Join(pathErrors, "; ")),
	)
}

// CollectPolicyApprovers returns the set of addresses that the given role authorization policy
// could ever require to sign, resolved against the entry and the addresses being newly assigned.
// These are the only approvers whose signature can contribute to satisfying the policy; any other
// address is, by definition, a no-op approver. Resolution errors from a misconfigured path are
// ignored here (the path simply contributes no eligible addresses).
func (k Keeper) CollectPolicyApprovers(ctx context.Context, roleAuth types.RoleAuthorization, entry *types.RegistryEntry, newAddrs []string) map[string]bool {
	return k.collectPolicyAddresses(ctx, roleAuth, entry, newAddrs, true)
}

// collectExistingAuthorities is like CollectPolicyApprovers, but leaves out the parties that a policy
// only references through the addresses being assigned (ASSIGNMENT_NEW*). Whoever writes a proposal
// picks those addresses, so being one of them is not evidence of any authority over the entry.
func (k Keeper) collectExistingAuthorities(ctx context.Context, roleAuth types.RoleAuthorization, entry *types.RegistryEntry) map[string]bool {
	return k.collectPolicyAddresses(ctx, roleAuth, entry, nil, false)
}

func (k Keeper) collectPolicyAddresses(ctx context.Context, roleAuth types.RoleAuthorization, entry *types.RegistryEntry, newAddrs []string, includeNew bool) map[string]bool {
	out := make(map[string]bool)
	for _, auth := range roleAuth.Authorizations {
		if auth == nil {
			continue
		}
		for _, req := range auth.Signatures {
			if req == nil {
				continue
			}
			for _, ra := range req.Roles {
				if !includeNew && (ra == nil || !ra.Assignment.IsCurrent()) {
					continue
				}
				addrs, _, _ := k.resolveRoleAssignmentAddresses(ctx, entry, ra, newAddrs)
				for _, addr := range addrs {
					out[addr] = true
				}
			}
		}
	}
	return out
}

// resolveRoleAssignmentSigner is like resolveRoleAssignmentAddresses but also returns the concrete
// role name that resolved (used to build EventRoleUpdated.signers). For a role_priority selector it
// returns the first matching priority entry's role name.
func (k Keeper) resolveRoleAssignmentSigner(ctx context.Context, entry *types.RegistryEntry, ra *types.RoleAssignment, newAddrs []string) (string, []string, bool, error) {
	if ra == nil {
		return "", nil, false, nil
	}
	switch r := ra.RoleSelector.(type) {
	case *types.RoleAssignment_RegistryRole:
		addrs, exists, err := k.resolveRegistryRoleAddresses(entry, r.RegistryRole, ra.Assignment, newAddrs)
		return r.RegistryRole.String(), addrs, exists, err
	case *types.RoleAssignment_NftRole:
		addrs, exists, err := k.resolveNFTRoleAddresses(ctx, entry, r.NftRole, ra.Assignment)
		return r.NftRole.String(), addrs, exists, err
	case *types.RoleAssignment_RolePriority:
		if r.RolePriority == nil {
			return "", nil, false, nil
		}
		for _, e := range r.RolePriority.Entries {
			switch pe := e.GetRole().(type) {
			case *types.RolePriorityEntry_RegistryRole:
				addrs, exists, err := k.resolveRegistryRoleAddresses(entry, pe.RegistryRole, ra.Assignment, newAddrs)
				if err != nil {
					return "", nil, false, err
				}
				if exists {
					return pe.RegistryRole.String(), addrs, true, nil
				}
			case *types.RolePriorityEntry_NftRole:
				addrs, exists, err := k.resolveNFTRoleAddresses(ctx, entry, pe.NftRole, ra.Assignment)
				if err != nil {
					return "", nil, false, err
				}
				if exists {
					return pe.NftRole.String(), addrs, true, nil
				}
			}
		}
		return "", nil, false, nil
	case *types.RoleAssignment_RegistryClassRole:
		addrs, exists, err := k.resolveRegistryClassRoleAddresses(ctx, entry, r.RegistryClassRole, ra.Assignment)
		return r.RegistryClassRole.String(), addrs, exists, err
	default:
		return "", nil, false, nil
	}
}

// collectAuthorizationSigners builds the list of RoleSigner entries describing which roles and
// addresses contributed signatures to satisfy the given (already-satisfied) authorization path.
func (k Keeper) collectAuthorizationSigners(ctx context.Context, entry *types.RegistryEntry, auth *types.Authorization, newAddrs []string, signerSet map[string]bool) []types.RoleSigner {
	var signers []types.RoleSigner
	if auth == nil {
		return signers
	}
	for _, req := range auth.Signatures {
		if req == nil {
			continue
		}
		switch req.Type {
		case types.SignatureType_SIGNATURE_TYPE_REQUIRED_ALL,
			types.SignatureType_SIGNATURE_TYPE_REQUIRED_ALL_IF_SET:
			// In a satisfied path every resolved (set) role was satisfied, so report each of them with
			// the addresses that signed for it.
			for _, ra := range req.Roles {
				name, addrs, exists, err := k.resolveRoleAssignmentSigner(ctx, entry, ra, newAddrs)
				if err != nil || !exists || len(addrs) == 0 {
					continue
				}
				if signed, ok := signedRoleAddresses(addrs, ra.Assignment, signerSet); ok {
					signers = append(signers, types.RoleSigner{Role: name, Assignment: ra.Assignment.String(), Addresses: signed})
				}
			}
		case types.SignatureType_SIGNATURE_TYPE_REQUIRED_ANY,
			types.SignatureType_SIGNATURE_TYPE_REQUIRED_ANY_IF_SET:
			// Only the first satisfied role contributed; report the addresses that signed for it.
			for _, ra := range req.Roles {
				name, addrs, exists, err := k.resolveRoleAssignmentSigner(ctx, entry, ra, newAddrs)
				if err != nil || !exists {
					continue
				}
				if signed, ok := signedRoleAddresses(addrs, ra.Assignment, signerSet); ok {
					signers = append(signers, types.RoleSigner{Role: name, Assignment: ra.Assignment.String(), Addresses: signed})
					break
				}
			}
		}
	}
	return signers
}

// CollectSatisfyingSigners finds the first authorization path satisfied by signers and returns the
// RoleSigner entries describing who authorized the change. It returns nil if no path is satisfied
// (e.g. for the legacy NFT-owner fallback, which has no policy).
func (k Keeper) CollectSatisfyingSigners(ctx context.Context, roleAuth types.RoleAuthorization, entry *types.RegistryEntry, newAddrs []string, signers []string) []types.RoleSigner {
	return k.collectSatisfyingSigners(ctx, roleAuth, entry, newAddrs, signers, false)
}

// collectSatisfyingSigners finds a satisfied authorization path and returns its RoleSigner entries.
// When preferNonMaintainer is true, if an earlier satisfied path uses REGISTRY_CLASS_ROLE_MAINTAINER,
// it checks whether a later satisfied path does not require the maintainer before falling back to
// the maintainer path.
func (k Keeper) collectSatisfyingSigners(ctx context.Context, roleAuth types.RoleAuthorization, entry *types.RegistryEntry, newAddrs []string, signers []string, preferNonMaintainer bool) []types.RoleSigner {
	signerSet := make(map[string]bool, len(signers))
	for _, s := range signers {
		signerSet[s] = true
	}
	var maintainerFallback []types.RoleSigner
	for _, auth := range roleAuth.Authorizations {
		if k.evaluateAuthorization(ctx, entry, auth, newAddrs, signerSet) == nil {
			collected := k.collectAuthorizationSigners(ctx, entry, auth, newAddrs, signerSet)
			if preferNonMaintainer && signersUseMaintainer(collected) {
				if maintainerFallback == nil {
					maintainerFallback = collected
				}
				continue
			}
			return collected
		}
	}
	return maintainerFallback
}
