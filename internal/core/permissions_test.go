package core

import (
	"testing"

	iam "github.com/scaleway/scaleway-sdk-go/api/iam/v1alpha1"
)

func TestPermissionsCan(t *testing.T) {
	p := Permissions{Known: true, Grants: []Grant{
		{Sets: []string{"InstancesFullAccess"}, ProjectIDs: []string{"p1"}},
		{Sets: []string{"RelationalDatabasesReadOnly", "ContainersFullAccess"}},
		{Sets: []string{"AllProductsFullAccess"}, ProjectIDs: []string{"p3"}},
	}}
	cases := []struct {
		a       Action
		project string
		want    bool
	}{
		{ActionRestartInstance, "p1", true},
		{ActionRestartInstance, "p2", false},
		{ActionRestartContainer, "p2", true}, // organization-wide
		{ActionRestartDatabase, "p1", false}, // read-only
		{ActionRestartDatabase, "p3", true},  // all products
	}
	for _, c := range cases {
		if got := p.Can(c.a, c.project); got != c.want {
			t.Errorf("Can(%s, %s) = %v, want %v", c.a, c.project, got, c.want)
		}
	}
	if !(Permissions{}).Can(ActionRestartInstance, "p2") {
		t.Error("unknown permissions must allow")
	}
	if !(Permissions{Known: true, Owner: true}).Can(ActionRestartInstance, "p2") {
		t.Error("owner must be allowed")
	}
}

func TestToGrant(t *testing.T) {
	sets := []string{"InstancesFullAccess"}
	org, projects, root := "org", []string{"p1"}, "u1"
	if g, ok := toGrant(&iam.Rule{PermissionSetNames: &sets, OrganizationID: &org}); !ok || g.ProjectIDs != nil {
		t.Errorf("organization rule: %+v %v", g, ok)
	}
	if g, ok := toGrant(&iam.Rule{PermissionSetNames: &sets, ProjectIDs: &projects}); !ok || len(g.ProjectIDs) != 1 {
		t.Errorf("project rule: %+v %v", g, ok)
	}
	if _, ok := toGrant(&iam.Rule{PermissionSetNames: &sets, AccountRootUserID: &root}); ok {
		t.Error("account root rule must grant nothing")
	}
	empty := []string{}
	if g, ok := toGrant(&iam.Rule{PermissionSetNames: &sets, ProjectIDs: &empty}); ok && g.covers("p1") {
		t.Error("empty project list must cover nothing")
	}
}
