// Package auth validates access JWTs issued by the FastAPI service (HS256 + kid rotation).
package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/golang-jwt/jwt/v5"

	"vt-meeting/realtime/internal/config"
)

// Claims carries identity extracted from a validated access token.
type Claims struct {
	UserID    string
	SessionID string
	Role      string
	JTI       string
	// DisplayName / AvatarURL are optional OpenID-style claims (server-issued only; used for reaction UX).
	DisplayName string
	AvatarURL   string
	// ExpUnix is JWT exp (seconds since epoch).
	ExpUnix int64
}

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrWrongType    = errors.New("token type is not access")
)

// ParseAccessToken validates signature, exp, iss, aud, and access-only type.
func ParseAccessToken(raw string, cfg config.Settings) (*Claims, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrInvalidToken
	}
	mc := jwt.MapClaims{}
	tok, err := jwt.ParseWithClaims(raw, &mc, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method")
		}
		kid, _ := t.Header["kid"].(string)
		secret, err := resolveSecret(cfg, kid)
		if err != nil {
			return nil, err
		}
		return []byte(secret), nil
	},
		jwt.WithIssuer(cfg.JWTIssuer),
		jwt.WithAudience(cfg.JWTAudience),
		jwt.WithIssuedAt(),
		jwt.WithExpirationRequired(),
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
	)
	if err != nil || !tok.Valid {
		return nil, ErrInvalidToken
	}
	// Hard-enforce access-only; reject refresh tokens explicitly (defense in depth vs WithAudience/iss).
	typ, _ := mc["type"].(string)
	if equalFold(typ, "refresh") {
		return nil, ErrWrongType
	}
	if typ != "access" {
		return nil, ErrWrongType
	}
	if !audienceMatches(mc, cfg.JWTAudience) {
		return nil, ErrInvalidToken
	}
	sub, _ := mc["sub"].(string)
	if sub == "" {
		return nil, ErrInvalidToken
	}
	role, _ := mc["role"].(string)
	if role == "" {
		role = "user"
	}
	jti, _ := mc["jti"].(string)
	sess, _ := mc["session_id"].(string)

	if IsRevoked(jti) {
		return nil, ErrInvalidToken
	}

	var expUnix int64
	switch e := mc["exp"].(type) {
	case float64:
		expUnix = int64(e)
	case int64:
		expUnix = e
	case json.Number:
		v, _ := e.Int64()
		expUnix = v
	}

	displayName := sanitizeDisplayName(mc)
	avatarURL := sanitizeAvatarURL(mc)

	return &Claims{
		UserID:      sub,
		SessionID:   sess,
		Role:        role,
		JTI:         jti,
		DisplayName: displayName,
		AvatarURL:   avatarURL,
		ExpUnix:     expUnix,
	}, nil
}

func sanitizeDisplayName(mc jwt.MapClaims) string {
	s, _ := mc["name"].(string)
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	r := []rune(s)
	if len(r) > 128 {
		s = string(r[:128])
	}
	return s
}

func sanitizeAvatarURL(mc jwt.MapClaims) string {
	s, _ := mc["picture"].(string)
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 512 || !strings.HasPrefix(s, "https://") || !utf8.ValidString(s) {
		return ""
	}
	return s
}

func equalFold(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

// audienceMatches verifies aud claim after jwt.Parse (defense in depth with jwt.WithAudience).
func audienceMatches(mc jwt.MapClaims, want string) bool {
	want = strings.TrimSpace(want)
	if want == "" {
		return true
	}
	switch v := mc["aud"].(type) {
	case string:
		return v == want
	case []string:
		for _, s := range v {
			if s == want {
				return true
			}
		}
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok && s == want {
				return true
			}
		}
	}
	return false
}

func resolveSecret(cfg config.Settings, kid string) (string, error) {
	if cfg.JWTVerificationKeysJSON != "" {
		var m map[string]string
		if err := json.Unmarshal([]byte(cfg.JWTVerificationKeysJSON), &m); err != nil {
			return "", fmt.Errorf("JWT verification keys: %w", err)
		}
		if kid != "" {
			if s, ok := m[kid]; ok && s != "" {
				return s, nil
			}
		}
		for _, s := range m {
			if s != "" {
				return s, nil
			}
		}
	}
	if cfg.JWTSecret == "" {
		return "", fmt.Errorf("REALTIME_JWT_SECRET (or REALTIME_JWT_VERIFICATION_KEYS_JSON) required")
	}
	return cfg.JWTSecret, nil
}

// IsRevoked is a stub for future JTI checks against Redis/API.
func IsRevoked(_ string) bool {
	return false
}
