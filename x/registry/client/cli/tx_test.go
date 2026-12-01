package cli

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
