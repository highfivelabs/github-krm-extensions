// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"reflect"
	"slices"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/reconciler"
)

func TestPagesRequestFields(t *testing.T) {
	cfg, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(cfg.Kinds, func(kind descriptor.Kind) bool { return kind.Kind == "RepositoryPagesSite" })
	if index < 0 {
		t.Fatal("missing RepositoryPagesSite")
	}
	kind := &cfg.Kinds[index]
	desired := map[string]any{
		"build_type": "workflow", "cname": "pages.example.com", "https_enforced": false,
	}
	wantCreate := map[string]any{"build_type": "workflow"}
	if got := reconciler.OpBody(kind.Create, desired, nil, nil); !reflect.DeepEqual(got, wantCreate) {
		t.Fatalf("create request = %v, want %v", got, wantCreate)
	}
	if got := reconciler.OpBody(kind.Update, desired, nil, nil); !reflect.DeepEqual(got, desired) {
		t.Fatalf("update request = %v, want %v", got, desired)
	}
}
