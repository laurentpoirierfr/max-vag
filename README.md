# max-vag

Diagnostic OBD, en fenêtre graphique (Gio) ou en terminal (Bubble Tea), pour un VW Transporter T5 de 2005,
moteur 1.9 TDI 85 ch (code AXC), calculateur Bosch EDC16. Objectif premier : relever le ralenti
par paliers pour réduire les vibrations après le montage d'un volant monomasse.

Le boîtier OBD (ELM327 / OBDLink) et le véhicule sont **entièrement simulés**
pour l'instant : aucune connexion à un vrai calculateur.

## Lancer

```bash
make build
./bin/max-vag                  # fenêtre graphique, moteur froid (25 °C)
./bin/max-vag -liquide 85      # moteur déjà chaud : le réglage est permis
./bin/max-vag -tui             # interface en terminal
./bin/max-vag -mesures         # une lecture, sans interface
./bin/max-vag -h               # toutes les options
```

### Prérequis de la fenêtre graphique

Sous Linux, Gio a besoin de cgo et des en-têtes Wayland, X11 et EGL :

```bash
sudo apt install gcc pkg-config libwayland-dev libx11-dev libx11-xcb-dev \
  libxkbcommon-x11-dev libgles2-mesa-dev libegl1-mesa-dev libffi-dev \
  libxcursor-dev libvulkan-dev
```

Sans eux, le programme se compile quand même et bascule sur l'interface
terminal.

### La fenêtre

| Onglet | Contenu |
| --- | --- |
| Tableau de bord | régime, liquide, vitesse, tension ; courbe du régime sur une minute ; vibrations (simulateur seulement) |
| **Ralenti** | ouverture du réglage (code d'accès, sauvegarde de l'origine), boutons − 10 / + 10 / retour à l'origine, garde-fous cochés en direct, courbe régime et consigne, régularité par cylindre (bloc 013) |
| Blocs de mesure | blocs 001 (base), 003 (EGR et débit d'air), 011 (turbo), 013 (régularité), rafraîchis en continu |
| Défauts | codes OBD (mode 03) et constructeur, effacement |
| Identification | boîtier, protocole, tension, référence et logiciel du calculateur |
| Journal | événements, enregistrement des mesures et export CSV (`journaux/`) |

Les boutons d'écriture restent grisés tant qu'un garde-fou n'est pas rempli.

### Avec le vrai boîtier (OBDMONSTER MS-327, commutateur sur HS-CAN)

```bash
./bin/max-vag -port /dev/ttyUSB0 -scan   # premier contact : réponses brutes, lecture seule
./bin/max-vag -port /dev/ttyUSB0         # interface, en lecture seule
```

Le débit est détecté automatiquement (38 400, 115 200, 9 600… bauds) ; `-debit`
le force. Si le port est refusé, ajouter son utilisateur au groupe `dialout`
(`sudo usermod -aG dialout $USER`, puis se reconnecter).

Sur le boîtier réel, **le réglage du ralenti et l'effacement des défauts
constructeur sont bloqués** : les codes de service,
le canal d'adaptation et le calcul de la clé du simulateur sont provisoires et ne
doivent pas être envoyés au vrai calculateur avant d'avoir été validés.

### Le boîtier simulé sur un port série virtuel

`max-vag-simu` expose le boîtier simulé sur un pseudo-terminal (Linux) pour
tester le vrai chemin série sans matériel :

```bash
./bin/max-vag-simu -liquide 85 &          # crée /tmp/max-vag-elm
./bin/max-vag -port /tmp/max-vag-elm      # se connecte comme à un vrai boîtier
```

Dans VS Code, les configurations composées « Mock série + application » (fenêtre)
et « Mock série + terminal » lancent les deux.

Touches de l'interface terminal (`-tui`) : `p` ouvre la session et sauvegarde la valeur d'origine, `+` / `-`
montent ou descendent d'un palier de 10 tr/min, `o` revient à l'origine, `d` lit
les défauts, `e` les efface, `q` quitte.

## Matériel à acheter pour le vrai véhicule

Pour l'instant tout est simulé. **Boîtier retenu : OBDMONSTER MS-327** (USB,
ELM327 v1.5). Un câble KKL ne s'ajoutera que si le calculateur répond en ligne K
avec le protocole propre à VAG (KWP1281). Les OBDLink restent les alternatives
plus robustes. Les prix sont indicatifs et non
vérifiés ; les liens marchands changent souvent.

| Matériel | Rôle | Prix indicatif | Liens |
| --- | --- | --- | --- |
| **OBDLink EX** (USB), alternative d'origine plus fiable | CAN et ligne K standard (ISO 15765-4, ISO 14230-4, ISO 9141-2), pilotes FTDI, branché en USB : pas d'appairage Bluetooth ; garantie 3 ans annoncée par le revendeur | 64,99 € TTC (relevé le 24/11/2026) | [obdlink-france.fr](https://obdlink-france.fr/obdlink-ex-usb-interface-de-diagnostic-special-multiecuscan-forscan-c2x36877169), [fiche fabricant](https://scantool.net/obdlink-ex/) |
| ou **OBDLink MX+** (Bluetooth) | mêmes protocoles, sans fil, utilisable plus tard depuis un téléphone | 100 à 140 € | [page officielle](https://www.obdlink.com/products/obdlink-mxp/) |
| **OBDMONSTER MS-327** (USB), **choix retenu** | clone ELM327 v1.5 sur puce PIC18F25K80 : CAN et ligne K standard en lecture ; conçu pour les Ford (commutateur MS-CAN inutile sur le T5, le laisser sur HS-CAN) | non relevé | [fiche Amazon.fr](https://amazon.fr/SNUNGPHIR-MS-327-Scanner-FORScan-Adapter-ELMconfig-Diagnosis/dp/B083FML519) |
| **Câble KKL « VAG 409.1 » à puce FTDI FT232RL**, sans commutateur | ligne K en KWP1281 et KWP2000 propres à VAG, que les OBDLink ne gèrent pas | 15 à 25 € | [exemple d'annonce](https://www.manomano.de/p/vag-kkl-409-usb-schnittstelle-fur-volkswagen-4091-diagnosekabel-ft232rl-chip-217135617) |
| Mainteneur de charge 12 V, 5 A ou plus | garder la tension au-dessus de 12,2 V pendant les sessions longues | 40 à 60 € | toute marque |
| Rallonge OBD 16 broches mâle-femelle | travailler sans tordre le connecteur sous le volant | 10 € | toute marque |

Comparatif officiel des protocoles par modèle OBDLink :
[tableau de compatibilité](https://support.obdlink.com/support/solutions/articles/43000713351).

À vérifier avant d'acheter :

- **Le câble KKL** : exiger une puce FTDI FT232RL. Des variantes à puce CH340
  sont vendues sous le même nom, et ce câble ne fait pas de CAN.
- **L'ordre d'achat** : commencer par le boîtier. Le câble KKL ne sert que si
  le premier scan montre que le calculateur moteur répond en ligne K VAG.
- **MS-327 ou OBDLink EX** : mêmes protocoles utiles pour le T5, et aucun des
  deux ne fait le KWP1281. L'EX est un produit d'origine, plus sûr pour les
  phases d'écriture ; max-vag fonctionne avec les deux sans changement.
- **L'OBDMONSTER MS-327** : suffisant pour les phases 1 et 2 (lecture,
  identification du calculateur). Moins éprouvé qu'un OBDLink pour les
  échanges longs du diagnostic constructeur, et il ne fait pas le KWP1281 :
  le câble KKL reste nécessaire si le calculateur l'exige. L'annonce le dit
  « Windows uniquement » ; sous Linux il devrait apparaître comme un port série
  USB, ce qui reste à vérifier au branchement.
- **À éviter** : les clones ELM327 « v2.1 » et les « v1.5 » sans puce
  PIC18F25K80 vendus autour de 10 €, peu fiables sur les en-têtes CAN et les
  trames longues.

Sous Linux, l'OBDLink EX et le câble KKL apparaissent normalement comme un port série
(`/dev/ttyUSB0` ou voisin) ; l'OBDLink MX+ s'appaire en Bluetooth puis se lie à
`/dev/rfcomm0`. Ces transports réels restent à écrire dans `internal/transport`.

## Garde-fous avant écriture

Une consigne n'est écrite que si : véhicule à l'arrêt, tension ≥ 12,2 V, moteur
chaud (≥ 80 °C), valeur d'origine sauvegardée sur disque (`sauvegardes/`), et
consigne comprise entre l'origine et l'origine + 150 tr/min. Elle est relue
après écriture. Trois codes d'accès faux bloquent le calculateur simulé.

## Organisation

```text
cmd/max-vag         point d'entrée, options, assemblage
cmd/max-vag-simu    boîtier simulé exposé sur un port série virtuel
internal/transport  liaison avec le boîtier : interface et port série
internal/simu       boîtier ELM327 + moteur 1.9 TDI + calculateur simulés
internal/elm        pilotage du boîtier (commandes AT, réponses hexadécimales)
internal/obd        OBD générique : régime, température, vitesse, défauts
internal/kwp        diagnostic constructeur : session, accès, blocs, adaptation
internal/garde      conditions à réunir avant toute écriture
internal/ralenti    plan par paliers, sauvegarde, écriture et relecture
internal/session    toutes les fonctions du T5 derrière une API, lecture seule comprise
internal/journal    enregistrement des mesures et export CSV
internal/gui        fenêtre Gio : contrôleur testable sans écran, onglets, graphique
internal/tui        interface Bubble Tea
```

Les identifiants de blocs, leurs encodages, l'identification, la lecture des
défauts constructeur, le canal du ralenti (01) et le calcul de la clé d'accès
sont propres au simulateur. Ils devront être vérifiés sur l'EDC16 réel
avant de brancher un vrai boîtier.

## Développement

```bash
make check   # formatage, analyse statique et tests
make lint    # golangci-lint (dans un conteneur, sans cgo)
make vuln    # vulnérabilités des dépendances
```

Les branches suivent git flow : `develop` pour le travail courant, `main` pour
les versions publiées.
