package core

import (
	"context"
	"errors"
	"fmt"
	"slices"

	iam "github.com/scaleway/scaleway-sdk-go/api/iam/v1alpha1"
	"github.com/scaleway/scaleway-sdk-go/scw"
)

// Action is something scwpod can do to a resource.
type Action string

const (
	ActionRestartContainer Action = "restart container"
	ActionRestartDatabase  Action = "restart database"
	ActionRestartInstance  Action = "reboot instance"
)

// allProducts grants every product permission.
const allProducts = "AllProductsFullAccess"

// actionSets are the IAM permission sets that allow each action, besides
// AllProductsFullAccess.
var actionSets = map[Action][]string{
	ActionRestartContainer: {"ContainersFullAccess"},
	ActionRestartDatabase:  {"RelationalDatabasesFullAccess"},
	ActionRestartInstance:  {"InstancesFullAccess"},
}

// RequiredSet names the permission set an action needs, for messages.
func RequiredSet(a Action) string {
	if sets := actionSets[a]; len(sets) > 0 {
		return sets[0]
	}
	return allProducts
}

// Grant is one IAM rule that applies to the API key: permission sets in
// some projects, or in the whole organization when ProjectIDs is nil.
type Grant struct {
	Sets       []string
	ProjectIDs []string
}

func (g Grant) covers(projectID string) bool {
	return g.ProjectIDs == nil || slices.Contains(g.ProjectIDs, projectID)
}

// Permissions are what the API key in use may do, read from IAM.
type Permissions struct {
	Known  bool    // false when IAM could not be read: actions are allowed and the API decides
	Owner  bool    // the key belongs to the Organization owner, who may do everything
	Grants []Grant // rules of the policies bound to the key's user or application and its groups
}

// Can reports whether the API key may perform the action on a resource of
// the project. When the permissions are unknown it says yes: the API
// refuses the action if it is not allowed.
func (p Permissions) Can(a Action, projectID string) bool {
	if !p.Known || p.Owner {
		return true
	}
	for _, g := range p.Grants {
		if !g.covers(projectID) {
			continue
		}
		if slices.Contains(g.Sets, allProducts) {
			return true
		}
		for _, s := range actionSets[a] {
			if slices.Contains(g.Sets, s) {
				return true
			}
		}
	}
	return false
}

// Permissions reads the IAM policies that apply to the API key in use.
// Reading IAM needs IAMReadOnly (or more); without it the permissions come
// back unknown with the error.
func (s *Service) Permissions(ctx context.Context) (Permissions, error) {
	if s.accessKey == "" {
		return Permissions{}, errors.New("no access key configured")
	}
	key, err := s.iam.GetAPIKey(&iam.GetAPIKeyRequest{AccessKey: s.accessKey}, scw.WithContext(ctx))
	if err != nil {
		return Permissions{}, fmt.Errorf("reading the API key: %w", err)
	}

	var users, apps []string
	switch {
	case key.UserID != nil:
		user, err := s.iam.GetUser(&iam.GetUserRequest{UserID: *key.UserID}, scw.WithContext(ctx))
		if err != nil {
			return Permissions{}, fmt.Errorf("reading the key's user: %w", err)
		}
		if user.Type == iam.UserTypeOwner {
			return Permissions{Known: true, Owner: true}, nil
		}
		users = []string{*key.UserID}
	case key.ApplicationID != nil:
		apps = []string{*key.ApplicationID}
	default:
		return Permissions{}, errors.New("the API key has no user or application")
	}

	groups, err := s.iam.ListGroups(&iam.ListGroupsRequest{
		OrganizationID: s.orgID,
		UserIDs:        users,
		ApplicationIDs: apps,
	}, scw.WithContext(ctx), scw.WithAllPages())
	if err != nil {
		return Permissions{}, fmt.Errorf("listing the key's groups: %w", err)
	}
	groupIDs := make([]string, 0, len(groups.Groups))
	for _, g := range groups.Groups {
		groupIDs = append(groupIDs, g.ID)
	}

	// Policies bound to the principal itself, then to its groups.
	reqs := []*iam.ListPoliciesRequest{{OrganizationID: s.orgID, UserIDs: users, ApplicationIDs: apps}}
	if len(groupIDs) > 0 {
		reqs = append(reqs, &iam.ListPoliciesRequest{OrganizationID: s.orgID, GroupIDs: groupIDs})
	}
	seen := map[string]bool{}
	out := Permissions{Known: true}
	for _, req := range reqs {
		policies, err := s.iam.ListPolicies(req, scw.WithContext(ctx), scw.WithAllPages())
		if err != nil {
			return Permissions{}, fmt.Errorf("listing the key's policies: %w", err)
		}
		for _, pol := range policies.Policies {
			if seen[pol.ID] {
				continue
			}
			seen[pol.ID] = true
			rules, err := s.iam.ListRules(&iam.ListRulesRequest{PolicyID: pol.ID}, scw.WithContext(ctx), scw.WithAllPages())
			if err != nil {
				return Permissions{}, fmt.Errorf("listing rules of policy %s: %w", pol.Name, err)
			}
			for _, r := range rules.Rules {
				if g, ok := toGrant(r); ok {
					out.Grants = append(out.Grants, g)
				}
			}
		}
	}
	return out, nil
}

// toGrant turns an IAM rule into a Grant; rules scoped to an account root
// user grant nothing on resources.
func toGrant(r *iam.Rule) (Grant, bool) {
	if r == nil || r.PermissionSetNames == nil {
		return Grant{}, false
	}
	g := Grant{Sets: *r.PermissionSetNames}
	switch {
	case r.OrganizationID != nil:
	case r.ProjectIDs != nil:
		g.ProjectIDs = append([]string{}, *r.ProjectIDs...)
	default:
		return Grant{}, false
	}
	return g, true
}
