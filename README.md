# max-vag

Diagnostic OBD en fenêtre graphique ([Gio](https://gioui.org/)) pour un VW Transporter T5 de 2005,
moteur 1.9 TDI 85 ch (code AXC), calculateur Bosch EDC16. Objectif premier : relever le ralenti
par paliers pour réduire les vibrations après le montage d'un volant monomasse.

Sans l'option `-port`, le boîtier OBD (ELM327) et le véhicule sont **entièrement
simulés**. Avec le vrai boîtier, l'application reste en lecture seule tant que
les échanges constructeur n'ont pas été validés sur le calculateur réel.

![Onglet Ralenti : consigne relevée par paliers de 10 tr/min, garde-fous remplis, régime qui suit la consigne](assets/2-ralenti.png)

## Lancer

```bash
make build
./bin/max-vag                  # fenêtre graphique, moteur froid (25 °C)
./bin/max-vag -liquide 85      # moteur déjà chaud : le réglage est permis
./bin/max-vag -boitier obdlink-ex  # démarre sur l'OBDLink EX simulé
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

Sans eux, le programme se compile quand même, mais seuls `-scan` et
`-mesures` fonctionnent : la fenêtre refuse de s'ouvrir.

### Lancer depuis VS Code

`.vscode/launch.json` fournit des configurations prêtes (F5) :
« Simulateur · moteur chaud » ouvre la fenêtre avec le réglage permis ;
« Simulateur · OBDLink EX, moteur chaud » démarre sur l'OBDLink EX simulé ;
« Simulateur sur port série + application » et « OBDLink EX simulé sur port
série + application » passent par un port série virtuel ;
« Boîtier réel · … » utilise le MS-327 sur `/dev/ttyUSB0`.

## La fenêtre

### Choix du boîtier

La liste déroulante « Boîtier », en haut de la fenêtre, propose :

- **Simulateur · OBDMONSTER MS-327** : clone ELM327 v1.5, le boîtier retenu ;
- **Simulateur · OBDLink EX** : puce STN2230, compatible ELM327 avec en plus les
  commandes ST (identification `STI`/`STDI`, choix du protocole `STP`, envoi
  de trames `STPX`), liaison USB plus rapide ;
- **Port série · …** : chaque port détecté au lancement (`/dev/ttyUSB*`,
  `/dev/ttyACM*`, `/dev/rfcomm*`, et `/tmp/max-vag-elm` de `max-vag-simu`),
  toujours en lecture seule.

Changer de boîtier ferme le précédent et se reconnecte au nouveau ; le journal
et l'enregistrement en cours sont gardés. Un OBDLink est reconnu à sa réponse à
`STDI`, affichée dans l'en-tête et l'onglet Identification.

![Choix du boîtier](assets/7-choix-boitier.png)

Les chaînes d'identification de l'OBDLink EX simulé suivent la documentation
des puces STN, sans avoir été relevées sur un vrai boîtier ; le scan
(`-scan`, qui envoie aussi `STI` et `STDI`) permettra de les confronter.

### Les onglets

Six onglets. Les mesures sont rafraîchies toutes les demi-secondes ; une seule
action vers le calculateur à la fois, le pied de fenêtre affiche la dernière
ligne du journal. Les captures ci-dessous viennent du simulateur, moteur chaud.

#### Tableau de bord

Régime, température du liquide, vitesse et tension ; courbe du régime (bleu)
et de la consigne de ralenti (orange) sur la dernière minute ; indice de
vibrations, calculé par le simulateur seulement.

![Tableau de bord](assets/1-tableau.png)

#### Ralenti

L'onglet principal.

1. **Ouvrir le réglage** : connexion au calculateur avec le code d'accès,
   lecture de la consigne d'origine et sauvegarde dans `sauvegardes/`.
2. **+ 10 / − 10** : un palier à la fois, entre l'origine et l'origine
   + 150 tr/min. Chaque écriture est relue.
3. **Revenir à l'origine** remet la valeur sauvegardée.

Les quatre garde-fous sont vérifiés en direct (pastille verte ou rouge) ; tant
qu'un seul manque, les boutons d'écriture restent grisés. La régularité de
marche (bloc 013) montre l'écart de débit par cylindre : un injecteur pompe
déréglé donne les mêmes vibrations qu'un ralenti trop bas, à vérifier avant de
monter la consigne.

![Ralenti](assets/2-ralenti.png)

#### Blocs de mesure

Blocs 001 (base), 003 (EGR et débit d'air), 011 (suralimentation) et 013
(régularité), décodés et rafraîchis en continu.

![Blocs de mesure](assets/3-blocs.png)

#### Défauts

Codes OBD génériques (mode 03) et codes constructeur du calculateur moteur,
avec effacement. Sur le boîtier réel, seuls les défauts OBD peuvent être
effacés.

![Défauts](assets/4-defauts.png)

#### Identification

Boîtier (`ATZ`, et pour un OBDLink le matériel `STDI` et la puce `STI`),
protocole détecté (`ATDPN`), tension à la prise, puis référence,
logiciel et codage du calculateur.

![Identification](assets/5-identification.png)

#### Journal

Événements de la séance, enregistrement des mesures et export CSV dans
`journaux/` (instant, régime, consigne, liquide, vitesse, tension, vibrations),
pour comparer les paliers à tête reposée.

![Journal](assets/6-journal.png)

Les captures se régénèrent avec `make captures` (rendu GPU hors écran).

## Avec le vrai boîtier (OBDMONSTER MS-327, commutateur sur HS-CAN)

```bash
./bin/max-vag -port /dev/ttyUSB0 -scan   # premier contact : réponses brutes, lecture seule
./bin/max-vag -port /dev/ttyUSB0         # fenêtre, en lecture seule
```

Le débit est détecté automatiquement (38 400, 115 200, 9 600… bauds) ; `-debit`
le force. Si le port est refusé, ajouter son utilisateur au groupe `dialout`
(`sudo usermod -aG dialout $USER`, puis se reconnecter).

Sur le boîtier réel, **le réglage du ralenti et l'effacement des défauts
constructeur sont bloqués** : les codes de service,
le canal d'adaptation et le calcul de la clé du simulateur sont provisoires et ne
doivent pas être envoyés au vrai calculateur avant d'avoir été validés.

## Le boîtier simulé sur un port série virtuel

`max-vag-simu` expose le boîtier simulé sur un pseudo-terminal (Linux) pour
tester le vrai chemin série sans matériel :

```bash
./bin/max-vag-simu -liquide 85 &                      # MS-327, crée /tmp/max-vag-elm
./bin/max-vag-simu -boitier obdlink-ex -liquide 85 &  # ou l'OBDLink EX
./bin/max-vag -port /tmp/max-vag-elm                  # se connecte comme à un vrai boîtier
./bin/max-vag -port /tmp/max-vag-elm -scan            # STDI → OBDLink EX r1.1
```

Dans VS Code, les configurations composées « Simulateur sur port série +
application » et « OBDLink EX simulé sur port série + application » lancent
les deux.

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
`/dev/rfcomm0`, utilisable lui aussi avec `-port`.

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
internal/simu       boîtiers MS-327 et OBDLink EX + moteur 1.9 TDI + calculateur simulés
internal/elm        pilotage du boîtier (commandes AT, réponses hexadécimales)
internal/obd        OBD générique : régime, température, vitesse, défauts
internal/kwp        diagnostic constructeur : session, accès, blocs, adaptation
internal/garde      conditions à réunir avant toute écriture
internal/ralenti    plan par paliers, sauvegarde, écriture et relecture
internal/session    toutes les fonctions du T5 derrière une API, lecture seule comprise
internal/journal    enregistrement des mesures et export CSV
internal/gui        fenêtre Gio : contrôleur testable sans écran, onglets, graphique
assets              captures d'écran du README (make captures)
```

Les identifiants de blocs, leurs encodages, l'identification, la lecture des
défauts constructeur, le canal du ralenti (01) et le calcul de la clé d'accès
sont propres au simulateur. Ils devront être vérifiés sur l'EDC16 réel
avant de brancher un vrai boîtier.

## Développement

```bash
make check   # formatage, analyse statique et tests
make lint    # golangci-lint (dans un conteneur, sans cgo)
make captures # captures d'écran du README dans assets/
make vuln    # vulnérabilités des dépendances
```

Les branches suivent git flow : `develop` pour le travail courant, `main` pour
les versions publiées.
