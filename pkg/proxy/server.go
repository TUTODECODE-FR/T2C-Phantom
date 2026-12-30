package proxy

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"t2c/pkg/node"
	"t2c/pkg/proxy/assohttps"
	"t2c/pkg/sysint"
	"t2c/pkg/trust"
)

// LocalCAPEMPath : CA locale à installer dans le navigateur (/api/asso-ca.crt).
func LocalCAPEMPath() string {
	return filepath.Join(assohttps.Dir(), "asso-ca.crt")
}

// Sites : ce dont le proxy a besoin (implémenté par *node.Node).
type Sites interface {
	SiteDir(ctx context.Context, domain string) (string, *trust.SiteEntry, error)
	Resolve(ctx context.Context, domain string) (*trust.SiteEntry, error)
}

var _ Sites = (*node.Node)(nil)

// Server : proxy HTTP local (127.0.0.1) qui sert les sites .t2c depuis le réseau.
type Server struct {
	Node Sites
	CA   *assohttps.CA
	Addr string // 127.0.0.1:port — sert aussi le PAC (/proxy.pac)
}

// StartProxyServer démarre le proxy sur listenAddr (bloquant).
func StartProxyServer(n Sites, listenAddr string) error {
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return err
	}
	return ServeProxy(n, ln)
}

// ServeProxy : proxy sur un port déjà ouvert (l'appelant sait ainsi, avant
// d'activer le PAC, que le port est bien à T2C et pas à un autre programme).
func ServeProxy(n Sites, ln net.Listener) error {
	listenAddr := ln.Addr().String()
	s := &Server{Node: n, Addr: listenAddr}
	ca, err := assohttps.LoadOrCreate()
	if err != nil {
		fmt.Println("CA locale .t2c:", err)
	} else {
		s.CA = ca
		fmt.Println("CA locale:", ca.CertPEMPath())
	}

	srv := &http.Server{
		Addr:              listenAddr,
		Handler:           s,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      10 * time.Minute, // premier téléchargement d'un site
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
	fmt.Printf("Proxy T2C sur http://%s\n", listenAddr)
	return srv.Serve(ln)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if ok, reason := GlobalAbuse.ObserveRequest(req); !ok {
		http.Error(w, "Proxy T2C: "+reason, http.StatusTooManyRequests)
		return
	}
	if req.Method == http.MethodConnect {
		if s.refuseWrongCert(w) {
			return
		}
		s.handleConnectHTTPS(w, req)
		return
	}
	// fichier PAC : n'envoie que les *.t2c au proxy (configuration automatique)
	if req.URL.Path == "/proxy.pac" && (req.URL.Host == "" || req.Host == s.Addr) {
		// chargé par le système ou le navigateur (sans en-têtes de page web) ;
		// une page du web ouvert qui le demande pour savoir si T2C tourne
		// n'obtient qu'une connexion coupée, comme sans proxy
		if pacProbe(req) {
			panic(http.ErrAbortHandler)
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(sysint.PAC(s.Addr)))
		return
	}
	domain := strings.ToLower(strings.Split(req.Host, ":")[0])
	if strings.HasSuffix(domain, ".tdc") {
		http.Error(w, "Proxy T2C: .tdc désigne un cours, pas un site. Utilise .t2c", http.StatusForbidden)
		return
	}
	if !strings.HasSuffix(domain, ".t2c") {
		http.Error(w, "Proxy T2C: seuls les domaines .t2c sont supportés", http.StatusForbidden)
		return
	}
	if u, ok := s.httpsUpgrade(req, domain); ok {
		// nosemgrep: open-redirect -- cible = https:// + même domaine .t2c vérifié + chemin local
		http.Redirect(w, req, u, http.StatusTemporaryRedirect)
		return
	}
	s.serveSite(w, req, domain)
}

// httpsUpgrade : browser navigations to http://x.t2c go to https://x.t2c (local
// CA), so pages, cookies and forms never live on a plain-HTTP origin. Only
// requests carrying "Upgrade-Insecure-Requests: 1" (sent by browsers on
// navigation) are redirected: programs such as T2DECODE keep plain HTTP
// through the local proxy, where content is verified by signature anyway.
func (s *Server) httpsUpgrade(req *http.Request, domain string) (string, bool) {
	if s.CA == nil || req.TLS != nil || req.Header.Get("Upgrade-Insecure-Requests") != "1" ||
		(req.Method != http.MethodGet && req.Method != http.MethodHead) {
		return "", false
	}
	path := req.URL.RequestURI()
	if !strings.HasPrefix(path, "/") { // absolute-form request line (proxy)
		path = req.URL.EscapedPath()
		if path == "" {
			path = "/"
		}
		if req.URL.RawQuery != "" {
			path += "?" + req.URL.RawQuery
		}
	}
	return "https://" + domain + path, true
}

// pacProbe : demande du fichier PAC venue d'une page web (Origin, ou
// Sec-Fetch-Site autre que « none » / même origine).
func pacProbe(r *http.Request) bool {
	if r.Header.Get("Origin") != "" {
		return true
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "none", "same-origin":
		return false
	}
	return true
}
