# Déploiement

Ce document est **générique** : il ne contient aucune information sur le serveur réel. Les valeurs privées sont dans `deploy.local.conf` et `docs/OPS.local.md` (non versionnés), et dans le `.env` présent sur le serveur.

## Prérequis sur le serveur

- Docker (testé avec 19.03) et docker-compose (compatible avec docker-compose **1.17** : format de fichier `3`, pas de valeur par défaut vide `${VAR:-}`).
- Un reverse proxy de type [nginx-proxy](https://github.com/nginx-proxy/nginx-proxy) + compagnon Let's Encrypt, configuré par variables d'environnement des conteneurs (`VIRTUAL_HOST`, `VIRTUAL_PORT`, `LETSENCRYPT_HOST`, `LETSENCRYPT_EMAIL`) et un réseau Docker externe `nginx-proxy`.
- Un enregistrement DNS du sous-domaine vers le serveur.
- Un répertoire de service dédié (`VPS_PATH`) contenant un `.env`.

## Fichiers

| Fichier | Versionné | Rôle |
|---|---|---|
| `Dockerfile` | oui | Image `scratch` contenant le binaire compilé localement par `deploy.sh` |
| `docker-compose.yml` | oui | Services `collect` et `serve`, volume `./data` ; uniquement des variables |
| `deploy.sh` | oui | Script de déploiement générique |
| `deploy.local.conf.example` | oui | Modèle avec valeurs factices |
| `deploy.local.conf` | **non** | Hôte, utilisateur SSH, chemin sur le serveur |
| `<VPS_PATH>/.env` | **non** (serveur uniquement) | `APP_HOST`, `LETSENCRYPT_EMAIL`, réglages |

### `.env` attendu sur le serveur

```bash
APP_HOST=velouse.example.org        # sous-domaine public
APP_USER=1000:1000                  # uid:gid propriétaire de ./data (défaut 1000:1000)
LETSENCRYPT_EMAIL=admin@example.org # contact Let's Encrypt
TZ=Europe/Paris
```

### `deploy.local.conf`

```bash
VPS_USER=user
VPS_HOST=server.example.org
VPS_PATH=services/velouse   # relative to the remote home directory
```

## Services

| Service | Réseau | Redémarrage | Rôle |
|---|---|---|---|
| `collect` | aucun réseau entrant | `unless-stopped` | collecte, archive, compaction nocturne, sauvegarde nocturne |
| `serve` | `nginx-proxy` (`expose: 8080`) | `unless-stopped` | API + site |

Les deux montent `./data` (`velouse.db`, `raw/`, `backups/`, `tiles/`). Le conteneur tourne avec un utilisateur non root.

## Procédure `./deploy.sh`

1. Vérifie la connexion SSH et la présence de `<VPS_PATH>/.env`.
2. `go vet` + `go test`, `npm run check` dans `web/`.
3. Compile le site (`npm ci && npm run build` → `internal/webui/dist`), puis `dist/velouse` (linux/amd64, statique, version = `git describe`), qui embarque le site.
4. Sauvegarde : `velouse backup` dans le conteneur `collect`, copie locale dans `backups/` (non versionné, 10 conservées).
5. `rsync` de **4 fichiers seulement** : `Dockerfile`, `.dockerignore`, `docker-compose.yml`, `dist/velouse` (jamais `data/`).
6. Sur le serveur : `docker-compose build serve`, puis
   - `docker-compose up -d --no-deps serve` (toujours) ;
   - `docker-compose up -d --no-deps collect` **seulement** si le collecteur ne tourne pas ou si `--with-collector` est passé : il n'est jamais redémarré inutilement et garde son ancienne image tant qu'on ne le demande pas.
7. Vérifie `https://$APP_HOST/healthz` (jusqu'à 2 min).

Options : `--with-collector`, `--with-tiles`, `--skip-backup`, `--skip-tests`, `--dry-run`, `--help`.

Prérequis sur le poste qui déploie : Go, Node 24 (`NODE_BIN_DIR` dans `deploy.local.conf` si le `node` par défaut ne convient pas), rsync, accès SSH par clé.

### Ressources de carte

Les tuiles et polices ne sont ni dans git ni dans le binaire. Pour les (re)télécharger puis les envoyer :

```bash
go install github.com/protomaps/go-pmtiles@latest   # une fois
scripts/fetch-map-assets.sh                          # → ./data/tiles (~31 Mo) + index de recherche places.json
./deploy.sh --with-tiles
```

Une mise à jour quelques fois par an suffit (nouvelles rues, nouvelles stations sans effet : les stations viennent de l'API).

Le shell de connexion du serveur peut ne pas être bash : les commandes distantes sont lancées via `ssh … "bash -c '…'"`.

## Sauvegardes et restauration

- **Nocturne (sur le serveur)** : `VACUUM INTO data/backups/velouse-YYYYMMDD.db` (7 conservées).
- **Hors serveur** : `scripts/pull-backup.sh` tire `data/raw/` (jamais supprimé localement) et `data/backups/` (miroir des 7 dernières) vers `LOCAL_BACKUP_DIR` (défaut `~/Backups/velouse`), via les réglages de `deploy.local.conf`. Sur macOS, `scripts/install-backup-agent.sh` l'installe comme agent launchd (à l'ouverture de session puis toutes les 6 h ; journal `~/Library/Logs/velouse-backup.log` ; `--uninstall` pour le retirer).
- **Restauration de la base** : arrêter `collect`, remplacer `data/velouse.db` par une sauvegarde, relancer `collect`.
- **Reconstruction complète** : `docker-compose run --rm collect rebuild --data /data` régénère les séries et les stations depuis `data/raw/`.

## Supervision

- `GET /healthz` : `503` si aucun relevé réussi depuis 5 min. À brancher sur un service de supervision externe (ping HTTP).
- Logs : `docker-compose logs -f collect`, `docker-compose logs -f serve`.

## Validation du docker-compose sur un vieux docker-compose

```bash
ssh <user>@<host> "bash -c 'cd <VPS_PATH> && docker-compose -f - config'" < docker-compose.yml
```

## Commandes ponctuelles sur le serveur

Elles tournent dans un conteneur temporaire de la même image, à côté du collecteur (SQLite sérialise les écritures) :

```bash
cd <VPS_PATH>
# Import de l'historique MaxHalford (télécharge un mois à la fois dans data/tmp, puis le supprime)
docker-compose run --rm collect import-maxhalford --data /data --from 2023-08 --to <YYYY-MM>
# Compaction immédiate des journées complètes (sinon faite chaque nuit)
docker-compose run --rm collect compact --data /data
# Reconstruction des séries depuis l'archive brute
docker-compose run --rm collect rebuild --data /data
```

## Matrice des durées de trajet (hebdomadaire)

`scripts/ride-matrix.sh` (synchronisé par `deploy.sh`) s'exécute **sur le serveur**, depuis `<VPS_PATH>` :

1. télécharge l'extrait OpenStreetMap Midi-Pyrénées (Geofabrik, ~370 Mo) seulement s'il a changé ;
2. prépare les données OSRM (profil vélo) dans `data/osrm/` si besoin (quelques minutes, ~1–2 Go) ;
3. lance un conteneur `velouse-osrm` temporaire, exécute `velouse build-ride-matrix`, puis l'arrête.

La matrice précédente est conservée en cas d'échec (moins de 95 % des paires calculées, OSRM injoignable…). `serve` recharge `data/ride/matrix.json` à chaud (vérification toutes les 5 min).

Planification (crontab de l'utilisateur du serveur, une fois par semaine) :

```cron
17 4 * * 1 cd <VPS_PATH> && ./scripts/ride-matrix.sh >> data/ride/cron.log 2>&1
```

## Page /admin (statistiques)

La page `/admin` n'existe que si `ADMIN_USER` et `ADMIN_PASSWORD_HASH` sont définis dans le `.env` du serveur. Le mot de passe n'est jamais stocké : seule son empreinte bcrypt l'est.

```bash
# sur le poste local, le mot de passe est saisi sans être affiché
go run ./cmd/velouse hash-password
# → ADMIN_PASSWORD_HASH=…  (à copier dans <VPS_PATH>/.env avec ADMIN_USER=…)
./deploy.sh   # serve relit le .env au redémarrage
```

Les statistiques sont dans `data/analytics.db` (compteurs par jour, quelques Ko par mois).

## Fichiers à la racine du site (vérification des moteurs de recherche)

Les fichiers déposés dans `data/site/` sur le serveur sont servis à la racine du site (`/<nom>`), sans redéploiement, si le build ne contient pas déjà un fichier de ce nom. Exemple : le fichier de validation de Google Search Console (`google….html`) ou de Bing Webmaster Tools (`BingSiteAuth.xml`). Ces fichiers sont liés au compte de l'exploitant : ils ne sont **pas versionnés**.

```bash
scp google….html <ssh>:<VPS_PATH>/data/site/
```
