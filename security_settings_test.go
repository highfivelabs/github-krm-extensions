// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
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

func TestDependabotDisabledAndOmitted(t *testing.T) {
	cfg, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(cfg.Kinds, func(kind descriptor.Kind) bool {
		return kind.Kind == "RepositoryDependabotSecurityUpdate"
	})
	if index < 0 {
		t.Fatal("missing RepositoryDependabotSecurityUpdate")
	}
	kind := &cfg.Kinds[index]
	var enabled atomic.Bool
	enabled.Store(true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/repos/example-owner/example-repo/automated-security-fixes" {
			http.NotFound(w, req)
			return
		}
		switch req.Method {
		case http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]bool{"enabled": enabled.Load()})
		case http.MethodPut:
			enabled.Store(true)
			w.WriteHeader(http.StatusNoContent)
		case http.MethodDelete:
			enabled.Store(false)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(server.Close)

	obj := &unstructured.Unstructured{Object: map[string]any{
		"spec": map[string]any{"owner": "example-owner", "repo": "example-repo", "enabled": false},
	}}
	obj.SetGroupVersionKind(kind.GVK())
	obj.SetName("updates")
	obj.SetNamespace("default")
	conn := &unstructured.Unstructured{Object: map[string]any{
		"spec": map[string]any{"baseURL": server.URL, "secretRef": map[string]any{"name": "github"}},
	}}
	conn.SetGroupVersionKind(cfg.ConnectionGVK())
	conn.SetName("default")
	conn.SetNamespace(obj.GetNamespace())
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "github", Namespace: obj.GetNamespace()},
		Data:       map[string][]byte{"token": []byte("test")},
	}
	kube := fake.NewClientBuilder().WithObjects(obj, conn, secret).WithStatusSubresource(obj).Build()
	controller := &reconciler.Reconciler{
		Client: kube, Kind: kind, Vendor: Vendor, Connection: cfg.ConnectionGVK(), Hooks: Hooks[kind.Kind],
	}
	key := client.ObjectKeyFromObject(obj)
	reconcile := func(want bool) {
		t.Helper()
		if _, err := controller.Reconcile(t.Context(), ctrl.Request{NamespacedName: key}); err != nil {
			t.Fatal(err)
		}
		if enabled.Load() != want {
			t.Fatalf("GitHub enabled = %t, want %t", enabled.Load(), want)
		}
	}
	reconcile(false)
	if err := kube.Get(t.Context(), key, obj); err != nil {
		t.Fatal(err)
	}
	unstructured.RemoveNestedField(obj.Object, "spec", "enabled")
	if err := kube.Update(t.Context(), obj); err != nil {
		t.Fatal(err)
	}
	reconcile(true)
}
