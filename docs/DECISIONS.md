# Journal des décisions

Format court : contexte → décision → conséquences. Les plus récentes en bas.

---

### D1 — Collecter nous-mêmes l'historique
**Contexte** : aucune API officielle ne fournit d'historique de disponibilité pour Toulouse.
**Décision** : interroger le flux GBFS et stocker l'historique.
**Conséquences** : la collecte doit tourner sans interruption ; chaque minute perdue l'est définitivement.

### D2 — Fréquence de collecte : 1 minute
**Contexte** : test du 08/12/2026 : flux rafraîchi chaque minute, ~70 stations changent par minute ; à 5 min, 4 vidages de station invisibles en 15 min.
**Décision** : un relevé par minute.
**Conséquences** : en ne stockant que les changements, le volume reste comparable à un relevé complet toutes les 5 min.

### D3 — Garder l'archive brute comme source de vérité
**Contexte** : utilisateur non spécialiste des bases de données ; crainte d'un mauvais choix de schéma difficile à corriger.
**Décision** : chaque réponse JSON est archivée (JSONL zstd par jour) avant traitement.
**Conséquences** : 1–3 Go/an ; tout choix de base ou de schéma devient réversible (`rebuild`).

### D4 — Flux GBFS v3 plutôt que v2
**Décision** : utiliser la v3. Même contenu que la v2 plus `_is_connected` (borne qui communique), utile pour écarter des valeurs douteuses.

### D5 — Ignorer `last_reported`
**Contexte** : constaté quasi jamais mis à jour quand les compteurs changent.
**Décision** : ne pas l'utiliser ; l'horodatage de référence est l'heure de collecte.

### D6 — Amorcer avec l'archive MaxHalford
**Contexte** : archive publique (MIT) couvrant Toulouse depuis août 2023, pas 10–15 min, sans distinction élec/méca.
**Décision** : l'importer comme source `archive`, mois de mauvaise qualité écartés (pas médian > 20 min).
**Conséquences** : statistiques disponibles dès le lancement ; précision affichée selon la source ; citation obligatoire.

### D7 — Go pour le backend
**Contexte** : souhait d'un langage typé et performant, VPS modeste, peu de relecture de code prévue.
**Décision** : Go, stdlib en priorité, un seul binaire avec sous-commandes.
**Alternatives écartées** : Rust (plus complexe pour un gain marginal ici), Kotlin/JVM (empreinte mémoire), Node/TypeScript (moins performant pour le calcul de séries), Python (non souhaité).

### D8 — SQLite
**Contexte** : un seul écrivain (le collecteur), lectures majoritairement mises en cache, volume < 1 Go/an.
**Décision** : SQLite en mode WAL via `modernc.org/sqlite` (pur Go, pas de CGO → build statique simple).
**Alternatives écartées** : PostgreSQL/TimescaleDB (service supplémentaire à administrer, inutile à ce volume). Migration possible plus tard grâce aux ports et à l'archive brute.

### D9 — Séries minute par station et par jour (`DaySeries`)
**Contexte** : besoin de filtres arbitraires (≥ N vélos, électrique, groupes de stations, décalage trajet) que des agrégats précalculés ne permettent pas.
**Décision** : stocker une série de 1 440 minutes par station-jour, compressée ; calcul à la volée + cache.
**Conséquences** : ~300 Mo/an ; requêtes en dizaines de ms ; aucune réagrégation à prévoir quand un nouveau filtre est ajouté.

### D10 — Deux conteneurs pour une même image
**Décision** : `collect` (seul écrivain) et `serve` (lecture seule) séparés.
**Conséquences** : déployer l'API ne coupe pas la collecte ; `deploy.sh` ne redémarre `collect` que si nécessaire.

### D11 — Front SvelteKit statique embarqué
**Contexte** : performances, peu d'appétence pour le design, Android envisagé.
**Décision** : SvelteKit (adapter-static) + TypeScript + Tailwind + shadcn-svelte, embarqué dans le binaire Go ; PWA, puis Capacitor si une app Android est voulue.
**Alternatives écartées** : React/Next.js (bundles plus lourds, serveur Node inutile), Flutter (deux bases de code web/mobile).

### D12 — Carte MapLibre + PMTiles auto-hébergé
**Contexte** : la politique d'usage des tuiles OpenStreetMap interdit un usage intensif par un site public.
**Décision** : extrait Protomaps de l'agglomération servi par le binaire (requêtes Range).

### D13 — Dépôt public, configuration privée hors dépôt
**Décision** : aucune donnée privée versionnée ; `deploy.local.conf`, `docs/OPS.local.md` et le `.env` du serveur sont hors git. Voir règle 1 de `AGENTS.md`.

### D14 — Licences
**Décision** : code sous MIT ; données dérivées sous ODbL (exigence du jeu de données Toulouse Métropole) ; attribution JCDecaux/VélôToulouse, Toulouse Métropole et MaxHalford sur le site et dans le README.

### D15 — Binaire compilé en local, image Docker `scratch`
**Contexte** : le serveur a Docker 19.03 et docker-compose 1.17 ; les images de build récentes (Alpine ≥ 3.14, Debian récentes) y échouent (appels système non autorisés par l'ancien profil seccomp), et compiler Node + Go sur le serveur coûte du CPU et du disque.
**Décision** : `deploy.sh` cross-compile un binaire statique `linux/amd64` (`CGO_ENABLED=0`) ; l'image est `FROM scratch` + ce binaire. Fuseau horaire (`time/tzdata`) et certificats racine (`golang.org/x/crypto/x509roots/fallback`) sont embarqués dans le binaire.
**Conséquences** : image de ~10 Mo, aucune image de base à télécharger, déploiement en secondes ; Go doit être installé sur le poste qui déploie.

### D16 — Dépendances Go
- `modernc.org/sqlite` : SQLite pur Go (pas de CGO, compatible avec la compilation croisée).
- `github.com/klauspost/compress/zstd` : zstd en flux pour l'archive brute (la stdlib n'a pas zstd).
- `golang.org/x/crypto/x509roots/fallback` : certificats racine pour l'image `scratch`.

### D17 — Lecture Parquet en Go (`github.com/parquet-go/parquet-go`)
**Contexte** : l'archive MaxHalford est en Parquet ; pas de Python ni DuckDB dans l'image `scratch`.
**Décision** : `parquet-go` (pur Go), lecture par lots en struct ; colonnes optionnelles pour absorber les différences de schéma entre mois.

### D18 — Une journée = 1 440 minutes « heure de la montre »
**Contexte** : les changements d'heure donnent des journées de 23 h ou 25 h.
**Décision** : index par heure locale affichée ; l'heure inexistante (été) est inconnue, l'heure doublée (hiver) garde la dernière valeur.
**Conséquences** : format fixe et simple ; les statistiques « à 8 h » correspondent à ce que vit l'usager.

### D19 — Statistiques calculées à la volée + cache de réponses
**Contexte** : mesuré 32 ms pour un trajet 4 stations sur 2 ans à froid, < 1 ms en cache.
**Décision** : pas de pré-agrégats ; cache mémoire des réponses (30 min, 1 000 entrées) et calculs simultanés limités au nombre de cœurs. Pas de cache des séries décodées tant que ce n'est pas nécessaire.

### D20 — Composants maison avec Tailwind plutôt que shadcn-svelte
**Contexte** : D11 prévoyait shadcn-svelte. Le site v1 n'a besoin que d'une poignée de composants (sélecteur de stations, plages horaires, barres, heatmap).
**Décision** : composants Svelte 5 maison stylés avec Tailwind v4 (classes `card`, `btn`, `input`, niveaux de couleur `lvl-*` dans `app.css`). Pas de dépendance UI.
**Conséquences** : bundle initial ~70 Ko gzip hors carte ; à reconsidérer si l'interface grossit (formulaires complexes, dialogues).

### D21 — Ressources de carte hors du binaire, dans `data/tiles`
**Décision** : tuiles PMTiles (~31 Mo, agglomération, zoom ≤ 15), polices et icônes téléchargées par `scripts/fetch-map-assets.sh` et envoyées par `./deploy.sh --with-tiles` ; servies par `velouse serve` sous `/tiles/` (requêtes Range). MapLibre et son worker ne sont chargés qu'à l'ouverture d'une carte.
**Conséquences** : le binaire reste léger ; mise à jour des tuiles indépendante du code (quelques fois par an suffit).

### D22 — SvelteKit 3 : particularités
- Alias `#lib/…` (imports de sous-chemins Node) avec extension explicite (`#lib/api.ts`) à la place de `$lib`.
- Service worker via `$app/manifest` et `$app/env` (`$service-worker` a disparu).
- Site 100 % client (`ssr = false`), `adapter-static` avec `fallback: index.html`, sortie dans `internal/webui/dist` (embarqué par `go:embed`).

### D23 — Compression gzip dans le binaire
**Contexte** : le reverse proxy du serveur ne compresse pas les réponses (`/api/stations` : 113 Ko).
**Décision** : middleware gzip (stdlib) pour JSON, HTML, JS, CSS, SVG ; jamais pour `/tiles/` ni les requêtes `Range`.

### D24 — Recherche de lieux auto-hébergée, extraite des tuiles
**Contexte** : on connaît sa destination (« gare Saint-Agne »), pas le nom de la station. Nominatim interdit l'auto-complétion, la Base Adresse Nationale ne connaît pas les gares ni les lieux, les instances Overpass publiques sont instables.
**Décision** : `tools/placesindex` (module Go séparé, pour ne pas alourdir le serveur) extrait des tuiles PMTiles les lieux nommés (arrêts et gares, rues, quartiers, universités, hôpitaux, parcs, sites d'activité…) → `data/tiles/places.json` (~15 000 entrées, ~1 Mo). Le serveur le charge en mémoire et répond à `/api/places?q=` (mots en préfixe, sans accents, mots-clés cachés par catégorie : « gare », « métro », « fac »…).
**Conséquences** : aucune dépendance externe, aucune requête de l'utilisateur envoyée à un tiers, données cohérentes avec la carte (OSM, ODbL). Pas de recherche à l'adresse précise (numéro de rue).

### D25 — Service worker : réseau d'abord pour les pages
**Contexte** : servir la page depuis le cache en priorité montrait l'ancienne version du site pendant un chargement après chaque déploiement.
**Décision** : seuls les fichiers de build hachés (`/_app/immutable/`) sont servis depuis le cache en priorité ; pages, API, manifeste et icônes passent par le réseau, le cache ne sert que hors ligne.

### D26 — Durée de trajet : matrice station → station précalculée avec OSRM
**Contexte** : la durée du trajet était réglée à la main. Options étudiées : service externe (clé, quotas, trajets envoyés à un tiers), moteur OSRM permanent sur le serveur (service de plus, mêmes données à préparer), estimation à vol d'oiseau (imprécise autour de la Garonne, du canal, de la rocade), matrice précalculée.
**Décision** : chaque semaine (cron sur le serveur, `scripts/ride-matrix.sh`), OSRM v5.27.1 (profil `bicycle`, extrait Geofabrik Midi-Pyrénées) est lancé quelques minutes pour calculer la durée entre toutes les paires de stations → `data/ride/matrix.json` (~1 Mo), rechargé à chaud par `serve`. `/api/ride` renvoie la moyenne des paires départ × arrivée + 1 min de prise/dépose ; si une paire manque (nouvelle station), repli sur distance à vol d'oiseau × 1,3 à 15 km/h.
**Conséquences** : vraies durées vélo, réponse instantanée, rien ne tourne en permanence, aucun tiers. Durées de station à station uniquement (pas de porte à porte) ; passer à un OSRM permanent (D26 bis) resterait simple car la préparation des données est la même.

### D27 — Mesure d'audience anonyme et page /admin
**Contexte** : savoir comment le site est utilisé, sans collecte de données personnelles, sans cookie ni bandeau.
**Décision** :
- Comptage côté serveur, uniquement des **compteurs agrégés par jour** dans une base séparée `data/analytics.db` (écrite par `serve` seul ; la base principale garde un seul écrivain).
- Pages vues et événements envoyés par la page via `sendBeacon` (`/api/hit`), valeurs vérifiées par liste blanche ; textes de recherche jamais enregistrés.
- Visiteurs uniques : empreinte SHA-256(sel du jour + IP + user-agent), sel et empreintes effacés au changement de jour (méthode Plausible) ; aucune IP stockée.
- Exclus : DNT / GPC, robots, navigateur exclu depuis /admin (réglage local).
- `/admin` : authentification HTTP Basic ; seul un **hash bcrypt** du mot de passe est connu (`ADMIN_PASSWORD_HASH`, base64, produit par `velouse hash-password`) ; 10 échecs en 15 min bloquent le client.
**Conséquences** : statistiques utiles (fréquentation, usage, technique, système) sans traceur ; un redémarrage de `serve` ne fausse pas les visiteurs uniques (sel du jour persistant jusqu'à minuit).

### D28 — Référencement : pages complétées par le serveur
**Contexte** : le site est une SPA sans rendu serveur (D22) : le HTML envoyé était identique pour toutes les pages, sans contenu visible sans JavaScript, et toute adresse répondait 200. Les moteurs autres que Google et les aperçus de liens ne voyaient rien.
**Décision** : plutôt qu'activer le rendu serveur de SvelteKit (serveur Node à côté du binaire Go), `serve` complète `index.html` page par page (`internal/httpapi/seo.go`) : titre, description, URL canonique, Open Graph (image de partage 1200 × 630 `og.png`, générée depuis `scripts/og-image.svg` avec `rsvg-convert`, données réelles d'une station), JSON-LD (`WebSite`, `Dataset` sur l'accueil), et un court texte lisible sans JavaScript (pour une station : nom, adresse, places, part du temps en semaine de 7 h à 20 h avec un vélo et avec une place sur 12 mois, calculée à la volée et mise en cache pour la journée), retiré par l'application au démarrage. Les pages inconnues (dont les stations inexistantes) répondent 404 + `noindex`. `/sitemap.xml` (accueil, carte, à propos, toutes les stations) et `/robots.txt` (exclut `/admin` et `/tiles/` ; surtout pas `/api/`, dont les pages ont besoin quand Google les exécute) sont générés par le serveur avec l'origine de la requête. Les fichiers de validation des moteurs (liés au compte de l'exploitant) sont déposés dans `data/site/` sur le serveur, servis à la racine, et ne sont pas versionnés.
**Conséquences** : chaque station est indexable avec un contenu propre, sans changer le front ni ajouter de service. Les titres côté client reprennent les mêmes libellés (noms de stations remis en casse de titre).

### D29 — Mobile : formulaire d'abord, bouton vers les résultats
**Contexte** : sur mobile, les résultats passaient au-dessus du formulaire dès le trajet complet (pour qu'un visiteur qui revient les voie tout de suite). Pendant la saisie, ils apparaissaient hors de l'écran, la page sautait, et l'effet d'un réglage n'était pas visible.
**Décision** : ordre fixe formulaire → résultats ; un bouton flottant « Voir le résultat » (part de trajets sans souci à l'aller et au retour) s'affiche tant que les résultats sont hors de vue. Un trajet restauré (mémoire ou lien partagé) s'ouvre sur un résumé « départ → arrivée · horaires · Modifier » suivi des résultats. Pas de défilement automatique. Grand écran inchangé (deux colonnes).

### D30 — Fichiers temporaires SQLite en mémoire
**Contexte** : l'image d'exécution (`FROM scratch`, utilisateur non root) n'a pas de `/tmp` et la racine n'est pas inscriptible. Dès qu'une requête avait besoin d'un fichier temporaire (tri du compactage d'une journée complète), SQLite échouait avec `disk I/O error (6410)` (`SQLITE_IOERR_GETTEMPPATH`). Constaté le 10 décembre 2026 : compactage de la veille en échec, purge des observations sautée (aucune perte).
**Décision** : `PRAGMA temp_store=MEMORY` sur toutes les connexions (base principale, sauvegarde, audience). Les volumes en jeu (une journée de relevés) tiennent largement en mémoire.
