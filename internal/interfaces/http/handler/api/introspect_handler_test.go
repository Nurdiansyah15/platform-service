package api_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/app/port"
	"platform-service/internal/config"
	"platform-service/internal/infrastructure/jwttoken"
	"platform-service/internal/infrastructure/persistence"
	"platform-service/internal/testhelper"
)

const introspectPath = "/api/v1/oauth/introspect"

func introspect(c clientCredentials, token string) *httptest.ResponseRecorder {
	return testSrv.POSTForm(introspectPath, url.Values{"client_id": {c.ClientID}, "client_secret": {c.ClientSecret}, "token": {token}})
}

type introspectFixture struct {
	userWithSolution
	client    clientCredentials
	companyID string
	token     string
}

func newIntrospectFixture(t *testing.T) introspectFixture {
	t.Helper()
	f := introspectFixture{userWithSolution: newUserWithSolution(t)}
	f.client = mustCreateClient(t, f.solutionID, "usage:write")
	f.companyID = f.mustOwnedCompany(t, true)
	f.token = mustSwitchCompany(t, f.tok.AccessToken, f.companyID).AccessToken
	return f
}

func (f introspectFixture) active(t *testing.T) bool {
	t.Helper()
	w := introspect(f.client, f.token)
	require.Equal(t, 200, w.Code, w.Body.String())
	var got map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	if got["active"] == false {
		assert.Len(t, got, 1, "token tidak aktif tidak membocorkan apa pun")
	}
	return got["active"] == true
}

func TestIntrospect_ClientAuthentication(t *testing.T) {
	f := newIntrospectFixture(t)
	for name, c := range map[string]clientCredentials{
		"kosong":       {},
		"secret salah": {ClientID: f.client.ClientID, ClientSecret: "salah"},
		"tidak ada":    {ClientID: "cl_tidak_ada", ClientSecret: "x"},
	} {
		w := introspect(c, f.token)
		assert.Equal(t, 401, w.Code, name)
		assert.Contains(t, w.Body.String(), `"error":"invalid_client"`)
	}
	_, err := testSrv.DB.ExecContext(context.Background(), `UPDATE solution_clients SET status = 'revoked', revoked_at = NOW() WHERE client_id = $1`, f.client.ClientID)
	require.NoError(t, err)
	assert.Equal(t, 401, introspect(f.client, f.token).Code, "client dicabut")
}

func TestIntrospect_InvalidRequest(t *testing.T) {
	f := newIntrospectFixture(t)
	w := introspect(f.client, "")
	assert.Equal(t, 400, w.Code)
	assert.Contains(t, w.Body.String(), `"error":"invalid_request"`)

	// Token di query string diabaikan agar tidak menjadi kebiasaan yang bocor ke log.
	w = testSrv.POSTForm(introspectPath+"?token="+f.token, url.Values{"client_id": {f.client.ClientID}, "client_secret": {f.client.ClientSecret}})
	assert.Equal(t, 400, w.Code)

	basic := httptest.NewRequest("POST", "/", nil)
	basic.SetBasicAuth(f.client.ClientID, f.client.ClientSecret)
	h := map[string]string{"Authorization": basic.Header.Get("Authorization")}
	w = testSrv.POSTForm(introspectPath, url.Values{"client_id": {f.client.ClientID}, "token": {f.token}}, h)
	assert.Equal(t, 400, w.Code, "dua metode autentikasi")
}

func TestIntrospect_Active(t *testing.T) {
	f := newIntrospectFixture(t)
	basic := httptest.NewRequest("POST", "/", nil)
	basic.SetBasicAuth(f.client.ClientID, f.client.ClientSecret)
	w := testSrv.POSTForm(introspectPath, url.Values{"token": {f.token}, "token_type_hint": {"access_token"}},
		map[string]string{"Authorization": basic.Header.Get("Authorization")})
	require.Equal(t, 200, w.Code, w.Body.String())
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	var got struct {
		Active                  bool
		Iss, Sub, Aud, Sid, Cid string
		TokenType               string `json:"token_type"`
		Exp, Iat                int64
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.True(t, got.Active)
	assert.Equal(t, testSrv.Config.App.IssuerURL, got.Iss)
	assert.Equal(t, f.userID, got.Sub)
	assert.Equal(t, f.code, got.Aud)
	assert.Equal(t, f.companyID, got.Cid)
	assert.NotEmpty(t, got.Sid)
	assert.Equal(t, "Bearer", got.TokenType)
	assert.InDelta(t, time.Now().Unix(), got.Iat, 60)
	assert.Equal(t, got.Iat+int64(testSrv.Config.Auth.AccessTokenTTL.Seconds()), got.Exp)
}

func TestIntrospect_InactiveWhenStateChanges(t *testing.T) {
	exec := func(q string, args ...any) {
		_, err := testSrv.DB.ExecContext(context.Background(), q, args...)
		require.NoError(t, err)
	}
	for name, change := range map[string]func(f introspectFixture){
		"logout": func(f introspectFixture) {
			testSrv.POST("/api/v1/auth/logout", nil, testhelper.BearerHeader(f.token))
		},
		"user suspended": func(f introspectFixture) { testhelper.SetUserStatus(t, testSrv.DB, f.userID, "suspended") },
		"member suspended": func(f introspectFixture) {
			exec(`UPDATE company_members SET status = 'suspended' WHERE user_id = $1`, f.userID)
		},
		"company suspended": func(f introspectFixture) {
			exec(`UPDATE companies SET status = 'suspended' WHERE id = $1`, f.companyID)
		},
		"pindah company": func(f introspectFixture) {
			mustSwitchCompany(t, f.token, mustCreateCompany(t, testhelper.BearerHeader(f.token)))
		},
	} {
		f := newIntrospectFixture(t)
		require.True(t, f.active(t), name)
		change(f)
		assert.False(t, f.active(t), name)
	}
}

func TestIntrospect_OnlyOwnUserTokens(t *testing.T) {
	f := newIntrospectFixture(t)
	other := mustCreateClient(t, mustCreateSolution(t, testhelper.UniqueCode("oth")), "usage:write")
	for name, tc := range map[string]struct {
		c     clientCredentials
		token string
	}{
		"solution lain": {other, f.token},
		"token console": {f.client, testAdminTok},
		"token service": {f.client, mustServiceToken(t, f.client, "")},
		"refresh token": {f.client, f.tok.RefreshToken},
		"bukan token":   {f.client, "bukan-token"},
		"tanda tangan":  {f.client, f.token[:len(f.token)-6] + "AAAAAA"},
	} {
		w := introspect(tc.c, tc.token)
		require.Equal(t, 200, w.Code, name)
		assert.JSONEq(t, `{"active":false}`, w.Body.String(), name)
	}

	// Token sah untuk sesi milik orang lain.
	_, claims := mustLoginNewUserClaims(t)
	forged, err := testSrv.Issuer.IssueUserToken(context.Background(), port.UserTokenClaims{UserID: f.userID, SolutionCode: f.code, SessionID: claims})
	require.NoError(t, err)
	assert.JSONEq(t, `{"active":false}`, introspect(f.client, forged.Token).Body.String())
}

// mustLoginNewUserClaims mengembalikan token dan ID sesinya.
func mustLoginNewUserClaims(t *testing.T) (tokenPair, string) {
	t.Helper()
	tok, _, _ := mustLoginNewUser(t)
	w := testSrv.GET("/api/v1/auth/me", testhelper.BearerHeader(tok.AccessToken))
	var me struct {
		Session struct {
			ID string `json:"id"`
		} `json:"session"`
	}
	testhelper.DecodeBody(t, w, &me)
	return tok, me.Session.ID
}

// Authenticator memberi toleransi jam 30 detik; introspeksi tidak, karena dipakai operasi sensitif.
func TestIntrospect_NoClockLeeway(t *testing.T) {
	f := newIntrospectFixture(t)
	w := introspect(f.client, f.token)
	var got struct {
		Sid string `json:"sid"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	ring := jwttoken.NewKeyRing(persistence.NewPostgresSigningKeyRepository(testSrv.DB), testSrv.KeyStore)
	expired, err := jwttoken.NewIssuer(ring, testSrv.Config.App.IssuerURL, -5*time.Second).IssueUserToken(context.Background(),
		port.UserTokenClaims{UserID: f.userID, SolutionCode: f.code, SessionID: got.Sid, CompanyID: f.companyID})
	require.NoError(t, err)
	assert.Equal(t, 200, testSrv.GET("/api/v1/auth/me", testhelper.BearerHeader(expired.Token)).Code)
	assert.JSONEq(t, `{"active":false}`, introspect(f.client, expired.Token).Body.String())
}

// Gangguan database bukan "token tidak aktif".
func TestIntrospect_DatabaseFailureIsNotInactive(t *testing.T) {
	f := newIntrospectFixture(t)
	bad, err := testSrv.Issuer.IssueUserToken(context.Background(), port.UserTokenClaims{UserID: f.userID, SolutionCode: f.code, SessionID: "bukan-uuid"})
	require.NoError(t, err)
	assert.Equal(t, 500, introspect(f.client, bad.Token).Code)
}

func TestIntrospect_RateLimitSeparateFromToken(t *testing.T) {
	srv := testSrv.MustDerive(testhelper.WithRateLimit(config.RateLimitConfig{Window: time.Hour, TokenPerIP: 1, IntrospectPerIP: 2}))
	ip := uniqueIP() + ":1"
	for range 2 {
		assert.Equal(t, 401, srv.POSTFrom(ip, introspectPath, nil).Code)
	}
	w := srv.POSTFrom(ip, introspectPath, nil)
	assert.Equal(t, 429, w.Code)
	assert.Contains(t, w.Body.String(), `"error":`)
}

// ── Discovery ────────────────────────────────────────────────────────────────

func TestOpenIDConfiguration(t *testing.T) {
	w := testSrv.GET("/.well-known/openid-configuration")
	require.Equal(t, 200, w.Code)
	assert.Contains(t, w.Header().Get("Cache-Control"), "max-age")
	var got map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.Equal(t, "http://platform.test", got["issuer"])
	assert.Equal(t, "https://console.test/authorize", got["authorization_endpoint"])
	// Setiap endpoint yang diumumkan benar-benar terdaftar.
	for key, method := range map[string]string{"jwks_uri": "GET", "token_endpoint": "POST", "token_exchange_endpoint": "POST",
		"refresh_endpoint": "POST", "introspection_endpoint": "POST"} {
		u, err := url.Parse(got[key].(string))
		require.NoError(t, err)
		assert.Equal(t, "platform.test", u.Host)
		code := testSrv.GET(u.Path).Code
		if method == "POST" {
			code = testSrv.POST(u.Path, map[string]any{}).Code
		}
		assert.NotEqual(t, 404, code, key)
	}
}

// ── Company terakhir ─────────────────────────────────────────────────────────

func lastCompanies(t *testing.T, token string) []string {
	t.Helper()
	w := testSrv.GET("/api/v1/auth/companies", testhelper.BearerHeader(token))
	require.Equal(t, 200, w.Code, w.Body.String())
	var items []struct {
		ID     string `json:"id"`
		IsLast bool   `json:"is_last"`
	}
	testhelper.DecodeBody(t, w, &items)
	out := []string{}
	for _, it := range items {
		if it.IsLast {
			out = append(out, it.ID)
		}
	}
	return out
}

func TestAuthCompanies_Last(t *testing.T) {
	u := newUserWithSolution(t)
	a, b := u.mustOwnedCompany(t, true), u.mustOwnedCompany(t, true)
	assert.Empty(t, lastCompanies(t, u.tok.AccessToken), "belum pernah memilih")
	tok := mustSwitchCompany(t, u.tok.AccessToken, a)
	assert.Equal(t, []string{a}, lastCompanies(t, tok.AccessToken))
	tok = mustSwitchCompany(t, tok.AccessToken, b)
	assert.Equal(t, []string{b}, lastCompanies(t, tok.AccessToken))

	// Berlaku lintas sesi dan solution; login tetap tidak memilihkan company.
	fresh := mustLogin(t, u.email, testConsoleSolution)
	assert.Nil(t, fresh.CompanyID)
	assert.Equal(t, []string{b}, lastCompanies(t, fresh.AccessToken))

	// Switch yang ditolak tidak mengubahnya; company yang tidak lagi bisa dipilih tidak muncul.
	assert.NotEqual(t, 200, testSrv.POST("/api/v1/auth/switch-company", map[string]any{"company_id": mustCreateCompany(t, adminHeader())},
		testhelper.BearerHeader(fresh.AccessToken)).Code)
	assert.Equal(t, []string{b}, lastCompanies(t, fresh.AccessToken))
	_, err := testSrv.DB.ExecContext(context.Background(), `UPDATE companies SET status = 'suspended' WHERE id = $1`, b)
	require.NoError(t, err)
	assert.Empty(t, lastCompanies(t, fresh.AccessToken))
}

// ── SSO mobile ───────────────────────────────────────────────────────────────

func TestSSO_NativeRedirect(t *testing.T) {
	s := mustCreateSSOSolution(t)
	tok, _, _ := mustConsoleMember(t)
	for _, uri := range []string{"id.contoh.kasir:/callback", "id.contoh.kasir://callback", "id.contoh.kasir:/cb?x=1"} {
		w := testSrv.PATCH("/api/v1/solutions/"+s.ID, map[string]any{"redirect_uris": []string{uri}}, adminHeader())
		require.Equal(t, 200, w.Code, w.Body.String())
		verifier, challenge := pkcePair(t)
		s.RedirectURI = uri
		got := mustAuthorize(t, tok.AccessToken, authorizeBody(s, challenge))
		base, _, _ := strings.Cut(uri, "?")
		assert.Regexp(t, "^"+regexp.QuoteMeta(base)+`\?`, got.RedirectTo)
		u, err := url.Parse(got.RedirectTo)
		require.NoError(t, err)
		assert.Equal(t, got.Code, u.Query().Get("code"))
		assert.Equal(t, "xyz-state", u.Query().Get("state"))

		// PKCE dan kecocokan persis tetap wajib.
		other, _ := pkcePair(t)
		assert.Equal(t, 400, testSrv.POST("/api/v1/auth/token-exchange", exchangeBody(got.Code, other, uri)).Code)
		assert.Equal(t, 400, testSrv.POST("/api/v1/auth/token-exchange", exchangeBody(got.Code, verifier, uri+"/")).Code)
		assert.Equal(t, 200, testSrv.POST("/api/v1/auth/token-exchange", exchangeBody(got.Code, verifier, uri)).Code)

		body := authorizeBody(s, challenge)
		body["redirect_uri"] = uri + "x"
		assert.Equal(t, 422, testSrv.POST("/api/v1/auth/authorize", body, testhelper.BearerHeader(tok.AccessToken)).Code)
	}
}
