// Package authn is the cluster adapter of kernel/authn: every way a caller
// is authenticated today, with Python's resolution order, refusals and
// resulting principal (auth/dependencies.py).
//
// Token order (_verify_token): a turn token (header kid agentarea-turn),
// then an API key (sk_aa_, or aat_ before it), then a Kratos session JWT (ES256, static JWKS),
// then a Hydra OAuth JWT (RS256, Hydra's JWKS) when Kratos refuses or cannot
// be built. Only the Authorization bearer header is read.
package authn

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	port "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
)

// APIKey is the api_keys row authentication reads. AgentID is empty when
// null; ExpiresAt and LastAccessedAt are naive UTC.
type APIKey struct {
	ID             string
	WorkspaceID    string
	CreatedBy      string
	IsActive       bool
	ExpiresAt      *time.Time
	LastAccessedAt *time.Time
	AgentID        string
	ModelsOnly     bool
}

// Workspace is the workspaces row authentication reads.
type Workspace struct {
	ID          string
	Slug        string
	OwnerUserID string
}

// Store is the database access authentication needs; the cluster
// implementation is authn/store over the primary (write) pool, since a key
// revoked a moment ago must not pass on a lagging replica.
type Store interface {
	// APIKeyByHash finds a key of any workspace by its token_hash.
	APIKeyByHash(ctx context.Context, tokenHash string) (APIKey, bool, error)
	// RecordAPIKeyUse adds uses to access_count and stamps last_accessed_at.
	RecordAPIKeyUse(ctx context.Context, keyID string, uses int, at time.Time) error
	port.Blocks
	port.Archives
	WorkspaceByID(ctx context.Context, id string) (Workspace, bool, error)
	WorkspaceBySlug(ctx context.Context, slug string) (Workspace, bool, error)
	// OwnedOrNamed is the workspaces userID owns plus the one slug or id
	// names (either may be empty), oldest first.
	OwnedOrNamed(ctx context.Context, userID, slug, id string) ([]Workspace, error)
}

// Graph is the membership graph: Workspace#members, and whether a member
// reads the workspace's root project.
type Graph interface {
	authz.Checker
	authz.BatchChecker
	authz.Reader
}

// Reach is the authorization extension's extra reach
// (AuthorizationService.get_accessible_workspaces); nil grants nothing.
type Reach interface {
	AccessibleWorkspaces(ctx context.Context, p port.Principal) ([]string, error)
}

// Deps are the adapters the gate uses.
type Deps struct {
	Store Store
	Graph Graph
	// LiveTurns is required when the gateway secret is set.
	LiveTurns port.LiveTurns
	Reach     Reach
	// HTTP fetches Hydra's JWKS; nil uses a client that follows no redirects.
	HTTP *http.Client
	Now  func() time.Time
	Log  *slog.Logger
}

// apiKeyUseWriteInterval bounds use-count writes per key (API_KEY_USE_WRITE_INTERVAL).
const apiKeyUseWriteInterval = 60 * time.Second

// Gate implements kernel authn.Gate.
type Gate struct {
	store     Store
	graph     Graph
	live      port.LiveTurns
	reach     Reach
	kratos    *kratos
	hydra     *hydra
	turnKey   []byte
	challenge string
	now       func() time.Time
	log       *slog.Logger

	usesMu sync.Mutex
	// uses counted but not written yet, by key id; they ride with the key's next write.
	uses map[string]int
}

var _ port.Gate = (*Gate)(nil)

// New builds the gate.
func New(cfg Config, d Deps) (*Gate, error) {
	if d.Store == nil || d.Graph == nil {
		return nil, errors.New("authn: Store and Graph are required")
	}
	if err := checkHydraURL(cfg.HydraURL); err != nil {
		return nil, fmt.Errorf("authn: AGENTAREA_AUTH_HYDRA_URL %w", err)
	}
	if cfg.GatewaySecret != "" && d.LiveTurns == nil {
		return nil, errors.New("authn: live runner turns are kept in Redis; LiveTurns is required when AGENTAREA_MCP_GATEWAY_SECRET is set")
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.HTTP == nil {
		d.HTTP = newJWKSClient()
	}
	g := &Gate{
		store:     d.Store,
		graph:     d.Graph,
		live:      d.LiveTurns,
		reach:     d.Reach,
		kratos:    newKratos(cfg),
		hydra:     newHydra(cfg, d.HTTP, d.Log),
		challenge: port.Challenge(cfg.APIURL),
		now:       d.Now,
		log:       d.Log,
		uses:      map[string]int{},
	}
	if cfg.GatewaySecret != "" {
		tokens, err := NewTurnTokens(cfg.GatewaySecret, d.Now)
		if err != nil {
			return nil, err
		}
		g.turnKey = tokens.key
	}
	return g, nil
}

func (g *Gate) unauthorized(detail string) *port.Error {
	return &port.Error{Status: http.StatusUnauthorized, Detail: detail, WWWAuthenticate: g.challenge}
}

func forbidden(detail string) *port.Error {
	return &port.Error{Status: http.StatusForbidden, Detail: detail}
}

// Authenticate is authenticate_principal. It verifies the token each call:
// the HTTP edge calls it once per request and keeps the principal in the
// context, so an API key use is counted once.
func (g *Gate) Authenticate(ctx context.Context, r *http.Request) (port.Principal, error) {
	token, ok := port.BearerToken(r)
	if !ok {
		return port.Principal{}, g.unauthorized(port.DetailMissingCredentials)
	}
	p, err := g.Verify(ctx, token)
	if err != nil {
		return port.Principal{}, err
	}
	if p.Credential != nil && !p.Credential.Reaches(port.SurfaceAPI) {
		return port.Principal{}, g.insufficientScope(port.OAuthScopeAPI)
	}
	return p, nil
}

// insufficientScope is RFC 6750's 403 for a valid token that lacks scope.
func (g *Gate) insufficientScope(scope string) *port.Error {
	challenge := g.challenge + `, error="insufficient_scope", scope="` + scope + `"`
	return &port.Error{Status: http.StatusForbidden, Detail: port.DetailInsufficientScope, WWWAuthenticate: challenge}
}

// Verify is _verify_token, its outcome named in the request's log line.
func (g *Gate) Verify(ctx context.Context, token string) (port.Principal, error) {
	p, err := g.verify(ctx, token)
	if err == nil {
		by := httpx.Actor{UserID: p.UserID, WorkspaceID: p.BoundWorkspaceID, ClientID: p.ClientID}
		if p.Credential != nil {
			by.CredentialKind, by.KeyID = string(p.Credential.Kind), p.Credential.KeyID
		}
		httpx.NoteActor(ctx, by)
		err = g.refuseBlocked(ctx, p.UserID)
	}
	if err == nil && p.BoundWorkspaceID != "" {
		err = g.refuseArchived(ctx, p.BoundWorkspaceID)
	}
	if err != nil {
		if refused, ok := errors.AsType[*port.Error](err); ok {
			httpx.NoteRefused(ctx, refused.Detail)
		}
		return port.Principal{}, err
	}
	return p, nil
}

// refuseBlocked asks on every request: a session or OAuth token is valid by
// its signature alone until it expires, whatever became of its owner.
func (g *Gate) refuseBlocked(ctx context.Context, userID string) error {
	blocked, err := g.store.Blocked(ctx, userID)
	if err != nil {
		return fmt.Errorf("is the caller blocked: %w", err)
	}
	if blocked {
		return g.unauthorized(port.DetailBlocked)
	}
	return nil
}

// refuseArchived refuses a credential bound to an archived workspace.
func (g *Gate) refuseArchived(ctx context.Context, workspaceID string) error {
	archived, err := port.Archived(ctx, g.store, workspaceID)
	if err != nil {
		return fmt.Errorf("is the workspace archived: %w", err)
	}
	if archived {
		return workspaceArchived()
	}
	return nil
}

func workspaceArchived() error {
	return &port.Error{Status: http.StatusForbidden, Detail: port.DetailWorkspaceArchived, Code: port.CodeWorkspaceArchived}
}

func (g *Gate) verify(ctx context.Context, token string) (port.Principal, error) {
	if isTurnToken(token) {
		p, ok, err := g.verifyTurn(ctx, token)
		if err != nil {
			return port.Principal{}, err
		}
		if !ok {
			return port.Principal{}, g.unauthorized(port.DetailTurnEnded)
		}
		return p, nil
	}
	if port.IsAPIKey(token) {
		p, ok, err := g.verifyAPIKey(ctx, token)
		if err != nil {
			return port.Principal{}, err
		}
		if !ok {
			return port.Principal{}, g.unauthorized(port.DetailInvalidAPIKey)
		}
		return p, nil
	}

	now := g.now()
	result, kratosErr := g.kratos.verify(token, unixSeconds(now))
	if kratosErr != nil {
		p, err := g.hydra.try(ctx, token, now)
		if err != nil {
			return port.Principal{}, err
		}
		if p != nil {
			return *p, nil
		}
		g.log.Error("Unexpected error during authentication", "error", kratosErr.Error())
		return port.Principal{}, &port.Error{Status: http.StatusInternalServerError, Detail: port.DetailAuthInternal}
	}
	if result.authenticated() {
		return port.Principal{
			UserID:     result.userID,
			Email:      result.email,
			Credential: &port.Credential{Kind: port.KindSession, Surface: port.SurfaceAPI},
		}, nil
	}
	p, err := g.hydra.try(ctx, token, now)
	if err != nil {
		return port.Principal{}, err
	}
	if p != nil {
		return *p, nil
	}
	g.log.Warn("Authentication failed", "error", result.error)
	detail := result.error
	if detail == "" {
		detail = port.DetailInvalidToken
	}
	return port.Principal{}, g.unauthorized(detail)
}

func userSubject(userID string) string {
	if strings.HasPrefix(userID, "User:") {
		return userID
	}
	return "User:" + userID
}

// ownsWorkspace is is_workspace_owner: the personal workspace, or a row owned.
func (g *Gate) ownsWorkspace(ctx context.Context, userID, workspaceID string) (bool, error) {
	if workspaceID == userID {
		return true, nil
	}
	ws, found, err := g.store.WorkspaceByID(ctx, workspaceID)
	if err != nil {
		return false, err
	}
	return found && ws.OwnerUserID == userID, nil
}

// memberOrOwner reports whether userID still belongs to the workspace. A graph
// that cannot say is an error, not a refusal: the credential may be good.
func (g *Gate) memberOrOwner(ctx context.Context, userID, workspaceID string) (bool, error) {
	owned, err := g.ownsWorkspace(ctx, userID, workspaceID)
	if err != nil || owned {
		return owned, err
	}
	ok, err := g.graph.Check(ctx, userSubject(userID), "members", "Workspace", workspaceID)
	if err != nil {
		return false, fmt.Errorf("check membership: %w", err)
	}
	return ok, nil
}

// verifyAPIKey is _validate_api_key: a key is only as good as its creator's
// current membership of the key's workspace.
func (g *Gate) verifyAPIKey(ctx context.Context, token string) (port.Principal, bool, error) {
	if !port.WellFormedAPIKey(token) {
		return port.Principal{}, false, nil
	}
	key, found, err := g.store.APIKeyByHash(ctx, port.HashAPIKey(token))
	if err != nil {
		return port.Principal{}, false, err
	}
	if !found || !key.IsActive {
		return port.Principal{}, false, nil
	}
	if key.ExpiresAt != nil && !g.now().UTC().Before(*key.ExpiresAt) {
		return port.Principal{}, false, nil
	}
	member, err := g.memberOrOwner(ctx, key.CreatedBy, key.WorkspaceID)
	if err != nil {
		return port.Principal{}, false, err
	}
	if !member {
		g.log.Warn("API key refused: its owner is not a member of its workspace",
			"key_id", key.ID, "user_id", key.CreatedBy, "workspace_id", key.WorkspaceID)
		return port.Principal{}, false, nil
	}
	if key.CreatedBy == "" {
		return port.Principal{}, false, port.ErrNoPrincipal
	}
	g.recordAPIKeyUse(ctx, key.ID, key.LastAccessedAt)
	return port.Principal{
		UserID:           key.CreatedBy,
		BoundWorkspaceID: key.WorkspaceID,
		BoundAgentID:     key.AgentID,
		ModelsOnly:       key.ModelsOnly,
		Credential:       &port.Credential{Kind: port.KindAPIKey, KeyID: key.ID, Surface: port.SurfaceAPI},
	}, true, nil
}

// recordAPIKeyUse is _record_api_key_use: count one use, write at most once
// per interval; a failed write keeps its uses for the next one.
func (g *Gate) recordAPIKeyUse(ctx context.Context, keyID string, lastWritten *time.Time) {
	now := g.now().UTC()
	g.usesMu.Lock()
	g.uses[keyID]++
	if lastWritten != nil && now.Sub(*lastWritten) < apiKeyUseWriteInterval {
		g.usesMu.Unlock()
		return
	}
	uses := g.uses[keyID]
	delete(g.uses, keyID)
	g.usesMu.Unlock()
	if err := g.store.RecordAPIKeyUse(ctx, keyID, uses, now); err != nil {
		g.usesMu.Lock()
		g.uses[keyID] += uses
		g.usesMu.Unlock()
		g.log.Warn("Could not record use of API key", "key_id", keyID, "error", err.Error())
	}
}

// verifyTurn is _validate_turn_token: the turn must be live and the person
// it acts under still a member of the workspace.
func (g *Gate) verifyTurn(ctx context.Context, token string) (port.Principal, bool, error) {
	claims, ok, err := decodeTurn(token, g.turnKey, unixSeconds(g.now()))
	if err != nil || !ok {
		return port.Principal{}, false, err
	}
	if g.live == nil {
		return port.Principal{}, false, errors.New("live runner turns are kept in Redis; none is configured")
	}
	alive, err := g.live.Alive(ctx, claims.TurnID)
	if err != nil {
		return port.Principal{}, false, err
	}
	if !alive {
		g.log.Info("Refused the token of a turn that is over", "turn_id", claims.TurnID, "task_id", claims.TaskID)
		return port.Principal{}, false, nil
	}
	agent := claims.ActorType == port.SubjectAgent
	userID := claims.ActorID
	if agent {
		userID = claims.OnBehalfOf
	}
	member, err := g.memberOrOwner(ctx, userID, claims.WorkspaceID)
	if err != nil {
		return port.Principal{}, false, err
	}
	if !member {
		g.log.Warn("Turn token refused: its user is not a member of the workspace",
			"turn_id", claims.TurnID, "task_id", claims.TaskID, "user_id", userID, "workspace_id", claims.WorkspaceID)
		return port.Principal{}, false, nil
	}
	if userID == "" {
		return port.Principal{}, false, port.ErrNoPrincipal
	}
	p := port.Principal{
		UserID:           userID,
		BoundWorkspaceID: claims.WorkspaceID,
		BoundTaskID:      claims.TaskID,
		TurnClientID:     claims.ClientID,
		TurnAgentID:      claims.AgentID,
		Credential:       &port.Credential{Kind: port.KindTurn, KeyID: claims.TurnID, Surface: port.SurfaceAPI},
	}
	if agent {
		p.Subject = &port.Subject{Kind: port.SubjectAgent, ID: claims.ActorID}
	}
	return p, true, nil
}

// memberWorkspaceIDs is the workspaces the graph names userID a member of. A
// graph that cannot say fails the request: an outage must not read as the
// person having left their workspaces (ADR-0070).
func (g *Gate) memberWorkspaceIDs(ctx context.Context, userID string) ([]string, error) {
	tuples, err := g.graph.Read(ctx, authz.Query{Type: "Workspace", Relation: "members", User: userSubject(userID)})
	if err != nil {
		return nil, fmt.Errorf("read workspace memberships: %w", err)
	}
	out := make([]string, 0, len(tuples))
	for _, t := range tuples {
		if t.ObjectType() == "Workspace" && t.Relation == "members" {
			out = append(out, t.ObjectID())
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// ownedAndNamed is _owned_and_named_workspaces; database errors propagate.
func (g *Gate) ownedAndNamed(ctx context.Context, userID, slug, id string) ([]Workspace, *Workspace, error) {
	rows, err := g.store.OwnedOrNamed(ctx, userID, slug, id)
	if err != nil {
		return nil, nil, err
	}
	var owned []Workspace
	var named *Workspace
	for i, w := range rows {
		if w.OwnerUserID == userID {
			owned = append(owned, w)
		}
		if named == nil && ((slug != "" && w.Slug == slug) || (id != "" && w.ID == id)) {
			named = &rows[i]
		}
	}
	return owned, named, nil
}

// resolveAccess is _resolve_access: fills p's reach and returns the
// workspace slug or id names, reachable or not. A member who does not read the
// workspace's root project reaches it by folders only (FolderWorkspaces); an
// archived workspace is reached by nobody, and naming one of p's is refused; a
// graph that cannot say fails the request, never admits the workspace.
func (g *Gate) resolveAccess(ctx context.Context, p *port.Principal, slug, id string) (*Workspace, error) {
	if p.BoundTaskID != "" {
		_, named, err := g.ownedAndNamed(ctx, p.UserID, slug, id)
		if err != nil {
			return nil, err
		}
		p.AccessibleWorkspaces = []string{p.BoundWorkspaceID}
		p.AdminWorkspaces = []string{}
		p.FolderWorkspaces = []string{}
		return named, nil
	}
	extra := []string{}
	if g.reach != nil {
		var err error
		extra, err = g.reach.AccessibleWorkspaces(ctx, *p)
		if err != nil {
			return nil, err
		}
	}
	owned, named, err := g.ownedAndNamed(ctx, p.UserID, slug, id)
	if err != nil {
		return nil, err
	}
	ownedIDs := make([]string, 0, len(owned))
	for _, w := range owned {
		ownedIDs = append(ownedIDs, w.ID)
	}
	bound := p.GrantedWorkspaceIDs
	if p.BoundWorkspaceID != "" {
		bound = []string{p.BoundWorkspaceID}
	}
	keep := func(ids []string) []string {
		if bound == nil {
			return ids
		}
		out := []string{}
		for _, w := range ids {
			if slices.Contains(bound, w) {
				out = append(out, w)
			}
		}
		return out
	}
	memberIDs, err := g.memberWorkspaceIDs(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	var unchecked []string
	for _, m := range memberIDs {
		if !slices.Contains(extra, m) && !slices.Contains(ownedIDs, m) {
			unchecked = append(unchecked, m)
		}
	}
	readers, folders, err := g.splitByRootAccess(ctx, p.UserID, keep(unchecked))
	if err != nil {
		return nil, err
	}
	accessible := slices.Clone(extra)
	for _, m := range memberIDs {
		if (slices.Contains(ownedIDs, m) || slices.Contains(readers, m)) && !slices.Contains(accessible, m) {
			accessible = append(accessible, m)
		}
	}
	administered := make([]string, 0, len(owned))
	for _, w := range ownedIDs {
		administered = append(administered, w)
		if !slices.Contains(accessible, w) {
			accessible = append(accessible, w)
		}
	}
	if bound != nil {
		accessible, administered = keep(accessible), keep(administered)
	}
	if folders == nil || p.BoundAgentID != "" {
		folders = []string{}
	}
	if p.BoundAgentID != "" {
		accessible, administered = []string{}, []string{}
	}
	reached := slices.Concat(accessible, folders)
	archived, err := g.store.ArchivedWorkspaces(ctx, reached)
	if err != nil {
		return nil, fmt.Errorf("which workspaces are archived: %w", err)
	}
	if named != nil && slices.Contains(archived, named.ID) {
		return nil, workspaceArchived()
	}
	gone := func(id string) bool { return slices.Contains(archived, id) }
	p.AccessibleWorkspaces = slices.DeleteFunc(accessible, gone)
	p.AdminWorkspaces = slices.DeleteFunc(administered, gone)
	p.FolderWorkspaces = slices.DeleteFunc(folders, gone)
	return named, nil
}

// splitByRootAccess is which of workspaces the user reads the root project of
// and which not.
func (g *Gate) splitByRootAccess(ctx context.Context, userID string, workspaces []string) (readers, folders []string, err error) {
	if len(workspaces) == 0 {
		return nil, nil, nil
	}
	items := make([]authz.CheckItem, len(workspaces))
	for i, ws := range workspaces {
		items[i] = authz.CheckItem{Subject: userSubject(userID), Relation: authz.CanRead, ObjectType: authz.TypeProject, ObjectID: authz.RootProjectID(ws)}
	}
	answers, err := g.graph.BatchCheck(ctx, items)
	if err != nil {
		return nil, nil, fmt.Errorf("check root access: %w", err)
	}
	for i, ws := range workspaces {
		if answers[i] {
			readers = append(readers, ws)
		} else {
			folders = append(folders, ws)
		}
	}
	return readers, folders, nil
}

func refuseBound(p port.Principal) error {
	switch {
	case p.BoundAgentID != "":
		return forbidden(port.DetailAgentKeyRefused)
	case p.BoundTaskID != "":
		return forbidden(port.DetailTurnTokenRefused)
	case p.ModelsOnly:
		return forbidden(port.DetailModelsKeyRefused)
	}
	return nil
}

// Principal is get_principal.
func (g *Gate) Principal(ctx context.Context, p port.Principal) (port.Principal, error) {
	if err := refuseBound(p); err != nil {
		return port.Principal{}, err
	}
	if _, err := g.resolveAccess(ctx, &p, "", ""); err != nil {
		return port.Principal{}, err
	}
	return p, nil
}

func (g *Gate) forbiddenWorkspace(p port.Principal, reference string) error {
	g.log.Warn("Rejected workspace selection", "user_id", p.UserID, "requested", reference, "accessible", p.AccessibleWorkspaces)
	return forbidden(port.DetailNotAMember)
}

// admitAgentKey is _admit_agent_key: the key acts in its workspace only on
// a request bound to its agent.
func admitAgentKey(p *port.Principal, b *port.Binding) error {
	if b == nil || b.WorkspaceID != p.BoundWorkspaceID || b.AgentID != p.BoundAgentID {
		return forbidden(port.DetailAgentKeyRefused)
	}
	p.AccessibleWorkspaces = []string{b.WorkspaceID}
	p.AdminWorkspaces = []string{}
	return nil
}

// Caller is get_user_context.
func (g *Gate) Caller(ctx context.Context, p port.Principal, route port.Route) (port.Caller, error) {
	binding := route.Binding
	if route.HasWorkspaceRef {
		binding = nil
	}
	if p.BoundAgentID != "" {
		if err := admitAgentKey(&p, binding); err != nil {
			return port.Caller{}, err
		}
	}
	if p.BoundTaskID != "" && (!route.AdmitsTurnToken || route.TaskID != p.BoundTaskID) {
		return port.Caller{}, forbidden(port.DetailTurnTokenRefused)
	}
	if p.ModelsOnly && !route.Models {
		return port.Caller{}, forbidden(port.DetailModelsKeyRefused)
	}
	var workspaceID, workspaceSlug string
	if route.HasWorkspaceRef {
		ref := route.WorkspaceRef
		if !scope.ValidWorkspaceSlug(ref) {
			return port.Caller{}, &port.Error{Status: http.StatusUnprocessableEntity, Detail: port.DetailMalformedWorkspace}
		}
		slug, id := ref, ""
		if scope.IsUUIDShaped(ref) {
			slug, id = "", ref
		}
		named, err := g.resolveAccess(ctx, &p, slug, id)
		if err != nil {
			return port.Caller{}, err
		}
		if named == nil {
			return port.Caller{}, g.forbiddenWorkspace(p, ref)
		}
		workspaceID, workspaceSlug = named.ID, named.Slug
	} else {
		if route.Binding == nil {
			return port.Caller{}, port.ErrWorkspaceNotSelected
		}
		if p.AccessibleWorkspaces == nil {
			if _, err := g.resolveAccess(ctx, &p, "", ""); err != nil {
				return port.Caller{}, err
			}
		}
		workspaceID, workspaceSlug = route.Binding.WorkspaceID, route.Binding.WorkspaceSlug
	}
	ws, err := scope.NewWorkspace(workspaceID, workspaceSlug)
	if err != nil {
		return port.Caller{}, g.forbiddenWorkspace(p, workspaceSlug)
	}
	if p.ReachesByFolders(ws) && !route.PerObject {
		return port.Caller{}, &port.Error{Status: http.StatusForbidden, Detail: port.DetailWorkspaceScope, Code: port.CodeWorkspaceScope}
	}
	caller, err := p.EnterPerObject(ws)
	if err != nil {
		var unreachable *scope.UnreachableError
		if errors.As(err, &unreachable) {
			return port.Caller{}, g.forbiddenWorkspace(p, workspaceSlug)
		}
		return port.Caller{}, err
	}
	return caller, nil
}

// Optional is resolve_principal_from_token: refusals read as nobody; only
// internal failures are errors.
func (g *Gate) Optional(ctx context.Context, token string, on port.Surface, admitTurn bool) (*port.Principal, error) {
	if token == "" {
		return nil, nil
	}
	p, err := g.Verify(ctx, token)
	if err != nil {
		var refusal *port.Error
		if errors.As(err, &refusal) {
			g.log.Debug("Token authentication failed", "detail", refusal.Detail)
			return nil, nil
		}
		return nil, err
	}
	if p.Credential != nil && !p.Credential.Reaches(on) {
		g.log.Info("Refused an OAuth token not granted this surface", "surface", on, "granted", p.Credential.Granted)
		return nil, nil
	}
	if p.BoundTaskID != "" && !admitTurn {
		g.log.Info("Refused the token of a turn here", "task_id", p.BoundTaskID)
		return nil, nil
	}
	if p.ModelsOnly {
		g.log.Info("Refused a models-only key here", "workspace_id", p.BoundWorkspaceID)
		return nil, nil
	}
	if _, err := g.resolveAccess(ctx, &p, "", ""); err != nil {
		return nil, err
	}
	return &p, nil
}

// EnterWorkspace is enter_workspace: a UUID-shaped reference is looked up as
// an id only, anything else as a slug only; unknown and foreign workspaces
// are refused alike.
func (g *Gate) EnterWorkspace(ctx context.Context, p port.Principal, reference string) (port.Caller, error) {
	if p.AccessibleWorkspaces == nil {
		if _, err := g.resolveAccess(ctx, &p, "", ""); err != nil {
			return port.Caller{}, err
		}
	}
	ws, err := g.workspaceNamed(ctx, reference)
	if err != nil {
		return port.Caller{}, err
	}
	return p.Enter(ws)
}

// EnterWorkspacePerObject is EnterWorkspace for a door that checks each object
// it serves: a workspace p reaches by folders only is admitted too.
func (g *Gate) EnterWorkspacePerObject(ctx context.Context, p port.Principal, reference string) (port.Caller, error) {
	if p.AccessibleWorkspaces == nil || p.FolderWorkspaces == nil {
		if _, err := g.resolveAccess(ctx, &p, "", ""); err != nil {
			return port.Caller{}, err
		}
	}
	ws, err := g.workspaceNamed(ctx, reference)
	if err != nil {
		return port.Caller{}, err
	}
	return p.EnterPerObject(ws)
}

// workspaceNamed is the workspace reference names: a UUID-shaped one by id
// only, anything else by slug only; an unknown one is unreachable.
func (g *Gate) workspaceNamed(ctx context.Context, reference string) (scope.Workspace, error) {
	var row Workspace
	var found bool
	var err error
	if scope.IsUUIDShaped(reference) {
		row, found, err = g.store.WorkspaceByID(ctx, reference)
	} else {
		row, found, err = g.store.WorkspaceBySlug(ctx, reference)
	}
	if err != nil {
		return scope.Workspace{}, fmt.Errorf("load workspace %q: %w", reference, err)
	}
	if !found {
		return scope.Workspace{}, &scope.UnreachableError{Reference: reference}
	}
	ws, err := scope.NewWorkspace(row.ID, row.Slug)
	if err != nil {
		return scope.Workspace{}, &scope.UnreachableError{Reference: reference}
	}
	return ws, nil
}
