//go:build cgo

package gui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/laurentpoirierfr/max-vag/internal/simu"
)

// TestCapture dessine chaque onglet sur le GPU, hors écran. Il est sauté
// quand aucun contexte EGL n'est disponible. Avec MAX_VAG_CAPTURES=dossier,
// il y enregistre une image PNG par onglet.
func TestCapture(t *testing.T) {
	taille := image.Pt(1180, 780)
	fenetre, err := headless.NewWindow(taille.X, taille.Y)
	if err != nil {
		t.Skipf("pas de rendu hors écran : %v", err)
	}
	defer fenetre.Release()

	v := simu.NouveauVehicule(simu.AvecLiquide(85), simu.AvecGraine(1))
	debut := time.Date(2026, 12, 2, 10, 0, 0, 0, time.Local)
	instant := debut
	c := controleurHorloge(t, v, false, func() time.Time { return instant })
	c.Connecte()()
	c.OuvreRalenti()()
	c.LitDefauts()()
	c.LitIdentification()()
	for i := range 100 {
		instant = debut.Add(time.Duration(i) * 500 * time.Millisecond)
		if i == 30 || i == 60 {
			c.Palier(1)()
		}
		c.ChoisitOnglet(OngletRalenti)
		c.Rafraichit()
	}
	c.ChoisitBloc(3)
	c.ChoisitOnglet(OngletBlocs)
	c.Rafraichit()

	dossier := os.Getenv("MAX_VAG_CAPTURES")
	vue := NouvelleVue(c)
	for o := range nbOnglets {
		c.ChoisitOnglet(o)
		ops := new(op.Ops)
		gtx := layout.Context{
			Ops: ops, Constraints: layout.Exact(taille),
			Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
			Source: new(input.Router).Source(),
		}
		vue.Dessine(gtx)
		if err := fenetre.Frame(ops); err != nil {
			t.Fatalf("onglet %s : %v", nomsOnglets[o], err)
		}
		img := image.NewRGBA(image.Rectangle{Max: taille})
		if err := fenetre.Screenshot(img); err != nil {
			t.Fatalf("capture : %v", err)
		}
		if dossier == "" {
			continue
		}
		f, err := os.Create(filepath.Join(dossier, filepath.Base(nomFichier(o))))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}

func nomFichier(o int) string {
	return []string{"1-tableau", "2-ralenti", "3-blocs", "4-defauts", "5-identification", "6-journal"}[o] + ".png"
}
