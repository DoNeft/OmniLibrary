# OmniLibrary

Stockage d'images, GIF et vidéos auto-hébergé : un **serveur** qui stocke, une **appli** (Windows, Android) qui consulte.

Statut : en développement, jalon M0 (squelette). Rien n'est encore utilisable. Le plan complet est dans [`docs/CONCEPTION.md`](docs/CONCEPTION.md).

## Contenu du dépôt

| Dossier | Rôle |
|---|---|
| `server/` | Serveur en Go (bibliothèque standard, SQLite, ffmpeg en sous-processus) |
| `app/` | Appli Flutter pour Windows et Android |
| `docs/` | Document de conception |

## Développer

Prérequis : Go 1.27, Flutter 3.50 (Android SDK avec NDK 28.2 ; Visual Studio avec la charge de travail « Développement Desktop en C++ » pour Windows).

```sh
# Serveur
cd server
go test ./...
go run ./cmd/omnilibrary-server        # https://localhost:8080/healthz (certificat auto-signé : voir CLAUDE.md)

# Appli
cd app
flutter pub get
flutter test
flutter run -d windows
```

## Licence

[MIT](LICENSE)
