# Feuille de route

Légende : `[x]` fait, `[ ]` à faire.

## Phase 0 — Cadrage et documentation
- [x] Exploration de l'API GBFS (champs, fréquence réelle, taux de changement)
- [x] Évaluation de l'archive MaxHalford (couverture, qualité, licence)
- [x] Analyse de faisabilité sur un trajet réel (Saint-Agne ↔ Coriolis)
- [x] Documentation initiale (README, AGENTS, docs/*)
- [ ] Relecture par le porteur du projet, premier commit

## Phase 1 — Collecteur en production (priorité absolue)
Objectif : commencer à accumuler l'historique minute le plus tôt possible.
- [ ] Squelette Go (`cmd/velouse`, `internal/domain`, ports)
- [ ] Adapter GBFS v3 (timeouts, retries, User-Agent)
- [ ] Archive brute JSONL zstd par jour
- [ ] Adapter SQLite + migrations (`stations`, `observations`, `collector_runs`)
- [ ] Use case `collect` : boucle 60 s, diff, persistance, sync `station_information` quotidienne
- [ ] `serve` minimal : `/healthz` + page « collecte en cours »
- [ ] Dockerfile, docker-compose.yml, deploy.sh, deploy.local.conf.example
- [ ] Déploiement sur le serveur, vérification HTTPS
- [ ] Sauvegarde nocturne + copie hors serveur de `data/raw/`
- [ ] Supervision externe de `/healthz`
- [ ] Tests : diff, archive, parsing GBFS

## Phase 2 — Données et statistiques
- [ ] Format `DaySeries` + encodage/décodage (tests)
- [ ] Compaction nocturne `observations` → `station_day`
- [ ] `rebuild` depuis l'archive brute
- [ ] `import-maxhalford` (filtre qualité, normalisation des identifiants)
- [ ] Use case stats : disponibilité, trajet, heatmap, mensuel
- [ ] Tests de non-régression sur les chiffres de l'exploration
- [ ] API v1 + cache + ETag
- [ ] Performance : `/api/trip` < 100 ms à froid sur 2 ans

## Phase 3 — Site
- [ ] SvelteKit + Tailwind + shadcn-svelte, embarqué dans le binaire
- [ ] Carte MapLibre + PMTiles de l'agglomération
- [ ] Sélection multiple de stations (carte + recherche)
- [ ] Vue « Mon trajet »
- [ ] Vue station (heatmap, tendance mensuelle)
- [ ] Page Sources & licences, indicateur de précision
- [ ] PWA (manifest, service worker)
- [ ] Lighthouse mobile ≥ 90

## Phase 4 — Plus tard
- [ ] Filtres jours fériés / vacances scolaires (zone C)
- [ ] Détection des vélos probablement défectueux (vélo seul immobile)
- [ ] Analyse du rééquilibrage (camions)
- [ ] Alertes (« préviens-moi si… »)
- [ ] Export des données dérivées (ODbL)
- [ ] Application Android (Capacitor)
- [ ] Prendre contact avec Max Halford (remerciements) et Tisséo (données détaillées ?)
