# Azimov Retail — Launcher

Launcher Windows du serveur **Azimov Retail** (World of Warcraft Midnight 12.1.7). L'onglet Cataclysm a été retiré en 1.5.0.

- Installe le client complet et le patch du serveur, puis le garde à jour (téléchargement sur 3 connexions, reprise après coupure, contrôle MD5).
- Vérification rapide au démarrage (état mémorisé dans `<jeu>\.azimov\etat.json`) ; « Vérifier les fichiers » recalcule toutes les empreintes (journal : `<jeu>\.azimov\verification.log`).
- Règle le portail, vide le cache si la case est cochée, et crée sur le bureau un raccourci vers Burralis, que le joueur lance lui-même.
- Si le manifeste contient des fichiers `_retail_/mappings/`, le raccourci lance Burralis avec `--mods Add` (un raccourci existant est mis à jour quand le jeu est à jour). Les fichiers de `_retail_/files/` et `_retail_/mappings/` retirés du serveur sont supprimés chez les joueurs.
- Statut du royaume, joueurs connectés et actualités (lus dans `api_retail.php` du site).
- Liens **Site web**, **Voter** et **Créer un compte**.
- Se met à jour tout seul quand une nouvelle version est déposée sur le serveur.

Écrit en Go, sans aucune dépendance (Win32 + GDI+ appelés directement) : un seul `.exe` d'environ 7 Mo.

## Compiler

Il faut [Go](https://go.dev/dl/) 1.22 ou plus récent.

```bat
build.bat
```

ou à la main :

```bat
go build -trimpath -ldflags "-H windowsgui -s -w" -o AzimovLauncher.exe .
```

Depuis Linux / macOS : `GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui -s -w" -o AzimovLauncher.exe .`

L'icône, le manifeste Windows et les infos de version sont dans `rsrc_windows_amd64.syso` (pris en compte automatiquement par `go build`).
Après un changement d'icône (`assets/azimov.ico`), de manifeste (`assets/app.manifest`) ou de version (`AppVersion` dans `core.go`) :

```bat
python tools\mkrsrc.py
```

Tests du cœur (téléchargement, reprise, vérification) : `go test ./...`

## Configuration

Adresses par défaut dans `games.go`. Elles peuvent être changées sans recompiler avec un fichier `launcher.ini` posé à côté de l'exe :

```ini
launcher=http://mon-serveur/launcher/manifest.json
retail_manifest=http://mon-serveur/launcher/retail/manifest.json
retail_api=http://mon-serveur/api_retail.php
retail_site=http://mon-serveur/
retail_vote=http://mon-serveur/voter.php
retail_register=http://mon-serveur/inscription.php
retail_discord=https://discord.gg/xxxx
```

Les clés sans `retail_` des versions 1.4.1 et avant (`manifest`, `api`, `site`…) concernaient le Cataclysm : elles sont ignorées.

Réglages du joueur : `%APPDATA%\AzimovLauncher\settings.json` (dossier du jeu et vidage du cache).

## Côté serveur (XAMPP)

```
htdocs/
  api_retail.php               statut + actualités (JSON) : server, realm, auth, world, online, site, register, vote, news[]
  launcher/
    AzimovLauncher.exe         le launcher distribué (et sa mise à jour automatique)
    manifest.json              version du launcher, généré par tools/publier.py
    retail/
      manifest.json            fichiers du client, généré par generer_manifest_retail.php
```

Fichiers à installer dans `serveur/` :

| Fichier | Destination |
|---|---|
| `serveur/launcher/retail/` | `htdocs\launcher\retail\` |
| `serveur/api_retail.php` | `htdocs\` |
| `serveur/apache/azimov-retail.conf` | `apache\conf\extra\`, puis `Include conf/extra/azimov-retail.conf` dans `httpd.conf` |

Le manifeste se génère avec `C:\xampp\php\php.exe C:\xampp\htdocs\launcher\retail\generer_manifest_retail.php` (réglages en tête du script).
Champs : `portal`, `build`, et `"v":1` sur les fichiers `Data` que le client modifie en jouant (règles dans `retail.go`).
Ne pas jouer depuis le dossier client distribué.

### Publier une nouvelle version du launcher

1. Augmenter `AppVersion` dans `core.go`, lancer `python tools/mkrsrc.py`, compiler.
2. `python tools/publier.py` : écrit `manifest.json` (version, taille, MD5) à côté de l'exe.
3. Copier `AzimovLauncher.exe`, puis `manifest.json`, dans `htdocs\launcher\`.

Au prochain démarrage, chaque launcher plus ancien télécharge le nouveau, le vérifie (MD5) et redémarre dessus.
Les versions 1.4.1 et avant lisent le même `manifest.json` (c'était celui du Cataclysm) : ne pas le déplacer, et ne plus
lancer l'ancien `generer_manifest.php`, qui l'écraserait.

## Fichiers

| Fichier | Rôle |
|---|---|
| `main_windows.go` | démarrage (DPI, GDI+, fenêtre, boucle de messages) |
| `ui_windows.go` | dessin de la fenêtre, zones cliquables, souris |
| `gfx_windows.go` | petite couche GDI+ (images, polices embarquées, formes, texte) |
| `win32_windows.go` | liaisons Win32 / GDI+ |
| `games.go` | adresses, `launcher.ini`, réglages du joueur |
| `retail.go` | fichiers variables du client, portail, raccourci |
| `core.go` | manifeste, vérification, téléchargement, mise à jour |
| `assets/` | fond, logo, icône, polices, manifeste Windows |
| `tools/publier.py` | prépare `manifest.json` pour publier le launcher |
| `tools/mkrsrc.py` | génère `rsrc_windows_amd64.syso` |

## Crédits

Polices **Cinzel** (Natanael Gama) et **Marcellus** (Brian J. Bonislawsky), sous licence SIL Open Font License 1.1.
World of Warcraft® est une marque de Blizzard Entertainment ; ce projet n'y est pas lié.
