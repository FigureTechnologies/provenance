package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/client/tx"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	govcli "github.com/cosmos/cosmos-sdk/x/gov/client/cli"

	"github.com/provenance-io/provenance/internal/provcli"
	"github.com/provenance-io/provenance/x/registry/types"
)

const (
	// FlagRegistryClassID is the flag for a registry class id.
	FlagRegistryClassID = "registry-class-id"
	// FlagReason is the flag for an audit reason (plain reference or hash/checksum).
	FlagReason = "reason"
	// FlagMemo is the flag for an optional cross-reference memo (e.g. settlement tx reference).
	FlagMemo = "memo"
)

func addReasonAndMemoFlags(cmd *cobra.Command) {
	cmd.Flags().String(FlagReason, "", "Audit reason (plain reference or hash/checksum); required for maintainer-privileged operations")
	cmd.Flags().String(FlagMemo, "", "Optional cross-reference memo (e.g. settlement transaction reference)")
}

func getReasonAndMemo(cmd *cobra.Command) (string, string, error) {
	reason, err := cmd.Flags().GetString(FlagReason)
	if err != nil {
		return "", "", err
	}
	memo, err := cmd.Flags().GetString(FlagMemo)
	if err != nil {
		return "", "", err
	}
	return reason, memo, nil
}

// CmdTx returns the transaction commands for the registry module
func CmdTx() *cobra.Command {
	cmd := &cobra.Command{
		Use:                        types.ModuleName,
		Short:                      "Transaction commands for the registry module",
		DisableFlagParsing:         true,
		SuggestionsMinimumDistance: 2,
		RunE:                       client.ValidateCmd,
	}

	cmd.AddCommand(
		CmdRegisterNFT(),
		CmdGrantRole(),
		CmdRevokeRole(),
		CmdUnregisterNFT(),
		CmdRegistryBulkUpdate(),
		CmdSetRoles(),
		CmdProposeRoleChange(),
		CmdApproveRoleChange(),
		CmdCancelRoleChange(),
		CmdAssociateRegistryClass(),
		CmdCreateRegistryClass(),
		CmdUpdateRegistryClassRoleAuthorization(),
		CmdUpdateRegistryClassMaintainer(),
		CmdGovUpdateRegistryClassMaintainer(),
		CmdUpdateParams(),
		CmdBatchSetRoles(),
		CmdBatchProposeRoleChange(),
		CmdBatchApproveRoleChange(),
	)

	return cmd
}

// CmdRegisterNFT returns the command to register a new NFT
func CmdRegisterNFT() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "register-nft <asset_class_id> <nft_id>",
		Short: "Register an NFT",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}

			registryClassID, err := cmd.Flags().GetString(FlagRegistryClassID)
			if err != nil {
				return err
			}
			reason, memo, err := getReasonAndMemo(cmd)
			if err != nil {
				return err
			}

			msg := types.MsgRegisterNFT{
				Signer: clientCtx.GetFromAddress().String(),
				Key: &types.RegistryKey{
					AssetClassId: args[0],
					NftId:        args[1],
				},
				Roles:           []types.RolesEntry{},
				RegistryClassId: registryClassID,
				Reason:          reason,
				Memo:            memo,
			}

			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), &msg)
		},
	}

	cmd.Flags().String(FlagRegistryClassID, "", "The registry class to register the NFT under")
	addReasonAndMemoFlags(cmd)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// CmdGrantRole returns the command to grant a role
func CmdGrantRole() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "grant-role <asset_class_id> <nft_id> <role> <address>",
		Short: "Grant a role to an address",
		// TODO[danny]: Create Long message that utilizes ValidRolesString() to list the roles available.
		Args: cobra.MinimumNArgs(4),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}

			role, err := types.ParseRegistryRole(args[2])
			if err != nil {
				return err
			}
			reason, memo, err := getReasonAndMemo(cmd)
			if err != nil {
				return err
			}

			msg := types.MsgGrantRole{
				Signer: clientCtx.GetFromAddress().String(),
				Key: &types.RegistryKey{
					AssetClassId: args[0],
					NftId:        args[1],
				},
				Role:      role,
				Addresses: []string{args[3]},
				Reason:    reason,
				Memo:      memo,
			}

			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), &msg)
		},
	}

	addReasonAndMemoFlags(cmd)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// CmdRevokeRole returns the command to revoke a role
func CmdRevokeRole() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "revoke-role <asset_class_id> <nft_id> <role> <address>",
		Short: "Revoke a role from an address",
		// TODO[danny]: Create Long message that utilizes ValidRolesString() to list the roles available.
		Args: cobra.MinimumNArgs(4),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}

			// convert arg[2] to a registry.RegistryRole enum value
			role, err := types.ParseRegistryRole(args[2])
			if err != nil {
				return err
			}
			reason, memo, err := getReasonAndMemo(cmd)
			if err != nil {
				return err
			}

			msg := types.MsgRevokeRole{
				Signer: clientCtx.GetFromAddress().String(),
				Key: &types.RegistryKey{
					AssetClassId: args[0],
					NftId:        args[1],
				},
				Role:      role,
				Addresses: args[3:],
				Reason:    reason,
				Memo:      memo,
			}

			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), &msg)
		},
	}

	addReasonAndMemoFlags(cmd)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// CmdUnregisterNFT returns the command to unregister an NFT
func CmdUnregisterNFT() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "unregister-nft <asset_class_id> <nft_id>",
		Short: "Unregister an NFT",
		Long: `Unregister an NFT, removing its entire registry entry.

If the entry is associated with a registry class, the --from signer must be that class's maintainer.
Otherwise, for a Provenance Metadata Scope, the signer must be the scope's value owner or any of its
required data owners, and for other NFTs, the NFT owner.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}
			reason, memo, err := getReasonAndMemo(cmd)
			if err != nil {
				return err
			}

			msg := types.MsgUnregisterNFT{
				Signer: clientCtx.GetFromAddress().String(),
				Key: &types.RegistryKey{
					AssetClassId: args[0],
					NftId:        args[1],
				},
				Reason: reason,
				Memo:   memo,
			}

			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), &msg)
		},
	}

	addReasonAndMemoFlags(cmd)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// CmdRegistryBulkUpdate returns the command to bulk update registry entries
func CmdRegistryBulkUpdate() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "bulk-update <entries_json_file>",
		Short: "Bulk update registry entries",
		Example: `$ provenanced tx registry bulk-update entries.json --from mykey
		where the json is formatted as follows (array of RegistryEntry type):
		[
			{
				"key": { "asset_class_id": "loan.asset", "nft_id": "loan-001" },
				"roles": [
					{ "role": 6, "addresses": ["tp1q75h9mg54a6nrr9xqldyh0r82e5lf5wqrxzhqp"] },
					{ "role": 1, "addresses": ["tp1sh49f6ze3vn7cdl2amh2gnc70z5mten3y3fv0k"] }
				]
			},
			{
				"key": { "asset_class_id": "loan.asset", "nft_id": "loan-002" },
				"roles": [
					{ "role": "REGISTRY_ROLE_ORIGINATOR", "addresses": ["tp1q75h9mg54a6nrr9xqldyh0r82e5lf5wqrxzhqp"] }
				],
				"registry_class_id": "loan-registry-v1"
			}
		]
		
		Each entry is a proto-JSON RegistryEntry. Roles may be given by name or number:
		1=SERVICER, 2=SUBSERVICER, 3=CONTROLLER, 4=CUSTODIAN, 5=BORROWER, 6=ORIGINATOR, 7=LIEN_OWNER,
		8=SECURED_PARTY_FOR_LIEN, 9=SECURED_PARTY_FOR_ENOTE, 10=PLEDGEE
		`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}

			// read the json file
			jsonData, err := os.ReadFile(args[0])
			if err != nil {
				return fmt.Errorf("failed to read file: %w", err)
			}

			entries, err := parseRegistryEntries(clientCtx.Codec, jsonData)
			if err != nil {
				return err
			}
			reason, memo, err := getReasonAndMemo(cmd)
			if err != nil {
				return err
			}

			msg := types.MsgRegistryBulkUpdate{
				Signer:  clientCtx.GetFromAddress().String(),
				Entries: entries,
				Reason:  reason,
				Memo:    memo,
			}

			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), &msg)
		},
	}

	addReasonAndMemoFlags(cmd)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// CmdSetRoles returns the command to set the desired addresses of one or more roles in one message.
func CmdSetRoles() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "set-roles <asset_class_id> <nft_id> <role=address[,address...]> [role=address[,address...]...]",
		Short: "Set the complete address list of one or more roles",
		Long: `Set the complete address list of one or more roles in a single message. The signer alone must
satisfy each affected role's authorization policy; use propose-role-change for changes that need
several parties to approve.

Each role update is "role=address[,address...]". An empty address list clears the role.

Example:
  set-roles myclass nft1 servicer=cosmos1new subservicer=`,
		Args: cobra.MinimumNArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}

			roleUpdates, err := parseRoleUpdates(args[2:])
			if err != nil {
				return err
			}
			reason, memo, err := getReasonAndMemo(cmd)
			if err != nil {
				return err
			}

			msg := types.MsgSetRoles{
				Signer: clientCtx.GetFromAddress().String(),
				Key: &types.RegistryKey{
					AssetClassId: args[0],
					NftId:        args[1],
				},
				RoleUpdates: roleUpdates,
				Reason:      reason,
				Memo:        memo,
			}

			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), &msg)
		},
	}

	addReasonAndMemoFlags(cmd)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// parseRegistryEntries reads a JSON array of registry entries. Each entry is read as proto-JSON, so
// its field names match the other registry commands (e.g. "registry_class_id").
func parseRegistryEntries(cdc codec.JSONCodec, jsonData []byte) ([]types.RegistryEntry, error) {
	var rawEntries []json.RawMessage
	if err := json.Unmarshal(jsonData, &rawEntries); err != nil {
		return nil, fmt.Errorf("failed to unmarshal JSON array: %w", err)
	}
	entries := make([]types.RegistryEntry, len(rawEntries))
	for i, raw := range rawEntries {
		if err := cdc.UnmarshalJSON(raw, &entries[i]); err != nil {
			return nil, fmt.Errorf("failed to unmarshal entry %d: %w", i, err)
		}
	}
	return entries, nil
}

// CmdProposeRoleChange returns the command to propose a multi-party role change
func CmdProposeRoleChange() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "propose-role-change <asset_class_id> <nft_id> <role=address[,address...]> [role=address[,address...]...]",
		Short: "Propose a desired-state role change that accumulates approvals until every affected role's policy is satisfied",
		Long: `Propose a batch of desired-state role updates that accumulates single-signer approvals until
every affected role's authorization policy is satisfied, then applies atomically.

Each role update is "role=address[,address...]". An empty address list clears the role.

Example:
  propose-role-change myclass nft1 controller=cosmos1new secured_party_for_enote=`,
		Args: cobra.MinimumNArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}

			roleUpdates, err := parseRoleUpdates(args[2:])
			if err != nil {
				return err
			}
			reason, memo, err := getReasonAndMemo(cmd)
			if err != nil {
				return err
			}

			msg := types.MsgProposeRoleChange{
				Signer: clientCtx.GetFromAddress().String(),
				Key: &types.RegistryKey{
					AssetClassId: args[0],
					NftId:        args[1],
				},
				RoleUpdates: roleUpdates,
				Reason:      reason,
				Memo:        memo,
			}

			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), &msg)
		},
	}

	addReasonAndMemoFlags(cmd)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// CmdApproveRoleChange returns the command to approve a pending role change
func CmdApproveRoleChange() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "approve-role-change <change_id>",
		Short: "Approve a pending role change by its id",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}
			reason, memo, err := getReasonAndMemo(cmd)
			if err != nil {
				return err
			}

			msg := types.MsgApproveRoleChange{
				Signer:   clientCtx.GetFromAddress().String(),
				ChangeId: args[0],
				Reason:   reason,
				Memo:     memo,
			}

			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), &msg)
		},
	}

	addReasonAndMemoFlags(cmd)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// CmdCancelRoleChange returns the command to cancel a pending role change
func CmdCancelRoleChange() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cancel-role-change <change_id>",
		Short: "Cancel a pending role change by its id",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}
			reason, memo, err := getReasonAndMemo(cmd)
			if err != nil {
				return err
			}

			msg := types.MsgCancelRoleChange{
				Signer:   clientCtx.GetFromAddress().String(),
				ChangeId: args[0],
				Reason:   reason,
				Memo:     memo,
			}

			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), &msg)
		},
	}

	addReasonAndMemoFlags(cmd)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// CmdAssociateRegistryClass returns the command to associate a registry class with an existing entry
func CmdAssociateRegistryClass() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "associate-registry-class <asset_class_id> <nft_id> <registry_class_id>",
		Short: "Associate a registry class with an existing registry entry",
		Args:  cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}
			reason, memo, err := getReasonAndMemo(cmd)
			if err != nil {
				return err
			}

			msg := types.MsgAssociateRegistryClass{
				Signer: clientCtx.GetFromAddress().String(),
				Key: &types.RegistryKey{
					AssetClassId: args[0],
					NftId:        args[1],
				},
				RegistryClassId: args[2],
				Reason:          reason,
				Memo:            memo,
			}

			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), &msg)
		},
	}

	addReasonAndMemoFlags(cmd)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// CmdCreateRegistryClass returns the command to create a registry class.
// The class definition (including role_authorizations) is read from a JSON file in proto-JSON
// format so that oneof fields in the authorization policy are decoded correctly.
func CmdCreateRegistryClass() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "create-registry-class <class_json_file>",
		Short: "Create a registry class from a JSON file",
		Long: `Create a registry class defining asset class-level authorization rules.

The file is a proto-JSON RegistryClass, e.g.:
{
  "registry_class_id": "loan-registry-v1",
  "asset_class_id": "loan.asset",
  "maintainer": "pb1...",
  "role_authorizations": [ { "role": "REGISTRY_ROLE_CONTROLLER", "authorizations": [ ... ] } ]
}

If "maintainer" is omitted it defaults to the --from signer. The signer must equal the maintainer.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}

			jsonData, err := os.ReadFile(args[0])
			if err != nil {
				return fmt.Errorf("failed to read file: %w", err)
			}

			var class types.RegistryClass
			if err := clientCtx.Codec.UnmarshalJSON(jsonData, &class); err != nil {
				return fmt.Errorf("failed to unmarshal registry class JSON: %w", err)
			}

			signer := clientCtx.GetFromAddress().String()
			maintainer := class.Maintainer
			if maintainer == "" {
				maintainer = signer
			}
			reason, memo, err := getReasonAndMemo(cmd)
			if err != nil {
				return err
			}

			msg := types.MsgCreateRegistryClass{
				Signer:             signer,
				RegistryClassId:    class.RegistryClassId,
				AssetClassId:       class.AssetClassId,
				Maintainer:         maintainer,
				RoleAuthorizations: class.RoleAuthorizations,
				Reason:             reason,
				Memo:               memo,
			}

			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), &msg)
		},
	}

	addReasonAndMemoFlags(cmd)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// CmdUpdateRegistryClassRoleAuthorization returns the command to replace a registry class's
// authorization rules. The new rules are read from a proto-JSON RegistryClass file (only its
// role_authorizations are used).
func CmdUpdateRegistryClassRoleAuthorization() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "update-registry-class <registry_class_id> <class_json_file>",
		Short: "Replace a registry class's authorization rules from a JSON file",
		Long: `Replace the authorization rules for an existing registry class. Only the current
maintainer may update the rules. The file is a proto-JSON RegistryClass; only its
role_authorizations field is used.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}

			jsonData, err := os.ReadFile(args[1])
			if err != nil {
				return fmt.Errorf("failed to read file: %w", err)
			}

			var class types.RegistryClass
			if err := clientCtx.Codec.UnmarshalJSON(jsonData, &class); err != nil {
				return fmt.Errorf("failed to unmarshal registry class JSON: %w", err)
			}
			reason, memo, err := getReasonAndMemo(cmd)
			if err != nil {
				return err
			}

			msg := types.MsgUpdateRegistryClassRoleAuthorization{
				Signer:             clientCtx.GetFromAddress().String(),
				RegistryClassId:    args[0],
				RoleAuthorizations: class.RoleAuthorizations,
				Reason:             reason,
				Memo:               memo,
			}

			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), &msg)
		},
	}

	addReasonAndMemoFlags(cmd)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// CmdUpdateRegistryClassMaintainer returns the command to transfer a registry class to a new maintainer.
func CmdUpdateRegistryClassMaintainer() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "update-registry-class-maintainer <registry_class_id> <new_maintainer>",
		Short: "Transfer a registry class to a new maintainer",
		Long: `Transfer a registry class to a new maintainer. The --from signer must be the current
maintainer.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}
			reason, memo, err := getReasonAndMemo(cmd)
			if err != nil {
				return err
			}

			msg := types.MsgUpdateRegistryClassMaintainer{
				Signer:          clientCtx.GetFromAddress().String(),
				RegistryClassId: args[0],
				NewMaintainer:   args[1],
				Reason:          reason,
				Memo:            memo,
			}

			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), &msg)
		},
	}

	addReasonAndMemoFlags(cmd)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// CmdGovUpdateRegistryClassMaintainer returns the command to submit a governance proposal that
// transfers a registry class to a new maintainer.
func CmdGovUpdateRegistryClassMaintainer() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "gov-update-registry-class-maintainer <registry_class_id> <new_maintainer>",
		Short: "Submit a governance proposal to transfer a registry class to a new maintainer",
		Long: `Submit a governance proposal to transfer a registry class to a new maintainer without the
current maintainer's signature, e.g. when the current maintainer's key is lost or compromised.

The message is wrapped in a governance proposal and must be passed by governance. The authority
defaults to the governance module account address; use --authority to override.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}
			reason, memo, err := getReasonAndMemo(cmd)
			if err != nil {
				return err
			}

			flagSet := cmd.Flags()
			msg := types.MsgGovUpdateRegistryClassMaintainer{
				Authority:       provcli.GetAuthority(flagSet),
				RegistryClassId: args[0],
				NewMaintainer:   args[1],
				Reason:          reason,
				Memo:            memo,
			}

			return provcli.GenerateOrBroadcastTxCLIAsGovProp(clientCtx, flagSet, &msg)
		},
	}

	addReasonAndMemoFlags(cmd)
	govcli.AddGovPropFlagsToCmd(cmd)
	provcli.AddAuthorityFlagToCmd(cmd)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// CmdUpdateParams returns the command to update the registry module params via a governance
// proposal. The params are read from a proto-JSON Params file and wrapped in a gov proposal, since
// MsgUpdateParams is authorized by the governance module account.
func CmdUpdateParams() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "update-params <params_json_file>",
		Short: "Submit a governance proposal to update the registry module params from a JSON file",
		Long: `Submit a governance proposal to update the registry module params from a proto-JSON Params file, e.g.:
{
  "role_authorizations": [ { "role": "REGISTRY_ROLE_CONTROLLER", "authorizations": [ ... ] } ]
}

The message is wrapped in a governance proposal and must be passed by governance. The authority
defaults to the governance module account address; use --authority to override.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}

			jsonData, err := os.ReadFile(args[0])
			if err != nil {
				return fmt.Errorf("failed to read file: %w", err)
			}

			var params types.Params
			if err := clientCtx.Codec.UnmarshalJSON(jsonData, &params); err != nil {
				return fmt.Errorf("failed to unmarshal params JSON: %w", err)
			}
			reason, memo, err := getReasonAndMemo(cmd)
			if err != nil {
				return err
			}

			flagSet := cmd.Flags()
			msg := types.MsgUpdateParams{
				Authority: provcli.GetAuthority(flagSet),
				Params:    params,
				Reason:    reason,
				Memo:      memo,
			}

			return provcli.GenerateOrBroadcastTxCLIAsGovProp(clientCtx, flagSet, &msg)
		},
	}

	addReasonAndMemoFlags(cmd)
	govcli.AddGovPropFlagsToCmd(cmd)
	provcli.AddAuthorityFlagToCmd(cmd)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// CmdBatchSetRoles returns the command to set roles across multiple registry entries from a JSON file.
func CmdBatchSetRoles() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "batch-set-roles <items_json_file>",
		Short: "Atomically set roles across multiple registry entries from a JSON file",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}
			jsonData, err := os.ReadFile(args[0])
			if err != nil {
				return fmt.Errorf("failed to read file: %w", err)
			}
			items, err := parseBatchRoleUpdateItems(clientCtx.Codec, jsonData)
			if err != nil {
				return err
			}
			reason, memo, err := getReasonAndMemo(cmd)
			if err != nil {
				return err
			}
			msg := types.MsgBatchSetRoles{
				Signer: clientCtx.GetFromAddress().String(),
				Items:  items,
				Reason: reason,
				Memo:   memo,
			}
			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), &msg)
		},
	}

	addReasonAndMemoFlags(cmd)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// CmdBatchProposeRoleChange returns the command to propose role changes across multiple entries.
func CmdBatchProposeRoleChange() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "batch-propose-role-change <items_json_file>",
		Short: "Atomically propose role changes across multiple registry entries from a JSON file",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}
			jsonData, err := os.ReadFile(args[0])
			if err != nil {
				return fmt.Errorf("failed to read file: %w", err)
			}
			items, err := parseBatchRoleUpdateItems(clientCtx.Codec, jsonData)
			if err != nil {
				return err
			}
			reason, memo, err := getReasonAndMemo(cmd)
			if err != nil {
				return err
			}
			msg := types.MsgBatchProposeRoleChange{
				Signer: clientCtx.GetFromAddress().String(),
				Items:  items,
				Reason: reason,
				Memo:   memo,
			}
			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), &msg)
		},
	}

	addReasonAndMemoFlags(cmd)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

// CmdBatchApproveRoleChange returns the command to approve multiple pending role changes in one message.
func CmdBatchApproveRoleChange() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "batch-approve-role-change <change_id> [change_id...]",
		Short: "Atomically approve multiple pending role changes by their ids",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientCtx, err := client.GetClientTxContext(cmd)
			if err != nil {
				return err
			}
			reason, memo, err := getReasonAndMemo(cmd)
			if err != nil {
				return err
			}
			msg := types.MsgBatchApproveRoleChange{
				Signer:    clientCtx.GetFromAddress().String(),
				ChangeIds: args,
				Reason:    reason,
				Memo:      memo,
			}
			return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), &msg)
		},
	}

	addReasonAndMemoFlags(cmd)
	flags.AddTxFlagsToCmd(cmd)
	return cmd
}

func parseBatchRoleUpdateItems(cdc codec.JSONCodec, jsonData []byte) ([]types.BatchRoleUpdateItem, error) {
	var rawItems []json.RawMessage
	if err := json.Unmarshal(jsonData, &rawItems); err != nil {
		return nil, fmt.Errorf("failed to unmarshal JSON array: %w", err)
	}
	items := make([]types.BatchRoleUpdateItem, len(rawItems))
	for i, raw := range rawItems {
		if err := cdc.UnmarshalJSON(raw, &items[i]); err != nil {
			return nil, fmt.Errorf("failed to unmarshal item %d: %w", i, err)
		}
	}
	return items, nil
}

// An empty address list (e.g. "role=") clears the role.
func parseRoleUpdates(args []string) ([]types.RoleUpdate, error) {
	updates := make([]types.RoleUpdate, 0, len(args))
	for _, arg := range args {
		name, addrCSV, ok := strings.Cut(arg, "=")
		if !ok {
			return nil, fmt.Errorf("invalid role update %q: expected format \"role=address[,address...]\"", arg)
		}

		role, err := types.ParseRegistryRole(name)
		if err != nil {
			return nil, err
		}

		var addresses []string
		if trimmed := strings.TrimSpace(addrCSV); trimmed != "" {
			for _, addr := range strings.Split(trimmed, ",") {
				addr = strings.TrimSpace(addr)
				if addr == "" {
					continue
				}
				if _, err := sdk.AccAddressFromBech32(addr); err != nil {
					return nil, fmt.Errorf("invalid address %q in role update %q: %w", addr, arg, err)
				}
				addresses = append(addresses, addr)
			}
		}

		updates = append(updates, types.RoleUpdate{Role: role, Addresses: addresses})
	}
	return updates, nil
}
