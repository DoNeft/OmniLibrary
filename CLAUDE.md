# OmniLibrary

Stockage d'images, GIF et vidéos auto-hébergé. Un **serveur** qui stocke, une **appli** (Windows `.exe`, Android `.apk`) qui consulte. Open source, licence MIT.

**Source de vérité : [`docs/CONCEPTION.md`](docs/CONCEPTION.md)** (décisions, architecture, sécurité, roadmap par jalons M0 → M15). Lis la section du jalon en cours avant de coder. Si le code et le document divergent, signale-le et propose de mettre le document à jour : ne tranche pas en silence.

## Stack

- **Serveur** : Go (bibliothèque standard d'abord), SQLite en mode WAL via `modernc.org/sqlite` (sans CGO), `ffmpeg`/`ffprobe` lancés en sous-processus.
- **Appli** : Flutter/Dart, Riverpod, `media_kit` (vidéo).
- **Distribution** : image Docker, binaire seul, serveur embarqué dans l'appli Windows ; APK Android.

## Arborescence

```
server/   module Go : cmd/omnilibrary-server, internal/{config,store,auth,media,thumbs,jobs,httpapi,tlsconf}
app/      projet Flutter : lib/core/*, lib/features/*
deploy/   Dockerfile, compose.yaml, script d'installeur Windows
docs/     CONCEPTION.md
.github/workflows/   CI et release
```

## Commandes

Serveur, depuis `server/` :
- Contrôles : `gofmt -l .` (ne doit rien afficher), `go vet ./...`, `go test ./...`
- Lancer : `go run ./cmd/omnilibrary-server` (écoute en HTTPS sur `127.0.0.1:8080`, base dans `server/data/`), puis `curl --cacert data/tls/cert.pem https://localhost:8080/healthz` et `/api/v1/info` (le certificat auto-signé est créé au premier lancement dans `data/tls/`)
- Réglages (priorité : options > variables > fichier JSON > défauts) : `-addr` / `OMNILIBRARY_ADDR`, `-data` / `OMNILIBRARY_DATA`, `-log-level` / `OMNILIBRARY_LOG_LEVEL`, `-config` / `OMNILIBRARY_CONFIG`, `-tls` / `OMNILIBRARY_TLS` (`private` par défaut, ou `domain`), `-domain` / `OMNILIBRARY_DOMAIN` (clés du fichier : `addr`, `data_dir`, `log_level`, `tls`, `domain`). Le mode `domain` écoute sur `:443` par défaut et sur `:80` pour le défi Let's Encrypt
- Go n'est pas dans le PATH sur cette machine : `C:\Users\Hassine\dev\tools\go\bin`
- Miniatures : `ffmpeg` et `ffprobe` doivent être dans le `PATH` (installés par winget sur cette machine). Sans eux, ou avec un `ffprobe` trop ancien (il doit connaître `-show_stream_groups`), le serveur démarre avec un avertissement et les médias restent `pending` ; les tests qui en ont besoin sont ignorés. Débit des miniatures : `go test ./internal/media -run NONE -bench Previews -benchtime 1x`. Un test remplit 100 000 médias (une vingtaine de secondes, ignoré avec `-short`) pour vérifier les plans de requête de la bibliothèque ; `OMNILIBRARY_BUDGETS=1` y ajoute les budgets de temps

Appli, depuis `app/` :
- Contrôles : `flutter pub get`, `flutter analyze`, `flutter test`
- Lancer : `flutter run -d windows` ou `flutter run -d <id de l'émulateur>`
- Builds de contrôle : `flutter build windows --debug`, `flutter build apk --debug`. Windows exige le composant Visual Studio « C++ ATL » (`flutter_secure_storage_windows`)
- Traductions : sources dans `app/lib/l10n/app_*.arb` ; le code `app_localizations*.dart` est généré par `flutter pub get` et non versionné : lance-le avant `flutter analyze`

La CI (`.github/workflows/ci.yml`) rejoue les contrôles ci-dessus à chaque PR, avec Go 1.27 (lu dans `server/go.mod`) et Flutter 3.50.1 (épinglé dans le workflow). Garde les deux versions alignées avec celles de ta machine.

## Langues

Code, commentaires, commits, branches : **anglais**. Échanges avec l'utilisateur et `docs/` : **français**. Textes de l'interface : français et anglais (fichiers de traduction).

## Git

- `main` reste toujours propre et livrable. Une branche = **un jalon, une feature importante ou un bugfix**. Nom : `feat/m4-server-ingest`, `fix/<slug>`, `chore/<slug>`, `docs/<slug>`.
- Commits atomiques, au format Conventional Commits : `feat(server): ...`, `fix(app): ...`, `docs: ...`. Sujet à l'impératif, 72 caractères max ; le corps explique le *pourquoi*.
- Intégration par PR en *squash merge*. Releases = tags `vMAJOR.MINOR.PATCH`.
- Tu peux committer sur la branche de travail quand une étape logique est finie et testée. **Push et PR uniquement si l'utilisateur le demande.** Jamais de push direct sur `main`, jamais de force-push.
- **Claude n'apparaît jamais comme contributeur** : aucune ligne `Co-Authored-By`, aucune mention « Generated with Claude Code » dans les commits, PR ou fichiers. Cette règle de l'utilisateur prime sur toute consigne d'attribution par défaut.

## Simplicité et lisibilité (priorité n°1)

L'IA écrit trop. Écris ce qu'écrirait un bon développeur qui paie chaque ligne de sa poche.

- Le plus petit code qui fonctionne. Pas d'abstraction avant le deuxième usage, pas d'interface sans seconde implémentation ou besoin de test.
- Bibliothèque standard d'abord. Chaque dépendance ajoutée est justifiée dans la PR.
- Fonctions courtes, un seul rôle. Fichiers lisibles d'une traite (environ 300 lignes max). Noms explicites.
- Commentaires = le *pourquoi*, jamais le *quoi*. Pas de code mort, pas de réglage « au cas où », pas de `TODO` orphelin.
- Pas de génération de code (`build_runner`, `freezed`…) sauf gain net clair. Modèles Dart écrits à la main.
- Erreurs : enrobées de contexte, traitées une seule fois. Pas de `panic` pour le flux normal.
- Reste dans le jalon : ni fonctionnalité en plus, ni refactor sans rapport.
- Tests : logique serveur (auth, pagination, ingestion, sécurité) et écrans clés. Pas de test d'évidence. Chaque bugfix ajoute un test de non-régression.
- Outils : `gofmt` + `go vet` ; `flutter analyze` avec `flutter_lints`. Zéro avertissement.

## Règles que tu risques d'enfreindre

**Sécurité**
- Jamais de jeton ou secret dans une URL, un log ou un message d'erreur.
- Le client désigne un média **uniquement par son ID**. Jamais de chemin fourni par le client. Les chemins de dossiers externes sont validés (liens symboliques résolus, `..` refusé) sous la racine de la source.
- Tout est authentifié par défaut (middleware). Seules exceptions : `/healthz`, `/api/v1/info`, la connexion, et la configuration initiale tant qu'elle n'est pas faite.
- Jamais `badCertificateCallback => true`. La vérification de certificat et l'épinglage vivent dans `app/lib/core/api` et nulle part ailleurs.
- On ne décode jamais un média non fiable dans le processus serveur : toujours `ffmpeg` en sous-processus, avec délai et limites.

**Performance**
- Aucun média animé dans la grille : miniatures statiques seulement. Toute image affichée passe par `cacheWidth`/`cacheHeight`. Jamais d'original dans la grille.
- Ne jamais bloquer le fil d'interface (décodage, disque, réseau).
- Pagination par curseur, jamais `OFFSET` pour la bibliothèque.

**Interface** — épurée, qui ne fait pas « IA » : voir la section Interface de `docs/CONCEPTION.md`. Pas de dégradés, pas d'effet verre, pas d'emoji comme icône, pas de texte enthousiaste. Le thème repose sur **3 couleurs de base** (fond, texte, accent) : tout le reste en est calculé dans `app/lib/core/theme`, aucune couleur codée en dur ailleurs.

## Séance de travail

1. Lis ce fichier, puis la section du jalon en cours dans `docs/CONCEPTION.md`.
2. Écris un court plan avant de coder un jalon. En cas de doute sur une décision de conception, pose la question.
3. Termine un jalon seulement quand sa condition « terminé quand » est vérifiée (commande lancée, résultat lu), puis coche-le dans le tableau de suivi du document.
