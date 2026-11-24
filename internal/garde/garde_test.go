package garde

import "testing"

func TestVerifie(t *testing.T) {
	if r := Verifie(Etat{VitesseKmh: 0, TensionV: 13.8, LiquideC: 85}, true, true); len(r) != 0 {
		t.Errorf("écriture refusée à tort : %v", r)
	}
	if r := Verifie(Etat{VitesseKmh: 30, TensionV: 11.9, LiquideC: 40}, false, true); len(r) != 4 {
		t.Errorf("4 raisons attendues : %v", r)
	}
	if r := Verifie(Etat{TensionV: 13.8, LiquideC: 40}, true, false); len(r) != 0 {
		t.Errorf("moteur froid accepté hors ralenti : %v", r)
	}
}
