// Package tui est l'interface terminal de max-vag, construite avec Bubble Tea.
package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/laurentpoirierfr/max-vag/internal/elm"
	"github.com/laurentpoirierfr/max-vag/internal/kwp"
	"github.com/laurentpoirierfr/max-vag/internal/obd"
	"github.com/laurentpoirierfr/max-vag/internal/ralenti"
)

// Dependances relie l'interface au boîtier et aux réglages.
type Dependances struct {
	Adaptateur *elm.Adaptateur
	OBD        *obd.Client
	KWP        *kwp.Client
	CodeAcces  uint16
	Sauvegarde string           // dossier des sauvegardes de valeurs d'origine
	Ressenti   func() float64   // vibrations simulées ; nil hors simulation
	Periode    time.Duration    // intervalle de rafraîchissement des mesures
	Maintenant func() time.Time // horloge, remplaçable en test
	Source     string           // « boîtier simulé » ou le port du vrai boîtier
	// LectureSeule bloque la session constructeur et toute écriture dans le
	// calculateur. Vrai sur le boîtier réel tant que les encodages du
	// simulateur n'ont pas été validés sur l'EDC16.
	LectureSeule bool
}

type mesures struct {
	regime, liquide, vitesse int
	tension                  float64
	ecarts                   [4]float64
	ressenti                 float64
}

// Messages internes.
type (
	msgConnexion struct {
		id  string
		err error
	}
	msgTick    struct{}
	msgMesures struct {
		m   mesures
		err error
	}
	msgReglage struct {
		r   *ralenti.Reglage
		err error
	}
	msgEcriture struct {
		consigne int
		err      error
	}
	msgDefauts struct {
		codes  []string
		efface bool
		err    error
	}
)

const tailleJournal = 8

// Modele est le modèle Bubble Tea de l'application.
type Modele struct {
	d        Dependances
	connecte bool
	interf   string
	m        mesures
	aMesures bool
	lecture  bool
	occupe   bool
	reglage  *ralenti.Reglage
	defauts  []string
	journal  []string
	quitter  bool
}

// Nouveau renvoie le modèle initial.
func Nouveau(d Dependances) Modele {
	if d.Periode == 0 {
		d.Periode = 500 * time.Millisecond
	}
	if d.Maintenant == nil {
		d.Maintenant = time.Now
	}
	if d.Source == "" {
		d.Source = "boîtier simulé"
	}
	return Modele{d: d}
}

// Init connecte le boîtier.
func (m Modele) Init() tea.Cmd { return m.cmdConnexion() }

func (m *Modele) note(format string, args ...any) {
	ligne := m.d.Maintenant().Format("15:04:05") + "  " + fmt.Sprintf(format, args...)
	m.journal = append(m.journal, ligne)
	if len(m.journal) > tailleJournal {
		m.journal = m.journal[len(m.journal)-tailleJournal:]
	}
}

func ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 15*time.Second)
}

func (m Modele) cmdConnexion() tea.Cmd {
	return func() tea.Msg {
		c, annule := ctx()
		defer annule()
		id, err := m.d.Adaptateur.Initialise(c)
		return msgConnexion{id: id, err: err}
	}
}

func (m Modele) cmdTick() tea.Cmd {
	return tea.Tick(m.d.Periode, func(time.Time) tea.Msg { return msgTick{} })
}

func (m Modele) cmdMesures() tea.Cmd {
	return func() tea.Msg {
		c, annule := ctx()
		defer annule()
		var r mesures
		var errs [5]error
		r.regime, errs[0] = m.d.OBD.Regime(c)
		r.liquide, errs[1] = m.d.OBD.Liquide(c)
		r.vitesse, errs[2] = m.d.OBD.Vitesse(c)
		r.tension, errs[3] = m.d.OBD.Tension(c)
		if m.reglage != nil { // le bloc 013 demande la session constructeur
			r.ecarts, errs[4] = m.d.KWP.LitRegularite(c)
		}
		if m.d.Ressenti != nil {
			r.ressenti = m.d.Ressenti()
		}
		return msgMesures{m: r, err: errors.Join(errs[:]...)}
	}
}

func (m Modele) cmdPrepare() tea.Cmd {
	return func() tea.Msg {
		c, annule := ctx()
		defer annule()
		r, err := ralenti.Prepare(c, m.d.KWP, m.d.OBD, m.d.CodeAcces, m.d.Sauvegarde, m.d.Maintenant())
		return msgReglage{r: r, err: err}
	}
}

func (m Modele) cmdEcriture(consigne int) tea.Cmd {
	r := m.reglage
	return func() tea.Msg {
		c, annule := ctx()
		defer annule()
		return msgEcriture{consigne: consigne, err: r.Applique(c, consigne)}
	}
}

func (m Modele) cmdDefauts(efface bool) tea.Cmd {
	return func() tea.Msg {
		c, annule := ctx()
		defer annule()
		if efface {
			if err := m.d.OBD.EffaceDefauts(c); err != nil {
				return msgDefauts{err: err}
			}
		}
		codes, err := m.d.OBD.Defauts(c)
		return msgDefauts{codes: codes, efface: efface, err: err}
	}
}

// Update traite les touches et les réponses du boîtier.
func (m Modele) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return m.touche(msg.String())

	case msgConnexion:
		if msg.err != nil {
			m.note("connexion impossible : %v", msg.err)
			return m, nil
		}
		m.connecte, m.interf = true, msg.id
		m.note("boîtier connecté : %s", msg.id)
		m.lecture = true
		return m, tea.Batch(m.cmdMesures(), m.cmdTick())

	case msgTick:
		cmds := []tea.Cmd{m.cmdTick()}
		if m.connecte && !m.lecture {
			m.lecture = true
			cmds = append(cmds, m.cmdMesures())
		}
		return m, tea.Batch(cmds...)

	case msgMesures:
		m.lecture = false
		if msg.err != nil {
			m.note("lecture : %v", msg.err)
			return m, nil
		}
		m.m, m.aMesures = msg.m, true

	case msgReglage:
		m.occupe = false
		if msg.err != nil {
			m.note("préparation refusée : %v", msg.err)
			return m, nil
		}
		m.reglage = msg.r
		m.note("session ouverte, ralenti d'origine %d tr/min sauvegardé dans %s", msg.r.Plan.Origine, msg.r.Fichier)

	case msgEcriture:
		m.occupe = false
		if msg.err != nil {
			m.note("%v", msg.err)
			return m, nil
		}
		m.note("consigne de ralenti écrite et relue : %d tr/min", msg.consigne)

	case msgDefauts:
		if msg.err != nil {
			m.note("défauts : %v", msg.err)
			return m, nil
		}
		m.defauts = msg.codes
		switch {
		case msg.efface:
			m.note("défauts effacés, %d restant(s)", len(msg.codes))
		case len(msg.codes) == 0:
			m.note("aucun défaut mémorisé")
		default:
			m.note("défauts : %s", strings.Join(msg.codes, ", "))
		}
	}
	return m, nil
}

func (m Modele) touche(t string) (tea.Model, tea.Cmd) {
	switch t {
	case "q", "ctrl+c":
		m.quitter = true
		return m, tea.Quit
	}
	if !m.connecte || m.occupe {
		return m, nil
	}
	switch t {
	case "d":
		return m, m.cmdDefauts(false)
	case "e":
		return m, m.cmdDefauts(true)
	case "p", "+", "=", "-", "o":
		if m.d.LectureSeule {
			m.note("lecture seule : réglage du ralenti bloqué sur le boîtier réel")
			return m, nil
		}
	}
	switch t {
	case "p":
		if m.reglage == nil {
			m.occupe = true
			m.note("ouverture de la session et connexion au calculateur…")
			return m, m.cmdPrepare()
		}
	case "+", "=", "-", "o":
		if m.reglage == nil {
			m.note("appuyer sur p pour ouvrir la session de réglage")
			return m, nil
		}
		cible := m.reglage.Plan.Origine
		if t != "o" {
			sens := 1
			if t == "-" {
				sens = -1
			}
			var ok bool
			if cible, ok = m.reglage.Plan.Suivant(m.reglage.Actuel, sens); !ok {
				m.note("limite du plan atteinte (%d à %d tr/min)", m.reglage.Plan.Origine, m.reglage.Plan.Max())
				return m, nil
			}
		}
		m.occupe = true
		m.note("écriture de %d tr/min…", cible)
		return m, m.cmdEcriture(cible)
	}
	return m, nil
}

var (
	cadre = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("8")).Padding(0, 1)
	titre   = lipgloss.NewStyle().Bold(true)
	discret = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	alerte  = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	bon     = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
)

func barre(v, maxi float64, largeur int) string {
	n := int(v / maxi * float64(largeur))
	n = min(max(n, 0), largeur)
	return strings.Repeat("█", n) + discret.Render(strings.Repeat("░", largeur-n))
}

// View dessine l'écran.
func (m Modele) View() tea.View {
	if m.quitter {
		return tea.NewView("")
	}
	etat := alerte.Render("non connecté")
	if m.connecte {
		etat = bon.Render("connecté") + discret.Render(" · "+m.interf)
	}
	source := " · T5 1.9 TDI 85 ch (AXC) · " + m.d.Source
	if m.d.LectureSeule {
		source += " · lecture seule"
	}
	entete := titre.Render("max-vag") + discret.Render(source+" · ") + etat

	val := func(format string, v any) string {
		if !m.aMesures {
			return "—"
		}
		return fmt.Sprintf(format, v)
	}
	mes := titre.Render("Mesures (OBD)") + "\n" +
		"Régime      " + val("%d tr/min", m.m.regime) + "\n" +
		"Liquide     " + val("%d °C", m.m.liquide) + "\n" +
		"Vitesse     " + val("%d km/h", m.m.vitesse) + "\n" +
		"Tension     " + val("%.1f V", m.m.tension)
	if m.d.Ressenti != nil {
		mes += "\n\n" + titre.Render("Vibrations ressenties") + discret.Render(" (modèle simulé)") + "\n" +
			barre(m.m.ressenti, 10, 20) + fmt.Sprintf(" %.1f / 10", m.m.ressenti)
	}

	ral := titre.Render("Ralenti") + "\n"
	switch {
	case m.d.LectureSeule:
		ral += discret.Render("bloqué sur le boîtier réel :\nencodages constructeur non validés")
	case m.reglage == nil:
		ral += discret.Render("session fermée : p pour l'ouvrir")
	default:
		p := m.reglage.Plan
		ral += fmt.Sprintf("Origine     %d tr/min\nConsigne    %d tr/min\nPlage       %d à %d, paliers de %d\n\n",
			p.Origine, m.reglage.Actuel, p.Origine, p.Max(), p.Palier)
		ral += titre.Render("Régularité, bloc 013") + discret.Render(" (mg/coup)") + "\n"
		for i, e := range m.m.ecarts {
			ral += fmt.Sprintf("Cyl. %d  %+.2f\n", i+1, e)
		}
	}
	if len(m.defauts) > 0 {
		ral += "\n" + titre.Render("Défauts") + "\n" + alerte.Render(strings.Join(m.defauts, "  "))
	}

	journal := titre.Render("Journal") + "\n" + discret.Render(strings.Join(m.journal, "\n"))
	aide := discret.Render("p session · + / - palier · o origine · d défauts · e effacer · q quitter")

	corps := lipgloss.JoinHorizontal(lipgloss.Top,
		cadre.Width(42).Render(mes), cadre.Width(42).Render(strings.TrimRight(ral, "\n")))
	v := tea.NewView(lipgloss.JoinVertical(lipgloss.Left, entete, corps, cadre.Width(86).Render(journal), aide))
	v.AltScreen = true
	v.WindowTitle = "max-vag"
	return v
}
