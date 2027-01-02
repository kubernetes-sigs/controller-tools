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
	"go/ast"
	"go/token"
	"go/types"
	"strings"
	"testing"

	"github.com/onsi/gomega"
	"golang.org/x/tools/go/packages"
	pkgstest "golang.org/x/tools/go/packages/packagestest"
	apiextensionsv1 "k8s.io/apiextensions-api/pkg/apis/apiextensions/v1"
	crdmarkers "sigs.k8s.io/controller-tools/pkg/crd/markers"
	"sigs.k8s.io/controller-tools/pkg/loader"
	testloader "sigs.k8s.io/controller-tools/pkg/loader/testutils"
	"sigs.k8s.io/controller-tools/pkg/markers"
)

func transform(t *testing.T, expr string) *apiextensionsv1.JSONSchemaProps {
	// this is *very* hacky but I haven’t found a simple way
	// to get an ast.Expr with all the associated metadata required
	// to run typeToSchema upon it:

	moduleName := "sigs.k8s.io/controller-tools/pkg/crd"
	modules := []pkgstest.Module{
		{
			Name: moduleName,
			Files: map[string]any{
				"test.go": `
				package crd 
				type Test ` + expr,
			},
		},
	}

	pkgs, exported, err := testloader.LoadFakeRoots(pkgstest.Modules, modules, moduleName)
	if exported != nil {
		t.Cleanup(exported.Cleanup)
	}

	if err != nil {
		t.Fatalf("unable to load fake package: %s", err)
	}

	if len(pkgs) != 1 {
		t.Fatal("expected to parse only one package")
	}

	pkg := pkgs[0]
	pkg.NeedTypesInfo()
	failIfErrors(t, pkg.Errors)

	schemaContext := newSchemaContext(pkg, nil, true, false).ForInfo(&markers.TypeInfo{})
	// yick: grab the only type definition
	definedType := pkg.Syntax[0].Decls[0].(*ast.GenDecl).Specs[0].(*ast.TypeSpec).Type
	result := typeToSchema(schemaContext, definedType)
	failIfErrors(t, pkg.Errors)
	return result
}

// transformPackage loads pkgContents as a fake package and returns the schema
// produced for the type definition named typeName, together with the package so
// callers can inspect (or assert) any errors raised during schema generation.
// Unlike transform, it does not fail the test when schema generation errors,
// which lets negative cases assert that an error was produced.
func transformPackage(t *testing.T, pkgContents, typeName string) (*apiextensionsv1.JSONSchemaProps, *loader.Package) {
	moduleName := "sigs.k8s.io/controller-tools/pkg/crd"
	modules := []pkgstest.Module{
		{
			Name: moduleName,
			Files: map[string]any{
				"test.go": pkgContents,
			},
		},
	}

	pkgs, exported, err := testloader.LoadFakeRoots(pkgstest.Modules, modules, moduleName)
	if exported != nil {
		t.Cleanup(exported.Cleanup)
	}

	if err != nil {
		t.Fatalf("unable to load fake package: %s", err)
	}

	if len(pkgs) != 1 {
		t.Fatal("expected to parse only one package")
	}

	pkg := pkgs[0]
	pkg.NeedTypesInfo()

	schemaContext := newSchemaContext(pkg, nil, true, false).ForInfo(&markers.TypeInfo{})

	var definedType ast.Expr
	for _, decl := range pkg.Syntax[0].Decls {
		genDecl, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range genDecl.Specs {
			typeSpec, ok := spec.(*ast.TypeSpec)
			if ok && typeSpec.Name.Name == typeName {
				definedType = typeSpec.Type
			}
		}
	}
	if definedType == nil {
		t.Fatalf("could not find type %q in fake package", typeName)
	}

	return typeToSchema(schemaContext, definedType), pkg
}

const textMarshalerKeyPackage = `
	package crd

	// textKey implements encoding.TextMarshaler, so it serializes to a string
	// and is a valid (JSON string) map key.
	type textKey struct{}

	func (textKey) MarshalText() ([]byte, error) { return nil, nil }

	// nonStringKey is a struct that does not implement encoding.TextMarshaler.
	type nonStringKey struct{}

	type TextMarshalerKeyMap map[textKey]string
	type NonStringKeyMap map[nonStringKey]string
`

// Test_Schema_MapOfTextMarshalerKey verifies that a map keyed by a type that
// implements encoding.TextMarshaler is accepted (mirroring how such types are
// accepted as struct fields) and produces an ordinary string-keyed object
// schema with no key schema emitted.
func Test_Schema_MapOfTextMarshalerKey(t *testing.T) {
	g := gomega.NewWithT(t)

	output, pkg := transformPackage(t, textMarshalerKeyPackage, "TextMarshalerKeyMap")
	failIfErrors(t, pkg.Errors)
	g.Expect(output).To(gomega.Equal(&apiextensionsv1.JSONSchemaProps{
		Type: "object",
		AdditionalProperties: &apiextensionsv1.JSONSchemaPropsOrBool{
			Allows: true,
			Schema: &apiextensionsv1.JSONSchemaProps{
				Type: "string",
			},
		},
	}))
}

// Test_Schema_MapOfNonStringKey verifies that a struct key that does not
// implement encoding.TextMarshaler is still rejected.
func Test_Schema_MapOfNonStringKey(t *testing.T) {
	g := gomega.NewWithT(t)

	_, pkg := transformPackage(t, textMarshalerKeyPackage, "NonStringKeyMap")
	g.Expect(pkg.Errors).ToNot(gomega.BeEmpty())
	g.Expect(pkg.Errors[0].Msg).To(gomega.ContainSubstring("map keys must be strings"))
}

func failIfErrors(t *testing.T, errs []packages.Error) {
	if len(errs) > 0 {
		msgs := make([]string, 0, len(errs))
		for _, e := range errs {
			msgs = append(msgs, e.Msg)
		}

		t.Fatalf("error loading fake package: %s", strings.Join(msgs, "; "))
	}
}

var arrayOfNumbersSchema *apiextensionsv1.JSONSchemaProps = &apiextensionsv1.JSONSchemaProps{
	Type: "array",
	Items: &apiextensionsv1.JSONSchemaPropsOrArray{
		Schema: &apiextensionsv1.JSONSchemaProps{
			Type: "number",
		},
	},
}

func Test_Schema_ArrayOfFloat32(t *testing.T) {
	g := gomega.NewWithT(t)

	output := transform(t, "[]float32")
	g.Expect(output).To(gomega.Equal(arrayOfNumbersSchema))
}

func Test_Schema_MapOfStringToArrayOfFloat32(t *testing.T) {
	g := gomega.NewWithT(t)

	output := transform(t, "map[string][]float32")
	g.Expect(output).To(gomega.Equal(&apiextensionsv1.JSONSchemaProps{
		Type: "object",
		AdditionalProperties: &apiextensionsv1.JSONSchemaPropsOrBool{
			Allows: true,
			Schema: arrayOfNumbersSchema,
		},
	}))
}

func Test_Schema_ApplyMarkers(t *testing.T) {
	g := gomega.NewWithT(t)

	props := &apiextensionsv1.JSONSchemaProps{}
	ctx := &schemaContext{}

	var invocations []string

	applyMarkers(ctx, markers.MarkerValues{
		"blah": []any{
			&testPriorityMarker{
				priority: 0, callback: func() {
					invocations = append(invocations, "0")
				},
			},
			&testPriorityMarker{priority: 2, callback: func() {
				invocations = append(invocations, "2")
			}},
			&testPriorityMarker{priority: 11, callback: func() {
				invocations = append(invocations, "11")
			}},
			&defaultPriorityMarker{callback: func() {
				invocations = append(invocations, "default")
			}},
			&testapplyFirstMarker{callback: func() {
				invocations = append(invocations, "applyFirst")
			}},
		}}, props, nil)

	g.Expect(invocations).To(gomega.Equal([]string{"0", "applyFirst", "2", "default", "11"}))
}

func Test_Schema_DefaultOnStringListField(t *testing.T) {
	g := gomega.NewWithT(t)

	reg := &markers.Registry{}
	g.Expect(crdmarkers.Register(reg)).To(gomega.Succeed())
	generate := func(marker string, fieldType types.Type) (string, error) {
		markerName, _, _ := strings.Cut(marker, "=")
		value, err := reg.Lookup(markerName, markers.DescribesField).Parse(marker)
		if err != nil {
			return "", err
		}
		props := &apiextensionsv1.JSONSchemaProps{}
		if err := value.(SchemaMarker).ApplyToSchema(&crdmarkers.SchemaContext{FieldType: fieldType}, props); err != nil {
			return "", err
		}
		if props.Example != nil {
			return string(props.Example.Raw), nil
		}
		return string(props.Default.Raw), nil
	}
	stringType := types.Typ[types.String]
	stringList := types.NewSlice(stringType)

	// Each item of a list of strings is kept as written, also with a colon.
	for marker, want := range map[string]string{
		// Kafka bootstrap servers and etcd endpoints.
		"+kubebuilder:default={kafka-0.kafka:9092,kafka-1.kafka:9092}": `["kafka-0.kafka:9092","kafka-1.kafka:9092"]`,
		"+kubebuilder:default={etcd-0.etcd:2379,etcd-1.etcd:2379}":     `["etcd-0.etcd:2379","etcd-1.etcd:2379"]`,
		// DNS nameservers and service CIDRs, IPv6 first.
		"+kubebuilder:default={2001:4860:4860::8888,8.8.8.8}":  `["2001:4860:4860::8888","8.8.8.8"]`,
		"+kubebuilder:default={fd00:10:96::/112,10.96.0.0/12}": `["fd00:10:96::/112","10.96.0.0/12"]`,
		// Container images.
		"+kubebuilder:example={nginx:1.25,redis:7.2}": `["nginx:1.25","redis:7.2"]`,
	} {
		g.Expect(generate(marker, stringList)).To(gomega.Equal(want), marker)
	}

	// The same applies to a named list of strings and to a map of lists.
	nameservers := types.NewNamed(types.NewTypeName(token.NoPos, nil, "Nameservers", nil), stringList, nil)
	g.Expect(generate("+kubebuilder:default={2001:4860:4860::8888,8.8.8.8}", nameservers)).
		To(gomega.Equal(`["2001:4860:4860::8888","8.8.8.8"]`))
	g.Expect(generate("+kubebuilder:default={kafka:{kafka-0.kafka:9092,kafka-1.kafka:9092}}", types.NewMap(stringType, stringList))).
		To(gomega.Equal(`{"kafka":["kafka-0.kafka:9092","kafka-1.kafka:9092"]}`))

	// Maps and lists of numbers do not change.
	g.Expect(generate("+kubebuilder:default={app: nginx, tier: web}", types.NewMap(stringType, stringType))).
		To(gomega.Equal(`{"app":"nginx","tier":"web"}`))
	g.Expect(generate("+kubebuilder:default={80,443}", types.NewSlice(types.Typ[types.Int32]))).To(gomega.Equal(`[80,443]`))
	parsed, err := reg.Lookup("+kubebuilder:default", markers.DescribesField).Parse("+kubebuilder:default={app: nginx}")
	g.Expect(err).NotTo(gomega.HaveOccurred())
	g.Expect(parsed.(crdmarkers.Default).Value).To(gomega.Equal(map[string]any{"app": "nginx"}))
}

func Test_Schema_DefaultOnStructField(t *testing.T) {
	g := gomega.NewWithT(t)

	reg := &markers.Registry{}
	g.Expect(crdmarkers.Register(reg)).To(gomega.Succeed())
	generate := func(defaultValue string, fieldType types.Type) string {
		value, err := reg.Lookup("+kubebuilder:default", markers.DescribesField).Parse("+kubebuilder:default=" + defaultValue)
		g.Expect(err).NotTo(gomega.HaveOccurred(), defaultValue)
		props := &apiextensionsv1.JSONSchemaProps{}
		g.Expect(value.(SchemaMarker).ApplyToSchema(&crdmarkers.SchemaContext{FieldType: fieldType}, props)).To(gomega.Succeed(), defaultValue)
		return string(props.Default.Raw)
	}
	pkg := types.NewPackage("example.com/api", "api")
	structNamed := func(name string, tags []string, fields ...*types.Var) *types.Named {
		return types.NewNamed(types.NewTypeName(token.NoPos, pkg, name, nil), types.NewStruct(fields, tags), nil)
	}
	field := func(name string, fieldType types.Type) *types.Var {
		return types.NewField(token.NoPos, pkg, name, fieldType, false)
	}
	stringType := types.Typ[types.String]
	stringList := types.NewSlice(stringType)

	// A list of strings inside a struct is kept as a list, as on a list field.
	kafka := structNamed("KafkaConfig", []string{`json:"bootstrapServers,omitempty"`}, field("BootstrapServers", stringList))
	kafkaDefault, kafkaList := "{bootstrapServers:{kafka-0.kafka:9092,kafka-1.kafka:9092}}", `{"bootstrapServers":["kafka-0.kafka:9092","kafka-1.kafka:9092"]}`
	g.Expect(generate(kafkaDefault, kafka)).To(gomega.Equal(kafkaList))
	g.Expect(generate(kafkaDefault, types.NewPointer(kafka))).To(gomega.Equal(kafkaList))
	g.Expect(generate(`{bootstrapServers:{"kafka-0.kafka:9092","kafka-1.kafka:9092"}}`, kafka)).To(gomega.Equal(kafkaList))
	dns := structNamed("DNSConfig", []string{`json:"nameservers,omitempty"`, `json:"searches,omitempty"`},
		field("Nameservers", stringList), field("Searches", stringList))
	g.Expect(generate("{nameservers:{2001:4860:4860::8888,8.8.8.8},searches:{svc.cluster.local}}", dns)).
		To(gomega.Equal(`{"nameservers":["2001:4860:4860::8888","8.8.8.8"],"searches":["svc.cluster.local"]}`))

	// The same applies to nested and inline structs.
	g.Expect(generate("{name:events,kafka:{bootstrapServers:{kafka-0.kafka:9092,kafka-1.kafka:9092}}}",
		structNamed("Sink", []string{`json:"kafka"`, `json:"name"`}, field("Kafka", kafka), field("Name", stringType)))).
		To(gomega.Equal(`{"kafka":{"bootstrapServers":["kafka-0.kafka:9092","kafka-1.kafka:9092"]},"name":"events"}`))
	inline := types.NewField(token.NoPos, pkg, "KafkaConfig", kafka, true)
	g.Expect(generate("{bootstrapServers:{kafka-0.kafka:9092,kafka-1.kafka:9092},topic:events}",
		structNamed("Sink", []string{`json:",inline"`, `json:"topic"`}, inline, field("Topic", stringType)))).
		To(gomega.Equal(`{"bootstrapServers":["kafka-0.kafka:9092","kafka-1.kafka:9092"],"topic":"events"}`))

	// Other properties do not change.
	g.Expect(generate("{replicas: 3, paused: false, image: nginx:1.25}", structNamed("Deploy", []string{`json:"replicas"`, `json:"paused"`, `json:"image"`},
		field("Replicas", types.Typ[types.Int32]), field("Paused", types.Typ[types.Bool]), field("Image", stringType)))).
		To(gomega.Equal(`{"image":"nginx:1.25","paused":false,"replicas":3}`))
	g.Expect(generate("{labels:{app: nginx, tier: web}}", structNamed("Meta", []string{`json:"labels"`}, field("Labels", types.NewMap(stringType, stringType))))).
		To(gomega.Equal(`{"labels":{"app":"nginx","tier":"web"}}`))

	// A struct with its own MarshalJSON does not change, because it defines its own JSON form.
	custom := structNamed("Endpoints", []string{`json:"bootstrapServers"`}, field("BootstrapServers", stringList))
	custom.AddMethod(types.NewFunc(token.NoPos, pkg, "MarshalJSON",
		types.NewSignatureType(types.NewVar(token.NoPos, nil, "", custom), nil, nil, nil, nil, false)))
	g.Expect(generate(kafkaDefault, custom)).To(gomega.Equal(`{"bootstrapServers":{"kafka-0.kafka":9092,"kafka-1.kafka":9092}}`))
}

type defaultPriorityMarker struct {
	callback func()
}

func (m *defaultPriorityMarker) ApplyToSchema(*crdmarkers.SchemaContext, *apiextensionsv1.JSONSchemaProps) error {
	m.callback()
	return nil
}

type testPriorityMarker struct {
	priority crdmarkers.ApplyPriority
	callback func()
}

func (m *testPriorityMarker) ApplyPriority() crdmarkers.ApplyPriority {
	return m.priority
}

func (m *testPriorityMarker) ApplyToSchema(*crdmarkers.SchemaContext, *apiextensionsv1.JSONSchemaProps) error {
	m.callback()
	return nil
}

type testapplyFirstMarker struct {
	callback func()
}

func (m *testapplyFirstMarker) ApplyFirst() {}
func (m *testapplyFirstMarker) ApplyToSchema(*crdmarkers.SchemaContext, *apiextensionsv1.JSONSchemaProps) error {
	m.callback()
	return nil
}
