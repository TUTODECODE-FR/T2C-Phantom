package wire

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

// Séparation des domaines de signature : aucune charge signée dans un rôle
// ne peut être relue comme celle d'un autre, quel que soit le nonce.
func TestDomainesDisjoints(t *testing.T) {
	roles := map[string][]byte{"hello": HelloPayload(nil), "mesh(MeshPayload)": MeshPayload(nil)}
	for _, r := range []string{HSMesh, HSMeshReply, HSProbe, HSProbeReply, HSPeer, HSPeerReply} {
		roles[r] = HandshakePayload(r, nil)
	}
	if !bytes.Equal(roles["mesh(MeshPayload)"], roles[HSMesh]) {
		t.Fatal("MeshPayload ne correspond pas au rôle mesh")
	}
	delete(roles, "mesh(MeshPayload)")
	for a, pa := range roles {
		if !bytes.HasSuffix(pa, []byte("/v1\n")) {
			t.Errorf("%s : préfixe sans séparateur de fin : %q", a, pa)
		}
		for b, pb := range roles {
			if a != b && bytes.HasPrefix(pb, pa) {
				t.Errorf("le domaine %s est un préfixe de %s : signatures rejouables", a, b)
			}
		}
	}
	n := []byte{1, 2, 3}
	if p := HandshakePayload(HSProbe, n); !bytes.HasSuffix(p, n) || len(p) != len(roles[HSProbe])+3 {
		t.Fatal("nonce mal placé")
	}
}

func TestEncodeDecode(t *testing.T) {
	f := &Frame{T: TFwd, H: Header{Q: 42}, Data: []byte("bonjour")}
	b, err := Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	g, err := Decode(b)
	if err != nil || g.T != TFwd || g.H.Q != 42 || string(g.Data) != "bonjour" {
		t.Fatalf("aller-retour : %+v %v", g, err)
	}
	if _, err := Encode(&Frame{T: TData, Data: make([]byte, MaxPayload+1)}); err == nil {
		t.Error("charge trop grande acceptée à l'envoi")
	}
	for nom, b := range map[string][]byte{
		"vide":          nil,
		"type 0":        {0, 0, 2, '{', '}'},
		"type inconnu":  {byte(TCircDestroy) + 1, 0, 2, '{', '}'},
		"en-tête court": {byte(TFwd), 0, 9, '{', '}'},
		"en-tête géant": {byte(TFwd), 0xff, 0xff},
		"JSON invalide": {byte(TFwd), 0, 1, '{'},
	} {
		if _, err := Decode(b); err == nil {
			t.Errorf("%s : trame acceptée", nom)
		}
	}
}

// Conn sur une vraie WebSocket : aller-retour, messages texte ignorés,
// message plus grand que MaxMessage refusé (pas d'allocation sans borne).
func TestConn(t *testing.T) {
	up := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		c := NewConn(ws)
		defer c.Close()
		for {
			f, err := c.Recv()
			if err != nil {
				return
			}
			_ = c.Send(f) // écho
		}
	}))
	defer srv.Close()
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	c := NewConn(ws)
	defer c.Close()
	if err := c.Ping(); err != nil {
		t.Fatal(err)
	}
	_ = ws.WriteMessage(websocket.TextMessage, []byte("ignoré"))
	if err := c.Send(&Frame{T: TFind, H: Header{Q: 7}}); err != nil {
		t.Fatal(err)
	}
	f, err := c.Recv()
	if err != nil || f.T != TFind || f.H.Q != 7 {
		t.Fatalf("écho : %+v %v", f, err)
	}
	// le serveur coupe sur un message trop grand : notre lecture échoue ensuite
	_ = ws.WriteMessage(websocket.BinaryMessage, make([]byte, MaxMessage+1))
	if _, err := c.Recv(); err == nil {
		t.Fatal("message géant accepté par le serveur")
	}
}
