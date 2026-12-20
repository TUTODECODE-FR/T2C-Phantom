package api

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// appel : requête vers l'API locale, réponse JSON décodée (nil si ce n'est pas du JSON).
func appel(t *testing.T, d *Dashboard, method, path, body string) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, "http://127.0.0.1:9090"+path, strings.NewReader(body))
	req.Header.Set(tokenHeader, d.token)
	d.APIHandler().ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func dashboardDeTest(t *testing.T) *Dashboard {
	t.Setenv("T2C_DATA_DIR", t.TempDir())
	t.Setenv("T2C_NO_BROWSER_SETUP", "1") // jamais toucher aux certificats ni au proxy de la machine
	return NewDashboard()
}

// Client arrêté : rien d'identifiant n'est exposé.
func TestStatusArrete(t *testing.T) {
	d := dashboardDeTest(t)
	code, st := appel(t, d, "GET", "/api/status", "")
	if code != 200 || st["status"] != "stopped" || st["address"] != "" {
		t.Fatalf("%d %v", code, st)
	}
	if _, cfg := appel(t, d, "GET", "/api/config", ""); cfg["cloudflareReady"] != false || cfg["tld"] != ".t2c" {
		t.Fatalf("config : %v", cfg)
	}
}

func TestOnboarding(t *testing.T) {
	d := dashboardDeTest(t)
	marque := filepath.Join(os.Getenv("T2C_DATA_DIR"), "onboarded")
	if code, _ := appel(t, d, "PUT", "/api/onboarding", ""); code != 405 {
		t.Fatalf("PUT : %d", code)
	}
	if _, r := appel(t, d, "POST", "/api/onboarding", ""); r["ok"] != true {
		t.Fatalf("POST : %v", r)
	}
	st, err := os.Stat(marque)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("droits : %v", st.Mode().Perm())
	}
	appel(t, d, "DELETE", "/api/onboarding", "")
	if _, err := os.Stat(marque); !os.IsNotExist(err) {
		t.Fatal("assistant non réinitialisé")
	}
}

// Installer une CA ou un proxy système : POST seulement, et désactivable.
func TestSetupProtege(t *testing.T) {
	d := dashboardDeTest(t)
	for _, p := range []string{"/api/setup/ca", "/api/setup/proxy"} {
		if code, _ := appel(t, d, "GET", p, ""); code != 405 {
			t.Errorf("GET %s : %d", p, code)
		}
		if _, r := appel(t, d, "POST", p, ""); r["ok"] != false {
			t.Errorf("POST %s malgré T2C_NO_BROWSER_SETUP : %v", p, r)
		}
	}
}

// Ouvrir une adresse : seulement http(s), corps borné, navigateur de la liste détectée.
func TestOpenRefuse(t *testing.T) {
	d := dashboardDeTest(t)
	if code, _ := appel(t, d, "GET", "/api/open", ""); code != 405 {
		t.Fatalf("GET : %d", code)
	}
	if code, _ := appel(t, d, "POST", "/api/open", "{"); code != 400 {
		t.Fatalf("JSON invalide : %d", code)
	}
	geant := `{"browser":"x","url":"` + strings.Repeat("a", 5000) + `"}`
	if code, _ := appel(t, d, "POST", "/api/open", geant); code != 400 {
		t.Fatalf("corps de plus de 4 Kio : %d", code)
	}
	for _, u := range []string{"javascript:alert(1)", "file:///etc/passwd", "http://a\nb"} {
		b, _ := json.Marshal(map[string]string{"browser": "inexistant", "url": u})
		if _, r := appel(t, d, "POST", "/api/open", string(b)); r["ok"] != false {
			t.Errorf("%q ouvert : %v", u, r)
		}
	}
	// page de mise à jour : seulement celle de l'avis signé, jamais une adresse fournie
	if _, r := appel(t, d, "POST", "/api/update/open", `{"url":"https://evil.example"}`); r["ok"] != false {
		t.Fatalf("mise à jour ouverte sans avis signé : %v", r)
	}
}
