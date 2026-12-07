package proxy

import (
	"net/http/httptest"
	"testing"

	"t2c/pkg/proxy/assohttps"
)

func TestHTTPSUpgrade(t *testing.T) {
	s := &Server{CA: &assohttps.CA{}}
	nav := httptest.NewRequest("GET", "http://cours.t2c/a/b?x=1", nil)
	nav.Header.Set("Upgrade-Insecure-Requests", "1")
	if u, ok := s.httpsUpgrade(nav, "cours.t2c"); !ok || u != "https://cours.t2c/a/b?x=1" {
		t.Fatalf("browser navigation: got %q %v", u, ok)
	}
	// programs (T2DECODE) do not send the header: plain HTTP kept
	prog := httptest.NewRequest("GET", "http://cours.t2c/cours.tdc.sig.json", nil)
	if _, ok := s.httpsUpgrade(prog, "cours.t2c"); ok {
		t.Fatal("non-browser request redirected")
	}
	post := httptest.NewRequest("POST", "http://cours.t2c/", nil)
	post.Header.Set("Upgrade-Insecure-Requests", "1")
	if _, ok := s.httpsUpgrade(post, "cours.t2c"); ok {
		t.Fatal("POST redirected")
	}
	noCA := &Server{}
	if _, ok := noCA.httpsUpgrade(nav, "cours.t2c"); ok {
		t.Fatal("redirected without a local CA")
	}
}
