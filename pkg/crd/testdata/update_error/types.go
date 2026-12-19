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

package update_error

type BadModify struct {
	// +k8s:update=NoModify
	Values map[string]string `json:"values"`
}

type BadPresence struct {
	// +k8s:update=NoUnset
	Values Item `json:"values"`
}

type BadItem struct {
	// +k8s:update=NoAddItem
	Value string `json:"value"`
}

type BadTopology struct {
	// +listType=atomic
	// +k8s:update=NoRemoveItem
	Values []string `json:"values"`
}

type MissingListKeys struct {
	// +listType=map
	// +k8s:update=NoAddItem
	Values []Item `json:"values"`
}

type Item struct {
	Name string `json:"name"`
}
