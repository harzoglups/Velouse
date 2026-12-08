# AGENTS.md — Règles du projet

Ces règles s'appliquent à toute personne ou agent IA qui travaille sur Velouse.

## Règles absolues

### 1. Dépôt PUBLIC : aucune information privée
Le dépôt GitHub est public. Ne **jamais** committer :
- noms, emails, identifiants personnels ;
- hôte, IP, utilisateur SSH, chemins ou configuration du serveur ;
- secrets, tokens, fichiers `.env` ;
- données collectées (`data/`, `*.db`, `*.parquet`, archives).

Les valeurs privées vivent uniquement dans des fichiers **gitignorés** : `deploy.local.conf`, `docs/OPS.local.md`, et le `.env` présent sur le serveur. Les fichiers versionnés n'utilisent que des noms de variables ou des valeurs factices (`example.org`, `user@example.org`).

**Avant chaque commit** :
```bash
git diff --cached                       # relire
git diff --cached | grep -niE '@[a-z0-9.-]+\.(com|fr|net)|/Users/|/home/|ssh |[0-9]{1,3}(\.[0-9]{1,3}){3}'
```
Tout résultat doit être justifié (ex. URL publique d'une source de données) ou retiré.

### 2. Pas de commit ni de push sans autorisation
Ne jamais créer de commit, de tag, ni pousser sans accord explicite de l'utilisateur.

### 3. Clean Architecture + KISS
- Les dépendances pointent vers l'intérieur : `http`/`adapter` → `usecase` → `domain`.
- `internal/domain` : types et règles métier purs, **aucune** I/O, aucune dépendance externe.
- `internal/usecase` : orchestration, définit les **ports** (interfaces) dont il a besoin.
- `internal/adapter` : implémentations concrètes (GBFS, SQLite, archive, Parquet).
- Pas d'abstraction « au cas où » : une interface n'existe que si elle a au moins deux implémentations ou sert de frontière de test.
- Préférer la stdlib Go à une dépendance ; toute nouvelle dépendance est justifiée dans `docs/DECISIONS.md`.

### 4. Le collecteur est sacré
Une minute non collectée est perdue pour toujours.
- Ne jamais arrêter le service `collect` en production sans raison ; un déploiement ne doit le redémarrer que si son code a changé.
- L'archive brute (`data/raw/`) et la base de production font foi : **jamais** écrasées, supprimées ou réécrites par un déploiement, un import ou une migration.
- Toute évolution de schéma est une migration additive ; la base doit pouvoir être reconstruite depuis `data/raw/` (`velouse rebuild`).

### 5. Langue
- Échanges, plans et documentation : **français**.
- Code, identifiants, commentaires, messages de commit : **anglais**.

### 6. Documentation à jour à chaque commit
Chaque commit met à jour les documents concernés (`README.md`, `AGENTS.md`, `docs/*`) en même temps que le code. Une décision technique notable ajoute une entrée dans `docs/DECISIONS.md`. L'avancement est coché dans `docs/ROADMAP.md`.

### 7. Tester avant de déployer
- `go vet ./... && go test ./...` doivent passer.
- Front : `npm run check && npm run build` dans `web/`. Utiliser Node 24 (`web/.nvmrc`).
- Lancer l'application en local (`velouse serve`) et vérifier le parcours concerné avant `./deploy.sh`.

### 8. Performance et sobriété
Le serveur est un petit VPS partagé avec d'autres services.
- Pas de calcul lourd par requête sans cache ; les résultats sur le passé sont immuables et cachables.
- Front : pas de bibliothèque lourde sans justification (cible Lighthouse mobile ≥ 90).
- Respecter les sources : une seule requête par minute vers l'API GBFS, `User-Agent` générique identifiant le projet (sans données personnelles).

### 9. Responsive et accessible
Mobile d'abord (la majorité des usages se font dans la rue), puis tablette et desktop. Contrastes suffisants, navigation clavier, libellés explicites.

## Informations techniques

- Architecture : [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)
- Données et définitions statistiques : [docs/DATA.md](docs/DATA.md)
- API : [docs/API.md](docs/API.md)
- Déploiement : [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) (détails privés du serveur : `docs/OPS.local.md`, non versionné)
- Feuille de route : [docs/ROADMAP.md](docs/ROADMAP.md)
- Décisions : [docs/DECISIONS.md](docs/DECISIONS.md)

### Commandes courantes
```bash
go run ./cmd/velouse collect --data ./data   # collecteur local
go run ./cmd/velouse serve --data ./data     # API + site sur :8080
go test ./...                                # tests
./deploy.sh                                  # déploiement (lit deploy.local.conf)
```
