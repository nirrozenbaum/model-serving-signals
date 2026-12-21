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

# Runs the model-server conformance tests against the Dynamo mocker example:
# creates a fresh kind cluster, deploys examples/mocker with the exporter built
# from this checkout, and points the suite at the Pod.
# The cluster is deleted on exit unless CONFORMANCE_KEEP_CLUSTER=true.

set -o errexit
set -o nounset
set -o pipefail

REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "${REPO_ROOT}"

KIND_CLUSTER_NAME="model-serving-signals-conformance"
EXPORTER_IMAGE="model-serving-signals/exporter:dev"
MANIFEST="${REPO_ROOT}/examples/mocker/vllm-mocker.yaml"
DEPLOYMENT="vllm-mocker"
MODEL="Qwen/Qwen3-0.6B"
# The first rollout pulls the Dynamo image and downloads the tokenizer.
READY_TIMEOUT="15m"

# A kubeconfig of its own, so the run never touches the user's current context.
KUBECONFIG="$(mktemp)"
export KUBECONFIG
rendered="$(mktemp)"

log() { echo "[conformance] $*"; }

cleanup() {
  local code=$?
  set +o errexit
  if [[ "${CONFORMANCE_KEEP_CLUSTER:-}" == "true" ]]; then
    log "keeping kind cluster ${KIND_CLUSTER_NAME}; its kubeconfig is ${KUBECONFIG}"
  else
    log "deleting kind cluster ${KIND_CLUSTER_NAME}"
    kind delete cluster --name "${KIND_CLUSTER_NAME}" >/dev/null 2>&1 || true
    rm -f "${KUBECONFIG}"
  fi
  rm -f "${rendered}"
  exit "${code}"
}
trap cleanup EXIT

for bin in kind kubectl go docker; do
  command -v "${bin}" >/dev/null 2>&1 || { log "required tool not found: ${bin}"; exit 1; }
done

log "creating kind cluster ${KIND_CLUSTER_NAME}"
kind delete cluster --name "${KIND_CLUSTER_NAME}" >/dev/null 2>&1 || true
kind create cluster --name "${KIND_CLUSTER_NAME}" --wait 120s

log "building and loading exporter image ${EXPORTER_IMAGE}"
# Set IMAGE on the command line: CI (e.g. Prow) exports its own IMAGE.
make image-load KIND_CLUSTER_NAME="${KIND_CLUSTER_NAME}" IMAGE="${EXPORTER_IMAGE}"

log "deploying the mocker example with exporter image ${EXPORTER_IMAGE}"
sed "s|image: us-central1-docker.pkg.dev/k8s-staging-images/model-serving-signals/metrics-exporter:main|image: ${EXPORTER_IMAGE}|" \
  "${MANIFEST}" > "${rendered}"
if ! grep -Fq "image: ${EXPORTER_IMAGE}" "${rendered}"; then
  log "exporter image was not substituted into ${MANIFEST}"
  exit 1
fi
kubectl apply -f "${rendered}"

log "waiting for deployment ${DEPLOYMENT} to become ready"
kubectl rollout status "deployment/${DEPLOYMENT}" --timeout="${READY_TIMEOUT}"

POD_NAME="$(kubectl get pods -l "app=${DEPLOYMENT}" -o jsonpath='{.items[0].metadata.name}')"
if [[ -z "${POD_NAME}" ]]; then
  log "no pod found for deployment ${DEPLOYMENT}"
  exit 1
fi

log "running the conformance tests against pod ${POD_NAME}"
go test -count=1 -v -timeout 30m -run '^TestConformance$' ./test/conformance/modelserver \
  -args --pod="${POD_NAME}" --model="${MODEL}"
