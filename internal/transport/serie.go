package transport

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"go.bug.st/serial"
)

// DebitsELM sont les débits essayés, dans l'ordre, pour trouver celui du
// boîtier. Les clones ELM327 USB sont le plus souvent à 38 400 bauds.
var DebitsELM = []int{38400, 115200, 9600, 57600, 230400}

// DelaiParDefaut borne un échange quand le contexte n'a pas d'échéance.
// La détection automatique du protocole par l'ELM327 peut prendre plusieurs
// secondes au premier échange.
const DelaiParDefaut = 10 * time.Second

const pasLecture = 50 * time.Millisecond

// port est la partie de serial.Port utilisée, remplaçable en test.
type port interface {
	Read(p []byte) (int, error)
	Write(p []byte) (int, error)
	ResetInputBuffer() error
	SetReadTimeout(t time.Duration) error
	Close() error
}

// Serie est un boîtier ELM327 relié par un port série (USB, /dev/ttyUSB0 sous
// Linux, ou Bluetooth lié à /dev/rfcomm0).
type Serie struct {
	mu    sync.Mutex
	p     port
	Nom   string
	Debit int
}

// OuvreSerie ouvre le port nom au débit donné.
func OuvreSerie(nom string, debit int) (*Serie, error) {
	p, err := serial.Open(nom, &serial.Mode{BaudRate: debit})
	if err != nil {
		return nil, fmt.Errorf("ouverture de %s : %w", nom, err)
	}
	return nouvelleSerie(p, nom, debit)
}

func nouvelleSerie(p port, nom string, debit int) (*Serie, error) {
	if err := p.SetReadTimeout(pasLecture); err != nil {
		_ = p.Close()
		return nil, err
	}
	return &Serie{p: p, Nom: nom, Debit: debit}, nil
}

// DetecteSerie essaie chaque débit de DebitsELM jusqu'à ce que le boîtier
// réponde à ATI par une identification ELM327.
func DetecteSerie(ctx context.Context, nom string) (*Serie, error) {
	var essais []string
	for _, debit := range DebitsELM {
		s, err := OuvreSerie(nom, debit)
		if err != nil {
			return nil, err // port absent ou inaccessible : inutile d'essayer d'autres débits
		}
		c, annule := context.WithTimeout(ctx, 2*time.Second)
		rep, err := s.Exchange(c, "ATI")
		annule()
		if err == nil && strings.Contains(strings.ToUpper(rep), "ELM") {
			return s, nil
		}
		essais = append(essais, fmt.Sprint(debit))
		_ = s.Close()
	}
	return nil, fmt.Errorf("aucun boîtier ELM327 sur %s (débits essayés : %s)", nom, strings.Join(essais, ", "))
}

// Exchange envoie la commande et lit jusqu'au prompt « > ».
func (s *Serie) Exchange(ctx context.Context, commande string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Le rafraîchissement des mesures peut encore tenir ce boîtier quand un
	// changement de source vient de le fermer.
	if s.p == nil {
		return "", fmt.Errorf("%q sur %s : port fermé", commande, s.Nom)
	}
	if _, ok := ctx.Deadline(); !ok {
		var annule context.CancelFunc
		ctx, annule = context.WithTimeout(ctx, DelaiParDefaut)
		defer annule()
	}
	if err := s.p.ResetInputBuffer(); err != nil {
		return "", err
	}
	if _, err := s.p.Write([]byte(commande + "\r")); err != nil {
		return "", fmt.Errorf("écriture sur %s : %w", s.Nom, err)
	}
	var recu strings.Builder
	tampon := make([]byte, 256)
	for {
		if err := ctx.Err(); err != nil {
			return "", fmt.Errorf("pas de prompt après %q (reçu %q) : %w", commande, recu.String(), err)
		}
		n, err := s.p.Read(tampon)
		if err != nil {
			return "", fmt.Errorf("lecture sur %s : %w", s.Nom, err)
		}
		morceau := string(tampon[:n])
		if i := strings.IndexByte(morceau, '>'); i >= 0 {
			recu.WriteString(morceau[:i])
			return recu.String(), nil
		}
		recu.WriteString(morceau)
	}
}

// Close ferme le port.
func (s *Serie) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.p == nil {
		return errors.New("port déjà fermé")
	}
	err := s.p.Close()
	s.p = nil
	return err
}
