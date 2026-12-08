# API HTTP (v1)

Base : `/api`. Réponses JSON, UTF-8, compressées (gzip). Heures en **heure locale de Paris** (`HH:MM`), dates `YYYY-MM-DD`. Lecture seule, sans authentification.

Erreurs : statut HTTP 4xx/5xx + `{"error": "message"}`.

Cache : les réponses portant uniquement sur des jours passés sont envoyées avec `Cache-Control: public, max-age=3600` et un `ETag`.

## Paramètres communs

| Paramètre | Défaut | Description |
|---|---|---|
| `from`, `to` | 12 derniers mois | Période (incluse) |
| `days` | `1-5` | Jours de semaine, ISO (1 = lundi) : `1-5`, `6,7`, `1,3,5` |
| `slot` | `15` | Taille du créneau en minutes : `15`, `30` ou `60` |
| `min` | `1` | Nombre minimal de vélos (ou de places) |
| `type` | `any` | `any` ou `electric` (mode vélos uniquement) |
| `source` | `all` | `all`, `live` (collecte minute uniquement) ou `archive` |

## `GET /api/stations`

Liste des stations avec leur dernier état connu.

```json
{
  "updated_at": "2026-12-08T20:23:11+01:00",
  "stations": [
    {
      "id": "158", "name": "URSS - MARAN", "lat": 43.580915, "lon": 1.449198,
      "capacity": 20, "bonus": false,
      "live": { "mech": 3, "elec": 1, "docks": 15, "disabled": 1,
                "renting": true, "returning": true, "connected": true }
    }
  ]
}
```

## `GET /api/availability`

Disponibilité par créneau pour un groupe de stations.

Paramètres : `stations` (ids séparés par des virgules, 1 à 10), `mode` = `bikes` | `docks`, `start`/`end` (plage horaire, défaut `00:00`–`24:00`) + paramètres communs.

```json
{
  "query": { "stations": ["158","159"], "mode": "bikes", "min": 1, "type": "any",
             "days": "1-5", "from": "2025-12-01", "to": "2026-11-30", "slot": 15 },
  "days_used": 248,
  "resolution_s": [60, 900],
  "slots": [
    { "start": "08:00", "group_ok": 0.959,
      "stations": { "158": 0.826, "159": 0.859 },
      "coverage": 0.97 }
  ]
}
```

`group_ok` = part du temps où **au moins une** station du groupe est OK (voir définitions dans [DATA.md](DATA.md#3-définitions-statistiques)).

## `GET /api/trip`

Risque d'un trajet départ → arrivée.

| Paramètre | Description |
|---|---|
| `dep` | ids des stations de départ (1 à 10) |
| `arr` | ids des stations d'arrivée (1 à 10) |
| `depart` | plage de départ, ex. `07:00-09:00` |
| `ride` | durée du trajet en minutes (1–120) |
| + paramètres communs | `min` s'applique aux vélos au départ ; à l'arrivée, au moins 1 place |

```json
{
  "query": { "dep": ["158","159"], "arr": ["387","276"], "depart": "07:00-09:00", "ride": 20 },
  "days_used": 248,
  "slots": [
    { "start": "07:00",
      "bike_ok": 0.998, "dock_ok": 1.0, "trip_ok": 0.998,
      "dep_stations": { "158": 0.972, "159": 0.984 },
      "arr_stations": { "387": 0.981, "276": 0.998 } }
  ]
}
```

## `GET /api/stations/{id}/heatmap`

Disponibilité jour de semaine × créneau pour une station. Paramètres : `mode`, `min`, `type`, `from`, `to`, `slot`.

```json
{ "station": "387", "mode": "bikes", "slot": 30,
  "rows": [ { "weekday": 1, "values": [0.98, 0.97, "..."] } ] }
```

## `GET /api/stations/{id}/monthly`

Tendance mensuelle sur une plage horaire. Paramètres : `mode`, `start`, `end`, `days`, `min`, `type`.

```json
{ "station": "387", "months": [ { "month": "2026-11", "ok": 0.64, "coverage": 0.93 } ] }
```

## `GET /healthz`

Hors `/api`. `200` si le dernier relevé réussi date de moins de 5 min, sinon `503`.

```json
{ "status": "ok", "last_success": "2026-12-08T20:23:11+01:00", "age_s": 34 }
```

## Évolution

Toute modification incompatible passe par `/api/v2`. Le front et une éventuelle application mobile n'utilisent que cette API.
