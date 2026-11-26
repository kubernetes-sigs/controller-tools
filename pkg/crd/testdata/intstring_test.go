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
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

var _ = Describe("IntOrString tests", func() {
	newObj := func(name string, scalar any, list ...any) *unstructured.Unstructured {
		return &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "testdata.kubebuilder.io/v1",
			"kind":       "IntString",
			"metadata": map[string]any{
				"name":      name,
				"namespace": "default",
			},
			"spec": map[string]any{
				"intString":  scalar,
				"intStrings": list,
			},
		}}
	}

	It("should accept valid string values", func(ctx SpecContext) {
		Expect(k8sClient.Create(ctx, newObj("valid-string", "50%", "1%", "disabled"))).To(Succeed())
	})

	It("should accept valid numeric string values", func(ctx SpecContext) {
		Expect(k8sClient.Create(ctx, newObj("valid-numeric-string", "100", "0", "99", "1000"))).To(Succeed())
	})

	It("should accept valid numeric values", func(ctx SpecContext) {
		Expect(k8sClient.Create(ctx, newObj("valid-numeric", 1, 0, 99, 100))).To(Succeed())
	})

	It("should enforce minimum", func(ctx SpecContext) {
		err := k8sClient.Create(ctx, newObj("below-minimum", -1))
		Expect(err).To(MatchError(ContainSubstring("should be greater than or equal to 0")))
		err = k8sClient.Create(ctx, newObj("below-minimum-list", 1, 1, -1))
		Expect(err).To(MatchError(ContainSubstring("should be greater than or equal to 0")))
	})

	It("should enforce maximum", func(ctx SpecContext) {
		err := k8sClient.Create(ctx, newObj("above-maximum", 101))
		Expect(err).To(MatchError(ContainSubstring("should be less than or equal to 100")))
		err = k8sClient.Create(ctx, newObj("above-maximum-list", 1, 1, "disabled", 101))
		Expect(err).To(MatchError(ContainSubstring("should be less than or equal to 100")))
	})
})
