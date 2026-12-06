// pqkeygen : génère la paire de clés ML-DSA-87 (post-quantique) de la racine.
//
// HORS LIGNE UNIQUEMENT : à lancer sur le poste de cérémonie de la racine,
// jamais sur un serveur. La clé privée est écrite en 0600 (refus d'écraser) ;
// seule la clé publique est affichée, à intégrer aux builds avec
// -ldflags "-X t2c/pkg/trust.RootPQPubKeyHex=<hex>". Voir docs/POST-QUANTIQUE.md.
//
//	go run ./scripts/pqkeygen -out racine-pq.key
package main

import (
	"encoding/hex"
	"flag"
	"fmt"
	"os"

	"t2c/pkg/trust"
)

func main() {
	out := flag.String("out", "", "fichier de la clé privée ML-DSA-87 (créé en 0600, jamais écrasé)")
	flag.Parse()
	if *out == "" {
		fmt.Fprintln(os.Stderr, "usage : pqkeygen -out <fichier> (poste hors ligne uniquement)")
		os.Exit(2)
	}
	pub, err := trust.GeneratePQKey(*out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "pqkeygen :", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "Clé privée écrite dans %s (0600). Gardez-la hors ligne, avec une copie de sauvegarde chiffrée.\n", *out)
	fmt.Fprintln(os.Stderr, "Clé publique (RootPQPubKeyHex) :")
	fmt.Println(hex.EncodeToString(pub.Bytes()))
}
