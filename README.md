# github-krm-extensions

Kubernetes kinds for the GitHub configuration that Terraform's
`integrations/github` provider manages. The only official GitHub operator,
actions-runner-controller, runs Actions runners and manages no GitHub
configuration. So these kinds cover the provider's resources themselves:
repositories, organization settings, teams and rulesets included.

Until 2026-11-26 those four were left to a community operator, Interhyp's
git-hubby. It is young (v0.13, API `v1alpha1`) and mostly one maintainer's
work. Its objects also reset or remove whatever their spec leaves out,
which is unsafe when adopting an estate that already exists. So we built
our own kinds (HFL-777).

By the numbers: `integrations/github` is the #20 Terraform provider by
downloads (421,560,601), and version 6.13.0 has 88 resources. This
repository has **164 kinds**: 84 stand in for **83** of the 88 (some
resources take several kinds, some kinds several resources), and 80 cover
settings Terraform has no resource for. The other 5 Terraform resources
will not be built ("Not covered", below). Each kind is listed below with
its Terraform equivalent.

**Readiness.** Every kind passes create, update, drift repair and delete
against a fake built from the same descriptors (`TestEveryKindOnFake`).
36 kinds have also passed against the real API, in a test organization on
GitHub's free plan (`hack/live/live.yaml`, `hack/live/records.json`).
`zz_generated.report.md` gives each kind's readiness.

## How it works

The kinds are generated, not hand-written. `hack/gen/vendor.yaml` pins
GitHub's OpenAPI spec; [krm-rest-runtime](https://github.com/highfivelabs/krm-rest-runtime)'s
generator finds every resource the API exposes in a create/read/update/delete
shape, keeps those that stand in for a Terraform resource in the gap list
(`hack/gen/terraform-gaps.json`) or are listed in `vendor.yaml`'s
`overrides.apiKinds` because Terraform has none (`hack/gen/api-kinds.patch`
adds that to the generator until it ships there, HFL-1640), and writes:

- `types.yaml`: per kind, its API calls, path parameters and Terraform equivalents
- `config/crds/`: one CRD per kind, its spec the API's request body
- `zz_generated.report.md`: the full list

One generic manager (`cmd/manager`) runs every kind on krm-rest-runtime's
reconciler: it creates the resource, reads it back every 10 minutes and
puts back anything changed outside Kubernetes, and deletes it with the
object. Spec fields keep GitHub's own names, so the API reference
applies field for field. Path parameters are spec fields too.

Hand corrections to the automatic matching (a Terraform type matched to
the wrong API path, or not matched) are in `vendor.yaml`'s `overrides`.
Resources GitHub manages only through GraphQL have no OpenAPI description:
each is a hand-written file in `hack/gen/graphql/` (its documents, as the
Terraform provider sends them, and how the spec fills their variables),
naming its sources at the top; `vendor.yaml`'s `graphql` names the
endpoint, `/graphql`. REST resources no OpenAPI item describes as one
(a branch: made on `.../git/refs`, read at `.../git/ref/heads/<branch>`),
or that the spec leaves out (EMU group mappings), and the whole-set kinds,
are hand-written files in `hack/gen/kinds/` in the same format, their
calls REST.

## Secrets

GitHub wants secret values encrypted with the repository's (or
organization's, or environment's) public key. Give the plain value as
`spec.secretRefs.value`; the manager fetches the public key, encrypts
the value (libsodium sealed box) and sends `encrypted_value` and `key_id`.

## Settings a manifest leaves out

A settings kind takes over what an organization or repository already has.
GitHub writes many of these settings with one PUT, and does not say what
happens to a field the PUT leaves out. So for those kinds the manager first
reads the setting and sends GitHub's current value for each field the
manifest does not name (`keep_unnamed.go`): naming one allowed-actions
pattern does not turn off verified creators, and a new Copilot runner label
does not drop the runner group. Kinds written with PATCH send only what the
manifest names.

Some kinds write a list of repositories that GitHub does not read back, so
the manager cannot keep it. `AgentsOrganizationSecret` and
`OrganizationImmutableReleases` refuse `selected` without
`selected_repository_ids`. `ActionsOrganizationSecret`,
`DependabotOrganizationSecret`, `CodespacesOrganizationSecret` and
`CodespacesUserSecret` do not refuse it (the first three lists can also be
managed by a kind of their own): give `selected_repository_ids` when you
adopt one that is limited to selected repositories.

Four older kinds do not do this yet, so name every field when you adopt an
existing one: `ActionsRepositoryPermissions`, `BranchProtectionV3`,
`RepositoryEnvironment` and `OrganizationCustomProperties`.

## Install

```sh
kubectl kustomize config/default | KO_DOCKER_REPO=<registry> ko resolve -f - | kubectl apply --server-side -f -
```

Then, in each namespace that manages GitHub, a Secret with
`token` and a Connection named `default`
(`config/samples/connection.yaml`). Objects use it unless
`spec.connectionRef.name` names another. Secret values (tokens, passwords,
secret values) go in a Kubernetes Secret, not the spec:
`spec.secretRefs: {<field>: {name, key}}` fills that body field.

To run only some API groups, install those groups' CRDs from `config/crds`
and pass `--groups` to the manager.

## Kinds

| Kind | Terraform equivalent | Shape | Read |
| --- | --- | --- | --- |
| `actions.github.hfl.dev/v1alpha1` `ActionsEnvironmentSecret` | `github_actions_environment_secret` | upsert | `GET /repos/{owner}/{repo}/environments/{environment_name}/secrets/{secret_name}` |
| `actions.github.hfl.dev/v1alpha1` `ActionsEnvironmentVariable` | `github_actions_environment_variable` | crud | `GET /repos/{owner}/{repo}/environments/{environment_name}/variables/{name}` |
| `actions.github.hfl.dev/v1alpha1` `ActionsHostedRunner` | `github_actions_hosted_runner` | crud | `GET /orgs/{org}/actions/hosted-runners/{hosted_runner_id}` |
| `actions.github.hfl.dev/v1alpha1` `ActionsOrganizationAllowedActions` | `github_actions_organization_permissions` | settings | `GET /orgs/{org}/actions/permissions/selected-actions` |
| `actions.github.hfl.dev/v1alpha1` `ActionsOrganizationArtifactRetention` | — | settings | `GET /orgs/{org}/actions/permissions/artifact-and-log-retention` |
| `actions.github.hfl.dev/v1alpha1` `ActionsOrganizationCacheRetention` | — | settings | `GET /organizations/{org}/actions/cache/retention-limit` |
| `actions.github.hfl.dev/v1alpha1` `ActionsOrganizationCacheStorage` | — | settings | `GET /organizations/{org}/actions/cache/storage-limit` |
| `actions.github.hfl.dev/v1alpha1` `ActionsOrganizationEnabledRepositories` | `github_actions_organization_permissions` | settings | `GET /orgs/{org}/actions/permissions/repositories` |
| `actions.github.hfl.dev/v1alpha1` `ActionsOrganizationForkPullRequestApproval` | — | settings | `GET /orgs/{org}/actions/permissions/fork-pr-contributor-approval` |
| `actions.github.hfl.dev/v1alpha1` `ActionsOrganizationOidcSubjectClaimCustomizationTemplate` | `github_actions_organization_oidc_subject_claim_customization_template` | settings | `GET /orgs/{org}/actions/oidc/customization/sub` |
| `actions.github.hfl.dev/v1alpha1` `ActionsOrganizationPermissions` | `github_actions_organization_permissions` | settings | `GET /orgs/{org}/actions/permissions` |
| `actions.github.hfl.dev/v1alpha1` `ActionsOrganizationPolicy` | — | crud | `GET /orgs/{org}/actions/policies/{policy_id}` |
| `actions.github.hfl.dev/v1alpha1` `ActionsOrganizationPrivateForkWorkflows` | — | settings | `GET /orgs/{org}/actions/permissions/fork-pr-workflows-private-repos` |
| `actions.github.hfl.dev/v1alpha1` `ActionsOrganizationSecret` | `github_actions_organization_secret` | upsert | `GET /orgs/{org}/actions/secrets/{secret_name}` |
| `actions.github.hfl.dev/v1alpha1` `ActionsOrganizationSecretRepository` | `github_actions_organization_secret_repositories`, `github_actions_organization_secret_repository` | settings | `GET /orgs/{org}/actions/secrets/{secret_name}/repositories` |
| `actions.github.hfl.dev/v1alpha1` `ActionsOrganizationSelfHostedRunnerRepositories` | — | settings | `GET /orgs/{org}/actions/permissions/self-hosted-runners/repositories` |
| `actions.github.hfl.dev/v1alpha1` `ActionsOrganizationSelfHostedRunners` | — | settings | `GET /orgs/{org}/actions/permissions/self-hosted-runners` |
| `actions.github.hfl.dev/v1alpha1` `ActionsOrganizationVariable` | `github_actions_organization_variable` | crud | `GET /orgs/{org}/actions/variables/{name}` |
| `actions.github.hfl.dev/v1alpha1` `ActionsOrganizationVariableRepository` | `github_actions_organization_variable_repositories`, `github_actions_organization_variable_repository` | settings | `GET /orgs/{org}/actions/variables/{name}/repositories` |
| `actions.github.hfl.dev/v1alpha1` `ActionsOrganizationWorkflowPermissions` | `github_actions_organization_workflow_permissions` | settings | `GET /orgs/{org}/actions/permissions/workflow` |
| `actions.github.hfl.dev/v1alpha1` `ActionsRepositoryAccessLevel` | `github_actions_repository_access_level` | settings | `GET /repos/{owner}/{repo}/actions/permissions/access` |
| `actions.github.hfl.dev/v1alpha1` `ActionsRepositoryAllowedActions` | `github_actions_repository_permissions` | settings | `GET /repos/{owner}/{repo}/actions/permissions/selected-actions` |
| `actions.github.hfl.dev/v1alpha1` `ActionsRepositoryArtifactRetention` | — | settings | `GET /repos/{owner}/{repo}/actions/permissions/artifact-and-log-retention` |
| `actions.github.hfl.dev/v1alpha1` `ActionsRepositoryCacheRetention` | — | settings | `GET /repos/{owner}/{repo}/actions/cache/retention-limit` |
| `actions.github.hfl.dev/v1alpha1` `ActionsRepositoryCacheStorage` | — | settings | `GET /repos/{owner}/{repo}/actions/cache/storage-limit` |
| `actions.github.hfl.dev/v1alpha1` `ActionsRepositoryForkPullRequestApproval` | — | settings | `GET /repos/{owner}/{repo}/actions/permissions/fork-pr-contributor-approval` |
| `actions.github.hfl.dev/v1alpha1` `ActionsRepositoryOidcSubjectClaimCustomizationTemplate` | `github_actions_repository_oidc_subject_claim_customization_template` | settings | `GET /repos/{owner}/{repo}/actions/oidc/customization/sub` |
| `actions.github.hfl.dev/v1alpha1` `ActionsRepositoryPermissions` | `github_actions_repository_permissions` | settings | `GET /repos/{owner}/{repo}/actions/permissions` |
| `actions.github.hfl.dev/v1alpha1` `ActionsRepositoryPolicy` | — | crud | `GET /repos/{owner}/{repo}/actions/policies/{policy_id}` |
| `actions.github.hfl.dev/v1alpha1` `ActionsRepositoryPrivateForkWorkflows` | — | settings | `GET /repos/{owner}/{repo}/actions/permissions/fork-pr-workflows-private-repos` |
| `actions.github.hfl.dev/v1alpha1` `ActionsRunnerGroup` | `github_actions_runner_group` | crud | `GET /orgs/{org}/actions/runner-groups/{runner_group_id}` |
| `actions.github.hfl.dev/v1alpha1` `ActionsRunnerGroupRepositories` | `github_actions_runner_group` | settings | `GET /orgs/{org}/actions/runner-groups/{runner_group_id}/repositories` |
| `actions.github.hfl.dev/v1alpha1` `ActionsRunnerGroupRunners` | — | settings | `GET /orgs/{org}/actions/runner-groups/{runner_group_id}/runners` |
| `actions.github.hfl.dev/v1alpha1` `ActionsSecret` | `github_actions_secret` | upsert | `GET /repos/{owner}/{repo}/actions/secrets/{secret_name}` |
| `actions.github.hfl.dev/v1alpha1` `ActionsVariable` | `github_actions_variable` | crud | `GET /repos/{owner}/{repo}/actions/variables/{name}` |
| `agents.github.hfl.dev/v1alpha1` `AgentsOrganizationSecret` | — | upsert | `GET /orgs/{org}/agents/secrets/{secret_name}` |
| `agents.github.hfl.dev/v1alpha1` `AgentsOrganizationSecretRepositories` | — | settings | `GET /orgs/{org}/agents/secrets/{secret_name}/repositories` |
| `agents.github.hfl.dev/v1alpha1` `AgentsOrganizationVariable` | — | crud | `GET /orgs/{org}/agents/variables/{name}` |
| `agents.github.hfl.dev/v1alpha1` `AgentsOrganizationVariableRepositories` | — | settings | `GET /orgs/{org}/agents/variables/{name}/repositories` |
| `agents.github.hfl.dev/v1alpha1` `AgentsPullRequestMerge` | — | upsert | `GET /agents/repos/{owner}/{repo}/pulls/{pull_number}/agent-merge` |
| `agents.github.hfl.dev/v1alpha1` `AgentsRepositoryAutomation` | — | crud | `GET /agents/repos/{owner}/{repo}/automations/{automation_id}` |
| `agents.github.hfl.dev/v1alpha1` `AgentsRepositorySecret` | — | upsert | `GET /repos/{owner}/{repo}/agents/secrets/{secret_name}` |
| `agents.github.hfl.dev/v1alpha1` `AgentsRepositoryVariable` | — | crud | `GET /repos/{owner}/{repo}/agents/variables/{name}` |
| `app.github.hfl.dev/v1alpha1` `AppInstallationRepository` | `github_app_installation_repository` | upsert | `GET /user/installations/{installation_id}/repositories`, the element whose `id` is `{repository_id}` |
| `app.github.hfl.dev/v1alpha1` `AppInstallationRepositorySet` | `github_app_installation_repositories` | set | `GET /user/installations/{installation_id}/repositories`, every element |
| `branch.github.hfl.dev/v1alpha1` `Branch` | `github_branch` | upsert | `GET /repos/{owner}/{repo}/git/ref/heads/{+branch}` |
| `branch.github.hfl.dev/v1alpha1` `BranchDefault` | `github_branch_default` | settings | `GET /repos/{owner}/{repo}` |
| `branch.github.hfl.dev/v1alpha1` `BranchProtection` | `github_branch_protection` | crud | GraphQL `BranchProtectionRule` |
| `branch.github.hfl.dev/v1alpha1` `BranchProtectionV3` | `github_branch_protection_v3` | upsert | `GET /repos/{owner}/{repo}/branches/{branch}/protection` |
| `branch.github.hfl.dev/v1alpha1` `BranchProtectionV3Signatures` | `github_branch_protection_v3` | upsert | `GET /repos/{owner}/{repo}/branches/{branch}/protection/required_signatures` |
| `codespaces.github.hfl.dev/v1alpha1` `CodespacesOrganizationSecret` | `github_codespaces_organization_secret` | upsert | `GET /orgs/{org}/codespaces/secrets/{secret_name}` |
| `codespaces.github.hfl.dev/v1alpha1` `CodespacesOrganizationSecretRepositories` | `github_codespaces_organization_secret_repositories` | settings | `GET /orgs/{org}/codespaces/secrets/{secret_name}/repositories` |
| `codespaces.github.hfl.dev/v1alpha1` `CodespacesSecret` | `github_codespaces_secret` | upsert | `GET /repos/{owner}/{repo}/codespaces/secrets/{secret_name}` |
| `codespaces.github.hfl.dev/v1alpha1` `CodespacesUserSecret` | `github_codespaces_user_secret` | upsert | `GET /user/codespaces/secrets/{secret_name}` |
| `codespaces.github.hfl.dev/v1alpha1` `CodespacesUserSecretRepositories` | — | settings | `GET /user/codespaces/secrets/{secret_name}/repositories` |
| `dependabot.github.hfl.dev/v1alpha1` `DependabotOrganizationSecret` | `github_dependabot_organization_secret` | upsert | `GET /orgs/{org}/dependabot/secrets/{secret_name}` |
| `dependabot.github.hfl.dev/v1alpha1` `DependabotOrganizationSecretRepository` | `github_dependabot_organization_secret_repositories`, `github_dependabot_organization_secret_repository` | settings | `GET /orgs/{org}/dependabot/secrets/{secret_name}/repositories` |
| `dependabot.github.hfl.dev/v1alpha1` `DependabotSecret` | `github_dependabot_secret` | upsert | `GET /repos/{owner}/{repo}/dependabot/secrets/{secret_name}` |
| `enterprise.github.hfl.dev/v1alpha1` `EnterpriseActionsAllowedActions` | `github_enterprise_actions_permissions` | settings | `GET /enterprises/{enterprise}/actions/permissions/selected-actions` |
| `enterprise.github.hfl.dev/v1alpha1` `EnterpriseActionsArtifactRetention` | — | settings | `GET /enterprises/{enterprise}/actions/permissions/artifact-and-log-retention` |
| `enterprise.github.hfl.dev/v1alpha1` `EnterpriseActionsCacheRetention` | — | settings | `GET /enterprises/{enterprise}/actions/cache/retention-limit` |
| `enterprise.github.hfl.dev/v1alpha1` `EnterpriseActionsCacheStorage` | — | settings | `GET /enterprises/{enterprise}/actions/cache/storage-limit` |
| `enterprise.github.hfl.dev/v1alpha1` `EnterpriseActionsEnabledOrganizations` | `github_enterprise_actions_permissions` | settings | `GET /enterprises/{enterprise}/actions/permissions/organizations` |
| `enterprise.github.hfl.dev/v1alpha1` `EnterpriseActionsForkPullRequestApproval` | — | settings | `GET /enterprises/{enterprise}/actions/permissions/fork-pr-contributor-approval` |
| `enterprise.github.hfl.dev/v1alpha1` `EnterpriseActionsPermissions` | `github_enterprise_actions_permissions` | settings | `GET /enterprises/{enterprise}/actions/permissions` |
| `enterprise.github.hfl.dev/v1alpha1` `EnterpriseActionsPrivateForkWorkflows` | — | settings | `GET /enterprises/{enterprise}/actions/permissions/fork-pr-workflows-private-repos` |
| `enterprise.github.hfl.dev/v1alpha1` `EnterpriseActionsRunnerGroup` | `github_enterprise_actions_runner_group` | crud | `GET /enterprises/{enterprise}/actions/runner-groups/{runner_group_id}` |
| `enterprise.github.hfl.dev/v1alpha1` `EnterpriseActionsRunnerGroupOrganizations` | `github_enterprise_actions_runner_group` | settings | `GET /enterprises/{enterprise}/actions/runner-groups/{runner_group_id}/organizations` |
| `enterprise.github.hfl.dev/v1alpha1` `EnterpriseActionsSelfHostedRunners` | — | settings | `GET /enterprises/{enterprise}/actions/permissions/self-hosted-runners` |
| `enterprise.github.hfl.dev/v1alpha1` `EnterpriseActionsWorkflowPermissions` | `github_enterprise_actions_workflow_permissions` | settings | `GET /enterprises/{enterprise}/actions/permissions/workflow` |
| `enterprise.github.hfl.dev/v1alpha1` `EnterpriseCodeSecurityConfiguration` | — | crud | `GET /enterprises/{enterprise}/code-security/configurations/{configuration_id}` |
| `enterprise.github.hfl.dev/v1alpha1` `EnterpriseCodeSecurityDefault` | — | settings | `GET /enterprises/{enterprise}/code-security/configurations/defaults` |
| `enterprise.github.hfl.dev/v1alpha1` `EnterpriseCopilotCodeReviewPolicy` | — | settings | `GET /enterprises/{enterprise}/copilot/policies/code-review` |
| `enterprise.github.hfl.dev/v1alpha1` `EnterpriseIpAllowListEntry` | `github_enterprise_ip_allow_list_entry` | crud | GraphQL `IpAllowListEntry` |
| `enterprise.github.hfl.dev/v1alpha1` `EnterpriseOrganization` | `github_enterprise_organization` | crud | GraphQL `CreateEnterpriseOrganization`, then `GET /orgs/{id}` |
| `enterprise.github.hfl.dev/v1alpha1` `EnterpriseSecurityAnalysisSettings` | `github_enterprise_security_analysis_settings` | settings | `GET /enterprises/{enterprise}/code_security_and_analysis` |
| `gist.github.hfl.dev/v1alpha1` `Gist` | — | crud | `GET /gists/{gist_id}` |
| `gist.github.hfl.dev/v1alpha1` `GistComment` | — | crud | `GET /gists/{gist_id}/comments/{comment_id}` |
| `gist.github.hfl.dev/v1alpha1` `GistStar` | — | upsert | `GET /gists/{gist_id}/star` |
| `issue.github.hfl.dev/v1alpha1` `Issue` | `github_issue` | crud | `GET /repos/{owner}/{repo}/issues/{issue_number}` |
| `emu.github.hfl.dev/v1alpha1` `EmuGroupMapping` | `github_emu_group_mapping` | upsert | `GET /orgs/{org}/teams/{team_slug}/external-groups`, the element whose `group_id` is `{group_id}` |
| `issue.github.hfl.dev/v1alpha1` `IssueLabel` | `github_issue_label` | crud | `GET /repos/{owner}/{repo}/labels/{name}` |
| `issue.github.hfl.dev/v1alpha1` `IssueLabelSet` | `github_issue_labels` | set | `GET /repos/{owner}/{repo}/labels`, every element |
| `membership.github.hfl.dev/v1alpha1` `Membership` | `github_membership` | upsert | `GET /orgs/{org}/memberships/{username}` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationBlock` | `github_organization_block` | upsert | `GET /orgs/{org}/blocks/{username}` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationBudget` | — | crud | `GET /organizations/{org}/settings/billing/budgets/{budget_id}` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationCampaign` | — | crud | `GET /orgs/{org}/campaigns/{campaign_number}` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationCodeScanningAiScan` | — | settings | `GET /orgs/{org}/code-scanning/ai-scan` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationCodeSecurityConfiguration` | — | crud | `GET /orgs/{org}/code-security/configurations/{configuration_id}` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationCodeSecurityDefault` | — | settings | `GET /orgs/{org}/code-security/configurations/defaults` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationCopilotCodeReviewPolicy` | — | settings | `GET /orgs/{org}/copilot/policies/code-review` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationCopilotCodeReviewRunner` | — | settings | `GET /orgs/{org}/copilot/code-review/runner` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationCopilotCodeReviewSettings` | — | settings | `GET /orgs/{org}/copilot/code-review/settings` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationCopilotCodingAgentPermissions` | — | settings | `GET /orgs/{org}/copilot/coding-agent/permissions` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationCopilotCodingAgentRepositories` | — | settings | `GET /orgs/{org}/copilot/coding-agent/permissions/repositories` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationCopilotSpace` | — | crud | `GET /orgs/{org}/copilot-spaces/{id}` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationCopilotSpaceResource` | — | crud | `GET /orgs/{org}/copilot-spaces/{space_number}/resources/{space_resource_id}` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationCustomProperties` | `github_organization_custom_properties` | upsert | `GET /orgs/{org}/properties/schema/{custom_property_name}` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationImmutableReleases` | — | settings | `GET /orgs/{org}/settings/immutable-releases` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationImmutableReleasesRepositories` | — | settings | `GET /orgs/{org}/settings/immutable-releases/repositories` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationInteractionLimit` | — | upsert | `GET /orgs/{org}/interaction-limits` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationNetworkConfiguration` | — | crud | `GET /orgs/{org}/settings/network-configurations/{network_configuration_id}` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationPrivateRegistry` | — | crud | `GET /orgs/{org}/private-registries/{secret_name}` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationProjectItem` | — | crud | `GET /orgs/{org}/projectsV2/{project_number}/items/{id}` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationPublicMember` | — | upsert | `GET /orgs/{org}/public_members/{username}` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationPullRequestCreationCap` | — | settings | `GET /orgs/{org}/interaction-limits/pulls/creation-cap` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationRepositoryRole` | `github_organization_custom_role`, `github_organization_repository_role` | crud | `GET /orgs/{org}/custom-repository-roles/{role_id}` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationRole` | `github_organization_role` | crud | `GET /orgs/{org}/organization-roles/{role_id}` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationRoleTeam` | `github_organization_role_team`, `github_organization_role_team_assignment`, `github_organization_security_manager` | upsert | `GET /orgs/{org}/organization-roles/{role_id}/teams`, the element whose `slug` is `{team_slug}` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationRoleUser` | `github_organization_role_user` | upsert | `GET /orgs/{org}/organization-roles/{role_id}/users`, the element whose `login` is `{username}` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationRuleset` | `github_organization_ruleset` | crud | `GET /orgs/{org}/rulesets/{ruleset_id}` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationSecretScanningPatternConfiguration` | — | settings | `GET /orgs/{org}/secret-scanning/pattern-configurations` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationSettings` | `github_organization_settings` | settings | `GET /orgs/{id}` |
| `organization.github.hfl.dev/v1alpha1` `OrganizationWebhook` | `github_organization_webhook` | crud | `GET /orgs/{org}/hooks/{hook_id}` |
| `release.github.hfl.dev/v1alpha1` `Release` | `github_release` | crud | `GET /repos/{owner}/{repo}/releases/{release_id}` |
| `repository.github.hfl.dev/v1alpha1` `Repository` | `github_repository` | crud | `GET /repos/{owner}/{id}` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryAutolinkReference` | `github_repository_autolink_reference` | crud | `GET /repos/{owner}/{repo}/autolinks/{autolink_id}` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryCodeQualitySetup` | — | settings | `GET /repos/{owner}/{repo}/code-quality/setup` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryCodeScanningAiScan` | — | settings | `GET /repos/{owner}/{repo}/code-scanning/ai-scan` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryCodeScanningDefaultSetup` | — | settings | `GET /repos/{owner}/{repo}/code-scanning/default-setup` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryCollaborator` | `github_repository_collaborator`, `github_repository_collaborators` | upsert | `GET /repos/{owner}/{repo}/collaborators/{username}` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryCopilotCodeReviewSettings` | — | settings | `GET /repos/{owner}/{repo}/copilot/code-review/settings` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryCustomProperty` | `github_repository_custom_property` | upsert | `GET /repos/{owner}/{repo}/properties/values` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryDependabotRunnerSettings` | — | settings | `GET /repos/{owner}/{repo}/dependabot/runner-settings` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryDependabotSecurityUpdate` | `github_repository_dependabot_security_updates` | settings | `GET /repos/{owner}/{repo}/automated-security-fixes` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryDeployKey` | `github_repository_deploy_key` | crud | `GET /repos/{owner}/{repo}/keys/{key_id}` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryDeploymentBranchPolicy` | `github_repository_deployment_branch_policy`, `github_repository_environment_deployment_policy` | crud | `GET /repos/{owner}/{repo}/environments/{environment_name}/deployment-branch-policies/{branch_policy_id}` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryDiscussionSetting` | `github_repository` | settings | GraphQL `RepositoryDiscussions` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryEnvironment` | `github_repository_environment` | upsert | `GET /repos/{owner}/{repo}/environments/{environment_name}` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryEnvironmentProtectionRule` | — | crud | `GET /repos/{owner}/{repo}/environments/{environment_name}/deployment_protection_rules/{protection_rule_id}` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryFile` | `github_repository_file` | upsert | `GET /repos/{owner}/{repo}/contents/{path}` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryImmutableReleases` | — | upsert | `GET /repos/{owner}/{repo}/immutable-releases` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryInteractionLimit` | — | upsert | `GET /repos/{owner}/{repo}/interaction-limits` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryMilestone` | `github_repository_milestone` | crud | `GET /repos/{owner}/{repo}/milestones/{milestone_number}` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryPagesSite` | `github_repository_pages` | upsert | `GET /repos/{owner}/{repo}/pages` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryPrivateVulnerabilityReporting` | — | upsert | `GET /repos/{owner}/{repo}/private-vulnerability-reporting` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryPullRequest` | `github_repository_pull_request` | crud | `GET /repos/{owner}/{repo}/pulls/{pull_number}` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryPullRequestCreationCap` | — | settings | `GET /repos/{owner}/{repo}/interaction-limits/pulls/creation-cap` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryPullRequestCreationCapBypass` | — | assoc | `GET /repos/{owner}/{repo}/interaction-limits/pulls/bypass-list` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryRuleset` | `github_repository_ruleset` | crud | `GET /repos/{owner}/{repo}/rulesets/{ruleset_id}` |
| `repository.github.hfl.dev/v1alpha1` `RepositorySubscription` | — | upsert | `GET /repos/{owner}/{repo}/subscription` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryTopics` | `github_repository_topics` | settings | `GET /repos/{owner}/{repo}/topics` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryVulnerabilityAlerts` | `github_repository_vulnerability_alerts` | upsert | `GET /repos/{owner}/{repo}/vulnerability-alerts` |
| `repository.github.hfl.dev/v1alpha1` `RepositoryWebhook` | `github_repository_webhook` | crud | `GET /repos/{owner}/{repo}/hooks/{hook_id}` |
| `team.github.hfl.dev/v1alpha1` `Team` | `github_team` | crud | `GET /orgs/{org}/teams/{id}` |
| `team.github.hfl.dev/v1alpha1` `TeamCopilotCustomizations` | — | upsert | `GET /orgs/{org}/teams/{team_slug}/copilot/customizations` |
| `team.github.hfl.dev/v1alpha1` `TeamMembers` | `github_team_members` | set | `GET /orgs/{org}/teams/{team_slug}/members`, every element |
| `team.github.hfl.dev/v1alpha1` `TeamMembership` | `github_team_membership` | upsert | `GET /teams/{team_id}/memberships/{username}` |
| `team.github.hfl.dev/v1alpha1` `TeamRepository` | `github_team_repository` | upsert | `GET /teams/{team_id}/repos/{owner}/{repo}` |
| `team.github.hfl.dev/v1alpha1` `TeamSettings` | `github_team_settings` | settings | GraphQL `TeamReviewAssignment` |
| `team.github.hfl.dev/v1alpha1` `TeamSyncGroupMapping` | `github_team_sync_group_mapping` | settings | `GET /orgs/{org}/teams/{team_slug}/team-sync/group-mappings` |
| `user.github.hfl.dev/v1alpha1` `UserBlockedUser` | — | upsert | `GET /user/blocks/{username}` |
| `user.github.hfl.dev/v1alpha1` `UserCodespace` | — | crud | `GET /user/codespaces/{id}` |
| `user.github.hfl.dev/v1alpha1` `UserCopilotSpace` | — | crud | `GET /users/{username}/copilot-spaces/{id}` |
| `user.github.hfl.dev/v1alpha1` `UserCopilotSpaceResource` | — | crud | `GET /users/{username}/copilot-spaces/{space_number}/resources/{space_resource_id}` |
| `user.github.hfl.dev/v1alpha1` `UserFollowedUser` | — | upsert | `GET /user/following/{username}` |
| `user.github.hfl.dev/v1alpha1` `UserGpgKey` | `github_user_gpg_key` | crud | `GET /user/gpg_keys/{gpg_key_id}` |
| `user.github.hfl.dev/v1alpha1` `UserInteractionLimit` | — | upsert | `GET /user/interaction-limits` |
| `user.github.hfl.dev/v1alpha1` `UserProfile` | — | settings | `GET /user` |
| `user.github.hfl.dev/v1alpha1` `UserProjectItem` | — | crud | `GET /users/{username}/projectsV2/{project_number}/items/{id}` |
| `user.github.hfl.dev/v1alpha1` `UserSshKey` | `github_user_ssh_key` | crud | `GET /user/keys/{key_id}` |
| `user.github.hfl.dev/v1alpha1` `UserSshSigningKey` | — | crud | `GET /user/ssh_signing_keys/{ssh_signing_key_id}` |
| `user.github.hfl.dev/v1alpha1` `UserStarredRepository` | — | upsert | `GET /user/starred/{owner}/{repo}` |
| `workflow.github.hfl.dev/v1alpha1` `WorkflowRepositoryPermissions` | `github_workflow_repository_permissions` | settings | `GET /repos/{owner}/{repo}/actions/permissions/workflow` |

GitHub cannot delete an issue or a pull request: deleting an `Issue` or a
`RepositoryPullRequest` object closes it (`PATCH` with `state: closed`), as
Terraform's destroy does, and the closed one stays in the repository.

`RepositoryDependabotSecurityUpdate.spec.enabled` controls whether Dependabot
opens security update pull requests. It defaults to `true`. GitHub requires
vulnerability alerts to be enabled before it can enable security updates.
Deleting this object disables security updates and leaves vulnerability alerts
unchanged.

`RepositoryEnvironment.spec.can_admins_bypass` sets whether administrators
can bypass the environment's deployment protection rules. Set it to `false`
to require the configured rules for administrators as well.

Terraform's Actions permissions resources hold settings GitHub keeps apart,
so each is a kind of its own. `ActionsOrganizationAllowedActions`,
`ActionsRepositoryAllowedActions` and `EnterpriseActionsAllowedActions` list
the actions that may run, and GitHub takes them only while the matching
permissions kind has `allowed_actions: selected`.
`ActionsOrganizationEnabledRepositories` and
`EnterpriseActionsEnabledOrganizations` need `enabled_repositories` or
`enabled_organizations: selected` there. `ActionsRunnerGroupRepositories` and
`EnterpriseActionsRunnerGroupOrganizations` change who may use a runner group
with `visibility: selected`; the group's own `selected_repository_ids` or
`selected_organization_ids` is used only when the group is made.

These lists of IDs hold the whole set and are written when the spec changes.
GitHub reads them back as repositories or organizations, so a change made
outside Kubernetes is not seen. The same is true of `ActionsRunnerGroupRunners`
(which self-hosted runners are in a group), `AgentsOrganizationSecretRepositories`,
`AgentsOrganizationVariableRepositories`, `CodespacesUserSecretRepositories` and
`OrganizationImmutableReleasesRepositories`. All but the user's Codespaces
secrets are used only while the secret, variable or setting they belong to is
limited to selected repositories.

Give such a list one owner. `AgentsOrganizationSecret`,
`AgentsOrganizationVariable`, `CodespacesUserSecret` and
`OrganizationImmutableReleases` have a `selected_repository_ids` of their own
and send it with each write, which replaces what a list object set and is not
seen by it. Use the list kinds for a secret, variable or setting managed
elsewhere.

An interaction limit always runs out, after six months at most.
`OrganizationInteractionLimit`, `RepositoryInteractionLimit` and
`UserInteractionLimit` set it again at the first sync after that, so the limit
holds until the object is deleted, but for the minutes between. A change to
`expiry` alone made outside Kubernetes is not seen. A limit on the
organization takes the place of its repositories' own, and GitHub refuses a
different one on a repository meanwhile. Deleting a `RepositoryInteractionLimit`
then lets the object go and leaves the repository's limit to GitHub, which may
apply it again, until it runs out, if the organization's is lifted.

`RepositoryPullRequestCreationCapBypass` is one user on the list of those a
repository's creation cap does not hold back; the others on it are left alone.

`OrganizationSecretScanningPatternConfiguration` sets push protection for the
patterns it names. GitHub reads the settings back in another form, so a change
made outside Kubernetes is not seen. It also refuses a write that does not
name the current version, which the manager reads and sends by itself. Each
custom pattern has a version too (`custom_pattern_version`), which the manager
does not fill in: name the one GitHub shows.

`AgentsRepositoryAutomation` runs a Copilot agent on a schedule or an event. A
`personal` one, the default, acts as the user whose token made it; a `shared`
one acts as the Copilot app. `AgentsPullRequestMerge` lets Copilot fix a pull
request and merge it; delete the object once the pull request is merged. Both need the repository's "Allow automations" setting.

What a Copilot Space refers to (`OrganizationCopilotSpace`, `UserCopilotSpace`)
is not part of the space: each repository, file, note, issue or pull request
is an `OrganizationCopilotSpaceResource` or a `UserCopilotSpaceResource`.

`OrganizationProjectItem` and `UserProjectItem` put an issue or a pull request
on a project, and take it off when deleted. They do not set the item's fields,
such as its status, and GitHub drops those values with the item: made again, it
starts empty. To delete the object and keep the item, set the
`krm.hfl.dev/deletion-policy: abandon` annotation first.

An `OrganizationCampaign` keeps the alerts it was made with. GitHub reads its
managers back as whole users and teams, so a manager changed outside
Kubernetes is not seen, and closing a campaign is done on GitHub.

Some kinds act on the account whose token the Connection holds, which should
be one made for the purpose: `UserProfile`, `UserBlockedUser`,
`UserFollowedUser`, `UserStarredRepository`, `GistStar`,
`RepositorySubscription`, `OrganizationPublicMember` (whose `username` must be
that account), `Gist` and `UserCodespace`. Deleting a `UserProfile` object
leaves the profile, and an `email` changed on GitHub is not seen.

A `Gist` update changes the files the spec names and leaves the others: to
remove a file, remove it on GitHub too. A gist that is not public can still be
read by anyone with its URL.

A `UserCodespace` costs money while it runs. Deleting the object deletes the
codespace, with any work not pushed, so it waits for
`krm.hfl.dev/deletion-policy: delete` (or `abandon`). GitHub deletes a
codespace that has been idle for its retention period; the manager then makes
a new, empty one, which runs until it is idle. Set `retention_period_minutes`
to days: with 0, that repeats without end. A machine changed outside Kubernetes is not seen.

The kinds for artifact and log retention, fork pull requests, self-hosted
runners and cache limits have no Terraform equivalent. Like every settings
kind, deleting the object leaves the setting as it is. An organization or
enterprise can limit what a repository may set, and GitHub refuses more.

Some settings are only on or off, with no fields: `RepositoryImmutableReleases`,
`RepositoryPrivateVulnerabilityReporting` and `BranchProtectionV3Signatures`
(signed commits, `require_signed_commits` in Terraform). Making the object
turns the setting on and deleting it turns the setting off.

`OrganizationBudget` can stop paid use when it is spent
(`prevent_further_usage`). GitHub changes a budget's amount and alerts only,
so what it covers is set when it is made. `RepositoryEnvironmentProtectionRule`
adds a GitHub App's deployment protection rule to an environment by its
`integration_id`; it has no update either.

A code security configuration protects nothing by itself.
`OrganizationCodeSecurityDefault` and `EnterpriseCodeSecurityDefault` say
which new repositories get it. No kind attaches one to repositories that
exist already: GitHub does that by a one-time action. To stop a
configuration being a default, set `default_for_new_repos: none`; GitHub then
leaves it out of the list it is read from, so the same call is sent at every
sync until the object is deleted.

GitHub answers a few values in another form than it takes them: the
languages of `RepositoryCodeScanningDefaultSetup`, the review effort of the
Copilot code review settings and the state of
`OrganizationCopilotCodeReviewPolicy`. Those are written when the spec
changes, and a change made outside Kubernetes is not seen.

`RepositoryPagesSite` uses `spec.source` for branch-based publishing. Set its
`branch` to an existing branch and `path` to `/` or `/docs`. For a site
published by a GitHub Actions workflow, set `spec.build_type: workflow` and
omit `source`. A new site needs a source or build type. The controller
applies a configured `cname` and `https_enforced` through the update API
on a subsequent sync once the site exists. GitHub requires DNS to point to the site before it
can issue a certificate for a custom domain. Deleting the object disables
Pages.

### GitHub Enterprise Cloud kinds

The `EnterpriseActions...` kinds, `EnterpriseOrganization`,
`EnterpriseSecurityAnalysisSettings`, `EmuGroupMapping`,
`OrganizationRepositoryRole`, `OrganizationRole` and `TeamSyncGroupMapping`
use GitHub Enterprise Cloud APIs. They are served by the same host,
`api.github.com`, with the same `token`, so the namespace's usual Connection
works. A classic token needs `admin:enterprise` for the enterprise Actions
settings and security analysis settings, `manage_runners:enterprise` for
`EnterpriseActionsRunnerGroup`, and `admin:org` for the others (GitHub's API
reference for each operation says so); the account must be on Enterprise
Cloud. GitHub's api.github.com spec
leaves most of these operations out, so `hack/gen/supplement/ghec.yaml` and
`ghec-actions.yaml` take them from GitHub's own GHEC description at the same
pinned commit.

`OrganizationRoleTeam`, `OrganizationRoleUser` and `AppInstallationRepository`
are links GitHub makes with a PUT and removes with a DELETE but never reads
singly: the manager reads them by finding the team (by `slug`), user (by
`login`) or repository (by `id`) in the list Terraform reads too, asking for
100 a page. It reads one page, so a role assigned to more than 100 teams or
users, or an installation with more than 100 repositories, can read as
missing. Terraform's `github_organization_security_manager` assigns the
organization's predefined `security_manager` role to a team: an
`OrganizationRoleTeam` with that role's `roleID` (`GET /orgs/{org}/organization-roles`
lists the roles) does the same. `AppInstallationRepository` takes the
repository's numeric ID; its calls (`/user/installations/...`) act as the
token's user, who must have admin access to the repository, so its
Connection needs a user's token, not an app installation token. The role
kinds need an organization owner's token (`admin:org` for a classic one).

`EmuGroupMapping` connects a team of an Enterprise Managed Users
organization to its identity provider group: `PATCH` connects one (in place
of any other), `GET` lists the one there is, `DELETE` disconnects it. These
calls are in GitHub's GHEC description, not the api.github.com one;
`hack/gen/kinds/emu_group_mapping.yaml` describes them.

`EnterpriseOrganization` is made over GraphQL (`createEnterpriseOrganization`,
naming the enterprise by its node ID and the organization's administrators)
and read, changed and deleted over REST at `/orgs/{login}`, as Terraform
does: the reconciler reads a new organization back at once and sets what
the create cannot (its `description` and display `name`). Its
administrators are named on create only; a change to them is not applied.

`Branch` is a Git ref, `refs/heads/<branch>`: made by a `POST` to the
repository's refs at the commit `sha` (Terraform's `source_sha`; Terraform
can look up a source branch's tip instead, which this kind does not), read
at `.../git/ref/heads/<branch>`, deleted at `.../git/refs/heads/<branch>`.
A branch named `feature/x` keeps its slash in those paths. Its head moves
with every push, so `sha` is not compared with it; a changed `sha` moves
the branch there with a fast-forward update (Terraform re-creates it).

`IssueLabelSet` and `AppInstallationRepositorySet` hold a whole set: every
label of a repository (`labels`: name, color, description), every
repository an app installation reaches (`repository_ids`). The manager adds
what is missing, changes what differs and removes what the spec does not
list, one call each, as Terraform's `github_issue_labels` and
`github_app_installation_repositories` do; deleting the object removes
them. GitHub keeps an installation's last repository (its removal answers
422, taken as done). Terraform names repositories; this kind takes their
IDs, which GitHub's calls take.

`BranchDefault` is the `default_branch` field of `/repos/{owner}/{repo}`
alone (`hack/gen/supplement/default-branch.yaml`); like Terraform's
`github_branch_default`, deleting the object leaves the repository's default
branch as it is.

### GraphQL kinds

`BranchProtection`, `EnterpriseIpAllowListEntry`, `RepositoryDiscussionSetting`
and `TeamSettings` post to `https://api.github.com/graphql` (on GitHub
Enterprise Server, `https://<host>/api/graphql`, beside the Connection's
`/api/v3`), with the same `token`. They name what they act on by node ID,
as GitHub's GraphQL does: `BranchProtection`'s `repositoryId` and the actor
lists (who may push, dismiss reviews or bypass), `EnterpriseIpAllowListEntry`'s
`ownerId` (the enterprise), `TeamSettings`' `teamId`; the REST API answers
each object's `node_id`. Terraform takes names and slugs too and looks the
IDs up first. `BranchProtection`'s actor lists are read back as allowance
connections of the actors, so they are sent when the spec changes and not
compared. `TeamSettings` is a settings kind: deleting the object leaves the
team's review settings as they are (Terraform turns delegation off).

`RepositoryDiscussionSetting` manages the Discussions setting of an existing
repository. Set `spec.repositoryId` to its GraphQL node ID (the REST
repository response's `node_id`) and `spec.enabled` to `true` or `false`.
The Connection needs a token that can change the setting. Deleting the
object leaves the setting as it is.

`RepositoryFile` writes a file with the contents API: its update and delete
send the blob `sha` a read answers just before (and the delete, the spec's
`message` and `branch`). `spec.branch` is required: the read asks for that
branch's file. `content` (base64) is compared only when the spec changes,
since a read answers it re-encoded. `spec.path` keeps its slashes
(`docs/README.md` in `.../contents/docs/README.md`), as go-github sends it.

### Not covered

<!-- BEGIN generated: not covered (krmgen.py, from vendor.yaml hardBlocks and draftNotes) -->
5 of the 88 Terraform gap types have no kind: 5 are not built (`hardBlocks` in `hack/gen/vendor.yaml`).

| Terraform | Status | Why |
| --- | --- | --- |
| `github_organization_project` | not built | Projects (classic): GitHub has removed its REST API (the pinned REST description has only `projectsV2`; the classic `/projects/...` and `.../projects` paths are gone). |
| `github_project_card` | not built | Projects (classic): GitHub has removed its REST API (the pinned REST description has only `projectsV2`; the classic `/projects/...` and `.../projects` paths are gone). |
| `github_project_column` | not built | Projects (classic): GitHub has removed its REST API (the pinned REST description has only `projectsV2`; the classic `/projects/...` and `.../projects` paths are gone). |
| `github_repository_project` | not built | Projects (classic): GitHub has removed its REST API (the pinned REST description has only `projectsV2`; the classic `/projects/...` and `.../projects` paths are gone). |
| `github_user_invitation_accepter` | not built | An action (accept an invitation: `PATCH /user/repository_invitations/{invitation_id}`), not a resource to keep in a state: the invitation is gone once accepted, and nothing reads or undoes the acceptance. |
<!-- END generated: not covered -->

API resources without a kind, whether Terraform has them or not, are in
[`docs/coverage/priority.csv`](docs/coverage/priority.csv), each with the
reason: covered by another kind, an action, runtime data, or not built yet. A
test fails when a resource has neither a kind nor a reason.

## For agents (MCP)

`cmd/mcp` serves this repository's kinds over the Model Context Protocol
(stdio), from `types.yaml`, `config/crds` and the live tests' records.
`.mcp.json` registers it, so an agent session opened in this repository
has it without setup. Elsewhere, run it from the repository root:

```sh
go run ./cmd/mcp
```

Its tools: `list_kinds`, `find_kinds_for_terraform`, `describe_kind` (every
field, the REST calls, the live record), `example` (the live-tested spec
where there is one), `validate_manifest` (the CRD schema, as the API server
checks it) and `plan_on_fake` (the controller run against the fake API,
with every REST call it makes). Nothing it does reaches the real API.
krm-rest-runtime's README ("For agents") has the details.

## Regenerate

```sh
hack/gen/generate.sh   # needs python3 + pyyaml, and krm-rest-runtime beside this repo
go test ./...
```
