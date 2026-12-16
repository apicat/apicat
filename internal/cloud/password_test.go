package cloud

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPasswordLength(t *testing.T) {
	for _, tc := range []struct {
		password string
		valid    bool
	}{
		{strings.Repeat("密", 9), false},
		{strings.Repeat("密", 10), true},
		{strings.Repeat("🔑", 18), true},
		{strings.Repeat("🔑", 18) + "x", false},
	} {
		if validPassword(tc.password) != tc.valid {
			t.Errorf("unexpected result for %d characters, %d bytes", len([]rune(tc.password)), len(tc.password))
		}
	}
}

func TestChangePassword(t *testing.T) {
	dsn := os.Getenv("APICAT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set APICAT_TEST_DATABASE_URL to run password change integration tests")
	}
	ctx := t.Context()
	store, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	handler, err := Handler(store, nil, false, true)
	if err != nil {
		t.Fatal(err)
	}
	const old = "original-password"
	const next = "  新密码-password  "
	email := fmt.Sprintf("change-%d@example.test", time.Now().UnixNano())
	other := "other-" + email
	for _, address := range []string{email, other} {
		if err := store.register(ctx, address, old, ""); err != nil {
			t.Fatal(err)
		}
	}
	login := func(address string) string {
		t.Helper()
		token, err := store.login(ctx, address, old)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	web, cli, unrelated := login(email), login(email), login(other)
	user, err := store.identity(ctx, web)
	if err != nil {
		t.Fatal(err)
	}
	var oldHash []byte
	if err := store.pool.QueryRow(ctx, "SELECT password_hash FROM cloud_users WHERE id=$1", user.ID).Scan(&oldHash); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		current, password, key string
	}{
		{"wrong-password", next, "当前密码不正确"},
		{old, old, "新密码不能与当前密码相同"},
		{old, "short", "密码至少 10 个字符，最多 72 字节。"},
		{old, strings.Repeat("密", 25), "密码至少 10 个字符，最多 72 字节。"},
	} {
		var f *fault
		if _, err := store.changePassword(ctx, web, tc.current, tc.password); !errors.As(err, &f) || f.message.Key != tc.key {
			t.Fatalf("want %q, got %v", tc.key, err)
		}
	}
	if _, err := store.identity(ctx, cli); err != nil {
		t.Fatalf("failed change revoked another session: %v", err)
	}
	change := func(token, site string, want int) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(map[string]string{"currentPassword": old, "newPassword": next})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("PUT", "https://localhost/api/cloud/password", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Sec-Fetch-Site", site)
		if token != "" {
			req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("password change status %d, want %d", w.Code, want)
		}
		return w
	}
	change("", "same-origin", 401)
	change(web, "cross-site", 403)
	result := change(web, "same-origin", 200)
	cookies := result.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != cookieName || !cookies[0].HttpOnly || !cookies[0].Secure ||
		cookies[0].SameSite != http.SameSiteLaxMode || cookies[0].Value == web || strings.TrimSpace(result.Body.String()) != `{"ok":true}` {
		t.Fatal("expected a replacement session in an HTTP-only cookie")
	}
	fresh := cookies[0].Value
	if a, err := store.identity(ctx, fresh); err != nil || a != user {
		t.Fatalf("replacement session: %v", err)
	}
	for _, token := range []string{web, cli} {
		if _, err := store.identity(ctx, token); !errors.Is(err, errLogin) {
			t.Fatal("old session survived password change")
		}
	}
	if a, err := store.identity(ctx, unrelated); err != nil || a.Email != other {
		t.Fatal("changed another account's session")
	}
	if _, err := store.startSession(ctx, user.ID, oldHash); !errors.Is(err, errLogin) {
		t.Fatal("an in-flight login issued a session after the password changed")
	}
	if _, err := store.login(ctx, email, old); !errors.Is(err, errLogin) {
		t.Fatal("old password still works")
	}
	second, err := store.login(ctx, email, next)
	if err != nil {
		t.Fatalf("new password rejected: %v", err)
	}

	t.Run("expired session", func(t *testing.T) {
		digest := sha256.Sum256([]byte(unrelated))
		if _, err := store.pool.Exec(ctx, "UPDATE cloud_sessions SET expires_at=now() WHERE digest=$1", digest[:]); err != nil {
			t.Fatal(err)
		}
		if _, err := store.changePassword(ctx, unrelated, old, next); !errors.Is(err, errLogin) {
			t.Fatal("expired session could change the password")
		}
		if _, err := store.login(ctx, other, old); err != nil {
			t.Fatal("expired session changed the password")
		}
	})

	t.Run("competing changes", func(t *testing.T) {
		type result struct {
			token string
			err   error
		}
		results := make(chan result, 2)
		for i, token := range []string{fresh, second} {
			go func() {
				rotated, err := store.changePassword(ctx, token, next, fmt.Sprintf("replacement-%d", i))
				results <- result{rotated, err}
			}()
		}
		wins := 0
		for range 2 {
			r := <-results
			if errors.Is(r.err, errLogin) {
				continue
			}
			if r.err != nil {
				t.Error(r.err)
				continue
			}
			wins++
			if a, err := store.identity(ctx, r.token); err != nil || a != user {
				t.Error("winning session is invalid")
			}
		}
		if wins != 1 {
			t.Fatalf("expected one successful change, got %d", wins)
		}
	})
}
