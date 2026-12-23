// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"os"
	"path/filepath"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
)

// TestSampleFieldsAreInTheCRD catches a kind the generator gave no body
// fields: the API server would drop everything its user sets, and the fake
// tests, which never read the CRD, would still pass.
func TestSampleFieldsAreInTheCRD(t *testing.T) {
	files, err := filepath.Glob("config/crds/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	type schema struct {
		Properties map[string]schema `json:"properties"`
	}
	specs := map[string]map[string]schema{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var crd struct {
			Kind string `json:"kind"`
			Spec struct {
				Group string `json:"group"`
				Names struct {
					Kind string `json:"kind"`
				} `json:"names"`
				Versions []struct {
					Schema struct {
						OpenAPIV3Schema schema `json:"openAPIV3Schema"`
					} `json:"schema"`
				} `json:"versions"`
			} `json:"spec"`
		}
		if err := yaml.Unmarshal(raw, &crd); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if crd.Kind == "CustomResourceDefinition" {
			specs[crd.Spec.Names.Kind+"."+crd.Spec.Group] = crd.Spec.Versions[0].Schema.OpenAPIV3Schema.Properties["spec"].Properties
		}
	}
	file, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range file.Kinds {
		name := k.Kind + "." + k.Group
		spec, ok := specs[name]
		if !ok {
			t.Errorf("%s: no CRD in config/crds", name)
			continue
		}
		for field := range k.Sample {
			if _, ok := spec[field]; !ok {
				t.Errorf("%s: sample field %s is not in the CRD's spec", name, field)
			}
		}
	}
}
