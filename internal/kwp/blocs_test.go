package kwp

import (
	"context"
	"reflect"
	"testing"

	"github.com/laurentpoirierfr/max-vag/internal/simu"
)

func TestServicesDeLecture(t *testing.T) {
	ctx := context.Background()
	c := client(t, simu.NouveauVehicule(simu.AvecLiquide(85)))
	if _, err := c.Identification(ctx); codeNegatif(err) != 0x22 {
		t.Fatalf("hors session : %v", err)
	}
	if err := c.OuvreSession(ctx); err != nil {
		t.Fatal(err)
	}
	id, err := c.Identification(ctx)
	if err != nil || id.Reference != "SIMU-EDC16-AXC" {
		t.Errorf("identification %+v, %v", id, err)
	}
	for _, b := range BlocsConnus {
		bloc, err := c.LitBloc(ctx, b.Numero)
		if err != nil || len(bloc.Valeurs) == 0 || bloc.Titre != b.Titre {
			t.Errorf("bloc %03d : %+v, %v", b.Numero, bloc, err)
		}
	}
	if _, err := c.LitBloc(ctx, 99); err == nil {
		t.Error("bloc inconnu accepté")
	}
	codes, err := c.DefautsConstructeur(ctx)
	if err != nil || !reflect.DeepEqual(codes, []string{"16785", "18058"}) {
		t.Fatalf("défauts %v, %v", codes, err)
	}
	if err := c.EffaceDefautsConstructeur(ctx); err != nil {
		t.Fatal(err)
	}
	if codes, err := c.DefautsConstructeur(ctx); err != nil || len(codes) != 0 {
		t.Errorf("après effacement : %v, %v", codes, err)
	}
}
