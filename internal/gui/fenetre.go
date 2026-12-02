//go:build cgo

package gui

import (
	"os"

	"gioui.org/app"
	"gioui.org/op"
	"gioui.org/unit"
)

// Disponible indique si l'interface graphique est compilée dans ce binaire.
const Disponible = true

// Lance ouvre la fenêtre et ne rend jamais la main : la boucle d'événements de
// Gio occupe le fil principal, et le programme se termine à la fermeture.
func Lance(d Dependances) {
	go func() {
		w := new(app.Window)
		w.Option(app.Title("max-vag · T5 1.9 TDI"), app.Size(unit.Dp(1180), unit.Dp(780)), app.MinSize(unit.Dp(900), unit.Dp(600)))
		c := NouveauControleur(d, w.Invalidate)
		v := NouvelleVue(c)
		c.Connecte()
		code := 0
		if err := boucle(w, v); err != nil {
			c.Note("fenêtre : %v", err)
			code = 1
		}
		os.Exit(code)
	}()
	app.Main()
}

func boucle(w *app.Window, v *Vue) error {
	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			v.Dessine(gtx)
			e.Frame(gtx.Ops)
		}
	}
}
