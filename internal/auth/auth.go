package auth

import (
    "context"
    "crypto/rand"
    "encoding/hex"
    "errors"
    "fmt"
    "net/http"
    "os"
    "strconv"
    "strings"
    "time"

    "github.com/golang-jwt/jwt/v5"
    "golang.org/x/crypto/bcrypt"
)

type contextKey string

const (
    UserIDKey    contextKey = "user_id"
    UserRolesKey contextKey = "user_roles"
    UserTenantKey contextKey = "tenant_id"
)

var jwtSecret []byte

func init() {
    secret := os.Getenv("JWT_SECRET")
    if secret == "" {
        // Try to read from file
        data, err := os.ReadFile(".jwt_secret")
        if err == nil && len(data) > 0 {
            secret = strings.TrimSpace(string(data))
        } else {
            b := make([]byte, 32)
            rand.Read(b)
            secret = hex.EncodeToString(b)
            // Persist for next restart
            os.WriteFile(".jwt_secret", []byte(secret), 0600)
        }
    }
    jwtSecret = []byte(secret)
}

func HashPassword(password string) (string, error) {
    bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
    return string(bytes), err
}

func CheckPassword(hash, password string) bool {
    return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

type Claims struct {
    UserID       int      `json:"user_id"`
    TenantID     int      `json:"tenant_id"`
    Roles        []string `json:"roles"`
    TokenVersion int      `json:"token_version"`
    jwt.RegisteredClaims
}

func GenerateToken(userID, tenantID, tokenVersion int, roles []string) (string, error) {
    claims := Claims{
        UserID:       userID,
        TenantID:     tenantID,
        TokenVersion: tokenVersion,
        Roles:        roles,
        RegisteredClaims: jwt.RegisteredClaims{
            ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
            IssuedAt:  jwt.NewNumericDate(time.Now()),
            Subject:   strconv.Itoa(userID),
        },
    }
    token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
    return token.SignedString(jwtSecret)
}

func ValidateToken(tokenStr string) (*Claims, error) {
    token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (interface{}, error) {
        if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
            return nil, fmt.Errorf("unexpected signing method")
        }
        return jwtSecret, nil
    })
    if err != nil {
        return nil, err
    }
    claims, ok := token.Claims.(*Claims)
    if !ok || !token.Valid {
        return nil, errors.New("invalid token")
    }
    return claims, nil
}

func Middleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        authHeader := r.Header.Get("Authorization")
        if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
            http.Error(w, "missing or invalid Authorization header", http.StatusUnauthorized)
            return
        }
        tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
        claims, err := ValidateToken(tokenStr)
        if err != nil {
            http.Error(w, "unauthorized: "+err.Error(), http.StatusUnauthorized)
            return
        }
        ctx := context.WithValue(r.Context(), UserIDKey, claims.UserID)
        ctx = context.WithValue(ctx, UserRolesKey, claims.Roles)
        ctx = context.WithValue(ctx, UserTenantKey, claims.TenantID)
        next.ServeHTTP(w, r.WithContext(ctx))
    })
}
