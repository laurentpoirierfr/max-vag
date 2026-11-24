// Package elm pilote un boîtier à puce ELM327 ou STN (OBDLink) au-dessus
// d'un transport série.
package elm

import (
	"context"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/laurentpoirierfr/max-vag/internal/transport"
)

// SequenceInit coupe l'écho et les sauts de ligne, garde les espaces, masque
// les en-têtes et laisse le boîtier détecter le protocole.
var SequenceInit = []string{"ATE0", "ATL0", "ATS1", "ATH0", "ATSP0"}

var erreursBoitier = []string{
	"NO DATA", "CAN ERROR", "UNABLE TO CONNECT", "BUS INIT", "BUS BUSY",
	"BUS ERROR", "DATA ERROR", "STOPPED", "BUFFER FULL", "?",
}

var ligneHex = regexp.MustCompile(`^[0-9A-Fa-f ]+$`)

// Erreur est une réponse d'erreur du boîtier ou une réponse illisible.
type Erreur struct{ Message string }

func (e *Erreur) Error() string { return "boîtier OBD : " + e.Message }

// Adaptateur sérialise les échanges avec le boîtier : une commande à la fois.
type Adaptateur struct {
	mu sync.Mutex
	t  transport.Transport
}

// NouvelAdaptateur pilote le boîtier joint par t.
func NouvelAdaptateur(t transport.Transport) *Adaptateur { return &Adaptateur{t: t} }

func (a *Adaptateur) echange(ctx context.Context, commande string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.t.Exchange(ctx, commande)
}

// Initialise réinitialise le boîtier et renvoie son identification.
func (a *Adaptateur) Initialise(ctx context.Context) (string, error) {
	brut, err := a.echange(ctx, "ATZ")
	if err != nil {
		return "", err
	}
	lignes := Lignes(brut)
	if len(lignes) == 0 {
		return "", &Erreur{"pas de réponse à ATZ"}
	}
	id := lignes[len(lignes)-1]
	for _, cmd := range SequenceInit {
		brut, err := a.echange(ctx, cmd)
		if err != nil {
			return "", err
		}
		if l := Lignes(brut); len(l) == 0 || l[len(l)-1] != "OK" {
			return "", &Erreur{fmt.Sprintf("%s refusé : %q", cmd, brut)}
		}
	}
	return id, nil
}

// Brut envoie une commande et renvoie la réponse telle quelle, sans l'interpréter.
func (a *Adaptateur) Brut(ctx context.Context, commande string) (string, error) {
	return a.echange(ctx, commande)
}

// Requete envoie une requête hexadécimale (« 010C ») et renvoie les octets reçus.
func (a *Adaptateur) Requete(ctx context.Context, requete string) ([]byte, error) {
	brut, err := a.echange(ctx, requete)
	if err != nil {
		return nil, err
	}
	return DecodeHex(brut)
}

// Tension lit la tension sur la prise OBD (commande ATRV), en volts.
func (a *Adaptateur) Tension(ctx context.Context) (float64, error) {
	brut, err := a.echange(ctx, "ATRV")
	if err != nil {
		return 0, err
	}
	l := Lignes(brut)
	if len(l) == 0 {
		return 0, &Erreur{"pas de réponse à ATRV"}
	}
	v, err := strconv.ParseFloat(strings.TrimSuffix(l[len(l)-1], "V"), 64)
	if err != nil {
		return 0, &Erreur{fmt.Sprintf("tension illisible : %q", brut)}
	}
	return v, nil
}

// Lignes découpe une réponse brute en lignes utiles, sans « SEARCHING... ».
func Lignes(brut string) []string {
	var lignes []string
	for _, l := range strings.FieldsFunc(brut, func(r rune) bool { return r == '\r' || r == '\n' }) {
		l = strings.TrimSpace(l)
		if l != "" && !strings.HasPrefix(l, "SEARCHING") {
			lignes = append(lignes, l)
		}
	}
	return lignes
}

// DecodeHex extrait les octets d'une réponse, ou renvoie l'erreur du boîtier.
func DecodeHex(brut string) ([]byte, error) {
	lignes := Lignes(brut)
	for _, l := range lignes {
		for _, e := range erreursBoitier {
			if strings.HasPrefix(l, e) {
				return nil, &Erreur{l}
			}
		}
	}
	var b strings.Builder
	for _, l := range lignes {
		if ligneHex.MatchString(l) {
			b.WriteString(strings.ReplaceAll(l, " ", ""))
		}
	}
	octets, err := hex.DecodeString(b.String())
	if err != nil || len(octets) == 0 {
		return nil, &Erreur{fmt.Sprintf("réponse illisible : %q", strings.TrimSpace(brut))}
	}
	return octets, nil
}
