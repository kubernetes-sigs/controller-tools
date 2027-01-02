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

package crd_test

import (
	"fmt"
	"os"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"golang.org/x/tools/go/packages"
	apiextensionsv1 "k8s.io/apiextensions-api/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-tools/pkg/crd"
	crdmarkers "sigs.k8s.io/controller-tools/pkg/crd/markers"
	"sigs.k8s.io/controller-tools/pkg/loader"
	"sigs.k8s.io/controller-tools/pkg/markers"
	"sigs.k8s.io/yaml"
)

func packageErrors(pkg *loader.Package, filterKinds ...packages.ErrorKind) error {
	toSkip := make(map[packages.ErrorKind]struct{})
	for _, errKind := range filterKinds {
		toSkip[errKind] = struct{}{}
	}
	var outErr error
	packages.Visit([]*packages.Package{pkg.Package}, nil, func(pkgRaw *packages.Package) {
		for _, err := range pkgRaw.Errors {
			if _, skip := toSkip[err.Kind]; skip {
				continue
			}
			outErr = err
		}
	})
	return outErr
}

var _ = Describe("CRD Generation From Parsing to CustomResourceDefinition", func() {
	Context("should properly generate and flatten the rewritten schemas", func() {
		var (
			prevCwd   string
			pkgPaths  []string
			pkgs      []*loader.Package
			reg       *markers.Registry
			parser    *crd.Parser
			expPkgLen int
		)

		BeforeEach(func() {
			var err error
			By("switching into testdata to appease go modules")
			prevCwd, err = os.Getwd()
			Expect(err).NotTo(HaveOccurred())
			Expect(prevCwd).To(BeADirectory())
			Expect(os.Chdir("./testdata")).To(Succeed())

			By("setting up the parser")
			reg = &markers.Registry{}
			Expect(crdmarkers.Register(reg)).To(Succeed())
			parser = &crd.Parser{
				Collector:              &markers.Collector{Registry: reg},
				Checker:                &loader.TypeChecker{},
				IgnoreUnexportedFields: true,
				AllowDangerousTypes:    true, // need to allow “dangerous types” in this file for testing
			}
			crd.AddKnownTypes(parser)
		})

		AfterEach(func() {
			Expect(os.Chdir(prevCwd)).To(Succeed())
		})

		JustBeforeEach(func() {
			var err error
			By("loading the roots")
			pkgs, err = loader.LoadRoots(pkgPaths...)
			Expect(err).NotTo(HaveOccurred())
			Expect(pkgs).To(HaveLen(expPkgLen))

			By("requesting that the packages be parsed")
			for _, p := range pkgs {
				parser.NeedPackage(p)
			}
		})

		assertCRDForGroupKind := func(pkg *loader.Package, groupKind schema.GroupKind, fileName string) {
			kind := groupKind.Kind
			By(fmt.Sprintf("requesting that the %s CRD be generated in group %s", kind, groupKind.Group))
			parser.NeedCRDFor(groupKind, nil)

			By(fmt.Sprintf("fixing top level ObjectMeta on the %s CRD", kind))
			crd.FixTopLevelMetadata(parser.CustomResourceDefinitions[groupKind])

			By("checking that no errors occurred along the way (expect for type errors)")
			ExpectWithOffset(1, packageErrors(pkg, packages.TypeError)).NotTo(HaveOccurred())

			By(fmt.Sprintf("checking that the %s CRD is present", kind))
			ExpectWithOffset(1, parser.CustomResourceDefinitions).To(HaveKey(groupKind))

			By(fmt.Sprintf("loading the desired %s YAML", kind))
			expectedFile, err := os.ReadFile(fileName)
			ExpectWithOffset(1, err).NotTo(HaveOccurred())

			By(fmt.Sprintf("parsing the desired %s YAML", kind))
			var crd apiextensionsv1.CustomResourceDefinition
			ExpectWithOffset(1, yaml.Unmarshal(expectedFile, &crd)).To(Succeed())
			// clear the version annotation -- we don't care about the attribution annotation
			delete(crd.Annotations, "controller-gen.kubebuilder.io/version")
			if len(crd.Annotations) == 0 {
				crd.Annotations = nil
			}

			By(fmt.Sprintf("comparing the two %s CRDs", kind))
			// Use cmpopts.EquateEmpty() to treat nil and empty maps/slices as equal.
			// k8s.io/api v0.37.0+ produces nil Properties for object types without
			// explicit properties, while YAML deserialization produces empty maps.
			cmpOpts := cmpopts.EquateEmpty()
			ExpectWithOffset(1, cmp.Equal(parser.CustomResourceDefinitions[groupKind], crd, cmpOpts)).To(BeTrue(), "type not as expected, check pkg/crd/testdata/README.md for more details.\n\nDiff:\n\n%s", cmp.Diff(parser.CustomResourceDefinitions[groupKind], crd, cmpOpts))
		}

		assertCRD := func(pkg *loader.Package, kind, fileName string) {
			assertCRDForGroupKind(pkg, schema.GroupKind{Group: "testdata.kubebuilder.io", Kind: kind}, fileName)
		}

		assertError := func(pkg *loader.Package, kind, errorMsg string) {
			By(fmt.Sprintf("requesting that the %s CRD be generated", kind))
			groupKind := schema.GroupKind{Kind: kind, Group: "testdata.kubebuilder.io"}
			parser.NeedCRDFor(groupKind, nil)

			By(fmt.Sprintf("fixing top level ObjectMeta on the %s CRD", kind))
			crd.FixTopLevelMetadata(parser.CustomResourceDefinitions[groupKind])

			By("checking that specific errors occurred along the way")
			Expect(packageErrors(pkg)).To(MatchError(ContainSubstring(errorMsg)))
		}

		Context("CronJob API", func() {
			BeforeEach(func() {
				pkgPaths = []string{"./", "./unserved", "./deprecated"}
				expPkgLen = 3
			})
			It("should successfully generate the CronJob CRD", func() {
				assertCRD(pkgs[0], "CronJob", "testdata.kubebuilder.io_cronjobs.yaml")
			})
			It("should generate json.RawMessage fields as any JSON value, not as base64 strings", func() {
				groupKind := schema.GroupKind{Group: "testdata.kubebuilder.io", Kind: "CronJob"}
				parser.NeedCRDFor(groupKind, nil)

				By("checking that no errors occurred")
				Expect(packageErrors(pkgs[0], packages.TypeError)).NotTo(HaveOccurred())

				Expect(parser.CustomResourceDefinitions).To(HaveKey(groupKind))
				version := parser.CustomResourceDefinitions[groupKind].Spec.Versions[0]
				Expect(version.Name).To(Equal("v1"))
				spec := version.Schema.OpenAPIV3Schema.Properties["spec"]
				anyJSON := apiextensionsv1.JSONSchemaProps{XPreserveUnknownFields: new(true)}

				By("checking the fields without a type marker")
				for _, field := range []string{"rawMessage", "rawJSONValue", "rawJSONPointer", "rawJSONPreserved"} {
					Expect(spec.Properties).To(HaveKey(field))
					prop := spec.Properties[field]
					Expect(prop.Type).To(BeEmpty(), field)
					Expect(prop.Format).To(BeEmpty(), field)
					Expect(prop.XPreserveUnknownFields).To(HaveValue(BeTrue()), field)
				}

				By("checking the fields with the Type=object marker")
				object := spec.Properties["rawJSONObject"]
				Expect(object.Type).To(Equal("object"))
				Expect(object.Format).To(BeEmpty())
				Expect(object.XPreserveUnknownFields).To(HaveValue(BeTrue()))
				atomic := spec.Properties["rawJSONAtomic"]
				Expect(atomic.Type).To(Equal("object"))
				Expect(atomic.XMapType).To(HaveValue(Equal("atomic")))
				Expect(atomic.XPreserveUnknownFields).To(HaveValue(BeTrue()))

				By("checking the list and the map of raw messages")
				list := spec.Properties["rawJSONList"]
				Expect(list.Type).To(Equal("array"))
				Expect(list.Items).NotTo(BeNil())
				Expect(list.Items.Schema).To(HaveValue(Equal(anyJSON)))
				rawMap := spec.Properties["rawJSONMap"]
				Expect(rawMap.Type).To(Equal("object"))
				Expect(rawMap.AdditionalProperties).NotTo(BeNil())
				Expect(rawMap.AdditionalProperties.Schema).To(HaveValue(Equal(anyJSON)))

				By("checking that byte slices without MarshalJSON are still base64 strings")
				for _, field := range []string{"namedByteSlice", "definedRawJSON"} {
					Expect(spec.Properties).To(HaveKey(field))
					prop := spec.Properties[field]
					Expect(prop.Type).To(Equal("string"), field)
					Expect(prop.Format).To(Equal("byte"), field)
					Expect(prop.XPreserveUnknownFields).To(BeNil(), field)
				}
			})
		})

		Context("Job API", func() {
			BeforeEach(func() {
				pkgPaths = []string{"./job/..."}
				expPkgLen = 1
			})
			It("should successfully generate the Job CRD", func() {
				assertCRD(pkgs[0], "Job", "testdata.kubebuilder.io_jobs.yaml")
			})
		})

		Context("CronJob and Job API", func() {
			BeforeEach(func() {
				pkgPaths = []string{"./", "./unserved", "./deprecated", "./job/..."}
				expPkgLen = 4
			})
			It("should successfully generate the CronJob and Job CRDs", func() {
				assertCRD(pkgs[0], "CronJob", "testdata.kubebuilder.io_cronjobs.yaml")
				assertCRD(pkgs[3], "Job", "testdata.kubebuilder.io_jobs.yaml")
			})
		})

		Context("OneOf API", func() {
			BeforeEach(func() {
				pkgPaths = []string{"./oneof/..."}
				expPkgLen = 1
			})
			It("should successfully generate the CRD with OneOf validation constraints", func() {
				assertCRD(pkgs[0], "Oneof", "testdata.kubebuilder.io_oneofs.yaml")
			})
		})

		Context("Enum API", func() {
			BeforeEach(func() {
				pkgPaths = []string{"./enum/..."}
				expPkgLen = 1
			})
			It("should successfully generate the CRD with enum validation constraints", func() {
				assertCRD(pkgs[0], "Enum", "testdata.kubebuilder.io_enums.yaml")
			})
		})

		Context("EmptyObjectDefault API", func() {
			BeforeEach(func() {
				pkgPaths = []string{"./emptyobjectdefault/..."}
				expPkgLen = 1
			})
			It("should generate default: {} for pointer fields defaulting to an empty object", func() {
				assertCRD(pkgs[0], "EmptyObjectDefault", "testdata.kubebuilder.io_emptyobjectdefaults.yaml")
				assertCRD(pkgs[0], "RequiredChildDefault", "testdata.kubebuilder.io_requiredchilddefaults.yaml")
			})
		})

		Context("Enum API with marker on field", func() {
			BeforeEach(func() {
				pkgPaths = []string{"./enum_error/..."}
				expPkgLen = 1
			})
			It("should generate an error when k8s:enum is set on a field", func() {
				groupKind := schema.GroupKind{Kind: "EnumError", Group: "testdata.kubebuilder.io"}
				parser.NeedCRDFor(groupKind, nil)

				expectedErr := "k8s:enum must be set on a type, not a field"
				Expect(packageErrors(pkgs[0])).To(MatchError(ContainSubstring(expectedErr)))
			})
		})

		Context("Inline struct error", func() {
			BeforeEach(func() {
				pkgPaths = []string{"./inline_struct_error/..."}
				expPkgLen = 1
			})
			It("should reject inline struct literals with a clear error message", func() {
				groupKind := schema.GroupKind{Kind: "InlineStruct", Group: "testdata.kubebuilder.io"}
				parser.NeedCRDFor(groupKind, nil)

				expectedErr := "inline struct types are not supported, use a named type instead"
				Expect(packageErrors(pkgs[0])).To(MatchError(ContainSubstring(expectedErr)))
			})
		})

		Context("OneOf API with invalid marker", func() {
			BeforeEach(func() {
				pkgPaths = []string{"./oneof_error/..."}
				expPkgLen = 1
			})
			It("should generate an error with nested field in marker", func() {
				kind := "Oneof"
				groupKind := schema.GroupKind{Kind: kind, Group: "testdata.kubebuilder.io"}
				parser.NeedCRDFor(groupKind, nil)

				expectedErr := "kubebuilder:validation:AtMostOneOf: cannot reference nested fields: field.foo,field.bar"
				Expect(packageErrors(pkgs[0])).To(MatchError(ContainSubstring(expectedErr)))
			})
		})

		Context("OneOf API with missing omitempty/omitzero tag", func() {
			BeforeEach(func() {
				pkgPaths = []string{"./oneof_missing_tag_error/..."}
				expPkgLen = 1
			})
			It("should generate an error when OneOf field lacks omitempty or omitzero tag", func() {
				kind := "Oneof"
				groupKind := schema.GroupKind{Kind: kind, Group: "testdata.kubebuilder.io"}
				parser.NeedCRDFor(groupKind, nil)

				expectedErr := "field foo is part of OneOf constraint and must have omitempty or omitzero tag"
				Expect(packageErrors(pkgs[0])).To(MatchError(ContainSubstring(expectedErr)))
			})
		})

		Context("CronJob API with Wrong Annotation Format", func() {
			BeforeEach(func() {
				pkgPaths = []string{"./wrong_annotation_format"}
				expPkgLen = 1
			})
			It("can not successfully generate the CronJob CRD", func() {
				assertError(pkgs[0], "CronJob", "is not in 'xxx=xxx' format")
			})
		})

		Context("Field with unvalid title format", func() {
			BeforeEach(func() {
				pkgPaths = []string{"./wrong_title_format"}
				expPkgLen = 1
			})
			It("cannot generate title field from integer", func() {
				assertError(pkgs[0], "JobSpec", "expected string, got int")
			})
			It("cannot generate title field from map", func() {
				assertError(pkgs[0], "TestType", "expected string, got map[string]interface {}")
			})
		})

		Context("ExternalDoc API", func() {
			BeforeEach(func() {
				pkgPaths = []string{"./external_docs/..."}
				expPkgLen = 1
			})
			It("should successfully generate the CRD with external documentation", func() {
				assertCRD(pkgs[0], "ExternalDoc", "testdata.kubebuilder.io_externaldocs.yaml")
			})
		})

		Context("InterfaceField API with any/interface{} types", func() {
			BeforeEach(func() {
				pkgPaths = []string{"./iface/..."}
				expPkgLen = 1
			})
			It("should error on any type", func() {
				assertError(pkgs[0], "InterfaceField", "cannot generate schema for any")
			})
		})

		Context("CronJob API without group", func() {
			BeforeEach(func() {
				pkgPaths = []string{"./nogroup"}
				expPkgLen = 1
			})
			It("should successfully generate the CronJob CRD", func() {
				assertCRDForGroupKind(pkgs[0], schema.GroupKind{Kind: "CronJob"}, "testdata._cronjobs.yaml")
			})
		})

		Context("Route API with an items marker on a field of a named list", func() {
			BeforeEach(func() {
				pkgPaths = []string{"./itemsmarker"}
				expPkgLen = 1
			})
			It("should apply the items marker to that field only", func() {
				By("requesting that the Route CRD be generated")
				groupKind := schema.GroupKind{Kind: "Route", Group: "testdata.kubebuilder.io"}
				parser.NeedCRDFor(groupKind, nil)
				Expect(packageErrors(pkgs[0], packages.TypeError)).NotTo(HaveOccurred())

				crdDef, found := parser.CustomResourceDefinitions[groupKind]
				Expect(found).To(BeTrue(), "the Route CRD should be generated")
				spec := crdDef.Spec.Versions[0].Schema.OpenAPIV3Schema.Properties["spec"]

				By("checking that the marked field limits the length of each item")
				hostnames := spec.Properties["hostnames"]
				Expect(hostnames.Type).To(Equal("array"))
				Expect(hostnames.Items).NotTo(BeNil())
				Expect(hostnames.Items.Schema.Type).To(Equal("string"))
				Expect(hostnames.Items.Schema.MaxLength).To(HaveValue(BeEquivalentTo(253)))

				By("checking that a field of the same type without the marker has no limit")
				aliases := spec.Properties["aliases"]
				Expect(aliases.Type).To(Equal("array"))
				Expect(aliases.Items).NotTo(BeNil())
				Expect(aliases.Items.Schema.MaxLength).To(BeNil())
			})
			It("should keep the list type of a field of a recursive named list", func() {
				groupKind := schema.GroupKind{Kind: "Route", Group: "testdata.kubebuilder.io"}
				parser.NeedCRDFor(groupKind, nil)
				Expect(packageErrors(pkgs[0], packages.TypeError)).NotTo(HaveOccurred())

				Expect(parser.CustomResourceDefinitions).To(HaveKey(groupKind))
				spec := parser.CustomResourceDefinitions[groupKind].Spec.Versions[0].Schema.OpenAPIV3Schema.Properties["spec"]
				rules := spec.Properties["rules"]
				Expect(rules.Type).To(Equal("array"))
				Expect(rules.Items).NotTo(BeNil())
				nested := rules.Items.Schema.Properties["rules"]
				Expect(nested.Type).To(Equal("array"))
				Expect(nested.XListType).To(HaveValue(Equal("atomic")))
			})
		})

		Context("Extension API with a list marker on a json.RawMessage field", func() {
			BeforeEach(func() {
				pkgPaths = []string{"./rawmessage_error"}
				expPkgLen = 1
			})
			It("should reject the list marker because json.RawMessage is not a list", func() {
				assertError(pkgs[0], "Extension", "must apply listType to an array")
			})
		})

		Context("Type Alias API", func() {
			BeforeEach(func() {
				pkgPaths = []string{"./typealias_indirect"}
				expPkgLen = 1
			})
			It("should handle types from indirectly imported packages via type aliases", func() {
				By("verifying no errors occurred during package loading and parsing")
				Expect(packageErrors(pkgs[0])).NotTo(HaveOccurred())

				By("requesting schema for type with indirect alias")
				typeIdent := crd.TypeIdent{
					Package: pkgs[0],
					Name:    "IndirectAliasSpec",
				}
				parser.NeedSchemaFor(typeIdent)

				By("verifying the schema includes properties from the base type")
				schema, found := parser.Schemata[typeIdent]
				Expect(found).To(BeTrue(), "schema for IndirectAliasSpec should be generated")
				Expect(schema.Properties).To(HaveKey("field"), "should have field property")
			})
		})
	})

	It("should generate plural words for Kind correctly", func() {
		By("switching into testdata to appease go modules")
		cwd, err := os.Getwd()
		Expect(err).NotTo(HaveOccurred())
		Expect(os.Chdir("./testdata/plural")).To(Succeed())
		defer func() { Expect(os.Chdir(cwd)).To(Succeed()) }()

		By("loading the roots")
		pkgs, err := loader.LoadRoots(".")
		Expect(err).NotTo(HaveOccurred())
		Expect(pkgs).To(HaveLen(1))
		pkg := pkgs[0]

		By("setting up the parser")
		reg := &markers.Registry{}
		Expect(crdmarkers.Register(reg)).To(Succeed())
		parser := &crd.Parser{
			Collector: &markers.Collector{Registry: reg},
			Checker:   &loader.TypeChecker{},
		}
		crd.AddKnownTypes(parser)

		By("requesting that the package be parsed")
		parser.NeedPackage(pkg)

		By("requesting that the CRD be generated")
		groupKind := schema.GroupKind{Kind: "TestQuota", Group: "plural.example.com"}
		parser.NeedCRDFor(groupKind, nil)

		By("fixing top level ObjectMeta on the CRD")
		crd.FixTopLevelMetadata(parser.CustomResourceDefinitions[groupKind])

		By("loading the desired YAML")
		expectedFile, err := os.ReadFile("plural.example.com_testquotas.yaml")
		Expect(err).NotTo(HaveOccurred())

		By("parsing the desired YAML")
		var crd apiextensionsv1.CustomResourceDefinition
		Expect(yaml.Unmarshal(expectedFile, &crd)).To(Succeed())
		// clear the annotations -- we don't care about the attribution annotation
		crd.Annotations = nil

		By("comparing the two")
		cmpOpts := cmpopts.EquateEmpty()
		Expect(cmp.Equal(parser.CustomResourceDefinitions[groupKind], crd, cmpOpts)).To(BeTrue(), "type not as expected, check pkg/crd/testdata/README.md for more details.\n\nDiff:\n\n%s", cmp.Diff(parser.CustomResourceDefinitions[groupKind], crd, cmpOpts))
	})

	It("should skip api internal package", func() {
		By("switching into testdata to appease go modules")
		cwd, err := os.Getwd()
		Expect(err).NotTo(HaveOccurred())
		Expect(os.Chdir("./testdata/internal_version")).To(Succeed()) // go modules are directory-sensitive
		defer func() { Expect(os.Chdir(cwd)).To(Succeed()) }()

		By("loading the roots")
		pkgs, err := loader.LoadRoots(".")
		Expect(err).NotTo(HaveOccurred())
		Expect(pkgs).To(HaveLen(1))
		cronJobPkg := pkgs[0]

		By("setting up the parser")
		reg := &markers.Registry{}
		Expect(crdmarkers.Register(reg)).To(Succeed())
		parser := &crd.Parser{
			Collector: &markers.Collector{Registry: reg},
			Checker:   &loader.TypeChecker{},
		}
		crd.AddKnownTypes(parser)

		By("requesting that the package be parsed")
		parser.NeedPackage(cronJobPkg)

		By("checking that there is no GroupVersion")
		Expect(parser.GroupVersions).To(BeEmpty())

		By("checking that there are no Types")
		Expect(parser.Types).To(BeEmpty())

		By("checking that no errors occurred along the way (expect for type errors)")
		Expect(packageErrors(cronJobPkg, packages.TypeError)).NotTo(HaveOccurred())
	})

	It("should generate markers properly among several package versions", func() {
		By("switching into testdata to appease go modules")
		cwd, err := os.Getwd()
		Expect(err).NotTo(HaveOccurred())
		Expect(os.Chdir("./testdata/multiple_versions")).To(Succeed())
		defer func() { Expect(os.Chdir(cwd)).To(Succeed()) }()

		By("loading the roots")
		pkgs, err := loader.LoadRoots("./v1beta1", "./v1beta2")
		Expect(err).NotTo(HaveOccurred())
		Expect(pkgs).To(HaveLen(2))

		By("setting up the parser")
		reg := &markers.Registry{}
		Expect(crdmarkers.Register(reg)).To(Succeed())
		parser := &crd.Parser{
			Collector: &markers.Collector{Registry: reg},
			Checker:   &loader.TypeChecker{},
		}
		crd.AddKnownTypes(parser)

		By("requesting that the package be parsed")
		for _, pkg := range pkgs {
			parser.NeedPackage(pkg)
		}

		By("requesting that the CRD be generated")
		groupKind := schema.GroupKind{Kind: "VersionedResource", Group: "testdata.kubebuilder.io"}
		parser.NeedCRDFor(groupKind, nil)

		By("fixing top level ObjectMeta on the CRD")
		crd.FixTopLevelMetadata(parser.CustomResourceDefinitions[groupKind])

		By("loading the desired YAML")
		expectedFile, err := os.ReadFile("testdata.kubebuilder.io_versionedresources.yaml")
		Expect(err).NotTo(HaveOccurred())

		By("parsing the desired YAML")
		var crd apiextensionsv1.CustomResourceDefinition
		Expect(yaml.Unmarshal(expectedFile, &crd)).To(Succeed())
		// clear the annotations -- we don't care about the attribution annotation
		crd.Annotations = nil

		By("comparing the two")
		cmpOpts := cmpopts.EquateEmpty()
		Expect(cmp.Equal(parser.CustomResourceDefinitions[groupKind], crd, cmpOpts)).To(BeTrue(), "type not as expected, check pkg/crd/testdata/README.md for more details.\n\nDiff:\n\n%s", cmp.Diff(parser.CustomResourceDefinitions[groupKind], crd, cmpOpts))
	})
})
