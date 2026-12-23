// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

func kindNamed(t *testing.T, name string) *descriptor.Kind {
	t.Helper()
	f, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	for i := range f.Kinds {
		if f.Kinds[i].Kind == name {
			return &f.Kinds[i]
		}
	}
	t.Fatalf("no kind %s", name)
	return nil
}

// runHooks runs a kind's hooks on a body, against a GitHub whose setting is
// now; nil means that there is none.
func runHooks(t *testing.T, kind string, now, body map[string]any) (map[string]any, error) {
	t.Helper()
	k := kindNamed(t, kind)
	params := map[string]string{"org": "acme", "enterprise": "acme", "owner": "acme", "repo": "app", "secret_name": "S"}
	path, err := rest.Expand(k.Read.Path, params)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != path || now == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(now)
	}))
	defer srv.Close()
	body = maps.Clone(body)
	for _, h := range Hooks[kind] {
		if err := h(context.Background(), rest.New(Vendor, srv.URL, map[string]string{"token": "t"}), k, params, body); err != nil {
			return nil, err
		}
	}
	return body, nil
}

// A spec that names one setting of an existing organization sends the others
// as they are, and what the spec names wins.
func TestUnnamedSettingsKept(t *testing.T) {
	type m = map[string]any
	fork := m{"run_workflows_from_fork_pull_requests": false, "send_write_tokens_to_workflows": false, "send_secrets_and_variables": false, "require_approval_for_fork_pr_workflows": true}
	allowed := m{"github_owned_allowed": true, "verified_allowed": true, "patterns_allowed": []any{"acme/*"}}
	labeled := m{"runner_type": "labeled", "runner_labels": []any{"big"}, "runner_group_name": "private", "allow_repository_customization": false, "configured_by": "code_review"}
	for name, c := range map[string]struct {
		kind            string
		now, spec, want m
	}{
		"fork approval stays on":   {"ActionsOrganizationPrivateForkWorkflows", fork, m{"run_workflows_from_fork_pull_requests": true}, m{"run_workflows_from_fork_pull_requests": true, "send_write_tokens_to_workflows": false, "send_secrets_and_variables": false, "require_approval_for_fork_pr_workflows": true}},
		"the spec wins":            {"ActionsRepositoryPrivateForkWorkflows", fork, m{"run_workflows_from_fork_pull_requests": true, "require_approval_for_fork_pr_workflows": false}, m{"run_workflows_from_fork_pull_requests": true, "send_write_tokens_to_workflows": false, "send_secrets_and_variables": false, "require_approval_for_fork_pr_workflows": false}},
		"allowed patterns stay":    {"ActionsOrganizationAllowedActions", allowed, m{"verified_allowed": false}, m{"github_owned_allowed": true, "verified_allowed": false, "patterns_allowed": []any{"acme/*"}}},
		"an empty list is named":   {"EnterpriseActionsAllowedActions", allowed, m{"patterns_allowed": []any{}}, m{"github_owned_allowed": true, "verified_allowed": true, "patterns_allowed": []any{}}},
		"pinning stays on":         {"ActionsOrganizationPermissions", m{"enabled_repositories": "all", "allowed_actions": "selected", "sha_pinning_required": true}, m{"enabled_repositories": "selected"}, m{"enabled_repositories": "selected", "allowed_actions": "selected", "sha_pinning_required": true}},
		"no actions, no policy":    {"ActionsOrganizationPermissions", m{"enabled_repositories": "all", "allowed_actions": "selected"}, m{"enabled_repositories": "none"}, m{"enabled_repositories": "none"}},
		"runner group stays":       {"OrganizationCopilotCodeReviewRunner", labeled, m{"runner_type": "labeled", "runner_labels": []any{"huge"}}, m{"runner_type": "labeled", "runner_labels": []any{"huge"}, "runner_group_name": "private", "allow_repository_customization": false}},
		"standard takes no labels": {"OrganizationCopilotCodeReviewRunner", labeled, m{"runner_type": "standard"}, m{"runner_type": "standard", "allow_repository_customization": false}},
		"dependabot group stays":   {"RepositoryDependabotRunnerSettings", m{"runner_type": "labeled", "runner_labels": []any{"big"}, "runner_group": "private"}, m{"runner_type": "labeled", "runner_labels": []any{"big"}}, m{"runner_type": "labeled", "runner_labels": []any{"big"}, "runner_group": "private"}},
		"null is not sent":         {"RepositoryDependabotRunnerSettings", m{"runner_type": "standard", "runner_labels": nil, "runner_group": nil}, m{"runner_type": "labeled", "runner_labels": []any{"big"}}, m{"runner_type": "labeled", "runner_labels": []any{"big"}}},
		"claim keys stay":          {"ActionsOrganizationOidcSubjectClaimCustomizationTemplate", m{"include_claim_keys": []any{"repo"}, "use_immutable_subject": true}, m{"include_claim_keys": []any{"context"}}, m{"include_claim_keys": []any{"context"}, "use_immutable_subject": true}},
		"default takes no keys":    {"ActionsRepositoryOidcSubjectClaimCustomizationTemplate", m{"use_default": false, "include_claim_keys": []any{"repo"}, "use_immutable_subject": true}, m{"use_default": true}, m{"use_default": true, "use_immutable_subject": true}},
		"nothing there yet":        {"ActionsRepositoryAllowedActions", nil, m{"verified_allowed": true}, m{"verified_allowed": true}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := runHooks(t, c.kind, c.now, c.spec)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("sent %v\nwant %v", got, c.want)
			}
		})
	}
}

// A list GitHub never answers cannot be kept, so a spec that would replace
// it has to name it.
func TestUnreadRepositoriesNamed(t *testing.T) {
	for kind, field := range needsRepositories {
		body := map[string]any{field: "selected"}
		if kind == "AgentsOrganizationSecret" {
			body["encrypted_value"], body["key_id"] = "sealed", "k1"
		}
		if _, err := runHooks(t, kind, nil, body); err == nil || !strings.Contains(err.Error(), "selected_repository_ids is required") {
			t.Errorf("%s: selected without a list: %v", kind, err)
		}
		body["selected_repository_ids"] = []any{}
		if _, err := runHooks(t, kind, nil, body); err != nil {
			t.Errorf("%s: selected with a list: %v", kind, err)
		}
	}
}

// Every settings kind written with a PUT keeps each optional field its CRD
// has, so a new kind or field cannot be left out without a reason.
func TestEveryPutSettingKeepsUnnamed(t *testing.T) {
	reasons := map[string]string{
		"ActionsRepositoryPermissions": "its live recording has to be made again first",
	}
	f, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	crds := crdSpecs(t)
	for i := range f.Kinds {
		k := &f.Kinds[i]
		if k.Shape != descriptor.Settings || k.Update == nil || k.Update.Method != http.MethodPut || reasons[k.Kind] != "" {
			continue
		}
		optional := optionalFields(k, crds[k.Kind+"."+k.Group])
		rule := keepUnnamed[k.Kind]
		if len(optional) == 1 && len(rule.fields) == 0 && len(crds[k.Kind+"."+k.Group].Properties) == len(k.Params)+1+controls(crds[k.Kind+"."+k.Group]) {
			continue // the only field: a spec without it asks for nothing
		}
		for _, field := range optional {
			if !k.IsWriteOnly(field) && !slices.Contains(rule.fields, field) {
				t.Errorf("%s: a PUT without %s may reset it: add it to keepUnnamed, or a reason here", k.Kind, field)
			}
		}
	}
}

// controlFields are in every kind's spec and never sent.
var controlFields = []string{"connectionRef", "secretRefs", "fieldRefs", "writeSecretRef", "replaceOnChange"}

func controls(spec crdSchema) int {
	n := 0
	for _, f := range controlFields {
		if _, ok := spec.Properties[f]; ok {
			n++
		}
	}
	return n
}

// optionalFields are the fields of a kind's body that its CRD does not
// require.
func optionalFields(k *descriptor.Kind, spec crdSchema) []string {
	var out []string
	for field := range spec.Properties {
		if slices.Contains(controlFields, field) {
			continue
		}
		isParam := slices.ContainsFunc(k.Params, func(p descriptor.Param) bool { return p.Field == field })
		if !isParam && !requires(spec, field) {
			out = append(out, field)
		}
	}
	slices.Sort(out)
	return out
}

func requires(spec crdSchema, field string) bool {
	for _, v := range spec.Validations {
		if strings.HasPrefix(v.Message, "spec."+field+" is required") {
			return true
		}
	}
	return false
}
