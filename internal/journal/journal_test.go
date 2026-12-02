package journal

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestExporte(t *testing.T) {
	var e Enregistreur
	if _, err := e.Exporte(t.TempDir(), time.Now()); err == nil {
		t.Error("export vide accepté")
	}
	t0 := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	e.Ajoute(Ligne{Instant: t0, Regime: 820, Consigne: 820, Liquide: 85, TensionV: 13.9, Vibration: 6.8})
	e.Ajoute(Ligne{Instant: t0.Add(time.Second), Regime: 829, Consigne: 830, Liquide: 85, TensionV: 13.9, Vibration: 6.5})
	chemin, err := e.Exporte(t.TempDir(), t0)
	if err != nil {
		t.Fatal(err)
	}
	donnees, _ := os.ReadFile(chemin)
	lignes := strings.Split(strings.TrimSpace(string(donnees)), "\n")
	if len(lignes) != 3 || !strings.HasPrefix(lignes[1], "2026-12-02T10:00:00Z,820,820,85,0,13.90,6.80") {
		t.Errorf("CSV :\n%s", donnees)
	}
	e.Vide()
	if e.Taille() != 0 {
		t.Error("journal non vidé")
	}
}
