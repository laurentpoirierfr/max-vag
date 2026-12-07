// Package journal enregistre les mesures d'une séance et les exporte en CSV.
package journal

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

// Ligne est un relevé.
type Ligne struct {
	Instant   time.Time
	Regime    int
	Consigne  int // consigne de ralenti, 0 si inconnue
	Liquide   int
	Vitesse   int
	TensionV  float64
	Vibration float64 // indice simulé, 0 hors simulation
}

// Enregistreur accumule des relevés. Sûr pour un usage concurrent.
type Enregistreur struct {
	mu     sync.Mutex
	lignes []Ligne
}

// Ajoute un relevé.
func (e *Enregistreur) Ajoute(l Ligne) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.lignes = append(e.lignes, l)
}

// Taille renvoie le nombre de relevés.
func (e *Enregistreur) Taille() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.lignes)
}

// Vide efface les relevés.
func (e *Enregistreur) Vide() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.lignes = nil
}

// Exporte écrit les relevés en CSV dans dossier et renvoie le chemin du fichier.
func (e *Enregistreur) Exporte(dossier string, maintenant time.Time) (string, error) {
	e.mu.Lock()
	lignes := append([]Ligne(nil), e.lignes...)
	e.mu.Unlock()
	if len(lignes) == 0 {
		return "", fmt.Errorf("aucun relevé à exporter")
	}
	if err := os.MkdirAll(dossier, 0o755); err != nil {
		return "", err
	}
	chemin := filepath.Join(dossier, "seance-"+maintenant.Format("20060102-150405")+".csv")
	f, err := os.Create(chemin)
	if err != nil {
		return "", err
	}
	w := csv.NewWriter(f)
	_ = w.Write([]string{"instant", "regime_tr_min", "consigne_tr_min", "liquide_c", "vitesse_km_h", "tension_v", "vibration_simulee"})
	for _, l := range lignes {
		_ = w.Write([]string{
			l.Instant.Format(time.RFC3339Nano), strconv.Itoa(l.Regime), strconv.Itoa(l.Consigne),
			strconv.Itoa(l.Liquide), strconv.Itoa(l.Vitesse),
			strconv.FormatFloat(l.TensionV, 'f', 2, 64), strconv.FormatFloat(l.Vibration, 'f', 2, 64),
		})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		f.Close()
		return "", err
	}
	return chemin, f.Close()
}
