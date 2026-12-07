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

// Package itemsmarker has an items marker on a field of a named list. The
// marker applies to that field only, not to the named type or its other uses.
//
// +groupName=testdata.kubebuilder.io
// +versionName=v1
package itemsmarker

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// +kubebuilder:object:root=true
type Route struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec RouteSpec `json:"spec"`
}

// Hostnames is a list of host names.
type Hostnames []string

type RouteSpec struct {
	// Hostnames are the host names that the route matches. Each one is at
	// most 253 characters, the limit of a DNS name.
	// +kubebuilder:validation:items:MaxLength=253
	Hostnames Hostnames `json:"hostnames"`

	// Aliases are other names of the route. They use the same type and get
	// no length limit, since the marker above is on the field, not the type.
	// +optional
	Aliases Hostnames `json:"aliases,omitempty"`

	// Rules are the rules of the route.
	// +optional
	Rules Rules `json:"rules,omitempty"`
}

// Rules is a recursive list: each rule has its own rules.
type Rules []Rule

type Rule struct {
	Name string `json:"name"`

	// Rules are the nested rules. The list type is set on the field.
	// +listType=atomic
	// +optional
	Rules Rules `json:"rules,omitempty"`
}
