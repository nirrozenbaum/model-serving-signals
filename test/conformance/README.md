# Conformance tests

Tests that verify an implementation is conformant with a contract of this project. Each contract has its own suite.

## Model server

The suite in [`modelserver`](modelserver) verifies that a model-server Pod is conformant with the
[model-server contract](../../site-src/overview/contract/index.md).

The unit under test is the Pod. The suite only knows the Pod's inference endpoint and metrics endpoint, so a
Pod made of an engine plus the metrics exporter and an engine that emits the contract natively are tested the
same way:

```
suite --inference requests--> Pod
suite <--contract metrics---- Pod
```

The suite drives a known load and checks that the contract signals describe it. It counts the requests it
sends, so the Pod must serve no other traffic while the suite runs.

### What is tested

| Test | Requirement |
| --- | --- |
| `MetricsEndpoint` | The metrics endpoint answers with a valid Prometheus text exposition. |
| `RequestDuration` | `gen_ai.server.request.duration` records one observation per request, in seconds. |
| `TimeToFirstToken` | `gen_ai.server.time_to_first_token` records one observation per successful response, in seconds. |
| `TimePerOutputToken` | `gen_ai.server.time_per_output_token` records one observation per successful response, in seconds. |
| `RequestRunning` | `gen_ai.server.request.running` is 0 while the Pod is idle, rises while requests are in flight, and never exceeds their number. |
| `RequestQueued` | `gen_ai.server.request.queued` is 0 while the Pod is idle, and never exceeds the number of requests in flight. |
| `RequestsInFlight` | `gen_ai.server.request.queued` and `gen_ai.server.request.running` together never exceed the number of requests in flight, so no request is counted in both. |
| `KVCacheUtilization` | `gen_ai.server.kv_cache.utilization` stays within 0 and 1, idle and under load. |

Every test of a signal also checks that the signal is exposed under its Prometheus name with the type the
contract defines, and that histograms have consistent buckets.

A model server is conformant when every test passes. A run that skips tests is reported as `partial`.

### Running against your Pod

Deploy the Pod, then point the suite at it. The suite reaches the Pod's ports through the API server's
port-forward, using the current kubeconfig context:

```sh
go test -count=1 -v -run '^TestConformance$' ./test/conformance/modelserver \
  -args --pod=<pod> --model=<served model name>
```

| Flag | Default | Purpose |
| --- | --- | --- |
| `--pod` | required | name of the Pod under test |
| `--model` | required | name of the model the Pod serves |
| `--namespace` | `default` | namespace of the Pod |
| `--inference-port` | `8000` | port of the OpenAI-compatible inference endpoint |
| `--metrics-port` | `9464` | port of the contract metrics endpoint |
| `--metrics-path` | `/metrics` | HTTP path of the contract metrics endpoint |
| `--run-test` | unset | run a single test |
| `--skip-tests` | unset | comma-separated tests to skip |
| `--report-output` | unset | file where to write the conformance report |
| `--organization`, `--project`, `--url`, `--version` | unset | the implementation the report describes; required with `--report-output` |
| `--contact` | unset | comma-separated contacts of the maintainers, for the report |

The suite is also a Go package: import `sigs.k8s.io/model-serving-signals/test/conformance/modelserver` and
call `RunConformance` from a test of your own.

### Running against the Dynamo mocker

```sh
make test-conformance
```

Requires `docker`, `kind`, `kubectl`, `go`, and network access. `hack/test-conformance.sh` creates a dedicated
kind cluster, deploys [`examples/mocker`](../../examples/mocker) with the exporter built from this checkout,
runs the suite against the Pod, and deletes the cluster. Set `CONFORMANCE_KEEP_CLUSTER=true` to keep it.

### Adding a test

Add a file to [`modelserver/tests`](modelserver/tests) that defines a `suite.ConformanceTest` and appends it to
`ConformanceTests` from an `init` function. The helpers in [`modelserver/suite`](modelserver/suite) scrape the
metrics endpoint, read contract signals from a scrape, and keep requests in flight.
