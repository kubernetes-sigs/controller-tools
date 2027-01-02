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
	"encoding/json"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"sigs.k8s.io/controller-runtime/pkg/client"
	cronjobsv1 "sigs.k8s.io/controller-tools/pkg/applyconfiguration/testdata/cronjob/api/v1"
	cronjobsv1acs "sigs.k8s.io/controller-tools/pkg/applyconfiguration/testdata/cronjob/api/v1/applyconfiguration/api/v1"
)

var _ = Describe("ApplyConfigurations", func() {
	It("should only extract finalizers belonging to the current fieldOwner", func(ctx SpecContext) {
		const namespace, name = "default", "test"
		first := cronjobsv1acs.CronJob(name, namespace).WithFinalizers("foo.bar")
		Expect(k8sClient.Apply(ctx, first, client.FieldOwner("first"))).To(Succeed())

		second := cronjobsv1acs.CronJob(name, namespace).WithFinalizers("foo.baz")
		Expect(k8sClient.Apply(ctx, second, client.FieldOwner("second"))).To(Succeed())

		cronJob := cronjobsv1.CronJob{}
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, &cronJob)).To(Succeed())
		Expect(cronJob.Finalizers).To(Equal([]string{"foo.bar", "foo.baz"}))

		first, err := cronjobsv1acs.ExtractCronJob(&cronJob, "first")
		Expect(err).ToNot(HaveOccurred())
		Expect(first.Finalizers).To(Equal([]string{"foo.bar"}))
	})

	It("should apply and extract json.RawMessage fields holding any JSON value", func(ctx SpecContext) {
		const namespace, name = "default", "raw-json"
		spec := cronjobsv1acs.NoMarkerJobSpec().
			WithRawJSON(json.RawMessage(`{"replicas":3}`)).
			WithRawJSONPreserved(json.RawMessage(`"text"`)).
			WithRawJSONObject(json.RawMessage(`{"nested":{"enabled":true}}`)).
			WithRawJSONPointer(json.RawMessage(`42`)).
			WithRawJSONList(json.RawMessage(`{"name":"one"}`), json.RawMessage(`"two"`), json.RawMessage(`3`)).
			WithRawJSONMap(map[string]json.RawMessage{"object": json.RawMessage(`{"a":"b"}`), "list": json.RawMessage(`[1,2]`)}).
			WithNamedBytes(cronjobsv1.NamedBytes("bytes"))
		Expect(k8sClient.Apply(ctx, cronjobsv1acs.NoMarkerJob(name, namespace).WithSpec(spec), client.FieldOwner("raw"))).To(Succeed())

		haveList := HaveExactElements(MatchJSON(`{"name":"one"}`), MatchJSON(`"two"`), MatchJSON(`3`))
		haveMap := SatisfyAll(HaveLen(2), HaveKeyWithValue("object", MatchJSON(`{"a":"b"}`)), HaveKeyWithValue("list", MatchJSON(`[1,2]`)))

		By("reading the values back from the API server")
		job := cronjobsv1.NoMarkerJob{}
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, &job)).To(Succeed())
		Expect(job.Spec.RawJSON).To(MatchJSON(`{"replicas":3}`))
		Expect(job.Spec.RawJSONPreserved).To(MatchJSON(`"text"`))
		Expect(job.Spec.RawJSONObject).To(MatchJSON(`{"nested":{"enabled":true}}`))
		Expect(job.Spec.RawJSONPointer).To(HaveValue(MatchJSON(`42`)))
		Expect(job.Spec.RawJSONList).To(haveList)
		Expect(job.Spec.RawJSONMap).To(haveMap)
		Expect(job.Spec.NamedBytes).To(Equal(cronjobsv1.NamedBytes("bytes")))

		By("extracting the fields owned by the field manager")
		extracted, err := cronjobsv1acs.ExtractNoMarkerJob(&job, "raw")
		Expect(err).ToNot(HaveOccurred())
		Expect(extracted.Spec).NotTo(BeNil())
		Expect(extracted.Spec.RawJSON).To(HaveValue(MatchJSON(`{"replicas":3}`)))
		Expect(extracted.Spec.RawJSONPreserved).To(HaveValue(MatchJSON(`"text"`)))
		Expect(extracted.Spec.RawJSONObject).To(HaveValue(MatchJSON(`{"nested":{"enabled":true}}`)))
		Expect(extracted.Spec.RawJSONPointer).To(HaveValue(MatchJSON(`42`)))
		Expect(extracted.Spec.RawJSONList).To(haveList)
		Expect(extracted.Spec.RawJSONMap).To(haveMap)
		Expect(extracted.Spec.NamedBytes).To(HaveValue(Equal(cronjobsv1.NamedBytes("bytes"))))
	})

	It("should reject a json.RawMessage field typed as object that holds another JSON type", func(ctx SpecContext) {
		job := &cronjobsv1.NoMarkerJob{}
		job.Namespace, job.Name = "default", "raw-json-not-object"
		job.Spec.RawJSONObject = json.RawMessage(`"not an object"`)
		Expect(k8sClient.Create(ctx, job)).To(MatchError(ContainSubstring("spec.rawJSONObject in body must be of type object")))
	})
})
