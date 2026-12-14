package utils

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Claims 自定义载荷，只放鉴权必需的最小信息。
type Claims struct {
	UserID   uint64 `json:"uid"`
	Username string `json:"username"`
	jwt.RegisteredClaims
}

// TokenManager 负责签发与解析，配置注入而非全局变量，便于测试。
type TokenManager struct {
	secret []byte
	issuer string
	expire time.Duration
}

func NewTokenManager(secret, issuer string, expire time.Duration) *TokenManager {
	return &TokenManager{secret: []byte(secret), issuer: issuer, expire: expire}
}

// Generate 签发 token，返回 token 与其过期时间。
func (m *TokenManager) Generate(userID uint64, username string) (string, time.Time, error) {
	now := time.Now()
	expiresAt := now.Add(m.expire)

	claims := Claims{
		UserID:   userID,
		Username: username,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    m.issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(m.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("utils: 签发 token 失败: %w", err)
	}
	return signed, expiresAt, nil
}

// Parse 校验签名算法、签发者与有效期。
func (m *TokenManager) Parse(tokenString string) (*Claims, error) {
	claims := new(Claims)
	opts := []jwt.ParserOption{
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	}
	if m.issuer != "" {
		opts = append(opts, jwt.WithIssuer(m.issuer))
	}

	token, err := jwt.ParseWithClaims(tokenString, claims, func(*jwt.Token) (any, error) {
		return m.secret, nil
	}, opts...)
	if err != nil {
		return nil, fmt.Errorf("utils: 解析 token 失败: %w", err)
	}
	if !token.Valid {
		return nil, errors.New("utils: token 无效")
	}
	return claims, nil
}
