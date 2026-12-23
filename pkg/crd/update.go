/*
Copyright 2019 The Kubernetes Authors.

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

package crd

import (
	"fmt"
	"go/types"
	"strings"

	apiextensionsv1 "k8s.io/apiextensions-api/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/apiserver/pkg/cel"
	crdmarkers "sigs.k8s.io/controller-tools/pkg/crd/markers"
	"sigs.k8s.io/controller-tools/pkg/markers"
)

// updateField describes the Go field's notion of an unset value, which may
// differ from whether a property is present in the CRD's JSON representation.
type updateField struct {
	collection  bool
	valueStruct bool
	zero        string
}

func classifyUpdateField(t types.Type) (updateField, error) {
	underlying := t.Underlying()
	ptr, isPointer := underlying.(*types.Pointer)
	if isPointer {
		underlying = ptr.Elem().Underlying()
	}
	switch u := underlying.(type) {
	case *types.Slice, *types.Map:
		return updateField{collection: true}, nil
	case *types.Struct:
		return updateField{valueStruct: !isPointer}, nil
	case *types.Basic:
		if isPointer {
			return updateField{}, nil
		}
		switch info := u.Info(); {
		case info&types.IsBoolean != 0:
			return updateField{zero: "false"}, nil
		case info&types.IsInteger != 0:
			return updateField{zero: "0"}, nil
		case info&types.IsFloat != 0:
			return updateField{zero: "0.0"}, nil
		case info&types.IsString != 0:
			return updateField{zero: `""`}, nil
		}
	}
	return updateField{}, fmt.Errorf("+%s does not support fields of type %s", crdmarkers.UpdateTag, t)
}

func applyUpdateMarkers(ctx *schemaContext, field markers.FieldInfo, name string, inline bool, parent, property *apiextensionsv1.JSONSchemaProps) error {
	values := field.Markers[crdmarkers.UpdateTag]
	if len(values) == 0 {
		return nil
	}
	if inline || field.Markers.Get(crdmarkers.SchemalessName) != nil {
		return fmt.Errorf("+%s requires a named JSON property with a schema", crdmarkers.UpdateTag)
	}
	t := ctx.pkg.TypesInfo.TypeOf(field.RawField.Type)
	if t == nil {
		return fmt.Errorf("+%s cannot determine the type of field %s", crdmarkers.UpdateTag, field.Name)
	}
	kind, err := classifyUpdateField(t)
	if err != nil {
		return err
	}

	seen := sets.New[crdmarkers.Update]()
	for _, value := range values {
		constraint := value.(crdmarkers.Update)
		if seen.Has(constraint) {
			continue
		}
		seen.Insert(constraint)
		if err := kind.apply(ctx, constraint, name, parent, property); err != nil {
			return fmt.Errorf("+%s=%s: %w", crdmarkers.UpdateTag, constraint, err)
		}
	}
	return nil
}

func (f updateField) apply(ctx *schemaContext, constraint crdmarkers.Update, name string, parent, property *apiextensionsv1.JSONSchemaProps) error {
	ident, ok := cel.Escape(name)
	if !ok && constraint != crdmarkers.NoModify {
		return fmt.Errorf("JSON field name %q cannot be referenced in CEL", name)
	}
	rule := apiextensionsv1.ValidationRule{FieldPath: fmt.Sprintf("['%s']", name)}
	current, previous := "self."+ident, "oldSelf."+ident
	switch constraint {
	case crdmarkers.NoModify:
		if f.collection {
			return fmt.Errorf("cannot be applied directly to list or map fields")
		}
		expr := "self == oldSelf"
		if f.zero != "" {
			expr += fmt.Sprintf(" || self == %s || oldSelf == %s", f.zero, f.zero)
		}
		property.XValidations = append(property.XValidations, apiextensionsv1.ValidationRule{
			Rule: expr, Message: "field cannot be modified once set",
		})
		return nil
	case crdmarkers.NoSet, crdmarkers.NoUnset:
		if f.valueStruct {
			return fmt.Errorf("cannot be applied to non-pointer struct fields")
		}
		from, to := previous, current
		rule.Message = "field cannot be set once created"
		if constraint == crdmarkers.NoUnset {
			from, to = to, from
			rule.Message = "field cannot be cleared once set"
		}
		rule.Rule = fmt.Sprintf("!(%s) || (%s)", f.isSet(to), f.isSet(from))
	case crdmarkers.NoAddItem, crdmarkers.NoRemoveItem:
		if !f.collection {
			return fmt.Errorf("can only be applied to list or map fields")
		}
		from, to := current, previous
		rule.Message = "item may not be added"
		if constraint == crdmarkers.NoRemoveItem {
			from, to = to, from
			rule.Message = "item may not be removed"
		}
		membership, err := updateMembership(ctx, property, from, to)
		if err != nil {
			return err
		}
		rule.Rule = fmt.Sprintf("!has(%s) || (has(%s) ? %s : size(%s) == 0)", from, to, membership, from)
		reason := apiextensionsv1.FieldValueForbidden
		rule.Reason = &reason
	}
	parent.XValidations = append(parent.XValidations, rule)
	return nil
}

func (f updateField) isSet(value string) string {
	switch {
	case f.collection:
		return fmt.Sprintf("has(%s) && size(%s) > 0", value, value)
	case f.zero != "":
		return fmt.Sprintf("has(%s) && %s != %s", value, value, f.zero)
	default:
		return fmt.Sprintf("has(%s)", value)
	}
}

func updateMembership(ctx *schemaContext, schema *apiextensionsv1.JSONSchemaProps, from, to string) (string, error) {
	switch schema.Type {
	case string(crdmarkers.Object):
		return fmt.Sprintf("%s.all(k, k in %s)", from, to), nil
	case arrayType:
		topology, err := updateListTopology(ctx, schema)
		if err != nil {
			return "", err
		}
		switch topology.listType {
		case "set":
			return fmt.Sprintf("%s.all(x, x in %s)", from, to), nil
		case "map":
			if len(topology.keys) == 0 {
				return "", fmt.Errorf("listType=map requires at least one listMapKey")
			}
			matches := make([]string, 0, len(topology.keys))
			for _, key := range topology.keys {
				ident, ok := cel.Escape(key)
				if !ok {
					return "", fmt.Errorf("listMapKey %q cannot be referenced in CEL", key)
				}
				matches = append(matches, fmt.Sprintf("x.%s == y.%s", ident, ident))
			}
			return fmt.Sprintf("%s.all(x, %s.exists(y, %s))", from, to, strings.Join(matches, " && ")), nil
		default:
			return "", fmt.Errorf("list item identity requires listType=set or listType=map with listMapKey")
		}
	default:
		return "", fmt.Errorf("requires a list or map representation in the CRD schema")
	}
}

type updateTopology struct {
	listType string
	keys     []string
}

// updateListTopology reads field-level topology first, falling back to the
// referenced type schema in the same order as schema flattening.
func updateListTopology(ctx *schemaContext, schema *apiextensionsv1.JSONSchemaProps) (updateTopology, error) {
	var topology updateTopology
	seen := sets.New[TypeIdent]()
	pkg := ctx.pkg
	for {
		if topology.listType == "" && schema.XListType != nil {
			topology.listType = *schema.XListType
		}
		if len(topology.keys) == 0 {
			topology.keys = schema.XListMapKeys
		}
		if schema.Ref == nil || topology.listType == "set" || (topology.listType == "map" && len(topology.keys) != 0) {
			return topology, nil
		}
		id, err := identFromRef(*schema.Ref, pkg)
		if err != nil {
			return topology, err
		}
		if id.Package == nil || seen.Has(id) {
			return topology, fmt.Errorf("cannot resolve list topology from %q", *schema.Ref)
		}
		seen.Insert(id)
		ctx.schemaRequester.NeedSchemaFor(id)
		resolved, ok := ctx.schemaRequester.schemaFor(id)
		if !ok {
			return topology, fmt.Errorf("cannot resolve list topology from %q", *schema.Ref)
		}
		schema, pkg = &resolved, id.Package
	}
}
