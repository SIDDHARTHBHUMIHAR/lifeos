package github

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/siddharth/lifeos/backend/internal/modules/auth"
	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
	"github.com/siddharth/lifeos/backend/internal/modules/users"
)

const (
	modeLogin   = "login"
	modeConnect = "connect"
	stateTTL    = 10 * time.Minute
)

// Flow errors carry a stable code that the frontend turns into a message.
type FlowError struct{ Code string }

func (e *FlowError) Error() string { return "github oauth: " + e.Code }

var (
	errStateInvalid      = &FlowError{"state_invalid"}
	errAccessDenied      = &FlowError{"access_denied"}
	errExchangeFailed    = &FlowError{"exchange_failed"}
	errNoVerifiedEmail   = &FlowError{"no_verified_email"}
	errEmailInUse        = &FlowError{"email_in_use"}
	errLinkedElsewhere   = &FlowError{"linked_to_another_user"}
	errOtherAccountLinkd = &FlowError{"different_github_account_linked"}
	errSessionMismatch   = &FlowError{"session_mismatch"}
)

type Service struct {
	client       *Client
	store        *Store
	rdb          *redis.Client
	auth         *auth.Service
	users        *users.Repository
	integrations *integrations.Service
}

func NewService(client *Client, store *Store, rdb *redis.Client, authSvc *auth.Service, usersRepo *users.Repository, integrationsSvc *integrations.Service) *Service {
	return &Service{client: client, store: store, rdb: rdb, auth: authSvc, users: usersRepo, integrations: integrationsSvc}
}

type oauthState struct {
	Mode     string    `json:"mode"`
	UserID   uuid.UUID `json:"user_id,omitempty"`
	Verifier string    `json:"verifier"`
}

// Begin records a pending authorisation and returns the GitHub URL plus the state value, which
// the caller also pins to the browser in a cookie (so a callback cannot be replayed in another browser).
func (s *Service) Begin(ctx context.Context, mode string, userID uuid.UUID) (authorizeURL, state string, err error) {
	state, err = randomToken()
	if err != nil {
		return "", "", err
	}
	verifier, err := randomToken()
	if err != nil {
		return "", "", err
	}
	b, _ := json.Marshal(oauthState{Mode: mode, UserID: userID, Verifier: verifier})
	if err := s.rdb.Set(ctx, stateKey(state), b, stateTTL).Err(); err != nil {
		return "", "", err
	}
	sum := sha256.Sum256([]byte(verifier))
	return s.client.AuthorizeURL(state, base64.RawURLEncoding.EncodeToString(sum[:])), state, nil
}

// CallbackResult tells the handler where to send the browser.
type CallbackResult struct {
	Mode         string
	SessionToken string // set when the user has just signed in
}

// Complete finishes the flow. currentUser is the signed-in user, if any.
func (s *Service) Complete(ctx context.Context, state, code string, currentUser *uuid.UUID, client auth.ClientInfo) (*CallbackResult, error) {
	raw, err := s.rdb.GetDel(ctx, stateKey(state)).Bytes()
	if err != nil {
		return nil, errStateInvalid // unknown, expired or already used
	}
	var st oauthState
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, errStateInvalid
	}

	creds, err := s.client.ExchangeCode(ctx, code, st.Verifier)
	if err != nil {
		return &CallbackResult{Mode: st.Mode}, errExchangeFailed
	}
	var me ghUser
	if _, err := s.client.get(ctx, creds.AccessToken, "/user", &me); err != nil {
		return &CallbackResult{Mode: st.Mode}, fmt.Errorf("fetch github user: %w", err)
	}
	identity := auth.ExternalIdentity{
		Provider: ProviderName, ProviderUserID: strconv.FormatInt(me.ID, 10), Login: me.Login, DisplayName: me.Name,
	}

	switch st.Mode {
	case modeConnect:
		return &CallbackResult{Mode: modeConnect}, s.completeConnect(ctx, st, currentUser, identity, creds)
	case modeLogin:
		token, err := s.completeLogin(ctx, identity, creds, client)
		return &CallbackResult{Mode: modeLogin, SessionToken: token}, err
	default:
		return nil, errStateInvalid
	}
}

func (s *Service) completeConnect(ctx context.Context, st oauthState, currentUser *uuid.UUID, id auth.ExternalIdentity, creds *integrations.Credentials) error {
	if currentUser == nil || *currentUser != st.UserID {
		return errSessionMismatch
	}
	switch err := s.auth.LinkIdentity(ctx, st.UserID, id); {
	case errors.Is(err, auth.ErrIdentityLinkedElsewhere):
		return errLinkedElsewhere
	case errors.Is(err, auth.ErrDifferentIdentityLinked):
		return errOtherAccountLinkd
	case err != nil:
		return err
	}
	return s.connect(ctx, st.UserID, id, creds)
}

func (s *Service) completeLogin(ctx context.Context, id auth.ExternalIdentity, creds *integrations.Credentials, client auth.ClientInfo) (string, error) {
	userID, err := s.auth.FindUserByIdentity(ctx, id)
	if err != nil {
		return "", err
	}

	if userID != nil {
		// Returning user: refresh stored tokens only if they still have GitHub connected as a
		// data source. A user who disconnected it stays disconnected.
		if _, err := s.integrations.Get(ctx, *userID, ProviderName); err == nil {
			if err := s.connect(ctx, *userID, id, creds); err != nil {
				return "", err
			}
		} else if !errors.Is(err, integrations.ErrNotFound) {
			return "", err
		}
		return s.auth.StartSession(ctx, *userID, client)
	}

	// New user: requires a verified primary email that no account uses yet.
	email, err := s.primaryVerifiedEmail(ctx, creds.AccessToken)
	if err != nil {
		return "", err
	}
	if _, err := s.users.FindByEmail(ctx, email); err == nil {
		return "", errEmailInUse
	} else if !errors.Is(err, users.ErrNotFound) {
		return "", err
	}
	id.Email = email
	u, err := s.auth.RegisterWithIdentity(ctx, id)
	if errors.Is(err, users.ErrEmailTaken) {
		return "", errEmailInUse
	}
	if err != nil {
		return "", err
	}
	if err := s.connect(ctx, u.ID, id, creds); err != nil {
		return "", err
	}
	return s.auth.StartSession(ctx, u.ID, client)
}

func (s *Service) connect(ctx context.Context, userID uuid.UUID, id auth.ExternalIdentity, creds *integrations.Credentials) error {
	_, err := s.integrations.Connect(ctx, integrations.ConnectInput{
		UserID: userID, Provider: ProviderName, ExternalAccountID: id.ProviderUserID,
		ExternalAccountName: id.Login, Credentials: creds,
	})
	return err
}

func (s *Service) primaryVerifiedEmail(ctx context.Context, token string) (string, error) {
	var emails []ghEmail
	if _, err := s.client.get(ctx, token, "/user/emails", &emails); err != nil {
		// 403/404 here means the app lacks the "Email addresses" permission.
		return "", errNoVerifiedEmail
	}
	for _, e := range emails {
		if e.Primary && e.Verified {
			return e.Email, nil
		}
	}
	return "", errNoVerifiedEmail
}

func (s *Service) InstallURL() string { return s.client.InstallURL() }

func (s *Service) Overview(ctx context.Context, userID uuid.UUID) (*Overview, error) {
	return s.store.Overview(ctx, userID)
}

func (s *Service) Repositories(ctx context.Context, userID uuid.UUID) ([]RepositoryWithStatus, error) {
	return s.store.ListRepositories(ctx, userID)
}

func (s *Service) Health(ctx context.Context, userID uuid.UUID) ([]RepoHealth, error) {
	return s.store.Health(ctx, userID, time.Now().UTC())
}

func (s *Service) Report(ctx context.Context, userID, repoID uuid.UUID, weeks int) (*RepoReport, error) {
	return s.store.Report(ctx, userID, repoID, weeks, time.Now().UTC())
}

func (s *Service) Activity(ctx context.Context, userID uuid.UUID, limit int) ([]ActivityItem, error) {
	return s.store.RecentActivity(ctx, userID, limit)
}

func (s *Service) WorkflowRuns(ctx context.Context, userID uuid.UUID, failedOnly bool, limit int) ([]RunWithRepo, error) {
	return s.store.RecentWorkflowRuns(ctx, userID, failedOnly, limit)
}

func (s *Service) Contributions(ctx context.Context, userID uuid.UUID, days int) ([]DayCount, error) {
	return s.store.Contributions(ctx, userID, time.Now().UTC().AddDate(0, 0, -days))
}

func stateKey(state string) string { return "github:oauth-state:" + state }

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
