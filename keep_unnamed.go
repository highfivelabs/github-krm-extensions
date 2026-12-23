// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// keepRule is one kind's optional fields, and when some must not be sent.
type keepRule struct {
	fields []string
	// off is a spec field and its values that make GitHub refuse the
	// fields in drop, or leave them without a meaning.
	off  string
	vals []any
	drop []string // empty: every field
}

// keepUnnamed lists the settings kinds GitHub writes with a PUT of the whole
// setting. GitHub does not say what happens to a field the PUT leaves out,
// or says that it is cleared (Dependabot's runner group), so taking over an
// existing setting could turn off, or open up, what the spec never names.
//
// ActionsRepositoryPermissions belongs here too: its live recording has to be
// made again with the read this adds (HFL-1657).
var keepUnnamed = map[string]keepRule{
	"ActionsOrganizationPermissions":          {fields: []string{"allowed_actions", "sha_pinning_required"}, off: "enabled_repositories", vals: []any{"none"}},
	"EnterpriseActionsPermissions":            {fields: []string{"allowed_actions", "sha_pinning_required"}, off: "enabled_organizations", vals: []any{"none"}},
	"ActionsOrganizationAllowedActions":       {fields: []string{"github_owned_allowed", "verified_allowed", "patterns_allowed"}},
	"ActionsRepositoryAllowedActions":         {fields: []string{"github_owned_allowed", "verified_allowed", "patterns_allowed"}},
	"EnterpriseActionsAllowedActions":         {fields: []string{"github_owned_allowed", "verified_allowed", "patterns_allowed"}},
	"ActionsOrganizationPrivateForkWorkflows": {fields: []string{"send_write_tokens_to_workflows", "send_secrets_and_variables", "require_approval_for_fork_pr_workflows"}},
	"ActionsRepositoryPrivateForkWorkflows":   {fields: []string{"send_write_tokens_to_workflows", "send_secrets_and_variables", "require_approval_for_fork_pr_workflows"}},
	"EnterpriseActionsPrivateForkWorkflows":   {fields: []string{"send_write_tokens_to_workflows", "send_secrets_and_variables", "require_approval_for_fork_pr_workflows"}},
	"ActionsOrganizationWorkflowPermissions":  {fields: []string{"default_workflow_permissions", "can_approve_pull_request_reviews"}},
	"WorkflowRepositoryPermissions":           {fields: []string{"default_workflow_permissions", "can_approve_pull_request_reviews"}},
	"EnterpriseActionsWorkflowPermissions":    {fields: []string{"default_workflow_permissions", "can_approve_pull_request_reviews"}},
	// The default claim template ignores the claim keys.
	"ActionsOrganizationOidcSubjectClaimCustomizationTemplate": {fields: []string{"include_claim_keys", "use_immutable_subject"}},
	"ActionsRepositoryOidcSubjectClaimCustomizationTemplate":   {fields: []string{"include_claim_keys", "use_immutable_subject"}, off: "use_default", vals: []any{true}, drop: []string{"include_claim_keys"}},
	// A standard runner takes no labels and no group.
	"OrganizationCopilotCodeReviewRunner": {fields: []string{"runner_labels", "runner_group_name", "allow_repository_customization"}, off: "runner_type", vals: []any{"standard"}, drop: []string{"runner_labels", "runner_group_name"}},
	"TeamCopilotCustomizations":           {fields: []string{"pluginAssignments", "extraKnownMarketplaces"}},
	"RepositoryDependabotRunnerSettings":  {fields: []string{"runner_labels", "runner_group"}, off: "runner_type", vals: []any{"standard"}, drop: []string{"runner_labels", "runner_group"}},
}

// needsRepositories lists the kinds whose write replaces a list of
// repositories their read does not answer, and the field that says the list
// is used.
var needsRepositories = map[string]string{
	"AgentsOrganizationSecret":      "visibility",
	"OrganizationImmutableReleases": "enforced_repositories",
}

// keepUnnamedFields returns the hook for one kind of keepUnnamed: each of its
// fields the spec leaves out is sent with the value GitHub has now.
func keepUnnamedFields(rule keepRule) func(context.Context, *rest.Client, *descriptor.Kind, map[string]string, map[string]any) error {
	return func(ctx context.Context, c *rest.Client, k *descriptor.Kind, params map[string]string, body map[string]any) error {
		off := rule.off != "" && slices.Contains(rule.vals, body[rule.off])
		var missing []string
		for _, f := range rule.fields {
			_, named := body[f]
			dropped := off && (len(rule.drop) == 0 || slices.Contains(rule.drop, f))
			if !named && !dropped {
				missing = append(missing, f)
			}
		}
		if len(missing) == 0 {
			return nil
		}
		path, err := rest.Expand(k.Read.Path, params)
		if err != nil {
			return err
		}
		resp, err := c.Do(ctx, k.Read.Method, path, nil)
		if errors.Is(err, rest.ErrNotFound) {
			return nil // nothing there to keep
		}
		if err != nil {
			return fmt.Errorf("read the settings the spec leaves out: %w", err)
		}
		now, _ := resp.(map[string]any)
		for _, f := range missing {
			switch v := now[f].(type) {
			case nil:
			case string:
				if v != "" {
					body[f] = v
				}
			case []any:
				if len(v) > 0 {
					body[f] = v
				}
			default:
				body[f] = v
			}
		}
		return nil
	}
}

// requireRepositories refuses a write that would replace a list of
// repositories with none, because the spec does not name it.
func requireRepositories(_ context.Context, _ *rest.Client, k *descriptor.Kind, _ map[string]string, body map[string]any) error {
	field := needsRepositories[k.Kind]
	if _, ok := body["selected_repository_ids"]; !ok && body[field] == "selected" {
		return fmt.Errorf("spec.selected_repository_ids is required with %s: selected: GitHub does not say what it does with the repositories already selected when they are left out", field)
	}
	return nil
}
