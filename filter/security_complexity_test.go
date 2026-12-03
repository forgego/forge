package filter

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/gosaz-dev/gosaz/orm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFilterSet_EnforcesComplexityLimits(t *testing.T) {
	base, err := orm.NewQuerySet[MockModel]("mock_models")
	require.NoError(t, err)

	sec := AllowAllSecurity()
	sec.MaxConditions = 2
	sec.MaxORBranches = 2
	sec.MaxJoinDepth = 1

	fs, err := NewFilterSet[MockModel]()
	require.NoError(t, err)
	fs.WithQueryset(base).WithSecurity(sec)

	t.Run("allows query within complexity limits", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/?username=alice&is_active=true", nil)
		_, err := fs.ApplyQueryParams(context.Background(), req)
		assert.NoError(t, err)
	})

	t.Run("ApplyQueryParams rejects query exceeding MaxConditions", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/?username=alice&email=a@b.com&is_active=true", nil)
		_, err := fs.ApplyQueryParams(context.Background(), req)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "maximum conditions")
	})

	t.Run("ApplyAST rejects AST exceeding MaxORBranches including nested ORs", func(t *testing.T) {
		orSec := AllowAllSecurity()
		orSec.MaxConditions = 10
		orSec.MaxORBranches = 2
		orFS, err := NewFilterSet[MockModel]()
		require.NoError(t, err)
		orFS.WithQueryset(base).WithSecurity(orSec)

		ast := &FilterNode{
			Op: OpOr,
			Children: []*FilterNode{
				{Op: OpField, Field: "is_active", Lookup: "exact", Value: true},
				{
					Op: OpOr,
					Children: []*FilterNode{
						{Op: OpField, Field: "username", Lookup: "exact", Value: "b"},
						{Op: OpField, Field: "username", Lookup: "exact", Value: "c"},
					},
				},
			},
		}
		_, err = orFS.ApplyAST(context.Background(), ast)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "maximum OR branches")
	})

	t.Run("ApplyAST rejects AST exceeding MaxJoinDepth", func(t *testing.T) {
		ast := &FilterNode{
			Op:     OpField,
			Field:  "author__org__name",
			Lookup: "exact",
			Value:  "acme",
		}
		_, err := fs.ApplyAST(context.Background(), ast)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "maximum join depth")
	})
}

func TestZeroComplexityCaps(t *testing.T) {
	node := &FilterNode{Op: OpOr, Children: []*FilterNode{{Op: OpField, Field: "user__name"}}}
	for _, cfg := range []SecurityConfig{
		{MaxConditions: 0, MaxORBranches: -1, MaxJoinDepth: -1},
		{MaxConditions: -1, MaxORBranches: 0, MaxJoinDepth: -1},
		{MaxConditions: -1, MaxORBranches: -1, MaxJoinDepth: 0},
	} {
		require.Error(t, cfg.ValidateComplexity(node))
	}
}
