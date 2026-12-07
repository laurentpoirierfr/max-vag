package simu

import (
	"encoding/binary"
	"math"
	"sync"
)

// Services et codes de réponse négative, sur le modèle de KWP2000 (ISO 14230).
const (
	sessionDiagnostic = 0x89
	canalRalenti      = 0x01

	nrcServiceNonSupporte = 0x11
	nrcSousFonction       = 0x12
	nrcConditions         = 0x22
	nrcHorsPlage          = 0x31
	nrcAccesRefuse        = 0x33
	nrcCleInvalide        = 0x35
	nrcTropEssais         = 0x36
)

// Identification renvoyée par le calculateur simulé (service 1A, option 9B) :
// référence, désignation, logiciel et codage, séparés par des « ; ».
const Identification = "SIMU-EDC16-AXC;1.9l R4 EDC SIMULE;LOG 0001;CODAGE 00001"

// CodeAccesDefaut est le code d'accès fictif du calculateur simulé.
const CodeAccesDefaut uint16 = 12345

// calculateur simule l'EDC16 : OBD générique et diagnostic constructeur.
type calculateur struct {
	mu           sync.Mutex
	v            *Vehicule
	code         uint16
	session      byte
	graine       uint16
	deverrouille bool
	echecs       int
}

func (c *calculateur) traite(req []byte) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch req[0] {
	case 0x01:
		return c.obdMode01(req)
	case 0x03:
		return c.obdDefauts()
	case 0x04:
		c.v.EffaceDefauts()
		return []byte{0x44}
	case 0x10:
		return c.ouvreSession(req)
	case 0x27:
		return c.acces(req)
	case 0x21:
		return c.litBloc(req)
	case 0x22:
		return c.litAdaptation(req)
	case 0x2E:
		return c.ecritAdaptation(req)
	case 0x1A:
		return c.identification(req)
	case 0x18:
		return c.litDefautsConstructeur()
	case 0x14:
		return c.effaceDefautsConstructeur()
	}
	return negatif(req[0], nrcServiceNonSupporte)
}

func negatif(service, code byte) []byte { return []byte{0x7F, service, code} }

func (c *calculateur) obdMode01(req []byte) []byte {
	if len(req) != 2 {
		return nil
	}
	switch pid := req[1]; pid {
	case 0x00:
		return []byte{0x41, 0x00, 0x08, 0x18, 0x80, 0x01} // PID 05, 0C, 0D, 11 (non servi), 20
	case 0x05:
		return []byte{0x41, pid, byte(math.Round(c.v.Liquide())) + 40}
	case 0x0C:
		r := uint16(math.Round(c.v.Regime() * 4))
		return []byte{0x41, pid, byte(r >> 8), byte(r)}
	case 0x0D:
		return []byte{0x41, pid, byte(c.v.Vitesse())}
	case 0x42:
		mv := uint16(math.Round(c.v.Batterie() * 1000))
		return []byte{0x41, pid, byte(mv >> 8), byte(mv)}
	}
	return nil // NO DATA
}

func (c *calculateur) obdDefauts() []byte {
	rep := []byte{0x43}
	for _, d := range c.v.Defauts() {
		rep = binary.BigEndian.AppendUint16(rep, d)
	}
	return rep
}

func (c *calculateur) ouvreSession(req []byte) []byte {
	if len(req) != 2 || req[1] != sessionDiagnostic {
		return negatif(0x10, nrcSousFonction)
	}
	c.session = sessionDiagnostic
	c.deverrouille = false
	return []byte{0x50, sessionDiagnostic}
}

func (c *calculateur) acces(req []byte) []byte {
	if c.session != sessionDiagnostic {
		return negatif(0x27, nrcConditions)
	}
	if c.echecs >= 3 {
		return negatif(0x27, nrcTropEssais)
	}
	switch {
	case len(req) == 2 && req[1] == 0x01:
		c.graine = uint16(c.v.alea.Uint32())
		return []byte{0x67, 0x01, byte(c.graine >> 8), byte(c.graine)}
	case len(req) == 4 && req[1] == 0x02:
		cle := binary.BigEndian.Uint16(req[2:])
		if cle != c.graine^c.code {
			c.echecs++
			if c.echecs >= 3 {
				return negatif(0x27, nrcTropEssais)
			}
			return negatif(0x27, nrcCleInvalide)
		}
		c.deverrouille = true
		return []byte{0x67, 0x02, 0x34}
	}
	return negatif(0x27, nrcSousFonction)
}

// litBloc sert les blocs de mesure. Encodage propre au simulateur :
// bloc 01 = régime (u16, tr/min), liquide (u8, °C + 40), tension (u16, mV) ;
// bloc 03 = régime (u16), débit d'air consigne et mesuré (2 × u16, mg/coup),
// commande de la vanne EGR (u8, %) ;
// bloc 0B (011) = régime (u16), pression de suralimentation consigne et
// mesurée (2 × u16, mbar), commande de la vanne N75 (u8, %) ;
// bloc 0D (013) = écart par cylindre (4 × i16, centièmes de mg/coup).
func (c *calculateur) litBloc(req []byte) []byte {
	if c.session != sessionDiagnostic {
		return negatif(0x21, nrcConditions)
	}
	if len(req) != 2 {
		return negatif(0x21, nrcSousFonction)
	}
	rep := []byte{0x61, req[1]}
	switch req[1] {
	case 0x01:
		rep = binary.BigEndian.AppendUint16(rep, uint16(math.Round(c.v.Regime())))
		rep = append(rep, byte(math.Round(c.v.Liquide()))+40)
		rep = binary.BigEndian.AppendUint16(rep, uint16(math.Round(c.v.Batterie()*1000)))
	case 0x03:
		regime := c.v.Regime()
		consigne := 280 + (regime-800)*0.4
		rep = binary.BigEndian.AppendUint16(rep, uint16(math.Round(regime)))
		rep = binary.BigEndian.AppendUint16(rep, uint16(math.Round(consigne)))
		rep = binary.BigEndian.AppendUint16(rep, uint16(math.Round(consigne+(c.v.alea.Float64()-0.5)*20)))
		rep = append(rep, 38)
	case 0x0B:
		regime := c.v.Regime()
		rep = binary.BigEndian.AppendUint16(rep, uint16(math.Round(regime)))
		rep = binary.BigEndian.AppendUint16(rep, 1010)
		rep = binary.BigEndian.AppendUint16(rep, uint16(math.Round(1005+(c.v.alea.Float64()-0.5)*16)))
		rep = append(rep, 25)
	case 0x0D:
		for _, e := range c.v.Ecarts() {
			rep = binary.BigEndian.AppendUint16(rep, uint16(int16(math.Round(e*100))))
		}
	default:
		return negatif(0x21, nrcHorsPlage)
	}
	return rep
}

func (c *calculateur) litAdaptation(req []byte) []byte {
	if c.session != sessionDiagnostic {
		return negatif(0x22, nrcConditions)
	}
	if len(req) != 3 || req[1] != 0x00 || req[2] != canalRalenti {
		return negatif(0x22, nrcHorsPlage)
	}
	return binary.BigEndian.AppendUint16([]byte{0x62, 0x00, canalRalenti}, c.v.Consigne())
}

func (c *calculateur) ecritAdaptation(req []byte) []byte {
	switch {
	case c.session != sessionDiagnostic:
		return negatif(0x2E, nrcConditions)
	case !c.deverrouille:
		return negatif(0x2E, nrcAccesRefuse)
	case len(req) != 5 || req[1] != 0x00 || req[2] != canalRalenti:
		return negatif(0x2E, nrcHorsPlage)
	case c.v.Vitesse() != 0:
		return negatif(0x2E, nrcConditions)
	}
	if err := c.v.FixeConsigne(binary.BigEndian.Uint16(req[3:])); err != nil {
		return negatif(0x2E, nrcHorsPlage)
	}
	return []byte{0x6E, 0x00, canalRalenti}
}

func (c *calculateur) identification(req []byte) []byte {
	if c.session != sessionDiagnostic {
		return negatif(0x1A, nrcConditions)
	}
	if len(req) != 2 || req[1] != 0x9B {
		return negatif(0x1A, nrcSousFonction)
	}
	return append([]byte{0x5A, 0x9B}, Identification...)
}

// litDefautsConstructeur : nombre de codes (u8) puis, par code, le code (u16)
// et son état (u8, 0x20 = défaut mémorisé).
func (c *calculateur) litDefautsConstructeur() []byte {
	if c.session != sessionDiagnostic {
		return negatif(0x18, nrcConditions)
	}
	codes := c.v.DefautsConstructeur()
	rep := []byte{0x58, byte(len(codes))}
	for _, code := range codes {
		rep = binary.BigEndian.AppendUint16(rep, code)
		rep = append(rep, 0x20)
	}
	return rep
}

func (c *calculateur) effaceDefautsConstructeur() []byte {
	if c.session != sessionDiagnostic {
		return negatif(0x14, nrcConditions)
	}
	c.v.EffaceDefautsConstructeur()
	return []byte{0x54, 0xFF, 0x00}
}
