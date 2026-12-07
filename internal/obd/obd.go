// Package obd lit les valeurs normalisées de l'OBD générique (EOBD).
package obd

import (
	"context"
	"fmt"

	"github.com/laurentpoirierfr/max-vag/internal/elm"
)

// PID du mode 01 utilisés par l'application.
const (
	PIDLiquide = 0x05
	PIDRegime  = 0x0C
	PIDVitesse = 0x0D
	PIDTension = 0x42
)

func charge(rep []byte, pid byte, n int) ([]int, error) {
	if len(rep) < 2+n || rep[0] != 0x41 || rep[1] != pid {
		return nil, fmt.Errorf("réponse inattendue pour le PID %02X : % X", pid, rep)
	}
	v := make([]int, n)
	for i := range v {
		v[i] = int(rep[2+i])
	}
	return v, nil
}

// Regime décode le régime moteur, en tr/min : (256 A + B) / 4.
func Regime(rep []byte) (int, error) {
	v, err := charge(rep, PIDRegime, 2)
	if err != nil {
		return 0, err
	}
	return (v[0]*256 + v[1]) / 4, nil
}

// Liquide décode la température du liquide de refroidissement, en °C : A − 40.
func Liquide(rep []byte) (int, error) {
	v, err := charge(rep, PIDLiquide, 1)
	if err != nil {
		return 0, err
	}
	return v[0] - 40, nil
}

// Vitesse décode la vitesse du véhicule, en km/h : A.
func Vitesse(rep []byte) (int, error) {
	v, err := charge(rep, PIDVitesse, 1)
	if err != nil {
		return 0, err
	}
	return v[0], nil
}

// Tension décode la tension d'alimentation du calculateur, en volts : (256 A + B) / 1000.
func Tension(rep []byte) (float64, error) {
	v, err := charge(rep, PIDTension, 2)
	if err != nil {
		return 0, err
	}
	return float64(v[0]*256+v[1]) / 1000, nil
}

// Defauts décode une réponse du mode 03 en codes défaut (« P0380 »).
func Defauts(rep []byte) ([]string, error) {
	if len(rep) == 0 || rep[0] != 0x43 || len(rep)%2 != 1 {
		return nil, fmt.Errorf("réponse inattendue au mode 03 : % X", rep)
	}
	var codes []string
	for i := 1; i < len(rep); i += 2 {
		a, b := rep[i], rep[i+1]
		if a == 0 && b == 0 {
			continue
		}
		codes = append(codes, fmt.Sprintf("%c%d%X%02X", "PCBU"[a>>6], (a>>4)&0x3, a&0x0F, b))
	}
	return codes, nil
}

// Client lit les valeurs OBD génériques à travers le boîtier.
type Client struct{ a *elm.Adaptateur }

// NouveauClient lit l'OBD générique à travers a.
func NouveauClient(a *elm.Adaptateur) *Client { return &Client{a: a} }

func lit[T any](ctx context.Context, c *Client, requete string, decode func([]byte) (T, error)) (T, error) {
	rep, err := c.a.Requete(ctx, requete)
	if err != nil {
		var zero T
		return zero, err
	}
	return decode(rep)
}

// Regime lit le régime moteur, en tr/min.
func (c *Client) Regime(ctx context.Context) (int, error) { return lit(ctx, c, "010C", Regime) }

// Liquide lit la température du liquide de refroidissement, en °C.
func (c *Client) Liquide(ctx context.Context) (int, error) { return lit(ctx, c, "0105", Liquide) }

// Vitesse lit la vitesse du véhicule, en km/h.
func (c *Client) Vitesse(ctx context.Context) (int, error) { return lit(ctx, c, "010D", Vitesse) }

// Tension lit la tension d'alimentation du calculateur, en volts.
func (c *Client) Tension(ctx context.Context) (float64, error) { return lit(ctx, c, "0142", Tension) }

// Defauts lit les codes défaut mémorisés.
func (c *Client) Defauts(ctx context.Context) ([]string, error) { return lit(ctx, c, "03", Defauts) }

// EffaceDefauts efface les codes défaut.
func (c *Client) EffaceDefauts(ctx context.Context) error {
	rep, err := c.a.Requete(ctx, "04")
	if err != nil {
		return err
	}
	if len(rep) == 0 || rep[0] != 0x44 {
		return fmt.Errorf("effacement refusé : % X", rep)
	}
	return nil
}
