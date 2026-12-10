package types

import (
	"fmt"

	"github.com/provenance-io/provenance/internal/provutils"
)

// Validate returns an error if this SignatureType is not a defined enum entry, or is unspecified.
func (t SignatureType) Validate() error {
	if err := provutils.EnumValidateExists(t, SignatureType_name); err != nil {
		return err
	}
	if t == SignatureType_SIGNATURE_TYPE_UNSPECIFIED {
		return fmt.Errorf("cannot be unspecified")
	}
	return nil
}

// Validate returns an error if this NftRole is not a defined enum entry, or is unspecified.
func (r NftRole) Validate() error {
	if err := provutils.EnumValidateExists(r, NftRole_name); err != nil {
		return err
	}
	if r == NftRole_NFT_ROLE_UNSPECIFIED {
		return fmt.Errorf("cannot be unspecified")
	}
	return nil
}

// Validate returns an error if this RegistryClassRole is not a defined enum entry, or is unspecified.
func (r RegistryClassRole) Validate() error {
	if err := provutils.EnumValidateExists(r, RegistryClassRole_name); err != nil {
		return err
	}
	if r == RegistryClassRole_REGISTRY_CLASS_ROLE_UNSPECIFIED {
		return fmt.Errorf("cannot be unspecified")
	}
	return nil
}

// Validate returns an error if this Assignment is not a defined enum entry, or is unspecified.
func (a Assignment) Validate() error {
	if err := provutils.EnumValidateExists(a, Assignment_name); err != nil {
		return err
	}
	if a == Assignment_ASSIGNMENT_UNSPECIFIED {
		return fmt.Errorf("cannot be unspecified")
	}
	return nil
}

// IsCurrent reports whether this assignment resolves currently-held addresses (the CURRENT* family)
// rather than incoming new addresses (the NEW* family). NftRole selectors are only valid with the
// CURRENT* family because the registry module cannot assign NFT-module roles.
func (a Assignment) IsCurrent() bool {
	switch a {
	case Assignment_ASSIGNMENT_CURRENT,
		Assignment_ASSIGNMENT_CURRENT_ALL,
		Assignment_ASSIGNMENT_CURRENT_ANY:
		return true
	default:
		return false
	}
}

// IsNew reports whether this assignment resolves incoming new addresses (the NEW* family).
func (a Assignment) IsNew() bool {
	switch a {
	case Assignment_ASSIGNMENT_NEW,
		Assignment_ASSIGNMENT_NEW_ANY,
		Assignment_ASSIGNMENT_NEW_ALL:
		return true
	default:
		return false
	}
}

// ControllerRoleAuthorizations returns an example CONTROLLER authorization policy.
// This is NOT the default chain behavior: by default the registry module has no role policies and
// every role change falls back to legacy NFT-owner authorization. This policy set is provided as a
// reusable example that governance can install via MsgUpdateParams, or that a registry-class
// maintainer can adopt for an asset class.
func ControllerRoleAuthorizations() []RoleAuthorization {
	return []RoleAuthorization{
		controllerRoleAuthorization(),
	}
}

// RoleAuthorizationMapFrom builds a map of RegistryRole → RoleAuthorization from the given slice.
// The last entry wins if a role appears more than once.
func RoleAuthorizationMapFrom(auths []RoleAuthorization) map[RegistryRole]RoleAuthorization {
	m := make(map[RegistryRole]RoleAuthorization, len(auths))
	for _, a := range auths {
		m[a.Role] = a
	}
	return m
}

// SingleAddressRoles returns the registry roles that the given policies read with ASSIGNMENT_CURRENT,
// directly or through a role_priority chain. ASSIGNMENT_CURRENT requires the role to have exactly one
// address, so a role in the result must never have more than one, or every authorization path that
// reads it fails.
func SingleAddressRoles(roleAuths map[RegistryRole]RoleAuthorization) map[RegistryRole]bool {
	roles := make(map[RegistryRole]bool)
	for _, roleAuth := range roleAuths {
		for _, auth := range roleAuth.Authorizations {
			if auth == nil {
				continue
			}
			for _, req := range auth.Signatures {
				if req == nil {
					continue
				}
				for _, ra := range req.Roles {
					if ra == nil || ra.Assignment != Assignment_ASSIGNMENT_CURRENT {
						continue
					}
					switch sel := ra.RoleSelector.(type) {
					case *RoleAssignment_RegistryRole:
						roles[sel.RegistryRole] = true
					case *RoleAssignment_RolePriority:
						if sel.RolePriority == nil {
							continue
						}
						for _, e := range sel.RolePriority.Entries {
							if r, ok := e.GetRole().(*RolePriorityEntry_RegistryRole); ok {
								roles[r.RegistryRole] = true
							}
						}
					}
				}
			}
		}
	}
	return roles
}

// controllerRoleAuthorization defines the CONTROLLER role authorization policy.
//
// A Controller update requires all of the following to sign:
//   - the current controller (or the NFT owner if no controller is set);
//   - the current Secured Party for eNote, if one is set;
//   - the incoming new controller.
//
// The current controller's signature is always required: there is no path that lets any other
// party assume control unilaterally.
func controllerRoleAuthorization() RoleAuthorization {
	return RoleAuthorization{
		Role: RegistryRole_REGISTRY_ROLE_CONTROLLER,
		Authorizations: []*Authorization{
			{
				Description: "Transfer requiring current controller approval",
				Signatures: []*SignatureRequirement{
					{
						// The current authority (controller if set, otherwise NFT owner) must sign.
						Type: SignatureType_SIGNATURE_TYPE_REQUIRED_ALL,
						Roles: []*RoleAssignment{
							{
								RoleSelector: &RoleAssignment_RolePriority{
									RolePriority: &RolePriority{
										Entries: []*RolePriorityEntry{
											{Role: &RolePriorityEntry_RegistryRole{RegistryRole: RegistryRole_REGISTRY_ROLE_CONTROLLER}},
											{Role: &RolePriorityEntry_NftRole{NftRole: NftRole_NFT_ROLE_NFT_OWNER}},
										},
									},
								},
								Assignment: Assignment_ASSIGNMENT_CURRENT,
							},
						},
					},
					{
						// The current Secured Party for eNote must sign (if set).
						// The new/incoming controller must sign (if being assigned).
						Type: SignatureType_SIGNATURE_TYPE_REQUIRED_ALL_IF_SET,
						Roles: []*RoleAssignment{
							{
								RoleSelector: &RoleAssignment_RegistryRole{RegistryRole: RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_ENOTE},
								Assignment:   Assignment_ASSIGNMENT_CURRENT,
							},
							{
								RoleSelector: &RoleAssignment_RegistryRole{RegistryRole: RegistryRole_REGISTRY_ROLE_CONTROLLER},
								Assignment:   Assignment_ASSIGNMENT_NEW,
							},
						},
					},
				},
			},
		},
	}
}
