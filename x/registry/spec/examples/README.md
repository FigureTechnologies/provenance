# Registry class examples

This directory holds example registry classes that can be created with the registry CLI.

## `example_registry_class.json`

A complete example registry class expressing the participant role policies as ordinary `role_authorizations` data: Originator, Lien Owner (with co-signed foreclosure and recovery), Controller (with co-signed foreclosure and recovery), Secured Party for Lien (with recovery), Secured Party for eNote (with recovery), Pledgee, Servicer (with unresponsive-servicer recovery), and Sub-servicer (with recovery).

Key policy properties:
- **No unilateral maintainer path on `Controller` or `Lien Owner`:** foreclosure requires `Current Secured Party + Maintainer + New Holder`, and mistaken-transfer recovery requires `Maintainer + New Holder` (all maintainer-authorized paths require a non-blank `reason`).
- **Pooled-loan waterfall:** `Servicer`, `Sub-servicer`, and `Pledgee` use `role_priority: [Controller, Lien Owner, NFT_ROLE_NFT_OWNER]` so pooled eNote loans and pooled HELOCs do not require a non-signing pool marker to sign.
- **No empty-role `NFT_ROLE_NFT_OWNER` fallback on instrument roles:** `Originator`, `Lien Owner`, `Controller`, `Secured Party for Lien`, and `Secured Party for eNote` do not fall back to the NFT owner when empty, preventing silent re-activation of deactivated instruments.
- **Deny by omission:** roles omitted from a registry class (such as `Controller` on a lien-only HELOC class, or `Lien Owner` on an eNote-only class) are denied rather than falling back to NFT-owner authorization.

The maintainer paths use the `registry_class_role` selector:

```json
{"registry_class_role": "REGISTRY_CLASS_ROLE_MAINTAINER", "assignment": "ASSIGNMENT_CURRENT"}
```

This selector grants no authority on its own; the maintainer can only act on roles whose policies include it, and every maintainer-authorized change must provide a non-blank `reason`.
It resolves to the maintainer of the entry's registry class, can only be used with the `ASSIGNMENT_CURRENT*` assignments, and cannot be used in the module params policies.

These policies are evaluated by the registry's authorization engine; none of them are hard-coded into the chain.
A maintainer installs them per asset class:

```bash
provenanced tx registry create-registry-class example_registry_class.json --from <maintainer-key>
```

Before submitting, set `registry_class_id`, `asset_class_id`, and `maintainer` to your values (the `maintainer` must equal the `--from` signer, or it can be omitted to default to that signer).

The file is kept in sync with the policy builders in `x/registry/keeper/participant_role_policies_acceptance_test.go`; regenerate it with:

```bash
REGEN_EXAMPLE_FIXTURE=1 go test -mod=readonly ./x/registry/keeper/ -run TestParticipantRolePoliciesAcceptanceTestSuite/TestExampleFixtureInSync
```
