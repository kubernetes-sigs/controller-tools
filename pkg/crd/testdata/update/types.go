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

// +groupName=testdata.kubebuilder.io
// +versionName=v1
package update

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// +kubebuilder:object:root=true
type UpdateType struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec UpdateSpec `json:"spec"`
}

type UpdateSpec struct {
	// +nullable
	// +k8s:update=NoSet
	CreateOnly *int32 `json:"create.only,omitempty"`

	// +k8s:update=NoModify
	// +k8s:update=NoUnset
	// +k8s:update=NoUnset
	SetOnce *int32 `json:"setOnce,omitempty"`

	// +k8s:update=NoModify
	Scalar int32 `json:"scalar,omitempty"`

	// +k8s:update=NoSet
	Flag bool `json:"flag,omitempty"`

	// +k8s:update=NoSet
	// +k8s:update=NoUnset
	Collection []int32 `json:"collection,omitempty"`

	// +kubebuilder:validation:MaxProperties=8
	// +k8s:update=NoAddItem
	// +k8s:update=NoRemoveItem
	FixedKeys map[string]int32 `json:"fixedKeys,omitempty"`

	// +listType=set
	// +k8s:maxItems=8
	// +k8s:update=NoRemoveItem
	Set []int32 `json:"set,omitempty"`

	// +k8s:update=NoAddItem
	// +k8s:update=NoRemoveItem
	Items ItemsAlias `json:"items,omitempty"`
}

type ItemsAlias KeyedItems

// +k8s:listType=map
// +k8s:listMapKey=name
// +k8s:listMapKey=api-version
// +kubebuilder:validation:MaxItems=8
type KeyedItems []Item

type Item struct {
	// +kubebuilder:validation:MaxLength=16
	Name string `json:"name"`
	// +kubebuilder:validation:MaxLength=16
	APIVersion string `json:"api-version"`
	Value      int32  `json:"value"`
}
