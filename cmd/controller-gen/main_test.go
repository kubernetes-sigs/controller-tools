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

package main

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"sigs.k8s.io/controller-tools/pkg/genall"
	"sigs.k8s.io/controller-tools/pkg/loader"
)

// runs is how many times each generator runs. Go visits maps in random
// order, so one run is not enough to find output that depends on it.
const runs = 10

// These tests run every generator on its testdata several times and check
// that the output never changes, so users do not get a diff only because of
// order when they upgrade controller-gen.
var _ = Describe("Every generator", func() {
	DescribeTable("should give the same output on every run",
		func(dir string, args ...string) {
			By("switching into testdata to appease go modules")
			cwd, err := os.Getwd()
			Expect(err).NotTo(HaveOccurred())
			Expect(os.Chdir(dir)).To(Succeed()) // go modules are directory-sensitive
			defer func() { Expect(os.Chdir(cwd)).To(Succeed()) }()

			By("running the generator once")
			first := generate(args)
			Expect(first).NotTo(BeEmpty(), "controller-gen %v wrote nothing", args)

			By("running it again and checking that the output is the same")
			for range runs - 1 {
				Expect(generate(args)).To(Equal(first), "the output of controller-gen %v changed between runs", args)
			}
		},
		Entry("crd", "../../pkg/crd/testdata",
			"crd:allowDangerousTypes=true,ignoreUnexportedFields=true",
			"paths=./;./deprecated;./unserved;./job/...;./immutable;./emptyobjectdefault;./boundsvalidation"),
		Entry("crd with several versions", "../../pkg/crd/testdata/multiple_versions", "crd", "paths=./v1beta1;./v1beta2"),
		Entry("rbac", "../../pkg/rbac/testdata", "rbac:roleName=manager-role", "paths=./..."),
		Entry("webhook", "../../pkg/webhook/testdata/valid", "webhook", "paths=./"),
		Entry("object", "../../pkg/deepcopy/testdata", "object", "paths=./..."),
		Entry("schemapatch", "../../pkg/schemapatcher/testdata", "schemapatch:manifests=./valid", "paths=./..."),
	)

	// The applyconfiguration generator writes its files next to the API
	// types, so run it on a copy of its testdata.
	It("should give the same applyconfiguration output on every run", func() {
		By("copying the testdata to a temporary directory")
		dir := GinkgoT().TempDir()
		Expect(os.CopyFS(dir, os.DirFS("../../pkg/applyconfiguration/testdata/cronjob"))).To(Succeed())

		By("switching into the copy to appease go modules")
		cwd, err := os.Getwd()
		Expect(err).NotTo(HaveOccurred())
		Expect(os.Chdir(dir)).To(Succeed()) // go modules are directory-sensitive
		defer func() { Expect(os.Chdir(cwd)).To(Succeed()) }()

		By("running the generator several times and checking that the output is the same")
		outputDir := filepath.Join("api", "v1", "applyconfiguration")
		args := []string{"applyconfiguration", "paths=./..."}
		var first map[string]string
		for range runs {
			Expect(os.RemoveAll(outputDir)).To(Succeed())
			generate(args)
			again := readFiles(outputDir)
			if first == nil {
				first = again
				continue
			}
			Expect(again).To(Equal(first), "the output of controller-gen %v changed between runs", args)
		}
	})
})

// generate runs controller-gen with the given arguments and returns what it
// wrote, by file name.
func generate(args []string) map[string]string {
	GinkgoHelper()
	rt, err := genall.FromOptions(optionsRegistry, args)
	Expect(err).NotTo(HaveOccurred())

	out := memoryOutput{}
	rt.OutputRules = genall.OutputRules{Default: out}
	errs := &bytes.Buffer{}
	rt.ErrorWriter = errs
	Expect(rt.Run()).To(BeFalse(), "controller-gen %v failed: %s", args, errs)

	files := make(map[string]string, len(out))
	for name, buf := range out {
		files[name] = buf.String()
	}
	return files
}

// readFiles returns the content of every file under dir, by path.
func readFiles(dir string) map[string]string {
	GinkgoHelper()
	files := map[string]string{}
	Expect(filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		files[path] = string(data)
		return err
	})).To(Succeed())
	Expect(files).NotTo(BeEmpty(), "nothing was generated in %s", dir)
	return files
}

// memoryOutput keeps generated files in memory instead of writing them.
type memoryOutput map[string]*bytes.Buffer

func (o memoryOutput) Open(pkg *loader.Package, path string) (io.WriteCloser, error) {
	// Files like zz_generated.deepcopy.go exist once per package.
	if pkg != nil {
		path = pkg.PkgPath + "/" + path
	}
	buf := &bytes.Buffer{}
	o[path] = buf
	return nopCloser{buf}, nil
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }
