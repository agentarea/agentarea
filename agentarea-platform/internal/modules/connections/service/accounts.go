package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
)

func errNoEndUser() error {
	return &domain.AccountError{Code: domain.AccountCodeNoEndUser,
		Msg: "this connection works through the accounts of an app's customers, and nobody is named here; start the task with end_user_id"}
}

// callAccount is the account a call goes through: none for a connection with
// an account of its own, else the one of the end user the run is for. The graph
// is asked about that account in every call; the row alone lets nothing through.
func (s *Service) callAccount(ctx context.Context, ws scope.Workspace, conn domain.Connection, call api.OpenAPICall) (domain.Account, error) {
	if conn.Accounts != domain.AccountsEndUser {
		return domain.Account{}, nil
	}
	if call.EndUserID == "" {
		return domain.Account{}, errNoEndUser()
	}
	if s.d.Graph == nil {
		return domain.Account{}, errors.New("calling through an end user's account needs the authorization graph")
	}
	connID, err := uuid.Parse(conn.ID)
	if err != nil {
		return domain.Account{}, err
	}
	var all []domain.Account
	if err := s.readWS(ctx, ws, func(sess db.Session) error {
		var err error
		all, err = s.d.Accounts.List(ctx, sess, connID, &call.EndUserID, parseIDs(call.Accounts))
		return err
	}); err != nil {
		return domain.Account{}, err
	}
	refused := &domain.AccountError{Code: domain.AccountCodeRefused, Msg: "the account the task names belongs to someone else"}
	for _, a := range all {
		if a.EndUserID != call.EndUserID {
			return domain.Account{}, refused
		}
	}
	picked, err := domain.PickAccount(all, call.Accounts)
	if err != nil {
		return domain.Account{}, err
	}
	ok, err := s.d.Graph.Check(ctx, authz.EndUserSubject(ws.ID(), call.EndUserID), authz.CanUse, authz.TypeConnectionAccount, picked.ID)
	if err != nil {
		return domain.Account{}, err
	}
	if !ok {
		return domain.Account{}, refused
	}
	return picked, nil
}

// accountLapsed marks an account the provider no longer lets in; the call has
// already failed for it, so a failed write is logged.
func (s *Service) accountLapsed(ctx context.Context, ws scope.Workspace, a domain.Account) {
	err := s.d.DB.Write(ctx, ws, func(ctx context.Context, sess db.Session) error {
		_, err := s.d.Accounts.SetStatus(ctx, sess, uuid.MustParse(a.ID), domain.AccountReauthRequired, s.d.Now())
		return err
	})
	if err != nil {
		s.d.Log.ErrorContext(ctx, "Failed to mark an end user's account as signed out", "account_id", a.ID, "error", err)
	}
}

// ErrAccountsNeedClient refuses end users' accounts on a connection nobody
// signed in to yet: it has no OAuth client to sign them in with.
var ErrAccountsNeedClient = &domain.Linked{Msg: "This connection has no OAuth app for your customers to sign in with. Sign in to it yourself first, or make it from the catalog for customers."}

// ErrAccountsConnected refuses to go back to one account while customers' are connected.
var ErrAccountsConnected = &domain.Linked{Msg: "Customers' accounts are connected here. Remove them first."}

// SetAccounts says whose accounts a connection works through. Turning it to
// end users drops the tokens of whoever signed in and keeps the OAuth client.
func (s *Service) SetAccounts(ctx context.Context, c authn.Caller, id uuid.UUID, mode string) error {
	if mode != domain.AccountsWorkspace && mode != domain.AccountsEndUser {
		return &domain.Invalid{Msg: "accounts must be 'workspace' or 'end_user'"}
	}
	if err := s.requireCredentialOwner(ctx, c, id.String()); err != nil {
		return err
	}
	return s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
		conn, ok, err := s.d.OpenAPIWrites.Lock(ctx, sess, id)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrConnectionNotFound()
		}
		if conn.Accounts == mode {
			return nil
		}
		if mode == domain.AccountsWorkspace {
			have, err := s.d.Accounts.List(ctx, sess, id, nil, nil)
			if err != nil {
				return err
			}
			if len(have) > 0 {
				return ErrAccountsConnected
			}
		} else if err := s.keepClientOnly(ctx, sess, c, conn); err != nil {
			return err
		}
		ok, err = s.d.Accounts.SetMode(ctx, sess, id, mode, s.d.Now())
		if err == nil && !ok {
			err = domain.ErrConnectionNotFound()
		}
		return err
	})
}

// keepClientOnly leaves of a connection's credentials what its end users sign
// in with: the OAuth client's secret.
func (s *Service) keepClientOnly(ctx context.Context, sess db.Session, c authn.Caller, conn domain.Connection) error {
	a, ok, err := s.templateAuth(ctx, sess, conn)
	if err != nil {
		return err
	}
	if !ok || a.AuthType != "oauth2" {
		return ErrAccountsNeedClient
	}
	id := uuid.MustParse(a.ID)
	if _, err := s.GetAuthConfigForUse(ctx, sess, c, id); err != nil {
		return err
	}
	insts, err := s.d.Auth.LinkedInstances(ctx, sess, id)
	if err != nil {
		return err
	}
	conns, err := s.d.Auth.LinkedConnections(ctx, sess, id)
	if err != nil {
		return err
	}
	if len(insts)+len(conns) > 1 {
		return &domain.Linked{Msg: "Another connection uses the same sign-in. Give this one a sign-in of its own first."}
	}
	creds, err := oaLoadCredentials(ctx, s.d.Secrets.Manager(sess, a.CreatedBy), a)
	if err != nil {
		return err
	}
	_, err = s.storeCredentials(ctx, sess, c, a.ID, clientSecretOf(creds))
	return err
}

func clientSecretOf(creds map[string]any) map[string]any {
	if v, ok := creds["client_secret"]; ok {
		return map[string]any{"client_secret": v}
	}
	return map[string]any{}
}

// templateAuth is the auth config that holds a connection's OAuth client.
func (s *Service) templateAuth(ctx context.Context, sess db.Session, conn domain.Connection) (domain.AuthConfig, bool, error) {
	if conn.AuthConfigID == nil {
		return domain.AuthConfig{}, false, nil
	}
	id, err := uuid.Parse(*conn.AuthConfigID)
	if err != nil {
		return domain.AuthConfig{}, false, err
	}
	return s.d.Auth.Get(ctx, sess, id)
}

// ConnectedAccounts is the accounts behind a connection and where its customers connect them.
type ConnectedAccounts struct {
	Items []domain.Account
	// ConnectHost is the app's own host the links open on; "" for AgentArea's.
	ConnectHost string
	// RedirectURI is what the connection's OAuth client must allow for them.
	RedirectURI string
}

// ListAccounts is the accounts connected behind a connection, newest first;
// endUser nil is everyone's.
func (s *Service) ListAccounts(ctx context.Context, c authn.Caller, id uuid.UUID, endUser *string) (ConnectedAccounts, error) {
	var out ConnectedAccounts
	err := s.read(ctx, c, func(sess db.Session) error {
		conn, ok, err := s.d.Connections.Get(ctx, sess, id)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrConnectionNotFound()
		}
		a, _, err := s.templateAuth(ctx, sess, conn)
		if err != nil {
			return err
		}
		site := s.siteOf(c.Workspace, a)
		out.ConnectHost, out.RedirectURI = site.host, site.redirectURI
		out.Items, err = s.d.Accounts.List(ctx, sess, id, endUser, nil)
		return err
	})
	return out, err
}

// Confirmation is an app saying a signed-in account is its customer's: Code is
// what the customer's browser came back with.
type Confirmation struct {
	EndUserID string
	Code      string
}

// ErrConfirmCode refuses a confirmation that does not prove the customer came back.
var ErrConfirmCode = &domain.Forbidden{Msg: "The connect_code is missing, used or expired, or belongs to another account."}

// ConfirmAccount lets tasks for the end user call through an account they
// signed in to. An API key brings the code the customer's browser returned
// with, so a link sent to someone else's customer attaches nothing; a signed-in
// member confirms an account by looking at it. Accounts of the same person that
// lapsed are replaced by it.
func (s *Service) ConfirmAccount(ctx context.Context, c authn.Caller, connID, id uuid.UUID, in Confirmation) (domain.Account, error) {
	if c.Credential == nil || c.Credential.Kind != authn.KindSession || in.Code != "" {
		if err := s.redeemConfirmCode(ctx, id, in.Code); err != nil {
			return domain.Account{}, err
		}
	}
	w, err := s.graphWriter()
	if err != nil {
		return domain.Account{}, err
	}
	a, err := s.confirmable(ctx, c, connID, id, in.EndUserID)
	if err != nil || a.Status == domain.AccountActive {
		return a, err
	}
	// The graph first, with no session held: until the row says active the
	// account is refused whatever the graph answers.
	if err := authz.GrantAccount(ctx, w, a.ID, a.ConnectionID, authz.EndUserSubject(c.Workspace.ID(), a.EndUserID)); err != nil {
		return domain.Account{}, err
	}
	var lapsed []domain.Account
	err = s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
		now, ok, err := s.d.Accounts.Lock(ctx, sess, connID, id)
		if err != nil {
			return err
		}
		if !ok || now.Status == domain.AccountReauthRequired {
			return domain.ErrAccountNotFound()
		}
		theirs, err := s.d.Accounts.List(ctx, sess, connID, &a.EndUserID, nil)
		if err != nil {
			return err
		}
		for _, o := range theirs {
			if o.Status == domain.AccountReauthRequired {
				lapsed = append(lapsed, o)
			}
		}
		_, err = s.d.Accounts.SetStatus(ctx, sess, id, domain.AccountActive, s.d.Now())
		return err
	})
	if err != nil {
		return domain.Account{}, err
	}
	a.Status = domain.AccountActive
	for _, o := range lapsed {
		if err := s.dropAccount(ctx, c, o); err != nil {
			s.d.Log.ErrorContext(ctx, "Failed to remove an account its owner signed in to again", "account_id", o.ID, "error", err)
		}
	}
	return a, nil
}

// confirmable is the account id of endUser on the connection, one that lapsed refused.
func (s *Service) confirmable(ctx context.Context, c authn.Caller, connID, id uuid.UUID, endUser string) (domain.Account, error) {
	var found []domain.Account
	if err := s.read(ctx, c, func(sess db.Session) (err error) {
		found, err = s.d.Accounts.List(ctx, sess, connID, &endUser, nil)
		return err
	}); err != nil {
		return domain.Account{}, err
	}
	for _, a := range found {
		if a.ID != id.String() {
			continue
		}
		if a.Status == domain.AccountReauthRequired {
			return domain.Account{}, &domain.Linked{Msg: "This account must be signed in to again."}
		}
		return a, nil
	}
	return domain.Account{}, domain.ErrAccountNotFound()
}

func (s *Service) redeemConfirmCode(ctx context.Context, id uuid.UUID, code string) error {
	if code == "" {
		return ErrConfirmCode
	}
	account, ok, err := s.d.KV.GetDel(ctx, confirmKey+code)
	if err != nil {
		return err
	}
	if !ok || account != id.String() {
		return ErrConfirmCode
	}
	return nil
}

// DeleteAccount removes an account with its tokens; the next call for its
// person is refused.
func (s *Service) DeleteAccount(ctx context.Context, c authn.Caller, connID, id uuid.UUID) error {
	var a domain.Account
	if err := s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
		got, ok, err := s.d.Accounts.Lock(ctx, sess, connID, id)
		if err == nil && !ok {
			err = domain.ErrAccountNotFound()
		}
		a = got
		return err
	}); err != nil {
		return err
	}
	return s.dropAccount(ctx, c, a)
}

// dropAccount withdraws the account in the graph first, so a failure after it
// leaves an account nothing may use.
func (s *Service) dropAccount(ctx context.Context, c authn.Caller, a domain.Account) error {
	w, err := s.graphWriter()
	if err != nil {
		return err
	}
	if err := authz.RevokeAccount(ctx, w, a.ID, a.ConnectionID, authz.EndUserSubject(c.Workspace.ID(), a.EndUserID)); err != nil {
		return err
	}
	auth, err := uuid.Parse(a.AuthConfigID)
	if err != nil {
		return err
	}
	return s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
		if _, err := s.d.Secrets.Manager(sess, c.UserID).Delete(ctx, domain.SecretKeyFor(a.AuthConfigID)); err != nil {
			return err
		}
		_, err := s.d.Auth.Delete(ctx, sess, auth)
		return err
	})
}
