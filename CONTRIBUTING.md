# Contributing guidelines

## Contribute a patch

1. Sign the [Kubernetes Contributor License Agreement (CLA)](https://git.k8s.io/community/CLA.md).
2. Discuss the change with the [controller-tools maintainers](OWNERS). For a user-facing change, [open an issue or design proposal](#discussing-changes-that-affect-end-users).
3. Fork the repository, make your changes, and run `make test`.
4. Open a pull request.

## Consistency across generators

Projects often run several [generators](cmd/controller-gen/main.go) on the same Go types in one command.

- Support an existing option or marker in each generator where it applies.
- Make shared options and markers behave the same way in every generator that accepts them.
- Follow the same naming and syntax conventions for settings that serve the same purpose.
- Treat reported inconsistencies as bugs. When fixing one, check the other affected generators.

### Example 1: Run generators together

A backup controller uses Server-Side Apply (SSA) for `Backup` and ordinary updates for `BackupSchedule`. In its Makefile, `make manifests` generates CRDs, RBAC roles, webhook configurations, and typed apply configurations. `make generate` generates DeepCopy methods.

```makefile
.PHONY: manifests
manifests: controller-gen
	"$(CONTROLLER_GEN)" rbac:roleName=manager-role crd webhook applyconfiguration:headerFile="hack/boilerplate.go.txt" paths="./..." output:crd:artifacts:config=config/crd/bases

.PHONY: generate
generate: controller-gen
	"$(CONTROLLER_GEN)" object:headerFile="hack/boilerplate.go.txt",year=$(YEAR) paths="./..."
```

Enable apply configurations with `// +kubebuilder:ac:generate=true` above `package v1`. Set the same marker to `true` on `Backup` and `false` on `BackupSchedule`. Both kinds still get CRDs. If `BackupSchedule` provides its own DeepCopy methods, use `// +kubebuilder:object:generate=false` on that type so the `object` generator skips it.

Some markers guide more than one generator. For example, these markers identify each entry in a backup's list of destinations by its `name` field.

```go
// +listType=map
// +listMapKey=name
Destinations []Destination `json:"destinations"`
```

The `crd` generator tells the API server to identify each destination by name.
The `applyconfiguration` generator must use the same key when it generates helpers that extract the fields a manager owns.
To check both, have two field managers apply different destinations.
Extracting either manager's configuration should return only its own entry in `destinations`.

### Example 2: Use a shared marker or option

Set `// +groupName=backup.example.com` above `package v1`. The CRD generator sets `spec.group` to `backup.example.com`. The generated apply configuration for `Backup` uses the same group in its `apiVersion`, `backup.example.com/v1`.

Pass the same `headerFile` to the CRD, RBAC, and webhook generators. Each generated manifest should start with the contents of that file.

Set `omitToolVersion=true` on the CRD and apply configuration generators. The CRD generator omits the `controller-gen.kubebuilder.io/version` annotation. The apply configuration generator leaves the tool version out of generated Go file headers.

### Example 3: Use the same plural resource name

Suppose the `Backup` type in the `backup.example.com` API group declares `// +kubebuilder:resource:path=backupjobs`. The CRD generator sets `spec.names.plural` to `backupjobs` and names the CRD `backupjobs.backup.example.com`.

The RBAC and webhook generators read `resources` from their own markers. Use `resources=backupjobs` in both when a rule targets this resource. A permission or webhook rule for `backups` would miss requests for `backupjobs`.

```sh
controller-gen rbac:roleName=backup-manager crd webhook paths=./...
```

Here, `roleName` sets the default name of the generated ClusterRole. The resource name in its rules is still `backupjobs`.

## Discussing changes that affect end users

Discuss changes that affect end users in public and track them in this repository. This gives users and projects that rely on controller-tools a chance to review new generators, deprecations, removals, and changes in behavior before they are merged.

- For a small change, open a GitHub issue that describes the change, its impact, and any migration steps. A diff of a generated manifest can help show what users will see.
- For deprecations, architectural changes, and other large or high-impact changes, write a short design proposal. Copy the [design template](design/template.md) into `design/` under a new name and open a pull request. The template follows the approach of [Kubernetes Enhancement Proposals (KEPs)][keps]. Describe the alternatives and, for deprecations, the [migration and removal timeline](#feature-lifecycle). If responsibility moves between projects, explain who will maintain compatibility.
- Share the issue or design proposal in the [community channels listed in the README](README.md#community-discussion-contribution-and-support). Give affected projects time to test the change or migration and share feedback while the options are still open.

Link the issue or design proposal from the implementation pull request and summarize the impact on users. The [controller-tools approvers](OWNERS) decide whether to merge.

### Automatic notifications for breaking-change issues and design proposals

Subscribers receive one mention per issue or pull request.

- **Breaking-change issue.** Start a new or existing issue title with `:warning:`.
- **Design proposal.** Add or edit a Markdown proposal under `design/`. Changes only to the template or directory README are skipped.

A SIG project can subscribe by adding its public repository and an alias from its root `OWNERS_ALIASES` file to the [subscription list](.github/breaking-change-subscribers.yml).

## Feature lifecycle

- A feature stays supported until it is deprecated.
- A deprecation comes with a practical migration path. Publish the steps in the release notes.
- Keep a deprecated feature available for at least three controller-tools minor releases. Announce the earliest removal version when you deprecate it.
- Before deciding to deprecate or remove a feature, ask users how they rely on it in the [public design discussion](#discussing-changes-that-affect-end-users). Give affected projects time to try the migration and report any gaps.

The migration period follows the controller-tools release schedule, so its length in months can vary. Kubernetes [maintains its three most recent minor release branches](https://kubernetes.io/releases/version-skew-policy/). Controller-tools documents its own [release branch support](VERSIONING.md#compatibility-and-release-support).

### Exceptions to the deprecation period

**Dependencies.** A feature may need to be deprecated or removed sooner if it can no longer work with the [supported `k8s.io/*`, client-go, or Go versions](README.md#compatibility), or if a library it relies on drops the required functionality. Examples include `golang.org/x/tools`, `k8s.io/code-generator`, and `k8s.io/gengo`.

**Experimental features.** A feature marked experimental in its marker help or release notes can change, be deprecated, or be removed sooner.

For either exception, explain the reason, timing, and impact in the pull request and release notes. Include the same information in the issue if there is one.

## Marker documentation

Write marker help in the Go doc comments in controller-tools. On the type, show where to place the marker, give a complete example, and explain what it generates. Use field comments to explain individual arguments. These comments supply the [Kubebuilder book's marker reference][markers-book], the [command-line help][marker-help], and the [Go package documentation][rbac-go-docs].

For example, the [RBAC marker definition][rbac-src] shows how to use the `apps` and core API groups. Its `Verbs` field explains how to list multiple verbs.

```go
// Rule specifies an RBAC rule to all access to some resources or non-resource URLs.
//
// RBAC markers are used to generate ClusterRole or Role manifests.
// ...
//
// Examples:
//
//	// Basic resource access
//	// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch
//
//	// Core API group (use empty string)
//	// +kubebuilder:rbac:groups="",resources=pods;services,verbs=get;list;watch
type Rule struct {
	// ...

	// Verbs specifies the (lowercase) kubernetes API verbs that this rule encompasses.
	// Common verbs: "get", "list", "watch", "create", "update", "patch", "delete".
	// Use "*" for all verbs.
	// Multiple verbs must be specified separated by semicolons.
	// Example: "get;list;watch".
	Verbs []string
}
```

The [webhook marker definition](pkg/webhook/parser.go) shows how to document two uses of one marker, validating and mutating webhooks.

After editing the comments, run these commands to regenerate the help and preview the RBAC entry.

```sh
go generate ./cmd/controller-gen
go run ./cmd/controller-gen rbac:roleName=manager-role -www
```

The [book build][book-build] pins a version of `controller-gen`. Its [`markerdocs` tool][markerdocs] reads the JSON help (`-wwww`) from that version and inserts the entries into the reference pages.

[marker-help]: https://pkg.go.dev/sigs.k8s.io/controller-tools/pkg/markers#hdr-Help
[rbac-go-docs]: https://pkg.go.dev/sigs.k8s.io/controller-tools/pkg/rbac#Rule
[rbac-src]: https://github.com/kubernetes-sigs/controller-tools/blob/v0.23.0/pkg/rbac/parser.go#L42-L101
[markers-book]: https://book.kubebuilder.io/reference/markers.html
[book-build]: https://github.com/kubernetes-sigs/kubebuilder/blob/master/docs/book/install-and-build.sh
[markerdocs]: https://github.com/kubernetes-sigs/kubebuilder/blob/master/docs/book/utils/markerdocs/main.go
[kb-design]: https://github.com/kubernetes-sigs/kubebuilder/blob/v4.16.0/designs/template.md
[keps]: https://github.com/kubernetes/enhancements/blob/master/keps/NNNN-kep-template/README.md
