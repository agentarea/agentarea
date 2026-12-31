{{/*
Expand the name of the chart.
*/}}
{{- define "agentarea.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "agentarea.timeToSeconds" -}}
{{- $v := . -}}
{{- if kindIs "int" $v -}}
{{ $v }}
{{- else if kindIs "string" $v -}}
{{- regexFind "[0-9]+" $v -}}
{{- else -}}
0
{{- end -}}
{{- end }}

{{/*
Create a default fully qualified app name.
We truncate at 63 chars because some Kubernetes name fields are limited to this (by the DNS naming spec).
If release name contains chart name it will be used as a full name.
*/}}
{{- define "agentarea.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- end }}
{{- end }}

{{/* AGENTAREA_MCP_OAUTH_APPS for backend and worker, from global.mcpOAuthApps.existingSecret. */}}
{{- define "agentarea.mcpOAuthApps.env" -}}
- name: AGENTAREA_MCP_OAUTH_APPS
  valueFrom:
    secretKeyRef:
      name: {{ .Values.global.mcpOAuthApps.existingSecret | quote }}
      key: {{ .Values.global.mcpOAuthApps.existingSecretKey | default "mcp-oauth-apps" | quote }}
{{- end -}}

{{/* Dedicated secret name for worker-to-manager sandbox cleanup authentication. */}}
{{- define "agentarea.sandboxCleanupSecretName" -}}
{{- required "global.runtimeCredentials.existingSecret is required" .Values.global.runtimeCredentials.existingSecret -}}
{{- end -}}

{{/* Read-only bearer for backend-to-manager sandbox inventory. */}}
{{- define "agentarea.sandboxInspectionSecretName" -}}
{{- required "global.runtimeCredentials.existingSecret is required" .Values.global.runtimeCredentials.existingSecret -}}
{{- end -}}

{{/* Key that signs task-scoped tokens for live-workspace and artifact operations. */}}
{{- define "agentarea.sandboxFileSecretName" -}}
{{- required "global.runtimeCredentials.existingSecret is required" .Values.global.runtimeCredentials.existingSecret -}}
{{- end -}}

{{/* Dedicated bearer for Python-to-manager MCP demand traffic. */}}
{{- define "agentarea.mcpGatewaySecretName" -}}
{{- required "global.runtimeCredentials.existingSecret is required" .Values.global.runtimeCredentials.existingSecret -}}
{{- end -}}

{{- define "agentarea.sandboxCleanupSecretKey" -}}
{{- required "global.runtimeCredentials.keys.sandboxCleanup is required" .Values.global.runtimeCredentials.keys.sandboxCleanup -}}
{{- end -}}
{{- define "agentarea.sandboxInspectionSecretKey" -}}
{{- required "global.runtimeCredentials.keys.sandboxInspection is required" .Values.global.runtimeCredentials.keys.sandboxInspection -}}
{{- end -}}
{{- define "agentarea.sandboxFileSecretKey" -}}
{{- required "global.runtimeCredentials.keys.sandboxFile is required" .Values.global.runtimeCredentials.keys.sandboxFile -}}
{{- end -}}
{{- define "agentarea.mcpGatewaySecretKey" -}}
{{- required "global.runtimeCredentials.keys.mcpGateway is required" .Values.global.runtimeCredentials.keys.mcpGateway -}}
{{- end -}}
{{/* Bearer one control-plane pod sends another when it forwards a request
     for a workspace machine whose socket that pod holds (ADR-0075). */}}
{{- define "agentarea.mcpTunnelSecretKey" -}}
{{- required "global.runtimeCredentials.keys.mcpTunnel is required" .Values.global.runtimeCredentials.keys.mcpTunnel -}}
{{- end -}}

{{/*
Provider-neutral sandbox runtime configuration of the sandbox control plane and
the sandbox queue, both in mcp-manager. Credentials are referenced from Secrets
and never rendered into values-backed ConfigMaps.
*/}}
{{- define "agentarea.sandboxRuntime.envs" -}}
{{- $runtime := .Values.sandboxRuntime -}}
{{- $knownProviders := list "" "kubernetes" "docker" "agentarea" "opensandbox" "e2b" "cube" -}}
{{- if not (has $runtime.provider $knownProviders) -}}
{{- fail (printf "sandboxRuntime.provider=%q is unsupported" $runtime.provider) -}}
{{- end -}}
{{- if not (hasKey $runtime "allowInternet") -}}
{{- fail "sandboxRuntime.allowInternet is required; sandbox egress has no implicit default" -}}
{{- end -}}
{{- if and (or (eq $runtime.provider "opensandbox") (eq $runtime.provider "e2b") (eq $runtime.provider "cube")) (empty $runtime.manifest) -}}
{{- fail "an external sandboxRuntime.provider requires sandboxRuntime.manifest" -}}
{{- end -}}
{{- if $runtime.provider }}
- name: AGENTAREA_SANDBOX_PROVIDER
  value: {{ $runtime.provider | quote }}
{{- end }}
{{- if $runtime.region }}
- name: AGENTAREA_SANDBOX_REGION
  value: {{ $runtime.region | quote }}
{{- end }}
- name: AGENTAREA_SANDBOX_IDLE_TTL
  value: {{ $runtime.idleTTL | quote }}
- name: AGENTAREA_SANDBOX_LEASE_TTL
  value: {{ $runtime.leaseTTL | quote }}
- name: AGENTAREA_SANDBOX_SAVE_GRACE
  value: {{ required "sandboxRuntime.saveGrace is required; a sandbox needs time to save its files before the provider deletes it" $runtime.saveGrace | quote }}
- name: AGENTAREA_SANDBOX_FOLLOWUP_GRACE
  value: {{ required "sandboxRuntime.followUpGrace is required" $runtime.followUpGrace | quote }}
- name: AGENTAREA_SANDBOX_PAUSE_TTL
  value: {{ required "sandboxRuntime.pauseTTL is required; \"0s\" deletes a sandbox when its lease ends" $runtime.pauseTTL | quote }}
- name: AGENTAREA_SANDBOX_PROVISION_TIMEOUT
  value: {{ required "sandboxRuntime.provisioningTimeout is required; ambiguous creates must have a bounded reconciliation window" $runtime.provisioningTimeout | quote }}
- name: AGENTAREA_SANDBOX_SESSION_TTL
  value: {{ $runtime.sessionRecordTTL | quote }}
- name: AGENTAREA_SANDBOX_MAX_EXEC_SECONDS
  value: {{ required "sandboxRuntime.maxExecutionTimeoutSeconds is required; execution admission has no application default" $runtime.maxExecutionTimeoutSeconds | quote }}
- name: AGENTAREA_SANDBOX_EXEC_SECONDS
  value: {{ required "sandboxRuntime.defaultExecutionTimeoutSeconds is required; execution admission has no application default" $runtime.defaultExecutionTimeoutSeconds | quote }}
- name: AGENTAREA_SANDBOX_QUEUE_TIMEOUT
  value: {{ required "sandboxRuntime.executionQueueTimeout is required; queued work needs a server-owned expiry" $runtime.executionQueueTimeout | quote }}
- name: AGENTAREA_SANDBOX_COMPLETION_GRACE
  value: {{ required "sandboxRuntime.executionCompletionGrace is required; post-command completion needs a bounded deadline" $runtime.executionCompletionGrace | quote }}
- name: AGENTAREA_SANDBOX_CPU
  value: {{ $runtime.resources.cpu | quote }}
- name: AGENTAREA_SANDBOX_MEMORY
  value: {{ $runtime.resources.memory | quote }}
{{- with $runtime.resources.cpuRequest }}
- name: AGENTAREA_SANDBOX_CPU_REQUEST
  value: {{ . | quote }}
{{- end }}
{{- with $runtime.resources.memoryRequest }}
- name: AGENTAREA_SANDBOX_MEMORY_REQUEST
  value: {{ . | quote }}
{{- end }}
{{- with $runtime.resources.storageLimit }}
- name: AGENTAREA_SANDBOX_DISK_LIMIT
  value: {{ . | quote }}
{{- end }}
{{- with $runtime.resources.storageRequest }}
- name: AGENTAREA_SANDBOX_DISK_REQUEST
  value: {{ . | quote }}
{{- end }}
- name: AGENTAREA_SANDBOX_ALLOW_INTERNET
  value: {{ $runtime.allowInternet | quote }}
{{- if not (empty $runtime.manifest) }}
- name: AGENTAREA_SANDBOX_MANIFEST_JSON
  value: {{ $runtime.manifest | toJson | quote }}
{{- end }}
{{- if eq $runtime.provider "opensandbox" }}
{{- $openSandboxIsolation := required "sandboxRuntime.opensandbox.isolation is required" $runtime.opensandbox.isolation -}}
{{- if not (has $openSandboxIsolation (list "gvisor" "container-dev")) -}}
{{- fail "sandboxRuntime.opensandbox.isolation currently supports only gvisor or container-dev; kata/firecracker require verifiable provider attestation" -}}
{{- end -}}
{{- $openSandboxRuntimeIdentity := "" -}}
{{- if eq $openSandboxIsolation "gvisor" -}}
{{- $openSandboxRuntimeIdentity = required "sandboxRuntime.opensandbox.runtimeIdentity is required for gvisor" $runtime.opensandbox.runtimeIdentity -}}
{{- end -}}
{{- if and (eq $openSandboxIsolation "container-dev") (not $runtime.opensandbox.allowWeakIsolationForDevelopment) -}}
{{- fail "sandboxRuntime.opensandbox.isolation=container-dev requires allowWeakIsolationForDevelopment=true" -}}
{{- end }}
{{- $egressMode := required "sandboxRuntime.opensandbox.egressMode is required" $runtime.opensandbox.egressMode -}}
{{- if and (eq $openSandboxIsolation "gvisor") (ne $egressMode "host-public") -}}
{{- fail "sandboxRuntime.opensandbox.isolation=gvisor requires egressMode=host-public because OpenSandbox networkPolicy is incompatible with gVisor" -}}
{{- end }}
{{- if and (eq $openSandboxIsolation "container-dev") (ne $egressMode "provider") -}}
{{- fail "sandboxRuntime.opensandbox.isolation=container-dev requires egressMode=provider" -}}
{{- end }}
{{- if and (eq $egressMode "host-public") (not $runtime.allowInternet) -}}
{{- fail "sandboxRuntime.opensandbox.egressMode=host-public requires sandboxRuntime.allowInternet=true; use provider mode for deny-by-default policy" -}}
{{- end }}
{{- if not $runtime.opensandbox.image -}}
{{- fail "sandboxRuntime.opensandbox.image is required" -}}
{{- end }}
{{- if and (eq $openSandboxIsolation "gvisor") (not (contains "@sha256:" $runtime.opensandbox.image)) -}}
{{- fail "sandboxRuntime.opensandbox.image must use an immutable sha256 digest for gvisor" -}}
{{- end }}
{{- if and (not $runtime.opensandbox.allowInsecure) (or (not $runtime.opensandbox.apiKeySecretRef.name) (not $runtime.opensandbox.apiKeySecretRef.key)) -}}
{{- fail "sandboxRuntime.opensandbox.apiKeySecretRef name and key are required unless allowInsecure=true" -}}
{{- end }}
{{- if and (not $runtime.opensandbox.secureAccess) (not $runtime.opensandbox.useServerProxy) -}}
{{- fail "sandboxRuntime.opensandbox.secureAccess=false requires useServerProxy=true" -}}
{{- end }}
- name: AGENTAREA_SANDBOX_OSB_URL
  value: {{ required "sandboxRuntime.opensandbox.url is required" $runtime.opensandbox.url | quote }}
- name: AGENTAREA_SANDBOX_OSB_INSECURE
  value: {{ $runtime.opensandbox.allowInsecure | quote }}
- name: AGENTAREA_SANDBOX_OSB_SECURE_ACCESS
  value: {{ $runtime.opensandbox.secureAccess | quote }}
- name: AGENTAREA_SANDBOX_OSB_ISOLATION
  value: {{ $openSandboxIsolation | quote }}
{{- if $openSandboxRuntimeIdentity }}
- name: AGENTAREA_SANDBOX_OSB_IDENTITY
  value: {{ $openSandboxRuntimeIdentity | quote }}
{{- end }}
- name: AGENTAREA_SANDBOX_OSB_EGRESS
  value: {{ $egressMode | quote }}
- name: AGENTAREA_SANDBOX_OSB_WEAK_ISOLATION
  value: {{ $runtime.opensandbox.allowWeakIsolationForDevelopment | quote }}
- name: AGENTAREA_SANDBOX_OSB_SERVER_PROXY
  value: {{ $runtime.opensandbox.useServerProxy | quote }}
- name: AGENTAREA_SANDBOX_OSB_AUTH_HEADER
  value: {{ $runtime.opensandbox.authHeader | quote }}
- name: AGENTAREA_SANDBOX_OSB_IMAGE
  value: {{ $runtime.opensandbox.image | quote }}
{{- if $runtime.opensandbox.entrypoint }}
- name: AGENTAREA_SANDBOX_OSB_ENTRYPOINT
  value: {{ $runtime.opensandbox.entrypoint | toJson | quote }}
{{- end }}
{{- with $runtime.opensandbox.env }}
- name: AGENTAREA_SANDBOX_OSB_ENV
  value: {{ . | toJson | quote }}
{{- end }}
{{- with $runtime.opensandbox.apiKeySecretRef }}
{{- if and .name .key }}
- name: AGENTAREA_SANDBOX_OSB_API_KEY
  valueFrom:
    secretKeyRef:
      name: {{ .name | quote }}
      key: {{ .key | quote }}
{{- end }}
{{- end }}
{{- end }}
{{- if eq $runtime.provider "e2b" }}
{{- if not $runtime.e2b.template -}}
{{- fail "sandboxRuntime.e2b.template is required" -}}
{{- end }}
{{- if or (not $runtime.e2b.apiKeySecretRef.name) (not $runtime.e2b.apiKeySecretRef.key) -}}
{{- fail "sandboxRuntime.e2b.apiKeySecretRef name and key are required" -}}
{{- end }}
- name: AGENTAREA_SANDBOX_E2B_URL
  value: {{ required "sandboxRuntime.e2b.apiUrl is required" $runtime.e2b.apiUrl | quote }}
- name: AGENTAREA_SANDBOX_E2B_ISOLATION
  value: {{ required "sandboxRuntime.e2b.isolation is required; an E2B-compatible endpoint must attest a verifiable boundary" $runtime.e2b.isolation | quote }}
- name: AGENTAREA_SANDBOX_E2B_ATTESTATION
  value: {{ required "sandboxRuntime.e2b.attestationPath is required" $runtime.e2b.attestationPath | quote }}
{{- if $runtime.e2b.runtimeIdentity }}
- name: AGENTAREA_SANDBOX_E2B_IDENTITY
  value: {{ $runtime.e2b.runtimeIdentity | quote }}
{{- end }}
{{- if $runtime.e2b.sandboxUrl }}
- name: AGENTAREA_SANDBOX_E2B_SANDBOX_URL
  value: {{ $runtime.e2b.sandboxUrl | quote }}
{{- end }}
- name: AGENTAREA_SANDBOX_E2B_INSECURE
  value: {{ $runtime.e2b.allowInsecure | quote }}
- name: AGENTAREA_SANDBOX_E2B_TEMPLATE
  value: {{ $runtime.e2b.template | quote }}
{{- with $runtime.e2b.apiKeySecretRef }}
{{- if and .name .key }}
- name: AGENTAREA_SANDBOX_E2B_API_KEY
  valueFrom:
    secretKeyRef:
      name: {{ .name | quote }}
      key: {{ .key | quote }}
{{- end }}
{{- end }}
{{- end }}
{{- if eq $runtime.provider "cube" }}
{{- if not $runtime.cube.template -}}
{{- fail "sandboxRuntime.cube.template is required" -}}
{{- end }}
{{- if or (not $runtime.cube.apiKeySecretRef.name) (not $runtime.cube.apiKeySecretRef.key) -}}
{{- fail "sandboxRuntime.cube.apiKeySecretRef name and key are required" -}}
{{- end }}
- name: AGENTAREA_SANDBOX_CUBE_URL
  value: {{ required "sandboxRuntime.cube.apiUrl is required" $runtime.cube.apiUrl | quote }}
- name: AGENTAREA_SANDBOX_CUBE_ISOLATION
  value: {{ required "sandboxRuntime.cube.isolation is required; a Cube endpoint must attest a verifiable boundary" $runtime.cube.isolation | quote }}
- name: AGENTAREA_SANDBOX_CUBE_ATTESTATION
  value: {{ required "sandboxRuntime.cube.attestationPath is required" $runtime.cube.attestationPath | quote }}
{{- if $runtime.cube.runtimeIdentity }}
- name: AGENTAREA_SANDBOX_CUBE_IDENTITY
  value: {{ $runtime.cube.runtimeIdentity | quote }}
{{- end }}
{{- if $runtime.cube.sandboxUrl }}
- name: AGENTAREA_SANDBOX_CUBE_SANDBOX_URL
  value: {{ $runtime.cube.sandboxUrl | quote }}
{{- end }}
- name: AGENTAREA_SANDBOX_CUBE_INSECURE
  value: {{ $runtime.cube.allowInsecure | quote }}
- name: AGENTAREA_SANDBOX_CUBE_TEMPLATE
  value: {{ $runtime.cube.template | quote }}
{{- with $runtime.cube.apiKeySecretRef }}
{{- if and .name .key }}
- name: AGENTAREA_SANDBOX_CUBE_API_KEY
  valueFrom:
    secretKeyRef:
      name: {{ .name | quote }}
      key: {{ .key | quote }}
{{- end }}
{{- end }}
{{- end }}
{{- end -}}





{{/*
Create chart name and version as used by the chart label.
*/}}
{{- define "agentarea.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Common labels
*/}}
{{- define "agentarea.labels" -}}
helm.sh/chart: {{ include "agentarea.chart" . }}
{{ include "agentarea.selectorLabels" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{/*
Selector labels
*/}}
{{- define "agentarea.selectorLabels" -}}
app.kubernetes.io/name: {{ include "agentarea.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
Create the name of the service account to use
*/}}
{{- define "agentarea.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "agentarea.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{/*
Render global image pull secrets for pod specs.
*/}}
{{- define "agentarea.imagePullSecrets" -}}
{{- with .Values.global.image.pullSecrets }}
imagePullSecrets:
{{- toYaml . | nindent 2 }}
{{- end }}
{{- end }}

{{/*
Render MCP runtime image pull secrets for runtime pod service account.
*/}}
{{- define "agentarea.mcpRuntimeImagePullSecrets" -}}
{{- with .Values.mcpManager.runtime.imagePullSecrets }}
imagePullSecrets:
{{- toYaml . | nindent 2 }}
{{- end }}
{{- end }}

{{/*
Create the name of the MCP runtime service account.
*/}}
{{- define "agentarea.mcpRuntimeServiceAccountName" -}}
{{- default (printf "%s-mcp-runtime" (include "agentarea.fullname" .)) .Values.mcpManager.runtime.serviceAccount.name | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create the name of the mcp-manager control-plane service account. Separate
from the shared app service account (which carries no Kubernetes RBAC) and
from the mcp-runtime service account (bound to spawned instance/sandbox pods,
not to the manager itself).
*/}}
{{- define "agentarea.mcpManagerServiceAccountName" -}}
{{- if .Values.mcpManager.serviceAccount.create }}
{{- default (printf "%s-mcp-manager" (include "agentarea.fullname" .)) .Values.mcpManager.serviceAccount.name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- default "default" .Values.mcpManager.serviceAccount.name }}
{{- end }}
{{- end }}

{{/*
Create the name of the operator service account, the only one bound to the
operator ClusterRole and its per-namespace Secrets reader.
*/}}
{{- define "agentarea.operatorServiceAccountName" -}}
{{- if .Values.operator.serviceAccount.create }}
{{- default (printf "%s-operator" (include "agentarea.fullname" .)) .Values.operator.serviceAccount.name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- default "default" .Values.operator.serviceAccount.name }}
{{- end }}
{{- end }}

{{/*
Which backend the manager drives.

"dataplane" hands MCP containers to a remote host running the same binary in
data-plane mode; "kubernetes" creates them in a cluster. Derived from whether a
data plane was named rather than configured separately, so the two cannot
disagree about where workloads go.

Half-configuration is refused. A URL without a token reaches a data plane that
must reject it, and a token without a URL names no data plane at all; either one
would otherwise render as in-cluster mode and put untrusted MCP servers on the
control plane's own nodes while the operator believes they were moved off.
*/}}
{{- define "agentarea.mcpManager.backendType" -}}
{{- $dp := .Values.mcpManager.dataPlane | default dict -}}
{{- $url := $dp.url | default "" -}}
{{- $secret := $dp.tokenSecret | default "" -}}
{{- $key := $dp.tokenKey | default "" -}}
{{- if and $url (or (not $secret) (not $key)) -}}
{{- fail "mcpManager.dataPlane.url is set but tokenSecret/tokenKey are not: name the Secret and key holding the shared data-plane token" -}}
{{- end -}}
{{- if and (or $secret $key) (not $url) -}}
{{- fail "mcpManager.dataPlane token is configured but url is empty: name the data plane to reach, or clear the token to run MCP containers in this cluster" -}}
{{- end -}}
{{- if $url -}}dataplane{{- else -}}kubernetes{{- end -}}
{{- end -}}

{{/*
Directory the execution cluster kubeconfig is projected into. One definition
feeds both the volume mount and the path handed to the manager, so the two
cannot drift; it matches the path the dev compose stack uses.
*/}}
{{- define "agentarea.mcpManager.executionKubeconfigDir" -}}
/etc/agentarea/exec
{{- end -}}

{{/*
Path of the execution cluster kubeconfig inside the mcp-manager pod, or empty
when no execution cluster is configured — the manager reads empty as "use the
cluster I am in".

Half-configuration is refused rather than rendered. A key without a Secret, or
a Secret without a key, would otherwise render as in-cluster mode: untrusted
MCP servers and agent sandboxes landing on the control plane's nodes while the
operator believes they were moved off, with nothing in the output to say so.
*/}}
{{- define "agentarea.mcpManager.executionKubeconfigPath" -}}
{{- $exec := .Values.mcpManager.executionCluster | default dict -}}
{{- $secret := $exec.kubeconfigSecret | default "" -}}
{{- $key := $exec.kubeconfigKey | default "" -}}
{{- if and $secret (not $key) -}}
{{- fail "mcpManager.executionCluster.kubeconfigSecret is set but kubeconfigKey is empty: name the key inside that Secret that holds the kubeconfig" -}}
{{- end -}}
{{- if and $key (not $secret) -}}
{{- fail "mcpManager.executionCluster.kubeconfigKey is set but kubeconfigSecret is empty: name the existing Secret holding the execution cluster kubeconfig, or clear kubeconfigKey to run workloads in this cluster" -}}
{{- end -}}
{{- if $secret -}}
{{- printf "%s/%s" (include "agentarea.mcpManager.executionKubeconfigDir" .) $key -}}
{{- end -}}
{{- end -}}

{{/*
Mount and volume for the execution cluster kubeconfig; both render empty when
no execution cluster is configured.

Every workload that builds a Kubernetes backend from the mcpManager env block
needs these: each builds the backend from KUBECONFIG and exits if the file it
names is absent. Keeping the pair here is what stops one deployment from
getting the path without the file.
*/}}
{{- define "agentarea.mcpManager.executionKubeconfigMount" }}
{{- if include "agentarea.mcpManager.executionKubeconfigPath" . }}
# Credentials for the separate execution cluster, at the path handed to the
# process as KUBECONFIG.
- name: execution-kubeconfig
  mountPath: {{ include "agentarea.mcpManager.executionKubeconfigDir" . }}
  readOnly: true
{{- end }}
{{- end }}

{{- define "agentarea.mcpManager.executionKubeconfigVolume" }}
{{- if include "agentarea.mcpManager.executionKubeconfigPath" . }}
- name: execution-kubeconfig
  secret:
    secretName: {{ .Values.mcpManager.executionCluster.kubeconfigSecret | quote }}
    # Project only the configured key, so an unrelated entry in the same Secret
    # never becomes a file in this pod.
    items:
      - key: {{ .Values.mcpManager.executionCluster.kubeconfigKey | quote }}
        path: {{ .Values.mcpManager.executionCluster.kubeconfigKey | quote }}
{{- end }}
{{- end }}

{{/*
Frontend URL
*/}}
{{- define "agentarea.frontendUrl" -}}
{{- .Values.global.webapp.url | default (printf "http://%s-frontend:3000" (include "agentarea.fullname" .)) | trimSuffix "/" -}}
{{- end -}}

{{/*
Kratos Public URL
*/}}
{{- define "agentarea.kratosPublicUrl" -}}
{{- .Values.kratos.urls.public | default (printf "http://%s-kratos-public:4433" (include "agentarea.fullname" .)) | trimSuffix "/" -}}
{{- end -}}

{{/*
Kratos Public Browser URL (for client-side JS, falls back to kratosPublicUrl)
*/}}
{{- define "agentarea.kratosPublicBrowserUrl" -}}
{{- .Values.kratos.urls.publicBrowser | default (include "agentarea.kratosPublicUrl" .) | trimSuffix "/" -}}
{{- end -}}

{{/*
Kratos Admin URL
*/}}
{{- define "agentarea.kratosAdminUrl" -}}
{{- .Values.kratos.urls.admin | default (printf "http://%s-kratos-admin:4434" (include "agentarea.fullname" .)) | trimSuffix "/" -}}
{{- end -}}

{{/*
Where the extra CA certificates from global.http.extraCaCerts are mounted, and
the file AGENTAREA_HTTP_EXTRA_CA_CERTS names.
*/}}
{{- define "agentarea.extraCaCerts.dir" -}}
/etc/agentarea/extra-ca
{{- end }}

{{- define "agentarea.extraCaCerts.path" -}}
{{ include "agentarea.extraCaCerts.dir" . }}/ca-certificates.pem
{{- end }}

{{/*
OpenTelemetry for a first-party process (ADR-0048): the AgentArea gate, the
OTLP/HTTP endpoint, and the pod identity the collector matches resources by.
Called with (dict "root" $ "image" <component>.image); service.version is that
image's tag. Empty while telemetry.enabled is off.
*/}}
{{- define "agentarea.telemetry.envs" -}}
{{- $root := .root -}}
{{- with $root }}
{{- if .Values.telemetry.enabled }}
- name: POD_NAME
  valueFrom:
    fieldRef:
      fieldPath: metadata.name
- name: POD_NAMESPACE
  valueFrom:
    fieldRef:
      fieldPath: metadata.namespace
- name: AGENTAREA_OTEL_ENABLED
  value: "true"
- name: OTEL_EXPORTER_OTLP_ENDPOINT
  value: {{ required "telemetry.otlpEndpoint is required when telemetry.enabled is true" .Values.telemetry.otlpEndpoint | quote }}
- name: OTEL_EXPORTER_OTLP_PROTOCOL
  value: "http/protobuf"
- name: OTEL_SEMCONV_STABILITY_OPT_IN
  value: "http"
{{- if not .Values.telemetry.traces.enabled }}
- name: OTEL_TRACES_EXPORTER
  value: "none"
{{- end }}
- name: OTEL_RESOURCE_ATTRIBUTES
  value: {{ printf "k8s.pod.name=$(POD_NAME),k8s.namespace.name=$(POD_NAMESPACE),service.version=%s" (default .Chart.AppVersion $.image.tag) | quote }}
{{- end }}
{{- end }}
{{- end }}

{{/*
The agentarea image every server role and job runs.
*/}}
{{- define "agentarea.image" -}}
{{- $g := .Values.global.image -}}
{{- printf "%s%s%s:%s" $g.registry (ternary "/" "" (ne $g.registry "")) $g.repository (default .Chart.AppVersion $g.tag) -}}
{{- end }}

{{/*
The MCP runtime runs in every process that starts or calls MCP workloads
(backend, worker, mcp-manager). These helpers give each the same settings,
credentials and mounts, so no two of them drive the backend differently.
*/}}
{{- define "agentarea.mcpRuntime.podEnvs" -}}
{{ include "agentarea.mcpRuntime.envs" . }}
{{ include "agentarea.mcpRuntime.secrets.envs" . }}
{{- if .Values.mcpManager.packageImages.registrySecret }}
- name: DOCKER_CONFIG
  value: /etc/agentarea/mcp-registry
{{- end }}
{{- $ip := .Values.mcpManager.instancePod }}
{{- if and $ip (or $ip.labels $ip.annotations $ip.nodeSelector $ip.tolerations $ip.affinity $ip.imagePullSecrets $ip.priorityClassName) }}
# Operator customization for spawned MCP instance pods (one JSON blob, parsed
# into the instance pod spec).
- name: AGENTAREA_K8S_INSTANCE_POD
  value: {{ $ip | toJson | quote }}
{{- end }}
{{- end }}

{{- define "agentarea.mcpRuntime.volumeMounts" -}}
{{- if .Values.mcpManager.packageImages.registrySecret }}
# Registry credentials for package-image lookup and push.
- name: mcp-package-registry
  mountPath: /etc/agentarea/mcp-registry
  readOnly: true
{{- end }}
{{- if eq (default "kubernetes" .Values.mcpManager.backend) "docker" }}
# Docker backend: drive containers through the host Docker socket.
- name: docker-sock
  mountPath: /var/run/docker.sock
{{- end }}
{{- include "agentarea.mcpManager.executionKubeconfigMount" . }}
{{- end }}

{{- define "agentarea.mcpRuntime.volumes" -}}
{{- if eq (default "kubernetes" .Values.mcpManager.backend) "docker" }}
- name: docker-sock
  hostPath:
    path: /var/run/docker.sock
    type: Socket
{{- end }}
{{- with .Values.mcpManager.packageImages.registrySecret }}
- name: mcp-package-registry
  secret:
    secretName: {{ . | quote }}
    items:
      - key: .dockerconfigjson
        path: config.json
{{- end }}
{{- include "agentarea.mcpManager.executionKubeconfigVolume" . }}
{{- end }}

{{/*
The authorization graph every agentarea process reads.
*/}}
{{- define "agentarea.authz.envs" -}}
{{- if .Values.openfga.enabled }}
- name: AGENTAREA_AUTHZ_BACKEND
  value: "openfga"
- name: AGENTAREA_AUTHZ_FGA_URL
  value: "http://{{ include "agentarea.fullname" . }}-openfga:{{ .Values.openfga.service.httpPort | default 8080 }}"
- name: AGENTAREA_AUTHZ_FGA_STORE_ID
  value: {{ .Values.openfga.accessControl.storeId | quote }}
- name: AGENTAREA_AUTHZ_FGA_MODEL_ID
  value: {{ .Values.openfga.accessControl.authorizationModelId | quote }}
- name: AGENTAREA_AUTHZ_FGA_BOOTSTRAP
  value: {{ .Values.openfga.accessControl.autoBootstrap | quote }}
- name: AGENTAREA_AUTHZ_FGA_APPLY_MODEL
  value: {{ .Values.openfga.accessControl.autoApplyModel | quote }}
- name: AGENTAREA_AUTHZ_FGA_STORE_NAME
  value: {{ .Values.openfga.accessControl.storeName | default "agentarea" | quote }}
{{- end }}
{{- end }}

{{/* Where MCP instance containers reach the MCP role: mcpManager.workloadUrl, else the in-cluster service. */}}
{{- define "agentarea.mcpManager.workloadUrl" -}}
{{- .Values.mcpManager.workloadUrl | default (printf "http://%s-mcp-manager:%v" (include "agentarea.fullname" .) .Values.mcpManager.service.port) -}}
{{- end }}

{{/*
Init container that holds a pod until the database and the authorization graph
hold every migration the pod's image ships (`agentarea check-migrations`). Renders one list item with no
indentation, or nothing when global.database.migrations.waitForMigrations.enabled
is false. Call as: include "agentarea.waitForMigrations" . | nindent N
*/}}
{{- define "agentarea.waitForMigrations" -}}
{{- $w := .Values.global.database.migrations.waitForMigrations | default dict -}}
{{- if (hasKey $w "enabled" | ternary $w.enabled true) }}
- name: wait-for-migrations
  image: {{ include "agentarea.image" . | quote }}
  imagePullPolicy: {{ .Values.global.image.pullPolicy }}
  {{- with .Values.global.security.containerSecurityContext }}
  securityContext:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  command:
    - sh
    - -c
    - |
      deadline=$(( $(date +%s) + {{ include "agentarea.timeToSeconds" ($w.timeout | default "600s") }} ))
      until agentarea check-migrations; do
        if [ "$(date +%s)" -ge "$deadline" ]; then
          echo "wait-for-migrations: schema not at the version this image needs after {{ $w.timeout | default "600s" }}; giving up" >&2
          exit 1
        fi
        echo "wait-for-migrations: schema is behind this image, retrying in {{ $w.interval | default 3 }}s"
        sleep {{ $w.interval | default 3 }}
      done
      echo "wait-for-migrations: schema is at the version this image needs"
  envFrom:
    - configMapRef:
        name: {{ include "agentarea.fullname" . }}-env-databasejobs
  env:
    - name: AGENTAREA_DB_USER
      valueFrom:
        secretKeyRef:
          name: {{ .Values.global.secrets.postgresql }}
          key: username
    - name: AGENTAREA_DB_PASSWORD
      valueFrom:
        secretKeyRef:
          name: {{ .Values.global.secrets.postgresql }}
          key: password
  {{- with $w.resources }}
  resources:
    {{- toYaml . | nindent 4 }}
  {{- end }}
{{- end }}
{{- end }}

{{/*
A workspace's own machine joins and holds its socket at the MCP role, which
runs its workloads (ADR-0075). Empty without the MCP role.
*/}}
{{- define "agentarea.backend.dataplanePaths" -}}
{{- if .Values.mcpManager.enabled }}
{{- range list "/v1/dataplanes/join" "/v1/dataplanes/connect" }}
- path: {{ . }}
  pathType: Exact
  backend:
    service:
      name: {{ include "agentarea.fullname" $ }}-mcp-manager
      port:
        name: http
{{- end }}
{{- end }}
{{- end }}
