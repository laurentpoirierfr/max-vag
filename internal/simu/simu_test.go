package simu

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestRegimeRejointLaConsigne(t *testing.T) {
	maintenant := time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)
	v := NouveauVehicule(AvecHorloge(func() time.Time { return maintenant }), AvecLiquide(85))
	avant := v.Ressenti()
	if err := v.FixeConsigne(920); err != nil {
		t.Fatal(err)
	}
	maintenant = maintenant.Add(5 * time.Second)
	if r := v.Regime(); r < 910 || r > 930 {
		t.Errorf("régime après 5 s : %.0f", r)
	}
	if apres := v.Ressenti(); apres >= avant {
		t.Errorf("vibrations %.1f → %.1f : baisse attendue", avant, apres)
	}
	if err := v.FixeConsigne(1200); err == nil {
		t.Error("consigne hors bornes acceptée")
	}
}

func TestBoitierEchoEtCommandeInconnue(t *testing.T) {
	b := NouveauBoitier(NouveauVehicule())
	ctx := context.Background()
	rep, _ := b.Exchange(ctx, "ATI")
	if !strings.HasPrefix(rep, "ATI\r") {
		t.Errorf("écho attendu après reset : %q", rep)
	}
	b.Exchange(ctx, "ATE0")
	if rep, _ := b.Exchange(ctx, "ATXYZ"); strings.TrimSpace(rep) != "?" {
		t.Errorf("commande inconnue : %q", rep)
	}
	b.Close()
	if _, err := b.Exchange(ctx, "ATI"); err == nil {
		t.Error("boîtier débranché : erreur attendue")
	}
}
