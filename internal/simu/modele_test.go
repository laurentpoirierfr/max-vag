package simu

import (
	"context"
	"strings"
	"testing"
)

// reponse envoie une commande, écho coupé, et renvoie la dernière ligne utile.
func reponse(t *testing.T, b *Boitier, cmd string) string {
	t.Helper()
	brut, err := b.Exchange(context.Background(), cmd)
	if err != nil {
		t.Fatal(err)
	}
	lignes := strings.Fields(strings.ReplaceAll(brut, "\r", "\n"))
	if b.echo {
		lignes = lignes[1:]
	}
	return strings.Join(lignes, " ")
}

func TestOBDLinkEX(t *testing.T) {
	b := NouveauBoitier(NouveauVehicule(), AvecModele(ModeleOBDLinkEX))
	for _, c := range []struct{ cmd, attendu string }{
		{"ATE0", "OK"},
		{"ATI", "ELM327 v1.4b"},
		{"AT@1", "OBDLink EX"},
		{"STI", "STN2230 v5.10.3"},
		{"STDI", "OBDLink EX r1.1"},
		{"STSN", "SIMU00000001"},
		{"STPR", "34"},
		{"STP33", "OK"},
		{"STPRS", "ISO 14230-4 (KWP2000), init. rapide"},
		{"STP99", "?"},
		{"STPX H:7E0, D:0100", "41 00 08 18 80 01"},
		{"STPX D:", "?"},
		{"STPX X:1", "?"},
		{"STXX", "?"},
		{"ATDPN", "A6"},
	} {
		if r := reponse(t, b, c.cmd); r != c.attendu {
			t.Errorf("%s : %q, attendu %q", c.cmd, r, c.attendu)
		}
	}
}

func TestMS327IgnoreLesCommandesST(t *testing.T) {
	b := NouveauBoitier(NouveauVehicule())
	reponse(t, b, "ATE0")
	if r := reponse(t, b, "STDI"); r != "?" {
		t.Errorf("STDI : %q", r)
	}
	if r := reponse(t, b, "ATI"); r != "ELM327 v1.5" {
		t.Errorf("ATI : %q", r)
	}
}

func TestModeleParNom(t *testing.T) {
	if m, err := ModeleParNom("OBDLink-EX"); err != nil || m.Nom != "OBDLink EX" {
		t.Errorf("%+v, %v", m, err)
	}
	if _, err := ModeleParNom("elm"); err == nil {
		t.Error("modèle inconnu accepté")
	}
}
