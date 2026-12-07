package session

import (
	"context"
	"errors"
	"testing"

	"github.com/laurentpoirierfr/max-vag/internal/elm"
	"github.com/laurentpoirierfr/max-vag/internal/simu"
)

func nouvelle(t *testing.T, v *simu.Vehicule, lectureSeule bool) *Session {
	t.Helper()
	s := Nouvelle(elm.NouvelAdaptateur(simu.NouveauBoitier(v)), Options{
		LectureSeule: lectureSeule, CodeAcces: simu.CodeAccesDefaut, DossierSauvegardes: t.TempDir(),
	})
	b, err := s.Connecte(context.Background())
	if err != nil || b.Identifiant != "ELM327 v1.5" || b.Protocole != "A6" || b.TensionV != 13.9 {
		t.Fatalf("connexion %+v, %v", b, err)
	}
	return s
}

func TestToutesLesLectures(t *testing.T) {
	ctx := context.Background()
	s := nouvelle(t, simu.NouveauVehicule(simu.AvecLiquide(85)), false)
	m, err := s.Mesures(ctx)
	if err != nil || m.Liquide != 85 || m.Regime < 810 {
		t.Fatalf("mesures %+v, %v", m, err)
	}
	if id, err := s.Identification(ctx); err != nil || id.Reference == "" {
		t.Errorf("identification %+v, %v", id, err)
	}
	if b, err := s.Bloc(ctx, 11); err != nil || len(b.Valeurs) != 4 {
		t.Errorf("bloc 011 %+v, %v", b, err)
	}
	d, err := s.Defauts(ctx)
	if err != nil || len(d.OBD) != 1 || len(d.Constructeur) != 2 {
		t.Fatalf("défauts %+v, %v", d, err)
	}
	if err := s.EffaceDefauts(ctx); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.Defauts(ctx); len(d.OBD)+len(d.Constructeur) != 0 {
		t.Errorf("après effacement : %+v", d)
	}
}

func TestReglageDuRalenti(t *testing.T) {
	ctx := context.Background()
	v := simu.NouveauVehicule(simu.AvecLiquide(85))
	s := nouvelle(t, v, false)
	m, _ := s.Mesures(ctx)
	if r := s.Garde(m); len(r) != 1 {
		t.Errorf("avant ouverture, seule la sauvegarde doit manquer : %v", r)
	}
	if _, err := s.Palier(ctx, 1); err == nil {
		t.Error("palier sans session accepté")
	}
	e, err := s.OuvreRalenti(ctx)
	if err != nil || !e.Ouvert || e.Origine != 820 || e.Palier != 10 || e.Fichier == "" {
		t.Fatalf("ouverture %+v, %v", e, err)
	}
	if r := s.Garde(m); len(r) != 0 {
		t.Errorf("garde-fous après ouverture : %v", r)
	}
	// Une lecture de bloc après la connexion ne doit pas la perdre.
	if _, err := s.Bloc(ctx, 13); err != nil {
		t.Fatal(err)
	}
	for _, attendu := range []int{830, 840} {
		if c, err := s.Palier(ctx, 1); err != nil || c != attendu {
			t.Fatalf("palier : %d, %v", c, err)
		}
	}
	if c, err := s.Palier(ctx, -1); err != nil || c != 830 || v.Consigne() != 830 {
		t.Fatalf("descente : %d, %v, consigne %d", c, err, v.Consigne())
	}
	if c, err := s.RetourOrigine(ctx); err != nil || c != 820 || v.Consigne() != 820 {
		t.Fatalf("retour : %d, %v", c, err)
	}
	if _, err := s.Palier(ctx, -1); err == nil {
		t.Error("descente sous l'origine acceptée")
	}
}

func TestLectureSeule(t *testing.T) {
	ctx := context.Background()
	v := simu.NouveauVehicule(simu.AvecLiquide(85))
	s := nouvelle(t, v, true)
	if _, err := s.OuvreRalenti(ctx); !errors.Is(err, ErrLectureSeule) {
		t.Errorf("ouverture : %v", err)
	}
	if err := s.EffaceDefauts(ctx); !errors.Is(err, ErrLectureSeule) {
		t.Errorf("effacement constructeur : %v", err)
	}
	if len(v.DefautsConstructeur()) != 2 || len(v.Defauts()) != 0 {
		t.Error("en lecture seule, seuls les défauts OBD peuvent être effacés")
	}
	m, _ := s.Mesures(ctx)
	if r := s.Garde(m); len(r) == 0 || r[0] != ErrLectureSeule.Error() {
		t.Errorf("garde-fous : %v", r)
	}
}

func TestConnexionOBDLinkEX(t *testing.T) {
	v := simu.NouveauVehicule()
	s := Nouvelle(elm.NouvelAdaptateur(simu.NouveauBoitier(v, simu.AvecModele(simu.ModeleOBDLinkEX))), Options{})
	b, err := s.Connecte(context.Background())
	if err != nil || b.Identifiant != "ELM327 v1.4b" || b.Nom() != "OBDLink EX r1.1" || b.Puce != "STN2230 v5.10.3" {
		t.Fatalf("connexion %+v, %v", b, err)
	}
	// Le MS-327 ne connaît pas les commandes ST : champs vides.
	s = Nouvelle(elm.NouvelAdaptateur(simu.NouveauBoitier(v)), Options{})
	if b, err := s.Connecte(context.Background()); err != nil || b.Materiel != "" || b.Nom() != "ELM327 v1.5" {
		t.Errorf("MS-327 : %+v, %v", b, err)
	}
}
