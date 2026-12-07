# Journal des modifications

## 0.1.1 (2026-12-07)

### Corrections

- Port série : l'application ne plante plus quand le rafraîchissement des
  mesures interroge un boîtier qu'un changement de source vient de fermer.

## 0.1.0 (2026-12-07)

Première version : diagnostic d'un VW Transporter T5 1.9 TDI 85 ch (AXC) et
réglage du ralenti par paliers, sur un boîtier et un véhicule simulés.

### Interface graphique (Gio)

- Six onglets : tableau de bord, ralenti, blocs de mesure, défauts,
  identification, journal.
- Réglage du ralenti par paliers de 10 tr/min, de l'origine à l'origine
  + 150 tr/min, avec sauvegarde de la valeur d'origine, relecture après chaque
  écriture et retour à l'origine.
- Garde-fous vérifiés en direct avant toute écriture : véhicule à l'arrêt,
  tension ≥ 12,2 V, moteur chaud, valeur d'origine sauvegardée.
- Courbe du régime et de la consigne, régularité par cylindre (bloc 013).
- Enregistrement des mesures et export CSV.
- Liste déroulante de choix du boîtier : simulateurs ou ports série détectés,
  changement à chaud.

### Boîtiers

- Simulateurs du MS-327 (clone ELM327 v1.5) et de l'OBDLink EX (puce STN2230,
  commandes ST).
- Port série réel avec détection du débit ; `-scan` pour le premier contact.
- `max-vag-simu` expose le boîtier simulé sur un port série virtuel.
- Sur un vrai boîtier, l'application est en lecture seule : les échanges
  constructeur ne sont pas encore validés sur le calculateur réel.
