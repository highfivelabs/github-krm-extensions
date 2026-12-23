// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/reconciler"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// gitHub answers every GET with now (nothing: 204) and keeps the writes. A PUT
// or POST is answered with set, where there is one, which is then what GitHub
// has.
type gitHub struct {
	now, set any
	refuse   int // the status every write is refused with, if any
	writes   []string
}

func (g *gitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		body, _ := io.ReadAll(r.Body)
		g.writes = append(g.writes, r.Method+" "+r.URL.Path+" "+string(body))
		if g.refuse != 0 {
			http.Error(w, `{"message": "refused"}`, g.refuse)
			return
		}
		if r.Method != http.MethodPut && r.Method != http.MethodPost || g.set == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		g.now = g.set
	}
	if g.now == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(g.now)
}

// took returns the writes since the last call.
func (g *gitHub) took() []string {
	out := g.writes
	g.writes = nil
	return out
}

// manage makes an object of kind with spec, and returns what reconciles it
// and what deletes it.
func (g *gitHub) manage(t *testing.T, kind string, spec map[string]any) (reconcile, remove func()) {
	t.Helper()
	srv := httptest.NewServer(g)
	t.Cleanup(srv.Close)
	k := kindNamed(t, kind)
	f, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	obj := &unstructured.Unstructured{Object: map[string]any{"spec": spec}}
	obj.SetGroupVersionKind(k.GVK())
	obj.SetName("sample")
	obj.SetNamespace("default")
	conn := &unstructured.Unstructured{Object: map[string]any{
		"spec": map[string]any{"baseURL": srv.URL, "secretRef": map[string]any{"name": "github"}},
	}}
	conn.SetGroupVersionKind(f.ConnectionGVK())
	conn.SetName("default")
	conn.SetNamespace("default")
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "github", Namespace: "default"},
		Data:       map[string][]byte{"token": []byte("test")},
	}
	kube := fake.NewClientBuilder().WithObjects(obj, conn, secret).WithStatusSubresource(obj).Build()
	r := &reconciler.Reconciler{Client: kube, Kind: k, Vendor: Vendor, Connection: f.ConnectionGVK(), Hooks: Hooks[kind]}
	reconcile = func() {
		t.Helper()
		if _, err := r.Reconcile(t.Context(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(obj)}); err != nil {
			t.Fatal(err)
		}
	}
	return reconcile, func() {
		t.Helper()
		if err := kube.Delete(t.Context(), obj); err != nil {
			t.Fatal(err)
		}
		reconcile()
	}
}

func wrote(t *testing.T, when string, g *gitHub, want ...string) {
	t.Helper()
	if got := g.took(); !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: GitHub got %q, want %q", when, got, want)
	}
}

// GitHub lets a limit run out, and then answers {} (or 204 for a user's
// repositories). The limit is set again, and left alone while it holds.
func TestInteractionLimitIsRenewed(t *testing.T) {
	for kind, c := range map[string]struct {
		path string
		spec map[string]any
		none any
	}{
		"OrganizationInteractionLimit": {"/orgs/acme/interaction-limits", map[string]any{"org": "acme"}, map[string]any{}},
		"RepositoryInteractionLimit":   {"/repos/acme/app/interaction-limits", map[string]any{"owner": "acme", "repo": "app"}, map[string]any{}},
		"UserInteractionLimit":         {"/user/interaction-limits", map[string]any{}, nil},
	} {
		t.Run(kind, func(t *testing.T) {
			g := &gitHub{now: c.none, set: map[string]any{"limit": "collaborators_only", "origin": "repository", "expires_at": "2027-06-01T00:00:00Z"}}
			c.spec["limit"], c.spec["expiry"] = "collaborators_only", "six_months"
			reconcile, remove := g.manage(t, kind, c.spec)
			put := "PUT " + c.path + ` {"expiry":"six_months","limit":"collaborators_only"}`
			reconcile()
			wrote(t, "no limit", g, put)
			reconcile()
			wrote(t, "limit in place", g)
			g.now = c.none
			reconcile()
			wrote(t, "limit ran out", g, put)
			remove()
			wrote(t, "object deleted", g, "DELETE "+c.path+" ")
		})
	}
}

// A user is added to and removed from the bypass list by name; the others on
// it are not touched.
func TestCreationCapBypassIsOneUser(t *testing.T) {
	const path = "/repos/acme/app/interaction-limits/pulls/bypass-list"
	g := &gitHub{now: []any{map[string]any{"login": "hubot", "id": 2}}}
	reconcile, remove := g.manage(t, "RepositoryPullRequestCreationCapBypass", map[string]any{"owner": "acme", "repo": "app", "login": "octocat"})
	reconcile()
	wrote(t, "not listed", g, "PUT "+path+` {"users":["octocat"]}`)
	g.now = []any{map[string]any{"login": "hubot", "id": 2}, map[string]any{"login": "octocat", "id": 1}}
	reconcile()
	wrote(t, "listed", g)
	remove()
	wrote(t, "object deleted", g, "DELETE "+path+` {"users":["octocat"]}`)
}

// The write names the version GitHub has now, so that it is not refused as
// one that would overwrite a newer change.
func TestPatternConfigurationNamesTheCurrentVersion(t *testing.T) {
	g := &gitHub{now: map[string]any{"pattern_config_version": "v7", "provider_pattern_overrides": []any{}}}
	reconcile, _ := g.manage(t, "OrganizationSecretScanningPatternConfiguration", map[string]any{
		"org":                       "acme",
		"provider_pattern_settings": []any{map[string]any{"token_type": "T", "push_protection_setting": "enabled"}},
	})
	reconcile()
	wrote(t, "first write", g, `PATCH /orgs/acme/secret-scanning/pattern-configurations {"pattern_config_version":"v7","provider_pattern_settings":[{"push_protection_setting":"enabled","token_type":"T"}]}`)
	g.now = map[string]any{"pattern_config_version": "v8", "provider_pattern_overrides": []any{}}
	reconcile()
	wrote(t, "written already", g)
}

// GitHub refuses to lift a repository's limit while its owner has one; the
// object, and its namespace, must not wait for that.
func TestRepositoryLimitUnderItsOwnersLimit(t *testing.T) {
	g := &gitHub{now: map[string]any{"limit": "collaborators_only", "origin": "organization", "expires_at": "2027-06-01T00:00:00Z"}}
	reconcile, remove := g.manage(t, "RepositoryInteractionLimit", map[string]any{"owner": "acme", "repo": "app", "limit": "collaborators_only"})
	reconcile()
	g.took()
	g.refuse = http.StatusConflict
	remove()
	wrote(t, "object deleted", g, "DELETE /repos/acme/app/interaction-limits ")
}

// Whether an automation is personal or shared is fixed when it is made: the
// update leaves type out.
func TestAutomationTypeIsOnlyForTheCreate(t *testing.T) {
	made := map[string]any{"id": "a1", "name": "triage", "prompt": "Triage it.", "type": "shared"}
	g := &gitHub{set: made}
	reconcile, _ := g.manage(t, "AgentsRepositoryAutomation", map[string]any{"owner": "acme", "repo": "app", "name": "triage", "prompt": "Triage it.", "type": "shared"})
	reconcile()
	wrote(t, "first sync", g, `POST /agents/repos/acme/app/automations {"name":"triage","prompt":"Triage it.","type":"shared"}`)
	g.now = map[string]any{"id": "a1", "name": "triage", "prompt": "edited on GitHub", "type": "shared"}
	reconcile()
	wrote(t, "prompt edited", g, `PATCH /agents/repos/acme/app/automations/a1 {"name":"triage","prompt":"Triage it."}`)
}

// The read answers the item and its content, not what the item was made from:
// it is added once, and taken off by its own ID.
func TestProjectItemIsAddedOnce(t *testing.T) {
	g := &gitHub{set: map[string]any{"id": 17, "content_type": "Issue"}}
	spec := map[string]any{"org": "acme", "projectNumber": "7", "type": "Issue", "owner": "acme", "repo": "app", "number": int64(42)}
	reconcile, remove := g.manage(t, "OrganizationProjectItem", spec)
	reconcile()
	wrote(t, "first sync", g, `POST /orgs/acme/projectsV2/7/items {"number":42,"owner":"acme","repo":"app","type":"Issue"}`)
	reconcile()
	wrote(t, "second sync", g)
	remove()
	wrote(t, "object deleted", g, "DELETE /orgs/acme/projectsV2/7/items/17 ")
}

// A campaign's alerts and issues are only for the create, and its managers,
// which read back as users, are written once.
func TestCampaignUpdateLeavesOutItsAlerts(t *testing.T) {
	made := map[string]any{"number": 3, "name": "Fix it", "description": "d", "ends_at": "2027-06-01T00:00:00Z", "managers": []any{map[string]any{"login": "octocat"}}}
	g := &gitHub{set: made}
	reconcile, _ := g.manage(t, "OrganizationCampaign", map[string]any{
		"org": "acme", "name": "Fix it", "description": "d", "ends_at": "2027-06-01T00:00:00Z", "managers": []any{"octocat"},
		"code_scanning_alerts": []any{map[string]any{"repository_id": int64(1), "alert_numbers": []any{int64(1)}}},
	})
	reconcile()
	wrote(t, "first sync", g, `POST /orgs/acme/campaigns {"code_scanning_alerts":[{"alert_numbers":[1],"repository_id":1}],"description":"d","ends_at":"2027-06-01T00:00:00Z","managers":["octocat"],"name":"Fix it"}`)
	reconcile()
	wrote(t, "second sync", g)
	g.now = map[string]any{"number": 3, "name": "edited on GitHub", "description": "d", "ends_at": "2027-06-01T00:00:00Z"}
	reconcile()
	wrote(t, "name edited", g, `PATCH /orgs/acme/campaigns/3 {"description":"d","ends_at":"2027-06-01T00:00:00Z","managers":["octocat"],"name":"Fix it"}`)
}

// What a codespace is made from is only for the create, and deleting the
// object leaves it and the work in it until the deletion is confirmed.
func TestCodespaceIsKeptUntilItsDeletionIsConfirmed(t *testing.T) {
	g := &gitHub{set: map[string]any{"name": "octo-1", "display_name": "dev", "repository": map[string]any{"id": 1}, "machine": map[string]any{"name": "small"}}}
	reconcile, remove := g.manage(t, "UserCodespace", map[string]any{"repository_id": int64(1), "display_name": "dev", "machine": "small"})
	reconcile()
	wrote(t, "first sync", g, `POST /user/codespaces {"display_name":"dev","machine":"small","repository_id":1}`)
	g.now = map[string]any{"name": "octo-1", "display_name": "edited on GitHub"}
	reconcile()
	wrote(t, "display name edited", g, `PATCH /user/codespaces/octo-1 {"display_name":"dev","machine":"small"}`)
	remove()
	wrote(t, "object deleted", g)
}

// GitHub adds what it knows of each file; a gist is not written for that, and
// whether it is public is only for the create.
func TestGistFilesAreComparedByContent(t *testing.T) {
	file := func(content string) map[string]any {
		return map[string]any{"hello.sh": map[string]any{"filename": "hello.sh", "size": 10, "truncated": false, "content": content}}
	}
	g := &gitHub{set: map[string]any{"id": "g1", "public": false, "files": file("echo hello")}}
	reconcile, _ := g.manage(t, "Gist", map[string]any{"public": false, "files": map[string]any{"hello.sh": map[string]any{"content": "echo hello"}}})
	reconcile()
	wrote(t, "first sync", g, `POST /gists {"files":{"hello.sh":{"content":"echo hello"}},"public":false}`)
	reconcile()
	wrote(t, "second sync", g)
	g.now = map[string]any{"id": "g1", "public": false, "files": file("edited on GitHub")}
	reconcile()
	wrote(t, "file edited", g, `PATCH /gists/g1 {"files":{"hello.sh":{"content":"echo hello"}}}`)
}

// A display name is not an identifier: its case is kept. An address GitHub
// keeps private is not written at every sync.
func TestUserProfileKeepsTheCaseOfAName(t *testing.T) {
	g := &gitHub{now: map[string]any{"login": "octo", "name": "jane doe", "email": nil}}
	reconcile, _ := g.manage(t, "UserProfile", map[string]any{"name": "Jane Doe", "email": "jane@example.com"})
	reconcile()
	wrote(t, "name in another case", g, `PATCH /user {"email":"jane@example.com","name":"Jane Doe"}`)
	g.now = map[string]any{"login": "octo", "name": "Jane Doe", "email": nil}
	reconcile()
	wrote(t, "second sync", g)
}
