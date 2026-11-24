package elm

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/laurentpoirierfr/max-vag/internal/simu"
)

func TestDecodeHex(t *testing.T) {
	b, err := DecodeHex("SEARCHING...\r41 0C 0D 48\r\r")
	if err != nil || !bytes.Equal(b, []byte{0x41, 0x0C, 0x0D, 0x48}) {
		t.Fatalf("% X, %v", b, err)
	}
	for _, brut := range []string{"NO DATA\r", "OK\r", "?\r", ""} {
		var e *Erreur
		if _, err := DecodeHex(brut); !errors.As(err, &e) {
			t.Errorf("%q : erreur attendue, obtenu %v", brut, err)
		}
	}
}

func TestInitialiseSurBoitierSimule(t *testing.T) {
	a := NouvelAdaptateur(simu.NouveauBoitier(simu.NouveauVehicule()))
	ctx := context.Background()
	id, err := a.Initialise(ctx)
	if err != nil || id != "ELM327 v1.5" {
		t.Fatalf("id %q, %v", id, err)
	}
	if v, err := a.Tension(ctx); err != nil || v != 13.9 {
		t.Errorf("tension %v, %v", v, err)
	}
	if _, err := a.Requete(ctx, "0111"); err == nil {
		t.Error("PID non servi : NO DATA attendu")
	}
}
