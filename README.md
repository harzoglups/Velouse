# Velouse

**Quelles sont mes chances de trouver un vélo — ou une place — à ma station VélôToulouse ?**

Velouse collecte en continu l'état des stations VélôToulouse (vélos mécaniques, électriques, places libres) et en tire des statistiques de disponibilité par station, tranche horaire, jour de la semaine et mois.

Exemple de question à laquelle le site répond :

> « J'arrive à la gare Saint-Agne entre 7 h et 9 h, je repars du travail entre 16 h et 20 h. Sur les stations URSS – Maran ou Saint-Agne Gare au départ, Coriolis – Dupouy ou Marin – Reboul à l'arrivée, quel risque ai-je de ne pas trouver de vélo ou de place ? »

**Site : <https://velouse.cussou.com>**

Projet gratuit, open-source, sans publicité, sans compte ni cookie.

## Fonctionnalités

- **Mon trajet** : une ou plusieurs stations de départ et d'arrivée, ou un lieu (gare, rue, université…) dont les stations les plus proches sont proposées ; plages horaires aller et retour
- Probabilité de trouver un vélo au départ (au moins *N* vélos, ou un vélo électrique) et une place à l'arrivée *durée du trajet* plus tard, par créneau de 15 min, jour de la semaine et période
- Durée du trajet estimée automatiquement (itinéraires vélo OpenStreetMap), réglable à la main
- Page par station : heatmap jour × heure et évolution mois par mois
- Carte de toutes les stations avec leur état en direct, recherche de stations et de lieux
- Application installable sur téléphone (PWA)
- Mesure d'audience anonyme, sans cookie ni adresse IP conservée

Les données : l'état de toutes les stations est relevé **chaque minute** depuis décembre 2026 ; l'historique antérieur (depuis août 2023, relevés toutes les 12 à 16 min) vient de l'archive publique de Max Halford.

Prochaines étapes : voir [docs/ROADMAP.md](docs/ROADMAP.md).

## Sources des données et licences

| Source | Usage | Licence |
|---|---|---|
| Flux GBFS VélôToulouse (JCDecaux / Cyclocity) | Collecte temps réel, chaque minute | [Licence Ouverte](https://developer.jcdecaux.com/files/Open-Licence-fr.pdf) |
| [Toulouse Métropole – open data](https://toulouse-metropole.opendatasoft.com/explore/dataset/velotoulouse-vls-gbfs/) | Référence du jeu de données | [ODbL](https://opendatacommons.org/licenses/odbl/) |
| [bike-sharing-history](https://github.com/MaxHalford/bike-sharing-history) (Max Halford) | Historique 2023 → aujourd'hui (pas 10–15 min) | MIT |

Les données dérivées publiées par Velouse sont diffusées sous **ODbL**. Le code est sous licence **MIT** (voir [LICENSE](LICENSE)).

Citation de l'archive historique : *Halford, M. — bike-sharing-history, <https://github.com/MaxHalford/bike-sharing-history>*.

Velouse n'est ni affilié à, ni soutenu par, Tisséo, Toulouse Métropole ou JCDecaux.

## Stack

- **Backend** : Go (binaire unique : collecteur + API + fichiers statiques)
- **Stockage** : SQLite + archive brute JSONL compressée (zstd)
- **Front** : SvelteKit 3 / Svelte 5 (SPA embarquée dans le binaire), TypeScript, Tailwind v4, MapLibre GL + PMTiles auto-hébergé
- **Déploiement** : Docker Compose derrière un reverse proxy

Détails : [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Démarrage local

```bash
# Prérequis : Go >= 1.26 (Node 24 pour le front)

# Collecteur (écrit dans ./data)
go run ./cmd/velouse collect --data ./data

# API + site sur http://localhost:8080
go run ./cmd/velouse serve --data ./data

# Front en mode dev (Node 24) : proxy /api et /tiles vers le serve local
cd web && npm install && npm run dev

# Tests
go test ./... && (cd web && npm run check)
```

Le binaire embarque le site compilé (`cd web && npm run build`) ; sans compilation, une page d'attente est servie. Les tuiles de la carte se téléchargent avec `scripts/fetch-map-assets.sh` (voir [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md)).

## Documentation

| Document | Contenu |
|---|---|
| [AGENTS.md](AGENTS.md) | Règles de travail (humains et agents IA) |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | Couches, composants, flux, choix techniques |
| [docs/DATA.md](docs/DATA.md) | Sources, modèle de données, définitions statistiques, pièges connus |
| [docs/API.md](docs/API.md) | Contrat de l'API HTTP |
| [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) | Déploiement, sauvegardes, supervision |
| [docs/ROADMAP.md](docs/ROADMAP.md) | Phases et avancement |
| [docs/DECISIONS.md](docs/DECISIONS.md) | Journal des décisions |
