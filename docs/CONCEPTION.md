# OmniLibrary — Document de conception (V1)

Statut : **brouillon à valider (questions de conception tranchées le 2026-11-29)** · Licence du projet : MIT

Ce document décrit, étape par étape, comment passer d'un dossier vide à la V1. Il est écrit pour qu'un développeur compétent puisse planifier et construire sans redemander l'intention. Les décisions de l'utilisateur sont marquées **[décidé]**. Les choix faits par défaut par l'assistant sont marqués **[mon choix]** : à vérifier (récapitulatif en section 15).

---

## 1. Intention

OmniLibrary est un stockage d'images local et auto-hébergé : un serveur garde les fichiers, une application les consulte, depuis un PC Windows ou un téléphone Android.

Pourquoi : posséder sa bibliothèque d'images, GIF et vidéos sans dépendre d'un service tiers, avec une interface calme et rapide, et un système de tags que l'utilisateur façonne lui-même. Le logiciel ne doit pas fonctionner « que chez son auteur » : n'importe qui doit pouvoir l'installer, le configurer depuis l'application et obtenir un résultat 100 % fonctionnel.

Ce qui rend le projet particulier :
- un **diaporama aléatoire configurable** (changer d'image toutes les 1, 5, 10 secondes ou une durée libre), avec swipe manuel et **pause** pour s'attarder sur une image ;
- des **tags créés et assignés par l'utilisateur**, avec recherche ET / OU / SAUF ;
- une **sécurité pensée pour un serveur accessible par réseau**, avec deux modes au choix à l'installation (VPN privé ou exposition Internet) ;
- une exigence de **vitesse** et de **code simple et lisible**.

## 2. Périmètre

### Objectifs V1
- Bibliothèque complète : grille, visionneuse (zoom, swipe), recherche, tri (dont par **date de prise de vue**, lue dans l'EXIF), filtres (type, tag, date, favoris), upload, suppression, albums, favoris, corbeille, détection de doublons exacts.
- **Import en lot** : un dossier entier sur Windows (sélection ou glisser-déposer), un ou plusieurs albums de la galerie sur Android ; chaque sous-dossier devient un album OmniLibrary.
- Lecture de toutes les images courantes, des GIF et des vidéos (pas de lecteur de musique).
- Tags libres avec couleur, assignation individuelle et en lot.
- Diaporama aléatoire configurable, avec pause et reprise.
- Un seul compte, mais base de données prête pour plusieurs utilisateurs.
- Serveur configurable depuis l'appli : adresse, mode d'accès, dossiers externes, réglages.
- Trois modes d'installation du serveur : Docker, binaire seul (Windows/Linux), serveur embarqué dans l'appli Windows. Ce dernier est une **option** : au premier lancement de l'appli Windows, on choisit « Héberger ici » ou « Me connecter à un serveur » (seul choix sur Android).
- Livrables : installeur Windows (`.exe`), `.apk` Android, binaires serveur, image Docker.

### Non-objectifs V1 (reportés en V2 ou plus)
- Sauvegarde automatique de la galerie du téléphone **[décidé]** (l'import ponctuel d'un album de galerie, lui, est en V1).
- Partage par lien temporaire **[décidé]**.
- Panneau EXIF détaillé et carte des lieux **[décidé]**.
- Cache hors-ligne sur Android **[décidé]**.
- Verrouillage de l'appli par code ou biométrie, plusieurs serveurs enregistrés, vue « Dossiers » reproduisant l'arborescence externe, doublons visuels (images proches) **[décidé]**.
- Thèmes personnalisables (couleurs modifiables, variantes plus exotiques) **[décidé]** : la V1 n'a que le thème sobre clair/sombre.
- Interface multi-utilisateurs (comptes, rôles, quotas).
- iOS, macOS, Linux (client), client web.
- Transcodage vidéo, édition d'images, reconnaissance d'images par IA, formats RAW, chiffrement des fichiers sur disque.

### Anti-objectifs (échec même si « ça marche »)
- Devenir une usine à gaz : pas de Postgres, Redis, ni apprentissage automatique obligatoire.
- Une interface qui ressemble à une sortie d'IA générique.
- Devoir éditer un fichier de configuration à la main pour l'usage courant.
- Une adresse, un chemin ou un réglage codé en dur pour la machine de l'auteur.
- Du code que son auteur lui-même ne relit pas facilement.

## 3. Décisions de l'utilisateur

| Sujet | Décision |
|---|---|
| Accès | Deux modes au choix à l'installation : **réseau privé (Tailscale / WireGuard / LAN)** ou **exposition Internet** |
| Comptes | **Un compte en V1**, base prête pour plusieurs |
| Entrée des fichiers | **Upload depuis l'appli + dossier existant du serveur** indexé sur place ; **import d'un dossier entier** (chaque sous-dossier devient un album) sur Windows ; **import d'un album de la galerie** (il devient un album OL) sur Android |
| Volume visé | **10 000 à 100 000 fichiers** |
| Swipe | **Diaporama auto aléatoire + swipe manuel** |
| Tags | **Tags libres avec couleur** |
| Installation serveur | **Docker + binaire seul + serveur embarqué dans l'appli Windows** ; l'embarqué est une **option** choisie au premier lancement (« Héberger ici » ou « Me connecter à un serveur »), et il **s'arrête quand l'appli se ferme** |
| Style | **Thème sombre/clair au choix, sobre** |
| Fonctions de base V1 | Albums, favoris, corbeille, doublons |
| Fonctions reportées V2 | Sauvegarde auto, lien de partage, EXIF, cache hors-ligne |
| Vidéo en diaporama | **Réglable par l'utilisateur** (jouer en entier / couper au minuteur / ignorer) |
| Licence | **MIT**, code public sur GitHub |
| Fichier supprimé dans un dossier externe | **Il reste sur le disque** : seule la bibliothèque l'oublie ; option par dossier source pour autoriser l'effacement réel |
| Navigation par dossiers | **Non** en V1 : bibliothèque à plat, albums et tags |
| Tri par date de prise de vue | **Oui** : date lue dans l'EXIF, sans panneau EXIF |
| Doublons | **Exacts seulement** |
| HEIC / AVIF | **Au mieux** (aperçu si ffmpeg sait lire le fichier) |
| Serveurs dans l'appli | **Un seul à la fois**, modifiable dans les réglages |
| Verrouillage de l'appli | **V2** |
| Signature Windows | **Tenter la signature gratuite pour l'open source** (par exemple SignPath), sinon avertissement documenté |
| Appareils de test | **Samsung Galaxy S26** (Android) et **Windows 10** |
| Diaporama | Doit pouvoir être **mis en pause** pour s'attarder sur une image |
| Identité visuelle | Logo en monogramme **« OL »** ; thème défini par **3 couleurs sobres** ; thèmes personnalisables en V2 |
| Git | Dépôt local initialisé (branche `main`) ; code en anglais ; commits sur branche de travail, push et PR sur demande ; **Claude n'est jamais listé comme contributeur** |

## 4. Recherche : ce qui fonde les choix

- **Flutter vs Tauri 2** : Tauri 2 vise aussi Android, mais sa partie mobile est plus jeune ; des retours signalent une WebView Android nettement plus lente que Chrome. Flutter a son propre moteur de rendu, identique partout, et une seule base de code pour Windows et Android.
- **Vidéo** : `media_kit` (libmpv, décodage matériel) lit la plupart des codecs sur Windows et Android. Pas de transcodage serveur en V1.
- **Images dans Flutter** : JPEG, PNG, GIF, WebP, BMP sont décodés nativement ; HEIC et AVIF dépendent de la plateforme. Les GIF et WebP animés **ignorent `cacheWidth`** : chaque image de l'animation est décodée en pleine taille, ce qui fait exploser la mémoire dans une grille. D'où : miniatures toujours statiques, animation seulement dans la visionneuse.
- **Immich** (référence du genre) : pile lourde (Postgres, apprentissage automatique, Docker) ; plusieurs tickets récents portent sur des miniatures non générées et des vidéos transcodées illisibles sur mobile. OmniLibrary reste minimal et évite le transcodage.
- **Hydrus** : « les tags servent à retrouver, pas à décrire » ; recherche avec ET / SAUF. Nous gardons des tags simples avec cette logique de recherche.
- **Sécurité** : la faille libwebp CVE-2023-4863 (un fichier WebP piégé suffit) montre que **le décodage d'images est la vraie surface d'attaque** d'un serveur d'images.

Sources : [comparatif Tauri/Flutter](https://rustify.rs/articles/rust-tauri-vs-flutter-2026) · [media_kit](https://github.com/media-kit/media-kit) · [Flutter `Image` et mémoire](https://api.flutter.dev/flutter/widgets/Image-class.html) · [GIF animés et `cacheWidth`](https://www.reddit.com/r/FlutterDev/comments/1x8ecuy/animated_gifswebps_ignore_cachewidth_in_flutter/) · [Hydrus, tags](https://hydrusnetwork.github.io/hydrus/faq.html) · [CVE-2023-4863](https://nvd.nist.gov/vuln/detail/cve-2023-4863) · [Go, SQLite WAL, binaire unique](https://dev.to/benjy33000/self-hosted-as-one-go-binary-embedfs-sqlite-wal-and-the-trade-offs-32ho)

## 5. Approches considérées

Le « comment » a été confié à l'assistant ; ces choix sont donc **[mon choix]**.

### 5.1 Client
| Option                         | Avantages                                                                                                 | Inconvénients                                                                         |
| ------------------------------ | --------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------- |
| **Flutter** (retenu)           | Une base de code, rendu identique, `media_kit` pour la vidéo, bon contrôle des performances de défilement | Binaire plus gros (≈ 25–80 Mo) ; Windows livré en dossier, donc installeur nécessaire |
| Tauri 2                        | Très léger, front web                                                                                     | Android moins mûr, WebView Android plus lente, écosystème vidéo plus mince            |
| Kotlin + client Windows séparé | Natif                                                                                                     | Deux bases de code : contraire à la simplicité                                        |

### 5.2 Serveur
| Option | Avantages | Inconvénients |
|---|---|---|
| **Go** (retenu) | Code très lisible, bibliothèque standard riche (HTTP, TLS, ACME), compilation croisée triviale | Un peu moins rapide que Rust, sans impact ici : le travail lourd est dans ffmpeg |
| Rust | Performances maximales, sûreté mémoire | Code plus dense et plus long à lire ; contraire à la priorité « simple » |
| Node/Python | Rapide à écrire | Plus lent, déploiement et mémoire moins bons |

### 5.3 Traitement des médias (décisif pour l'installation)
| Option | Avantages | Inconvénients |
|---|---|---|
| **A. libvips + ffmpeg** | Miniatures d'images très rapides | libvips impose CGO et des bibliothèques partagées : compilation croisée pénible, trois modes d'installation plus lourds |
| **B. ffmpeg seul, en sous-processus** (retenu) | Une seule dépendance externe ; serveur Go pur sans CGO (SQLite `modernc`) ; **le décodeur est isolé dans son propre processus : un fichier piégé fait planter ffmpeg, pas le serveur** | Plus lent par image : compensé par un pool de workers et un import en tâche de fond |

Mise en œuvre : une interface `Thumbnailer` (une seule implémentation en V1). Si l'import de 100 000 fichiers s'avère trop lent à la mesure (jalon M5), libvips pourra être branché derrière la même interface, sans toucher au reste.

### 5.4 Authentification
Jetons opaques **par appareil**, stockés hachés côté serveur, plutôt que JWT : révocation immédiate, une seule requête SQLite par appel, code plus court.

## 6. Architecture

```
┌──────────────────────────── Appli Flutter (Windows / Android) ───────────────────────────┐
│ features: connection · library · viewer · slideshow · tags · albums · settings            │
│ core: api (client HTTP épinglé) · cache disque · stockage sécurisé · thème · i18n          │
└──────────────────────────────────────────┬────────────────────────────────────────────────┘
                                           │ HTTPS (toujours) + jeton Bearer
┌──────────────────────────────────────────▼────────────────────────────────────────────────┐
│ Serveur Go                                                                                 │
│ httpapi ── auth ── store (SQLite WAL) ── media (ingestion, sniff) ── jobs (file de tâches) │
│                                              │                           │                 │
│                          stockage géré  /data/library/ab/cd/<id>.<ext>   └─► ffmpeg/ffprobe │
│                          dossiers externes (lecture seule)                    (processus)  │
│                          cache miniatures /data/cache/<id>/{thumb,preview}.webp            │
└────────────────────────────────────────────────────────────────────────────────────────────┘
```

Principes :
- **HTTPS toujours** entre l'appli et le serveur (voir section 9 pour les certificats).
- Le client ne connaît que des **IDs** ; le serveur résout les chemins.
- Les miniatures et aperçus sont **pré-générés** par des workers en arrière-plan ; l'original n'est servi qu'à la visionneuse.
- Une **file de tâches persistante** (table `jobs`) reprend après un redémarrage.

### Stockage de fichiers
- **Géré** : fichiers envoyés depuis l'appli, rangés par le serveur dans `data/library/<2 car>/<2 car>/<id>.<ext>`. Le nom d'origine est gardé en base seulement.
- **Externe** : un dossier existant du serveur, indexé **sur place** et **jamais modifié** par le serveur. Rescan manuel ou périodique (pas de surveillance temps réel en V1). Un fichier disparu est marqué `missing`, pas supprimé de la base : ses tags sont conservés.
- **Miniatures** : `thumb` (côté long 360 px, WebP statique, environ 15–30 Ko) et `preview` (côté long 1920 px, WebP statique, environ 200–400 Ko). Pour un GIF : première image. Pour une vidéo : image à 10 % de la durée. Dans la grille, aucun média animé.

### Formats pris en charge (V1)
- Images : JPEG, PNG, WebP, GIF, BMP. **AVIF et HEIC : au mieux**, selon la version de ffmpeg embarquée (validé en M5 : voir la section 15, point 19). Si l'aperçu est impossible, le fichier reste stocké et téléchargeable, avec une vignette « aperçu indisponible ».
- Vidéos : MP4, MKV, WebM, MOV, AVI et autres selon les codecs de libmpv.
- Le type est déterminé par les **octets d'en-tête**, jamais par l'extension.

### Import en lot : dossier entier ou album de galerie **[décidé]**
Sur Windows, l'utilisateur importe **un dossier entier** (sélecteur de dossier, ou glisser-déposer dans la fenêtre) : **chaque sous-dossier devient un album**. Exemple : `Photos/` contenant `nature/`, `voitures/` et `famille/` donne trois albums « nature », « voitures » et « famille ». Sur Android, il choisit **un ou plusieurs albums de sa galerie**, et chacun devient un album OmniLibrary. C'est un **import ponctuel** : la synchronisation continue d'un dossier ou d'un album reste de la sauvegarde automatique, donc V2.

Règles **[mon choix]** :
- Un album par dossier qui contient **directement** des fichiers ; son nom est celui du dossier. Les albums sont plats en V1 : un sous-dossier imbriqué (`nature/forêt/`) donne un album séparé, nommé « nature / forêt ».
- Les fichiers situés directement à la racine du dossier choisi forment un album du nom de ce dossier, **seulement s'il y en a** (dans l'exemple, pas d'album « Photos »).
- **Aperçu avant l'envoi** : liste des albums à créer avec leur nombre de fichiers, case à cocher et nom modifiable. Si un album du même nom existe déjà (sans tenir compte de la casse), l'aperçu l'indique et les fichiers y sont **ajoutés**.
- Un même fichier présent dans plusieurs sous-dossiers n'est stocké qu'une fois (doublon exact) mais figure dans chaque album concerné.
- Les fichiers non pris en charge et les fichiers cachés ou système (`desktop.ini`, `Thumbs.db`, noms commençant par un point) sont ignorés ; le rapport final les compte.
- **Idempotent** : le client calcule le SHA-256 de chaque fichier, demande au serveur lesquels il possède déjà (`POST /media/exists`), n'envoie que les nouveaux, puis rattache **tous** les fichiers à leur album. Refaire le même import, ou relancer un import interrompu, n'envoie donc rien de superflu : c'est aussi la **reprise après coupure**.
- Les originaux sont envoyés tels quels, jamais recompressés. Le dossier ou l'album d'origine n'est **jamais modifié ni supprimé**.

Windows : parcours récursif du dossier, sans suivre les liens symboliques (évite les boucles). Android : les albums de la galerie sont les dossiers du stockage multimédia du système, sans sous-dossiers. L'appli demande l'accès aux photos et vidéos (Android 13 et plus : images et vidéos séparément ; avant : accès au stockage). Si l'utilisateur n'accorde qu'un accès partiel (Android 14 et plus), seuls les éléments visibles sont importés et l'appli le dit clairement.

Outils pressentis, à valider au jalon M11 : `photo_manager` (albums de la galerie), `file_picker` (sélecteur de dossier), `desktop_drop` (glisser-déposer de dossiers).

En V1, l'import tourne **tant que l'appli est ouverte au premier plan** (écran maintenu allumé pendant l'import). Un service d'arrière-plan viendra en V2 avec la sauvegarde automatique.

## 7. Modèle de données (SQLite, mode WAL)

Toutes les tables métier portent `user_id` dès la V1. Les IDs publics sont **aléatoires sur 128 bits** (hexadécimal).

| Table         | Colonnes principales                                                                                                                                                                                                                                                                                                                             |
| ------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `users`       | `id`, `name`, `password_hash` (argon2id), `is_admin`, `created_at`                                                                                                                                                                                                                                                                               |
| `sessions`    | `id`, `user_id`, `token_hash` (SHA-256), `device_name`, `created_at`, `last_seen_at`, `expires_at`, `revoked_at`                                                                                                                                                                                                                                 |
| `sources`     | `id`, `user_id`, `label`, `path`, `last_scan_at`, `allow_disk_delete` (faux par défaut) — dossiers externes                                                                                                                                                                                                                                      |
| `media`       | `id`, `user_id`, `kind` (image/gif/video), `mime`, `origin` (managed/external), `source_id`, `rel_path`, `original_name`, `size_bytes`, `width`, `height`, `duration_ms`, `sha256`, `taken_at`, `sort_date`, `added_at`, `file_mtime`, `status` (pending/ready/failed/missing/excluded), `is_favorite`, `deleted_at` (corbeille), `duplicate_of` |
| `tags`        | `id`, `user_id`, `name`, `name_key` (minuscules, unique par utilisateur), `color`                                                                                                                                                                                                                                                                |
| `media_tags`  | `media_id`, `tag_id` (clé primaire composée)                                                                                                                                                                                                                                                                                                     |
| `albums`      | `id`, `user_id`, `name`, `cover_media_id`, `created_at`                                                                                                                                                                                                                                                                                          |
| `album_media` | `album_id`, `media_id`, `added_at`                                                                                                                                                                                                                                                                                                   |
| `jobs`        | `id`, `type` (probe/thumbs/hash/scan), `media_id`, `source_id` (jobs `scan`), `state` (queued/running/failed), `attempts`, `error`, `created_at`                                                                                                                                                                                                 |
| `settings`    | `key`, `value` (réglages serveur : rétention corbeille, taille max d'upload, mode TLS, etc.)                                                                                                                                                                                                                                                     |

Le favori est une colonne de `media` en V1 (un seul compte) ; il deviendrait une table dédiée si la bibliothèque était partagée entre comptes.

Index clés : `media(user_id, deleted_at, <clé de tri>, id)`, un par tri (prise de vue, ajout, nom sans casse, taille), parcouru dans un sens ou dans l'autre, pour la pagination par curseur ; un index partiel `media(user_id, id)` sur les médias prêts, visibles et non doublons, pour le diaporama aléatoire ; `media(user_id, sha256)` pour les doublons ; `media_tags(tag_id, media_id)` pour le filtrage par tag. Migrations : fichiers SQL numérotés embarqués dans le binaire, exécutés au démarrage.

Doublons : deux fichiers de même SHA-256 sont des doublons exacts. Un upload dont le hash existe déjà reçoit une réponse `409` avec l'ID existant. Un doublon trouvé lors d'un scan externe est marqué `duplicate_of` et proposé dans un écran « Doublons » ; **rien n'est supprimé automatiquement**.

Dates : `taken_at` est la date de prise de vue (EXIF des images, `creation_time` des vidéos), vide si absente. `sort_date` = `taken_at`, sinon `file_mtime` (fichier externe), sinon `added_at` : c'est la colonne du tri « date de prise de vue ». Aucun panneau EXIF en V1.

Corbeille : suppression d'un fichier géré = `deleted_at` renseigné, puis purge définitive après un délai réglable (30 jours par défaut), qui efface le fichier et ses miniatures.

Fichiers externes **[décidé]** : à la vidange de la corbeille, le fichier **reste sur le disque**. Sa ligne passe au statut `excluded` (masquée partout, miniatures et tags retirés) pour que le scan suivant ne le réintroduise pas ; un bouton « Réinitialiser les exclusions » par source permet de les faire revenir. L'effacement réel du disque n'a lieu que si `allow_disk_delete` est activé pour cette source, avec un avertissement clair dans l'appli.

## 8. API (REST JSON, préfixe `/api/v1`)

| Méthode et chemin | Rôle |
|---|---|
| `GET /healthz` | Santé (publique) |
| `GET /api/v1/info` | Nom, version, `setup_required`, `cert_fingerprint` : empreinte de la clé publique du certificat auto-signé (publique ; absente en mode domaine) |
| `POST /api/v1/setup` | Code de première configuration + nom + mot de passe ; **désactivé définitivement après usage** |
| `POST /api/v1/auth/login` · `POST /auth/logout` | Ouvrir / fermer la session de cet appareil |
| `GET /api/v1/auth/sessions` · `DELETE /auth/sessions/{id}` | Lister / révoquer les appareils |
| `GET /api/v1/media` | Liste paginée par curseur. Filtres : `kind`, `tag`, `not_tag`, `any_tag`, `album`, `favorite`, `q`, `trash`, `duplicates`, `sort` (`taken`, `added`, `name`, `size`), `order` (`asc`, `desc`), `limit` (100 par défaut, 500 au plus) : voir le point 20 |
| `GET /api/v1/media/{id}` | Détails minimaux (nom, type, dimensions, taille, date) et `tag_ids` |
| `GET /api/v1/media/{id}/thumb` · `/preview` · `/original` | Variantes ; `original` gère les requêtes **Range** (`http.ServeContent`) |
| `POST /api/v1/media` | Upload en flux (multipart, partie `file`), hash calculé à la volée, `409` si doublon : `error.code = duplicate` et l'ID existant dans `error.media_id`. Champ optionnel `album_id` (M6) : le fichier est rattaché à l'album dans la même requête, doublon compris ; `error.restored` vaut `true` quand le doublon était en corbeille et vient d'en sortir |
| `POST /api/v1/media/exists` | Reçoit jusqu'à 1 000 SHA-256 et renvoie ceux déjà présents avec l'ID du média et `in_trash` : sert à l'import en lot pour ne pas renvoyer l'existant |
| `PATCH /api/v1/media/{id}` · `DELETE …` · `POST …/restore` | Favori, mise en corbeille, restauration |
| `POST /api/v1/media/batch` | Actions en lot (1 000 ID au plus) : `favorite`, `unfavorite`, `trash`, `restore`, `add_tag` et `remove_tag` (avec `tag_id`), `add_album` et `remove_album` (avec `album_id`) |
| `GET /api/v1/media/random` | Lot aléatoire déterministe (`seed` obligatoire, `offset`, `count`, mêmes filtres) ; renvoie aussi `total`, la longueur du cycle |
| `GET/POST /tags` · `PATCH/DELETE /tags/{id}` | Gestion des tags |
| `GET/POST /albums` · `PATCH/DELETE /albums/{id}` · `POST/DELETE /albums/{id}/media` | Albums (ajouter un média déjà présent dans l'album est sans effet) |
| `DELETE /api/v1/trash` | Vider la corbeille |
| `GET/POST/PATCH/DELETE /sources` · `POST /sources/{id}/scan` | Dossiers externes (administrateur) |
| `GET /api/v1/jobs/status` | Progression de l'indexation |
| `GET/PUT /api/v1/settings` | Réglages serveur (administrateur) |

Réponses de liste : `{ items, next_cursor }`. Erreurs : `{ error: { code, message } }`, sans détail interne.

## 9. Sécurité

### Modèle de menace
Un attaquant sur le réseau ou sur Internet cherche à lire ou voler des images, à deviner un mot de passe, à prendre la main sur un serveur fraîchement installé, ou à exploiter un décodeur d'images. **Hors périmètre V1** : compromission du serveur lui-même (pas de chiffrement des fichiers sur disque).

### Deux modes d'accès, choisis dans l'assistant de première configuration
Le serveur parle **toujours HTTPS**.

| Mode                                           | Usage                          | Certificat                                                                                                                                                                      |
| ---------------------------------------------- | ------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Privé** (réseau local, Tailscale, WireGuard) | Aucun port ouvert sur Internet | Certificat **auto-signé** généré au premier lancement ; l'appli demande de **confirmer son empreinte** (confiance à la première connexion) puis l'**épingle**                   |
| **Internet**                                   | Serveur joignable de partout   | Nom de domaine + certificat **Let's Encrypt automatique** (`autocert`), ports 80/443 ouverts ; ou serveur placé derrière un proxy inverse (Caddy, nginx) que l'utilisateur gère |

L'assistant **guide** l'installation de Tailscale ou WireGuard (explications dans l'appli) ; il ne les installe pas lui-même **[mon choix]**.

### Première configuration (serveur neuf)
Au premier démarrage, le serveur affiche dans sa console ou ses logs un **code à usage unique**. L'appli le demande pour créer le compte administrateur. Ensuite `POST /setup` est mort. Sans cela, quelqu'un d'autre pourrait « réclamer » un serveur exposé avant son propriétaire. En mode embarqué Windows, l'appli lit le code directement depuis le processus serveur.

### Comptes et sessions
- Mot de passe haché en **argon2id**.
- À la connexion : jeton opaque aléatoire de 256 bits, **stocké haché** (SHA-256) en base, **par appareil**, à expiration glissante (30 jours d'inactivité), révocable depuis l'appli. Côté client, rangé dans le stockage sécurisé du système (Keystore Android, DPAPI Windows).
- **Limitation des tentatives** : par IP et par compte, avec délai croissant ; réponse d'erreur identique que le compte existe ou non ; comparaisons à temps constant.
- **Mot de passe oublié** : commande `omnilibrary-server reset-password` à lancer sur le serveur (en mode embarqué, bouton dans l'écran « Serveur local »).

### Toutes les routes média sont authentifiées
- Jeton dans l'en-tête `Authorization: Bearer …`, **jamais dans l'URL**.
- Accès refusé par défaut (middleware) ; seules exceptions : `/healthz`, `/info`, `login`, `setup` avant configuration.
- `Content-Type` imposé par le serveur selon le type détecté, plus `X-Content-Type-Options: nosniff`.

### Chemins et fichiers
- Le client ne fournit jamais de chemin : seulement des IDs. Les noms de fichiers gérés sont des IDs aléatoires.
- Import en lot : le client n'envoie que le **nom du fichier** (sans chemin) et le **nom d'album** ; l'arborescence de son disque n'est jamais transmise. Le nom d'origine n'est gardé qu'en base.
- Dossiers externes : chemin résolu, liens symboliques suivis puis re-vérifiés, tout ce qui sort de la racine est refusé.
- Upload : taille maximale réglable (4 Go par défaut), type vérifié par les octets d'en-tête, écriture dans un dossier temporaire puis déplacement.

### Décodage isolé
`ffmpeg`/`ffprobe` tournent en **sous-processus** avec délai maximal (30 s), limite de pixels vérifiée par `ffprobe` avant le décodage, un seul thread par tâche. Le serveur ne décode jamais lui-même un média. En Docker : utilisateur non privilégié, système de fichiers racine en lecture seule, `no-new-privileges`. Les binaires ffmpeg sont **mis à jour avec chaque release**.

### Sécurité côté client : tout passe par un client HTTP épinglé
L'appli n'utilise **qu'un seul client HTTP** (`core/api`), qui applique l'épinglage et le jeton. Conséquences à respecter :
- **Images** : un `ImageProvider` personnalisé s'appuie sur un cache disque alimenté par ce client (par exemple `flutter_cache_manager` avec un `FileService` qui utilise le client épinglé). Le chargeur d'images par défaut de Flutter est interdit, car il contournerait l'épinglage et le jeton.
- **Vidéo** : `media_kit`/libmpv ouvre **sa propre connexion**, qui ne passe ni par le client épinglé ni par l'en-tête Bearer. Solution cible : passer l'en-tête via `Media(url, httpHeaders: …)` et faire vérifier le certificat par mpv avec `tls-ca-file` pointant sur le certificat épinglé enregistré sur disque. **Jamais `tls-verify=no`**, qui annulerait l'épinglage pour toutes les vidéos. **Repli** si ce réglage s'avère peu fiable sur Android : un mini proxy local lié à `127.0.0.1` (port aléatoire, chemin secret par session) qui relaie les requêtes Range via le client épinglé. **La décision se prend par un test technique (spike) au jalon M9.**
- En mode Internet avec certificat Let's Encrypt, la validation système standard s'applique ; l'épinglage ne sert qu'en mode privé.

### Journaux et confidentialité
Jamais de jeton, mot de passe ni chemin complet dans les logs. Pas de télémétrie.

## 10. Performance

Budgets cibles (à mesurer, pas encore mesurés) :

| Mesure                                                  | Cible                                                                                                                                                           |
| ------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Première page de la grille côté serveur, 100 000 médias | < 50 ms                                                                                                                                                         |
| Défilement de la grille                                 | 60 images/s en mode profile, sur le Galaxy S26 **et** sur un émulateur Android bridé (pas de téléphone milieu de gamme sous la main) ; marge de sécurité gardée |
| Ouverture de l'appli avec cache chaud                   | première grille < 2 s                                                                                                                                           |
| Diaporama à 1 s                                         | aucune image blanche (préchargement)                                                                                                                            |
| Import                                                  | débit mesuré et documenté ; reprise après redémarrage ; import de 10 000 fichiers à mémoire constante                                                                                                           |

Moyens :
- **Pagination par curseur** (`added_at`, `id`), index couvrants, jamais d'`OFFSET` pour la bibliothèque.
- **Miniatures pré-générées** en WebP, requêtes mises en cache (`Cache-Control: private, max-age=31536000, immutable`, `ETag`) ; version de variante dans l'URL en cas de régénération.
- Grille : cellules de taille fixe, `cacheWidth` à la taille réelle de la cellule, **cache d'images borné** (`imageCache.maximumSizeBytes`), placeholders neutres.
- **File de chargement LIFO** dans le chargeur d'images : au défilement rapide, les cellules visibles passent en premier et les requêtes des cellules déjà sorties de l'écran sont abandonnées. Nombre de connexions par hôte borné.
- **Pool de workers** pour les miniatures (autant que de cœurs moins un), reprise sur la table `jobs`.
- **Import en lot** : fichiers lus et hachés **en flux**, jamais chargés entièrement en mémoire ; lecture et hachage **hors du fil d'interface** ; 3 envois en parallèle (réglable) ; lots de 1 000 empreintes par appel `exists`. Le coût est une double lecture de chaque fichier (hachage, puis envoi des seuls nouveaux), compensé par des relances quasi instantanées.
- Vidéo : lecture directe de l'original avec requêtes Range, décodage matériel.
- GIF : joués dans la visionneuse par le même lecteur que les vidéos (libmpv), pour éviter le décodage de toutes les images en mémoire par Flutter ; repli sur le widget `Image` de Flutter si le test au jalon M9 est mauvais.
- Diaporama aléatoire : le serveur renvoie des **lots** de 30 à 50 IDs dans un ordre mélangé déterministe (graine + décalage ; pas de répétition dans un cycle, retour en arrière possible, réponse < 100 ms pour 100 000 médias). Le client précharge les 3 prochains **aperçus**.
- Un seul fichier d'état par appareil pour les réglages (intervalle, source, comportement vidéo).

## 11. Interface

### Principes « épuré, qui ne fait pas IA »
- Les **images d'abord** : peu d'éléments d'interface, aucune décoration gratuite.
- Le thème est défini par **3 couleurs de base** (fond, texte, accent) ; toutes les autres teintes (surfaces, lignes, survols) en sont **calculées à un seul endroit** (`app/lib/core/theme`). La V1 propose deux variantes sobres, **clair** et **sombre**, plus « suivre le système » ; les valeurs exactes sont fixées avec l'utilisateur au jalon M7. En V2, l'utilisateur pourra modifier ces 3 couleurs ou choisir des variantes plus exotiques sans toucher au reste du code.
- Identité : logo en monogramme typographique **« OL »**, utilisé aussi comme icône d'appli ; icône provisoire dès M0, version soignée à M15.
- Une seule famille de caractères, échelle typographique serrée.
- Surfaces plates, **lignes fines de 1 px** plutôt que des ombres ; coins peu arrondis (4 à 8 px), pas de formes en pilule partout.
- Une seule famille d'icônes, au trait ; **jamais d'emoji comme icône**, pas d'illustrations décoratives.
- Interdits : dégradés violets, effets verre, lueurs, cartes empilées génériques, animations ostentatoires.
- Textes courts, factuels, sans exclamation ni « Oups ! ».

### Écrans
- **Premier lancement** : deux choix : « Héberger ici » (Windows seulement : démarre le serveur embarqué) ou « Me connecter à un serveur » (seul choix sur Android).
- **Connexion au serveur** : adresse, vérification de l'empreinte, connexion. Un seul serveur à la fois, modifiable dans les réglages.
- **Assistant de première configuration** : code, compte, choix du mode (Privé / Internet), guide Tailscale ou WireGuard, dossiers externes.
- **Bibliothèque** : grille réglable (curseur de taille), barre de recherche et filtres (type, tags, favoris, date), tri (date de prise de vue, date d'ajout, nom, taille), mode sélection pour les actions en lot, progression d'indexation.
- **Visionneuse** : plein écran, swipe gauche/droite, zoom et déplacement, lecture vidéo et GIF, actions rapides (favori, tags, album, corbeille).
- **Diaporama** : voir ci-dessous.
- **Tags** : liste, création, couleur, renommage, suppression, filtrage ET / OU / SAUF.
- **Albums**, **Favoris**, **Corbeille**, **Doublons**.
- **Import** : bouton « Importer ». Windows : choisir un dossier ou le glisser dans la fenêtre. Android : choisir un ou plusieurs albums de la galerie. Trois étapes : **aperçu** (albums à créer, cases à cocher, noms modifiables), **progression** (envoyés, déjà présents, ignorés, en erreur ; pause, annulation, nouvel essai des erreurs), **rapport** final.
- **Réglages** : thème, langue (français / anglais), serveur, appareils connectés, dossiers externes, rétention de la corbeille.
- Navigation : barre latérale sur Windows ; barre du bas sur Android. Windows : raccourcis clavier (flèches, espace, Échap, F11) et glisser-déposer de fichiers ou de dossiers pour les importer.

### Diaporama aléatoire
- **Source** : toute la bibliothèque, un ou plusieurs tags, un album, les favoris.
- **Intervalle** : 1 s, 5 s, 10 s, 30 s, 60 s ou valeur libre (minimum 1 s).
- Ordre aléatoire sans répétition dans un cycle ; **swipe manuel** pour passer au suivant ou revenir.
- **Pause et reprise** **[décidé]** : un **appui sur l'image** (clic sur Windows, **Espace** au clavier) fige l'image et le minuteur jusqu'à la reprise ; un indicateur discret « pause » reste visible. En pause, on peut zoomer, déplacer l'image et swiper. Zoomer pendant la lecture met aussi en pause **[mon choix]**. À la reprise, l'intervalle complet repart. Une vidéo ou un GIF en cours est mis en pause avec le reste.
- Un petit bouton de réglages ouvre un panneau (intervalle, source, comportement vidéo) sans quitter le diaporama.
- **Vidéos et GIF** : trois comportements réglables : jouer en entier puis continuer (défaut), couper au bout du minuteur, ignorer.
- Écran maintenu allumé ; plein écran (F11 sur Windows, immersif sur Android) ; transition « aucune » ou fondu court.

## 12. Installation et distribution

### Installation du serveur (trois modes)
1. **Docker** : image multi-architecture (amd64, arm64) publiée sur GHCR, avec `compose.yaml` : volume `/data` (base, cache, configuration) et montage en lecture seule des dossiers existants à indexer. Non privilégié, système racine en lecture seule.
2. **Binaire seul** : archive `omnilibrary-server` pour Windows (amd64) et Linux (amd64, arm64), avec `ffmpeg` et `ffprobe` à côté. Documentation pour un service systemd ou Windows.
3. **Serveur embarqué dans l'appli Windows** (**option** choisie au premier lancement : « Héberger ici » ou « Me connecter à un serveur » ; il reste inactif tant qu'il n'est pas choisi) : l'installeur inclut le serveur et ffmpeg ; l'appli peut démarrer le serveur sur le même PC (écran « Serveur local » : démarrer/arrêter, dossier de données, code de première configuration, adresse du réseau local, aide pare-feu). **[décidé]** En V1, le serveur embarqué **s'arrête quand l'appli se ferme** : l'accès depuis le téléphone ne marche donc que PC allumé et appli ouverte. Un mode « en arrière-plan / au démarrage de Windows » est reporté en V2.

La configuration de démarrage (port, mode TLS, domaine) est modifiable depuis l'appli par l'administrateur ; si elle nécessite un redémarrage, le serveur se relance proprement (Docker : politique `restart: unless-stopped`).

### Livrables
- **Windows** : Flutter produit un dossier (exe + bibliothèques), pas un `.exe` autonome. Livrable : **`OmniLibrary-Setup.exe`** (installeur Inno Setup, avec règle de pare-feu optionnelle) et une archive portable. **[mon choix]**
- **Android** : APK signé avec une clé conservée hors du dépôt (secrets GitHub). APK par architecture plus un APK universel, installation hors Play Store (le Play Store et F-Droid sont hors V1).
- **Systèmes minimaux** : Windows 10 (64 bits) ; Android 8.0 (API 26) ou plus. Confirmé au jalon M0 : Flutter 3.50 accepte dès l'API 24, et `minSdk = 26` est fixé explicitement dans `app/android/app/build.gradle.kts`. Appareils de test : Samsung Galaxy S26 et PC Windows 10.
- **Signature Windows** **[décidé]** : sans certificat, SmartScreen affiche un avertissement au premier lancement. On tente la signature gratuite pour projets open source (par exemple SignPath Foundation) avant la release ; si elle n'est pas obtenue, l'avertissement est documenté dans le README.
- **Release** : sur tag `v*`, GitHub Actions compile les binaires serveur (CGO désactivé), publie l'image Docker, l'installeur Windows et les APK, joint les sommes SHA-256.

### Licences tierces
Le projet est en MIT. ffmpeg et libmpv sont sous LGPL ou GPL **selon la construction**. Règles : utiliser des constructions **LGPL** (sans x264/x265, inutiles pour le décodage et l'encodage WebP/JPEG), les distribuer comme programmes séparés, tenir un fichier `THIRD_PARTY.md` avec avis et liens vers les sources. **À vérifier** pour les constructions exactes livrées (ffmpeg, libmpv fourni par `media_kit_libs_*`) au jalon M13.

## 13. Roadmap par jalons

Chaque jalon = une branche, une PR. Un jalon est terminé quand sa condition est vérifiée et cochée.

| #     | Branche                      | Objectif et livrables                                                                                                                                                                                                                                                                                                          | Terminé quand                                                                                                                                                                                                                      |
| ----- | ---------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| ☑ M0  | `chore/m0-bootstrap`         | LICENSE MIT, `.gitignore` (le dépôt git local existe déjà, branche `main`), `server/` (module Go), `app/` (Flutter Windows + Android), CI (go vet/test, flutter analyze/test), README minimal, icône provisoire « OL », commandes réelles ajoutées à `CLAUDE.md`                                                               | CI verte sur le squelette ; `/healthz` répond ; l'appli s'ouvre sur Windows et sur émulateur Android                                                                                                                               |
| ☑ M1  | `feat/m1-server-core`        | Configuration (options, variables d'environnement, fichier), SQLite WAL, migrations embarquées, routeur `net/http`, logs `slog`, arrêt propre, `/api/v1/info`                                                                                                                                                                  | Tests verts ; base créée au premier lancement ; migrations rejouables sans erreur                                                                                                                                                  |
| ☑ M2  | `feat/m2-server-auth`        | Code de première configuration, argon2id, connexion, sessions par appareil, middleware « refus par défaut », limitation des tentatives                                                                                                                                                                                         | Tests : force brute bloquée, jeton haché en base, média sans jeton → 401, `/setup` inutilisable après usage                                                                                                                        |
| ☑ M3  | `feat/m3-server-tls`         | Certificat auto-signé et empreinte, `autocert` (domaine), HTTPS partout                                                                                                                                                                                                                                                        | Connexion HTTPS en mode privé et en mode domaine ; empreinte exposée par `/info`                                                                                                                                                   |
| ☑ M4  | `feat/m4-server-ingest`      | Upload en flux, détection par octets d'en-tête, SHA-256, doublons (`409`), stockage géré, `POST /media/exists`, dossiers externes + scan, table `jobs`, pool de workers                                                                                                                                                                              | Import de 1 000 fichiers de test ; reprise après arrêt brutal ; doublon refusé ou signalé ; chemin `..` refusé                                                                                                                     |
| ☑ M5  | `feat/m5-server-thumbnails`  | Interface `Thumbnailer` + implémentation ffmpeg, `thumb`/`preview`, image de vidéo, GIF statique, métadonnées via ffprobe (dont la date de prise de vue : EXIF des images, `creation_time` des vidéos), délais et limites, endpoints avec ETag, cache et Range                                                                 | Jeu de fichiers (jpg, png, webp, gif, avif, heic, mp4, mkv) ; fichiers corrompus sans plantage ; débit de miniatures mesuré et noté dans ce document ; décision AVIF/HEIC et outil de lecture de la date de prise de vue consignés |
| ☑ M6  | `feat/m6-server-library-api` | Liste par curseur + filtres + tris (prise de vue, ajout, nom, taille), tags, albums, favoris, corbeille (purge planifiée ; fichiers externes : simple exclusion de la bibliothèque, effacement du disque seulement si l'option de la source est active), actions en lot, ajout idempotent à un album, `album_id` à l'upload (rattachement dans la même requête, doublon compris), `random`, doublons                                    | Jeu de 100 000 lignes : première page < 50 ms (plan de requête vérifié) ; tests des filtres ET/OU/SAUF ; upload avec `album_id` rattaché même pour un doublon                                                                                                                             |
| ☑ M7  | `feat/m7-app-connection`     | Thème clair/sombre défini par 3 couleurs de base, navigation, écran de premier lancement (« Héberger ici » / « Me connecter à un serveur »), traductions FR/EN, ajout de serveur (adresse → `/info` → empreinte → connexion), client HTTP épinglé, stockage sécurisé, liste des appareils, assistant de première configuration | Connexion réussie à un serveur auto-signé et à un serveur à certificat public, sur Windows et Android ; empreinte erronée refusée                                                                                                  |
| ☐ M8  | `feat/m8-app-grid`           | Grille paginée, `ImageProvider` authentifié + cache disque + file LIFO, sélection, recherche/filtres/tri, upload de fichiers (sélecteur + glisser-déposer), progression d'indexation                                                                                                                                                       | Défilement fluide sur 100 000 médias de test (Flutter DevTools, mode profile) sur le Galaxy S26 et sur un émulateur bridé, mémoire bornée                                                                                          |
| ☐ M9  | `feat/m9-app-viewer`         | Visionneuse (swipe, zoom, aperçu puis original), lecture vidéo et GIF avec **spike d'authentification** (en-têtes + CA épinglée, ou mini proxy local), seek par Range                                                                                                                                                          | Vidéo lue, avec seek, via TLS épinglé sur Windows et Android ; test montrant qu'un certificat non épinglé est refusé                                                                                                               |
| ☐ M10 | `feat/m10-app-organize`      | Tags (création, couleur, assignation, lot, filtres ET/OU/SAUF), albums, favoris, corbeille, écran Doublons                                                                                                                                                                                                                     | Parcours complets testés ; actions en lot sur 500 médias sans blocage                                                                                                                                                              |
| ☐ M11 | `feat/m11-app-import` | Import en lot : choix d'un dossier (Windows : sélecteur + glisser-déposer) ou d'albums de la galerie (Android, permissions comprises), analyse et aperçu (albums à créer, cases à cocher, noms modifiables), hachage et envoi en flux (3 en parallèle), pause/annulation/reprise, rapport final | Import de 10 000 fichiers répartis en 3 sous-dossiers = 3 albums corrects, mémoire constante ; refaire le même import n'envoie aucun fichier ; coupure réseau puis relance = même résultat ; dossier d'origine intact ; essai réussi sur le Galaxy S26 avec un vrai album de galerie |
| ☐ M12 | `feat/m12-app-slideshow`     | Diaporama aléatoire, swipe manuel, **pause/reprise** (appui ou Espace), réglages (intervalle, source, comportement vidéo), préchargement                                                                                                                                                                                       | Intervalle de 1 s sans image blanche (Galaxy S26 et émulateur bridé) ; la pause fige bien image et minuteur ; pas de répétition dans un cycle                                                                                      |
| ☐ M13 | `feat/m13-install-modes`     | Dockerfile + compose, archives binaires avec ffmpeg, serveur embarqué Windows optionnel (écran « Serveur local »), commande `reset-password`, `THIRD_PARTY.md`, docs d'installation par mode                                                                                                                                                              | Chaque mode installé **de zéro** sur une machine propre jusqu'à une bibliothèque fonctionnelle ; licences vérifiées                                                                                                                |
| ☐ M14 | `fix/m14-hardening`          | Passe sécurité (liste de contrôle section 9), corpus de fichiers malformés, audit des dépendances, passe performance sur 100 000 médias, budgets de la section 10 mesurés                                                                                                                                                      | Tous les budgets mesurés et notés ; aucune faille connue ouverte ; protections testées                                                                                                                                             |
| ☐ M15 | `chore/m15-release-v1`       | Workflow de release GitHub Actions, installeur Inno Setup, APK signés, image Docker publiée, README FR/EN, tag `v1.0.0`                                                                                                                                                                                                        | Release téléchargeable et installable par quelqu'un d'autre en suivant uniquement le README                                                                                                                                        |

Ordre : M2 et M3 précèdent l'appli, car elle se connecte à un serveur déjà sécurisé ; M6 précède M8 pour que la grille travaille sur la vraie API ; M11 (import en lot) suit M10, car il crée des albums.

## 14. Qualité et conventions

- **Tests** : table-driven en Go, base SQLite temporaire ; tests d'intégration ffmpeg exécutés seulement si l'outil est présent ; tests de widgets Flutter pour les écrans clés. Chaque bugfix ajoute un test de non-régression.
- **Appareils de test** : Samsung Galaxy S26 et PC Windows 10 ; un émulateur Android bridé valide les budgets sur un matériel moins puissant.
- **CI** : à chaque PR : `gofmt`, `go vet`, `go test`, `flutter analyze`, `flutter test`.
- **Style** : voir `CLAUDE.md` (simplicité, anglais dans le code, Conventional Commits, une branche par jalon).
- **Dépendances** : peu nombreuses, chacune justifiée dans la PR ; audit à M14.

## 15. Choix de l'assistant, acceptés par défaut

Les réponses de l'utilisateur du 2026-11-29 ont tranché toutes les questions de conception (section 3). Restent ces choix de l'assistant, que l'utilisateur n'a pas contredits ; ils restent modifiables :

1. Flutter, Go, ffmpeg en sous-processus sans libvips, Riverpod, jetons opaques plutôt que JWT.
2. L'assistant de première configuration **guide** Tailscale/WireGuard sans les installer.
3. Détails d'un média en V1 : nom, type, dimensions, taille, date. Pas de panneau EXIF, mais la date de prise de vue sert au tri.
4. Windows : installeur Inno Setup + archive portable.
5. Dossier de ce document : `docs/CONCEPTION.md` (et non le chemin par défaut des spécifications).
6. GIF joués par libmpv dans la visionneuse (repli : widget `Image`).
7. Pas de génération de code (`build_runner`) côté Flutter.
8. Lecture de la date de prise de vue : `ffprobe` en priorité ; à défaut, un petit lecteur EXIF en Go pur, limité aux premiers octets du fichier. Choix fait au jalon M5 : **les deux, selon le format** (point 19).
9. Zoomer pendant le diaporama met en pause ; à la reprise, l'intervalle complet repart.
10. Mot de passe oublié : `omnilibrary-server reset-password`. Corbeille : 30 jours. Upload maximal : 4 Go. Intervalle minimal du diaporama : 1 s. Langue de l'interface : celle du système, modifiable.
11. Pas de téléphone milieu de gamme disponible : budgets de performance vérifiés sur le Galaxy S26 et un émulateur bridé, avec marge.
12. Import en lot : albums plats (sous-dossier imbriqué = album « parent / enfant »), album de la racine seulement si elle contient des fichiers, fusion avec un album existant de même nom proposée dans l'aperçu (section 6).
13. Android : l'import tourne au premier plan seulement en V1 ; le service d'arrière-plan arrive en V2 avec la sauvegarde automatique.
14. Configuration du serveur (M1) : fichier **JSON** (bibliothèque standard, pas de dépendance YAML/TOML) ; priorité options > variables `OMNILIBRARY_*` > fichier > défauts. `/api/v1/info` est livré par étapes : `name` et `version` en M1, `setup_required` en M2, l'empreinte du certificat en M3. La migration `0001` ne crée que `settings` : chaque jalon ajoute ses propres tables.
15. Authentification (M2) : argon2id via `golang.org/x/crypto/argon2` (la bibliothèque standard n'en a pas), paramètres 19 Mio / 2 passes / 1 fil, stockés dans le hash au format PHC. Le code de première configuration (12 caractères, `XXXX-XXXX-XXXX`) vit en mémoire et est écrit dans les logs au démarrage tant qu'aucun compte n'existe ; un redémarrage avant la configuration en génère un nouveau. Dates en secondes Unix. Une session s'expire après 30 jours **sans usage** (l'échéance est repoussée au plus une fois par heure, pour éviter une écriture par requête). Limitation des tentatives : 5 échecs gratuits par nom de compte (existant ou non) et 20 par IP, puis attente doublée de 1 s à 15 min, état en mémoire ; l'IP est celle de la connexion TCP, donc derrière un proxy inverse tous les clients partagent la même limite (`X-Forwarded-For` n'est pas cru, car falsifiable). Le contrôle et la tentative s'exécutent sous un verrou unique, sinon une rafale de requêtes simultanées passerait toutes le contrôle avant que le premier échec soit compté ; cela sérialise aussi les connexions et borne la mémoire d'argon2 à un hachage à la fois. Contreparties assumées : quelqu'un qui connaît le nom du compte peut le bloquer 15 min au plus ; un attaquant qui change d'IP et de nom à chaque essai (donc hors des deux limites) peut occuper le verrou et ralentir les connexions légitimes, à traiter en M14. Le code de première configuration est écrit directement sur stderr, pas par le logger, pour que `-log-level error` ne le cache pas : c'est l'exception voulue à « jamais de secret dans un log ». Le refus par défaut est un `/api/v1/` « attrape-tout » authentifié : une route future est fermée tant qu'on ne l'ouvre pas explicitement.

16. `omnilibrary-server reset-password` (section 9) est livré avec M13, avec le bouton de l'écran « Serveur local » (décidé par l'utilisateur le 2026-11-29). D'ici là, un mot de passe oublié oblige à supprimer la base.

17. TLS (M3), décidé par l'utilisateur le 2026-11-29 : **l'empreinte est le SHA-256 de la clé publique** (SPKI), pas du certificat, affichée en hexadécimal majuscule séparé par des deux-points (`04:4A:…`, comme `openssl`). On peut ainsi réémettre le certificat avec la même clé (adresse ajoutée aux SAN pour la vérification de nom de mpv en M9, expiration) sans que les appareils appairés aient à reconfirmer ; l'appli M7 épingle donc la clé, pas les octets du certificat. Le certificat auto-signé (ECDSA P-256, 10 ans, SAN : `localhost`, boucle locale, nom de la machine, adresses des interfaces) vit dans `<data>/tls/` ; supprimer `cert.pem` en gardant `key.pem` en émet un nouveau sous la même clé ; une clé absente ou illisible est une erreur et n'est jamais remplacée en silence (l'appli devrait sinon tout reconfirmer sans prévenir). L'empreinte est écrite sur stderr à chaque démarrage, à côté du code de première configuration, sans passer par le logger. Réglages `tls` (`private` par défaut, ou `domain`) et `domain` : options, variables et fichier JSON comme `addr` ; leur édition depuis l'appli (section 12) passera par la table `settings`, à traiter avec M7 et M13. Le mode `domain` utilise `autocert` avec liste blanche du nom et cache dans `<data>/autocert/` ; il écoute sur `:443` par défaut et sur `:80`, où seul le défi HTTP-01 est servi (le reste est redirigé vers HTTPS, jamais l'API) ; TLS-ALPN-01 sur `:443` fonctionne même si le port 80 n'est pas joignable de l'extérieur. Un mode `domain` sans nom, un nom avec schéma ou port, ou un nom sans mode `domain` sont refusés au démarrage. `autocert` ajoute `golang.org/x/net` et `golang.org/x/text` (idna) en dépendances indirectes. Il n'y a plus d'écoute HTTP pour l'API.

18. Ingestion (M4), décidé par l'assistant sauf le point `409` (choisi par l'utilisateur le 2026-11-29) :
    - **Envoi** : le corps multipart est lu en flux (`MultipartReader`, jamais mis en mémoire ni dans un fichier par le serveur HTTP), seule la partie `file` compte. Le type vient des 512 premiers octets (JPEG, PNG, GIF, WebP, BMP avec contrôle de l'en-tête DIB, AVIF/HEIC et MP4/MOV par marque `ftyp`, MKV/WebM par type de document EBML, AVI ; les marques vidéo sont listées une à une, car le même conteneur porte aussi de l'audio `M4A`, des RAW Canon CR3 et du JPEG 2000) : `415 unsupported_type` sinon. Le SHA-256 est calculé pendant l'écriture dans `<data>/tmp`. **Ordre : fichier temporaire (fsync) → déplacement dans `library/ab/cd/<id>.<ext>` → `INSERT` gardé par `WHERE NOT EXISTS`** : un arrêt brutal laisse au pire un fichier non référencé, jamais une ligne sans fichier. `tmp` est vidé au démarrage. Aucun balayage des fichiers non référencés en M4 (à traiter en M14). Le nom d'origine est réduit à son nom de base (`/` et `\` coupent, caractères de contrôle retirés, 255 caractères) et ne sert que d'étiquette. La taille maximale (4 Gio) est le défaut du réglage `max_upload_bytes` (point 20) ; `413 too_large` au-delà.
    - **Doublons** : un index unique partiel `media(user_id, sha256) WHERE duplicate_of IS NULL` garantit **un seul original par contenu**. Les envois simultanés d'un même fichier n'en stockent qu'un. Réponse `409` avec `error.code = duplicate` et `error.media_id`. `POST /media/exists` suit la même règle (1 000 empreintes au plus, 64 caractères hexadécimaux, majuscules acceptées). **Quand un original quitte la bibliothèque, un de ses doublons prend sa place** (`handOver`, dans la même transaction) : sans cela, la base annulerait d'un coup le `duplicate_of` de toutes les copies et l'index unique refuserait. C'est ce que fait la suppression d'une source (ses propres doublons partent d'abord) ; la purge de la corbeille (M6) devra appeler la même fonction. Limites connues : (1) un original en corbeille, `missing` ou `excluded` : traité en M6 (point 20) ; (2) quand le fichier d'un original externe est modifié, sa ligne est remise à zéro mais ses doublons continuent de pointer vers elle.
    - **File de tâches** : un job terminé est supprimé, un job en échec reste avec son erreur. Au plus un job actif par type et cible (index unique partiel : mettre deux fois en file est sans effet). Trois tentatives, pool de workers de (cœurs − 1, au moins 1), attente de 1 s quand la file est vide. Un job pris est marqué en une seule instruction (`UPDATE … RETURNING`). **Reprise** : au démarrage, les jobs restés `running` repassent en `queued`, sauf s'ils ont épuisé leurs tentatives (alors `failed`, car ils sont peut-être la cause du plantage) ; un arrêt propre ne compte pas comme tentative. M4 ne traite que `scan` et `hash` ; `probe` et `thumbs` arrivent avec M5, et les médias restent `pending` jusqu'à ce que M5 les passe à `ready`.
    - **Dossiers externes** : réservés à l'administrateur (la session porte `IsAdmin`). Le chemin doit être absolu, sans `..`, désigner un dossier existant ; il est résolu (liens suivis) et stocké résolu. Il est refusé s'il en chevauche un autre, dans un sens ou dans l'autre, ou s'il chevauche le dossier de données. L'ajout met un premier scan en file ; la suppression d'une source fait oublier ses médias (cascade) et ne touche aucun fichier. Les erreurs du système de fichiers sont amputées du chemin avant d'être journalisées ou stockées.
    - **Scan** : il compare le dossier à une table en mémoire (chemin relatif → taille, date) et n'ouvre que les fichiers nouveaux ou modifiés. Sont ignorés : fichiers et dossiers cachés (`.x`), `desktop.ini`, `Thumbs.db`, types non pris en charge. Un lien symbolique n'est suivi que vers un **fichier resté dans la source** ; les liens vers des dossiers ne sont pas suivis (pas de boucle). Un fichier modifié voit sa ligne remise à zéro (hash, doublon, date de prise de vue) et repasse en `pending` ; un fichier absent passe `missing` (la ligne reste) ; revenu, il repasse `pending` ; une ligne `excluded` n'est jamais touchée. Si une partie de l'arborescence est illisible, rien n'est marqué `missing` cette fois-là. Chaque job `hash` est mis en file **dans la même transaction que sa ligne**. `sort_date` vaut la date de modification du fichier en attendant la date de prise de vue (M5). Pas de rescan périodique en M4 : le rescan est manuel (`POST /sources/{id}/scan`), le périodique viendra avec les réglages (M6, M13).
    - **Hachage externe** : lu par blocs de 1 Mio (un arrêt n'attend pas la fin d'un fichier de 4 Gio). Le doublon est marqué `duplicate_of` par une seule instruction SQL, jamais supprimé. Un fichier disparu passe `missing` ; un lien détourné hors de la source après le scan passe `failed`.
    - **Mesures et vérifications (M4)** : 1 000 envois puis les mêmes 1 000 refusés en doublon : 14 s (un fsync par fichier). 1 050 fichiers (50 doublons) scannés et hachés par 4 workers : 11 s, soit environ 100 fichiers par seconde ; la cause n'a pas été mesurée, l'hypothèse est le coût des validations SQLite (trois par job : prise, suppression, plus celles du scan), et `synchronous(NORMAL)` en mode WAL est une piste à mesurer dans la passe performance de M14. Arrêt brutal vérifié avec le binaire : 15 000 petits fichiers, `taskkill /F` pendant le scan (2 000 lignes écrites, job de scan en cours) alors qu'un envoi lent était en cours et interrompu (fichier temporaire partiel) ; après relance, 15 000 lignes toutes hachées, aucun échec, `tmp` vide, dossier source intact.
    - Aucune dépendance ajoutée.

19. Miniatures (M5), décidé par l'assistant (plan validé par l'utilisateur le 2026-11-29) :
    - **Chaîne** : un envoi géré, ou un fichier externe dont le hachage vient de se terminer, met un job `probe` en file (dans la même transaction que la ligne). `probe` enregistre dimensions, durée, `taken_at` et `sort_date`, refuse l'image au-delà de **250 millions de pixels** avant tout décodage, puis met `thumbs` en file. `thumbs` écrit `thumb` (360 px) et `preview` (1920 px) en WebP dans `cache/<id>/` (fichier temporaire puis déplacement), passe le média à `ready` et note `thumbs_at` (migration `0004`, qui met aussi en file un `probe` pour les lignes M4 déjà hachées). Les doublons ont leurs miniatures aussi (écran « Doublons »). Un fichier externe modifié voit `thumbs_at` remis à zéro par le scan : ses anciennes variantes ne sont plus servies (`not_ready`) jusqu'à la régénération.
    - **ffmpeg absent** : `ffmpeg` et `ffprobe` sont cherchés dans le `PATH` (M13 y branchera les binaires livrés) ; absents, **ou si `ffprobe` ne connaît pas `-show_stream_groups`** (sans lui, une mosaïque serait prise pour sa première tuile, et un `ffprobe` qui ne connaît pas l'option échoue sur chaque fichier, ce qui marquerait toute la bibliothèque `failed` sans reprise ; l'option date d'un ffmpeg récent, essayée avec 9.0, CI avec 8.1, et le `ffmpeg` des paquets Ubuntu 24.04 (6.1) est probablement trop ancien : **à prévoir pour l'image Docker de M13**), le serveur démarre avec un avertissement, ne déclare pas les gestionnaires `probe` et `thumbs`, et la file **laisse en attente** les jobs d'un type sans gestionnaire (avant M5, ils passaient en `failed`) : ils s'exécutent au premier démarrage avec ffmpeg.
    - **Un rendu = un seul ffmpeg, un seul décodage** : `split` en deux sorties, **un fil** pour le décodeur, les filtres et chaque encodeur (`-threads 1` avant `-i` ne limitait que le décodeur : un processus montait à 44 fils, 8 avec `-filter_complex_threads 1` et `-threads 1` sur chaque sortie ; le pool de workers est ce qui occupe les cœurs), 30 s maximum, `-protocol_whitelist file`, entrée donnée en `file:<chemin absolu>` (un nom commençant par `-` ou contenant `:` ne peut être pris ni pour une option ni pour un protocole). Vidéo : `-ss` à 10 % de la durée, placé avant `-i`. Pas d'agrandissement d'une image plus petite que le côté demandé. WebP qualité 75, **niveau de compression 2** (le défaut 4 coûte un tiers de temps de plus pour un fichier 2 % plus petit). Les erreurs de ffmpeg sont amputées des chemins avant d'être journalisées.
    - **Dimensions et orientation** : `width`/`height` sont celles de l'image **telle qu'elle s'affiche**. Vidéo : rotation lue par ffprobe (`side_data`), échangée pour ±90°. JPEG : orientation EXIF 5 à 8, échangée de même. ffmpeg redresse lui-même image et vidéo (vérifié avec un JPEG d'orientation 6 et un MP4 tourné de 90°). La durée n'est gardée que pour les vidéos (ffprobe donne 40 ms à une image fixe).
    - **Date de prise de vue** (décision du point 8) : **JPEG : lecteur EXIF en Go pur** sur les 64 premiers Kio (date de prise de vue, sinon de numérisation, sinon `DateTime`, lue en UTC faute de fuseau ; et orientation). Raison mesurée : ffprobe n'expose l'EXIF qu'avec `-show_frames`, qui **décode** une image (environ 0,5 s de plus sur un JPEG de 48 Mpx, soit presque le coût d'une miniature, contre 0,1 s pour la lecture des flux). **Vidéos et autres images : `creation_time`** donné par ffprobe (conteneur, sinon flux) quand il existe. Limite connue : l'EXIF de PNG, WebP, HEIC et AVIF n'est pas lu ; sans `creation_time` ces fichiers retombent sur la date du fichier ou d'ajout. À revoir si un vrai HEIC de téléphone montre qu'il manque.
    - **Échec** : si ffprobe ou ffmpeg échoue (fichier corrompu, délai dépassé, image trop grande, mosaïque), le média passe `failed` **sans nouvelle tentative** (même réponse à chaque fois) ; le fichier reste servi par `/original`, `/thumb` et `/preview` répondent `404 no_preview` (l'appli affiche « aperçu indisponible »), ou `404 not_ready` tant que les jobs n'ont pas tourné. Un arrêt du serveur pendant un job n'est pas un verdict : le job reprend. Un média `failed` n'est pas réessayé automatiquement (par exemple après une mise à jour de ffmpeg) : à prévoir si le besoin se confirme.
    - **AVIF et HEIC (décision demandée par le jalon)** : les images simples sont décodées (AVIF : AV1 ; HEIC : HEVC, avec la construction ffmpeg 9.0 « full » utilisée ici ; essais sur un AVIF produit par ffmpeg et sur les échantillons HEIC de Nokia, non ajoutés au dépôt faute de licence). **Les images en mosaïque (« tile grid »), c'est-à-dire la plupart des HEIC et AVIF de téléphone, dont tous les iPhone, ne sont pas recollées par ffmpeg** : la ligne de commande n'en sort qu'une tuile (640×360 au lieu de 1440×960 sur l'échantillon testé). Une miniature de tuile serait fausse sans le dire : ffprobe signale ces fichiers (`stream_groups` de type « Tile Grid ») et ils passent `failed`. Piste vérifiée à la main : recoller les tuiles avec `color` puis `overlay` aux décalages que donne ffprobe (1440×960 obtenu) ; à faire si les mosaïques s'avèrent courantes dans la bibliothèque. **Aucun HEIC de téléphone réel n'a été essayé** : à tester avec un fichier du Galaxy S26 ou d'un iPhone. La construction ffmpeg livrée (LGPL, M13) devra être revérifiée sur ces points.
    - **Endpoints** : `GET /media/{id}` ajoute `width`, `height`, `duration_ms`, `date` (`sort_date`) et `thumb_version` (`thumbs_at`, nul tant qu'il n'y a pas de miniature) ; un média `excluded` est introuvable, la corbeille n'est pas encore filtrée (M6). `thumb` et `preview` : `ETag` = `thumbs_at`, `Cache-Control: private, max-age=31536000, immutable` ; l'appli ajoute `?v=<thumb_version>` à l'URL pour récupérer une nouvelle version (le serveur ignore ce paramètre). `original` : `ETag` = taille et date du fichier, `Cache-Control: private, no-cache`, requêtes Range par `http.ServeContent`, type imposé par le serveur ; le chemin est **résolu de nouveau à chaque requête** (liens suivis, sortie de la source refusée). Toutes ces routes filtrent par `user_id`.
    - **Mesures** (PC de développement : Ryzen 5 2600, 6 cœurs, 12 fils ; 11 workers comme le serveur ; ffmpeg 9.0 ; 200 photos JPEG de 12 Mpx bruitées, environ 7 Mo chacune, donc plutôt lourdes) : **8,8 photos par seconde** avec le niveau de compression 4, 11,8 avec le niveau 2, puis **13,1 photos par seconde** une fois chaque étape ramenée à un fil (le niveau 2 et un fil par étape sont retenus), soit environ 2 h 10 pour 100 000 photos de ce poids (extrapolation, non mesurée). Pour une photo : lecture des flux 0,05 à 0,08 s, décodage seul 0,2 s, rendu des deux variantes 0,36 s, dont plus de la moitié pour la variante de 1920 px. C'est assez rapide pour la première indexation d'une grande bibliothèque : **libvips n'est pas branché**, l'option reste ouverte derrière `Thumbnailer`. `lowres` de ffmpeg n'accélère pas le décodage JPEG ici. Vidéos non mesurées (à faire en M14). Reproduction : `go test ./internal/media -run NONE -bench Previews -benchtime 1x`.
    - **Vérifications** : jeu de fichiers JPEG, PNG, WebP, GIF animé, AVIF, MP4, MKV, WebM, plus un JPEG avec EXIF, un MP4 tourné et des échantillons HEIC, passés par le **vrai serveur** (envoi par HTTPS, miniatures lues, Range obtenu en 206). Fichiers abîmés (octets d'en-tête PNG suivis de bruit, JPEG et MP4 tronqués) : aucun plantage, aucun job en échec ; le bruit est `failed`, le MP4 tronqué aussi, le JPEG tronqué est `ready` (ffmpeg décode ce qu'il en reste). Les tests d'intégration ne tournent que si `ffmpeg` est dans le `PATH` ; la CI télécharge une construction statique de ffmpeg 8.1 (celle d'Ubuntu est trop ancienne) ; la CI de la PR #7 est verte, et les tests ffmpeg y ont bien tourné (le paquet `thumbs` y prend 3,6 s, contre une fraction de seconde s'ils étaient ignorés).
    - **Reste à faire plus tard** : la purge de la corbeille efface aussi `cache/<id>/` (fait en M6) ; M4 ne balaie pas non plus les fichiers non référencés (M14).
    - Aucune dépendance ajoutée.

20. Bibliothèque (M6), décidé par l'assistant sauf les deux points marqués « utilisateur » (2026-11-30) :
    - **Liste** : curseur opaque (clé du tri, id, sens), lié au tri et au sens : un curseur d'un autre tri est refusé (`400`), faute de quoi des médias seraient sautés ou répétés. L'`id` départage les égalités. Par défaut `taken`, le plus récent d'abord ; `added` et `size` aussi du plus récent ou du plus gros ; `name` de A à Z, sans tenir compte de la casse (ASCII seulement, `COLLATE NOCASE`) ; `order` inverse le sens. La liste cache la corbeille, les médias `excluded` et **les doublons** (`duplicate_of` non nul) ; `duplicates=true` liste ces copies, avec `duplicate_of` pour l'écran « Doublons », et `trash=true` liste la corbeille, copies comprises. Un média `missing` reste listé. `q` cherche une sous-chaîne du nom (`%` et `_` sont des caractères ordinaires). `tag` répété = ET, `any_tag` = OU, `not_tag` = SAUF, 50 au plus en tout. Un champ `favorite` figure dans chaque média ; `GET /media/{id}` ajoute `tag_ids`.
    - **Corbeille et purge** : 30 jours par défaut (réglage `trash_days`), purge au démarrage puis toutes les heures, ou tout de suite par `DELETE /trash`. Un média géré part avec sa ligne, son fichier et `cache/<id>/` (le fichier après la validation, pour ne jamais laisser une ligne sans fichier). Un média externe est **exclu** : la ligne reste, masquée, **sans son hash** (un hash gardé ferait refuser le même contenu pour toujours, avec l'id d'un média illisible), sans tags, albums, couverture, jobs ni miniatures ; le fichier reste sur le disque, sauf si sa source a `allow_disk_delete` (réglé par `PATCH /sources/{id}`, dossier résolu avec les contrôles de `/original` ; un lien interne à la source, que le scan suit, est supprimé lui-même et jamais sa cible, qui est un autre média ; si l'effacement échoue, le média est exclu). Avant de partir, un original passe son rôle à un de ses doublons (`handOver`). Les jobs en file du média sont supprimés dans la même transaction, et les mises à jour des gestionnaires `hash`, `probe` et `thumbs` laissent une ligne `excluded` telle quelle (sans rien mettre en file), pour qu'un job déjà en cours ne la ressuscite pas ; le seul reste possible de cette course est un dossier de miniatures orphelin, que le balayage de M14 retirera. Chaque média est purgé dans sa propre transaction : un échec n'arrête pas les autres.
    - **Doublons et corbeille** (utilisateur) : envoyer le contenu d'un original en corbeille le **restaure** (`409 duplicate` avec `restored: true`). Comme l'import interroge `exists` d'abord et n'envoie que les absents, `exists` signale `in_trash: true` : l'appli (M11) restaure alors par `POST /media/batch` (`restore`) sans renvoyer le fichier, puis le rattache à son album. **Limite acceptée** : tant qu'un original est en corbeille, ses copies restent cachées de la liste (le contenu disparaît de la bibliothèque), et la purge fait passer une copie au rôle d'original. Même chose avec un original `missing`.
    - **Tags et albums** : nom de tag unique par utilisateur sans tenir compte de la casse (`409 already_exists`), couleur `#rrggbb`, noms de 1 à 64 caractères sans caractère de contrôle. Albums plats, **sans ordre propre** (la colonne `position` du modèle est retirée) et **sans nom unique** (l'import cherche un album par son nom avant d'en créer un) ; `media_count` ne compte que les médias visibles ; la couverture est un média de l'album (`PATCH`, vide pour l'effacer). Les ajouts sont idempotents ; un id inconnu, d'un autre utilisateur ou exclu est ignoré sans réponse, pour qu'un client ne puisse pas sonder les ids ; un tag ou un album étranger est un `404`. `album_id` à l'upload peut venir avant ou après le fichier ; avant, un album inconnu est refusé (`404`) sans lire le fichier.
    - **`random`** : `seed` obligatoire ; tous les id prêts (copies et corbeille exclues) sont triés par id puis mélangés (PCG de `math/rand/v2`) : même graine, même ordre, aucun média répété dans un cycle, et on peut revenir en arrière. 30 médias par défaut, 100 au plus. Si la bibliothèque change entre deux pages, les positions se décalent un peu.
    - **Réglages** : `GET/PUT /settings` (administrateur), les deux champs obligatoires : `trash_days` (1 à 3650, 30 par défaut) et `max_upload_bytes` (4 Gio par défaut, 1 Tio au plus : au-delà, l'arithmétique de l'envoi déborderait), appliqué aux envois suivants. Le rescan périodique des dossiers externes n'est **pas** livré : il viendra avec son réglage (M13).
    - **Mesures** (100 000 médias, dont 97 500 visibles, PC de développement, sans `ANALYZE` comme le serveur) : **première page 1 à 10 ms** et page profonde 1 à 4 ms, quel que soit le tri, avec un plan qui parcourt l'index dans l'ordre (budget : 50 ms). Filtres : vidéos 5 à 8 ms, album 10 ms, sans un tag 4 à 10 ms, un tag 14 à 22 ms (courant) ou 41 à 48 ms (rare), plusieurs tags 19 ms, copies 40 à 50 ms, favoris 70 à 95 ms, corbeille 5 à 12 ms (elle se trie elle-même : petite par nature). **Recherche par nom : 0,85 s avec les tris prise de vue et taille** (parcours complet, une ligne de table lue par média), 35 à 120 ms avec les autres : à revoir en M14. `random` : 63 ms (budget : 100 ms). Deux choix de requête viennent de ces mesures : `+id IN (sous-requête)` pour les tags et l'album, car laissé à lui-même SQLite parcourait tout l'index pour un tag rare (0,9 s) ou triait tous les médias d'un tag courant (87 ms) ; et un index partiel couvrant, imposé par `INDEXED BY`, pour `random`, car sans statistiques SQLite lisait les lignes de la table (110 ms). Le test `TestALargeLibraryIsReadThroughIndexesWithinItsBudgets` (ignoré avec `-short`) échoue toujours si un plan perd son index ; avec `OMNILIBRARY_BUDGETS=1` il vérifie aussi les budgets de temps (50 ms, 100 ms), que la CI ne contrôle pas : un runner partagé est trop irrégulier pour une limite en millisecondes.
    - **Reste à faire plus tard** : « Réinitialiser les exclusions » d'une source (section 7) n'a pas de route : à ajouter avec l'écran qui l'appelle (M10), et elle devra remettre un job `hash` en file pour chaque ligne rendue ; les fichiers non référencés (M14) ; recherche par nom plus rapide (M14).
    - Aucune dépendance ajoutée.
21. Connexion de l'appli (M7), décidé par l'assistant, palettes validées par l'utilisateur (2026-12-02) :
    - **Thème** : clair `#F7F6F3` / `#1A1A1A` / accent `#2F5D8A`, sombre `#121212` / `#E8E6E1` / accent `#7FA6CC` (fond / texte / accent). Surfaces et lignes sont des mélanges fond-texte calculés dans `core/theme`.
    - **Empreinte** : `dart:io` ne donne que le certificat entier ; `core/api/fingerprint.dart` en extrait la clé publique (DER) pour obtenir exactement l'empreinte du serveur. Vérifié contre un vrai serveur Go.
    - **Première connexion** : l'appli lit le certificat présenté (poignée de main TLS acceptée **seulement pour le lire**, socket fermée avant tout octet envoyé), affiche son empreinte, puis ne parle plus qu'à travers le client épinglé. Un certificat de confiance système n'est pas épinglé.
    - **Stockage** : adresse, empreinte, jeton **et** réglages (thème, langue) dans le stockage sécurisé : deux mots de préférences ne justifient pas un second mécanisme.
    - **Assistant de première configuration** : code et compte seulement. Le choix du mode Privé/Internet, le guide Tailscale/WireGuard et les dossiers externes viennent avec les réglages serveur qui leur correspondent (à placer dans un jalon ultérieur : à décider).
    - « Héberger ici » est affiché, désactivé, sur Windows : le serveur embarqué est livré en M13.
    - **Dépendances ajoutées** : `flutter_riverpod` (décision de départ), `flutter_secure_storage` (Keystore, DPAPI), `intl` et `flutter_localizations` (fichiers `.arb`), `crypto` (SHA-256). Le code des traductions est généré par `flutter pub get` et n'est pas versionné.
    - **Reste à faire en M13** : l'essai de connexion à un serveur à certificat public (domaine, Let's Encrypt) sur Windows et sur Android. Fait en M7 : serveur auto-signé sur Windows et sur le Galaxy S26, branche « confiance système » vérifiée sur un site public.
    - **Prérequis Windows** : `flutter_secure_storage_windows` compile avec ATL ; le composant Visual Studio « C++ ATL pour les derniers outils de build » doit être installé.

## 16. Questions ouvertes

Aucune à ce jour.

## 17. Pistes V2

Sauvegarde automatique de la galerie du téléphone, avec synchronisation continue d'un album ou d'un dossier · liens de partage temporaires · panneau EXIF et carte · cache hors-ligne Android · thèmes personnalisables (3 couleurs de base modifiables, variantes plus exotiques) · verrouillage de l'appli (code, biométrie) · plusieurs serveurs enregistrés · doublons visuels · vue « Dossiers » · multi-utilisateurs · serveur embarqué en arrière-plan · QR code de couplage · BlurHash pour les placeholders de la grille · client iOS/macOS/Linux grâce à Flutter · conversion des GIF lourds en vidéo · option par dossier externe du serveur pour créer des albums à partir de ses sous-dossiers.
