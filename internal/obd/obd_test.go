package obd

import (
	"context"
	"reflect"
	"testing"

	"github.com/laurentpoirierfr/max-vag/internal/elm"
	"github.com/laurentpoirierfr/max-vag/internal/simu"
)

func TestDecodage(t *testing.T) {
	if r, err := Regime([]byte{0x41, 0x0C, 0x46, 0x50}); err != nil || r != 4500 {
		t.Errorf("régime %d, %v", r, err)
	}
	if c, err := Liquide([]byte{0x41, 0x05, 0x1E}); err != nil || c != -10 {
		t.Errorf("liquide %d, %v", c, err)
	}
	if _, err := Regime([]byte{0x41, 0x0D, 0x00, 0x00}); err == nil {
		t.Error("PID inattendu accepté")
	}
	codes, err := Defauts([]byte{0x43, 0x03, 0x80, 0x41, 0x23, 0x00, 0x00})
	if err != nil || !reflect.DeepEqual(codes, []string{"P0380", "C0123"}) {
		t.Errorf("défauts %v, %v", codes, err)
	}
}

func TestClientSurBoitierSimule(t *testing.T) {
	ctx := context.Background()
	a := elm.NouvelAdaptateur(simu.NouveauBoitier(simu.NouveauVehicule(simu.AvecLiquide(85))))
	if _, err := a.Initialise(ctx); err != nil {
		t.Fatal(err)
	}
	c := NouveauClient(a)
	if r, err := c.Regime(ctx); err != nil || r < 810 || r > 830 {
		t.Errorf("régime %d, %v", r, err)
	}
	if l, err := c.Liquide(ctx); err != nil || l != 85 {
		t.Errorf("liquide %d, %v", l, err)
	}
	codes, err := c.Defauts(ctx)
	if err != nil || !reflect.DeepEqual(codes, []string{"P0380"}) {
		t.Fatalf("défauts %v, %v", codes, err)
	}
	if err := c.EffaceDefauts(ctx); err != nil {
		t.Fatal(err)
	}
	if codes, _ := c.Defauts(ctx); len(codes) != 0 {
		t.Errorf("défauts après effacement : %v", codes)
	}
}
