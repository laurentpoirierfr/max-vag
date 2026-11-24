// Package transport définit la liaison série avec le boîtier OBD (ELM327,
// OBDLink, câble KKL). Le boîtier réel et le boîtier simulé l'implémentent.
package transport

import "context"

// Transport échange des commandes texte avec un boîtier à puce ELM327 ou STN.
type Transport interface {
	// Exchange envoie une commande (« ATZ », « 010C »…) et renvoie la réponse
	// brute jusqu'au prompt « > », prompt exclu.
	Exchange(ctx context.Context, commande string) (string, error)
	Close() error
}
