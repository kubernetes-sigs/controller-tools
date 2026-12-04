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

package cronjob

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

var _ = Describe("Update CRD", func() {
	item := func(name, version string, value int64) map[string]any {
		return map[string]any{"name": name, "api-version": version, "value": value}
	}
	const (
		cannotSet    = "field cannot be set once created"
		cannotClear  = "field cannot be cleared once set"
		cannotModify = "field cannot be modified once set"
		cannotAdd    = "item may not be added"
		cannotRemove = "item may not be removed"
	)

	DescribeTable("validates field transitions", func(ctx SpecContext, field string, before, after any, wantErr string) {
		obj := &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "testdata.kubebuilder.io/v1",
			"kind":       "UpdateType",
			"metadata":   map[string]any{"generateName": "update-", "namespace": "default"},
			"spec":       map[string]any{},
		}}
		if before != nil {
			Expect(unstructured.SetNestedField(obj.Object, before, "spec", field)).To(Succeed())
		}
		Expect(k8sClient.Create(ctx, obj)).To(Succeed())
		if after == nil {
			unstructured.RemoveNestedField(obj.Object, "spec", field)
		} else {
			Expect(unstructured.SetNestedField(obj.Object, after, "spec", field)).To(Succeed())
		}
		err := k8sClient.Update(ctx, obj)
		if wantErr == "" {
			Expect(err).NotTo(HaveOccurred())
		} else {
			Expect(apierrors.IsInvalid(err)).To(BeTrue(), "got error: %v", err)
			Expect(err).To(MatchError(And(ContainSubstring("spec."+field), ContainSubstring(wantErr))))
		}
	},
		Entry("disallows setting a pointer to explicit zero after creation", "create.only", nil, int64(0), cannotSet),
		Entry("allows modifying a field set at creation", "create.only", int64(0), int64(1), ""),
		Entry("allows clearing a field with only NoSet", "create.only", int64(0), nil, ""),
		Entry("allows setting an unset pointer once", "setOnce", nil, int64(0), ""),
		Entry("rejects changing an explicit zero pointer", "setOnce", int64(0), int64(1), cannotModify),
		Entry("rejects clearing an explicit zero pointer", "setOnce", int64(0), nil, cannotClear),
		Entry("allows leaving a pointer unchanged", "setOnce", int64(0), int64(0), ""),
		Entry("allows changing a scalar from its zero value", "scalar", int64(0), int64(1), ""),
		Entry("allows changing a scalar to its zero value", "scalar", int64(1), int64(0), ""),
		Entry("rejects changing a scalar between non-zero values", "scalar", int64(1), int64(2), cannotModify),
		Entry("allows explicitly setting a zero-valued boolean", "flag", nil, false, ""),
		Entry("rejects setting a non-zero boolean", "flag", false, true, cannotSet),
		Entry("treats absent and empty slices alike", "collection", nil, []any{}, ""),
		Entry("rejects setting an empty slice to a nonempty slice", "collection", []any{}, []any{int64(1)}, cannotSet),
		Entry("rejects emptying a slice", "collection", []any{int64(1)}, []any{}, cannotClear),
		Entry("rejects omitting a nonempty slice", "collection", []any{int64(1)}, nil, cannotClear),
		Entry("treats absent and empty maps alike", "fixedKeys", map[string]any{}, nil, ""),
		Entry("rejects adding a map key to an omitted map", "fixedKeys", nil, map[string]any{"x": int64(1)}, cannotAdd),
		Entry("rejects removing a map key by omitting the map", "fixedKeys", map[string]any{"x": int64(1)}, nil, cannotRemove),
		Entry("rejects replacing a map key without changing the size", "fixedKeys", map[string]any{"x": int64(1)}, map[string]any{"y": int64(1)}, cannotAdd),
		Entry("allows changing a value for an existing key", "fixedKeys", map[string]any{"x": int64(1)}, map[string]any{"x": int64(2)}, ""),
		Entry("allows adding set members", "set", []any{int64(1)}, []any{int64(1), int64(2)}, ""),
		Entry("rejects replacing a set member without changing the size", "set", []any{int64(1)}, []any{int64(2)}, cannotRemove),
		Entry("allows reordering and modifying values in an associative list", "items", []any{item("a", "v1", 1), item("a", "v2", 1)}, []any{item("a", "v2", 2), item("a", "v1", 1)}, ""),
		Entry("rejects replacing a composite key without changing the size", "items", []any{item("a", "v1", 1), item("a", "v2", 1)}, []any{item("a", "v1", 1), item("a", "v3", 1)}, cannotAdd),
		Entry("rejects removal while another item shares one component of the composite key", "items", []any{item("a", "v1", 1), item("a", "v2", 1)}, []any{item("a", "v1", 1)}, cannotRemove),
	)
})
