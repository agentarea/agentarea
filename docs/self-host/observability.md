---
title: Collect logs, traces and metrics
type: guide
description: "Read AgentArea's structured JSON logs, enable OpenTelemetry traces and metrics, and understand which parts of the monitoring surface do not exist yet."
prerequisites:
  - /self-host/configuration
related:
  - /self-host/troubleshooting
  - /self-host/configuration
  - /self-host/kubernetes
last_updated: 2026-10-29
---

AgentArea emits structured JSON logs on stdout from every Python service, and
optional OpenTelemetry traces and metrics, pushed over OTLP to a collector you
run. Both are real and configurable.

With telemetry on, the API and the worker export, among others:

- `http.server.request.duration` (API) — request latency by `http.request.method`,
  `http.route` (the route template) and `http.response.status_code`.
- `agentarea.authz.duration{operation}` — time spent on authorization.
- `agentarea.broker.group.lag`, `.pending`, `.oldest_pending`,
  `agentarea.broker.dlq.length`, `agentarea.broker.health` (API) — consumer-group health.
  Read from Redis only: with `AGENTAREA_BROKER=kafka` the API starts without these
  gauges and logs one warning saying so.
- `agentarea.run.transitions{status, failure_reason}`, `agentarea.run.duration{status}`.
- `gen_ai.client.operation.duration`, `gen_ai.client.token.usage`,
  `gen_ai.client.operation.time_to_first_chunk`, `agentarea.llm.in_flight` — model calls
  by provider, model spec, purpose and `error.type`.
- `agentarea.tool.calls`, `agentarea.tool.call.duration`, `agentarea.tool.in_flight`,
  `agentarea.tool.oldest_in_flight` — tool calls by `agentarea.tool.kind` (`mcp`,
  `builtin`, `openapi`, `platform`, `delegation`, `skill`), `outcome` (`ok`,
  `tool_error`, `transport_error`, `timeout`, `denied`, `held`, `cancelled`) and
  path (`worker` or `api`).
- `mcp.client.operation.duration`, `agentarea.mcp.client.era_renegotiated`.
- Temporal SDK metrics (`temporal_*`) from the worker and the API.
- `agentarea.process.uptime` — a heartbeat from every process.

Attributes never carry workspace, task, tool or instance ids; every instrument has
a fixed attribute allowlist enforced by the SDK.

## Prerequisites

<Info>
- A running deployment
- A log collector that reads container stdout — Loki, Elasticsearch, CloudWatch, or `kubectl logs` for one-off work
- For traces and metrics: an OTLP/HTTP collector endpoint
</Info>

## Steps

<Steps titleSize="h3">
  <Step title="Read the log format">
    Every Python service calls `setup_logging(enable_structured_logging=True)` at
    import time, which installs `WorkspaceContextFormatter`. Each record is one line
    of JSON.

    | Field | Always present | Meaning |
    |---|---|---|
    | `timestamp` | yes | Formatted by the standard library formatter |
    | `level` | yes | `DEBUG`, `INFO`, `WARNING`, `ERROR`, `CRITICAL` |
    | `logger` | yes | Logger name, for example `agentarea.audit` |
    | `message` | yes | The rendered message |
    | `user_id` | when a user context is bound | |
    | `workspace_id` | when a user context is bound | |
    | `trace_id` | when a valid OpenTelemetry span is current | 32 hex characters |
    | `span_id` | when a valid OpenTelemetry span is current | 16 hex characters |
    | `exception` | on `logger.exception()` or `exc_info=True` | Full traceback, newlines JSON-escaped so the record stays one physical line |
    | `stack` | when `stack_info=True` | |
    | `audit_event` | on audit records | |

    Any other keyword passed as `extra=` is merged in at the top level, so
    service-specific fields appear alongside these without further configuration.

    Two named loggers exist: `agentarea` and `agentarea.audit`. Both write to stdout
    with `propagate=False`. `agentarea.audit` is pinned to `INFO` when audit logging
    is enabled and demoted to `WARNING` when it is not.
  </Step>

  <Step title="Rely on the redaction filters, and know their scope">
    Two filters run on every handler: `SecretRedactingFilter` then
    `LogSanitizerFilter`. The first strips credentials out of messages, including
    out of cached exception text; the second removes CR and LF, which is what stops
    an attacker forging log lines by embedding newlines in user-controlled input.

    `install_log_filters()` walks every logger that exists at call time and
    normalizes the filter list on each of its handlers. This matters because handler
    filters only run for records reaching that handler — uvicorn gives
    `uvicorn.access` and `uvicorn.error` their own handlers with `propagate=False`,
    so without this pass those records would bypass both filters entirely.

    The limit: `install_log_filters()` runs once, during `setup_logging()`. Any
    library that adds a handler afterwards is unprotected until it is called again.
  </Step>

  <Step title="Watch for an intruder">
The API writes three messages worth an alert. Their text is stable.

| Message | Written when | Worth an alert |
|---|---|---|
| `http request` | A request was served | Many `status` 401 with `refused` from one `source_ip`; many 403 or 404 for one `user_id` |
| `outbound destination refused` | Somebody pointed a connection, webhook or spec at an address inside a network | Three from one `workspace_id` in ten minutes |
| `audit event` | An audit event was written; a change that fails afterwards takes the event out of the database, and the line stays | A burst of `mcp_instance.create` by one `user_id` |

They carry `user_id`, `workspace_id`, `credential_kind`, `key_id`, `source_ip`,
`user_agent` and `request_id` where known. A request's query is never logged,
only the names of its parameters. `path` names the objects a signed-in caller
asked for; a value that is itself a secret, such as a webhook's address, shows as
its placeholder. A stream's line is written when the stream ends.

`source_ip` is the last hop your proxy appended to `X-Forwarded-For`. If it is
always an address of the cluster, the load balancer in front of the proxy
replaces the client's address; set `externalTrafficPolicy: Local` or turn on the
PROXY protocol.

To shut a person out:

```bash
kubectl exec deploy/<release>-backend -- agentarea block-user <user id> --reason "why"
```

Every session, API key and token the person holds is refused from the next
request on, and so is what they write to a bot from a linked chat account. An
account they never linked is unknown to the platform: take it off the sender
list of your sources yourself. What
they started keeps going: the command lists the runs, triggers, stream sources
and connected machines they have left in each workspace, for you to stop. A stream
already open stays open until it ends. `--undo` lets the person back in; their
API keys stay off.
</Step>

<Step title="Set the log level">
    | Service | Variable | Default |
    |---|---|---|
    | Backend | `AGENTAREA_LOG_LEVEL` | `info` (chart), `info` (Compose) |
    | MCP Manager | `AGENTAREA_LOG_LEVEL` | `INFO` |
    | Worker | not configurable by environment | `DEBUG` — `main.py` calls `setup_logging(level="DEBUG")` |
    | OpenFGA | `openfga.log.level` / `openfga.log.format` | `info` / `json` |

    The worker's level is hardcoded at its call site, so a `AGENTAREA_LOG_LEVEL` set on the
    worker deployment has no effect. Worker output is verbose by design; budget log
    storage accordingly.
  </Step>

  <Step title="Ship the logs">
    Nothing to configure in AgentArea. Every service writes JSON to stdout, so the
    container runtime collects it.

    ```bash
    # All components of a release
    kubectl logs -n agentarea -l app.kubernetes.io/instance=agentarea --all-containers=true -f

    # One component
    kubectl logs -n agentarea -l app.kubernetes.io/component=backend -f

    # Compose
    docker compose -f docker-compose.yaml logs -f app agentarea-worker
    ```

    Because the format is JSON, filter on fields rather than grepping text:

    ```bash
    kubectl logs -n agentarea -l app.kubernetes.io/component=backend \
      | jq -c 'select(.workspace_id == "<workspace-uuid>" and .level == "ERROR")'
    ```
  </Step>

  <Step title="Enable traces and metrics">
    Telemetry is off by default and gated by one variable. `setup_telemetry()`
    returns immediately when `AGENTAREA_OTEL_ENABLED` is false, so the SDK is never
    installed. In the chart, one switch wires every first-party Deployment
    (backend, worker, mcp-manager, event-service):

    ```yaml
    telemetry:
      enabled: true
      otlpEndpoint: http://otel-collector.observability:4318
    ```

    That sets `AGENTAREA_OTEL_ENABLED`, `OTEL_EXPORTER_OTLP_ENDPOINT`,
    `OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf`, `OTEL_SEMCONV_STABILITY_OPT_IN=http`
    and `OTEL_RESOURCE_ATTRIBUTES` with the pod's name and namespace and
    `service.version` set to the Deployment's image tag.

    | Variable | Default | Meaning |
    |---|---|---|
    | `AGENTAREA_OTEL_ENABLED` | `false` | AgentArea's own gate. Nothing is installed unless this is true. |
    | `OTEL_EXPORTER_OTLP_ENDPOINT` | unset | Required when enabled (or both `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` and `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT`); the process refuses to start without it. |
    | `OTEL_EXPORTER_OTLP_PROTOCOL` | `http/protobuf` | Or `grpc`. |
    | `OTEL_TRACES_EXPORTER` | `otlp` | Or `none`: no spans are exported and no traces endpoint is required. The chart sets it while `telemetry.traces.enabled` is false. |
    | `OTEL_METRICS_EXPORTER` | `otlp` | `otlp`, `prometheus` (a scrape endpoint on `OTEL_EXPORTER_PROMETHEUS_HOST`:`OTEL_EXPORTER_PROMETHEUS_PORT`, default `localhost:9464`, one process per pod), or `none`. |
    | `OTEL_METRIC_EXPORT_INTERVAL` | `15000` | Push interval in milliseconds. |
    | `OTEL_SEMCONV_STABILITY_OPT_IN` | unset | The process sets `http` itself when unset. A value without `http`, or with `http/dup`, stops it at startup. |
    | `OTEL_SERVICE_NAME` | `""` | Overrides the built-in name — `agentarea-api` or `agentarea-worker`. |

    Every process identifies itself with `service.name`, `service.namespace=agentarea`,
    `service.version` (from `OTEL_RESOURCE_ATTRIBUTES` when set there, else the package
    version), `service.instance.id` (`<pod>-<pid>`, so several uvicorn
    workers in one pod never overwrite each other) and `deployment.environment.name`
    (`AGENTAREA_ENV`). Metrics are cumulative and flushed on exit.

    When enabled on the API, FastAPI, asyncpg, redis, and httpx are instrumented, so
    spans cover inbound requests, database queries, cache calls, and outbound HTTP.
    The worker additionally registers the Temporal OpenTelemetry plugin, which
    propagates context across workflow and activity boundaries — that is what makes
    a trace survive a durable execution rather than stopping at the workflow start.

    Once tracing is on, `trace_id` and `span_id` appear in the log records, so a
    trace in your collector and the logs for the same request join on those two
    fields.
  </Step>

  <Step title="Enable MCP Manager and event service telemetry">
    The two Go services read the same `AGENTAREA_OTEL_ENABLED` gate, and it turns
    on traces and metrics together. In the chart, `telemetry.enabled` and
    `telemetry.otlpEndpoint` wire them along with the API and the worker. Outside
    the chart, set the variables on each service:

    ```bash
    AGENTAREA_OTEL_ENABLED=true
    OTEL_EXPORTER_OTLP_ENDPOINT=http://otel-collector.observability:4318
    ```

    Their defaults differ from the API's and the worker's:

    | Variable | Default | Meaning |
    |---|---|---|
    | `OTEL_EXPORTER_OTLP_ENDPOINT` | required | The service refuses to start while the gate is on and a signal exported over OTLP has neither this nor its own `OTEL_EXPORTER_OTLP_{TRACES,METRICS}_ENDPOINT`. |
    | `OTEL_EXPORTER_OTLP_PROTOCOL` | `http/protobuf` | The SDK default, port 4318. Set `grpc` for a collector on 4317. The event service defaulted to `grpc` before; see [Changed defaults](/self-host/env-migration#changed-defaults). |
    | `OTEL_TRACES_EXPORTER` | `otlp` | `none` exports no spans; for a collector with no traces pipeline. |
    | `OTEL_METRICS_EXPORTER` | `otlp` | `prometheus` or `none` hand metrics to the SDK's own exporter instead. |
    | `OTEL_METRIC_EXPORT_INTERVAL` | `15000` | Push interval in milliseconds. |

    Both services export `agentarea.process.uptime`; a series that stops while
    the pod runs means the exporter is failing, not that the service is idle.

    MCP Manager:

    - `agentarea.mcp.gateway.requests{mcp.method.name, status, cold}` and
      `agentarea.mcp.gateway.request.duration` — requests through the gateway,
      cold start included. `status` is the class (`2xx`, `4xx`, `5xx`), or
      `503_starting`, `502_start_failed`, `503_start_failed`, `canceled`, or
      `aborted` when the proxied stream broke mid-copy.
    - `agentarea.mcp.gateway.in_flight` and `agentarea.mcp.gateway.oldest_in_flight`
      — requests served now, and the age of the oldest. A `GET` is a standing
      MCP stream, so it counts in flight but never ages the oldest.
    - `agentarea.mcp.cold_starts{outcome, reason, plane}` and
      `agentarea.mcp.cold_start.duration{phase, outcome, plane}`.
    - `agentarea.mcp.upstream.responses{status}` and `agentarea.mcp.idle_reaps`.
    - `agentarea.mcp.instances{state}` — instances by lifecycle state, counted
      in the database. Every replica reports the same global count, so aggregate
      it across replicas with `max`, never `sum`.
    - `http.server.request.duration` for the HTTP API, plus the Go runtime
      metrics.

    Event service: `agentarea.event.polls{transport, outcome}`,
    `agentarea.event.poll.duration{transport}`,
    `agentarea.event.items_published{transport}`, `agentarea.event.pollers{state}`,
    and the Go runtime metrics.
  </Step>

  <Step title="Use the health endpoints">
    | Service | Path | Port |
    |---|---|---|
    | Backend API | `/health`, `/livez`, `/readyz` | 8000 |
    | Worker | `/livez`, `/readyz` | 8081 (`AGENTAREA_WORKER_HEALTH_PORT`) |
    | Event service | `/livez`, `/readyz` | `eventService.port` |
    | MCP Manager | `/healthz`, `/readyz` | 80 in-cluster, 7999 under Compose |

    `/livez` answers while the process runs; `/readyz` answers 200 once every
    component has started (and, on the worker, every Temporal worker polls its
    queue). The chart probes these.

    The API response carries connection health, which is the useful part:

    ```json
    {"status":"healthy","service":"agentarea-api","version":"0.1.0","connections":{},"timestamp":"..."}
    ```

    The chart's liveness and readiness probes for the backend, frontend, and event
    service are configurable under `<service>.livenessProbe` and
    `<service>.readinessProbe`. RustFS is the exception: its probes are TCP, because
    the `rustfs` image returns 403 on its health path.
  </Step>

  <Step title="Watch workflow execution in Temporal">
    Task execution is Temporal workflows, so Temporal's own history — retries,
    failures, per-activity detail — is the real execution view.

    Neither the chart nor Compose ships a Temporal UI. Reach the server yourself.
    Under Kubernetes, forward the Temporal frontend:

    ```bash
    kubectl port-forward -n agentarea svc/agentarea-temporal 7233:7233
    ```

    Under Compose, `temporal` already publishes 7233 on the host, so skip the
    forward. Either way, query it with the `temporal` CLI:

    ```bash
    temporal workflow list --address localhost:7233 --namespace default
    temporal workflow describe --address localhost:7233 --namespace default \
      --workflow-id "$WORKFLOW_ID"
    ```

    Without a local CLI, the dev Compose file's `temporal-admin-tools` container
    carries one:

    ```bash
    docker compose -f docker-compose.dev.yaml exec temporal-admin-tools \
      temporal workflow list --address temporal:7233 --namespace default
    ```

    The namespace is `global.temporal.namespace` in the chart and
    `TEMPORAL_NAMESPACE` under Compose; both default to `default`.

    If you want the graphical history, run the UI against the same address for as
    long as you need it:

    ```bash
    docker run --rm -p 8080:8080 \
      -e TEMPORAL_ADDRESS=host.docker.internal:7233 \
      temporalio/ui:2.39.0
    ```

    On Linux, `host.docker.internal` does not resolve — add
    `--add-host=host.docker.internal:host-gateway`.
  </Step>

  <Step title="What does not exist">
    State this plainly before building on it:

    - **No Prometheus endpoint by default.** Every service pushes OTLP; `OTEL_METRICS_EXPORTER=prometheus` serves `/metrics` for scraping instead.
    - **No bundled Grafana, Prometheus, Alertmanager, or Jaeger.** The chart deploys none of these and has no `monitoring.enabled` switch that does.
    - **No shipped dashboards or alert rules.**

    Third-party components in the stack do expose metrics on their own ports:
    OpenFGA on `openfga.service.metricsPort` (2112). Those are genuine and
    scrapeable.
  </Step>
</Steps>

## Verify

Confirm the logs are structured, not plain text. A line that does not parse as
JSON means `setup_logging` did not run or something reconfigured logging after
it:

```bash
kubectl logs -n agentarea -l app.kubernetes.io/component=backend --tail=1 | jq .
```

Confirm the workspace context is present on request-scoped records:

```bash
kubectl logs -n agentarea -l app.kubernetes.io/component=backend \
  | jq -c 'select(.workspace_id != null) | {level, logger, workspace_id}' | head
```

Confirm telemetry initialized. `setup_telemetry` logs once when it succeeds:

```bash
kubectl logs -n agentarea -l app.kubernetes.io/component=backend | grep "OpenTelemetry enabled"
```

```text
OpenTelemetry enabled for agentarea-api (metrics exporter: otlp)
```

Absence of that line with `AGENTAREA_OTEL_ENABLED=true` means the variable did not reach
the process. Then send a request and confirm `trace_id` appears in the logs and
the matching trace arrives in your collector.

Confirm health:

```bash
kubectl port-forward -n agentarea svc/agentarea-backend 8000:8000 &
curl -s http://localhost:8000/health | jq .
```

## Troubleshooting

<AccordionGroup>
  <Accordion title="Logs are plain text instead of JSON">
    Something called `logging.basicConfig` after `setup_logging` . Use
    `setup_logging` from `agentarea_common.logging` ; it is the only supported
    entry point, and `basicConfig` replaces the handler that carries the
    formatter and the filters.
  </Accordion>
  <Accordion title="Uvicorn access logs appear without redaction or with the workspace fields missing">
    `install_log_filters()` runs during `setup_logging()` . A handler added
    after that point is not covered. Call it again after whatever added the
    handler.
  </Accordion>
  <Accordion title="`AGENTAREA_OTEL_ENABLED=true` and no spans arrive">
    Check the startup line first — if `OpenTelemetry enabled` is absent,
    the process never got the variable. If it is present, the exporter is
    failing: the endpoint comes from `OTEL_EXPORTER_OTLP_ENDPOINT` , which the
    SDK reads directly, and a mismatch between `OTEL_EXPORTER_OTLP_PROTOCOL` and
    your collector's port is the usual cause — 4317 for gRPC, 4318 for
    `http/protobuf` . The API and the worker default to gRPC; the MCP Manager
    and the event service default to `http/protobuf` .
  </Accordion>
  <Accordion title="Traces stop at the workflow boundary">
    The worker does not have `AGENTAREA_OTEL_ENABLED` set. Context propagation across
    activities comes from the Temporal plugin, which is only registered on the
    worker.
  </Accordion>
  <Accordion title="Worker logs are overwhelming">
    The worker hardcodes `DEBUG` at its `setup_logging` call. `AGENTAREA_LOG_LEVEL` on the
    deployment does not change it. Filter at the collector.
  </Accordion>
</AccordionGroup>

## Related

<Columns cols={2}>
  <Card title="Configuration" icon="server" href="/self-host/configuration">
    Every environment variable each AgentArea service reads, and the Helm value
    that sets it
  </Card>
  <Card title="Troubleshoot a self-hosted deployment" icon="server" href="/self-host/troubleshooting">
    Diagnose a deployment that will not start
  </Card>
  <Card title="Deploy on Kubernetes with Helm" icon="server" href="/self-host/kubernetes">
    Install the agentarea Helm chart, decide which bundled dependencies to keep
  </Card>
</Columns>
