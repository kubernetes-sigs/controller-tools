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

package applyconfiguration

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/util/sets"

	"sigs.k8s.io/controller-tools/pkg/crd"
	"sigs.k8s.io/controller-tools/pkg/genall"
	"sigs.k8s.io/controller-tools/pkg/loader"
	"sigs.k8s.io/controller-tools/pkg/markers"
)

const (
	cronjobDir            = "./testdata/cronjob"
	applyConfigurationDir = "applyconfiguration"
)

type outputToMap map[string]*outputFile

// Open implements genall.OutputRule.
func (m outputToMap) Open(_ *loader.Package, path string) (io.WriteCloser, error) {
	if _, ok := m[path]; !ok {
		m[path] = &outputFile{}
	}
	return m[path], nil
}

type outputFile struct {
	contents []byte
}

func (o *outputFile) Write(p []byte) (int, error) {
	o.contents = append(o.contents, p...)
	return len(p), nil
}

func (o *outputFile) Close() error {
	return nil
}

var _ = Describe("ApplyConfiguration generation from API types", func() {
	var originalCWD string

	BeforeEach(func() {
		var tmpDir string

		By("Setting up a temporary directory", func() {
			var err error
			tmpDir, err = os.MkdirTemp("", "applyconfiguration-integration-test")
			Expect(err).NotTo(HaveOccurred(), "Should be able to create a temporary directory")
			DeferCleanup(os.RemoveAll, tmpDir)

			// Copy the testdata directory, but removed the generated files.
			Expect(os.CopyFS(tmpDir, os.DirFS(cronjobDir))).To(Succeed(), "Should be able to copy source files")
			Expect(os.RemoveAll(filepath.Join(tmpDir, "api/v1", applyConfigurationDir))).To(Succeed(), "Should be able to remove generated file from temp directory")
		})

		By("Switching into testdata to appease go modules", func() {
			cwd, err := os.Getwd()
			Expect(err).NotTo(HaveOccurred())

			originalCWD = cwd

			// Cleanups run last-in-first-out, so the working directory is restored before the temporary directory is removed.
			DeferCleanup(os.Chdir, originalCWD)
			Expect(os.Chdir(tmpDir)).To(Succeed()) // go modules are directory-sensitive
		})

		By(fmt.Sprintf("Completed set up in %s", tmpDir))
	})

	DescribeTable("should be able to verify generated ApplyConfiguration types for the CronJob schema", func(outputPackage string) {
		Expect(replaceOutputPkgMarker("./api/v1", outputPackage)).To(Succeed())

		// The output is used to capture the generated CRD file.
		// The output of the applyconfiguration cannot be generated to memory, gengo handles all of the writing to disk directly.
		output := make(outputToMap)

		By("Initializing the runtime")
		optionsRegistry := &markers.Registry{}
		Expect(genall.RegisterOptionsMarkers(optionsRegistry)).To(Succeed())
		Expect(optionsRegistry.Register(markers.Must(markers.MakeDefinition("applyconfiguration", markers.DescribesPackage, Generator{})))).To(Succeed())

		rt, err := genall.FromOptions(optionsRegistry, []string{
			fmt.Sprintf("applyconfiguration:externalApplyConfigurations=sigs.k8s.io/controller-tools/pkg/applyconfiguration/testdata/cronjob/external.ExternalData@sigs.k8s.io/controller-tools/pkg/applyconfiguration/testdata/cronjob/externalac,headerFile=%s", path.Join(originalCWD, "../../hack/boilerplate/boilerplate.generatego.txt")),
			"paths=./api/v1",
		})
		Expect(err).NotTo(HaveOccurred())

		rt.OutputRules = genall.OutputRules{Default: output}

		fixturePath := filepath.Join(originalCWD, cronjobDir)

		By("Running the generator")
		hadErrs := rt.Run()

		By("Checking for generation errors")
		Expect(hadErrs).To(BeFalse(), "Generator should run without errors")

		tmpFS := os.DirFS(".")
		if os.Getenv("UPDATE") != "" && outputPackage == "applyconfiguration" {
			Expect(os.RemoveAll(fixturePath)).NotTo(HaveOccurred())
			Expect(os.CopyFS(fixturePath, tmpFS)).NotTo(HaveOccurred())
		}

		originalFS := os.DirFS(fixturePath)

		filesInOriginal := make(map[string][]byte)
		originalFileNames := sets.New[string]()
		Expect(fs.WalkDir(originalFS, filepath.Join("api/v1", applyConfigurationDir),
			func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}

				if d.IsDir() {
					return nil
				}

				data, err := os.ReadFile(filepath.Join(originalCWD, cronjobDir, path))
				if err != nil {
					return fmt.Errorf("error reading file %s: %w", path, err)
				}

				// Record the path without the path prefix for comparison later.
				path = strings.TrimPrefix(path, filepath.Join("api/v1", applyConfigurationDir)+"/")
				originalFileNames.Insert(path)
				filesInOriginal[path] = data
				return nil
			},
		)).To(Succeed())

		filesInOutput := make(map[string][]byte)
		outputFileNames := sets.New[string]()
		Expect(fs.WalkDir(tmpFS, filepath.Join("api/v1", outputPackage), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}

			if d.IsDir() {
				return nil
			}

			data, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("error reading file %s: %w", path, err)
			}

			// Record the path without the path prefix for comparison later.
			path = strings.TrimPrefix(path, filepath.Join("api/v1", outputPackage)+"/")
			outputFileNames.Insert(path)
			filesInOutput[path] = data
			return nil
		})).To(Succeed())

		// // Every file should be in both sets, check for files not in both sets.
		Expect(outputFileNames.UnsortedList()).To(ConsistOf(originalFileNames.UnsortedList()), "Generated files should match the checked in files")

		for name, content := range filesInOriginal {
			// If the output package uses a relative path we need to remove the "../" from the package name.
			outputPackageName := strings.ReplaceAll(outputPackage, "../", "")

			// Make sure the package string is correct for the newly generated content.
			content = []byte(strings.Replace(string(content), "package applyconfiguration", fmt.Sprintf("package %s", outputPackageName), 1))

			// Make sure the import paths are correct for the newly generated content.
			content = []byte(strings.ReplaceAll(string(content), "testdata/cronjob/api/v1/applyconfiguration", filepath.Join("testdata/cronjob/api/v1", outputPackage)))

			Expect(string(filesInOutput[name])).To(BeComparableTo(string(content)), "Generated files should match the checked in files, diff found in %s", name)
		}
	},
		Entry("with the default applyconfiguration output package", "applyconfiguration"),
		Entry("with the an alternative output package", "other"),
		Entry("with a package outside of the current directory", "../../clients"),
	)

	DescribeTable("should be able to run another generator for the CronJob schema without interfering", func(outputPackage string) {
		Expect(replaceOutputPkgMarker("./api/v1", outputPackage)).To(Succeed())

		// The output is used to capture the generated CRD file.
		// The output of the applyconfiguration cannot be generated to memory, gengo handles all of the writing to disk directly.
		output := make(outputToMap)

		By("Initializing the runtime")
		optionsRegistry := &markers.Registry{}
		generator := Generator{}
		Expect(genall.RegisterOptionsMarkers(optionsRegistry)).To(Succeed())
		Expect(optionsRegistry.Register(markers.Must(markers.MakeDefinition("crd", markers.DescribesPackage, crd.Generator{})))).To(Succeed())
		Expect(optionsRegistry.Register(markers.Must(markers.MakeDefinition("applyconfiguration", markers.DescribesPackage, generator)))).To(Succeed())
		Expect(generator.RegisterMarkers(optionsRegistry)).To(Succeed())

		rt, err := genall.FromOptions(optionsRegistry, []string{
			"crd:allowDangerousTypes=true,ignoreUnexportedFields=true", // Run another generator first to make sure they don't interfere; see also: the comment on cronjob_types.go:UntypedBlob
			"applyconfiguration:externalApplyConfigurations=sigs.k8s.io/controller-tools/pkg/applyconfiguration/testdata/cronjob/external.ExternalData@sigs.k8s.io/controller-tools/pkg/applyconfiguration/testdata/cronjob/externalac",
			"paths=./api/v1",
		})
		Expect(err).NotTo(HaveOccurred())

		rt.OutputRules = genall.OutputRules{Default: output}

		By("Running the generator")
		hadErrs := rt.Run()

		By("Checking for generation errors")
		Expect(hadErrs).To(BeFalse(), "Generator should run without errors")
	},
		Entry("with the default applyconfiguration output package", "applyconfiguration"),
		Entry("with the an alternative output package", "other"),
		Entry("with a package outside of the current directory", "../../clients"),
	)

	// Each entry covers a code-generator bug. Once controller-tools uses a code-generator
	// with the fix, the entry has to be moved to a test that checks the generated output.
	DescribeTable("should fail to generate apply configurations that applyconfiguration-gen would break", func(pkgPath string, expectedErrs []string, unexpected string) {
		By("Initializing the runtime")
		optionsRegistry := &markers.Registry{}
		Expect(genall.RegisterOptionsMarkers(optionsRegistry)).To(Succeed())
		Expect(optionsRegistry.Register(markers.Must(markers.MakeDefinition("applyconfiguration", markers.DescribesPackage, Generator{})))).To(Succeed())

		rt, err := genall.FromOptions(optionsRegistry, []string{"applyconfiguration", "paths=" + pkgPath})
		Expect(err).NotTo(HaveOccurred())

		errOut := &strings.Builder{}
		rt.ErrorWriter = errOut
		rt.OutputRules = genall.OutputRules{Default: make(outputToMap)}

		By("Running the generator")
		Expect(rt.Run()).To(BeTrue(), "Generator should fail")

		By("Checking the generation errors")
		for _, expectedErr := range expectedErrs {
			Expect(errOut.String()).To(ContainSubstring(expectedErr))
		}
		Expect(errOut.String()).NotTo(ContainSubstring(unexpected))
		Expect(filepath.Join(pkgPath, applyConfigurationDir)).NotTo(BeADirectory(), "No apply configurations should be generated")
	},
		Entry("for an embedded unexported struct", "./invalid/unexportedembed/v1", []string{
			"type sigs.k8s.io/controller-tools/pkg/applyconfiguration/testdata/cronjob/invalid/unexportedembed/v1.Network embeds the unexported type common",
			"https://github.com/kubernetes/kubernetes/issues/143414",
		}, "WidgetSpec"),
	)

	// The generated code compiles for these, so they only warn, to keep projects
	// that build today building. Like above, each entry covers a code-generator bug.
	DescribeTable("should warn about apply configurations that applyconfiguration-gen would get wrong", func(pkgPath string, expectedWarnings []string, unexpected string) {
		By("Initializing the runtime")
		optionsRegistry := &markers.Registry{}
		Expect(genall.RegisterOptionsMarkers(optionsRegistry)).To(Succeed())
		Expect(optionsRegistry.Register(markers.Must(markers.MakeDefinition("applyconfiguration", markers.DescribesPackage, Generator{})))).To(Succeed())

		rt, err := genall.FromOptions(optionsRegistry, []string{"applyconfiguration", "paths=" + pkgPath})
		Expect(err).NotTo(HaveOccurred())

		errOut := &strings.Builder{}
		rt.ErrorWriter = errOut
		rt.OutputRules = genall.OutputRules{Default: make(outputToMap)}

		warnings := &strings.Builder{}
		originalWarningWriter := warningWriter
		warningWriter = warnings
		DeferCleanup(func() { warningWriter = originalWarningWriter })

		By("Running the generator")
		Expect(rt.Run()).To(BeFalse(), "Generator should run without errors, got: %s", errOut.String())

		By("Checking the warnings")
		for _, expected := range expectedWarnings {
			Expect(warnings.String()).To(ContainSubstring(expected))
		}
		Expect(warnings.String()).NotTo(ContainSubstring(unexpected))
		Expect(filepath.Join(pkgPath, applyConfigurationDir)).To(BeADirectory(), "Apply configurations should still be generated")
	},
		Entry("for a struct with custom JSON methods that is not serialized as an object", "./invalid/customjson/v1", []string{
			"warning: type sigs.k8s.io/controller-tools/pkg/applyconfiguration/testdata/cronjob/invalid/customjson/v1.Address has a custom MarshalJSON method and +kubebuilder:validation:Type=string",
			"https://github.com/kubernetes/kubernetes/issues/143415",
		}, "Interval"),
		Entry("for a field that shadows a promoted field", "./invalid/shadowedfield/v1", []string{
			"warning: field Enabled of type sigs.k8s.io/controller-tools/pkg/applyconfiguration/testdata/cronjob/invalid/shadowedfield/v1.Override shadows the promoted field Base.Enabled",
			"https://github.com/kubernetes/kubernetes/issues/143416",
		}, "FieldFirst"),
	)
})

var _ = Describe("ApplyConfiguration OmitToolVersion", func() {
	var originalCWD string
	var tmpDir string

	BeforeEach(func() {
		By("Setting up a temporary directory", func() {
			var err error
			tmpDir, err = os.MkdirTemp("", "applyconfiguration-version-test")
			Expect(err).NotTo(HaveOccurred())

			Expect(os.CopyFS(tmpDir, os.DirFS(cronjobDir))).To(Succeed())
			Expect(os.RemoveAll(filepath.Join(tmpDir, "api/v1", applyConfigurationDir))).To(Succeed())
		})

		By("Switching into testdata to appease go modules", func() {
			cwd, err := os.Getwd()
			Expect(err).NotTo(HaveOccurred())
			originalCWD = cwd
			Expect(os.Chdir(tmpDir)).To(Succeed())
		})
	})

	AfterEach(func() {
		Expect(os.Chdir(originalCWD)).To(Succeed())
		Expect(os.RemoveAll(tmpDir)).To(Succeed())
	})

	It("should leave the generator name unchanged when OmitToolVersion is unset", func() {
		output := make(outputToMap)

		By("Initializing the runtime")
		optionsRegistry := &markers.Registry{}
		Expect(genall.RegisterOptionsMarkers(optionsRegistry)).To(Succeed())
		Expect(optionsRegistry.Register(markers.Must(markers.MakeDefinition("applyconfiguration", markers.DescribesPackage, Generator{})))).To(Succeed())

		rt, err := genall.FromOptions(optionsRegistry, []string{
			"applyconfiguration:externalApplyConfigurations=sigs.k8s.io/controller-tools/pkg/applyconfiguration/testdata/cronjob/external.ExternalData@sigs.k8s.io/controller-tools/pkg/applyconfiguration/testdata/cronjob/externalac",
			"paths=./api/v1",
		})
		Expect(err).NotTo(HaveOccurred())

		rt.OutputRules = genall.OutputRules{Default: output}

		By("Running the generator")
		hadErrs := rt.Run()
		Expect(hadErrs).To(BeFalse())

		By("Checking the generated file header preserves the original generator name")
		generatedFile := filepath.Join("api/v1", applyConfigurationDir, "api/v1/cronjob.go")
		content, err := os.ReadFile(generatedFile)
		Expect(err).NotTo(HaveOccurred())

		Expect(string(content)).To(HavePrefix("// Code generated by "))
		Expect(string(content)).NotTo(HavePrefix("// Code generated by controller-gen. DO NOT EDIT."))
	})

	It("should normalize generator name to controller-gen when OmitToolVersion is true", func() {
		output := make(outputToMap)

		By("Initializing the runtime")
		optionsRegistry := &markers.Registry{}
		Expect(genall.RegisterOptionsMarkers(optionsRegistry)).To(Succeed())
		Expect(optionsRegistry.Register(markers.Must(markers.MakeDefinition("applyconfiguration", markers.DescribesPackage, Generator{})))).To(Succeed())

		rt, err := genall.FromOptions(optionsRegistry, []string{
			"applyconfiguration:omitToolVersion=true,externalApplyConfigurations=sigs.k8s.io/controller-tools/pkg/applyconfiguration/testdata/cronjob/external.ExternalData@sigs.k8s.io/controller-tools/pkg/applyconfiguration/testdata/cronjob/externalac",
			"paths=./api/v1",
		})
		Expect(err).NotTo(HaveOccurred())

		rt.OutputRules = genall.OutputRules{Default: output}

		By("Running the generator")
		hadErrs := rt.Run()
		Expect(hadErrs).To(BeFalse())

		By("Checking the generated file header")
		generatedFile := filepath.Join("api/v1", applyConfigurationDir, "api/v1/cronjob.go")
		content, err := os.ReadFile(generatedFile)
		Expect(err).NotTo(HaveOccurred())

		Expect(string(content)).To(HavePrefix("// Code generated by controller-gen. DO NOT EDIT."))
	})
})

func replaceOutputPkgMarker(dir string, newOutputPackage string) error {
	f, err := os.Open(filepath.Join(dir, "groupversion_info.go"))
	if err != nil {
		return fmt.Errorf("error opening groupversion_info.go: %w", err)
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		return fmt.Errorf("error reading groupversion_info.go: %w", err)
	}

	newData := strings.Replace(string(data), "// +kubebuilder:ac:output:package=\"applyconfiguration\"", fmt.Sprintf("// +kubebuilder:ac:output:package=\"%s\"", newOutputPackage), 1)

	if err := os.WriteFile(filepath.Join(dir, "groupversion_info.go"), []byte(newData), 0644); err != nil {
		return fmt.Errorf("error writing groupversion_info.go: %w", err)
	}

	return nil
}
