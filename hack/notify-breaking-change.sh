#!/usr/bin/env bash

# Copyright The Kubernetes Authors.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

set -euo pipefail

repo_api="repos/$GITHUB_REPOSITORY"
number=$(jq -er '.pull_request.number // .issue.number | numbers' "$GITHUB_EVENT_PATH")
if [[ $GITHUB_EVENT_NAME == pull_request_target ]]; then
  design_files=$(gh api --paginate "$repo_api/pulls/$number/files?per_page=100" --jq '
    .[] | select(.status != "removed") | .filename
    | select(startswith("design/") and endswith(".md"))
    | select(. != "design/template.md" and . != "design/README.md")
  ')
  [[ -n $design_files ]] || exit 0
  invitation="A controller-tools design proposal is open for review."
else
  # The workflow has already checked the issue title for the warning prefix.
  invitation="A breaking change is under discussion."
fi

comments="$repo_api/issues/$number/comments"
marker='<!-- controller-tools:breaking-change-notification -->'
previous=$(gh api --paginate "$comments?per_page=100" | jq -r --arg marker "$marker" '
  .[] | select(.user.login == "github-actions[bot]" and (.body | startswith($marker))) | .id
')
[[ -z $previous ]] || exit 0

# Read each group from the subscribing project's default branch.
group_members() {
  local repository=$1 alias_name=$2
  gh api -H 'Accept: application/vnd.github.raw+json' "repos/$repository/contents/OWNERS_ALIASES" |
    yq -o=json '.' - |
    jq -r --arg alias "$alias_name" '
      .aliases[$alias]
      | if type == "array" and all(.[]; type == "string" and test("^[A-Za-z0-9][A-Za-z0-9-]*\\z"))
        then .[]
        else error("Missing or invalid OWNERS_ALIASES group: \($alias)")
        end
    '
}

subscriptions=$(yq -o=json '.' .github/breaking-change-subscribers.yml | jq -c '
  if . == null then empty
  elif type == "array" then .[]
  else error("Expected a list of subscriptions")
  end
')
[[ -n $subscriptions ]] || exit 0

members=""
while IFS= read -r entry; do
  repository=$(jq -er '.repository | strings' <<< "$entry")
  alias_name=$(jq -er '.alias | strings | select(length > 0)' <<< "$entry")
  if [[ ! $repository =~ ^[a-zA-Z0-9_-]+/[a-zA-Z0-9_-][a-zA-Z0-9_.-]*$ ]]; then
    echo "Invalid subscription repository: $repository" >&2
    exit 1
  fi
  group=$(group_members "$repository" "$alias_name")
  members+="$group"$'\n'
done <<< "$subscriptions"

# Mention each user once, even when two groups use different capitalization.
mentions=$(printf '%s' "$members" | awk 'NF && !seen[tolower($0)]++ {print "@" $0}' | paste -sd ' ' -)
[[ -n $mentions ]] || exit 0

body="$marker
$invitation $mentions

Your project subscribed to these discussions. Please share which workflows the proposal would affect and any changes your users would need to make."
gh api "$comments" -f "body=$body" --silent
