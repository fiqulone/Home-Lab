package httpapi

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"homelabs/internal/httpapi/middleware"
	"homelabs/internal/modules/auth"
	"homelabs/internal/modules/sessions"
	"homelabs/internal/platform/secrets"
	"homelabs/internal/platform/sqlite"
)

func TestInitialSetup(t *testing.T) {
	t.Run("totp", func(t *testing.T) { initialSetup(t, false) })
	t.Run("deferred", func(t *testing.T) { initialSetup(t, true) })
}

func initialSetup(t *testing.T, skip bool) {
	root := t.TempDir()
	key := make([]byte, 32)
	rand.Read(key)
	t.Setenv("CREDENTIALS_DIRECTORY", root)
	if err := os.WriteFile(filepath.Join(root, "homelabs-totp"), key, 0400); err != nil {
		t.Fatal(err)
	}
	aead, err := secrets.LoadTOTP()
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(root, "panel")
	start := func() (http.Handler, *sqlite.Store) {
		store, err := sqlite.Open(t.Context(), state)
		if err != nil {
			t.Fatal(err)
		}
		return Access(sessions.New(store, auth.NewFactors(aead)), nil, state), store
	}
	h, store := start()
	var cookie *http.Cookie
	var csrf string
	call := func(path string, body any, status int) map[string]any {
		t.Helper()
		method := "POST"
		b, _ := json.Marshal(body)
		if body == nil {
			method = "GET"
			b = nil
		}
		r := httptest.NewRequest(method, "https://"+panelHost+"/lab/access/"+path, bytes.NewReader(b))
		r.Header.Set("Origin", middleware.Origin)
		r.Header.Set("X-Forwarded-Proto", "https")
		r.Header.Set("X-Real-IP", "127.0.0.1")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set(middleware.CSRFHeader, csrf)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: %d", path, w.Code)
		}
		if path == "setup/start" && status == 200 {
			cookie = checkedCookie(t, w, setupCookie)
			csrf = w.Header().Get(middleware.CSRFHeader)
		}
		var resp struct{ Data map[string]any }
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return resp.Data
	}
	if call("setup", nil, 200)["required"] != true {
		t.Fatal("welcome missing")
	}
	file := filepath.Join(state, "setup-code")
	code, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	input := map[string]string{"username": "owner", "localCode": "wrong"}
	call("setup/start", input, 403)
	input["localCode"] = strings.TrimSpace(string(code))
	seed := call("setup/start", input, 200)["seed"].(string)
	otp, err := totp.GenerateCode(seed, time.Now().Add(-30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	confirm := map[string]any{"password": rand.Text()[:11], "code": otp}
	call("setup/confirm", confirm, 422)
	confirm["password"] = rand.Text()[:12]
	token := csrf
	csrf = ""
	call("setup/confirm", confirm, 403)
	csrf = token
	confirm["code"] = "bad"
	call("setup/confirm", confirm, 403)
	if call("setup", nil, 200)["required"] != true {
		t.Fatal("partial setup")
	}
	confirm["code"] = otp
	want := 8
	if skip {
		confirm["skipTotp"] = true
		call("setup/confirm", confirm, 422)
		delete(confirm, "code")
		want = 0
	}
	if len(call("setup/confirm", confirm, 200)["codes"].([]any)) != want {
		t.Fatal("recovery")
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("local code retained")
	}
	call("setup/confirm", confirm, 409)
	store.Close()
	h, store = start()
	defer store.Close()
	if call("setup", nil, 200)["required"] != false {
		t.Fatal("setup reopened")
	}
	call("setup/start", input, 409)
	result := call("login", map[string]any{"username": "owner", "password": confirm["password"]}, 200)
	if result["mfaRequired"] != !skip {
		t.Fatal("unexpected MFA policy")
	}
}
