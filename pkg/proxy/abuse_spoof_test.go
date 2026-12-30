package proxy

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Huit faux noms .t2c depuis le navigateur ne bloquent plus les vrais sites :
// seul le nom répété est refusé.
func TestSpoofLocksNameNotBrowser(t *testing.T) {
	a := &AbuseWatch{clients: map[string]*clientBucket{}}
	req := httptest.NewRequest(http.MethodConnect, "https://faux.t2c:443", nil)
	req.RemoteAddr = "127.0.0.1:5555"
	for range spoofThrottleAt {
		a.RecordSpoof(req, "faux.t2c")
	}
	if !a.SpoofThrottled("faux.t2c") {
		t.Fatal("nom répété non verrouillé")
	}
	if a.SpoofThrottled("tutodecode.t2c") {
		t.Fatal("vrai site verrouillé")
	}
	ok := httptest.NewRequest(http.MethodConnect, "https://tutodecode.t2c:443", nil)
	ok.RemoteAddr = "127.0.0.1:5556"
	if allowed, why := a.ObserveRequest(ok); !allowed {
		t.Fatalf("CONNECT vers un vrai site refusé : %s", why)
	}
}
