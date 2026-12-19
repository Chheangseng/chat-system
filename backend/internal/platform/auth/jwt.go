package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	TokenTypeAccess  = "access"
	TokenTypeRefresh = "refresh"
)

var (
	ErrInvalidToken = errors.New("invalid or expired token")
)

type Claims struct {
	UserID    uuid.UUID `json:"uid"`
	Username  string    `json:"username"`
	TokenType string    `json:"typ"`
	jwt.RegisteredClaims
}

type JWTManager struct {
	secret           []byte
	accessExpiresIn  time.Duration
	refreshExpiresIn time.Duration
}

func NewJWTManager(secret string, expiresIn time.Duration) *JWTManager {
	return NewJWTManagerWithRefresh(secret, expiresIn, 168*time.Hour)
}

func NewJWTManagerWithRefresh(secret string, accessExpiresIn, refreshExpiresIn time.Duration) *JWTManager {
	if accessExpiresIn == 0 {
		accessExpiresIn = 15 * time.Minute
	}
	if refreshExpiresIn == 0 {
		refreshExpiresIn = 168 * time.Hour
	}
	return &JWTManager{
		secret:           []byte(secret),
		accessExpiresIn:  accessExpiresIn,
		refreshExpiresIn: refreshExpiresIn,
	}
}

func (m *JWTManager) AccessExpiresIn() time.Duration {
	return m.accessExpiresIn
}

func (m *JWTManager) Generate(userID uuid.UUID, username string) (string, error) {
	return m.generate(userID, username, TokenTypeAccess, m.accessExpiresIn)
}

func (m *JWTManager) GenerateRefresh(userID uuid.UUID, username string) (string, error) {
	return m.generate(userID, username, TokenTypeRefresh, m.refreshExpiresIn)
}

func (m *JWTManager) generate(userID uuid.UUID, username, tokenType string, ttl time.Duration) (string, error) {
	now := time.Now().UTC()
	claims := Claims{
		UserID:    userID,
		Username:  username,
		TokenType: tokenType,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.NewString(),
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(m.secret)
	if err != nil {
		return "", fmt.Errorf("sign jwt: %w", err)
	}
	return signed, nil
}

func (m *JWTManager) Verify(tokenStr string) (*Claims, error) {
	return m.verify(tokenStr, TokenTypeAccess)
}

func (m *JWTManager) VerifyRefresh(tokenStr string) (*Claims, error) {
	return m.verify(tokenStr, TokenTypeRefresh)
}

func (m *JWTManager) verify(tokenStr, expectedType string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return m.secret, nil
	})
	if err != nil || !token.Valid {
		return nil, ErrInvalidToken
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || claims.UserID == uuid.Nil {
		return nil, ErrInvalidToken
	}
	// Accept legacy access tokens without typ claim only when verifying access tokens.
	if claims.TokenType == "" {
		if expectedType != TokenTypeAccess {
			return nil, ErrInvalidToken
		}
		claims.TokenType = TokenTypeAccess
	}
	if claims.TokenType != expectedType {
		return nil, ErrInvalidToken
	}
	return claims, nil
}
