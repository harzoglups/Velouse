# API HTTP (v1)

Base : `/api`. Réponses JSON UTF-8. Heures en **heure locale de Paris** (`HH:MM`, `24:00` accepté en fin de plage), dates `YYYY-MM-DD`. Lecture seule, sans authentification.

- Erreurs : `400` pour un paramètre invalide, `500` sinon, corps `{"error": "message"}`.
- Les statistiques ne portent que sur des **journées complètes passées** (compactées chaque nuit) : réponses en cache mémoire 30 min et `Cache-Control: public, max-age=600`. En-tête `X-Cache: hit|miss`.
- Le nombre de calculs simultanés est limité au nombre de cœurs ; les autres requêtes attendent.
- Un **ratio** est un nombre entre 0 et 1 (4 décimales), ou `null` si aucune minute valide n'a été observée.

## Paramètres communs (statistiques)

| Paramètre | Défaut | Description |
|---|---|---|
| `from`, `to` | 12 derniers mois jusqu'à hier | Période (incluse) |
| `days` | `1-5` (`all` pour la heatmap) | Jours ISO (1 = lundi) : `1-5`, `6-7`, `1,3,5`, `all` |
| `slot` | `15` | Taille du créneau en minutes : `5`, `15`, `30` ou `60` |
| `min` | `1` | Nombre minimal de vélos (ou de places en mode `docks`), 1–50 |
| `type` | `any` | `any` ou `electric` (vélos uniquement ; indéfini sur les données d'archive) |
| `source` | `all` | `all`, `live` (collecte minute) ou `archive` (historique MaxHalford). Avec `all`, la collecte est préférée à l'archive pour un même jour |

Bloc `meta` commun : `days_used` (jours ayant au moins une minute valide) et `resolution_s` (résolutions des sources utilisées, en secondes : 60 pour la collecte, ~720–960 pour l'archive).

Définitions précises (minute valide, groupe, couverture) : [DATA.md §3](DATA.md#3-définitions-statistiques).

## `GET /api/stations`

Stations et dernier état connu (`live` vaut `null` si la station n'est pas installée ou jamais vue).

```json
{
  "updated_at": "2026-12-08T20:55:08Z",
  "stations": [
    { "id": "158", "name": "URSS - MARAN", "address": "…", "lat": 43.580915, "lon": 1.449198,
      "capacity": 20, "bonus": false,
      "live": { "mech": 3, "elec": 1, "docks": 15, "disabled": 1,
                "renting": true, "returning": true, "connected": true } }
  ]
}
```

## `GET /api/availability`

Disponibilité par créneau d'un groupe de stations.

| Paramètre | Description |
|---|---|
| `stations` | ids séparés par des virgules (1 à 10) |
| `mode` | `bikes` (défaut) ou `docks` |
| `range` | plage horaire, défaut `00:00-24:00` |

```json
{
  "query": { "from": "2024-10-01", "to": "2026-11-30", "days": "1-5", "min": 1, "type": "any",
             "slot": 30, "mode": "bikes", "range": "07:00-09:00" },
  "stations": ["158", "159"],
  "meta": { "days_used": 305, "resolution_s": [720, 900, 960] },
  "slots": [
    { "start": "08:30", "group_ok": 0.91, "stations": { "158": 0.735, "159": 0.81 }, "coverage": 0.97 }
  ]
}
```

`group_ok` : part du temps où **au moins une** station du groupe offre ce qui est demandé.

## `GET /api/trip`

Risque d'un trajet : vélo au départ à *t*, place à l'arrivée à *t + ride*.

| Paramètre | Description |
|---|---|
| `dep`, `arr` | ids des stations de départ / d'arrivée (1 à 10 chacun) |
| `depart` | plage de départ, défaut `07:00-09:00` |
| `ride` | durée du trajet en minutes, 0–120, défaut 20 |
| `min` | vélos requis au départ ; à l'arrivée, 1 place suffit |

```json
{
  "query": { "…": "…", "range": "07:00-09:00" },
  "dep": ["158", "159"], "arr": ["387", "276"], "ride": 20,
  "meta": { "days_used": 305, "resolution_s": [720, 900] },
  "slots": [
    { "start": "07:00", "bike_ok": 0.998, "dock_ok": 1, "trip_ok": 0.998,
      "dep_stations": { "158": 0.975, "159": 0.984 },
      "arr_stations": { "387": 0.98, "276": 0.998 }, "coverage": 0.99 }
  ]
}
```

## `GET /api/stations/{id}/heatmap`

Disponibilité jour de semaine × créneau pour une station. Paramètres : `mode`, `min`, `type`, `from`, `to`, `source`, `slot` (`15`, `30`, `60` ; défaut 60). Le filtre `days` est ignoré.

```json
{ "station": "387", "meta": { "…": "…" },
  "rows": [ { "weekday": 1, "values": [0.98, 0.97, null, "…"] } ] }
```

## `GET /api/stations/{id}/monthly`

Tendance mensuelle sur une plage horaire. Paramètres : `mode`, `range` (défaut `07:00-09:00`), `days`, `min`, `type`, `source`, `from` (défaut `2023-08-01`), `to`.

```json
{ "station": "387", "meta": { "…": "…" },
  "months": [ { "month": "2026-11", "ok": 0.64, "coverage": 0.93 } ] }
```

## `GET /api/places`

Recherche de lieux (gares et arrêts, rues, quartiers, points d'intérêt) au fil de la frappe. Paramètres : `q` (texte, 80 caractères max), `limit` (1–20, défaut 8). Disponible si `data/tiles/places.json` existe. `Cache-Control: public, max-age=86400`.

```json
{ "places": [ { "name": "Toulouse-Saint-Agne", "kind": "transit", "category": "Gare, métro, tram",
                "lat": 43.57963, "lon": 1.45031 } ] }
```

La recherche de stations se fait côté client sur `/api/stations`.

## `GET /api/ride`

Durée estimée d'un trajet à vélo. Paramètres : `dep`, `arr` (ids, 1 à 10 chacun). Moyenne des durées station → station de toutes les paires (matrice OSRM, `source: "routes"`) + 1 min de prise/dépose ; si une paire manque, estimation à vol d'oiseau × 1,3 à 15 km/h (`source: "estimate"`). `Cache-Control: public, max-age=300` (la matrice hebdomadaire peut remplacer une estimation à tout moment).

```json
{ "minutes": 27, "source": "routes" }
{ "minutes": 30, "source": "estimate", "distance_km": 7.3 }
```

## `POST /api/hit`

Mesure d'audience anonyme (D27), envoyée par la page avec `sendBeacon`. Corps JSON : page vue `{"k":"pv","p":"/carte","entry":true,"r":"<referrer>","w":390,"s":false}` ou événement `{"k":"ev","e":"trip|station|place|map","d":{…}}`. Toujours `204`, rien n'est renvoyé. Ignoré si `DNT: 1`, `Sec-GPC: 1` ou robot ; toute valeur hors liste autorisée est ignorée.

## `GET /admin/api/stats` (authentifié)

Statistiques agrégées des `days` derniers jours (1–730, défaut 30) et de la période précédente : séries par jour, totaux, classements (pages, origines, appareils, navigateurs, systèmes, écrans, heures, trajets, stations, lieux, options), métriques de l'API (appels, erreurs, médiane et 95e centile, cache) et état du système. Authentification HTTP Basic, `Cache-Control: no-store`.

## `GET /sitemap.xml`, `GET /robots.txt`
Générés par le serveur avec l'origine de la requête (`X-Forwarded-Proto` derrière le reverse proxy). Le sitemap liste l'accueil, la carte, la page « À propos » et toutes les stations ; `robots.txt` exclut `/admin` et `/tiles/` ; `/api/` reste ouvert car Google exécute les pages, qui en ont besoin pour afficher leur contenu.

Les pages du site (`/`, `/carte`, `/a-propos`, `/station/{id}`) reçoivent leur titre, description, URL canonique, Open Graph et un court texte sans JavaScript ; toute autre adresse répond 404 (`noindex`).

## `GET /api/collector`

État de la collecte : `last_success`, `runs_24h`, `ok_24h`, `stations`, `observations`, `since`.

## `GET /healthz`

Hors `/api`. `200` si le dernier relevé réussi date de moins de 5 min, sinon `503`.

```json
{ "status": "ok", "last_success": "2026-12-08T20:55:08Z", "age_s": 34, "version": "e4c97f8" }
```

## Évolution

Toute modification incompatible passe par `/api/v2`. Le front et une éventuelle application mobile n'utilisent que cette API.
