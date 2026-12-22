package peerclient

import (
	"testing"

	"t2c/pkg/wire"
)

// Toutes les places prises : l'audit est abandonné sans goroutine (sinon
// onAudit écrirait sur une connexion nil et paniquerait).
func TestDispatchAuditFull(t *testing.T) {
	c := &Client{auditSem: make(chan struct{}, 1)}
	c.auditSem <- struct{}{}
	c.dispatchAudit(&wire.Frame{T: wire.TAudit})
	if len(c.auditSem) != 1 {
		t.Fatal("place libérée ou prise en trop")
	}
}
