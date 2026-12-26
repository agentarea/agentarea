package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/netguard"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/store"
)

type memAccounts struct {
	rows  map[uuid.UUID]domain.Account
	conns *writesStore
}

func (m *memAccounts) Insert(_ context.Context, _ db.Session, n store.AccountNew) error {
	m.rows[n.ID] = domain.Account{ID: n.ID.String(), ConnectionID: n.ConnectionID.String(), EndUserID: n.EndUserID,
		AuthConfigID: n.AuthConfigID.String(), Status: n.Status, CreatedAt: n.Now}
	return nil
}
func (m *memAccounts) List(_ context.Context, _ db.Session, conn uuid.UUID, endUser *string, named []uuid.UUID) ([]domain.Account, error) {
	var out []domain.Account
	for id, a := range m.rows {
		if a.ConnectionID == conn.String() && (endUser == nil || a.EndUserID == *endUser || slices.Contains(named, id)) {
			out = append(out, a)
		}
	}
	return out, nil
}
func (m *memAccounts) Lock(_ context.Context, _ db.Session, conn, id uuid.UUID) (domain.Account, bool, error) {
	a, ok := m.rows[id]
	return a, ok && a.ConnectionID == conn.String(), nil
}
func (m *memAccounts) SetStatus(_ context.Context, _ db.Session, id uuid.UUID, status string, _ time.Time) (bool, error) {
	a, ok := m.rows[id]
	a.Status = status
	m.rows[id] = a
	return ok, nil
}
func (m *memAccounts) SetLabel(_ context.Context, _ db.Session, id uuid.UUID, label string, _ time.Time) error {
	a := m.rows[id]
	a.Label = &label
	m.rows[id] = a
	return nil
}
func (m *memAccounts) SetMode(_ context.Context, _ db.Session, conn uuid.UUID, mode string, _ time.Time) (bool, error) {
	c, ok := m.conns.rows[conn]
	c.Accounts = mode
	m.conns.rows[conn] = c
	return ok, nil
}

// cascadeAuth deletes an auth config with the account it signs in, as the foreign key does.
type cascadeAuth struct {
	*oaAuth
	accounts *memAccounts
}

func (a cascadeAuth) Delete(_ context.Context, _ db.Session, id uuid.UUID) (bool, error) {
	_, ok := a.rows[id]
	delete(a.rows, id)
	for aid, acc := range a.accounts.rows {
		if acc.AuthConfigID == id.String() {
			delete(a.accounts.rows, aid)
		}
	}
	return ok, nil
}

func (a cascadeAuth) LinkedInstances(context.Context, db.Session, uuid.UUID) ([]string, error) {
	return nil, nil
}

func (a cascadeAuth) LinkedConnections(_ context.Context, _ db.Session, id uuid.UUID) ([]string, error) {
	var out []string
	for _, c := range a.accounts.conns.rows {
		if c.AuthConfigID != nil && *c.AuthConfigID == id.String() {
			out = append(out, c.ID)
		}
	}
	return out, nil
}

// accountGraph answers accounts from the tuples written, everything else yes.
type accountGraph struct {
	oaGraph
	tuples map[authz.Tuple]bool
	refuse map[string]bool
	err    error
}

func (g *accountGraph) Check(_ context.Context, subject, relation, typ, id string) (bool, error) {
	if g.err != nil {
		return false, g.err
	}
	if typ == authz.TypeConnectionAccount {
		return relation == authz.CanUse && g.tuples[authz.Tuple{User: subject, Relation: authz.RelOwner, Object: authz.ObjectRef(typ, id)}], nil
	}
	return !g.refuse[subject+"#"+relation], nil
}
func (g *accountGraph) Write(_ context.Context, writes, deletes []authz.Tuple) error {
	for _, t := range writes {
		g.tuples[t] = true
	}
	for _, t := range deletes {
		delete(g.tuples, t)
	}
	return nil
}

type accountOut struct {
	rt    http.RoundTripper
	guard *netguard.Guard
}

func (o accountOut) Transport(netguard.Destination) http.RoundTripper { return o.rt }
func (o accountOut) Guard() *netguard.Guard                           { return o.guard }

// video is a video service people sign in to: a code names who signed in, and
// their token is what a call must carry.
type video struct {
	srv     *httptest.Server
	posted  []string
	revoked map[string]bool
	// spent are people whose token the API refuses once, before its time is up.
	spent    map[string]bool
	exchange int
	redirect string
}

type accountFixture struct {
	*oauthFixture
	video    *video
	accounts *memAccounts
	graph    *accountGraph
	conn     uuid.UUID
	template uuid.UUID
}

func newAccountFixture(t *testing.T) *accountFixture {
	t.Helper()
	v := &video{revoked: map[string]bool{}, spent: map[string]bool{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		who := strings.TrimPrefix(r.PostForm.Get("code")+r.PostForm.Get("refresh_token"), "refresh-")
		if r.PostForm.Get("client_id") != "cid" || r.PostForm.Get("client_secret") != "sec" || who == "" || v.revoked[who] {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		v.exchange++
		v.redirect = r.PostForm.Get("redirect_uri")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": who, "refresh_token": "refresh-" + who, "expires_in": 3600})
	})
	mux.HandleFunc("/videos", func(w http.ResponseWriter, r *http.Request) {
		who := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if v.spent[who] {
			delete(v.spent, who)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		v.posted = append(v.posted, who)
		_, _ = w.Write([]byte(`{}`))
	})
	mux.HandleFunc("/me", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{map[string]any{"title": "Channel of " + strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")}}})
	})
	v.srv = httptest.NewTLSServer(mux)
	t.Cleanup(v.srv.Close)

	f := &accountFixture{oauthFixture: newOAuthFixture(t, nil, Config{}), video: v, graph: &accountGraph{tuples: map[authz.Tuple]bool{}, refuse: map[string]bool{}}, conn: uuid.New()}
	f.caller.Credential = &authn.Credential{Kind: authn.KindAPIKey}
	spec := writesSpecOf(t, `{"openapi":"3.0.0","info":{"title":"V","version":"1"},"paths":{
"/videos":{"post":{"operationId":"videos_insert"}},"/me":{"get":{"operationId":"me"}}}}`)
	item := uuid.New()
	f.items[item] = CatalogAPIItem{ID: item, Name: "Video", Spec: map[string]any{
		"base_url": v.srv.URL, "oauth": map[string]any{"provider_key": "video", "authorization_url": v.srv.URL + "/authorize",
			"token_url": v.srv.URL + "/token", "scopes": []any{"upload"}},
		"account_label": map[string]any{"operation": "me", "path": "$.items[0].title"},
	}}
	f.template = f.oauthConfig(t, map[string]any{"provider": "video", "authorization_url": v.srv.URL + "/authorize", "token_url": v.srv.URL + "/token",
		"client_id": "cid", "credential_mode": "custom", "scopes": []any{"upload"}},
		map[string]any{"client_secret": "sec", "access_token": "founder", "refresh_token": "refresh-founder"})
	conns := &writesStore{rows: map[uuid.UUID]domain.Connection{}, dispatch: map[uuid.UUID]map[string]any{}}
	auth, itemID := f.template.String(), item.String()
	conns.rows[f.conn] = domain.Connection{ID: f.conn.String(), WorkspaceID: f.caller.Workspace.ID(), CreatedBy: "owner", Name: "Video", BaseURL: v.srv.URL,
		AuthConfigID: &auth, RegistryItemID: &itemID, SpecContent: spec, Status: "active", Accounts: domain.AccountsWorkspace}
	f.accounts = &memAccounts{rows: map[uuid.UUID]domain.Account{}, conns: conns}
	policy, err := netguard.NewAddressPolicy(true, nil)
	if err != nil {
		t.Fatal(err)
	}
	d := f.svc.d
	d.Connections, d.OpenAPIWrites, d.Accounts, d.Graph = conns, conns, f.accounts, f.graph
	d.Auth = cascadeAuth{f.auth, f.accounts}
	d.Out = accountOut{v.srv.Client().Transport, &netguard.Guard{Policy: policy}}
	f.svc = New(d)
	return f
}

func (f *accountFixture) customers(t *testing.T) {
	t.Helper()
	if err := f.svc.SetAccounts(context.Background(), f.caller, f.conn, domain.AccountsEndUser); err != nil {
		t.Fatal(err)
	}
}

func (f *accountFixture) link(t *testing.T, endUser, returnURL string) string {
	t.Helper()
	l, err := f.svc.CreateConnectSession(context.Background(), f.caller, f.conn, ConnectSessionNew{EndUserID: endUser, AppName: "Channels", ReturnURL: returnURL})
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimPrefix(l.URL, "https://app.example/connect/")
}

// signIn goes through the provider as who; the browser's secret and the token of the finish page.
func (f *accountFixture) signIn(t *testing.T, link, who string) (token, browser string) {
	t.Helper()
	ctx := context.Background()
	loc, browser, err := f.svc.StartConnect(ctx, link, "")
	if err != nil {
		t.Fatal(err)
	}
	back, err := f.svc.OAuthReceive(ctx, "", queryOf(t, loc).Get("state"), who, "", "")
	if err != nil {
		t.Fatal(err)
	}
	return queryOf(t, back).Get("token"), browser
}

func queryOf(t *testing.T, raw string) url.Values {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query()
}

// connect is a customer's whole way: link, sign-in, return, the app's confirmation.
func (f *accountFixture) connect(t *testing.T, endUser, who string) domain.Account {
	t.Helper()
	ctx := context.Background()
	token, browser := f.signIn(t, f.link(t, endUser, "https://app.test/back?x=1"), who)
	done, err := f.svc.FinishConnect(ctx, token, browser)
	if err != nil {
		t.Fatal(err)
	}
	q := queryOf(t, done.Location)
	if q.Get("x") != "1" {
		t.Fatalf("returns to %s", done.Location)
	}
	a, err := f.svc.ConfirmAccount(ctx, f.caller, f.conn, uuid.MustParse(q.Get("account_id")), Confirmation{EndUserID: endUser, Code: q.Get("connect_code")})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func (f *accountFixture) post(endUser string, accounts ...string) api.OpenAPIResult {
	return f.svc.CallOpenAPI(context.Background(), f.caller.Workspace, api.OpenAPICall{UserID: "owner", AgentID: "a1",
		ConnectionID: f.conn.String(), Operation: "videos_insert", EndUserID: endUser, Accounts: accounts})
}

func TestEachCustomersTaskPostsToTheirOwnAccount(t *testing.T) {
	f := newAccountFixture(t)
	f.customers(t)
	anna := f.connect(t, "anna", "annas-channel")
	boris := f.connect(t, "boris", "boriss-channel")
	for _, who := range []string{"anna", "boris"} {
		if r := f.post(who); !r.Success {
			t.Fatalf("%s: %+v", who, r)
		}
	}
	if want := []string{"annas-channel", "boriss-channel"}; !slices.Equal(f.video.posted, want) {
		t.Fatalf("posted to %v, want %v", f.video.posted, want)
	}
	if label := f.accounts.rows[uuid.MustParse(anna.ID)].Label; label == nil || *label != "Channel of annas-channel" {
		t.Fatalf("label %v", label)
	}
	f.video.posted = nil
	for name, r := range map[string]api.OpenAPIResult{
		domain.AccountCodeNoEndUser: f.post(""),
		domain.AccountCodeNone:      f.post("vera"),
		domain.AccountCodeRefused:   f.post("anna", boris.ID),
	} {
		if r.Success || !strings.HasPrefix(r.Error, name+":") {
			t.Errorf("%s: %+v", name, r)
		}
	}
	delete(f.graph.tuples, authz.AccountTuples(anna.ID, f.conn.String(), authz.EndUserSubject(f.caller.Workspace.ID(), "anna"))[1])
	if r := f.post("anna"); r.Success || !strings.HasPrefix(r.Error, domain.AccountCodeRefused) {
		t.Errorf("an account the graph does not give: %+v", r)
	}
	f.graph.err = errors.New("graph down")
	if r := f.post("boris"); r.Success {
		t.Errorf("a graph that does not answer: %+v", r)
	}
	if len(f.video.posted) != 0 {
		t.Fatalf("a refused call reached the service as %v", f.video.posted)
	}
}

func TestSeveralAccountsAreNamedByTheTask(t *testing.T) {
	f := newAccountFixture(t)
	f.customers(t)
	first := f.connect(t, "anna", "one")
	f.connect(t, "anna", "two")
	if r := f.post("anna"); r.Success || !strings.HasPrefix(r.Error, domain.AccountCodeSeveral) {
		t.Fatalf("none named: %+v", r)
	}
	if r := f.post("anna", first.ID); !r.Success || !slices.Equal(f.video.posted, []string{"one"}) {
		t.Fatalf("one named: %+v, posted to %v", r, f.video.posted)
	}
}

func TestTurningOnCustomersAccountsDropsTheWorkspacesTokens(t *testing.T) {
	f := newAccountFixture(t)
	f.customers(t)
	if got := f.stored(t, f.template); len(got) != 1 || got["client_secret"] != "sec" {
		t.Fatalf("kept %v", got)
	}
	if _, err := f.svc.connectionHeaders(context.Background(), f.caller.Workspace, "owner", f.accounts.conns.rows[f.conn]); err == nil {
		t.Fatal("headers resolved with nobody named")
	}
	if _, _, err := f.svc.OAuthAuthorize(context.Background(), f.caller, AuthorizeRequest{Target: OAuthTarget{OpenAPIConnectionID: &f.conn}, Mode: "auto"}); err == nil {
		t.Fatal("a member signed the connection in for itself")
	}
	f.connect(t, "anna", "one")
	if err := f.svc.SetAccounts(context.Background(), f.caller, f.conn, domain.AccountsWorkspace); !errors.Is(err, ErrAccountsConnected) {
		t.Fatalf("back with accounts connected: %v", err)
	}
}

func TestOnlyTheBrowserThatStartedFinishes(t *testing.T) {
	f := newAccountFixture(t)
	f.customers(t)
	ctx := context.Background()
	link := f.link(t, "anna", "")
	for range 3 {
		if p, err := f.svc.ConnectPage(ctx, link, ""); err != nil || p.AppName != "Channels" {
			t.Fatalf("opening the page: %+v %v", p, err)
		}
	}
	token, _ := f.signIn(t, link, "one")
	if _, err := f.svc.FinishConnect(ctx, token, "another"); !errors.Is(err, ErrOtherBrowser) {
		t.Fatalf("another browser: %v", err)
	}
	token, browser := f.signIn(t, link, "one")
	again, other := f.signIn(t, link, "two")
	if _, err := f.svc.FinishConnect(ctx, token, browser); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.FinishConnect(ctx, again, other); !errors.Is(err, ErrConnectLink) {
		t.Fatalf("a spent link: %v", err)
	}
	if _, _, err := f.svc.StartConnect(ctx, link, ""); !errors.Is(err, ErrConnectLink) {
		t.Fatalf("starting a spent link: %v", err)
	}
	if len(f.accounts.rows) != 1 {
		t.Fatalf("%d accounts", len(f.accounts.rows))
	}
}

func TestARefusalAtTheProviderKeepsTheLink(t *testing.T) {
	f := newAccountFixture(t)
	f.customers(t)
	ctx := context.Background()
	link := f.link(t, "anna", "")
	loc, _, err := f.svc.StartConnect(ctx, link, "")
	if err != nil {
		t.Fatal(err)
	}
	back, err := f.svc.OAuthReceive(ctx, "", queryOf(t, loc).Get("state"), "", "access_denied", "")
	if q := queryOf(t, back); err != nil || q.Get("error") == "" || q.Get("link") != link {
		t.Fatalf("back to %s, %v", back, err)
	}
	token, browser := f.signIn(t, link, "one")
	if _, err := f.svc.FinishConnect(ctx, token, browser); err != nil {
		t.Fatal(err)
	}
}

func TestALinkStopsWithItsMakersRight(t *testing.T) {
	f := newAccountFixture(t)
	f.customers(t)
	token, browser := f.signIn(t, f.link(t, "anna", ""), "one")
	f.graph.refuse["User:owner#"+authz.CanWrite] = true
	if _, err := f.svc.FinishConnect(context.Background(), token, browser); !errors.Is(err, ErrConnectLink) {
		t.Fatalf("err = %v", err)
	}
	if f.video.exchange != 0 {
		t.Fatal("the code was exchanged")
	}
}

func TestAnAccountWaitsForTheAppsWord(t *testing.T) {
	f := newAccountFixture(t)
	f.customers(t)
	ctx := context.Background()
	token, browser := f.signIn(t, f.link(t, "attacker", "https://app.test/back"), "victims-channel")
	done, err := f.svc.FinishConnect(ctx, token, browser)
	if err != nil {
		t.Fatal(err)
	}
	q := queryOf(t, done.Location)
	id := uuid.MustParse(q.Get("account_id"))
	if r := f.post("attacker"); r.Success || !strings.HasPrefix(r.Error, domain.AccountCodeNone) {
		t.Fatalf("an unconfirmed account: %+v", r)
	}
	if _, err := f.svc.ConfirmAccount(ctx, f.caller, f.conn, id, Confirmation{EndUserID: "attacker"}); !errors.Is(err, ErrConfirmCode) {
		t.Fatalf("an API key without the code: %v", err)
	}
	// The victim's browser came back to the app, which knows it as someone else.
	if _, err := f.svc.ConfirmAccount(ctx, f.caller, f.conn, id, Confirmation{EndUserID: "victim", Code: q.Get("connect_code")}); err == nil {
		t.Fatal("confirmed for another customer")
	}
	if r := f.post("attacker"); r.Success {
		t.Fatalf("after a refused confirmation: %+v", r)
	}
	member := f.caller
	member.Credential = &authn.Credential{Kind: authn.KindSession}
	if a, err := f.svc.ConfirmAccount(ctx, member, f.conn, id, Confirmation{EndUserID: "attacker"}); err != nil || a.Status != domain.AccountActive {
		t.Fatalf("a member looking at it: %+v %v", a, err)
	}
}

func TestALapsedSignInIsNamedAndReplaced(t *testing.T) {
	f := newAccountFixture(t)
	f.customers(t)
	old := f.connect(t, "anna", "one")
	f.now = f.now.Add(2 * time.Hour)
	if r := f.post("anna"); !r.Success {
		t.Fatalf("a refresh: %+v", r)
	}
	f.now = f.now.Add(2 * time.Hour)
	f.video.revoked["one"] = true
	for range 2 {
		if r := f.post("anna"); r.Success || !strings.HasPrefix(r.Error, domain.AccountCodeReauth) || !strings.Contains(r.Error, old.ID) {
			t.Fatalf("a withdrawn sign-in: %+v", r)
		}
	}
	f.connect(t, "anna", "new")
	if _, kept := f.accounts.rows[uuid.MustParse(old.ID)]; kept {
		t.Fatal("the lapsed account stayed")
	}
	f.video.posted = nil
	if r := f.post("anna"); !r.Success || !slices.Equal(f.video.posted, []string{"new"}) {
		t.Fatalf("after signing in again: %+v, posted to %v", r, f.video.posted)
	}
}

// A provider refuses a token before its time when the person withdrew access or
// changed their password: the clock alone would keep the account active.
func TestATokenRefusedEarlyIsRenewedOrEndsTheSignIn(t *testing.T) {
	f := newAccountFixture(t)
	f.customers(t)
	old := f.connect(t, "anna", "one")
	f.video.spent["one"] = true
	if r := f.post("anna"); !r.Success || !slices.Equal(f.video.posted, []string{"one"}) {
		t.Fatalf("a token that could be renewed: %+v, posted to %v", r, f.video.posted)
	}
	f.video.spent["one"], f.video.revoked["one"], f.video.posted = true, true, nil
	if r := f.post("anna"); r.Success || !strings.HasPrefix(r.Error, domain.AccountCodeReauth) || !strings.Contains(r.Error, old.ID) {
		t.Fatalf("access withdrawn at the provider: %+v", r)
	}
	f.connect(t, "anna", "new")
	if r := f.post("anna"); !r.Success || !slices.Equal(f.video.posted, []string{"new"}) {
		t.Fatalf("after signing in again: %+v, posted to %v", r, f.video.posted)
	}
}

func TestADeletedAccountLeavesNothing(t *testing.T) {
	f := newAccountFixture(t)
	f.customers(t)
	a := f.connect(t, "anna", "one")
	if err := f.svc.DeleteAccount(context.Background(), f.caller, f.conn, uuid.MustParse(a.ID)); err != nil {
		t.Fatal(err)
	}
	if _, left := f.secrets.values[domain.SecretKeyFor(a.AuthConfigID)]; left || len(f.accounts.rows) != 0 || len(f.graph.tuples) != 0 || len(f.auth.rows) != 1 {
		t.Fatalf("left: accounts %v, tuples %v, %d auth configs, tokens %v", f.accounts.rows, f.graph.tuples, len(f.auth.rows), left)
	}
}

func TestConnectSessionRefusals(t *testing.T) {
	f := newAccountFixture(t)
	ctx := context.Background()
	if _, err := f.svc.CreateConnectSession(ctx, f.caller, f.conn, ConnectSessionNew{EndUserID: "anna"}); err == nil {
		t.Fatal("a link to a connection with an account of its own")
	}
	f.customers(t)
	for _, u := range []string{"http://app.test/back", "javascript:alert(1)", "https://u:p@app.test/", "https://app.test/#x", "/back"} {
		if _, err := f.svc.CreateConnectSession(ctx, f.caller, f.conn, ConnectSessionNew{EndUserID: "anna", ReturnURL: u}); err == nil {
			t.Errorf("return_url %s", u)
		}
	}
	if _, err := f.svc.CreateConnectSession(ctx, f.caller, f.conn, ConnectSessionNew{EndUserID: "anna", TTL: 8 * 24 * time.Hour}); err == nil {
		t.Error("a link for eight days")
	}
}

// An app with an address of its own keeps its customer on it: the link, the
// provider's redirect and the finish. The code is exchanged with that redirect.
func TestAnAppsOwnAddressHoldsTheWholeSignIn(t *testing.T) {
	const site = "https://connect.app.test"
	f := newAccountFixture(t)
	f.svc.d.Config.ConnectHosts = map[string]string{f.caller.Workspace.ID(): "connect.app.test"}
	f.customers(t)
	ctx := context.Background()
	l, err := f.svc.CreateConnectSession(ctx, f.caller, f.conn, ConnectSessionNew{EndUserID: "anna", AppName: "Channels"})
	link, own := strings.CutPrefix(l.URL, site+"/connect/")
	if err != nil || !own {
		t.Fatalf("link %s, %v", l.URL, err)
	}
	if p, err := f.svc.ConnectPage(ctx, link, "connect.app.test"); err != nil || !p.OwnAddress {
		t.Fatalf("page %+v, %v", p, err)
	}
	loc, _, err := f.svc.StartConnect(ctx, link, "connect.app.test")
	if err != nil || queryOf(t, loc).Get("redirect_uri") != site+"/v1/oauth/callback" {
		t.Fatalf("to the provider at %s, %v", loc, err)
	}
	back, err := f.svc.OAuthReceive(ctx, "connect.app.test", queryOf(t, loc).Get("state"), "", "access_denied", "")
	if err != nil || !strings.HasPrefix(back, site+"/connect/finish?") {
		t.Fatalf("refused, back to %s, %v", back, err)
	}
	// The host is the link's: a changed setting does not split a sign-in under way.
	loc, browser, err := f.svc.StartConnect(ctx, link, "connect.app.test")
	if err != nil {
		t.Fatal(err)
	}
	f.svc.d.Config.ConnectHosts = nil
	back, err = f.svc.OAuthReceive(ctx, "connect.app.test", queryOf(t, loc).Get("state"), "annas-channel", "", "")
	if err != nil || !strings.HasPrefix(back, site+"/connect/finish?") {
		t.Fatalf("back to %s, %v", back, err)
	}
	if done, err := f.svc.FinishConnect(ctx, queryOf(t, back).Get("token"), browser); err != nil || !done.Page.OwnAddress {
		t.Fatalf("finish %+v, %v", done, err)
	}
	if f.video.redirect != site+"/v1/oauth/callback" {
		t.Fatalf("exchanged with redirect_uri %s", f.video.redirect)
	}
}

// Whoever may make a link must not get it shown on another company's address,
// nor an app's own link on ours.
func TestALinkOpensOnlyOnItsOwnAddress(t *testing.T) {
	f := newAccountFixture(t)
	f.customers(t)
	ctx := context.Background()
	hosts := map[string]string{uuid.NewString(): "connect.other.test"}
	f.svc.d.Config.ConnectHosts = hosts
	ours := f.link(t, "anna", "")
	hosts[f.caller.Workspace.ID()] = "connect.app.test"
	l, err := f.svc.CreateConnectSession(ctx, f.caller, f.conn, ConnectSessionNew{EndUserID: "anna"})
	if err != nil {
		t.Fatal(err)
	}
	own := strings.TrimPrefix(l.URL, "https://connect.app.test/connect/")
	for _, c := range []struct {
		link, host string
		opens      bool
	}{
		{ours, "app.example", true}, {ours, "", true}, {ours, "connect.other.test", false}, {ours, "Connect.Other.Test:443", false},
		{own, "connect.app.test", true}, {own, "connect.app.test:443", true},
		{own, "connect.other.test", false}, {own, "app.example", false}, {own, "", false},
	} {
		_, pageErr := f.svc.ConnectPage(ctx, c.link, c.host)
		_, _, startErr := f.svc.StartConnect(ctx, c.link, c.host)
		for _, err := range []error{pageErr, startErr} {
			if c.opens && err != nil || !c.opens && !errors.Is(err, ErrConnectLink) {
				t.Errorf("own link %v on %q: %v", c.link == own, c.host, err)
			}
		}
	}
}

// A sign-in that outlived its state still ends on the address it is on.
func TestALateReturnStaysOnTheAppsAddress(t *testing.T) {
	f := newAccountFixture(t)
	f.svc.d.Config.ConnectHosts = map[string]string{f.caller.Workspace.ID(): "connect.app.test"}
	for _, c := range [][2]string{{"code", ""}, {"", "access_denied"}} {
		back, err := f.svc.OAuthReceive(context.Background(), "connect.app.test", "expired", c[0], c[1], "")
		if err != nil || back != "https://connect.app.test/connect/finish" {
			t.Errorf("%v: back to %q, %v", c, back, err)
		}
	}
}

// Only the app's own OAuth client knows the app's address: any other would
// answer every customer with a redirect_uri mismatch.
func TestAnAppsOwnAddressNeedsItsOwnOAuthClient(t *testing.T) {
	for name, c := range map[string]struct {
		mode string
		host map[string]string
		want string
	}{
		"own client":       {"custom", nil, "connect.app.test"},
		"platform's":       {domain.CredentialModeManaged, nil, ""},
		"registered by us": {"dynamic", nil, ""},
		"another's host":   {"custom", map[string]string{uuid.NewString(): "connect.app.test"}, ""},
	} {
		f := newAccountFixture(t)
		f.customers(t)
		if c.host == nil {
			c.host = map[string]string{f.caller.Workspace.ID(): "connect.app.test"}
		}
		f.svc.d.Config.ConnectHosts = c.host
		f.auth.rows[f.template].Config["credential_mode"] = c.mode
		got, err := f.svc.ListAccounts(context.Background(), f.caller, f.conn, nil)
		wantURI := "https://api.example/v1/oauth/callback"
		if c.want != "" {
			wantURI = "https://" + c.want + "/v1/oauth/callback"
		}
		if err != nil || got.ConnectHost != c.want || got.RedirectURI != wantURI {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

func TestACustomersSignInServesNothingElse(t *testing.T) {
	f := newAccountFixture(t)
	f.customers(t)
	ctx := context.Background()
	a := f.connect(t, "anna", "one")
	auth := uuid.MustParse(a.AuthConfigID)
	refused := func(what string, err error) {
		t.Helper()
		if err == nil {
			t.Errorf("%s went through", what)
		}
	}
	_, err := f.svc.CreateConnection(ctx, f.caller, ConnectionCreate{Name: "mine", BaseURL: f.video.srv.URL, AuthConfigID: &auth}, nil)
	var fb *domain.Forbidden
	if !errors.As(err, &fb) {
		t.Errorf("attached to another connection: %v", err)
	}
	_, err = f.svc.UpdateAuthConfig(ctx, f.caller, auth, domain.AuthConfigPatch{Config: map[string]any{"token_url": "https://elsewhere.test"}})
	refused("an edit of the sign-in", err)
	refused("a delete of the sign-in", f.svc.DeleteAuthConfig(ctx, f.caller, auth))
	_, err = f.svc.UpdateAuthConfig(ctx, f.caller, f.template, domain.AuthConfigPatch{Config: map[string]any{"token_url": "https://elsewhere.test", "client_id": "cid"}})
	refused("sending customers' codes elsewhere", err)
	_, err = f.svc.UpdateConnection(ctx, f.caller, f.conn, ConnectionPatch{BaseURL: "https://elsewhere.test", BaseURLSet: true})
	refused("pointing the connection elsewhere", err)
	_, err = f.svc.UpdateConnection(ctx, f.caller, f.conn, ConnectionPatch{AuthConfigSet: true})
	refused("taking the connection's OAuth app away", err)
	if r := f.post("anna"); !r.Success {
		t.Fatalf("anna's own task: %+v", r)
	}
}

func TestASharedSignInIsNotStripped(t *testing.T) {
	f := newAccountFixture(t)
	other := f.accounts.conns.rows[f.conn]
	id := uuid.New()
	other.ID = id.String()
	f.accounts.conns.rows[id] = other
	if err := f.svc.SetAccounts(context.Background(), f.caller, f.conn, domain.AccountsEndUser); err == nil {
		t.Fatal("another connection's tokens were dropped")
	}
	if got := f.stored(t, f.template); got["access_token"] != "founder" {
		t.Fatalf("stored %v", got)
	}
}

func TestACustomersSignInTakesNoInstallationOfTheWorkspace(t *testing.T) {
	f := newAccountFixture(t)
	template := f.auth.rows[f.template]
	template.Config[cfgInstallationID], template.Config[cfgInstallationAccount], template.Config[cfgInstallationRepos] = 7, "acme", []any{"r"}
	f.customers(t)
	a := f.connect(t, "anna", "one")
	if _, bound := installationBindingOf(f.auth.rows[uuid.MustParse(a.AuthConfigID)].Config); bound {
		t.Fatal("anna's account is bound to the workspace's installation")
	}
}
