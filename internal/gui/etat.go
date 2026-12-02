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

// Connexion est un boîtier ouvert, prêt à dialoguer avec le véhicule.
type Connexion struct {
	Session  *session.Session
	Ressenti func() float64 // vibrations simulées ; nil hors simulation
	Ferme    func() error   // libère le boîtier (port série) ; nil si rien à faire
}

// Source est un boîtier proposé dans la liste déroulante : simulé, ou réel
// sur un port série. Ouvre n'est appelé qu'à la sélection.
type Source struct {
	Nom   string
	Ouvre func() (Connexion, error)
}

// Dependances relie l'interface aux boîtiers disponibles.
type Dependances struct {
	Sources         []Source
	Choix           int           // source ouverte au démarrage
	DossierJournaux string        // dossier des exports CSV
	Periode         time.Duration // intervalle de rafraîchissement des mesures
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
	choix        int    // source sélectionnée
	source       string // son nom
	lectureSeule bool
	simule       bool // vibrations disponibles
	connecte     bool
	boitier      session.Boitier
	mesures      session.Mesures
	aMesures     bool
	historique   []point
	vibration    float64
	garde        []string
	ralenti      session.EtatRalenti
	regularite   kwp.Bloc
	blocChoisi   int
	bloc         kwp.Bloc
	defauts      session.Defauts
	aDefauts     bool
	ident        kwp.Identite
	aIdent       bool
	journal      []string
	occupe       string // action en cours, vide sinon
	enregistre   bool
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
	cx     Connexion // boîtier ouvert ; Session nil avant la première ouverture
	boucle sync.Once
}

// NouveauControleur prépare l'état initial.
func NouveauControleur(d Dependances, invalide func()) *Controleur {
	if d.Periode == 0 {
		d.Periode = 500 * time.Millisecond
	}
	if d.Maintenant == nil {
		d.Maintenant = time.Now
	}
	if d.DossierJournaux == "" {
		d.DossierJournaux = "journaux"
	}
	if invalide == nil {
		invalide = func() {}
	}
	return &Controleur{d: d, invalide: invalide, e: etat{blocChoisi: kwp.BlocsConnus[0].Numero, choix: -1}}
}

// connexion renvoie le boîtier ouvert.
func (c *Controleur) connexion() Connexion {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cx
}

func (c *Controleur) session() *session.Session { return c.connexion().Session }

// Sources renvoie les noms des boîtiers proposés.
func (c *Controleur) Sources() []string {
	noms := make([]string, len(c.d.Sources))
	for i, s := range c.d.Sources {
		noms[i] = s.Nom
	}
	return noms
}

// Demarre ouvre la source choisie au démarrage et s'y connecte.
func (c *Controleur) Demarre() (attend func()) { return c.ChoisitSource(c.d.Choix) }

// ChoisitSource ferme le boîtier ouvert, ouvre la source i et s'y connecte.
// L'état affiché repart de zéro ; le journal et l'enregistrement sont gardés.
func (c *Controleur) ChoisitSource(i int) (attend func()) {
	if i < 0 || i >= len(c.d.Sources) {
		c.Note("boîtier %d inconnu", i)
		return func() {}
	}
	src := c.d.Sources[i]
	return c.action("Connexion à "+src.Nom, func(ctx context.Context) error {
		c.mu.Lock()
		ancien := c.cx
		c.cx = Connexion{}
		c.e = etat{
			choix: i, source: src.Nom, blocChoisi: c.e.blocChoisi,
			journal: c.e.journal, occupe: c.e.occupe, enregistre: c.e.enregistre,
		}
		c.mu.Unlock()
		if ancien.Ferme != nil {
			if err := ancien.Ferme(); err != nil {
				c.Note("fermeture du boîtier précédent : %v", err)
			}
		}
		cx, err := src.Ouvre()
		if err != nil {
			return err
		}
		c.mu.Lock()
		c.cx = cx
		c.e.lectureSeule, c.e.simule = cx.Session.LectureSeule(), cx.Ressenti != nil
		c.mu.Unlock()
		return c.connecte(ctx)
	})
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

// actionSession lance f sur le boîtier ouvert, ou refuse s'il n'y en a pas.
func (c *Controleur) actionSession(nom string, f func(context.Context, *session.Session) error) (attend func()) {
	return c.action(nom, func(ctx context.Context) error {
		s := c.session()
		if s == nil {
			return errors.New("aucun boîtier ouvert : en choisir un dans la liste")
		}
		return f(ctx, s)
	})
}

// Connecte réinitialise le boîtier ouvert, par exemple après une coupure.
func (c *Controleur) Connecte() (attend func()) {
	return c.action("Connexion", c.connecte)
}

// connecte initialise le boîtier puis démarre le rafraîchissement des mesures.
func (c *Controleur) connecte(ctx context.Context) error {
	s := c.session()
	if s == nil {
		return errors.New("aucun boîtier ouvert")
	}
	b, err := s.Connecte(ctx)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.e.connecte, c.e.boitier = true, b
	c.note("boîtier connecté : %s, protocole %s, %.1f V", b.Nom(), b.Protocole, b.TensionV)
	c.mu.Unlock()
	c.boucle.Do(func() { go c.rafraichitSansFin() })
	return nil
}

// rafraichitSansFin rafraîchit les mesures tant que le programme tourne.
func (c *Controleur) rafraichitSansFin() {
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
	cx := c.connexion()
	c.mu.Lock()
	connecte := c.e.connecte
	c.mu.Unlock()
	if !connecte || cx.Session == nil {
		return // changement de boîtier en cours
	}
	s := cx.Session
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
	if cx.Ressenti != nil {
		vibration = cx.Ressenti()
	}

	c.mu.Lock()
	defer c.invalide()
	defer c.mu.Unlock()
	if c.cx.Session != s {
		return // le boîtier a changé pendant la lecture
	}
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
	return c.actionSession("Ouverture du réglage", func(ctx context.Context, s *session.Session) error {
		e, err := s.OuvreRalenti(ctx)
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
	return c.actionSession(nom, func(ctx context.Context, s *session.Session) error {
		consigne, err := s.Palier(ctx, sens)
		if err != nil {
			return err
		}
		c.ecrit(s, consigne)
		return nil
	})
}

// RetourOrigine remet la consigne d'origine.
func (c *Controleur) RetourOrigine() (attend func()) {
	return c.actionSession("Retour à l'origine", func(ctx context.Context, s *session.Session) error {
		consigne, err := s.RetourOrigine(ctx)
		if err != nil {
			return err
		}
		c.ecrit(s, consigne)
		return nil
	})
}

func (c *Controleur) ecrit(s *session.Session, consigne int) {
	ralenti := s.Ralenti()
	c.mu.Lock()
	c.e.ralenti = ralenti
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
	return c.actionSession("Lecture des défauts", func(ctx context.Context, s *session.Session) error {
		d, err := s.Defauts(ctx)
		c.mu.Lock()
		c.e.defauts, c.e.aDefauts = d, true
		c.note("défauts : %d OBD, %d constructeur", len(d.OBD), len(d.Constructeur))
		c.mu.Unlock()
		return err
	})
}

// EffaceDefauts efface les défauts puis les relit.
func (c *Controleur) EffaceDefauts() (attend func()) {
	return c.actionSession("Effacement des défauts", func(ctx context.Context, s *session.Session) error {
		errEfface := s.EffaceDefauts(ctx)
		d, err := s.Defauts(ctx)
		c.mu.Lock()
		c.e.defauts, c.e.aDefauts = d, true
		c.note("après effacement : %d OBD, %d constructeur", len(d.OBD), len(d.Constructeur))
		c.mu.Unlock()
		return errors.Join(errEfface, err)
	})
}

// LitIdentification lit l'identification du calculateur.
func (c *Controleur) LitIdentification() (attend func()) {
	return c.actionSession("Identification", func(ctx context.Context, s *session.Session) error {
		id, err := s.Identification(ctx)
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
