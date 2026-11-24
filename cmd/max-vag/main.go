// Command max-vag : diagnostic OBD en terminal pour VW Transporter T5 1.9 TDI.
// Le boîtier OBD et le véhicule sont simulés.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/laurentpoirierfr/max-vag/internal/elm"
	"github.com/laurentpoirierfr/max-vag/internal/kwp"
	"github.com/laurentpoirierfr/max-vag/internal/obd"
	"github.com/laurentpoirierfr/max-vag/internal/simu"
	"github.com/laurentpoirierfr/max-vag/internal/tui"
)

// version est fixée à la compilation : go build -ldflags "-X main.version=1.0.0".
var version = "dev"

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "max-vag :", err)
		os.Exit(1)
	}
}

// run contient tout le programme : main ne fait que l'appeler, et les tests
// l'appellent avec leurs propres arguments, entrée et sortie.
func run(args []string, entree io.Reader, sortie io.Writer) error {
	fs := flag.NewFlagSet("max-vag", flag.ContinueOnError)
	fs.SetOutput(sortie)
	afficheVersion := fs.Bool("version", false, "affiche la version")
	uneMesure := fs.Bool("mesures", false, "lit une fois les mesures et quitte, sans interface")
	code := fs.Uint("code", uint(simu.CodeAccesDefaut), "code d'accès du calculateur")
	liquide := fs.Float64("liquide", 25, "température initiale du liquide simulé, °C")
	latence := fs.Duration("latence", 30*time.Millisecond, "latence simulée du boîtier par échange")
	graine := fs.Uint64("graine", uint64(time.Now().UnixNano()), "graine du bruit de mesure simulé")
	sauvegardes := fs.String("sauvegardes", "sauvegardes", "dossier des sauvegardes de valeurs d'origine")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *afficheVersion {
		_, err := fmt.Fprintln(sortie, "max-vag", version)
		return err
	}
	if *code > 0xFFFF {
		return fmt.Errorf("code d'accès hors bornes : %d (0 à 65535)", *code)
	}

	vehicule := simu.NouveauVehicule(simu.AvecLiquide(*liquide), simu.AvecGraine(*graine))
	boitier := simu.NouveauBoitier(vehicule, simu.AvecLatence(*latence))
	defer boitier.Close()
	adaptateur := elm.NouvelAdaptateur(boitier)
	clientOBD := obd.NouveauClient(adaptateur)

	if *uneMesure {
		return mesures(adaptateur, clientOBD, sortie)
	}

	modele := tui.Nouveau(tui.Dependances{
		Adaptateur: adaptateur,
		OBD:        clientOBD,
		KWP:        kwp.NouveauClient(adaptateur),
		CodeAcces:  uint16(*code),
		Sauvegarde: *sauvegardes,
		Ressenti:   vehicule.Ressenti,
	})
	_, err := tea.NewProgram(modele, tea.WithInput(entree), tea.WithOutput(sortie)).Run()
	return err
}

func mesures(a *elm.Adaptateur, o *obd.Client, sortie io.Writer) error {
	ctx, annule := context.WithTimeout(context.Background(), 5*time.Second)
	defer annule()
	id, err := a.Initialise(ctx)
	if err != nil {
		return err
	}
	regime, err := o.Regime(ctx)
	if err != nil {
		return err
	}
	liquide, err := o.Liquide(ctx)
	if err != nil {
		return err
	}
	tension, err := o.Tension(ctx)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(sortie, "Boîtier : %s\nRégime : %d tr/min\nLiquide : %d °C\nTension : %.1f V\n",
		id, regime, liquide, tension)
	return err
}
