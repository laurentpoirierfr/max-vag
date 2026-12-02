// Package session regroupe toutes les fonctions de diagnostic du T5 derrière
// une seule API, avec ses garde-fous. L'interface graphique n'appelle que ce
// paquet. Ses méthodes sont sûres pour un usage concurrent.
package session

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/laurentpoirierfr/max-vag/internal/elm"
	"github.com/laurentpoirierfr/max-vag/internal/garde"
	"github.com/laurentpoirierfr/max-vag/internal/kwp"
	"github.com/laurentpoirierfr/max-vag/internal/obd"
	"github.com/laurentpoirierfr/max-vag/internal/ralenti"
)

// ErrLectureSeule refuse une écriture sur le boîtier réel tant que les
// encodages constructeur du simulateur n'ont pas été validés sur l'EDC16.
var ErrLectureSeule = errors.New("lecture seule : écriture bloquée sur le boîtier réel")

// Options règle une session.
type Options struct {
	LectureSeule       bool
	CodeAcces          uint16
	DossierSauvegardes string
	Maintenant         func() time.Time
}

// Session est une connexion au véhicule à travers le boîtier.
type Session struct {
	a   *elm.Adaptateur
	obd *obd.Client
	kwp *kwp.Client
	opt Options

	mu      sync.Mutex
	diag    bool // session de diagnostic constructeur ouverte
	reglage *ralenti.Reglage
}

// Nouvelle crée une session sur l'adaptateur a.
func Nouvelle(a *elm.Adaptateur, opt Options) *Session {
	if opt.Maintenant == nil {
		opt.Maintenant = time.Now
	}
	if opt.DossierSauvegardes == "" {
		opt.DossierSauvegardes = "sauvegardes"
	}
	return &Session{a: a, obd: obd.NouveauClient(a), kwp: kwp.NouveauClient(a), opt: opt}
}

// LectureSeule indique si les écritures sont bloquées.
func (s *Session) LectureSeule() bool { return s.opt.LectureSeule }

// Boitier décrit le boîtier et la liaison.
type Boitier struct {
	Identifiant string // réponse à ATZ, ex. « ELM327 v1.5 »
	Materiel    string // réponse à STDI des puces STN (OBDLink), vide sinon
	Puce        string // réponse à STI des puces STN, vide sinon
	Protocole   string // réponse à ATDPN
	TensionV    float64
}

// Nom renvoie le nom le plus parlant du boîtier : le matériel pour un
// OBDLink, l'identifiant ELM327 sinon.
func (b Boitier) Nom() string {
	if b.Materiel != "" {
		return b.Materiel
	}
	return b.Identifiant
}

// Connecte initialise le boîtier.
func (s *Session) Connecte(ctx context.Context) (Boitier, error) {
	id, err := s.a.Initialise(ctx)
	if err != nil {
		return Boitier{}, err
	}
	b := Boitier{Identifiant: id}
	if brut, err := s.a.Brut(ctx, "ATDPN"); err == nil {
		b.Protocole = strings.Join(elm.Lignes(brut), " ")
	}
	// Commandes des puces STN : un ELM327 répond « ? », le champ reste vide.
	b.Materiel = s.commandeSTN(ctx, "STDI")
	b.Puce = s.commandeSTN(ctx, "STI")
	b.TensionV, _ = s.a.Tension(ctx)
	return b, nil
}

func (s *Session) commandeSTN(ctx context.Context, cmd string) string {
	brut, err := s.a.Brut(ctx, cmd)
	if err != nil {
		return ""
	}
	l := elm.Lignes(brut)
	if len(l) == 0 || l[len(l)-1] == "?" {
		return ""
	}
	return l[len(l)-1]
}

// Mesures regroupe les valeurs OBD lues en continu.
type Mesures struct {
	Regime   int
	Liquide  int
	Vitesse  int
	TensionV float64
	Instant  time.Time
}

// Mesures lit les valeurs OBD génériques.
func (s *Session) Mesures(ctx context.Context) (Mesures, error) {
	var m Mesures
	var e [4]error
	m.Regime, e[0] = s.obd.Regime(ctx)
	m.Liquide, e[1] = s.obd.Liquide(ctx)
	m.Vitesse, e[2] = s.obd.Vitesse(ctx)
	m.TensionV, e[3] = s.obd.Tension(ctx)
	m.Instant = s.opt.Maintenant()
	return m, errors.Join(e[:]...)
}

// Garde renvoie les raisons de refuser une écriture du ralenti dans l'état m ;
// aucune si elle est permise.
func (s *Session) Garde(m Mesures) []string {
	s.mu.Lock()
	sauvegarde := s.reglage != nil && s.reglage.Fichier != ""
	s.mu.Unlock()
	raisons := garde.Verifie(garde.Etat{VitesseKmh: m.Vitesse, TensionV: m.TensionV, LiquideC: m.Liquide}, sauvegarde, true)
	if s.opt.LectureSeule {
		raisons = append([]string{ErrLectureSeule.Error()}, raisons...)
	}
	return raisons
}

func (s *Session) diagnostic(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.diag {
		return nil
	}
	if err := s.kwp.OuvreSession(ctx); err != nil {
		return err
	}
	s.diag = true
	return nil
}

// Identification lit l'identification du calculateur moteur.
func (s *Session) Identification(ctx context.Context) (kwp.Identite, error) {
	if err := s.diagnostic(ctx); err != nil {
		return kwp.Identite{}, err
	}
	return s.kwp.Identification(ctx)
}

// Bloc lit un bloc de mesure du calculateur moteur.
func (s *Session) Bloc(ctx context.Context, numero int) (kwp.Bloc, error) {
	if err := s.diagnostic(ctx); err != nil {
		return kwp.Bloc{}, err
	}
	return s.kwp.LitBloc(ctx, numero)
}

// Defauts regroupe les codes défaut OBD et constructeur.
type Defauts struct {
	OBD          []string
	Constructeur []string
}

// Defauts lit les deux mémoires de défauts. Une mémoire illisible n'empêche
// pas de renvoyer l'autre ; l'erreur les signale.
func (s *Session) Defauts(ctx context.Context) (Defauts, error) {
	var d Defauts
	var errOBD, errVAG error
	d.OBD, errOBD = s.obd.Defauts(ctx)
	if errVAG = s.diagnostic(ctx); errVAG == nil {
		d.Constructeur, errVAG = s.kwp.DefautsConstructeur(ctx)
	}
	if errOBD != nil {
		errOBD = fmt.Errorf("défauts OBD : %w", errOBD)
	}
	if errVAG != nil {
		errVAG = fmt.Errorf("défauts constructeur : %w", errVAG)
	}
	return d, errors.Join(errOBD, errVAG)
}

// EffaceDefauts efface les défauts OBD (mode 04, normalisé) et, hors lecture
// seule, les défauts constructeur.
func (s *Session) EffaceDefauts(ctx context.Context) error {
	if err := s.obd.EffaceDefauts(ctx); err != nil {
		return err
	}
	if s.opt.LectureSeule {
		return fmt.Errorf("défauts OBD effacés ; défauts constructeur : %w", ErrLectureSeule)
	}
	if err := s.diagnostic(ctx); err != nil {
		return err
	}
	return s.kwp.EffaceDefautsConstructeur(ctx)
}

// EtatRalenti est une copie de l'état du réglage, sûre à lire depuis l'interface.
type EtatRalenti struct {
	Ouvert   bool
	Origine  int
	Consigne int
	Max      int
	Palier   int
	Fichier  string
}

// Ralenti renvoie l'état du réglage du ralenti.
func (s *Session) Ralenti() EtatRalenti {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reglage == nil {
		return EtatRalenti{}
	}
	r := s.reglage
	return EtatRalenti{true, r.Plan.Origine, r.Actuel, r.Plan.Max(), r.Plan.Palier, r.Fichier}
}

// OuvreRalenti ouvre la session de réglage : connexion avec le code d'accès,
// lecture et sauvegarde sur disque de la consigne d'origine.
func (s *Session) OuvreRalenti(ctx context.Context) (EtatRalenti, error) {
	if s.opt.LectureSeule {
		return EtatRalenti{}, ErrLectureSeule
	}
	s.mu.Lock()
	ouvert := s.reglage != nil
	s.mu.Unlock()
	if !ouvert {
		r, err := ralenti.Prepare(ctx, s.kwp, s.obd, s.opt.CodeAcces, s.opt.DossierSauvegardes, s.opt.Maintenant())
		if err != nil {
			return EtatRalenti{}, err
		}
		s.mu.Lock()
		s.reglage, s.diag = r, true
		s.mu.Unlock()
	}
	return s.Ralenti(), nil
}

// Palier monte (sens > 0) ou descend d'un palier, après les garde-fous.
func (s *Session) Palier(ctx context.Context, sens int) (int, error) {
	s.mu.Lock()
	r := s.reglage
	s.mu.Unlock()
	if r == nil {
		return 0, errors.New("session de réglage non ouverte")
	}
	cible, ok := r.Plan.Suivant(s.Ralenti().Consigne, sens)
	if !ok {
		return 0, fmt.Errorf("limite du plan atteinte (%d à %d tr/min)", r.Plan.Origine, r.Plan.Max())
	}
	return cible, s.ecrit(ctx, cible)
}

// RetourOrigine remet la consigne d'origine.
func (s *Session) RetourOrigine(ctx context.Context) (int, error) {
	e := s.Ralenti()
	if !e.Ouvert {
		return 0, errors.New("session de réglage non ouverte")
	}
	return e.Origine, s.ecrit(ctx, e.Origine)
}

func (s *Session) ecrit(ctx context.Context, consigne int) error {
	if s.opt.LectureSeule {
		return ErrLectureSeule
	}
	// Le verrou sérialise les écritures et protège Actuel.
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reglage.Applique(ctx, consigne)
}
