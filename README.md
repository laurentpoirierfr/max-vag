# max-vag

Diagnostic OBD en terminal (Bubble Tea) pour un VW Transporter T5 de 2005,
moteur 1.9 TDI 85 ch (code AXC), calculateur Bosch EDC16. Objectif premier : relever le ralenti
par paliers pour réduire les vibrations après le montage d'un volant monomasse.

Le boîtier OBD (ELM327 / OBDLink) et le véhicule sont **entièrement simulés**
pour l'instant : aucune connexion à un vrai calculateur.

## Lancer

```bash
make build
./bin/max-vag                  # interface, moteur froid (25 °C)
./bin/max-vag -liquide 85      # moteur déjà chaud : le réglage est permis
./bin/max-vag -mesures         # une lecture, sans interface
./bin/max-vag -h               # toutes les options
```

Touches : `p` ouvre la session et sauvegarde la valeur d'origine, `+` / `-`
montent ou descendent d'un palier de 50 tr/min, `o` revient à l'origine, `d` lit
les défauts, `e` les efface, `q` quitte.

## Garde-fous avant écriture

Une consigne n'est écrite que si : véhicule à l'arrêt, tension ≥ 12,2 V, moteur
chaud (≥ 80 °C), valeur d'origine sauvegardée sur disque (`sauvegardes/`), et
consigne comprise entre l'origine et l'origine + 150 tr/min. Elle est relue
après écriture. Trois codes d'accès faux bloquent le calculateur simulé.

## Organisation

```text
cmd/max-vag         point d'entrée, options, assemblage
internal/transport  interface de liaison avec le boîtier
internal/simu       boîtier ELM327 + moteur 1.9 TDI + calculateur simulés
internal/elm        pilotage du boîtier (commandes AT, réponses hexadécimales)
internal/obd        OBD générique : régime, température, vitesse, défauts
internal/kwp        diagnostic constructeur : session, accès, blocs, adaptation
internal/garde      conditions à réunir avant toute écriture
internal/ralenti    plan par paliers, sauvegarde, écriture et relecture
internal/tui        interface Bubble Tea
```

Les identifiants de blocs, le canal du ralenti (01) et le calcul de la clé
d'accès sont propres au simulateur. Ils devront être vérifiés sur l'EDC16 réel
avant de brancher un vrai boîtier.

## Développement

```bash
make check   # formatage, analyse statique et tests
make lint    # golangci-lint (dans un conteneur)
make vuln    # vulnérabilités des dépendances
```

Les branches suivent git flow : `develop` pour le travail courant, `main` pour
les versions publiées.
