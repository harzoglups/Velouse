# Données

## 1. Sources

### 1.1 Flux GBFS VélôToulouse (source principale)

- Racine : `https://api.cyclocity.fr/contracts/toulouse/gbfs/gbfs.json` (versions 2.3 et **3.0** ; Velouse utilise la **v3**).
- Licence : Licence Ouverte (lien `license_url` de `system_information`).
- Aucune clé d'API nécessaire.

| Flux v3 | Fréquence d'usage | Contenu utile |
|---|---|---|
| `station_status.json` | **chaque minute** | `num_vehicles_available`, `vehicle_types_available` (`mechanical` / `electrical`), `num_vehicles_disabled`, `num_docks_available`, `num_docks_disabled`, `is_installed`, `is_renting`, `is_returning`, `_is_connected` |
| `station_information.json` | 1×/jour | nom (multilingue), adresse, `lat`/`lon`, `capacity`, `_is_bonus`, `_has_overflow` |
| `vehicle_types.json` | au démarrage | types `mechanical` et `electrical` (autonomie annoncée 40 km) |
| `system_information.json` | au démarrage | fuseau `Europe/Paris`, licence |

Mesures faites lors de l'exploration (décembre 2026) :
- 466 stations, ~8 100 bornes ; `station_status` ≈ 143 Ko (≈ 6 Ko gzip).
- `last_updated` avance de **60 s** à chaque minute : le flux est réellement rafraîchi chaque minute (le `ttl` annoncé est de 5 s).
- En soirée, ~**70 stations changent par minute** (≈ 15 %).
- Un échantillonnage à 5 min rate des événements : sur 15 min, 222 variations intermédiaires et 4 passages à 0 vélo invisibles. ⇒ **collecte à 1 min**.

**Ce que le flux ne contient pas** : aucune donnée par vélo (identifiant, note, batterie), aucun trajet, aucune donnée personnelle. `vehicle_status` n'existe pas (404).

### 1.2 Archive historique MaxHalford (amorçage)

- Projet : <https://github.com/MaxHalford/bike-sharing-history> — licence MIT (déclarée dans `CITATION.cff`), citation demandée.
- Fichiers Parquet mensuels publics :
  `https://storage.googleapis.com/bike-sharing-history/stations-v3/toulouse/jcdecaux/<YYYY>/<Mon>.parquet` (`Mon` = `Jan`, `Feb`, …), ~2–16 Mo/mois.
- Couverture Toulouse : **août 2023 → aujourd'hui**, absente de mai à juillet 2024.
- Source : ancienne API JCDecaux ⇒ **ni distinction mécanique/électrique, ni vélos hors service**.

Colonnes utiles : `station_id`, `name`, `latitude`, `longitude`, `capacity`, `num_bikes_available`, `num_docks_available`, `status`, `scraped_at_utc`, `committed_at_utc`, `source_feature_json`.

**Pièges connus** :
| Piège | Traitement |
|---|---|
| Horodatage dans `scraped_at_utc` (récent) **ou** `committed_at_utc` (ancien) | `coalesce(scraped_at_utc, committed_at_utc)` ; la colonne peut être absente du fichier |
| `station_id` nul sur les mois anciens | dériver l'identifiant du préfixe du nom : `"00158 - URSS - MARAN"` → `158` |
| Noms de station qui varient légèrement selon les mois | se fier à l'identifiant, pas au nom |
| Qualité très variable selon le mois (pas médian de 12 min à 90 min) | écarter les mois dont le **pas médian > 20 min** (ex. 2026-02 → 2026-07) ; dans les mois retenus, minutes au-delà d'un trou de 30 min = inconnues |

## 2. Modèle de stockage

### 2.1 Archive brute (source de vérité)

`data/raw/YYYY/MM/DD.jsonl.zst` (jour local) : une ligne JSON par réponse reçue, `{"kind": "station_status" | "station_information", "fetched_at": "<UTC>", "payload": <JSON tel que reçu>}` (`payload_text` si la réponse n'était pas du JSON valide). Un seul flux zstd par jour, vidé après chaque ligne ; après un redémarrage, un nouveau flux est concaténé ; une fin tronquée (crash) est ignorée à la lecture. Écrite **avant** tout traitement. Volume estimé : 1–3 Go/an.

### 2.2 Base SQLite (`data/velouse.db`, mode WAL)

| Table | Contenu | Rétention |
|---|---|---|
| `stations` | id, nom, lat, lon, capacité, bonus, first_seen, last_seen | permanente |
| `observations` | (station_id, ts) → mech, elec, docks, bikes_disabled, flags — **uniquement quand une valeur change** | 30 jours |
| `station_day` | (station_id, day) → source, resolution_s, series (BLOB zstd) | permanente |
| `collector_runs` | ts, ok, http_status, n_changes, durée, erreur | 90 jours |
| `schema_migrations` | version appliquée | — |

### 2.3 Format `DaySeries` (`station_day.series`)

- Jour **civil heure de Paris** (gère 23 h / 25 h aux changements d'heure : 1 380 ou 1 500 minutes ; la longueur est stockée).
- Pour chaque minute, 5 octets : `mech`, `elec`, `docks`, `disabled`, `flags`.
- `flags` : bit0 `installed`, bit1 `renting`, bit2 `returning`, bit3 `connected`, bit7 `unknown` (pas de donnée).
- Valeurs > 254 plafonnées à 254 ; `255` réservé.
- Construction depuis les observations : valeur en vigueur à chaque minute (dernière observation ≤ minute), **forward-fill limité à 30 min** sans relevé réussi, au-delà `unknown`.
- Source archive : `mech` = total vélos, `elec` = 0 et le drapeau « type inconnu » est déduit de `source = archive` ; `disabled` inconnu.

## 3. Définitions statistiques

Ces définitions sont la référence pour le code et pour les textes du site.

- **Créneau** : intervalle de 15 min (par défaut) en heure locale, ex. `08:00–08:15`.
- **Jours retenus** : jours de la période demandée qui correspondent au filtre (jours de semaine, plus tard jours fériés/vacances).
- **Minute valide** : minute non `unknown` et station `installed`.
- **Station OK (mode vélos)** : `renting` et vélos disponibles du type demandé ≥ *N* (*N* = 1 par défaut ; « tout type » = `mech + elec`).
- **Station OK (mode places)** : `returning` et `docks` ≥ *N*.
- **Groupe OK** : au moins une des stations sélectionnées est OK à la même minute.
- **Disponibilité d'un créneau** = (nombre de minutes valides OK) / (nombre de minutes valides), sur tous les jours retenus. Exprimée en %.
- **Risque** = 100 % − disponibilité.
- **Trajet** : pour un départ à la minute *t*, OK si le groupe de départ est OK (vélos) à *t* **et** le groupe d'arrivée est OK (places) à *t + durée*. Agrégé par créneau de départ.
- **Couverture** : part des minutes valides dans le créneau ; un résultat avec couverture < 50 % ou < 20 jours est signalé comme peu fiable.
- **Précision** : résolution de la source (60 s pour la collecte, ~600–900 s pour l'archive). Avec l'archive, les vidages brefs sont sous-estimés ; le site l'indique.

## 4. Volumes et ordres de grandeur

| Élément | Estimation |
|---|---|
| Relevés | 1 440/jour × 466 stations |
| `observations` (changements) | ~100 000–150 000 lignes/jour |
| `station_day` | 466 × 365 ≈ 170 000 lignes/an, ~300 Mo/an |
| Archive brute zstd | ~250 Mo/an mesuré (≈ 0,5 Ko par relevé grâce à la fenêtre zstd de 8 Mo) |
| Historique MaxHalford importé | ~3 ans, quelques centaines de Mo |

## 5. Respect des sources

- Une seule requête par minute vers `station_status`, une par jour vers `station_information`.
- `User-Agent: velouse/<version> (+https://github.com/harzoglups/velouse)` — aucune donnée personnelle.
- Attribution affichée sur le site (page Sources) et dans le README ; données dérivées publiées sous ODbL.
