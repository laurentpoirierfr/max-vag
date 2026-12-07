package kwp

import (
	"context"
	"errors"
	"testing"

	"github.com/laurentpoirierfr/max-vag/internal/elm"
	"github.com/laurentpoirierfr/max-vag/internal/simu"
)

func client(t *testing.T, v *simu.Vehicule) *Client {
	t.Helper()
	a := elm.NouvelAdaptateur(simu.NouveauBoitier(v))
	if _, err := a.Initialise(context.Background()); err != nil {
		t.Fatal(err)
	}
	return NouveauClient(a)
}

func codeNegatif(err error) byte {
	var n *ErreurNegative
	if errors.As(err, &n) {
		return n.Code
	}
	return 0
}

func TestEcritureProtegee(t *testing.T) {
	ctx := context.Background()
	v := simu.NouveauVehicule()
	c := client(t, v)

	if err := c.EcritAdaptation(ctx, CanalRalenti, 900); codeNegatif(err) != 0x22 {
		t.Fatalf("hors session : %v", err)
	}
	if err := c.OuvreSession(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.EcritAdaptation(ctx, CanalRalenti, 900); codeNegatif(err) != 0x33 {
		t.Fatalf("sans connexion : %v", err)
	}
	if err := c.Connexion(ctx, simu.CodeAccesDefaut); err != nil {
		t.Fatal(err)
	}
	if err := c.EcritAdaptation(ctx, CanalRalenti, 1200); codeNegatif(err) != 0x31 {
		t.Fatalf("hors bornes : %v", err)
	}
	if err := c.EcritAdaptation(ctx, CanalRalenti, 900); err != nil {
		t.Fatal(err)
	}
	if got, err := c.LitAdaptation(ctx, CanalRalenti); err != nil || got != 900 || v.Consigne() != 900 {
		t.Errorf("relu %d, consigne %d, %v", got, v.Consigne(), err)
	}
}

func TestTroisCodesFauxBloquent(t *testing.T) {
	ctx := context.Background()
	c := client(t, simu.NouveauVehicule())
	if err := c.OuvreSession(ctx); err != nil {
		t.Fatal(err)
	}
	attendus := []byte{0x35, 0x35, 0x36}
	for i, a := range attendus {
		if err := c.Connexion(ctx, 1); codeNegatif(err) != a {
			t.Fatalf("essai %d : %v", i+1, err)
		}
	}
	if err := c.Connexion(ctx, simu.CodeAccesDefaut); codeNegatif(err) != 0x36 {
		t.Fatalf("après blocage, bon code refusé attendu : %v", err)
	}
}

func TestBlocs(t *testing.T) {
	ctx := context.Background()
	c := client(t, simu.NouveauVehicule(simu.AvecLiquide(85)))
	if err := c.OuvreSession(ctx); err != nil {
		t.Fatal(err)
	}
	b, err := c.LitBase(ctx)
	if err != nil || b.Liquide != 85 || b.TensionV != 13.9 || b.Regime < 810 || b.Regime > 830 {
		t.Errorf("bloc 01 %+v, %v", b, err)
	}
	e, err := c.LitRegularite(ctx)
	if err != nil || e != [4]float64{0.42, -0.31, 0.18, -0.29} {
		t.Errorf("bloc 013 %v, %v", e, err)
	}
}
