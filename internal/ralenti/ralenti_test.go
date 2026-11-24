package ralenti

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/laurentpoirierfr/max-vag/internal/elm"
	"github.com/laurentpoirierfr/max-vag/internal/kwp"
	"github.com/laurentpoirierfr/max-vag/internal/obd"
	"github.com/laurentpoirierfr/max-vag/internal/simu"
)

func TestPaliers(t *testing.T) {
	p, err := NouveauPlan(820)
	if err != nil {
		t.Fatal(err)
	}
	cas := []struct {
		depuis, cible int
		attendu       []int
	}{
		{820, 860, []int{830, 840, 850, 860}},
		{820, 835, []int{830, 835}},
		{850, 820, []int{840, 830, 820}},
		{870, 870, nil},
	}
	for _, c := range cas {
		got, err := p.Paliers(c.depuis, c.cible)
		if err != nil || !reflect.DeepEqual(got, c.attendu) {
			t.Errorf("%d → %d : %v, %v", c.depuis, c.cible, got, err)
		}
	}
	if _, err := p.Paliers(820, 1000); err == nil {
		t.Error("cible au-delà de +150 acceptée")
	}
	if c, ok := p.Suivant(970, 1); ok || c != 970 {
		t.Errorf("au plafond : %d, %v", c, ok)
	}
	if _, err := NouveauPlan(400); err == nil {
		t.Error("origine improbable acceptée")
	}
}

func prepare(t *testing.T, v *simu.Vehicule) *Reglage {
	t.Helper()
	ctx := context.Background()
	a := elm.NouvelAdaptateur(simu.NouveauBoitier(v))
	if _, err := a.Initialise(ctx); err != nil {
		t.Fatal(err)
	}
	date := time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)
	r, err := Prepare(ctx, kwp.NouveauClient(a), obd.NouveauClient(a), simu.CodeAccesDefaut, t.TempDir(), date)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestPrepareSauvegardeLOrigine(t *testing.T) {
	r := prepare(t, simu.NouveauVehicule(simu.AvecLiquide(85)))
	donnees, err := os.ReadFile(r.Fichier)
	if err != nil {
		t.Fatal(err)
	}
	var s Sauvegarde
	if err := json.Unmarshal(donnees, &s); err != nil || s.Valeur != 820 || s.Canal != 1 {
		t.Errorf("sauvegarde %+v, %v", s, err)
	}
}

func TestAppliqueMoteurChaud(t *testing.T) {
	v := simu.NouveauVehicule(simu.AvecLiquide(85))
	r := prepare(t, v)
	if err := r.Applique(context.Background(), 870); err != nil {
		t.Fatal(err)
	}
	if r.Actuel != 870 || v.Consigne() != 870 {
		t.Errorf("actuel %d, consigne %d", r.Actuel, v.Consigne())
	}
}

func TestAppliqueRefuse(t *testing.T) {
	ctx := context.Background()
	var refus *ErreurRefus

	froid := simu.NouveauVehicule() // 25 °C
	if err := prepare(t, froid).Applique(ctx, 870); !errors.As(err, &refus) {
		t.Errorf("moteur froid : refus attendu, obtenu %v", err)
	}

	roulant := simu.NouveauVehicule(simu.AvecLiquide(85))
	r := prepare(t, roulant)
	roulant.FixeVitesse(20)
	if err := r.Applique(ctx, 870); !errors.As(err, &refus) {
		t.Errorf("véhicule roulant : refus attendu, obtenu %v", err)
	}

	faible := simu.NouveauVehicule(simu.AvecLiquide(85), simu.AvecBatterie(11.8))
	if err := prepare(t, faible).Applique(ctx, 870); !errors.As(err, &refus) {
		t.Errorf("batterie faible : refus attendu, obtenu %v", err)
	}

	if err := prepare(t, roulant).Applique(ctx, 1000); err == nil {
		t.Error("consigne hors plan acceptée")
	}
	if froid.Consigne() != simu.RalentiOrigine || faible.Consigne() != simu.RalentiOrigine {
		t.Error("une consigne a été écrite malgré le refus")
	}
}
