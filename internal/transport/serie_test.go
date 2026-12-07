package transport

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// faux simule un port série : chaque écriture programme une réponse, rendue
// par morceaux pour vérifier le réassemblage.
type faux struct {
	reponses map[string]string
	aLire    []string
	ecrit    []string
	purges   int
	ferme    bool
}

func (f *faux) Write(p []byte) (int, error) {
	cmd := strings.TrimSuffix(string(p), "\r")
	f.ecrit = append(f.ecrit, cmd)
	if rep, ok := f.reponses[cmd]; ok {
		for len(rep) > 3 {
			f.aLire = append(f.aLire, rep[:3])
			rep = rep[3:]
		}
		f.aLire = append(f.aLire, rep)
	}
	return len(p), nil
}

func (f *faux) Read(p []byte) (int, error) {
	if len(f.aLire) == 0 {
		time.Sleep(time.Millisecond) // délai de lecture écoulé, rien reçu
		return 0, nil
	}
	n := copy(p, f.aLire[0])
	f.aLire = f.aLire[1:]
	return n, nil
}

func (f *faux) ResetInputBuffer() error            { f.purges++; return nil }
func (f *faux) SetReadTimeout(time.Duration) error { return nil }
func (f *faux) Close() error                       { f.ferme = true; return nil }

func TestExchangeReassembleJusquAuPrompt(t *testing.T) {
	f := &faux{reponses: map[string]string{"010C": "41 0C 0D 48\r\r>"}}
	s, err := nouvelleSerie(f, "faux", 38400)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := s.Exchange(context.Background(), "010C")
	if err != nil || rep != "41 0C 0D 48\r\r" {
		t.Fatalf("%q, %v", rep, err)
	}
	if f.ecrit[0] != "010C" || f.purges != 1 {
		t.Errorf("écrit %v, purges %d", f.ecrit, f.purges)
	}
}

func TestExchangeSansPromptExpire(t *testing.T) {
	f := &faux{reponses: map[string]string{"0100": "SEARCHING..."}}
	s, _ := nouvelleSerie(f, "faux", 38400)
	ctx, annule := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer annule()
	_, err := s.Exchange(ctx, "0100")
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "SEARCHING") {
		t.Fatalf("délai dépassé attendu avec la réponse partielle : %v", err)
	}
}

func TestClose(t *testing.T) {
	f := &faux{}
	s, _ := nouvelleSerie(f, "faux", 38400)
	if err := s.Close(); err != nil || !f.ferme {
		t.Fatalf("%v, fermé %v", err, f.ferme)
	}
	if err := s.Close(); err == nil {
		t.Error("double fermeture acceptée")
	}
}

func TestExchangeApresClose(t *testing.T) {
	f := &faux{}
	s, _ := nouvelleSerie(f, "faux", 38400)
	_ = s.Close()
	if _, err := s.Exchange(context.Background(), "ATRV"); err == nil {
		t.Error("échange accepté sur un port fermé")
	}
}

func TestPortAbsent(t *testing.T) {
	if _, err := DetecteSerie(context.Background(), "/dev/max-vag-absent"); err == nil {
		t.Error("port absent accepté")
	}
}
