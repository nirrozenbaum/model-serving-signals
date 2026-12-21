# End-to-end tests

Tests that verify the exporter against one inference engine and one profile. By default the engine is a CPU-only simulator, so no GPU is needed and the tests run in presubmit CI. The same test runs against a real engine by pointing it at another manifest.

## What is tested

The test sends inference requests, then checks that every contract metric the
exporter emits exactly matches the native metric it maps from, series by series:

```
engine /metrics (native) --scrape--> profile mapping --> exporter /metrics (contract)
```

## Setup

The test deploys the manifest in `E2E_MANIFEST_PATH`: a single Deployment that runs the model server with the exporter as a `metrics-exporter` sidecar. The test overrides the sidecar's image with `E2E_IMAGE`, and reads the profile and the metrics ports from the sidecar's `--profile`, `--engine-metrics-port` and `--exporter-metrics-port` arguments.

The default manifest, [`mocker-deployment.yaml`](../testdata/mocker-deployment.yaml), is a template the test fills for the profile in `E2E_PROFILE`:

| Container | Role | Port |
| --- | --- | --- |
| `frontend` | Dynamo OpenAI-compatible frontend (inference) | 8000 |
| `engine` | [Dynamo mocker](https://docs.nvidia.com/dynamo/knowledge-base/concepts/simulation/kubernetes-mocker), emits engine-native metrics per `--engine-type` | 8081 |
| `metrics-exporter` | exporter under test | 9464 |

The image is a pinned `dynamo-planner-nightly` tag, because no stable release
includes [ai-dynamo/dynamo#17200](https://github.com/ai-dynamo/dynamo/pull/17200)
yet. That PR aligns the mocker's metrics with the real engines.

## Running

```sh
make test-e2e
```

Requires `docker`, `kind`, `kubectl`, `go`, and network access (Dynamo image,
Hugging Face tokenizer). `hack/test-e2e.sh` builds the exporter image and loads
it into the active kind cluster, or into a new one when there is no active kube
context; a cluster it creates is deleted at the end. The Go test creates the
`E2E_NS` namespace, deploys the manifest, reaches the pod's ports through the
API server's port-forward, and deletes the namespace.

Each run tests a single profile. To test another one:

```sh
E2E_PROFILE=sglang make test-e2e
```

| Variable | Default | Purpose |
| --- | --- | --- |
| `E2E_PROFILE` | `vllm` | catalog profile to test: `catalog/profiles/<name>.yaml` |
| `E2E_MANIFEST_PATH` | `test/testdata/mocker-deployment.yaml` | Deployment of the model server and the exporter sidecar |
| `E2E_IMAGE` | `model-serving-signals/exporter:dev` | exporter image under test |
| `E2E_USE_KIND` | `true` | build the exporter image and load it into kind |
| `E2E_KEEP_CLUSTER` | unset | keep a kind cluster the run created |
| `E2E_NS` | `mss-e2e` | namespace to create; must not exist, deleted at the end |
| `E2E_INFERENCE_PORT` | `8000` | port of the OpenAI-compatible inference endpoint |

## Running against a real engine

Set the manifest to a real engine's Deployment, and the profile to the one it runs the exporter with. For example, on a GPU cluster in the active kube context:

```sh
E2E_PROFILE=vllm \
  E2E_MANIFEST_PATH=examples/vllm/deployment.yaml \
  E2E_USE_KIND=false \
  E2E_IMAGE=us-central1-docker.pkg.dev/k8s-staging-images/model-serving-signals/metrics-exporter:main \
  make test-e2e
```

With `E2E_USE_KIND=false` nothing is built or loaded: `E2E_IMAGE` must be an image the cluster can pull. This is a manual check; it is not a Prow job or a required PR check.

## Adding an engine

1. Add `catalog/profiles/<engine>.yaml`.
2. Map it to the mocker's `--engine-type` in `mockerEngineTypes` in
   `utils.go`.
3. Run `E2E_PROFILE=<engine> make test-e2e`, and add that run to CI.
4. For a real GPU example, add it under `examples/<engine>/` and verify it with `E2E_MANIFEST_PATH=examples/<engine>/deployment.yaml`.
