package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	tests := []struct {
		nom      string
		args     []string
		contient []string
		erreur   bool
	}{
		{"version", []string{"-version"}, []string{"max-vag dev"}, false},
		{"mesures", []string{"-mesures", "-latence", "0", "-liquide", "85"},
			[]string{"ELM327 v1.5", "Liquide : 85 °C", "Tension : 13.9 V", "tr/min"}, false},
		{"scan simulé", []string{"-scan", "-latence", "0"},
			[]string{"ATRV   → 13.9V", "ATDPN  → A6", "03     → 43 03 80"}, false},
		{"scan OBDLink EX simulé", []string{"-scan", "-boitier", "obdlink-ex"},
			[]string{"Boîtier : ELM327 v1.4b", "STI    → STN2230", "STDI   → OBDLink EX r1.1"}, false},
		{"scan MS-327 : pas de commandes ST", []string{"-scan"}, []string{"STDI   → ?"}, false},
		{"boîtier inconnu", []string{"-boitier", "elm", "-mesures"}, nil, true},
		{"port absent", []string{"-port", "/dev/max-vag-absent", "-mesures"}, nil, true},
		{"code hors bornes", []string{"-code", "70000"}, nil, true},
		{"option inconnue", []string{"-inconnue"}, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.nom, func(t *testing.T) {
			var b bytes.Buffer
			err := run(tt.args, &b)
			if (err != nil) != tt.erreur {
				t.Fatalf("err = %v", err)
			}
			for _, c := range tt.contient {
				if !strings.Contains(b.String(), c) {
					t.Errorf("sortie %q sans %q", b.String(), c)
				}
			}
		})
	}
}

func TestPortsSerie(t *testing.T) {
	ports := PortsSerie("/dev/max-vag-impose")
	if len(ports) == 0 || ports[len(ports)-1] != "/dev/max-vag-impose" {
		t.Errorf("port imposé absent : %v", ports)
	}
	n := len(PortsSerie(""))
	if len(PortsSerie(ports[0])) != n && ports[0] != "/dev/max-vag-impose" {
		t.Error("port présent ajouté deux fois")
	}
}
