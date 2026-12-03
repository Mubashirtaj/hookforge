package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const CookieName = "wh_admin_session"

// CreateSessionCookie generates an HttpOnly cookie valid for 24 hours
func CreateSessionCookie(secret string) *http.Cookie {
	expiry := time.Now().Add(24 * time.Hour).Unix()
	payload := fmt.Sprintf("admin:%d", expiry)

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	sig := hex.EncodeToString(mac.Sum(nil))

	return &http.Cookie{
		Name:     CookieName,
		Value:    payload + "." + sig,
		Path:     "/",
		HttpOnly: true,                    // JS (XSS) isay read nahi kar sakta
		SameSite: http.SameSiteStrictMode, // CSRF attacks se bachata hai
		MaxAge:   86400,                   // 24 hours
	}
}

// VerifySessionCookie checks signature and expiration
func VerifySessionCookie(r *http.Request, secret string) bool {
	cookie, err := r.Cookie(CookieName)
	if err != nil {
		return false
	}

	parts := strings.Split(cookie.Value, ".")
	if len(parts) != 2 {
		return false
	}
	payload, sig := parts[0], parts[1]

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	expectedSig := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(sig), []byte(expectedSig)) {
		return false
	}

	payloadParts := strings.Split(payload, ":")
	if len(payloadParts) != 2 {
		return false
	}
	expiry, err := strconv.ParseInt(payloadParts[1], 10, 64)
	if err != nil || time.Now().Unix() > expiry {
		return false
	}

	return true
}
