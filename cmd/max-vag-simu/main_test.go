//go:build linux

package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/laurentpoirierfr/max-vag/internal/elm"
	"github.com/laurentpoirierfr/max-vag/internal/obd"
	"github.com/laurentpoirierfr/max-vag/internal/transport"
)

// sortieSure protège la sortie, écrite par le serveur et lue par le test.
type sortieSure struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *sortieSure) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *sortieSure) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// Bout à bout : boîtier simulé sur un pty, lu par le vrai transport série.
func TestCheminSerieComplet(t *testing.T) {
	lien := filepath.Join(t.TempDir(), "elm")
	ctx, annule := context.WithCancel(context.Background())
	var sortie sortieSure
	fini := make(chan error, 1)
	go func() {
		fini <- run(ctx, []string{"-lien", lien, "-latence", "0", "-liquide", "85"}, &sortie)
	}()
	defer func() {
		annule()
		if err := <-fini; err != nil {
			t.Errorf("arrêt du simulateur : %v", err)
		}
	}()
	for i := 0; i < 100 && !strings.Contains(sortie.String(), "simulé sur"); i++ {
		time.Sleep(10 * time.Millisecond)
	}

	s, err := transport.DetecteSerie(context.Background(), lien)
	if err != nil {
		t.Fatalf("%v (sortie : %q)", err, sortie.String())
	}
	defer s.Close()
	a := elm.NouvelAdaptateur(s)
	c, fin := context.WithTimeout(context.Background(), 5*time.Second)
	defer fin()
	if id, err := a.Initialise(c); err != nil || id != "ELM327 v1.5" {
		t.Fatalf("initialisation : %q, %v", id, err)
	}
	o := obd.NouveauClient(a)
	if r, err := o.Regime(c); err != nil || r < 810 || r > 830 {
		t.Errorf("régime %d, %v", r, err)
	}
	if l, err := o.Liquide(c); err != nil || l != 85 {
		t.Errorf("liquide %d, %v", l, err)
	}
}
