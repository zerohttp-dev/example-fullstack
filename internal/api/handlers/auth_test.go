package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	zh "go.zerohttp.dev/zerohttp/v2"
	"go.zerohttp.dev/zerohttp/v2/middleware/jwtauth"
	"go.zerohttp.dev/zerohttp/v2/openapi"

	"go.zerohttp.dev/example-fullstack/internal/auth"
	"go.zerohttp.dev/example-fullstack/internal/models"
	"go.zerohttp.dev/example-fullstack/internal/store"
)

const testJWTSecret = "test-secret-that-is-at-least-32-bytes!"

func newTestAuthHandler(t *testing.T) (*AuthHandler, store.DataStore) {
	t.Helper()

	data := store.NewMemory()
	tokens := auth.NewTokenStore([]byte(testJWTSecret), jwtauth.HS256Config{Issuer: "test"}, nil)
	cfg := jwtauth.Config{
		Store:           tokens,
		AccessTokenTTL:  time.Minute,
		RefreshTokenTTL: time.Hour,
		Cookie: jwtauth.CookieConfig{
			Enabled:     true,
			Name:        jwtauth.DefaultCookieConfig().Name,
			RefreshName: jwtauth.DefaultCookieConfig().RefreshName,
			Path:        "/api",
			RefreshPath: "/api/auth",
			Secure:      new(bool),
		},
	}

	return &AuthHandler{
		Store:      data,
		TokenStore: tokens,
		JWT:        cfg,
		RateLimit:  60,
		RateWindow: time.Minute,
	}, data
}

func TestAuthHandlerRegister(t *testing.T) {
	h, data := newTestAuthHandler(t)
	w := httptest.NewRecorder()

	resp, err := h.Register(
		w,
		httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/register", nil),
		&models.UserRegisterRequest{Name: "Ada", Email: "ada@example.com", Password: "secret123"},
	)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if resp.ID == "" || resp.Name != "Ada" || resp.Email != "ada@example.com" {
		t.Fatalf("Register = %+v, want Ada with an ID", resp)
	}

	stored, err := data.UserByEmail(context.Background(), "ada@example.com")
	if err != nil {
		t.Fatalf("UserByEmail: %v", err)
	}
	if stored.PasswordHash == "" || stored.PasswordHash == "secret123" {
		t.Fatalf("stored password hash = %q, want an encoded hash", stored.PasswordHash)
	}

	if access := findCookie(w.Result().Cookies(), jwtauth.DefaultCookieConfig().Name); access == nil || access.Value == "" {
		t.Fatal("Register did not set an access-token cookie")
	}
	if refresh := findCookie(w.Result().Cookies(), jwtauth.DefaultCookieConfig().RefreshName); refresh == nil || refresh.Value == "" {
		t.Fatal("Register did not set a refresh-token cookie")
	}
}

func TestAuthHandlerRegisterConflict(t *testing.T) {
	h, _ := newTestAuthHandler(t)
	req := &models.UserRegisterRequest{Name: "Ada", Email: "ada@example.com", Password: "secret123"}

	if _, err := h.Register(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/register", nil), req); err != nil {
		t.Fatalf("first Register: %v", err)
	}

	_, err := h.Register(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/register", nil), req)
	assertProblem(t, err, http.StatusConflict)
}

func TestAuthHandlerRegisterStoreFailure(t *testing.T) {
	boom := errors.New("database unavailable")
	h, _ := newTestAuthHandler(t)
	h.Store = failingAuthStore{err: boom}

	_, err := h.Register(
		httptest.NewRecorder(),
		httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/register", nil),
		&models.UserRegisterRequest{Name: "Ada", Email: "ada@example.com", Password: "secret123"},
	)
	if !errors.Is(err, boom) {
		t.Fatalf("error = %v, want %v", err, boom)
	}
}

func TestAuthHandlerRegisterTokenFailure(t *testing.T) {
	h, _ := newTestAuthHandler(t)
	h.JWT.Store = nil
	h.JWT.Generator = nil

	_, err := h.Register(
		httptest.NewRecorder(),
		httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/register", nil),
		&models.UserRegisterRequest{Name: "Ada", Email: "ada@example.com", Password: "secret123"},
	)
	if err == nil {
		t.Fatal("Register succeeded without a token generator")
	}
}

func TestAuthHandlerRegisterRefreshTokenFailure(t *testing.T) {
	h, _ := newTestAuthHandler(t)
	h.JWT.Generator = refreshFailGenerator{}

	_, err := h.Register(
		httptest.NewRecorder(),
		httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/register", nil),
		&models.UserRegisterRequest{Name: "Ada", Email: "ada@example.com", Password: "secret123"},
	)
	if err == nil {
		t.Fatal("Register succeeded without a refresh-token generator")
	}
}

func TestAuthHandlerHTTPRegisterValidation(t *testing.T) {
	h, _ := newTestAuthHandler(t)
	app := zh.New()
	h.RegisterRoutes(app)

	w := serveJSON(t, app, http.MethodPost, "/api/auth/register", map[string]string{
		"name": "A", "email": "not-an-email", "password": "short",
	})
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
}

func TestAuthHandlerLogin(t *testing.T) {
	h, _ := newTestAuthHandler(t)
	register := &models.UserRegisterRequest{Name: "Ada", Email: "ada@example.com", Password: "secret123"}
	if _, err := h.Register(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/register", nil), register); err != nil {
		t.Fatalf("Register: %v", err)
	}

	w := httptest.NewRecorder()
	resp, err := h.Login(
		w,
		httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/login", nil),
		&models.UserLoginRequest{Email: "ada@example.com", Password: "secret123"},
	)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if resp.Email != "ada@example.com" {
		t.Fatalf("Login = %+v, want ada@example.com", resp)
	}
	if access := findCookie(w.Result().Cookies(), jwtauth.DefaultCookieConfig().Name); access == nil || access.Value == "" {
		t.Fatal("Login did not set an access-token cookie")
	}
}

func TestAuthHandlerLoginFailures(t *testing.T) {
	h, _ := newTestAuthHandler(t)
	register := &models.UserRegisterRequest{Name: "Ada", Email: "ada@example.com", Password: "secret123"}
	if _, err := h.Register(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/register", nil), register); err != nil {
		t.Fatalf("Register: %v", err)
	}

	tests := []struct {
		name string
		req  *models.UserLoginRequest
	}{
		{name: "wrong password", req: &models.UserLoginRequest{Email: "ada@example.com", Password: "wrong-password"}},
		{name: "unknown email", req: &models.UserLoginRequest{Email: "nobody@example.com", Password: "secret123"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := h.Login(
				httptest.NewRecorder(),
				httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/login", nil),
				tc.req,
			)
			assertProblem(t, err, http.StatusUnauthorized)
		})
	}
}

func TestAuthHandlerLoginStoreFailure(t *testing.T) {
	boom := errors.New("database unavailable")
	h, _ := newTestAuthHandler(t)
	h.Store = failingAuthStore{err: boom}

	_, err := h.Login(
		httptest.NewRecorder(),
		httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/login", nil),
		&models.UserLoginRequest{Email: "ada@example.com", Password: "secret123"},
	)
	if !errors.Is(err, boom) {
		t.Fatalf("error = %v, want %v", err, boom)
	}
}

func TestAuthHandlerLoginTokenFailure(t *testing.T) {
	h, _ := newTestAuthHandler(t)
	register := &models.UserRegisterRequest{Name: "Ada", Email: "ada@example.com", Password: "secret123"}
	if _, err := h.Register(
		httptest.NewRecorder(),
		httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/register", nil),
		register,
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	h.JWT.Store = nil
	h.JWT.Generator = nil
	_, err := h.Login(
		httptest.NewRecorder(),
		httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/login", nil),
		&models.UserLoginRequest{Email: "ada@example.com", Password: "secret123"},
	)
	if err == nil {
		t.Fatal("Login succeeded without a token generator")
	}
}

func TestAuthHandlerRefreshTokenFailure(t *testing.T) {
	h, _ := newTestAuthHandler(t)
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/refresh", nil)
	token, err := jwtauth.GenerateRefreshToken(request, jwtauth.HS256Claims{jwtauth.JWTClaimSubject: "usr_1"}, h.JWT)
	if err != nil {
		t.Fatalf("GenerateRefreshToken: %v", err)
	}
	request.AddCookie(&http.Cookie{Name: jwtauth.DefaultCookieConfig().RefreshName, Value: token})

	h.JWT.Generator = refreshFailGenerator{}
	if _, err := h.Refresh(httptest.NewRecorder(), request, (*openapi.NoBody)(nil)); err == nil {
		t.Fatal("Refresh succeeded without a refresh-token generator")
	}
}

func TestAuthHandlerMe(t *testing.T) {
	h, data := newTestAuthHandler(t)
	user, err := data.CreateUser(context.Background(), store.User{
		Name:         "Ada",
		Email:        "ada@example.com",
		PasswordHash: "hash",
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	resp, err := h.Me(
		httptest.NewRecorder(),
		requestWithUser(http.MethodGet, "/api/me", user.ID),
		(*openapi.NoBody)(nil),
	)
	if err != nil {
		t.Fatalf("Me: %v", err)
	}
	if resp.ID != user.ID || resp.Email != user.Email {
		t.Fatalf("Me = %+v, want %+v", resp, user)
	}
}

func TestAuthHandlerMeFailures(t *testing.T) {
	t.Run("unknown user", func(t *testing.T) {
		h, _ := newTestAuthHandler(t)
		_, err := h.Me(
			httptest.NewRecorder(),
			requestWithUser(http.MethodGet, "/api/me", "usr_missing"),
			(*openapi.NoBody)(nil),
		)
		assertProblem(t, err, http.StatusUnauthorized)
	})

	t.Run("missing claims", func(t *testing.T) {
		h, _ := newTestAuthHandler(t)
		_, err := h.Me(
			httptest.NewRecorder(),
			requestWithUser(http.MethodGet, "/api/me", ""),
			(*openapi.NoBody)(nil),
		)
		assertProblem(t, err, http.StatusUnauthorized)
	})

	t.Run("store failure", func(t *testing.T) {
		boom := errors.New("database unavailable")
		h, _ := newTestAuthHandler(t)
		h.Store = failingAuthStore{err: boom}

		_, err := h.Me(
			httptest.NewRecorder(),
			requestWithUser(http.MethodGet, "/api/me", "usr_1"),
			(*openapi.NoBody)(nil),
		)
		if !errors.Is(err, boom) {
			t.Fatalf("error = %v, want %v", err, boom)
		}
	})
}

func TestAuthHandlerLogoutWithoutToken(t *testing.T) {
	h, _ := newTestAuthHandler(t)
	w := httptest.NewRecorder()

	if _, err := h.Logout(w, httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/logout", nil), (*openapi.NoBody)(nil)); err != nil {
		t.Fatalf("Logout: %v", err)
	}

	for _, name := range []string{jwtauth.DefaultCookieConfig().Name, jwtauth.DefaultCookieConfig().RefreshName} {
		cookie := findCookie(w.Result().Cookies(), name)
		if cookie == nil {
			t.Errorf("Logout did not clear cookie %q", name)
		} else if cookie.MaxAge != -1 {
			t.Errorf("Logout cookie %q MaxAge = %d, want -1", name, cookie.MaxAge)
		}
	}
}

func TestAuthHandlerLogoutRevokesRefreshToken(t *testing.T) {
	h, _ := newTestAuthHandler(t)
	ctx := context.Background()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/logout", nil)

	token, err := jwtauth.GenerateRefreshToken(request, jwtauth.HS256Claims{jwtauth.JWTClaimSubject: "usr_1"}, h.JWT)
	if err != nil {
		t.Fatalf("GenerateRefreshToken: %v", err)
	}
	claims, err := h.TokenStore.Validate(ctx, token)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}

	request.AddCookie(&http.Cookie{Name: jwtauth.DefaultCookieConfig().RefreshName, Value: token})
	if _, err := h.Logout(httptest.NewRecorder(), request, (*openapi.NoBody)(nil)); err != nil {
		t.Fatalf("Logout: %v", err)
	}

	revoked, err := h.TokenStore.IsRevoked(ctx, claimsAsMap(claims))
	if err != nil {
		t.Fatalf("IsRevoked: %v", err)
	}
	if !revoked {
		t.Fatal("refresh token was not revoked")
	}
}

func TestAuthHandlerLogoutInvalidToken(t *testing.T) {
	h, _ := newTestAuthHandler(t)
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/logout", nil)
	request.AddCookie(&http.Cookie{Name: jwtauth.DefaultCookieConfig().RefreshName, Value: "not-a-token"})

	if _, err := h.Logout(httptest.NewRecorder(), request, (*openapi.NoBody)(nil)); err != nil {
		t.Fatalf("Logout: %v", err)
	}
}

func TestAuthHandlerLogoutRevocationFailure(t *testing.T) {
	boom := errors.New("revocation unavailable")
	h, _ := newTestAuthHandler(t)
	base := h.TokenStore
	h.TokenStore = revokeFailStore{TokenStore: base, err: boom}

	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/logout", nil)
	token, err := jwtauth.GenerateRefreshToken(request, jwtauth.HS256Claims{jwtauth.JWTClaimSubject: "usr_1"}, h.JWT)
	if err != nil {
		t.Fatalf("GenerateRefreshToken: %v", err)
	}
	request.AddCookie(&http.Cookie{Name: jwtauth.DefaultCookieConfig().RefreshName, Value: token})

	w := httptest.NewRecorder()
	_, err = h.Logout(w, request, (*openapi.NoBody)(nil))
	if !errors.Is(err, boom) {
		t.Fatalf("error = %v, want %v", err, boom)
	}
	if len(w.Result().Cookies()) != 0 {
		t.Errorf("Logout set cookies despite the revocation failure: %v", w.Result().Cookies())
	}
}

func TestAuthHandlerRefresh(t *testing.T) {
	h, _ := newTestAuthHandler(t)
	ctx := context.Background()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/refresh", nil)

	token, err := jwtauth.GenerateRefreshToken(request, jwtauth.HS256Claims{jwtauth.JWTClaimSubject: "usr_1"}, h.JWT)
	if err != nil {
		t.Fatalf("GenerateRefreshToken: %v", err)
	}
	request.AddCookie(&http.Cookie{Name: jwtauth.DefaultCookieConfig().RefreshName, Value: token})

	w := httptest.NewRecorder()
	if _, err := h.Refresh(w, request, (*openapi.NoBody)(nil)); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if access := findCookie(w.Result().Cookies(), jwtauth.DefaultCookieConfig().Name); access == nil || access.Value == "" {
		t.Fatal("Refresh did not set an access-token cookie")
	}

	claims, err := h.TokenStore.Validate(ctx, token)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	consumed, err := h.TokenStore.Consume(ctx, claimsAsMap(claims))
	if err != nil {
		t.Fatalf("Consume: %v", err)
	}
	if consumed {
		t.Fatal("refresh token was not single-use")
	}
}

func TestAuthHandlerRefreshFailures(t *testing.T) {
	h, _ := newTestAuthHandler(t)
	requestFor := func(token string) *http.Request {
		request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/refresh", nil)
		if token != "" {
			request.AddCookie(&http.Cookie{Name: jwtauth.DefaultCookieConfig().RefreshName, Value: token})
		}
		return request
	}

	accessToken, err := jwtauth.GenerateAccessToken(
		httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/refresh", nil),
		jwtauth.HS256Claims{jwtauth.JWTClaimSubject: "usr_1"},
		h.JWT,
	)
	if err != nil {
		t.Fatalf("GenerateAccessToken: %v", err)
	}

	tests := []struct {
		name  string
		token string
	}{
		{name: "missing cookie"},
		{name: "invalid token", token: "not-a-token"},
		{name: "access token", token: accessToken},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := h.Refresh(httptest.NewRecorder(), requestFor(tc.token), (*openapi.NoBody)(nil))
			assertProblem(t, err, http.StatusUnauthorized)
		})
	}
}

func TestAuthHandlerRefreshConsumeFailure(t *testing.T) {
	boom := errors.New("consume unavailable")
	h, _ := newTestAuthHandler(t)
	h.TokenStore = consumeFailStore{TokenStore: h.TokenStore, err: boom}

	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/refresh", nil)
	token, err := jwtauth.GenerateRefreshToken(request, jwtauth.HS256Claims{jwtauth.JWTClaimSubject: "usr_1"}, h.JWT)
	if err != nil {
		t.Fatalf("GenerateRefreshToken: %v", err)
	}
	request.AddCookie(&http.Cookie{Name: jwtauth.DefaultCookieConfig().RefreshName, Value: token})

	w := httptest.NewRecorder()
	_, err = h.Refresh(w, request, (*openapi.NoBody)(nil))
	if !errors.Is(err, boom) {
		t.Fatalf("error = %v, want %v", err, boom)
	}
	if len(w.Result().Cookies()) != 0 {
		t.Errorf("Refresh set cookies despite the consume failure: %v", w.Result().Cookies())
	}
}

func TestAuthHandlerRefreshIsSingleUse(t *testing.T) {
	h, _ := newTestAuthHandler(t)
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/refresh", nil)
	token, err := jwtauth.GenerateRefreshToken(request, jwtauth.HS256Claims{jwtauth.JWTClaimSubject: "usr_1"}, h.JWT)
	if err != nil {
		t.Fatalf("GenerateRefreshToken: %v", err)
	}
	request.AddCookie(&http.Cookie{Name: jwtauth.DefaultCookieConfig().RefreshName, Value: token})

	if _, err := h.Refresh(httptest.NewRecorder(), request, (*openapi.NoBody)(nil)); err != nil {
		t.Fatalf("first Refresh: %v", err)
	}

	_, err = h.Refresh(httptest.NewRecorder(), request, (*openapi.NoBody)(nil))
	assertProblem(t, err, http.StatusUnauthorized)
}

func TestAuthHandlerRefreshWithoutSubject(t *testing.T) {
	h, _ := newTestAuthHandler(t)
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/refresh", nil)
	token, err := jwtauth.GenerateRefreshToken(request, jwtauth.HS256Claims{}, h.JWT)
	if err != nil {
		t.Fatalf("GenerateRefreshToken: %v", err)
	}
	request.AddCookie(&http.Cookie{Name: jwtauth.DefaultCookieConfig().RefreshName, Value: token})

	_, err = h.Refresh(httptest.NewRecorder(), request, (*openapi.NoBody)(nil))
	assertProblem(t, err, http.StatusUnauthorized)
}

func TestAuthHandlerRefreshDefaultCookieName(t *testing.T) {
	h, _ := newTestAuthHandler(t)
	h.JWT.Cookie.RefreshName = ""
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/refresh", nil)
	token, err := jwtauth.GenerateRefreshToken(request, jwtauth.HS256Claims{jwtauth.JWTClaimSubject: "usr_1"}, h.JWT)
	if err != nil {
		t.Fatalf("GenerateRefreshToken: %v", err)
	}
	request.AddCookie(&http.Cookie{Name: jwtauth.DefaultCookieConfig().RefreshName, Value: token})

	if _, err := h.Refresh(httptest.NewRecorder(), request, (*openapi.NoBody)(nil)); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
}

func TestAuthHandlerLogoutDefaultCookieName(t *testing.T) {
	h, _ := newTestAuthHandler(t)
	h.JWT.Cookie.RefreshName = ""
	ctx := context.Background()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/auth/logout", nil)
	token, err := jwtauth.GenerateRefreshToken(request, jwtauth.HS256Claims{jwtauth.JWTClaimSubject: "usr_1"}, h.JWT)
	if err != nil {
		t.Fatalf("GenerateRefreshToken: %v", err)
	}
	claims, err := h.TokenStore.Validate(ctx, token)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	request.AddCookie(&http.Cookie{Name: jwtauth.DefaultCookieConfig().RefreshName, Value: token})

	if _, err := h.Logout(httptest.NewRecorder(), request, (*openapi.NoBody)(nil)); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	revoked, err := h.TokenStore.IsRevoked(ctx, claimsAsMap(claims))
	if err != nil {
		t.Fatalf("IsRevoked: %v", err)
	}
	if !revoked {
		t.Fatal("refresh token was not revoked")
	}
}

func TestAuthHandlerRegisterRoutes(t *testing.T) {
	h, _ := newTestAuthHandler(t)
	app := zh.New()
	h.RegisterRoutes(app)

	for _, route := range []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/auth/register"},
		{http.MethodPost, "/api/auth/login"},
		{http.MethodPost, "/api/auth/refresh"},
		{http.MethodPost, "/api/auth/logout"},
		{http.MethodGet, "/api/me"},
	} {
		if _, ok := app.RouteHandler(route.method, route.path); !ok {
			t.Errorf("%s %s is not registered", route.method, route.path)
		}
	}
}

func findCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

// failingAuthStore implements store.DataStore and returns err from the user
// lookups the auth handlers use.
type failingAuthStore struct {
	store.DataStore
	err error
}

func (s failingAuthStore) CreateUser(context.Context, store.User) (store.User, error) {
	return store.User{}, s.err
}

func (s failingAuthStore) UserByID(context.Context, string) (store.User, error) {
	return store.User{}, s.err
}

func (s failingAuthStore) UserByEmail(context.Context, string) (store.User, error) {
	return store.User{}, s.err
}

type revokeFailStore struct {
	auth.TokenStore
	err error
}

func (s revokeFailStore) Revoke(context.Context, map[string]any) error {
	return s.err
}

type consumeFailStore struct {
	auth.TokenStore
	err error
}

func (s consumeFailStore) Consume(context.Context, map[string]any) (bool, error) {
	return false, s.err
}

// refreshFailGenerator fails only when minting a refresh token.
type refreshFailGenerator struct{}

func (refreshFailGenerator) Generate(_ context.Context, _ jwtauth.JWTClaims, tokenType jwtauth.TokenType, _ time.Duration) (string, error) {
	if tokenType == jwtauth.RefreshToken {
		return "", errors.New("refresh generation failed")
	}
	return "access-token", nil
}
