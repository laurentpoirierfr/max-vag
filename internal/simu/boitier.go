package simu

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Boitier simule un boîtier OBD compatible ELM327 branché sur le véhicule :
// le MS-327 par défaut, ou un autre Modele (AvecModele).
// Il implémente transport.Transport.
type Boitier struct {
	mu           sync.Mutex
	ecu          *calculateur
	modele       Modele
	protocoleSTN string
	latence      time.Duration
	echo         bool
	espaces      bool
	ferme        bool
}

// OptionBoitier règle le boîtier simulé.
type OptionBoitier func(*Boitier)

// AvecLatence ajoute un délai à chaque échange, comme une liaison Bluetooth.
func AvecLatence(d time.Duration) OptionBoitier {
	return func(b *Boitier) { b.latence = d }
}

// AvecCodeAcces change le code d'accès attendu par le calculateur.
func AvecCodeAcces(code uint16) OptionBoitier {
	return func(b *Boitier) { b.ecu.code = code }
}

// NouveauBoitier branche un boîtier simulé sur le véhicule v.
func NouveauBoitier(v *Vehicule, opts ...OptionBoitier) *Boitier {
	b := &Boitier{ecu: &calculateur{v: v, code: CodeAccesDefaut}, modele: ModeleMS327}
	b.reinitialise()
	for _, opt := range opts {
		opt(b)
	}
	return b
}

// Modele renvoie le boîtier imité.
func (b *Boitier) Modele() Modele { return b.modele }

func (b *Boitier) reinitialise() {
	b.echo = true
	b.espaces = true
	b.protocoleSTN = "34" // le T5 répond en CAN 11 bits à 500 kbit/s
}

// Exchange traite une commande comme le ferait un ELM327.
func (b *Boitier) Exchange(ctx context.Context, commande string) (string, error) {
	if b.latence > 0 {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(b.latence):
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ferme {
		return "", errors.New("boîtier simulé déconnecté")
	}
	cmd := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(commande), " ", ""))
	var rep string
	switch {
	case strings.HasPrefix(cmd, "AT"):
		rep = b.at(cmd[2:])
	case strings.HasPrefix(cmd, "ST") && b.modele.STN:
		rep = b.st(cmd[2:])
	case strings.HasPrefix(cmd, "ST"):
		rep = "?" // un ELM327 ne connaît pas les commandes ST
	default:
		rep = b.requete(cmd)
	}
	if b.echo {
		rep = commande + "\r" + rep
	}
	return rep + "\r\r", nil
}

// Close débranche le boîtier.
func (b *Boitier) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ferme = true
	return nil
}

func (b *Boitier) at(cmd string) string {
	switch {
	case cmd == "Z":
		b.reinitialise()
		return "\r" + b.modele.ATI
	case cmd == "I":
		return b.modele.ATI
	case cmd == "@1":
		return b.modele.AT1
	case cmd == "E0", cmd == "E1":
		b.echo = cmd == "E1"
	case cmd == "S0", cmd == "S1":
		b.espaces = cmd == "S1"
	case cmd == "RV":
		return fmt.Sprintf("%.1fV", b.ecu.v.Batterie())
	case cmd == "DPN":
		return "A6"
	case cmd == "L0", cmd == "L1", cmd == "H0", cmd == "H1",
		strings.HasPrefix(cmd, "SP"), strings.HasPrefix(cmd, "SH"):
	default:
		return "?"
	}
	return "OK"
}

func (b *Boitier) requete(cmd string) string {
	req, err := hex.DecodeString(cmd)
	if err != nil || len(req) == 0 {
		return "?"
	}
	rep := b.ecu.traite(req)
	if len(rep) == 0 {
		return "NO DATA"
	}
	s := strings.ToUpper(hex.EncodeToString(rep))
	if !b.espaces {
		return s
	}
	paires := make([]string, 0, len(rep))
	for i := 0; i < len(s); i += 2 {
		paires = append(paires, s[i:i+2])
	}
	return strings.Join(paires, " ")
}
