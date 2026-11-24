// Command max-vag-simu expose le boîtier OBD simulé (ELM327 + T5 1.9 TDI) sur
// un port série virtuel, pour tester max-vag par son vrai chemin série :
//
//	max-vag-simu &                 # affiche le port, ex. /dev/pts/7
//	max-vag -port /tmp/max-vag-elm # se connecte au boîtier simulé
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/laurentpoirierfr/max-vag/internal/simu"
)

var version = "dev"

func main() {
	ctx, annule := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer annule()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "max-vag-simu :", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, sortie io.Writer) error {
	fs := flag.NewFlagSet("max-vag-simu", flag.ContinueOnError)
	fs.SetOutput(sortie)
	afficheVersion := fs.Bool("version", false, "affiche la version")
	lien := fs.String("lien", filepath.Join(os.TempDir(), "max-vag-elm"), "lien symbolique stable vers le port virtuel ; vide = aucun")
	liquide := fs.Float64("liquide", 25, "température initiale du liquide simulé, °C")
	latence := fs.Duration("latence", 30*time.Millisecond, "latence simulée du boîtier par échange")
	code := fs.Uint("code", uint(simu.CodeAccesDefaut), "code d'accès attendu par le calculateur simulé")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *afficheVersion {
		_, err := fmt.Fprintln(sortie, "max-vag-simu", version)
		return err
	}
	if *code > 0xFFFF {
		return fmt.Errorf("code d'accès hors bornes : %d", *code)
	}
	boitier := simu.NouveauBoitier(
		simu.NouveauVehicule(simu.AvecLiquide(*liquide)),
		simu.AvecLatence(*latence), simu.AvecCodeAcces(uint16(*code)),
	)
	return sert(ctx, boitier, *lien, sortie)
}
