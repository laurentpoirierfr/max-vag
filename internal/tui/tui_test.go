package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/laurentpoirierfr/max-vag/internal/elm"
	"github.com/laurentpoirierfr/max-vag/internal/kwp"
	"github.com/laurentpoirierfr/max-vag/internal/obd"
	"github.com/laurentpoirierfr/max-vag/internal/simu"
)

func modele(t *testing.T, v *simu.Vehicule) Modele {
	t.Helper()
	a := elm.NouvelAdaptateur(simu.NouveauBoitier(v))
	return Nouveau(Dependances{
		Adaptateur: a, OBD: obd.NouveauClient(a), KWP: kwp.NouveauClient(a),
		CodeAcces: simu.CodeAccesDefaut, Sauvegarde: t.TempDir(), Ressenti: v.Ressenti,
		Maintenant: func() time.Time { return time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC) },
	})
}

func etape(t *testing.T, m Modele, msg tea.Msg) (Modele, tea.Cmd) {
	t.Helper()
	suivant, cmd := m.Update(msg)
	return suivant.(Modele), cmd
}

func touche(t *testing.T, m Modele, k string) Modele {
	t.Helper()
	code := []rune(k)[0]
	m, cmd := etape(t, m, tea.KeyPressMsg{Code: code, Text: k})
	if cmd != nil {
		m, _ = etape(t, m, cmd())
	}
	return m
}

func connecte(t *testing.T, v *simu.Vehicule) Modele {
	t.Helper()
	m := modele(t, v)
	m, _ = etape(t, m, m.Init()())
	m, _ = etape(t, m, m.cmdMesures()())
	return m
}

func TestParcoursReglage(t *testing.T) {
	v := simu.NouveauVehicule(simu.AvecLiquide(85))
	m := connecte(t, v)
	if !m.connecte || !strings.Contains(m.View().Content, "85 °C") {
		t.Fatalf("écran après connexion :\n%s", m.View().Content)
	}
	m = touche(t, m, "p")
	if m.reglage == nil || m.reglage.Plan.Origine != 820 {
		t.Fatalf("session non ouverte : %v", m.journal)
	}
	m = touche(t, m, "+")
	m = touche(t, m, "+")
	if v.Consigne() != 840 || m.reglage.Actuel != 840 {
		t.Errorf("consigne %d, actuel %d : %v", v.Consigne(), m.reglage.Actuel, m.journal)
	}
	m = touche(t, m, "o")
	if v.Consigne() != 820 {
		t.Errorf("retour à l'origine : consigne %d", v.Consigne())
	}
}

func TestMoteurFroidRefuse(t *testing.T) {
	v := simu.NouveauVehicule() // 25 °C
	m := touche(t, connecte(t, v), "p")
	m = touche(t, m, "+")
	if v.Consigne() != simu.RalentiOrigine {
		t.Errorf("écriture à froid : consigne %d", v.Consigne())
	}
	if dernier := m.journal[len(m.journal)-1]; !strings.Contains(dernier, "pas assez chaud") {
		t.Errorf("journal : %q", dernier)
	}
}

func TestLectureSeuleBloqueLeReglage(t *testing.T) {
	v := simu.NouveauVehicule(simu.AvecLiquide(85))
	m := modele(t, v)
	m.d.LectureSeule = true
	m.d.Source = "boîtier réel /dev/ttyUSB0"
	m, _ = etape(t, m, m.Init()())
	for _, k := range []string{"p", "+", "o"} {
		suivant, cmd := m.Update(tea.KeyPressMsg{Code: []rune(k)[0], Text: k})
		m = suivant.(Modele)
		if cmd != nil {
			t.Fatalf("touche %q : aucune commande attendue en lecture seule", k)
		}
	}
	if m.reglage != nil || v.Consigne() != simu.RalentiOrigine {
		t.Error("une session ou une écriture a eu lieu en lecture seule")
	}
	if ecran := m.View().Content; !strings.Contains(ecran, "lecture seule") || !strings.Contains(ecran, "/dev/ttyUSB0") {
		t.Errorf("écran :\n%s", ecran)
	}
}
