package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gorilla/sessions"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/oauth2"
)

var (
	store        *sessions.CookieStore
	oidcProvider *oidc.Provider
	oauth2Config oauth2.Config
	verifier     *oidc.IDTokenVerifier
)

type EntraConfig struct {
	ClientID     string
	ClientSecret string
	TenantID     string
	RedirectURI  string
}

func InitEntra(pool *pgxpool.Pool) {
	sessionKey := make([]byte, 32)
	rand.Read(sessionKey)
	store = sessions.NewCookieStore(sessionKey)

	config := EntraConfig{
		ClientID:     os.Getenv("ENTRA_CLIENT_ID"),
		ClientSecret: os.Getenv("ENTRA_CLIENT_SECRET"),
		TenantID:     os.Getenv("ENTRA_TENANT_ID"),
		RedirectURI:  os.Getenv("ENTRA_REDIRECT_URI"),
	}
	if config.RedirectURI == "" {
		config.RedirectURI = "http://localhost:8080/auth/entra/callback"
	}

	if config.ClientID == "" {
		log.Println("ENTRA_CLIENT_ID not set. Entra ID authentication disabled.")
		return
	}

	ctx := context.Background()
	provider, err := oidc.NewProvider(ctx, fmt.Sprintf("https://login.microsoftonline.com/%s/v2.0", config.TenantID))
	if err != nil {
		log.Fatalf("Failed to init OIDC provider: %v", err)
	}
	oidcProvider = provider

	oauth2Config = oauth2.Config{
		ClientID:     config.ClientID,
		ClientSecret: config.ClientSecret,
		RedirectURL:  config.RedirectURI,
		Endpoint:     provider.Endpoint(),
		Scopes:       []string{oidc.ScopeOpenID, "profile", "email", "User.Read"},
	}

	verifier = provider.Verifier(&oidc.Config{ClientID: config.ClientID})
	log.Println("Entra ID authentication enabled")
}

type EntraClaims struct {
	Sub   string `json:"sub"`
	Tid   string `json:"tid"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

func LoginHandler(w http.ResponseWriter, r *http.Request) {
	if oidcProvider == nil {
		http.Error(w, "Entra ID not configured", http.StatusServiceUnavailable)
		return
	}
	state := make([]byte, 16)
	rand.Read(state)
	stateStr := hex.EncodeToString(state)
	session, _ := store.Get(r, "entra-session")
	session.Values["state"] = stateStr
	session.Save(r, w)
	http.Redirect(w, r, oauth2Config.AuthCodeURL(stateStr), http.StatusFound)
}

func CallbackHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if oidcProvider == nil {
			http.Error(w, "Entra ID not configured", http.StatusServiceUnavailable)
			return
		}
		session, _ := store.Get(r, "entra-session")
		expectedState, _ := session.Values["state"].(string)
		if r.URL.Query().Get("state") != expectedState {
			http.Error(w, "Invalid state", http.StatusBadRequest)
			return
		}

		ctx := context.Background()
		code := r.URL.Query().Get("code")
		oauth2Token, err := oauth2Config.Exchange(ctx, code)
		if err != nil {
			http.Error(w, "Token exchange failed: "+err.Error(), http.StatusInternalServerError)
			return
		}

		rawIDToken, ok := oauth2Token.Extra("id_token").(string)
		if !ok {
			http.Error(w, "No id_token in response", http.StatusInternalServerError)
			return
		}

		idToken, err := verifier.Verify(ctx, rawIDToken)
		if err != nil {
			http.Error(w, "Token verification failed: "+err.Error(), http.StatusInternalServerError)
			return
		}

		var claims EntraClaims
		if err := idToken.Claims(&claims); err != nil {
			http.Error(w, "Failed to parse claims: "+err.Error(), http.StatusInternalServerError)
			return
		}

		var innoTenantID int
		err = pool.QueryRow(ctx, "SELECT id FROM core._tenant WHERE entra_tenant_id = $1", claims.Tid).Scan(&innoTenantID)
		if err != nil {
			err = pool.QueryRow(ctx, "INSERT INTO core._tenant (name, entra_tenant_id) VALUES ($1, $2) RETURNING id", claims.Tid, claims.Tid).Scan(&innoTenantID)
			if err != nil {
				http.Error(w, "Tenant not found and could not be created", http.StatusForbidden)
				return
			}
		}

		var userID int
		err = pool.QueryRow(ctx, "SELECT id FROM core._user WHERE external_id = $1", claims.Sub).Scan(&userID)
		if err != nil {
			err = pool.QueryRow(ctx,
				"INSERT INTO core._user (tenant_id, name, email, external_id) VALUES ($1, $2, $3, $4) RETURNING id",
				innoTenantID, claims.Name, claims.Email, claims.Sub).Scan(&userID)
			if err != nil {
				http.Error(w, "User creation failed: "+err.Error(), http.StatusInternalServerError)
				return
			}
		}

		sessionToken := make([]byte, 32)
		rand.Read(sessionToken)
		tokenStr := hex.EncodeToString(sessionToken)

		expiresAt := time.Now().Add(24 * time.Hour)
		_, err = pool.Exec(ctx,
			"INSERT INTO core.session (user_id, token, ip_address, user_agent, expires_at) VALUES ($1,$2,$3,$4,$5)",
			userID, tokenStr, r.RemoteAddr, r.UserAgent(), expiresAt)
		if err != nil {
			http.Error(w, "Session creation failed", http.StatusInternalServerError)
			return
		}

		session.Values["token"] = tokenStr
		session.Save(r, w)

		http.Redirect(w, r, os.Getenv("APP_HOME_URL"), http.StatusFound)
	}
}

func LogoutHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, _ := store.Get(r, "entra-session")
		tokenStr, _ := session.Values["token"].(string)
		if tokenStr != "" {
			pool.Exec(context.Background(), "DELETE FROM core.session WHERE token = $1", tokenStr)
		}
		session.Options.MaxAge = -1
		session.Save(r, w)
		http.Redirect(w, r, "/", http.StatusFound)
	}
}

// SessionMiddleware checks session cookie first, falls back to JWT Bearer
func SessionMiddleware(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Allow public endpoints
			if strings.HasPrefix(r.URL.Path, "/auth/") ||
				r.URL.Path == "/healthz" ||
				r.URL.Path == "/metrics" {
				next.ServeHTTP(w, r)
				return
			}

			var userID, tenantID int
			var roles []string

			// 1. Try session cookie
			session, _ := store.Get(r, "entra-session")
			if tokenStr, ok := session.Values["token"].(string); ok && tokenStr != "" {
				err := pool.QueryRow(context.Background(),
					`SELECT u.id, u.tenant_id FROM core._user u
					 JOIN core.session s ON u.id = s.user_id
					 WHERE s.token = $1 AND s.expires_at > now()`,
					tokenStr).Scan(&userID, &tenantID)
				if err == nil {
					rows, _ := pool.Query(context.Background(),
						"SELECT r.name FROM core.role r JOIN core.user_role ur ON r.id = ur.role_id WHERE ur.user_id = $1", userID)
					if rows != nil {
						defer rows.Close()
						for rows.Next() {
							var role string
							rows.Scan(&role)
							roles = append(roles, role)
						}
					}
					// Set context and proceed
					ctx := context.WithValue(r.Context(), "user_id", userID)
					ctx = context.WithValue(ctx, "tenant_id", tenantID)
					ctx = context.WithValue(ctx, "user_roles", roles)
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
			}

			// 2. Fall back to JWT Bearer token
			authHeader := r.Header.Get("Authorization")
			if strings.HasPrefix(authHeader, "Bearer ") {
				jwtToken := strings.TrimPrefix(authHeader, "Bearer ")
				claims, err := ValidateToken(jwtToken)
				if err == nil {
					ctx := context.WithValue(r.Context(), "user_id", claims.UserID)
					ctx = context.WithValue(ctx, "tenant_id", claims.TenantID)
					ctx = context.WithValue(ctx, "user_roles", claims.Roles)
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
				log.Printf("JWT fallback validation failed: %v", err)
			}

			http.Error(w, "Unauthorized", http.StatusUnauthorized)
		})
	}
}
