# Architecture

## Vue d'ensemble

```
                 ┌──────────────────────── conteneur "collect" ────────────────────────┐
 API GBFS v3 ──► │ collect (60 s) ──► data/raw/YYYY/MM/DD.jsonl.zst   (archive brute)   │
 (JCDecaux)      │        │                                                             │
                 │        └──► SQLite: stations, observations, collector_runs           │
                 │ compact (nuit) : observations ──► station_day (séries minute)        │
                 └─────────────────────────────────────────────────────────────────────┘
                                              │ data/velouse.db (lecture seule)
 Archive MaxHalford ──► import-maxhalford ──► station_day (source=archive)
                                              │
                 ┌──────────────────────── conteneur "serve" ──────────────────────────┐
 Navigateur ◄──► │ HTTP : /api/* (stats + cache)  |  site statique embarqué  |  PMTiles│
                 └─────────────────────────────────────────────────────────────────────┘
                          ▲ reverse proxy (TLS) du serveur
```

Un **seul binaire Go** (`velouse`) avec des sous-commandes, déployé dans **deux conteneurs** de la même image :

| Sous-commande | Rôle | Conteneur |
|---|---|---|
| `collect` | Interroge le GBFS chaque minute, archive le brut, enregistre les changements, compacte chaque nuit | `collect` (écrivain principal ; les commandes ponctuelles écrivent par courtes transactions) |
| `serve` | API HTTP, site statique, tuiles de carte | `serve` (lecture seule) |
| `import-maxhalford` | Importe l'historique Parquet en `station_day` | ponctuel |
| `compact` | Compacte immédiatement les journées complètes (normalement fait chaque nuit par `collect`) | ponctuel |
| `rebuild` | Reconstruit les séries « live » et les stations depuis `data/raw/` | ponctuel |
| `backup` | Copie cohérente de la base (`VACUUM INTO`) | ponctuel |

Séparer `collect` et `serve` garantit qu'un redéploiement ou un plantage de l'API n'interrompt jamais la collecte.

## Couches (Clean Architecture)

```
cmd/velouse/             # main : parse les sous-commandes, câble les dépendances (composition root)
internal/
  domain/                # PUR : Station, Status, Snapshot, Minute, DaySeries, BuildDay
  usecase/
    collect/             # poll → archive brute → diff avec le dernier état → persistance
    compact/             # observations d'une journée → DaySeries par station
    stats/               # calculs de disponibilité et de trajet (fonctions pures)
    importer/            # normalisation d'une source historique → DaySeries
    rebuild/             # rejoue l'archive brute → DaySeries (base reconstructible)
    search/              # index de lieux en mémoire, recherche au fil de la frappe
    ride/                # durée de trajet : matrice station → station + repli à vol d'oiseau
    analytics/           # mesure d'audience anonyme : compteurs par jour, empreinte quotidienne
  adapter/
    gbfs/                # client HTTP GBFS v3 (timeouts, retries)
    sqlite/              # dépôts (repositories) + migrations SQL embarquées
    rawarchive/          # écriture/lecture JSONL zstd par jour
    maxhalford/          # lecture Parquet, normalisation des colonnes et identifiants
    placesfile/          # lecture de data/tiles/places.json
    osrm/                # client du service `table` d'OSRM
    ridefile/            # matrice JSON, rechargée à chaud
  httpapi/               # handlers, DTO JSON, cache, healthz, site (SPA, pages complétées pour le référencement), sitemap, robots.txt et /tiles/
  webui/                 # go:embed du site compilé (dist/ généré par `npm run build`)
web/                     # SvelteKit 3 / Svelte 5 (SPA) : routes /, /carte, /station/{id}, /a-propos ;
                         # #lib/api.ts (client typé), state.svelte.ts (trajet ↔ URL + localStorage),
                         # components/ (StationPicker, StationMap, TripResult, Heatmap, TimeRange)
scripts/                 # fetch-map-assets.sh, pull-backup.sh, install-backup-agent.sh
tools/placesindex/       # module Go séparé : extrait l'index des lieux des tuiles (places.json)
Dockerfile               # image `scratch` + binaire cross-compilé par deploy.sh
docker-compose.yml       # services collect + serve (aucune valeur privée)
deploy.sh                # déploiement (lit deploy.local.conf, non versionné)
```

Règles de dépendance :
- `domain` n'importe rien du projet ni de bibliothèque externe.
- `usecase` dépend de `domain` et déclare ses **ports** (interfaces) : `StationSource`, `ObservationStore`, `RawArchive`, `SeriesStore`, `Clock`.
- `adapter` et `httpapi` implémentent / consomment ces ports ; seul `cmd/velouse` connaît toutes les implémentations.

## Le cœur : la série minute par jour (`DaySeries`)

Pour chaque station et chaque jour (heure de Paris), un tableau de **1 440 minutes** contenant : vélos mécaniques, vélos électriques, places libres, vélos hors service, drapeaux (en service, location possible, retour possible, connectée, inconnu).

Pourquoi ce format :
- **Tout filtre se calcule à la volée** : « au moins *N* vélos », « électrique uniquement », « au moins une des stations A ou B », décalage de durée de trajet… sans pré-agrégat figé à recalculer.
- **Compact** : 7,2 Ko par station-jour en clair, environ 1–2 Ko compressé → quelques centaines de Mo par an pour tout le réseau.
- **Rapide** : une requête « 4 stations sur 2 ans » lit environ 3 000 séries (quelques Mo), calculées en quelques dizaines de ms ; les séries décodées et les réponses sont mises en cache (le passé est immuable).
- **Sources hétérogènes unifiées** : la collecte minute et l'archive à 10–15 min produisent le même type ; seule la `resolution` diffère (affichée comme indicateur de précision).

Détail du format et des définitions statistiques : [DATA.md](DATA.md).

## Choix techniques

| Sujet | Choix | Raison principale |
|---|---|---|
| Langage backend | Go | Typé, performant, binaire unique, faible empreinte mémoire, simple à relire |
| Base | SQLite (WAL) | Zéro administration, un seul écrivain, sauvegarde = un fichier |
| Archive brute | JSONL + zstd, un fichier par jour | Source de vérité ; base reconstructible à tout moment |
| Front | SvelteKit statique + TypeScript + Tailwind + shadcn-svelte | Bundles légers, composants accessibles prêts à l'emploi |
| Carte | MapLibre GL + PMTiles auto-hébergé | Pas de dépendance à un serveur de tuiles tiers |
| Graphiques | Composants SVG maison | Besoin simple (heatmaps, courbes), pas de bibliothèque lourde |
| Mobile | PWA, puis Capacitor si besoin | Même code front ; l'API JSON sert aussi une app native |

Justifications détaillées et historique : [DECISIONS.md](DECISIONS.md).

## Robustesse

- **Collecte** : timeout court, retries avec backoff, chaque passage enregistré dans `collector_runs` ; un échec n'interrompt jamais la boucle.
- **Écriture brute d'abord** : le JSON reçu est archivé avant tout traitement ; une erreur de parsing ou de base ne fait pas perdre la donnée.
- **Supervision** : `GET /healthz` renvoie une erreur si le dernier relevé réussi date de plus de 5 min (utilisable par un service de supervision externe).
- **Sauvegardes** : `VACUUM INTO` nocturne de la base + copie de `data/raw/` hors du serveur.
- **Reconstruction** : `velouse rebuild` régénère toute la base depuis l'archive brute.
