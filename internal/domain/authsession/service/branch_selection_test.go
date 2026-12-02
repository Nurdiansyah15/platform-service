package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func ptr(s string) *string { return &s }

func TestBranchSelection(t *testing.T) {
	active := []string{"b1", "b2", "b3"}
	cases := []struct {
		name       string
		sel        BranchSelection
		selectable []string
		allows     map[string]bool
	}{
		{"platform admin: semua cabang aktif", BranchSelection{PlatformAdmin: true, Active: active}, active, map[string]bool{"b2": true, "x": false}},
		{"assignment level company", BranchSelection{Grants: BranchGrants{AllBranches: true}, Active: active}, active, map[string]bool{"b3": true}},
		{"assignment cabang: hanya cabangnya yang masih aktif", BranchSelection{Grants: BranchGrants{BranchIDs: []string{"b2", "b9"}}, Active: active}, []string{"b2"}, map[string]bool{"b2": true, "b1": false, "b9": false}},
		{"tanpa hak", BranchSelection{Active: active}, []string{}, map[string]bool{"b1": false}},
	}
	for _, c := range cases {
		assert.Equal(t, c.selectable, c.sel.Selectable(), c.name)
		assert.True(t, c.sel.Allows(nil), c.name+": semua cabang selalu boleh")
		for id, want := range c.allows {
			assert.Equal(t, want, c.sel.Allows(ptr(id)), c.name+" "+id)
		}
	}
}
