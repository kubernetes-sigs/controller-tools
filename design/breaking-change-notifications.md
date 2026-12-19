| Authors | Creation Date | Status | Extra |
| --- | --- | --- | --- |
| @camilamacedo86 | 2026-12-10 | Draft | [Design PR](https://github.com/kubernetes-sigs/controller-tools/pull/1537) · [Related issue](https://github.com/kubernetes-sigs/controller-tools/issues/1538) |

# Notify projects about breaking changes and design proposals

## Example

A contributor opens an issue titled `:warning: Change the default output directory`. The bot mentions maintainers of subscribed projects in a comment on that issue. A maintainer can run the proposed change against an existing project and report which build commands need updating. If the discussion leads to a design PR, the bot invites subscribers to review the design there as well.

## Summary

controller-tools began as a [Kubebuilder subproject](https://github.com/kubernetes-sigs/controller-tools/blob/95af6dc11e7aeb7cf646221db54b3b2fe1e195d3/README.md#L13-L14). The [original Kubebuilder README](https://github.com/kubernetes-sigs/kubebuilder/blob/0d2a3bd57a310f5e13f71263f9da21e92c7a0c7e/README.md#L7-L12) describes Kubebuilder as a framework, and the Kubernetes blog introduced it as an [SDK for building Kubernetes APIs using CRDs](https://kubernetes.io/blog/2018/08/10/introducing-kubebuilder-an-sdk-for-building-kubernetes-apis-using-crds/). The Kubebuilder CLI scaffolds a project, controller-tools generates its code and manifests, and controller-runtime runs its controllers and webhooks.

Standalone use was part of the design. When contributors [brought CRD generation from Kubebuilder into controller-tools](https://github.com/kubernetes-sigs/controller-tools/pull/27), they [discussed how the command could run in projects created without the CLI](https://github.com/kubernetes-sigs/controller-tools/pull/27#discussion_r199003901). They later [extracted object scaffolding for other projects to reuse](https://github.com/kubernetes-sigs/controller-tools/pull/119). This proposal gives projects that use these tools together or on their own an early invitation to test significant changes.

## Motivation

Users expect the scaffold, generator, and [Kubebuilder book's marker reference](https://book.kubebuilder.io/reference/markers.html) to agree. One user followed the book and [reported that the generated CRD ignored a custom plural name](https://github.com/kubernetes-sigs/kubebuilder/issues/443). The fix went into controller-tools, and Sunil [asked for the CLI to scaffold the marker](https://github.com/kubernetes-sigs/controller-tools/pull/106#discussion_r238027921). A project that runs `controller-gen` directly relies on the same marker.

[Kubebuilder](https://github.com/kubernetes-sigs/kubebuilder/blob/030c78663a8c50a0597bf0efb431f54bb62f9941/OWNERS) and [controller-tools](https://github.com/kubernetes-sigs/controller-tools/blob/03d6c3c656fc25a54320b47998b314f44756abe9/OWNERS) once shared maintainers, so testing changes together often happened during review. Solly asked, [“Have you tested this with a KB sample project yet?”](https://github.com/kubernetes-sigs/controller-tools/pull/204#issuecomment-491972800) In another review, Sunil [found that `kubebuilder init` failed](https://github.com/kubernetes-sigs/controller-tools/pull/88) because the generated manager imported a package the CLI hadn't created. For [CRD version conversion](https://github.com/kubernetes-sigs/kubebuilder/pull/624), the projects planned the feature together. Controller-tools added markers to [choose the storage version](https://github.com/kubernetes-sigs/controller-tools/pull/215) and [stop serving a version](https://github.com/kubernetes-sigs/controller-tools/pull/403), and controller-runtime [implemented the conversion webhook handler](https://github.com/kubernetes-sigs/controller-runtime/pull/351).

Maintainers change, and each team sees different workflows. Before a feature is deprecated or removed, Kubebuilder maintainers can try the migration in an existing scaffold, controller-runtime maintainers can test the result with a running controller or webhook, and standalone users can regenerate with their own build commands. They can report what breaks while the approach is still open.

### Goals

- Give every subscribed project, including Kubebuilder, the same opportunity to give feedback while a proposal is open.
- Help controller-tools maintainers understand the impact of significant changes by asking projects to test their usual workflows and report what users would need to change.
- Keep feedback, the decision, and its reasoning in the public issue or design PR so future contributors can find them.

### Non-Goals

Giving subscribers authority to approve or block a change is outside the scope of this proposal. Controller-tools approvers decide whether to merge a change, including a new generator.

## Proposal

Any Kubernetes SIG project can opt in. Controller-tools maintainers can also invite projects whose experience would help. To subscribe, add the project's public GitHub repository and an alias from its root `OWNERS_ALIASES` file to the [subscription list](../.github/breaking-change-subscribers.yml). Remove the entry to unsubscribe. Kubebuilder and controller-runtime are the proposed first subscribers.

```yaml
- repository: kubernetes-sigs/kubebuilder
  alias: kubebuilder-admins
- repository: kubernetes-sigs/controller-runtime
  alias: controller-runtime-maintainers
```

### User Stories

- An issue author can add `:warning:` to an existing title when the discussion uncovers a breaking change.
- A maintainer can subscribe their project once. When the people in its alias change, the next invitation goes to the current members.

### Implementation Details

- **Issues.** The bot checks the title when an issue opens, is edited, or reopens. A leading `:warning:` triggers the invitation.
- **Design PRs.** The bot checks the changed files when a PR opens, reopens, or receives another commit. Adding or editing a Markdown proposal under `design/` triggers an invitation regardless of the PR title. Deletions and edits confined to `design/template.md` or `design/README.md` are skipped.
- **Mentions.** The bot reads each alias from the project's default branch and mentions each person once in a single comment. It checks for its previous comment before posting again.

### Risks and Mitigations

If a repository or alias is unavailable, the bot stops before it mentions anyone. Retry the workflow after access is restored. If the subscription entry needs a correction, trigger a new run using the corrected list. For PRs, the workflow uses the script and subscriptions from the base revision so a contributor's proposed edits cannot change who gets mentioned on that PR.

### Proof of Concept

This PR includes the [GitHub Actions workflow](../.github/workflows/notify-breaking-change.yml) and the [script that posts the invitation](../hack/notify-breaking-change.sh). Other Kubernetes projects use similar pieces. [kubectl uses Prow to relay a team mention](https://github.com/kubernetes/kubectl/issues/1891#issuecomment-6469999439), and [inference-perf reads an OWNERS alias in a workflow](https://github.com/kubernetes-sigs/inference-perf/blob/main/.github/workflows/ok-to-test-controller.yml).

## Drawbacks

Subscribers receive invitations for features their projects may never use. An issue without the prefix can also go unnoticed until someone adds it or opens a design PR.

## Alternatives

Contributors can mention maintainers directly when they know whom to ask. A maintainer-applied label could also trigger notifications, but authors would have to wait for someone to apply it. The title prefix lets authors invite feedback themselves and follows the [existing PR convention](../.github/pull_request_template.md) from the [Kubebuilder versioning guidelines](https://github.com/kubernetes-sigs/kubebuilder-release-tools/blob/master/VERSIONING.md).
