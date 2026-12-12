package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type Claims struct {
	UserID  uint64 `json:"sub"`
	Name    string `json:"name"`
	Role    string `json:"role"`
	Expires int64  `json:"exp"`
}

func sign(data, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(data))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func CreateToken(id uint64, name, role, secret string, expiry time.Time) (string, time.Time, error) {
	if len(secret) < 32 {
		return "", time.Time{}, errors.New("JWT_SECRET minimal 32 karakter")
	}
	header, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	claims, err := json.Marshal(Claims{UserID: id, Name: name, Role: role, Expires: expiry.Unix()})
	if err != nil {
		return "", time.Time{}, err
	}
	enc := base64.RawURLEncoding
	body := enc.EncodeToString(header) + "." + enc.EncodeToString(claims)
	return body + "." + sign(body, secret), expiry, nil
}

func ParseToken(token, secret string) (*Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || len(secret) < 32 {
		return nil, errors.New("token tidak valid")
	}
	if !hmac.Equal([]byte(sign(parts[0]+"."+parts[1], secret)), []byte(parts[2])) {
		return nil, errors.New("signature tidak valid")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	var c Claims
	if err := json.Unmarshal(payload, &c); err != nil {
		return nil, err
	}
	if c.UserID == 0 || c.Expires <= time.Now().Unix() || (c.Role != "admin" && c.Role != "staff") {
		return nil, errors.New("token kedaluwarsa atau klaim tidak valid")
	}
	return &c, nil
}
