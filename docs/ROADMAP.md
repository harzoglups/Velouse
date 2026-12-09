# Feuille de route

Légende : `[x]` fait, `[ ]` à faire.

## Phase 0 — Cadrage et documentation
- [x] Exploration de l'API GBFS (champs, fréquence réelle, taux de changement)
- [x] Évaluation de l'archive MaxHalford (couverture, qualité, licence)
- [x] Analyse de faisabilité sur un trajet réel (Saint-Agne ↔ Coriolis)
- [x] Documentation initiale (README, AGENTS, docs/*)
- [x] Relecture par le porteur du projet, premier commit

## Phase 1 — Collecteur en production (priorité absolue)
Objectif : commencer à accumuler l'historique minute le plus tôt possible.
- [x] Squelette Go (`cmd/velouse`, `internal/domain`, ports)
- [x] Adapter GBFS v3 (timeouts, retries, User-Agent)
- [x] Archive brute JSONL zstd par jour
- [x] Adapter SQLite + migrations (`stations`, `observations`, `collector_runs`)
- [x] Use case `collect` : boucle 60 s, diff, persistance, sync `station_information` quotidienne
- [x] `serve` minimal : `/healthz` + page « collecte en cours »
- [x] Dockerfile, docker-compose.yml, deploy.sh, deploy.local.conf.example
- [x] Déploiement sur le serveur, vérification HTTPS
- [x] Sauvegarde nocturne de la base (`VACUUM INTO`, 7 conservées)
- [x] Copie hors serveur de `data/raw/` (voir « Exploitation »)
- [ ] Supervision externe de `/healthz` (voir « Exploitation »)
- [x] Tests : diff, archive, parsing GBFS, store, healthz

## Exploitation — sauvegarde et supervision

Principe : une alerte ou une sauvegarde doit vivre **hors** de ce qu'elle protège. Un cron sur le serveur ne peut pas signaler la panne du serveur lui-même, et une copie sur le même disque ne protège pas d'une panne de disque.

Enjeux, pour rester proportionné :
- Quelques heures sans collecte = des minutes « inconnues » dans les statistiques, pas une catastrophe. Le vrai risque est de ne **pas s'en apercevoir** pendant des semaines.
- `data/raw/` est la source de vérité (~250 Mo/an). Sa perte ferait retomber sur l'historique MaxHalford, plus grossier.

### Supervision
- [ ] *(reporté, à faire)* Moniteur HTTP externe gratuit (ex. UptimeRobot) sur `https://<APP_HOST>/healthz`, toutes les 5 min, alerte par email. Couvre : collecteur bloqué ou planté, serveur éteint, réseau, reverse proxy, certificat expiré.
- [ ] (Optionnel) Alerte « disque presque plein » sur le serveur.

### Sauvegarde hors serveur
- [x] Copie de `data/raw/` et `data/backups/` tirée depuis un poste personnel (`scripts/pull-backup.sh`, agent launchd toutes les 6 h) : simple, rattrape son retard dès que le poste est allumé.
- [ ] Plus tard, si besoin : sauvegarde chiffrée et dédupliquée depuis le serveur (restic vers un stockage objet), indépendante du poste personnel.
- [ ] Tester une restauration : `rebuild` de la base depuis la copie de `data/raw/` (phase 2).

## Phase 2 — Données et statistiques
- [x] Format `DaySeries` + encodage/décodage (tests)
- [x] Compaction nocturne `observations` → `station_day`
- [x] `rebuild` depuis l'archive brute
- [x] `import-maxhalford` (filtre qualité, normalisation des identifiants)
- [x] Import sur le serveur : 31 mois retenus (août 2023 → novembre 2026), 8 écartés (pas trop espacé), 3 absents ; base 80 Mo
- [x] Use case stats : disponibilité, trajet, heatmap, mensuel
- [x] Vérification sur les chiffres de l'exploration (écarts de 1 à 5 points, dus à la pondération par minute)
- [x] API v1 + cache (ETag non nécessaire : `Cache-Control` suffit)
- [x] Performance : `/api/trip` < 100 ms à froid sur 2 ans (mesuré 32 ms)

## Phase 3 — Site
- [x] SvelteKit 3 + Tailwind v4 (composants maison, cf. D20), embarqué dans le binaire
- [x] Carte MapLibre + PMTiles de l'agglomération (auto-hébergée, chargée à la demande)
- [x] Sélection multiple de stations (carte + recherche sans accents)
- [x] Vue « Mon trajet » (aller + retour, URL partageable, mémorisé localement)
- [x] Vue station (état en direct, heatmap, tendance mensuelle)
- [x] Page À propos (méthode, sources, licences), indicateur de précision
- [x] PWA (manifest, icônes, service worker)
- [x] Lighthouse mobile en production : performance 92–94, accessibilité 100, bonnes pratiques 100, SEO 100
- [x] Compression gzip dans le serveur Go (le reverse proxy ne compresse pas) ; jamais sur les tuiles ni les requêtes Range

- [x] Recherche sur la carte : stations et lieux (gares, rues, POI) au fil de la frappe, stations les plus proches d'un lieu
- [x] Recherche de lieux dans les sélecteurs de « Mon trajet » : choisir un lieu ajoute la station la plus proche ; choisir un lieu ou une station (recherche ou carte) propose les voisines (≤ 600 m, sinon les 2 plus proches) en secours
- [x] Période analysée au choix (tout, 12, 6, 3 mois, dernier mois, dernière semaine) avec avertissement sous 15 jours analysés
- [x] Durée de trajet estimée automatiquement (matrice OSRM vélo hebdomadaire, repli à vol d'oiseau), réglable à la main
- [x] Référencement : titre, description, canonique, Open Graph et texte par page rendus par le serveur, JSON-LD, sitemap, robots.txt, vraies 404 (page « Station introuvable » côté site)
- [x] Mobile : formulaire puis résultats (ordre fixe), bouton flottant « Voir le résultat » avec les chiffres clés, résumé repliable pour un trajet mémorisé
- [x] Jours de la semaine dans le bloc des horaires ; réglages en cours affichés sur la ligne « Options » repliée (modifiés mis en évidence)
- [x] Accès aux pages de station depuis le trajet : carte « Vos stations en détail » sous les résultats, stations cliquables dans le détail d'un créneau, lien depuis l'accueil
- [x] Lien retour en haut des pages de station (« Mon trajet », « Carte » ou « Calculer un trajet » selon la provenance), page retrouvée telle qu'on l'a laissée
- [x] Stations techniques du flux (sans nom ni capacité) masquées partout
- [x] Page /admin : statistiques d'audience anonymes (sans cookie ni IP), d'usage, techniques et système, avec tendances et comparaisons

## Phase 4 — Plus tard
- [ ] Filtres jours fériés / vacances scolaires (zone C)
- [ ] Détection des vélos probablement défectueux (vélo seul immobile)
- [ ] Analyse du rééquilibrage (camions)
- [ ] Alertes (« préviens-moi si… »)
- [ ] Export des données dérivées (ODbL)
- [ ] Application Android (Capacitor)
- [ ] Prendre contact avec Max Halford (remerciements) et Tisséo (données détaillées ?)
