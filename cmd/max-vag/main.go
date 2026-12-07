// Command max-vag : diagnostic OBD pour VW Transporter T5 1.9 TDI, en
// interface graphique (Gio). Sans -port, le boîtier OBD et le véhicule sont
// simulés.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/laurentpoirierfr/max-vag/internal/elm"
	"github.com/laurentpoirierfr/max-vag/internal/gui"
	"github.com/laurentpoirierfr/max-vag/internal/obd"
	"github.com/laurentpoirierfr/max-vag/internal/session"
	"github.com/laurentpoirierfr/max-vag/internal/simu"
	"github.com/laurentpoirierfr/max-vag/internal/transport"
)

// version est fixée à la compilation : go build -ldflags "-X main.version=1.0.0".
var version = "dev"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "max-vag :", err)
		os.Exit(1)
	}
}

// run contient tout le programme : main ne fait que l'appeler, et les tests
// l'appellent avec leurs propres arguments, entrée et sortie.
func run(args []string, sortie io.Writer) error {
	fs := flag.NewFlagSet("max-vag", flag.ContinueOnError)
	fs.SetOutput(sortie)
	afficheVersion := fs.Bool("version", false, "affiche la version")
	uneMesure := fs.Bool("mesures", false, "lit une fois les mesures et quitte, sans interface")
	code := fs.Uint("code", uint(simu.CodeAccesDefaut), "code d'accès du calculateur")
	liquide := fs.Float64("liquide", 25, "température initiale du liquide simulé, °C")
	latence := fs.Duration("latence", 0, "latence simulée du boîtier par échange ; 0 = celle du modèle")
	nomModele := fs.String("boitier", "ms327", "boîtier simulé au démarrage : ms327 ou obdlink-ex")
	graine := fs.Uint64("graine", uint64(time.Now().UnixNano()), "graine du bruit de mesure simulé")
	sauvegardes := fs.String("sauvegardes", "sauvegardes", "dossier des sauvegardes de valeurs d'origine")
	nomPort := fs.String("port", "", "port série du vrai boîtier (ex. /dev/ttyUSB0) ; vide = boîtier simulé")
	debit := fs.Int("debit", 0, "débit du port série en bauds ; 0 = détection automatique")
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

	modele, err := simu.ModeleParNom(*nomModele)
	if err != nil {
		return err
	}
	simule := func(m simu.Modele) (*simu.Vehicule, *simu.Boitier) {
		v := simu.NouveauVehicule(simu.AvecLiquide(*liquide), simu.AvecGraine(*graine))
		l := m.Latence
		if *latence > 0 {
			l = *latence
		}
		return v, simu.NouveauBoitier(v, simu.AvecModele(m), simu.AvecLatence(l))
	}

	// -scan et -mesures : un seul échange, sans fenêtre.
	if *scan || *uneMesure {
		var liaison transport.Transport
		if *nomPort == "" {
			_, liaison = simule(modele)
		} else {
			s, err := ouvrePort(*nomPort, *debit)
			if err != nil {
				return err
			}
			liaison = s
		}
		defer liaison.Close()
		a := elm.NouvelAdaptateur(liaison)
		if *scan {
			return scanner(a, sortie)
		}
		return mesures(a, obd.NouveauClient(a), sortie)
	}

	if !gui.Disponible {
		return fmt.Errorf("interface graphique non compilée : il faut cgo et les en-têtes Wayland, X11 et EGL (voir le README)")
	}
	options := func(lectureSeule bool) session.Options {
		return session.Options{LectureSeule: lectureSeule, CodeAcces: uint16(*code), DossierSauvegardes: *sauvegardes}
	}
	deps := gui.Dependances{DossierJournaux: *journaux}
	for _, m := range []simu.Modele{simu.ModeleMS327, simu.ModeleOBDLinkEX} {
		if m.Nom == modele.Nom {
			deps.Choix = len(deps.Sources)
		}
		deps.Sources = append(deps.Sources, gui.Source{
			Nom: "Simulateur · " + m.Nom,
			Ouvre: func() (gui.Connexion, error) {
				v, b := simule(m)
				return gui.Connexion{
					Session:  session.Nouvelle(elm.NouvelAdaptateur(b), options(false)),
					Ressenti: v.Ressenti, Ferme: b.Close,
				}, nil
			},
		})
	}
	// Vrais boîtiers : toujours en lecture seule.
	for _, nom := range PortsSerie(*nomPort) {
		if nom == *nomPort {
			deps.Choix = len(deps.Sources)
		}
		deps.Sources = append(deps.Sources, gui.Source{
			Nom: "Port série · " + nom,
			Ouvre: func() (gui.Connexion, error) {
				p, err := ouvrePort(nom, *debit)
				if err != nil {
					return gui.Connexion{}, err
				}
				return gui.Connexion{
					Session: session.Nouvelle(elm.NouvelAdaptateur(p), options(true)),
					Ferme:   p.Close,
				}, nil
			},
		})
	}
	gui.Lance(deps) // ne rend pas la main : termine le programme à la fermeture
	return nil
}

// motifsPorts sont les ports où peut apparaître un boîtier : USB (MS-327,
// OBDLink EX), Bluetooth (OBDLink MX+) et le port virtuel de max-vag-simu.
var motifsPorts = []string{"/dev/ttyUSB*", "/dev/ttyACM*", "/dev/rfcomm*", filepath.Join(os.TempDir(), "max-vag-elm")}

// PortsSerie liste les ports série présents, plus impose s'il n'y est pas
// (un port qui n'existe pas encore, comme celui d'un simulateur à venir).
func PortsSerie(impose string) []string {
	var ports []string
	for _, motif := range motifsPorts {
		trouves, _ := filepath.Glob(motif)
		ports = append(ports, trouves...)
	}
	if impose != "" && !slices.Contains(ports, impose) {
		ports = append(ports, impose)
	}
	return ports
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
// STI et STDI identifient un OBDLink (puce STN) ; un ELM327 y répond « ? ».
var CommandesScan = []string{"ATI", "AT@1", "STI", "STDI", "ATRV", "0100", "ATDPN", "010C", "0105", "010D", "0142", "03"}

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
