package cli

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/provenance-io/provenance/x/registry/types"
)

func TestParseRoleUpdates(t *testing.T) {
	addr1 := sdk.AccAddress("addr1_______________").String()
	addr2 := sdk.AccAddress("addr2_______________").String()

	tests := []struct {
		name   string
		args   []string
		exp    []types.RoleUpdate
		expErr string
	}{
		{
			name: "single role with one address",
			args: []string{"controller=" + addr1},
			exp: []types.RoleUpdate{
				{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{addr1}},
			},
		},
		{
			name: "multiple roles with whitespace and an empty entry",
			args: []string{"controller= " + addr1 + " , ," + addr2, "servicer="},
			exp: []types.RoleUpdate{
				{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{addr1, addr2}},
				{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER},
			},
		},
		{
			name:   "missing equals sign",
			args:   []string{"controller"},
			expErr: `invalid role update "controller": expected format "role=address[,address...]"`,
		},
		{
			name:   "invalid address",
			args:   []string{"controller=" + addr1 + ",notanaddress"},
			expErr: `invalid address "notanaddress" in role update "controller=` + addr1 + `,notanaddress"`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			actual, err := parseRoleUpdates(tc.args)
			if len(tc.expErr) > 0 {
				require.ErrorContains(t, err, tc.expErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.exp, actual)
		})
	}
}

func TestParseRegistryEntries(t *testing.T) {
	cdc := codec.NewProtoCodec(codectypes.NewInterfaceRegistry())
	addr := sdk.AccAddress("addr1_______________").String()

	entries, err := parseRegistryEntries(cdc, []byte(`[
		{
			"key": {"asset_class_id": "loan.asset", "nft_id": "loan-001"},
			"roles": [{"role": 6, "addresses": ["`+addr+`"]}],
			"registry_class_id": "loan-registry-v1"
		},
		{
			"key": {"assetClassId": "loan.asset", "nftId": "loan-002"},
			"roles": [{"role": "REGISTRY_ROLE_SERVICER", "addresses": ["`+addr+`"]}],
			"registryClassId": "loan-registry-v1"
		}
	]`))
	require.NoError(t, err)
	require.Equal(t, []types.RegistryEntry{
		{
			Key:             &types.RegistryKey{AssetClassId: "loan.asset", NftId: "loan-001"},
			Roles:           []types.RolesEntry{{Role: types.RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{addr}}},
			RegistryClassId: "loan-registry-v1",
		},
		{
			Key:             &types.RegistryKey{AssetClassId: "loan.asset", NftId: "loan-002"},
			Roles:           []types.RolesEntry{{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{addr}}},
			RegistryClassId: "loan-registry-v1",
		},
	}, entries)

	_, err = parseRegistryEntries(cdc, []byte(`{"key": {}}`))
	require.ErrorContains(t, err, "failed to unmarshal JSON array")
	_, err = parseRegistryEntries(cdc, []byte(`[{"unknown_field": 1}]`))
	require.ErrorContains(t, err, "failed to unmarshal entry 0")
}
