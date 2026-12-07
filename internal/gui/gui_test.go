package gui

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/laurentpoirierfr/max-vag/internal/elm"
	"github.com/laurentpoirierfr/max-vag/internal/session"
	"github.com/laurentpoirierfr/max-vag/internal/simu"
)

func controleur(t *testing.T, v *simu.Vehicule, lectureSeule bool) *Controleur {
	return controleurHorloge(t, v, lectureSeule, time.Now, t.TempDir())
}

func controleurHorloge(t *testing.T, v *simu.Vehicule, lectureSeule bool, maintenant func() time.Time, sauvegardes string) *Controleur {
	t.Helper()
	ouvre := func(m simu.Modele, lectureSeule bool) func() (Connexion, error) {
		return func() (Connexion, error) {
			s := session.Nouvelle(elm.NouvelAdaptateur(simu.NouveauBoitier(v, simu.AvecModele(m))), session.Options{
				LectureSeule: lectureSeule, CodeAcces: simu.CodeAccesDefaut, DossierSauvegardes: sauvegardes,
				Maintenant: maintenant,
			})
			return Connexion{Session: s, Ressenti: v.Ressenti}, nil
		}
	}
	return NouveauControleur(Dependances{
		Sources: []Source{
			{"Simulateur · MS-327", ouvre(simu.ModeleMS327, lectureSeule)},
			{"Simulateur · OBDLink EX", ouvre(simu.ModeleOBDLinkEX, lectureSeule)},
			{"Port série · /dev/ttyUSB0", func() (Connexion, error) { return Connexion{}, errors.New("port introuvable") }},
		},
		DossierJournaux: t.TempDir(), Periode: time.Hour, Maintenant: maintenant,
	}, nil)
}

// dessineTout dessine chaque onglet hors écran : vérifie que la mise en page
// ne panique pas, quel que soit l'état.
func dessineTout(t *testing.T, c *Controleur) {
	t.Helper()
	v := NouvelleVue(c)
	for o := range nbOnglets {
		c.ChoisitOnglet(o)
		gtx := layout.Context{
			Ops:         new(op.Ops),
			Constraints: layout.Exact(image.Pt(1180, 780)),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Now:         time.Now(),
			Source:      new(input.Router).Source(), // un Source nul est désactivé
		}
		if d := v.Dessine(gtx); d.Size != image.Pt(1180, 780) {
			t.Errorf("onglet %s : taille %v", nomsOnglets[o], d.Size)
		}
	}
}

func dernier(c *Controleur) string {
	e, _ := c.Instantane()
	if len(e.journal) == 0 {
		return ""
	}
	return e.journal[len(e.journal)-1]
}

func TestParcoursComplet(t *testing.T) {
	v := simu.NouveauVehicule(simu.AvecLiquide(85))
	c := controleur(t, v, false)
	dessineTout(t, c) // avant connexion

	c.Demarre()()
	c.ChoisitOnglet(OngletRalenti)
	c.Rafraichit()
	e, _ := c.Instantane()
	if !e.connecte || !e.aMesures || len(e.garde) != 1 {
		t.Fatalf("après connexion : connecté %v, mesures %v, garde %v", e.connecte, e.aMesures, e.garde)
	}

	c.OuvreRalenti()()
	c.Palier(1)()
	c.Palier(1)()
	c.Palier(-1)()
	if v.Consigne() != 830 {
		t.Fatalf("consigne %d, journal : %s", v.Consigne(), dernier(c))
	}
	c.Rafraichit()
	e, _ = c.Instantane()
	if len(e.garde) != 0 || e.ralenti.Consigne != 830 || len(e.regularite.Valeurs) != 4 {
		t.Errorf("état réglage : garde %v, ralenti %+v, régularité %+v", e.garde, e.ralenti, e.regularite)
	}
	c.RetourOrigine()()
	if v.Consigne() != 820 {
		t.Errorf("retour à l'origine : %d", v.Consigne())
	}

	c.ChoisitOnglet(OngletBlocs)
	c.ChoisitBloc(11)
	c.Rafraichit()
	if e, _ = c.Instantane(); e.bloc.Numero != 11 {
		t.Errorf("bloc %+v", e.bloc)
	}
	c.LitDefauts()()
	c.EffaceDefauts()()
	if e, _ = c.Instantane(); len(e.defauts.OBD)+len(e.defauts.Constructeur) != 0 {
		t.Errorf("défauts après effacement : %+v", e.defauts)
	}
	c.LitIdentification()()
	if e, _ = c.Instantane(); e.ident.Reference != simu.Identification[:strings.Index(simu.Identification, ";")] {
		t.Errorf("identification %+v", e.ident)
	}

	c.BasculeEnregistrement()
	c.Rafraichit()
	c.Rafraichit()
	c.BasculeEnregistrement()
	if c.Releves() != 2 {
		t.Fatalf("%d relevés", c.Releves())
	}
	c.Exporte()
	fichiers, _ := filepath.Glob(filepath.Join(c.d.DossierJournaux, "*.csv"))
	if len(fichiers) != 1 || c.Releves() != 0 {
		t.Fatalf("export : %v, %d relevés restants", fichiers, c.Releves())
	}
	if donnees, _ := os.ReadFile(fichiers[0]); strings.Count(string(donnees), "\n") != 3 {
		t.Errorf("CSV :\n%s", donnees)
	}
	dessineTout(t, c) // avec toutes les données
}

func TestMoteurFroidBloqueLesPaliers(t *testing.T) {
	v := simu.NouveauVehicule(simu.AvecLiquide(25))
	c := controleur(t, v, false)
	c.Demarre()()
	c.OuvreRalenti()()
	c.Rafraichit()
	c.Palier(1)()
	if v.Consigne() != simu.RalentiOrigine || !strings.Contains(dernier(c), "Palier +") {
		t.Errorf("consigne %d, journal : %s", v.Consigne(), dernier(c))
	}
	e, _ := c.Instantane()
	if len(e.garde) == 0 {
		t.Error("le moteur froid doit bloquer l'écriture")
	}
}

func TestLectureSeule(t *testing.T) {
	v := simu.NouveauVehicule(simu.AvecLiquide(85))
	c := controleur(t, v, true)
	c.Demarre()()
	c.OuvreRalenti()()
	if e, _ := c.Instantane(); e.ralenti.Ouvert || !strings.Contains(dernier(c), "lecture seule") {
		t.Errorf("réglage ouvert en lecture seule ; journal : %s", dernier(c))
	}
	dessineTout(t, c)
}

func TestUneActionALaFois(t *testing.T) {
	c := controleur(t, simu.NouveauVehicule(), false)
	bloque := make(chan struct{})
	attend := c.action("longue", func(_ context.Context) error { <-bloque; return nil })
	c.action("seconde", func(_ context.Context) error { t.Error("seconde action lancée"); return nil })()
	if !strings.Contains(dernier(c), "ignoré") {
		t.Errorf("journal : %s", dernier(c))
	}
	close(bloque)
	attend()
}

func TestErreurRepeteeNoteeUneFois(t *testing.T) {
	v := simu.NouveauVehicule()
	c := controleur(t, v, false)
	c.Demarre()()
	b := simu.NouveauBoitier(v)
	c.mu.Lock()
	c.cx.Session = session.Nouvelle(elm.NouvelAdaptateur(b), session.Options{})
	c.mu.Unlock()
	b.Close() // boîtier débranché : chaque lecture échoue
	for range 3 {
		c.Rafraichit()
	}
	e, _ := c.Instantane()
	if n := len(e.journal); n > 2 { // connexion, puis une seule erreur

		t.Errorf("%d lignes au journal pour la même erreur : %v", n, e.journal)
	}
}

func TestChangementDeBoitier(t *testing.T) {
	v := simu.NouveauVehicule(simu.AvecLiquide(85))
	c := controleur(t, v, false)
	if noms := c.Sources(); len(noms) != 3 || noms[1] != "Simulateur · OBDLink EX" {
		t.Fatalf("sources %v", noms)
	}
	c.Demarre()()
	c.OuvreRalenti()()
	c.ChoisitSource(1)()
	c.Rafraichit()
	e, _ := c.Instantane()
	if !e.connecte || e.choix != 1 || e.boitier.Nom() != "OBDLink EX r1.1" || e.ralenti.Ouvert {
		t.Fatalf("après changement : connecté %v, choix %d, boîtier %+v, ralenti %+v", e.connecte, e.choix, e.boitier, e.ralenti)
	}
	c.ChoisitSource(2)()
	if e, _ = c.Instantane(); e.connecte || !strings.Contains(dernier(c), "port introuvable") {
		t.Errorf("source en échec : connecté %v, journal %s", e.connecte, dernier(c))
	}
	c.Rafraichit() // aucun boîtier : ne doit pas paniquer
	dessineTout(t, c)
	c.ChoisitSource(0)()
	if e, _ = c.Instantane(); !e.connecte || e.boitier.Nom() != "ELM327 v1.5" {
		t.Errorf("retour au MS-327 : %+v", e.boitier)
	}
}
