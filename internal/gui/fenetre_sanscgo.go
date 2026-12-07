//go:build !cgo

package gui

// Disponible indique si l'interface graphique est compilée dans ce binaire :
// sous Linux, Gio a besoin de cgo et des en-têtes Wayland, X11 et EGL.
const Disponible = false

// Lance n'est pas disponible sans cgo ; l'appelant vérifie Disponible avant.
func Lance(Dependances) {
	panic("interface graphique non compilée : reconstruire avec CGO_ENABLED=1 et les dépendances de Gio")
}
