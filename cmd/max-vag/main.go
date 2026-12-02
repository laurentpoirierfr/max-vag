// Command max-vag : diagnostic OBD pour VW Transporter T5 1.9 TDI, en
// interface graphique (Gio) ou en terminal (-tui). Sans -port, le boîtier OBD
// et le véhicule sont simulés.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/laurentpoirierfr/max-vag/internal/elm"
	"github.com/laurentpoirierfr/max-vag/internal/gui"
	"github.com/laurentpoirierfr/max-vag/internal/kwp"
	"github.com/laurentpoirierfr/max-vag/internal/obd"
	"github.com/laurentpoirierfr/max-vag/internal/session"
	"github.com/laurentpoirierfr/max-vag/internal/simu"
	"github.com/laurentpoirierfr/max-vag/internal/transport"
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
	nomPort := fs.String("port", "", "port série du vrai boîtier (ex. /dev/ttyUSB0) ; vide = boîtier simulé")
	debit := fs.Int("debit", 0, "débit du port série en bauds ; 0 = détection automatique")
	terminal := fs.Bool("tui", false, "interface en terminal (Bubble Tea) au lieu de la fenêtre graphique")
	journaux := fs.String("journaux", "journaux", "dossier des exports CSV de l'interface graphique")
	scan := fs.Bool("scan", false, "premier contact : envoie des commandes de lecture et affiche les réponses brutes")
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

	deps := tui.Dependances{CodeAcces: uint16(*code), Sauvegarde: *sauvegardes}
	var liaison transport.Transport
	if *nomPort == "" {
		vehicule := simu.NouveauVehicule(simu.AvecLiquide(*liquide), simu.AvecGraine(*graine))
		liaison = simu.NouveauBoitier(vehicule, simu.AvecLatence(*latence))
		deps.Ressenti = vehicule.Ressenti
	} else {
		s, err := ouvrePort(*nomPort, *debit)
		if err != nil {
			return err
		}
		liaison = s
		deps.Source = fmt.Sprintf("boîtier réel %s à %d bauds", s.Nom, s.Debit)
		deps.LectureSeule = true
	}
	defer liaison.Close()
	adaptateur := elm.NouvelAdaptateur(liaison)
	clientOBD := obd.NouveauClient(adaptateur)

	switch {
	case *scan:
		return scanner(adaptateur, sortie)
	case *uneMesure:
		return mesures(adaptateur, clientOBD, sortie)
	}

	if !*terminal {
		if gui.Disponible {
			gui.Lance(gui.Dependances{
				Session: session.Nouvelle(adaptateur, session.Options{
					LectureSeule: deps.LectureSeule, CodeAcces: deps.CodeAcces, DossierSauvegardes: *sauvegardes,
				}),
				Source: deps.Source, Ressenti: deps.Ressenti, DossierJournaux: *journaux,
			})
			return nil // jamais atteint : Lance termine le programme
		}
		fmt.Fprintln(os.Stderr, "max-vag : interface graphique non compilée (cgo absent), passage en terminal")
	}

	deps.Adaptateur, deps.OBD, deps.KWP = adaptateur, clientOBD, kwp.NouveauClient(adaptateur)
	modele := tui.Nouveau(deps)
	_, err := tea.NewProgram(modele, tea.WithInput(entree), tea.WithOutput(sortie)).Run()
	return err
}

// attentePort laisse le temps au port d'apparaître : boîtier USB qu'on vient
// de brancher, ou simulateur max-vag-simu lancé en même temps.
const attentePort = 5 * time.Second

func ouvrePort(nom string, debit int) (*transport.Serie, error) {
	for debut := time.Now(); time.Since(debut) < attentePort; time.Sleep(100 * time.Millisecond) {
		if _, err := os.Stat(nom); err == nil {
			break
		}
	}
	if debit > 0 {
		return transport.OuvreSerie(nom, debit)
	}
	ctx, annule := context.WithTimeout(context.Background(), 20*time.Second)
	defer annule()
	return transport.DetecteSerie(ctx, nom)
}

// CommandesScan ne contient que des lectures : aucune n'écrit dans un calculateur.
var CommandesScan = []string{"ATI", "AT@1", "ATRV", "0100", "ATDPN", "010C", "0105", "010D", "0142", "03"}

// scanner affiche les réponses brutes du boîtier et du véhicule, pour
// identifier le protocole lors du premier branchement.
func scanner(a *elm.Adaptateur, sortie io.Writer) error {
	ctx, annule := context.WithTimeout(context.Background(), 20*time.Second)
	id, err := a.Initialise(ctx)
	annule()
	if err != nil {
		return fmt.Errorf("initialisation du boîtier : %w", err)
	}
	fmt.Fprintf(sortie, "Boîtier : %s\n", id)
	for _, cmd := range CommandesScan {
		ctx, annule := context.WithTimeout(context.Background(), 15*time.Second)
		brut, err := a.Brut(ctx, cmd)
		annule()
		rep := strings.Join(elm.Lignes(brut), " | ")
		if err != nil {
			rep = "ERREUR " + err.Error()
		}
		if _, err := fmt.Fprintf(sortie, "%-6s → %s\n", cmd, rep); err != nil {
			return err
		}
	}
	return nil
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
