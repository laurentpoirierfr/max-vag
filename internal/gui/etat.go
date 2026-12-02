// Package gui est l'interface graphique de max-vag, construite avec Gio.
//
// Toute la logique de diagnostic passe par le paquet session ; ce paquet ne
// fait que l'appeler depuis des goroutines et dessiner l'état qui en résulte.
package gui

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/laurentpoirierfr/max-vag/internal/journal"
	"github.com/laurentpoirierfr/max-vag/internal/kwp"
	"github.com/laurentpoirierfr/max-vag/internal/session"
)

// Dependances relie l'interface à la session de diagnostic.
type Dependances struct {
	Session         *session.Session
	Source          string         // « boîtier simulé » ou le port du vrai boîtier
	Ressenti        func() float64 // vibrations simulées ; nil hors simulation
	DossierJournaux string         // dossier des exports CSV
	Periode         time.Duration  // intervalle de rafraîchissement des mesures
	Maintenant      func() time.Time
}

// Onglets de l'interface, dans l'ordre d'affichage.
const (
	OngletTableau = iota
	OngletRalenti
	OngletBlocs
	OngletDefauts
	OngletIdentification
	OngletJournal
	nbOnglets
)

var nomsOnglets = [nbOnglets]string{
	"Tableau de bord", "Ralenti", "Blocs de mesure", "Défauts", "Identification", "Journal",
}

// point est un relevé du graphique régime / consigne.
type point struct {
	instant  time.Time
	regime   int
	consigne int
}

const (
	dureeHistorique = 60 * time.Second
	tailleJournal   = 200
)

// etat est tout ce que l'interface affiche. Protégé par Controleur.mu.
type etat struct {
	connecte   bool
	boitier    session.Boitier
	mesures    session.Mesures
	aMesures   bool
	historique []point
	vibration  float64
	garde      []string
	ralenti    session.EtatRalenti
	regularite kwp.Bloc
	blocChoisi int
	bloc       kwp.Bloc
	defauts    session.Defauts
	aDefauts   bool
	ident      kwp.Identite
	aIdent     bool
	journal    []string
	occupe     string // action en cours, vide sinon
	enregistre bool
	// dernieres évite de répéter au journal une erreur à chaque relevé.
	dernieres map[string]string
}

// Controleur porte l'état de l'interface et lance les échanges avec le
// véhicule hors du fil de dessin. Ses méthodes sont sûres pour un usage
// concurrent ; invalide redemande un dessin.
type Controleur struct {
	d        Dependances
	invalide func()
	enreg    journal.Enregistreur

	mu     sync.Mutex
	e      etat
	onglet int
}

// NouveauControleur prépare l'état initial.
func NouveauControleur(d Dependances, invalide func()) *Controleur {
	if d.Periode == 0 {
		d.Periode = 500 * time.Millisecond
	}
	if d.Maintenant == nil {
		d.Maintenant = time.Now
	}
	if d.Source == "" {
		d.Source = "boîtier simulé"
	}
	if d.DossierJournaux == "" {
		d.DossierJournaux = "journaux"
	}
	if invalide == nil {
		invalide = func() {}
	}
	return &Controleur{d: d, invalide: invalide, e: etat{blocChoisi: kwp.BlocsConnus[0].Numero}}
}

// Instantane renvoie une copie de l'état, à dessiner sans verrou.
func (c *Controleur) Instantane() (etat, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.e
	e.historique = append([]point(nil), c.e.historique...)
	e.journal = append([]string(nil), c.e.journal...)
	e.garde = append([]string(nil), c.e.garde...)
	return e, c.onglet
}

// ChoisitOnglet change l'onglet affiché.
func (c *Controleur) ChoisitOnglet(o int) {
	c.mu.Lock()
	c.onglet = o
	c.mu.Unlock()
}

func (c *Controleur) note(format string, args ...any) {
	ligne := c.d.Maintenant().Format("15:04:05") + "  " + fmt.Sprintf(format, args...)
	c.e.journal = append(c.e.journal, ligne)
	if len(c.e.journal) > tailleJournal {
		c.e.journal = c.e.journal[len(c.e.journal)-tailleJournal:]
	}
}

// noteUneFois n'ajoute au journal que la première erreur d'une série de même
// origine (les messages varient avec le bruit des mesures) ; nil, une lecture
// réussie, clôt la série.
func (c *Controleur) noteUneFois(origine string, err error) {
	if c.e.dernieres == nil {
		c.e.dernieres = map[string]string{}
	}
	if err == nil {
		delete(c.e.dernieres, origine)
		return
	}
	if _, deja := c.e.dernieres[origine]; deja {
		return
	}
	c.e.dernieres[origine] = err.Error()
	c.note("%s : %v", origine, err)
}

// Note ajoute une ligne au journal.
func (c *Controleur) Note(format string, args ...any) {
	c.mu.Lock()
	c.note(format, args...)
	c.mu.Unlock()
	c.invalide()
}

func contexte() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 15*time.Second)
}

// action lance f hors du fil de dessin, une action à la fois.
// attend permet aux tests d'attendre la fin de l'action.
func (c *Controleur) action(nom string, f func(ctx context.Context) error) (attend func()) {
	c.mu.Lock()
	if c.e.occupe != "" {
		c.note("« %s » ignoré : « %s » en cours", nom, c.e.occupe)
		c.mu.Unlock()
		c.invalide()
		return func() {}
	}
	c.e.occupe = nom
	c.mu.Unlock()
	c.invalide()
	fini := make(chan struct{})
	go func() {
		defer close(fini)
		ctx, annule := contexte()
		defer annule()
		err := f(ctx)
		c.mu.Lock()
		c.e.occupe = ""
		if err != nil {
			c.note("%s : %v", nom, err)
		}
		c.mu.Unlock()
		c.invalide()
	}()
	return func() { <-fini }
}

// Connecte initialise le boîtier puis démarre le rafraîchissement des mesures.
func (c *Controleur) Connecte() (attend func()) {
	return c.action("Connexion", func(ctx context.Context) error {
		b, err := c.d.Session.Connecte(ctx)
		if err != nil {
			return err
		}
		c.mu.Lock()
		dejaConnecte := c.e.connecte
		c.e.connecte, c.e.boitier = true, b
		c.note("boîtier connecté : %s, protocole %s, %.1f V", b.Identifiant, b.Protocole, b.TensionV)
		c.mu.Unlock()
		if !dejaConnecte {
			go c.boucle()
		}
		return nil
	})
}

// boucle rafraîchit les mesures tant que le programme tourne.
func (c *Controleur) boucle() {
	t := time.NewTicker(c.d.Periode)
	defer t.Stop()
	for range t.C {
		c.Rafraichit()
	}
}

// Rafraichit lit une fois les mesures utiles à l'onglet affiché.
func (c *Controleur) Rafraichit() {
	ctx, annule := contexte()
	defer annule()
	s := c.d.Session
	m, err := s.Mesures(ctx)
	ralenti := s.Ralenti()
	c.mu.Lock()
	onglet, blocChoisi := c.onglet, c.e.blocChoisi
	c.mu.Unlock()

	var regularite, bloc kwp.Bloc
	var errBloc error
	if ralenti.Ouvert || onglet == OngletRalenti {
		regularite, errBloc = s.Bloc(ctx, 13)
	}
	if onglet == OngletBlocs {
		bloc, errBloc = s.Bloc(ctx, blocChoisi)
	}
	vibration := 0.0
	if c.d.Ressenti != nil {
		vibration = c.d.Ressenti()
	}

	c.mu.Lock()
	defer c.invalide()
	defer c.mu.Unlock()
	c.noteUneFois("mesures", err)
	if err != nil {
		return
	}
	c.e.mesures, c.e.aMesures, c.e.vibration = m, true, vibration
	c.e.ralenti = ralenti
	c.e.garde = s.Garde(m)
	consigne := ralenti.Consigne
	c.e.historique = append(c.e.historique, point{m.Instant, m.Regime, consigne})
	for len(c.e.historique) > 0 && m.Instant.Sub(c.e.historique[0].instant) > dureeHistorique {
		c.e.historique = c.e.historique[1:]
	}
	c.noteUneFois("bloc de mesure", errBloc)
	if len(regularite.Valeurs) > 0 {
		c.e.regularite = regularite
	}
	if len(bloc.Valeurs) > 0 {
		c.e.bloc = bloc
	}
	if c.e.enregistre {
		c.enreg.Ajoute(journal.Ligne{
			Instant: m.Instant, Regime: m.Regime, Consigne: consigne, Liquide: m.Liquide,
			Vitesse: m.Vitesse, TensionV: m.TensionV, Vibration: vibration,
		})
	}
}

// OuvreRalenti ouvre la session de réglage du ralenti.
func (c *Controleur) OuvreRalenti() (attend func()) {
	return c.action("Ouverture du réglage", func(ctx context.Context) error {
		e, err := c.d.Session.OuvreRalenti(ctx)
		if err != nil {
			return err
		}
		c.mu.Lock()
		c.e.ralenti = e
		c.note("session ouverte : ralenti d'origine %d tr/min sauvegardé dans %s", e.Origine, e.Fichier)
		c.mu.Unlock()
		return nil
	})
}

// Palier monte (sens > 0) ou descend la consigne d'un palier.
func (c *Controleur) Palier(sens int) (attend func()) {
	nom := "Palier +"
	if sens < 0 {
		nom = "Palier −"
	}
	return c.action(nom, func(ctx context.Context) error {
		consigne, err := c.d.Session.Palier(ctx, sens)
		if err != nil {
			return err
		}
		c.ecrit(consigne)
		return nil
	})
}

// RetourOrigine remet la consigne d'origine.
func (c *Controleur) RetourOrigine() (attend func()) {
	return c.action("Retour à l'origine", func(ctx context.Context) error {
		consigne, err := c.d.Session.RetourOrigine(ctx)
		if err != nil {
			return err
		}
		c.ecrit(consigne)
		return nil
	})
}

func (c *Controleur) ecrit(consigne int) {
	c.mu.Lock()
	c.e.ralenti = c.d.Session.Ralenti()
	c.note("consigne de ralenti écrite et relue : %d tr/min", consigne)
	c.mu.Unlock()
}

// ChoisitBloc change le bloc de mesure affiché.
func (c *Controleur) ChoisitBloc(numero int) {
	c.mu.Lock()
	c.e.blocChoisi = numero
	c.e.bloc = kwp.Bloc{}
	c.mu.Unlock()
	c.invalide()
}

// LitDefauts lit les deux mémoires de défauts.
func (c *Controleur) LitDefauts() (attend func()) {
	return c.action("Lecture des défauts", func(ctx context.Context) error {
		d, err := c.d.Session.Defauts(ctx)
		c.mu.Lock()
		c.e.defauts, c.e.aDefauts = d, true
		c.note("défauts : %d OBD, %d constructeur", len(d.OBD), len(d.Constructeur))
		c.mu.Unlock()
		return err
	})
}

// EffaceDefauts efface les défauts puis les relit.
func (c *Controleur) EffaceDefauts() (attend func()) {
	return c.action("Effacement des défauts", func(ctx context.Context) error {
		errEfface := c.d.Session.EffaceDefauts(ctx)
		d, err := c.d.Session.Defauts(ctx)
		c.mu.Lock()
		c.e.defauts, c.e.aDefauts = d, true
		c.note("après effacement : %d OBD, %d constructeur", len(d.OBD), len(d.Constructeur))
		c.mu.Unlock()
		return errors.Join(errEfface, err)
	})
}

// LitIdentification lit l'identification du calculateur.
func (c *Controleur) LitIdentification() (attend func()) {
	return c.action("Identification", func(ctx context.Context) error {
		id, err := c.d.Session.Identification(ctx)
		if err != nil {
			return err
		}
		c.mu.Lock()
		c.e.ident, c.e.aIdent = id, true
		c.note("calculateur : %s", id.Reference)
		c.mu.Unlock()
		return nil
	})
}

// BasculeEnregistrement démarre ou arrête l'enregistrement des mesures.
func (c *Controleur) BasculeEnregistrement() {
	c.mu.Lock()
	c.e.enregistre = !c.e.enregistre
	if c.e.enregistre {
		c.note("enregistrement démarré")
	} else {
		c.note("enregistrement arrêté : %d relevés", c.enreg.Taille())
	}
	c.mu.Unlock()
	c.invalide()
}

// Releves renvoie le nombre de relevés enregistrés.
func (c *Controleur) Releves() int { return c.enreg.Taille() }

// Exporte écrit les relevés en CSV puis les efface.
func (c *Controleur) Exporte() {
	chemin, err := c.enreg.Exporte(c.d.DossierJournaux, c.d.Maintenant())
	if err != nil {
		c.Note("export : %v", err)
		return
	}
	n := c.enreg.Taille()
	c.enreg.Vide()
	c.Note("%d relevés exportés dans %s", n, chemin)
}
