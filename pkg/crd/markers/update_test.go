/*
Copyright The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package markers

import (
	"testing"

	"sigs.k8s.io/controller-tools/pkg/markers"
)

func TestUpdateMarker(t *testing.T) {
	reg := &markers.Registry{}
	if err := Register(reg); err != nil {
		t.Fatal(err)
	}
	def := reg.Lookup("+k8s:update=NoSet", markers.DescribesField)
	if def == nil {
		t.Fatal("update marker is not registered for fields")
	}
	for _, target := range []markers.TargetType{markers.DescribesType, markers.DescribesPackage} {
		if reg.Lookup("+k8s:update=NoSet", target) != nil {
			t.Errorf("update marker is unexpectedly registered for %s", target)
		}
	}
	for _, constraint := range []Update{NoSet, NoUnset, NoModify, NoAddItem, NoRemoveItem} {
		t.Run(string(constraint), func(t *testing.T) {
			got, err := def.Parse("+k8s:update=" + string(constraint))
			if err != nil || got != constraint {
				t.Errorf("Parse() = (%v, %v), want (%q, nil)", got, err, constraint)
			}
		})
	}
	if got, err := def.Parse(`+k8s:update="NoSet"`); err != nil || got != NoSet {
		t.Errorf("Parse() for quoted constraint = (%v, %v), want (%q, nil)", got, err, NoSet)
	}
	for _, payload := range []string{"", "NoClear", "NoModify,NoUnset", "{NoModify,NoUnset}", `"NoModify","NoUnset"`} {
		t.Run("invalid/"+payload, func(t *testing.T) {
			if _, err := def.Parse("+k8s:update=" + payload); err == nil {
				t.Errorf("Parse() accepted invalid payload %q", payload)
			}
		})
	}
}
