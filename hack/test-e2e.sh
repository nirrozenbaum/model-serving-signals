#!/bin/bash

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

# Prepares the cluster and runs the Go e2e test, which deploys the manifest in
# E2E_MANIFEST_PATH and checks the exporter against the profile in E2E_PROFILE.
#
# With E2E_USE_KIND=true the exporter image is built and loaded into the active
# kind cluster, or into a new one when there is no active kube context. A cluster
# created here is deleted on exit unless E2E_KEEP_CLUSTER=true.
# Otherwise the test runs against the active kube context as is; loading the
# image into that cluster is the caller's responsibility.

set -o errexit
set -o nounset
set -o pipefail

REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "${REPO_ROOT}"

: "${E2E_PROFILE:?must be set; run make test-e2e}"
: "${E2E_MANIFEST_PATH:?must be set; run make test-e2e}"
: "${E2E_IMAGE:?must be set; run make test-e2e}"

KIND_CLUSTER_NAME="model-serving-signals-e2e"

# go test runs in the package directory, so pass the manifest as an absolute path.
[[ "${E2E_MANIFEST_PATH}" == /* ]] || E2E_MANIFEST_PATH="${REPO_ROOT}/${E2E_MANIFEST_PATH}"

created_cluster=false
log() { echo "[e2e] $*"; }

cleanup() {
  local code=$?
  if [[ "${created_cluster}" == "true" && "${E2E_KEEP_CLUSTER:-}" != "true" ]]; then
    log "deleting kind cluster ${KIND_CLUSTER_NAME}"
    kind delete cluster --name "${KIND_CLUSTER_NAME}" >/dev/null 2>&1 || true
  fi
  exit "${code}"
}
trap cleanup EXIT

require() {
  for bin in "$@"; do
    command -v "${bin}" >/dev/null 2>&1 || { log "required tool not found: ${bin}"; exit 1; }
  done
}

if [[ "${E2E_USE_KIND:-true}" == "true" ]]; then
  require kind kubectl go docker
  if current_context=$(kubectl config current-context 2>/dev/null); then
    if [[ "${current_context}" != kind-* ]]; then
      log "the active kube context ${current_context} is not a kind cluster; switch context or set E2E_USE_KIND=false"
      exit 1
    fi
    KIND_CLUSTER_NAME="${current_context#kind-}"
    log "using the active kind cluster ${KIND_CLUSTER_NAME}"
  else
    log "no active kube context; creating kind cluster ${KIND_CLUSTER_NAME}"
    kind create cluster --name "${KIND_CLUSTER_NAME}" --wait 120s
    created_cluster=true
  fi

  log "building and loading exporter image ${E2E_IMAGE}"
  # Set IMAGE on the command line: CI (e.g. Prow) exports its own IMAGE.
  make image-load KIND_CLUSTER_NAME="${KIND_CLUSTER_NAME}" IMAGE="${E2E_IMAGE}"

  # The image import can briefly stall the API server.
  kubectl wait --for=condition=Ready nodes --all --timeout=120s
else
  require kubectl go
  if ! kubectl config current-context >/dev/null 2>&1; then
    log "no active kube context"
    exit 1
  fi
fi

log "running Go e2e tests for profile ${E2E_PROFILE} in context $(kubectl config current-context)"
export E2E_PROFILE E2E_MANIFEST_PATH E2E_IMAGE
go test -count=1 -v -timeout 45m ./test/e2e/...
