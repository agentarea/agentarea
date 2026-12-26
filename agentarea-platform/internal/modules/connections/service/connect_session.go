package service

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	ksecrets "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/secrets"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/openapispec"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/store"
)

// kindEndUserAccount is a flow of an app's end user, who has no account here.
const kindEndUserAccount = "end_user_account"

const (
	sessionKey  = "connect_session:"
	returnedKey = "connect_returned:"
	confirmKey  = "connect_code:"
	// confirmTTL is how long an app has to redeem the code its customer came back with.
	confirmTTL = 10 * time.Minute
	// ConnectSessionTTL is how long a connect link lives unless asked otherwise,
	// MaxConnectSessionTTL the longest one that may be asked.
	ConnectSessionTTL    = 15 * time.Minute
	MaxConnectSessionTTL = 7 * 24 * time.Hour
	maxAccountLabel      = 200
)

// ConnectSessionNew asks for a link one end user signs in through.
type ConnectSessionNew struct {
	EndUserID string
	// AppName is the name the page shows its visitor; "" shows the workspace's.
	AppName string
	// ReturnURL is where the browser goes afterwards; "" ends on our page.
	ReturnURL string
	TTL       time.Duration
}

// ConnectLink is a created connect session.
type ConnectLink struct {
	URL       string
	ExpiresAt time.Time
}

// connectSession is what a link stands for, kept until someone signs in
// through it or it expires.
type connectSession struct {
	WorkspaceID    string       `json:"workspace_id"`
	WorkspaceSlug  string       `json:"workspace_slug"`
	ConnectionID   string       `json:"connection_id"`
	ConnectionName string       `json:"connection_name"`
	IconURL        string       `json:"icon_url"`
	CreatedBy      string       `json:"created_by"`
	EndUserID      string       `json:"end_user_id"`
	AppName        string       `json:"app_name"`
	ReturnURL      string       `json:"return_url"`
	ConnectHost    string       `json:"connect_host"`
	ClientID       string       `json:"client_id"`
	Profile        oauthProfile `json:"profile"`
	Scopes         []string     `json:"scopes"`
}

// ConnectPage is what the visitor of a link is shown.
type ConnectPage struct {
	AppName, ConnectionName, IconURL string
	// OwnAddress says the page is on the app's own host, where it does not name AgentArea.
	OwnAddress bool
}

func (ses connectSession) page() ConnectPage {
	return ConnectPage{AppName: ses.AppName, ConnectionName: ses.ConnectionName, IconURL: ses.IconURL, OwnAddress: ses.ConnectHost != ""}
}

// connectSite is where an app's customers sign in: the app's own host, or ours
// when host is empty.
type connectSite struct {
	host string
	// pages is the base of the connect pages, redirectURI where the provider returns to.
	pages, redirectURI string
}

func (s *Service) connectSite(host string) connectSite {
	if host == "" {
		return connectSite{pages: strings.TrimRight(s.d.AppURL, "/"), redirectURI: s.OAuthCallbackURI()}
	}
	return connectSite{host: host, pages: "https://" + host, redirectURI: "https://" + host + callbackPath}
}

// siteOf is where the customers of the connection a signs in for go. The app's
// host takes the app's own OAuth client: a provider sends the browser back only
// to an address the client is registered with, and ours is not registered there.
func (s *Service) siteOf(ws scope.Workspace, a domain.AuthConfig) connectSite {
	if a.Config["credential_mode"] != "custom" {
		return s.connectSite("")
	}
	return s.connectSite(s.d.Config.ConnectHosts[ws.ID()])
}

// ErrConnectLink is a link that is used, expired or made up.
var ErrConnectLink = &domain.NotFound{Msg: "This link has expired or was already used. Ask for a new one."}

// CreateConnectSession makes a link an app's end user connects their own
// account through (ADR-0084). Whoever may edit the connection may; on a personal
// one it must also be theirs to use, as the sign-in is with its OAuth client.
func (s *Service) CreateConnectSession(ctx context.Context, c authn.Caller, connID uuid.UUID, in ConnectSessionNew) (ConnectLink, error) {
	if err := s.RequireCredentialUse(ctx, c, "openapi_connection", connID.String()); err != nil {
		return ConnectLink{}, err
	}
	if in.ReturnURL != "" {
		if err := checkReturnURL(in.ReturnURL); err != nil {
			return ConnectLink{}, err
		}
	}
	ttl := in.TTL
	if ttl == 0 {
		ttl = ConnectSessionTTL
	}
	if ttl < time.Minute || ttl > MaxConnectSessionTTL {
		return ConnectLink{}, &domain.Invalid{Msg: "expires_in must be from 60 to " + strconv.Itoa(int(MaxConnectSessionTTL.Seconds())) + " seconds"}
	}
	var conn domain.Connection
	var a domain.AuthConfig
	var clientID string
	err := s.read(ctx, c, func(sess db.Session) error {
		got, ok, err := s.d.Connections.Get(ctx, sess, connID)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrConnectionNotFound()
		}
		conn = got
		if conn.Accounts != domain.AccountsEndUser {
			return &domain.Linked{Msg: "This connection works through one account of the workspace. Turn on customers' accounts first."}
		}
		if a, ok, err = s.templateAuth(ctx, sess, conn); err != nil {
			return err
		}
		if !ok {
			return ErrAccountsNeedClient
		}
		m := s.d.Secrets.Manager(sess, a.CreatedBy)
		creds, err := oaLoadCredentials(ctx, m, a)
		if err != nil {
			return err
		}
		clientID, _, err = s.clientCredentials(ctx, m, a, creds, false)
		return err
	})
	if err != nil {
		return ConnectLink{}, err
	}
	t, err := s.connectionTarget(ctx, c, connID)
	if err != nil {
		return ConnectLink{}, err
	}
	p, err := t.profile(ctx)
	if na, ok := errors.AsType[*notAuthorizable](err); ok {
		return ConnectLink{}, &domain.Invalid{Msg: na.detail}
	}
	if err != nil {
		return ConnectLink{}, err
	}
	p.AuthorizationEndpoint, p.TokenEndpoint = oaPyStr(a.Config["authorization_url"]), oaPyStr(a.Config["token_url"])
	icons, err := connectionIcons(ctx, s.d.ItemIcons, c.Workspace, []domain.Connection{conn})
	if err != nil {
		return ConnectLink{}, err
	}
	site := s.siteOf(c.Workspace, a)
	ses := connectSession{
		WorkspaceID: c.Workspace.ID(), WorkspaceSlug: c.Workspace.Slug(), ConnectionID: conn.ID, ConnectionName: conn.Name,
		IconURL: icons[conn.ID], CreatedBy: c.UserID, EndUserID: in.EndUserID, AppName: oaFirstNonEmpty(in.AppName, c.Workspace.Slug()),
		ReturnURL: in.ReturnURL, ConnectHost: site.host, ClientID: clientID, Profile: p, Scopes: oaConfigScopes(&a),
	}
	token := oaTokenURLSafe(32)
	if err := s.putJSON(ctx, sessionKey+token, ses, ttl); err != nil {
		return ConnectLink{}, err
	}
	return ConnectLink{URL: site.pages + "/connect/" + token, ExpiresAt: s.d.Now().Add(ttl)}, nil
}

// checkReturnURL takes an https address, or http on this machine for a
// developer: the browser carries the confirmation code there.
func checkReturnURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" ||
		(u.Scheme != "https" && (u.Scheme != "http" || !isLoopback(u.Hostname()))) {
		return &domain.Invalid{Msg: "return_url must be an https address without credentials or a fragment"}
	}
	return nil
}

func (s *Service) putJSON(ctx context.Context, key string, v any, ttl time.Duration) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.d.KV.SetEx(ctx, key, string(raw), ttl)
}

func (s *Service) connectSession(ctx context.Context, token string) (connectSession, error) {
	var ses connectSession
	raw, ok, err := s.d.KV.Get(ctx, sessionKey+token)
	if err != nil {
		return ses, err
	}
	if !ok {
		return ses, ErrConnectLink
	}
	return ses, json.Unmarshal([]byte(raw), &ses)
}

// isConnectHost says whether host, as a request names it, is some app's own address.
func (s *Service) isConnectHost(host string) bool {
	return host != "" && slices.Contains(slices.Collect(maps.Values(s.d.Config.ConnectHosts)), host)
}

// hostOnly is a request's host as the setting writes one: lowercase, no port.
func hostOnly(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.ToLower(host)
}

// openedSession is the session of a link opened on host. An app's address
// vouches for the app: a link anyone else made is not one there, nor is the
// app's own link elsewhere.
func (s *Service) openedSession(ctx context.Context, token, host string) (connectSession, error) {
	ses, err := s.connectSession(ctx, token)
	if err != nil {
		return ses, err
	}
	host = hostOnly(host)
	if host != ses.ConnectHost && (ses.ConnectHost != "" || s.isConnectHost(host)) {
		return connectSession{}, ErrConnectLink
	}
	return ses, nil
}

// ConnectPage is what a link's page shows on host. Reading it uses nothing up:
// a messenger that previews the link must not spend it.
func (s *Service) ConnectPage(ctx context.Context, token, host string) (ConnectPage, error) {
	ses, err := s.openedSession(ctx, token, host)
	if err != nil {
		return ConnectPage{}, err
	}
	return ses.page(), nil
}

// StartConnect is the visitor pressing the button: the provider's address, and
// the secret their browser must bring back to finish.
func (s *Service) StartConnect(ctx context.Context, token, host string) (location, browser string, err error) {
	ses, err := s.openedSession(ctx, token, host)
	if err != nil {
		return "", "", err
	}
	verifier, challenge := oaPkcePair()
	state := oaTokenURLSafe(32)
	browser = oaTokenURLSafe(32)
	if err := s.putJSON(ctx, "oauth_state:"+state, oauthState{
		TargetKind: kindEndUserAccount, ConnectionID: ses.ConnectionID, WorkspaceID: ses.WorkspaceID, WorkspaceSlug: ses.WorkspaceSlug,
		CodeVerifier: verifier, Session: token, Browser: hashOf(browser), ConnectHost: ses.ConnectHost,
	}, oauthStateTTL); err != nil {
		return "", "", err
	}
	s.countOAuth(s.oauthProvider(ses.Profile.Issuer), "started")
	return oaAuthorizeURL(ses.Profile, ses.ClientID, s.connectSite(ses.ConnectHost).redirectURI, challenge, state, ses.Scopes), browser, nil
}

func hashOf(secret string) string {
	h := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(h[:])
}

// receiveAccount is OAuthReceive for an end user: the code waits for the
// browser that started. A refusal at the provider leaves the link usable.
func (s *Service) receiveAccount(ctx context.Context, f oauthState, code, oauthErr string) (string, error) {
	page := s.connectSite(f.ConnectHost).pages + "/connect/finish"
	if oauthErr != "" || code == "" {
		s.countOAuth("unknown", "failed:"+oauthFailure(oauthErr, "missing_code"))
		return oaWithQuery(page, [2]string{"link", f.Session}, [2]string{"error", "not_connected"}), nil
	}
	token := oaTokenURLSafe(32)
	if err := s.putJSON(ctx, returnedKey+token, returnedFlow{Flow: f, Code: code}, oauthStateTTL); err != nil {
		return "", err
	}
	return oaWithQuery(page, [2]string{"token", token}), nil
}

// Connected is a finished sign-in: where the browser goes, "" to stay.
type Connected struct {
	Location string
	Page     ConnectPage
}

// ErrOtherBrowser refuses to finish a sign-in in a browser that did not start it.
var ErrOtherBrowser = &domain.Forbidden{Msg: "This sign-in was started in another browser. Open the link again."}

// ErrConnectFailed is a code the provider did not exchange; the link still works.
var ErrConnectFailed = &domain.Invalid{Msg: "The service did not confirm the sign-in. Open the link again."}

// FinishConnect redeems the provider's code in the browser that started and
// stores the account as pending: nothing calls through it until the app
// confirms it (ConfirmAccount). The link is spent here.
func (s *Service) FinishConnect(ctx context.Context, token, browser string) (Connected, error) {
	raw, ok, err := s.d.KV.GetDel(ctx, returnedKey+token)
	if err != nil {
		return Connected{}, err
	}
	if !ok {
		return Connected{}, ErrConnectLink
	}
	var r returnedFlow
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return Connected{}, err
	}
	if subtle.ConstantTimeCompare([]byte(hashOf(browser)), []byte(r.Flow.Browser)) != 1 {
		s.countOAuth("unknown", "failed:other_user")
		return Connected{}, ErrOtherBrowser
	}
	ses, err := s.connectSession(ctx, r.Flow.Session)
	if err != nil {
		return Connected{}, err
	}
	ws, err := scope.NewWorkspace(ses.WorkspaceID, ses.WorkspaceSlug)
	if err != nil {
		return Connected{}, err
	}
	connID, err := uuid.Parse(ses.ConnectionID)
	if err != nil {
		return Connected{}, err
	}
	// The link is its maker's word; it stops counting when they lose the right to make one.
	if ok, err := s.perms.Check(ctx, "User:"+ses.CreatedBy, "edit", "openapi_connection", ses.ConnectionID); err != nil || !ok {
		if err == nil {
			err = ErrConnectLink
		}
		return Connected{}, err
	}
	conn, a, creds, err := s.exchangeForAccount(ctx, ws, connID, r)
	if _, failed := errors.AsType[*exchangeError](err); failed {
		s.countOAuth(s.oauthProvider(ses.Profile.Issuer), "failed:token_exchange_failed")
		return Connected{}, ErrConnectFailed
	}
	if err != nil {
		return Connected{}, err
	}
	if _, ok, err := s.d.KV.GetDel(ctx, sessionKey+r.Flow.Session); err != nil {
		return Connected{}, err
	} else if !ok {
		return Connected{}, ErrConnectLink
	}
	account, err := s.storeAccount(ctx, ws, ses, connID, a, creds)
	if err != nil {
		return Connected{}, err
	}
	s.countOAuth(s.oauthProvider(ses.Profile.Issuer), "succeeded")
	s.nameAccount(ctx, ws, ses.CreatedBy, conn, account)
	out := Connected{Page: ses.page()}
	if ses.ReturnURL == "" {
		return out, nil
	}
	code := oaTokenURLSafe(32)
	if err := s.d.KV.SetEx(ctx, confirmKey+code, account.ID, confirmTTL); err != nil {
		return Connected{}, err
	}
	u, err := url.Parse(ses.ReturnURL)
	if err != nil {
		return Connected{}, err
	}
	q := u.Query()
	q.Set("account_id", account.ID)
	q.Set("connect_code", code)
	u.RawQuery = q.Encode()
	out.Location = u.String()
	return out, nil
}

// heldSecrets are secrets read before a call to a provider, so that no database
// session is held across it. It answers Get alone.
type heldSecrets struct {
	ksecrets.Manager
	values map[string]string
}

func (h heldSecrets) Get(_ context.Context, name string) (string, error) {
	v, ok := h.values[name]
	if !ok {
		return "", errSecretNotFound
	}
	return v, nil
}

// holdSecrets reads what exchangeCode asks of an auth config's secrets.
func holdSecrets(ctx context.Context, m secretGetter, a domain.AuthConfig) (heldSecrets, error) {
	held := heldSecrets{values: map[string]string{}}
	names := []string{domain.SecretKeyFor(a.ID), oaPyStr(a.Config["client_id_secret_name"]), oaPyStr(a.Config["client_secret_secret_name"])}
	if a.SecretKey != nil { // pragma: allowlist secret
		names = append(names, *a.SecretKey)
	}
	for _, name := range names {
		if name == "" {
			continue
		}
		v, err := m.Get(ctx, name)
		if errors.Is(err, errSecretNotFound) {
			continue
		}
		if err != nil {
			return held, err
		}
		held.values[name] = v
	}
	return held, nil
}

func (s *Service) exchangeForAccount(ctx context.Context, ws scope.Workspace, connID uuid.UUID, r returnedFlow) (domain.Connection, domain.AuthConfig, map[string]any, error) {
	var conn domain.Connection
	var a domain.AuthConfig
	var held heldSecrets
	err := s.readWS(ctx, ws, func(sess db.Session) error {
		got, ok, err := s.d.OpenAPIWrites.Full(ctx, sess, connID)
		if err != nil {
			return err
		}
		if !ok || got.Accounts != domain.AccountsEndUser {
			return ErrConnectLink
		}
		conn = got
		if a, ok, err = s.templateAuth(ctx, sess, conn); err != nil {
			return err
		}
		if !ok {
			return ErrConnectLink
		}
		held, err = holdSecrets(ctx, s.d.Secrets.Manager(sess, a.CreatedBy), a)
		return err
	})
	if err != nil {
		return conn, a, nil, err
	}
	creds, err := s.exchangeCode(ctx, held, a, r.Code, r.Flow.CodeVerifier, s.connectSite(r.Flow.ConnectHost).redirectURI)
	return conn, a, creds, err
}

func (s *Service) storeAccount(ctx context.Context, ws scope.Workspace, ses connectSession, connID uuid.UUID, template domain.AuthConfig, creds map[string]any) (domain.Account, error) {
	id, authID := s.d.NewID(), s.d.NewID()
	now := s.d.Now()
	cfg := maps.Clone(template.Config)
	// The workspace's GitHub installation is not the customer's.
	for _, k := range []string{cfgInstallationID, cfgInstallationAccount, cfgInstallationRepos} {
		delete(cfg, k)
	}
	cfg[domain.ConfigEndUser] = true
	err := s.d.DB.Write(ctx, ws, func(ctx context.Context, sess db.Session) error {
		n := domain.AuthConfigNew{Name: "account-" + id.String()[:8], AuthType: "oauth2", Config: cfg}
		if _, err := s.d.OAuthStore.InsertOwnedAuth(ctx, sess, authID, ses.CreatedBy, n, connID, now); err != nil {
			return err
		}
		raw, err := json.Marshal(creds)
		if err != nil {
			return err
		}
		key := domain.SecretKeyFor(authID.String())
		if err := s.d.Secrets.Manager(sess, ses.CreatedBy).Set(ctx, key, string(raw)); err != nil {
			return err
		}
		if err := s.d.Auth.SetSecretKey(ctx, sess, authID, key, now); err != nil {
			return err
		}
		return s.d.Accounts.Insert(ctx, sess, store.AccountNew{ID: id, ConnectionID: connID, AuthConfigID: authID,
			EndUserID: ses.EndUserID, Status: domain.AccountPending, Now: now})
	})
	return domain.Account{ID: id.String(), ConnectionID: connID.String(), EndUserID: ses.EndUserID, AuthConfigID: authID.String(),
		Status: domain.AccountPending, CreatedAt: now, UpdatedAt: now}, err
}

// accountLabel is how a catalog item says to read an account's own name: an
// operation of its spec, the arguments, and the path to the name in the answer.
type accountLabel struct {
	Operation string         `json:"operation"`
	Arguments map[string]any `json:"arguments"`
	Path      string         `json:"path"`
}

// nameAccount labels a new account as the provider names it, for whoever
// confirms it. The account is connected already, so a failure leaves it unnamed.
func (s *Service) nameAccount(ctx context.Context, ws scope.Workspace, userID string, conn domain.Connection, a domain.Account) {
	label, err := s.readAccountName(ctx, ws, userID, conn, a)
	if err == nil && label != "" {
		err = s.d.DB.Write(ctx, ws, func(ctx context.Context, sess db.Session) error {
			return s.d.Accounts.SetLabel(ctx, sess, uuid.MustParse(a.ID), label, s.d.Now())
		})
	}
	if err != nil {
		s.d.Log.WarnContext(ctx, "Could not name an end user's account", "account_id", a.ID, "connection_id", conn.ID, "error", err)
	}
}

func (s *Service) readAccountName(ctx context.Context, ws scope.Workspace, userID string, conn domain.Connection, a domain.Account) (string, error) {
	if conn.RegistryItemID == nil || s.d.CatalogItems == nil {
		return "", nil
	}
	itemID, err := uuid.Parse(*conn.RegistryItemID)
	if err != nil {
		return "", err
	}
	item, err := s.d.CatalogItems.CatalogAPIItem(ctx, ws, itemID)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(item.Spec["account_label"])
	if err != nil {
		return "", err
	}
	var how accountLabel
	if err := json.Unmarshal(raw, &how); err != nil || how.Operation == "" {
		return "", err
	}
	// The account stands in for the connection's own: it is not anyone's to call through yet.
	conn.Accounts, conn.AuthConfigID = domain.AccountsWorkspace, &a.AuthConfigID
	res := s.callOperation(ctx, ws, userID, conn, how.Operation, how.Arguments, nil, api.OpenAPICall{})
	if !res.Success {
		return "", errors.New(res.Error)
	}
	v, _ := openapispec.JSONPath(res.Body, how.Path)
	name, _ := v.(string)
	if name == "" {
		return "", errors.New("the answer holds no name at " + how.Path)
	}
	if utf8.RuneCountInString(name) > maxAccountLabel {
		name = string([]rune(name)[:maxAccountLabel])
	}
	return name, nil
}
