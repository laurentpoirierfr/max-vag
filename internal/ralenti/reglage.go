package ralenti

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/laurentpoirierfr/max-vag/internal/garde"
	"github.com/laurentpoirierfr/max-vag/internal/kwp"
	"github.com/laurentpoirierfr/max-vag/internal/obd"
)

// Sauvegarde est la valeur d'origine du canal, écrite sur disque avant toute écriture.
type Sauvegarde struct {
	Canal  int       `json:"canal"`
	Valeur int       `json:"valeur"`
	Date   time.Time `json:"date"`
}

// Enregistre écrit la sauvegarde dans dossier et renvoie le chemin du fichier.
func Enregistre(dossier string, s Sauvegarde) (string, error) {
	if err := os.MkdirAll(dossier, 0o755); err != nil {
		return "", err
	}
	donnees, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return "", err
	}
	chemin := filepath.Join(dossier, "ralenti-"+s.Date.Format("20060102-150405")+".json")
	return chemin, os.WriteFile(chemin, append(donnees, '\n'), 0o644)
}

// ErreurRefus liste les garde-fous non remplis.
type ErreurRefus struct{ Raisons []string }

func (e *ErreurRefus) Error() string { return "écriture refusée : " + strings.Join(e.Raisons, " ; ") }

// Reglage est une session de réglage du ralenti ouverte sur le calculateur.
type Reglage struct {
	kwp     *kwp.Client
	obd     *obd.Client
	Plan    Plan
	Actuel  int
	Fichier string
}

// Prepare ouvre la session, se connecte, lit et sauvegarde la consigne d'origine.
func Prepare(ctx context.Context, k *kwp.Client, o *obd.Client, code uint16, dossier string, maintenant time.Time) (*Reglage, error) {
	if err := k.OuvreSession(ctx); err != nil {
		return nil, err
	}
	if err := k.Connexion(ctx, code); err != nil {
		return nil, err
	}
	v, err := k.LitAdaptation(ctx, kwp.CanalRalenti)
	if err != nil {
		return nil, err
	}
	plan, err := NouveauPlan(int(v))
	if err != nil {
		return nil, err
	}
	fichier, err := Enregistre(dossier, Sauvegarde{Canal: int(kwp.CanalRalenti), Valeur: int(v), Date: maintenant})
	if err != nil {
		return nil, fmt.Errorf("sauvegarde de la valeur d'origine : %w", err)
	}
	return &Reglage{kwp: k, obd: o, Plan: plan, Actuel: int(v), Fichier: fichier}, nil
}

// Applique écrit une nouvelle consigne après vérification des garde-fous,
// puis la relit dans le calculateur.
func (r *Reglage) Applique(ctx context.Context, consigne int) error {
	if !r.Plan.Autorise(consigne) {
		return fmt.Errorf("consigne %d tr/min hors plan (%d à %d)", consigne, r.Plan.Origine, r.Plan.Max())
	}
	var etat garde.Etat
	var err1, err2, err3 error
	etat.VitesseKmh, err1 = r.obd.Vitesse(ctx)
	etat.TensionV, err2 = r.obd.Tension(ctx)
	etat.LiquideC, err3 = r.obd.Liquide(ctx)
	if err := errors.Join(err1, err2, err3); err != nil {
		return fmt.Errorf("lecture de l'état avant écriture : %w", err)
	}
	if raisons := garde.Verifie(etat, r.Fichier != "", true); len(raisons) > 0 {
		return &ErreurRefus{Raisons: raisons}
	}
	if err := r.kwp.EcritAdaptation(ctx, kwp.CanalRalenti, uint16(consigne)); err != nil {
		return err
	}
	relu, err := r.kwp.LitAdaptation(ctx, kwp.CanalRalenti)
	if err != nil {
		return fmt.Errorf("relecture : %w", err)
	}
	if int(relu) != consigne {
		return fmt.Errorf("relecture : %d tr/min au lieu de %d", relu, consigne)
	}
	r.Actuel = consigne
	return nil
}
