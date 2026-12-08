package sandboxruntime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	opensandbox "github.com/alibaba/OpenSandbox/sdks/sandbox/go"
	"github.com/google/uuid"
	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxcontract"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/workspace"
	execsupervisor "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/supervisor"
)

type OpenSandboxConfig struct {
	Connection      opensandbox.ConnectionConfig
	Image           string
	Entrypoint      []string
	ResourceCPU     string
	ResourceMemory  string
	ResourceStorage string
	// Requests are what the scheduler reserves. Empty sends none, and a
	// Kubernetes-backed server then reserves the full limit for every sandbox.
	ResourceRequestCPU    string
	ResourceRequestMemory string
	// The pod's ephemeral-storage limit. It covers the workspace and also the
	// container's writable layer, execd and logs, and the kubelet enforces it by
	// eviction, so it must sit above ResourceStorage (the workspace quota the
	// manager enforces itself). Empty means ResourceStorage plus
	// defaultOpenSandboxStorageHeadroom.
	StorageLimit    string
	StorageRequest  string
	LeaseTTL        time.Duration
	Isolation       string
	RuntimeIdentity string
	AllowWeakDev    bool
	AllowInsecure   bool
	SecureAccess    *bool
	EgressMode      string
	// Env is set in every sandbox the provider creates: deployment settings
	// such as the proxy the host allows sandboxes to leave through.
	Env                 map[string]string
	AllowInternetAccess bool
}

type OpenSandboxProvider struct {
	cfg OpenSandboxConfig
	// statePoll is how often a pause or a resume reads the sandbox's state until it settles.
	statePoll time.Duration
}

const maxOpenSandboxInventoryPages = 10_000

const maxOpenSandboxInspectionBytes = 64 * 1024

func NewOpenSandboxProvider(cfg OpenSandboxConfig) (*OpenSandboxProvider, error) {
	if err := resolveOpenSandboxEndpoint(&cfg); err != nil {
		return nil, err
	}
	if err := resolveOpenSandboxAccess(&cfg); err != nil {
		return nil, err
	}
	if err := resolveOpenSandboxIsolation(&cfg); err != nil {
		return nil, err
	}
	if err := resolveOpenSandboxResources(&cfg); err != nil {
		return nil, err
	}
	if err := resolveOpenSandboxEgress(&cfg); err != nil {
		return nil, err
	}
	return &OpenSandboxProvider{cfg: cfg, statePoll: 500 * time.Millisecond}, nil
}

func resolveOpenSandboxEndpoint(cfg *OpenSandboxConfig) error {
	domain := strings.TrimSpace(cfg.Connection.Domain)
	if domain == "" {
		return fmt.Errorf("OpenSandbox domain is required")
	}
	endpoint, err := url.Parse(domain)
	if err != nil || endpoint.Scheme == "" || endpoint.Host == "" {
		return fmt.Errorf("OpenSandbox domain must be an absolute URL")
	}
	insecureAllowed := endpoint.Scheme == "http" && cfg.AllowInsecure
	if endpoint.Scheme != "https" && !insecureAllowed {
		return fmt.Errorf("OpenSandbox domain must use HTTPS unless insecure development mode is explicitly enabled")
	}
	if cfg.Connection.Protocol != "" && cfg.Connection.Protocol != endpoint.Scheme {
		return fmt.Errorf(
			"OpenSandbox protocol %q does not match domain scheme %q",
			cfg.Connection.Protocol,
			endpoint.Scheme,
		)
	}
	// Server-proxy endpoints are intentionally returned without a scheme.
	// The SDK uses Connection.Protocol to restore it, so it must match the
	// lifecycle endpoint. Otherwise an HTTPS deployment is contacted over HTTP
	// and a 301 redirect rewrites streaming POST requests such as /command to GET.
	cfg.Connection.Protocol = endpoint.Scheme
	return nil
}

func resolveOpenSandboxAccess(cfg *OpenSandboxConfig) error {
	if cfg.LeaseTTL <= 0 {
		return fmt.Errorf("OpenSandbox task lease TTL must be positive")
	}
	secureAccess := true
	if cfg.SecureAccess != nil {
		secureAccess = *cfg.SecureAccess
	}
	if !secureAccess && !cfg.Connection.UseServerProxy {
		return fmt.Errorf("OpenSandbox secureAccess=false requires server proxy routing")
	}
	cfg.SecureAccess = &secureAccess
	return nil
}

func resolveOpenSandboxIsolation(cfg *OpenSandboxConfig) error {
	cfg.Isolation = strings.ToLower(strings.TrimSpace(cfg.Isolation))
	cfg.RuntimeIdentity = strings.TrimSpace(cfg.RuntimeIdentity)
	switch cfg.Isolation {
	case "gvisor":
		if cfg.RuntimeIdentity == "" {
			return fmt.Errorf("OpenSandbox gVisor runtime identity is required")
		}
		if cfg.Image != "" && !immutableOCIImage(cfg.Image) {
			return fmt.Errorf("OpenSandbox image must use an immutable digest for strong isolation")
		}
	case "kata", "firecracker":
		return fmt.Errorf("OpenSandbox isolation=%s is not supported until the provider exposes a verifiable runtime attestation", cfg.Isolation)
	case "container-dev":
		if !cfg.AllowWeakDev {
			return fmt.Errorf("OpenSandbox isolation=container-dev requires explicit weak-isolation development opt-in")
		}
	default:
		return fmt.Errorf("OpenSandbox isolation must be one of gvisor, kata, firecracker, or container-dev")
	}
	return nil
}

// Room above the workspace quota for everything else a sandbox writes: an
// install in the image's own paths, execd, logs.
func defaultOpenSandboxStorageHeadroom() resource.Quantity { return resource.MustParse("1Gi") }

func resolveOpenSandboxResources(cfg *OpenSandboxConfig) error {
	if cfg.ResourceCPU == "" {
		cfg.ResourceCPU = "500m"
	}
	if cfg.ResourceMemory == "" {
		cfg.ResourceMemory = "512Mi"
	}
	if cfg.ResourceStorage == "" {
		return fmt.Errorf("OpenSandbox ephemeral storage limit is required")
	}
	workspace, err := resource.ParseQuantity(cfg.ResourceStorage)
	if err != nil {
		return fmt.Errorf("OpenSandbox workspace storage %q: %w", cfg.ResourceStorage, err)
	}
	if cfg.StorageLimit == "" {
		limit := workspace.DeepCopy()
		limit.Add(defaultOpenSandboxStorageHeadroom())
		cfg.StorageLimit = strconv.FormatInt(limit.Value(), 10)
	}
	storageLimit, err := resource.ParseQuantity(cfg.StorageLimit)
	if err != nil {
		return fmt.Errorf("OpenSandbox storage limit %q: %w", cfg.StorageLimit, err)
	}
	if storageLimit.Cmp(workspace) < 0 {
		return fmt.Errorf("OpenSandbox storage limit %s is below the workspace quota %s: the pod would be evicted before the quota is reached", cfg.StorageLimit, cfg.ResourceStorage)
	}
	for _, pair := range []struct{ name, request, limit string }{
		{"cpu", cfg.ResourceRequestCPU, cfg.ResourceCPU},
		{"memory", cfg.ResourceRequestMemory, cfg.ResourceMemory},
		{"storage", cfg.StorageRequest, cfg.StorageLimit},
	} {
		if pair.request == "" {
			continue
		}
		request, err := resource.ParseQuantity(pair.request)
		if err != nil {
			return fmt.Errorf("OpenSandbox %s request %q: %w", pair.name, pair.request, err)
		}
		limit, err := resource.ParseQuantity(pair.limit)
		if err != nil {
			return fmt.Errorf("OpenSandbox %s limit %q: %w", pair.name, pair.limit, err)
		}
		if request.Cmp(limit) > 0 {
			return fmt.Errorf("OpenSandbox %s request %s exceeds its limit %s", pair.name, pair.request, pair.limit)
		}
	}
	return nil
}

// openSandboxResourceRequests returns the configured requests, or nil so the
// server applies its own default.
func (p *OpenSandboxProvider) openSandboxResourceRequests() opensandbox.ResourceLimits {
	requests := opensandbox.ResourceLimits{}
	if p.cfg.ResourceRequestCPU != "" {
		requests["cpu"] = p.cfg.ResourceRequestCPU
	}
	if p.cfg.ResourceRequestMemory != "" {
		requests["memory"] = p.cfg.ResourceRequestMemory
	}
	if p.cfg.StorageRequest != "" {
		requests["ephemeral-storage"] = p.cfg.StorageRequest
	}
	if len(requests) == 0 {
		return nil
	}
	return requests
}

// openSandboxInventoryResources reports the limits every sandbox carries and
// the requests it was stamped with. A sandbox without requests reserves its
// limits, so the request keys are absent rather than guessed.
func openSandboxInventoryResources(metadata map[string]string) map[string]string {
	resources := map[string]string{
		"cpu":     metadata["agentarea.resource_cpu"],
		"memory":  metadata["agentarea.resource_memory"],
		"storage": metadata["agentarea.resource_storage"],
	}
	if request := metadata["agentarea.resource_request_cpu"]; request != "" {
		resources["cpu_request"] = request
	}
	if request := metadata["agentarea.resource_request_memory"]; request != "" {
		resources["memory_request"] = request
	}
	return resources
}

func resolveOpenSandboxEgress(cfg *OpenSandboxConfig) error {
	cfg.EgressMode = strings.ToLower(strings.TrimSpace(cfg.EgressMode))
	switch cfg.EgressMode {
	case "provider":
		if cfg.Isolation == "gvisor" {
			return fmt.Errorf("OpenSandbox provider network policy is incompatible with gVisor; configure an audited host-public egress policy")
		}
	case "host-public":
		if cfg.Isolation != "gvisor" {
			return fmt.Errorf("OpenSandbox egress mode host-public is only supported by the dedicated gVisor host profile")
		}
		if !cfg.AllowInternetAccess {
			return fmt.Errorf("OpenSandbox egress mode host-public requires deployment-level internet access")
		}
	default:
		return fmt.Errorf("OpenSandbox egress mode must be provider or host-public")
	}
	return nil
}

func (p *OpenSandboxProvider) Name() string { return "opensandbox" }

func (p *OpenSandboxProvider) ProvisioningTimeout() time.Duration {
	return p.cfg.Connection.RequestTimeout
}

func (p *OpenSandboxProvider) Create(ctx context.Context, req CreateRequest) (*Session, error) {
	if req.ProvisioningID == "" {
		return nil, fmt.Errorf("OpenSandbox provisioning identity is required")
	}
	image := p.cfg.Image
	if image == "" {
		return nil, fmt.Errorf("OpenSandbox image is not configured")
	}
	ttlSeconds := int(p.cfg.LeaseTTL.Seconds())
	var networkPolicy *opensandbox.NetworkPolicy
	if p.cfg.EgressMode == "provider" {
		networkPolicy = openSandboxNetworkPolicy(p.cfg.AllowInternetAccess)
	}
	_, imageDigest, _ := strings.Cut(image, "@sha256:")
	metadata := map[string]string{
		"agentarea.provisioning_id":  req.ProvisioningID,
		"agentarea.workspace_id":     req.WorkspaceID,
		"agentarea.task_id":          req.TaskID,
		"agentarea.isolation":        p.cfg.Isolation,
		"agentarea.runtime_identity": p.cfg.RuntimeIdentity,
		"agentarea.resource_cpu":     p.cfg.ResourceCPU,
		"agentarea.resource_memory":  p.cfg.ResourceMemory,
		"agentarea.resource_storage": p.cfg.ResourceStorage,
		"agentarea.egress_mode":      p.cfg.EgressMode,
	}
	if len(imageDigest) == 64 {
		metadata["agentarea.image_digest_0"] = imageDigest[:32]
		metadata["agentarea.image_digest_1"] = imageDigest[32:]
	}
	// What the scheduler reserves for this sandbox, recorded beside the limits
	// so inventory reports the allocation it was created with even after the
	// configured requests change.
	if p.cfg.ResourceRequestCPU != "" {
		metadata["agentarea.resource_request_cpu"] = p.cfg.ResourceRequestCPU
	}
	if p.cfg.ResourceRequestMemory != "" {
		metadata["agentarea.resource_request_memory"] = p.cfg.ResourceRequestMemory
	}
	// A lifecycle create is not idempotent. Keep retries enabled for read and
	// maintenance calls, but issue exactly one POST for this durable provisioning
	// identity. An ambiguous response is reconciled by the Manager from metadata;
	// an SDK retry could allocate two sandboxes before reconciliation starts.
	createConnection := p.cfg.Connection
	createConnection.Retry = nil
	sandbox, err := opensandbox.CreateSandbox(ctx, createConnection, opensandbox.SandboxCreateOptions{
		Image:          image,
		Entrypoint:     p.cfg.Entrypoint,
		TimeoutSeconds: &ttlSeconds,
		SecureAccess:   *p.cfg.SecureAccess,
		NetworkPolicy:  networkPolicy,
		// ephemeral-storage is the name Kubernetes accepts; it rejects the pod
		// outright for "disk". The Docker runtime reads cpu and memory only and
		// has never enforced a storage limit under either name. The workspace
		// quota itself is the manager's to enforce, cleanly, before this limit.
		ResourceLimits: opensandbox.ResourceLimits{
			"cpu":               p.cfg.ResourceCPU,
			"memory":            p.cfg.ResourceMemory,
			"ephemeral-storage": p.cfg.StorageLimit,
		},
		ResourceRequests: p.openSandboxResourceRequests(),
		Metadata:         metadata,
		Env:              p.cfg.Env,
	})
	if err != nil {
		return nil, err
	}
	session := &Session{ID: sandbox.ID(), CreatedAt: time.Now().UTC()}
	session.Data = map[string]string{
		"isolation":              p.cfg.Isolation,
		"runtime_identity":       p.cfg.RuntimeIdentity,
		"image":                  image,
		"cpu":                    p.cfg.ResourceCPU,
		"memory":                 p.cfg.ResourceMemory,
		"storage":                p.cfg.ResourceStorage,
		"usage_timestamp_source": "provider_sdk_create_completed",
	}
	// The one-shot connection above is scoped to the non-idempotent create.
	// Reconnect by the returned identity so safe GET/exec/file operations retain
	// the configured retry policy without ever replaying the allocation POST.
	sandbox, err = opensandbox.ConnectSandbox(ctx, p.cfg.Connection, session.ID)
	if err != nil {
		return session, fmt.Errorf("connect provisioned OpenSandbox sandbox: %w", mapOpenSandboxError(err))
	}
	if err := p.verifyCreatedSandbox(ctx, sandbox, session, image, metadata); err != nil {
		return session, err
	}
	if err := p.verifyExecutionSupervisor(ctx, sandbox, req.Supervisor); err != nil {
		return session, err
	}
	if err := sandbox.CreateDirectory(ctx, WorkspaceRoot, 700); err != nil {
		return session, fmt.Errorf("initialize OpenSandbox workspace: %w", mapOpenSandboxError(err))
	}
	if _, err := p.AuditWorkspace(ctx, session); err != nil {
		return session, fmt.Errorf("verify OpenSandbox workspace accounting: %w", err)
	}
	return session, nil
}

func (p *OpenSandboxProvider) ResolveProvisioning(
	ctx context.Context,
	intent ProvisioningIntent,
) ([]*Session, error) {
	if err := intent.validate(p.Name()); err != nil {
		return nil, err
	}
	manager := opensandbox.NewSandboxManager(p.cfg.Connection)
	result := make([]*Session, 0, 1)
	for page := 1; page <= maxOpenSandboxInventoryPages; page++ {
		response, err := manager.ListSandboxInfos(ctx, opensandbox.ListOptions{
			Metadata: map[string]string{"agentarea.provisioning_id": intent.ProvisioningID},
			Page:     page,
			PageSize: 100,
		})
		if err != nil {
			return nil, mapOpenSandboxError(err)
		}
		for _, info := range response.Items {
			// A Stopping match is kept: its pod may still run, and the fence
			// holds until the server stops returning it.
			if info.Status.State == opensandbox.StateTerminated {
				continue
			}
			expected := map[string]string{
				"agentarea.provisioning_id": intent.ProvisioningID,
				"agentarea.workspace_id":    intent.WorkspaceID,
				"agentarea.task_id":         intent.TaskID,
			}
			for name, value := range expected {
				if info.Metadata[name] != value {
					return nil, fmt.Errorf("OpenSandbox provisioning match %s has inconsistent %s", info.ID, name)
				}
			}
			if info.ID == "" {
				return nil, fmt.Errorf("OpenSandbox provisioning inventory returned an empty sandbox identity")
			}
			session := &Session{ID: info.ID, CreatedAt: info.CreatedAt}
			if !info.CreatedAt.IsZero() {
				session.Data = map[string]string{"usage_timestamp_source": "provider_started_at"}
			}
			result = append(result, session)
		}
		if !response.Pagination.HasNextPage {
			return result, nil
		}
	}
	return nil, fmt.Errorf("OpenSandbox provisioning inventory exceeded %d pages", maxOpenSandboxInventoryPages)
}

func (p *OpenSandboxProvider) verifyCreatedSandbox(
	ctx context.Context,
	sandbox *opensandbox.Sandbox,
	session *Session,
	image string,
	metadata map[string]string,
) error {
	info, err := opensandbox.NewSandboxManager(p.cfg.Connection).GetSandboxInfo(ctx, sandbox.ID())
	if err != nil {
		return fmt.Errorf("verify OpenSandbox control-plane binding: %w", mapOpenSandboxError(err))
	}
	if info == nil || info.ID != sandbox.ID() {
		return fmt.Errorf("OpenSandbox control plane returned an inconsistent sandbox identity")
	}
	if !info.CreatedAt.IsZero() {
		session.CreatedAt = info.CreatedAt
		session.Data["usage_timestamp_source"] = "provider_started_at"
	}
	if info.Image == nil {
		return fmt.Errorf("OpenSandbox control plane did not report the bound image")
	}
	if !sameImmutableOCIImage(info.Image.URI, image) {
		expectedRepository, _, expectedOK := parseImmutableOCIImage(image)
		actualRepository, actualIsTag := parseTaggedOCIRepository(info.Image.URI)
		if !expectedOK || !actualIsTag || actualRepository != expectedRepository {
			return fmt.Errorf("OpenSandbox control plane bound image %q, expected %q", info.Image.URI, image)
		}
		inspectedImage, inspectErr := p.inspectSandboxImage(ctx, sandbox.ID())
		if inspectErr != nil {
			return fmt.Errorf("attest OpenSandbox host image: %w", inspectErr)
		}
		if !sameImmutableOCIImage(inspectedImage, image) {
			return fmt.Errorf("OpenSandbox host bound image %q, expected %q", inspectedImage, image)
		}
	}
	for key, expected := range metadata {
		if info.Metadata[key] != expected {
			return fmt.Errorf("OpenSandbox control plane returned inconsistent %s metadata", key)
		}
	}
	if p.cfg.Isolation != "gvisor" {
		return nil
	}
	probe := newBoundedOutput(64 * 1024)
	execution, err := sandbox.RunCommandWithOpts(ctx, opensandbox.RunCommandRequest{
		Command: "/bin/cat -- /proc/version",
		Cwd:     "/",
		Timeout: 10_000,
	}, &opensandbox.ExecutionHandlers{
		SkipAccumulation: true,
		OnStdout: func(message opensandbox.OutputMessage) error {
			probe.WriteMessage(message.Text)
			return nil
		},
	})
	if err != nil {
		return fmt.Errorf("probe OpenSandbox gVisor runtime: %w", mapOpenSandboxError(err))
	}
	if execution.ExitCode == nil || *execution.ExitCode != 0 || probe.Truncated() || !strings.Contains(strings.ToLower(probe.String()), "gvisor") {
		return fmt.Errorf("OpenSandbox data plane did not prove the required gVisor runtime")
	}
	return nil
}

// inspectSandboxImage reads the Docker engine's container configuration through
// the OpenSandbox host diagnostics API. Docker-backed OpenSandbox v0.2.2 loses
// the digest in SandboxInfo by rendering the first image tag. Config.Image still
// contains the immutable reference passed to the engine, so a tag readback is
// accepted only when this independent host-side view matches exactly. The
// deprecated text endpoint is deliberately a fail-closed compatibility adapter:
// any response drift makes provisioning fail until the adapter is updated.
func (p *OpenSandboxProvider) inspectSandboxImage(ctx context.Context, sandboxID string) (string, error) {
	endpoint := p.cfg.Connection.GetBaseURL() + "/v1/sandboxes/" + url.PathEscape(sandboxID) + "/diagnostics/inspect"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("build diagnostics request: %w", err)
	}
	for key, value := range p.cfg.Connection.Headers {
		req.Header.Set(key, value)
	}
	if apiKey := p.cfg.Connection.GetAPIKey(); apiKey != "" {
		req.Header.Set(p.cfg.Connection.GetAuthHeader(), apiKey)
	}
	req.Header.Set("Accept", "text/plain")

	client := openSandboxHTTPClient(p.cfg.Connection)
	response, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("request diagnostics: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("diagnostics returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxOpenSandboxInspectionBytes+1))
	if err != nil {
		return "", fmt.Errorf("read diagnostics: %w", err)
	}
	if len(body) > maxOpenSandboxInspectionBytes {
		return "", fmt.Errorf("diagnostics response exceeds %d bytes", maxOpenSandboxInspectionBytes)
	}
	return parseOpenSandboxInspectedImage(string(body))
}

func openSandboxHTTPClient(cfg opensandbox.ConnectionConfig) *http.Client {
	var client http.Client
	if cfg.HTTPClient != nil {
		client = *cfg.HTTPClient
	} else {
		client.Transport = opensandbox.DefaultTransport()
		if cfg.Transport != nil {
			client.Transport = cfg.Transport.NewTransport()
		}
	}
	client.Timeout = cfg.GetRequestTimeout()
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &client
}

func parseOpenSandboxInspectedImage(body string) (string, error) {
	var image string
	for _, line := range strings.Split(body, "\n") {
		if !strings.HasPrefix(line, "Image:") {
			continue
		}
		if image != "" {
			return "", fmt.Errorf("diagnostics returned multiple image identities")
		}
		image = strings.TrimSpace(strings.TrimPrefix(line, "Image:"))
	}
	if image == "" {
		return "", fmt.Errorf("diagnostics did not report an image identity")
	}
	return image, nil
}

func sameImmutableOCIImage(actual, expected string) bool {
	actualRepository, actualDigest, actualOK := parseImmutableOCIImage(actual)
	expectedRepository, expectedDigest, expectedOK := parseImmutableOCIImage(expected)
	return actualOK && expectedOK && actualRepository == expectedRepository && actualDigest == expectedDigest
}

func parseTaggedOCIRepository(image string) (string, bool) {
	image = strings.TrimSpace(image)
	if image == "" || strings.Contains(image, "@") {
		return "", false
	}
	lastSlash := strings.LastIndexByte(image, '/')
	lastColon := strings.LastIndexByte(image, ':')
	if lastColon > lastSlash {
		image = image[:lastColon]
	}
	return image, image != ""
}

func parseImmutableOCIImage(image string) (string, string, bool) {
	repository, digest, ok := strings.Cut(strings.TrimSpace(image), "@sha256:")
	if !ok || repository == "" || len(digest) != 64 || strings.Contains(repository, "@") {
		return "", "", false
	}
	if _, err := hex.DecodeString(digest); err != nil {
		return "", "", false
	}
	return repository, strings.ToLower(digest), true
}

func immutableOCIImage(image string) bool {
	_, digest, ok := strings.Cut(image, "@sha256:")
	if !ok || len(digest) != 64 {
		return false
	}
	_, err := hex.DecodeString(digest)
	return err == nil
}

// Renew extends the lease of a live sandbox. Since OpenSandbox 1.2 a deleted
// BatchSandbox stays readable as Stopping until its pod is gone, and one past
// its expireTime reads Terminated (reason SANDBOX_EXPIRED) while the pod may
// still run. The server renews either without complaint, so the state is read
// first: a sandbox on its way out is a missing session, and the manager drops
// the binding and provisions a fresh one instead of extending it.
func (p *OpenSandboxProvider) Renew(ctx context.Context, session *Session, ttl time.Duration) error {
	info, err := opensandbox.NewSandboxManager(p.cfg.Connection).GetSandboxInfo(ctx, session.ID)
	if err != nil {
		return mapOpenSandboxError(err)
	}
	if err := openSandboxSessionEnded(session.ID, info); err != nil {
		return err
	}
	sandbox, err := opensandbox.ConnectSandbox(ctx, p.renewConnection(), session.ID)
	if err != nil {
		return mapOpenSandboxError(err)
	}
	if _, err := sandbox.Renew(ctx, ttl); err != nil {
		return mapOpenSandboxError(err)
	}
	return nil
}

// Pause pauses the sandbox, waits until it is paused, then moves its expiry to keep from now,
// so the server does not end it while it is paused. A sandbox that did not pause keeps the
// expiry of its lease.
func (p *OpenSandboxProvider) Pause(ctx context.Context, session *Session, keep time.Duration) error {
	manager := opensandbox.NewSandboxManager(p.cfg.Connection)
	state, err := p.sandboxState(ctx, manager, session.ID)
	if err != nil {
		return err
	}
	if state != opensandbox.StatePaused && state != opensandbox.StatePausing {
		if err := manager.PauseSandbox(ctx, session.ID); err != nil {
			return mapOpenSandboxError(err)
		}
	}
	if err := p.awaitState(ctx, manager, session.ID, opensandbox.StatePaused, opensandbox.StateRunning, opensandbox.StatePausing); err != nil {
		return err
	}
	_, err = opensandbox.NewSandboxManager(p.renewConnection()).RenewSandbox(ctx, session.ID, keep)
	return mapOpenSandboxError(err)
}

// Resume resumes a paused sandbox and waits until it runs. The manager renews its lease
// after, so ttl asks nothing of OpenSandbox.
func (p *OpenSandboxProvider) Resume(ctx context.Context, session *Session, _ time.Duration) error {
	manager := opensandbox.NewSandboxManager(p.cfg.Connection)
	state, err := p.sandboxState(ctx, manager, session.ID)
	if err != nil {
		return err
	}
	if state == opensandbox.StateRunning {
		return nil
	}
	if state == opensandbox.StatePausing {
		if err := p.awaitState(ctx, manager, session.ID, opensandbox.StatePaused, opensandbox.StatePausing); err != nil {
			return err
		}
	}
	if err := manager.ResumeSandbox(ctx, session.ID); err != nil {
		return mapOpenSandboxError(err)
	}
	return p.awaitState(ctx, manager, session.ID, opensandbox.StateRunning, opensandbox.StatePaused, opensandbox.StatePending)
}

func (p *OpenSandboxProvider) sandboxState(ctx context.Context, manager *opensandbox.SandboxManager, sandboxID string) (opensandbox.SandboxState, error) {
	info, err := manager.GetSandboxInfo(ctx, sandboxID)
	if err != nil {
		return "", mapOpenSandboxError(err)
	}
	if err := openSandboxSessionEnded(sandboxID, info); err != nil {
		return "", err
	}
	return info.Status.State, nil
}

// awaitState reads the sandbox's state until it is want, for at most the request timeout.
// Any state but want and the passing ones it may go through on the way is an error.
func (p *OpenSandboxProvider) awaitState(
	ctx context.Context,
	manager *opensandbox.SandboxManager,
	sandboxID string,
	want opensandbox.SandboxState,
	passing ...opensandbox.SandboxState,
) error {
	ctx, cancel := context.WithTimeout(ctx, p.cfg.Connection.GetRequestTimeout())
	defer cancel()
	for {
		state, err := p.sandboxState(ctx, manager, sandboxID)
		if err != nil {
			return err
		}
		if state == want {
			return nil
		}
		if !slices.Contains(passing, state) {
			return fmt.Errorf("OpenSandbox sandbox %s is %s, not %s", sandboxID, state, want)
		}
		timer := time.NewTimer(p.statePoll)
		select {
		case <-ctx.Done():
			timer.Stop()
			return fmt.Errorf("OpenSandbox sandbox %s is still %s, not %s: %w", sandboxID, state, want, ctx.Err())
		case <-timer.C:
		}
	}
}

// openSandboxSessionEnded reports a sandbox the server still returns but that
// will not serve again as a missing session.
func openSandboxSessionEnded(sandboxID string, info *opensandbox.SandboxInfo) error {
	if info == nil {
		return fmt.Errorf("OpenSandbox returned no state for sandbox %s", sandboxID)
	}
	switch info.Status.State {
	case opensandbox.StateStopping, opensandbox.StateTerminated:
		return fmt.Errorf("%w: OpenSandbox sandbox %s is %s (%s)", ErrSessionNotFound, sandboxID, info.Status.State, info.Status.Reason)
	case opensandbox.StatePending, opensandbox.StateRunning, opensandbox.StatePausing, opensandbox.StatePaused, opensandbox.StateFailed:
	}
	return nil
}

// renewConnection retries the renewal POST on the status codes reads retry on.
// SDK 1.2 stopped retrying a POST on a status code by default, since most
// writes are not safe to repeat. A renewal is: it sets an absolute expiry. And
// a transient 503 on the renewal after an execution would discard a live
// workspace.
func (p *OpenSandboxProvider) renewConnection() opensandbox.ConnectionConfig {
	connection := p.cfg.Connection
	if connection.Retry == nil {
		return connection
	}
	retry := *connection.Retry
	retry.RetryableStatusCodesNonIdempotent = retry.RetryableStatusCodes
	if len(retry.RetryableStatusCodesNonIdempotent) == 0 {
		retry.RetryableStatusCodesNonIdempotent = opensandbox.DefaultRetryConfig().RetryableStatusCodes
	}
	connection.Retry = &retry
	return connection
}

func (p *OpenSandboxProvider) ExecuteQuiescent(ctx context.Context, session *Session, executionRequest QuiescentExecution) (*sandboxcontract.ExecuteResponse, error) {
	timeout, err := executionRequest.validate()
	if err != nil {
		return nil, err
	}
	req := executionRequest.Request
	sandbox, err := p.connect(ctx, session)
	if err != nil {
		return nil, err
	}
	if err := p.verifyExecutionSupervisor(ctx, sandbox, executionRequest.Supervisor); err != nil {
		return nil, err
	}
	stdoutLimit, err := outputCaptureLimit(req.StdoutMaxBytes)
	if err != nil {
		return nil, err
	}
	stderrLimit, err := outputCaptureLimit(req.StderrMaxBytes)
	if err != nil {
		return nil, err
	}
	stdout := newBoundedOutput(stdoutLimit)
	stderr := newBoundedOutput(stderrLimit)
	statusPath, err := execsupervisor.StatusPath(uuid.NewString())
	if err != nil {
		return nil, err
	}
	command, err := execsupervisor.Invocation(
		executionRequest.Supervisor,
		statusPath,
		timeout,
		executionRequest.MaxFileBytes,
		req.CommandBody,
	)
	if err != nil {
		return nil, err
	}
	rootUID, rootGID := int32(0), int32(0)
	started := time.Now()
	providerExecution, err := sandbox.RunCommandWithOpts(ctx, opensandbox.RunCommandRequest{
		Command: command,
		Cwd:     WorkspaceRoot,
		Timeout: int64((timeout + supervisorCleanupGraceSeconds) * 1000),
		UID:     &rootUID,
		GID:     &rootGID,
	}, &opensandbox.ExecutionHandlers{
		SkipAccumulation: true,
		OnStdout: func(message opensandbox.OutputMessage) error {
			stdout.WriteMessage(message.Text)
			return nil
		},
		OnStderr: func(message opensandbox.OutputMessage) error {
			stderr.WriteMessage(message.Text)
			return nil
		},
	})
	if err != nil {
		return nil, mapOpenSandboxError(err)
	}
	if providerExecution.ExitCode == nil || *providerExecution.ExitCode != 0 || providerExecution.Error != nil {
		return nil, fmt.Errorf("OpenSandbox execution supervisor did not complete cleanly")
	}
	statusCtx, cancelStatus := context.WithTimeout(context.WithoutCancel(ctx), providerCleanupTimeout)
	status, statusErr := p.readExecutionStatus(statusCtx, sandbox, statusPath, executionRequest.Supervisor)
	cleanupErr := mapOpenSandboxError(sandbox.DeleteFiles(statusCtx, []string{statusPath}))
	cancelStatus()
	if cleanupErr != nil && !errors.Is(cleanupErr, ErrFileNotFound) {
		cleanupErr = fmt.Errorf("delete OpenSandbox execution status: %w", cleanupErr)
	} else {
		cleanupErr = nil
	}
	if statusErr != nil || cleanupErr != nil {
		return nil, errors.Join(statusErr, cleanupErr)
	}

	result := &sandboxcontract.ExecuteResponse{ExecutionTimeMs: time.Since(started).Milliseconds()}
	if providerExecution.Complete != nil && providerExecution.Complete.ExecutionTime > 0 {
		result.ExecutionTimeMs = providerExecution.Complete.ExecutionTime
	}
	result.ExitCode = status.ChildExitCode
	result.Stdout = stdout.String()
	result.Stderr = stderr.String()
	result.StdoutTruncated = stdout.Truncated()
	result.StderrTruncated = stderr.Truncated()
	result.Artifacts, err = p.artifacts(ctx, sandbox, req.ArtifactPaths)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (p *OpenSandboxProvider) verifyExecutionSupervisor(
	ctx context.Context,
	sandbox *opensandbox.Sandbox,
	expected execsupervisor.Attestation,
) error {
	if err := expected.Validate(); err != nil {
		return err
	}
	info, err := sandbox.GetFileInfo(ctx, expected.Path)
	if err != nil {
		return fmt.Errorf("inspect OpenSandbox execution supervisor: %w", mapOpenSandboxError(err))
	}
	file, ok := openSandboxFileInfo(info, expected.Path)
	if !ok || file.Type != "file" || file.Size <= 0 || file.Size > execsupervisor.MaxBinaryBytes {
		return fmt.Errorf("OpenSandbox execution supervisor metadata is invalid")
	}
	mode, err := openSandboxModeFromAPI(file.Mode)
	if err != nil || file.Owner != "root" || file.Group != "root" || mode.Perm()&0o022 != 0 || mode.Perm()&0o100 == 0 {
		return fmt.Errorf("OpenSandbox execution supervisor must be root-owned, executable, and not group/other writable")
	}
	reader, err := sandbox.DownloadFile(ctx, expected.Path, "")
	if err != nil {
		return fmt.Errorf("download OpenSandbox execution supervisor: %w", mapOpenSandboxError(err))
	}
	return verifySupervisorDownload(&FileDownload{Content: reader, Size: file.Size, Mode: mode}, expected)
}

func (p *OpenSandboxProvider) readExecutionStatus(
	ctx context.Context,
	sandbox *opensandbox.Sandbox,
	statusPath string,
	expected execsupervisor.Attestation,
) (execsupervisor.Status, error) {
	info, err := sandbox.GetFileInfo(ctx, statusPath)
	if err != nil {
		return execsupervisor.Status{}, fmt.Errorf("inspect OpenSandbox execution status: %w", mapOpenSandboxError(err))
	}
	file, ok := openSandboxFileInfo(info, statusPath)
	if !ok || file.Type != "file" || file.Owner != "root" || file.Group != "root" || file.Mode != 600 {
		return execsupervisor.Status{}, fmt.Errorf("OpenSandbox execution status is not a root-owned 0600 file")
	}
	reader, err := sandbox.DownloadFile(ctx, statusPath, "")
	if err != nil {
		return execsupervisor.Status{}, fmt.Errorf("download OpenSandbox execution status: %w", mapOpenSandboxError(err))
	}
	return decodeSupervisorStatusDownload(&FileDownload{Content: reader, Size: file.Size, Mode: 0o600}, expected)
}

func openSandboxFileInfo(files map[string]opensandbox.FileInfo, requested string) (opensandbox.FileInfo, bool) {
	file, ok := files[requested]
	if !ok && len(files) == 1 {
		for _, candidate := range files {
			file, ok = candidate, true
		}
	}
	return file, ok
}

func (p *OpenSandboxProvider) PutFile(ctx context.Context, session *Session, transfer FileUpload, content io.Reader) error {
	sandbox, err := p.connect(ctx, session)
	if err != nil {
		return err
	}
	apiMode, err := openSandboxModeToAPI(transfer.Mode)
	if err != nil {
		return err
	}
	tempPath, err := stagingPath(transfer.Path)
	if err != nil {
		return err
	}
	if err := mapOpenSandboxError(sandbox.UploadFile(ctx, content, opensandbox.UploadFileOptions{
		FileName: path.Base(tempPath),
		Metadata: opensandbox.FileMetadata{Path: tempPath, Mode: apiMode},
	})); err != nil {
		return err
	}
	if err := p.verifyOpenSandboxUpload(ctx, sandbox, tempPath, transfer); err != nil {
		return p.cleanupOpenSandboxStaging(tempPath, sandbox, err)
	}
	if err := commitOpenSandboxFile(ctx, sandbox, tempPath, transfer.Path, apiMode); err != nil {
		return p.cleanupOpenSandboxStaging(
			tempPath,
			sandbox,
			fmt.Errorf("atomic OpenSandbox file commit: %w", mapOpenSandboxError(err)),
		)
	}
	return nil
}

// openSandboxFiles is the part of the sandbox's file API a commit uses.
type openSandboxFiles interface {
	GetFileInfo(ctx context.Context, path string) (map[string]opensandbox.FileInfo, error)
	DeleteFiles(ctx context.Context, paths []string) error
	MoveFiles(ctx context.Context, req opensandbox.MoveRequest) error
	SetPermissions(ctx context.Context, req opensandbox.PermissionsRequest) error
}

// commitOpenSandboxFile moves the staged file to dest. OpenSandbox refuses to
// move onto an existing path, and a put replaces what is there, so a file
// already at dest is deleted first. execd writes as root; the file and the
// folders made for it are then given to the workspace's owner, the user
// commands run as, so the agent's shell can read and change them.
func commitOpenSandboxFile(ctx context.Context, sandbox openSandboxFiles, tempPath, dest string, mode int) error {
	info, err := sandbox.GetFileInfo(ctx, dest)
	var apiErr *opensandbox.APIError
	switch {
	case err == nil:
		file, ok := openSandboxFileInfo(info, dest)
		if ok && file.Type != "file" {
			return fmt.Errorf("%s exists and is not a file", dest)
		}
		if err := sandbox.DeleteFiles(ctx, []string{dest}); err != nil {
			return fmt.Errorf("replace %s: %w", dest, mapOpenSandboxError(err))
		}
	case !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound:
		return fmt.Errorf("inspect %s: %w", dest, mapOpenSandboxError(err))
	}
	if err := mapOpenSandboxError(sandbox.MoveFiles(ctx, opensandbox.MoveRequest{{Src: tempPath, Dest: dest}})); err != nil {
		return err
	}
	return giveToWorkspaceOwner(ctx, sandbox, dest, mode)
}

func giveToWorkspaceOwner(ctx context.Context, sandbox openSandboxFiles, dest string, mode int) error {
	info, err := sandbox.GetFileInfo(ctx, WorkspaceRoot)
	if err != nil {
		return fmt.Errorf("inspect %s: %w", WorkspaceRoot, mapOpenSandboxError(err))
	}
	root, ok := openSandboxFileInfo(info, WorkspaceRoot)
	if !ok || root.Owner == "" || root.Owner == "root" {
		return nil
	}
	perms := opensandbox.PermissionsRequest{dest: {Owner: root.Owner, Group: root.Group, Mode: mode}}
	for dir := path.Dir(dest); strings.HasPrefix(dir, WorkspaceRoot+"/"); dir = path.Dir(dir) {
		perms[dir] = opensandbox.Permission{Owner: root.Owner, Group: root.Group, Mode: 755}
	}
	if err := sandbox.SetPermissions(ctx, perms); err != nil {
		return fmt.Errorf("give %s to %s: %w", dest, root.Owner, mapOpenSandboxError(err))
	}
	return nil
}

func (p *OpenSandboxProvider) verifyOpenSandboxUpload(
	ctx context.Context,
	sandbox *opensandbox.Sandbox,
	tempPath string,
	transfer FileUpload,
) error {
	info, err := sandbox.GetFileInfo(ctx, tempPath)
	if err != nil {
		return fmt.Errorf("inspect staged OpenSandbox file: %w", mapOpenSandboxError(err))
	}
	file, ok := info[tempPath]
	if !ok && len(info) == 1 {
		for _, candidate := range info {
			file = candidate
			ok = true
		}
	}
	if !ok || file.Type != "file" || file.Size != transfer.Size {
		return fmt.Errorf("staged OpenSandbox file metadata did not match the upload contract")
	}
	reader, err := sandbox.DownloadFile(ctx, tempPath, "")
	if err != nil {
		return fmt.Errorf("verify staged OpenSandbox file: %w", mapOpenSandboxError(err))
	}
	hasher := sha256.New()
	written, copyErr := io.Copy(hasher, reader)
	closeErr := reader.Close()
	if copyErr != nil || closeErr != nil {
		return errors.Join(copyErr, closeErr)
	}
	if written != transfer.Size || hex.EncodeToString(hasher.Sum(nil)) != transfer.SHA256 {
		return fmt.Errorf("staged OpenSandbox file content did not match the upload contract")
	}
	return nil
}

func (p *OpenSandboxProvider) cleanupOpenSandboxStaging(
	tempPath string,
	sandbox *opensandbox.Sandbox,
	operationErr error,
) error {
	cleanupCtx, cancel := context.WithTimeout(context.Background(), providerCleanupTimeout)
	defer cancel()
	cleanupErr := mapOpenSandboxError(sandbox.DeleteFiles(cleanupCtx, []string{tempPath}))
	if cleanupErr != nil {
		cleanupErr = fmt.Errorf("delete staged OpenSandbox file: %w", cleanupErr)
	}
	return errors.Join(operationErr, cleanupErr)
}

func (p *OpenSandboxProvider) OpenFile(ctx context.Context, session *Session, remotePath string) (*FileDownload, error) {
	sandbox, err := p.connect(ctx, session)
	if err != nil {
		return nil, err
	}
	info, err := sandbox.GetFileInfo(ctx, remotePath)
	if err != nil {
		var apiErr *opensandbox.APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
			return nil, fmt.Errorf("%w: %v", ErrFileNotFound, err) //nolint:errorlint // one identity; the cause is detail
		}
		return nil, mapOpenSandboxError(err)
	}
	file, ok := info[remotePath]
	if !ok && len(info) == 1 {
		for _, candidate := range info {
			file = candidate
			ok = true
		}
	}
	if !ok || file.Size < 0 {
		return nil, fmt.Errorf("OpenSandbox returned no valid metadata for %s", remotePath)
	}
	reader, err := sandbox.DownloadFile(ctx, remotePath, "")
	if err != nil {
		var apiErr *opensandbox.APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
			return nil, fmt.Errorf("%w: %v", ErrFileNotFound, err) //nolint:errorlint // one identity; the cause is detail
		}
		return nil, mapOpenSandboxError(err)
	}
	mode, err := openSandboxModeFromAPI(file.Mode)
	if err != nil {
		_ = reader.Close()
		return nil, fmt.Errorf("OpenSandbox returned invalid file mode for %s: %w", remotePath, err)
	}
	return &FileDownload{Content: reader, Size: file.Size, Mode: mode}, nil
}

func (p *OpenSandboxProvider) ListFiles(ctx context.Context, session *Session, remotePrefix string) ([]string, error) {
	sandbox, err := p.connect(ctx, session)
	if err != nil {
		return nil, err
	}
	files, err := sandbox.ListDirectoryWithDepth(ctx, remotePrefix, 64)
	if err != nil {
		return nil, mapOpenSandboxError(err)
	}
	result := make([]string, 0, len(files))
	for _, file := range files {
		if file.Type == "file" || file.Type == "" {
			result = append(result, file.Path)
		}
	}
	sort.Strings(result)
	return result, nil
}

func (p *OpenSandboxProvider) AuditWorkspace(ctx context.Context, session *Session) (WorkspaceUsage, error) {
	sandbox, err := p.connect(ctx, session)
	if err != nil {
		return WorkspaceUsage{}, err
	}
	return auditWorkspaceFilesystem(ctx, p.Name(), WorkspaceRoot, func(ctx context.Context, directory string) ([]workspaceEntry, error) {
		files, err := sandbox.ListDirectoryWithDepth(ctx, directory, 1)
		if err != nil {
			return nil, mapOpenSandboxError(err)
		}
		entries := make([]workspaceEntry, 0, len(files))
		for _, file := range files {
			kind := workspaceEntryKind(0)
			switch file.Type {
			case "file":
				kind = workspaceEntryFile
			case "directory", "dir":
				kind = workspaceEntryDirectory
			case "symlink", "link":
				kind = workspaceEntrySymlink
			}
			entries = append(entries, workspaceEntry{Path: file.Path, Kind: kind, Size: file.Size})
		}
		return entries, nil
	})
}

func (p *OpenSandboxProvider) Delete(ctx context.Context, session *Session) error {
	if session == nil || session.ID == "" {
		return fmt.Errorf("OpenSandbox session identity is required")
	}
	return mapOpenSandboxError(opensandbox.NewSandboxManager(p.cfg.Connection).KillSandbox(ctx, session.ID))
}

func (p *OpenSandboxProvider) List(ctx context.Context, workspaceID string) ([]SandboxStatus, error) {
	if workspaceID == "" {
		return nil, fmt.Errorf("workspace_id is required")
	}
	return p.listInventory(ctx, workspaceID)
}

func (p *OpenSandboxProvider) ListAllocations(ctx context.Context) ([]SandboxStatus, string, error) {
	items, err := p.listInventory(ctx, "")
	return items, "validated_allocation_metadata", err
}

func (p *OpenSandboxProvider) listInventory(ctx context.Context, workspaceID string) ([]SandboxStatus, error) {
	metadataFilter := map[string]string{}
	if workspaceID != "" {
		metadataFilter["agentarea.workspace_id"] = workspaceID
	}
	manager := opensandbox.NewSandboxManager(p.cfg.Connection)
	result := make([]SandboxStatus, 0)
	for page := 1; page <= maxOpenSandboxInventoryPages; page++ {
		response, err := manager.ListSandboxInfos(ctx, opensandbox.ListOptions{
			Metadata: metadataFilter,
			Page:     page,
			PageSize: 100,
		})
		if err != nil {
			return nil, mapOpenSandboxError(err)
		}
		for _, info := range response.Items {
			if info.Status.State == opensandbox.StateTerminated {
				continue
			}
			metadata := info.Metadata
			if workspaceID == "" && (metadata["agentarea.workspace_id"] == "" || metadata["agentarea.provisioning_id"] == "") {
				continue
			}
			if workspaceID != "" && metadata["agentarea.workspace_id"] != workspaceID {
				return nil, fmt.Errorf("OpenSandbox inventory returned sandbox %s outside workspace scope", info.ID)
			}
			if metadata["agentarea.provisioning_id"] == "" {
				return nil, fmt.Errorf("OpenSandbox inventory sandbox %s has no provisioning identity", info.ID)
			}
			taskID := metadata["agentarea.task_id"]
			if err := workspace.ValidateIdentifier("task_id", taskID); err != nil {
				return nil, fmt.Errorf("OpenSandbox inventory sandbox %s has invalid task identity: %w", info.ID, err)
			}
			expectedMetadata := map[string]string{
				"agentarea.isolation":        p.cfg.Isolation,
				"agentarea.resource_cpu":     p.cfg.ResourceCPU,
				"agentarea.resource_memory":  p.cfg.ResourceMemory,
				"agentarea.resource_storage": p.cfg.ResourceStorage,
				"agentarea.egress_mode":      p.cfg.EgressMode,
			}
			for name, expected := range expectedMetadata {
				if metadata[name] != expected {
					return nil, fmt.Errorf("OpenSandbox inventory sandbox %s has untrusted %s metadata", info.ID, name)
				}
			}
			result = append(result, SandboxStatus{
				ID:          info.ID,
				Provider:    p.Name(),
				WorkspaceID: metadata["agentarea.workspace_id"],
				TaskID:      taskID,
				State:       strings.ToLower(string(info.Status.State)),
				CreatedAt:   info.CreatedAt,
				ExpiresAt:   info.ExpiresAt,
				Resources:   openSandboxInventoryResources(metadata),
				Isolation:   metadata["agentarea.isolation"],
			})
		}
		if !response.Pagination.HasNextPage {
			sort.Slice(result, func(i, j int) bool {
				return result[i].CreatedAt.After(result[j].CreatedAt)
			})
			return result, nil
		}
	}
	return nil, fmt.Errorf("OpenSandbox inventory exceeded %d pages", maxOpenSandboxInventoryPages)
}

func (p *OpenSandboxProvider) connect(ctx context.Context, session *Session) (*opensandbox.Sandbox, error) {
	sandbox, err := opensandbox.ConnectSandbox(ctx, p.cfg.Connection, session.ID)
	if err != nil {
		return nil, mapOpenSandboxError(err)
	}
	return sandbox, nil
}

func (p *OpenSandboxProvider) artifacts(ctx context.Context, sandbox *opensandbox.Sandbox, paths []string) ([]sandboxcontract.SandboxArtifact, error) {
	artifacts := make([]sandboxcontract.SandboxArtifact, 0, len(paths))
	for _, requested := range paths {
		remotePath, err := sandboxPath(requested)
		if err != nil {
			return nil, err
		}
		info, err := sandbox.GetFileInfo(ctx, remotePath)
		if err != nil {
			artifacts = append(artifacts, sandboxcontract.SandboxArtifact{Path: requested, Error: mapOpenSandboxError(err).Error()})
			continue
		}
		file, ok := info[remotePath]
		if !ok && len(info) == 1 {
			for _, candidate := range info {
				file = candidate
				ok = true
			}
		}
		if !ok || file.Type != "file" || file.Size < 0 {
			artifacts = append(artifacts, sandboxcontract.SandboxArtifact{Path: requested, Error: "artifact metadata is invalid"})
			continue
		}
		artifacts = append(artifacts, sandboxcontract.SandboxArtifact{
			Path: requested,
			Name: path.Base(requested),
			Size: file.Size,
		})
	}
	return artifacts, nil
}

func mapOpenSandboxError(err error) error {
	if err == nil {
		return nil
	}
	var apiErr *opensandbox.APIError
	if errors.As(err, &apiErr) {
		if apiErr.StatusCode == http.StatusNotFound {
			return fmt.Errorf("%w: %v", ErrSessionNotFound, err) //nolint:errorlint // one identity; the cause is detail
		}
	}
	return err
}

func openSandboxNetworkPolicy(allowInternet bool) *opensandbox.NetworkPolicy {
	defaultAction := "deny"
	if allowInternet {
		defaultAction = "allow"
	}
	return &opensandbox.NetworkPolicy{DefaultAction: defaultAction}
}

// OpenSandbox's execd API represents POSIX permissions as decimal integers
// whose digits are octal (for example 600 and 755), not as the integer value of
// Go's fs.FileMode (384 and 493 respectively). Keep that wire-format quirk at
// the adapter boundary so the provider-neutral runtime continues to use real
// permission bits.
func openSandboxModeToAPI(mode fs.FileMode) (int, error) {
	normalized, err := normalizeFileMode(mode)
	if err != nil {
		return 0, err
	}
	value, err := strconv.Atoi(strconv.FormatUint(uint64(normalized.Perm()), 8))
	if err != nil {
		return 0, fmt.Errorf("encode OpenSandbox file mode: %w", err)
	}
	return value, nil
}

func openSandboxModeFromAPI(mode int) (fs.FileMode, error) {
	if mode < 0 {
		return 0, fmt.Errorf("file mode must be non-negative")
	}
	value, err := strconv.ParseUint(strconv.Itoa(mode), 8, 32)
	if err != nil || value > 0o777 {
		return 0, fmt.Errorf("file mode %d is not a three-digit octal permission", mode)
	}
	return fs.FileMode(value), nil
}
