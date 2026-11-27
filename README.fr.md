# Dell Screen Manager

[English](README.md) | **Français**

Petit outil Windows (Go, un seul `.exe`, sans dépendance) pour piloter un écran Dell en **DDC/CI** :
changer de mode **PBP** (un PC par moitié d'écran / un seul PC en plein écran), d'**entrée vidéo** et de
**KVM USB**, depuis une mini interface, l'icône de la zone de notification, des **raccourcis clavier
globaux** ou la ligne de commande. Alternative légère à Dell Display Manager pour ces fonctions-là.

Testé sur un **Dell U4323QE** avec deux ordinateurs (un desktop en HDMI et un portable en USB-C). Les valeurs
par défaut sont propres à ce modèle ; un assistant de détection trouve les bonnes sur un autre écran.
L'interface, le menu de l'icône et les messages existent en **anglais et en français**.

## Démarrage rapide

Sur l'ordinateur où l'installer :

```powershell
git clone https://github.com/jcdauchy/dell-screen-manager.git   # ou télécharger le dépôt
cd dell-screen-manager
.\install.ps1 -Build -InstallGo      # compile depuis les sources (installe Go via winget si besoin)
```

Le script demande les droits administrateur (UAC), installe le programme, ajoute un raccourci avec icône
dans le menu Démarrer, le fait démarrer avec Windows et le lance. Voir [Installation](#installation).

## Utilisation

```text
dell-screen-manager.exe              icône dans la zone de notification + fenêtre de l'interface
dell-screen-manager.exe --background icône seule (utilisé par le démarrage automatique)
dell-screen-manager.exe list         liste les modes et leurs raccourcis
dell-screen-manager.exe monitors     liste les écrans et celui qui répond en DDC/CI
dell-screen-manager.exe read         affiche les valeurs actuelles (60, E9, E7)
dell-screen-manager.exe apply <mode> applique un mode (identifiant ou nom)
dell-screen-manager.exe set <vcp> <valeur>  écrit une commande DDC/CI (code VCP en hexadécimal)
dell-screen-manager.exe icon <fichier.ico>  écrit l'icône du programme dans un fichier (utilisé par install.ps1)
dell-screen-manager.exe version      affiche la version (aussi --version)
```

La version s'affiche aussi à côté du titre dans la fenêtre et dans l'infobulle de l'icône.

### Mes ordinateurs

On déclare chaque ordinateur une seule fois : son **entrée vidéo** (commande `60`) et son **câble USB**
amont (commande `E7`, le KVM). Les modes sont ensuite calculés à partir de ces ordinateurs, donc en cas
de changement de câble il n'y a qu'une ligne à modifier. Types de modes :

| Type | Effet |
|---|---|
| Plein écran | l'ordinateur choisi seul sur tout l'écran (`60` = son entrée, `E9` = 0) |
| Clavier/souris | le KVM envoie le clavier et la souris de l'écran vers l'ordinateur choisi (`E7`) |
| Côte à côte | deux sources en PBP (`E9` = 36) ; l'ordinateur choisi est sur l'entrée principale |
| Mode libre | une suite d'étapes `commande = valeur` écrites à la main |

Les listes d'entrées et de ports USB viennent de l'écran lui-même (chaîne de capacités DDC/CI, lue une fois).

### Assistant de détection

Plutôt que de deviner les valeurs, l'assistant essaie chaque entrée vidéo et chaque port USB pendant
8 secondes, demande ce que l'on a vu (quel ordinateur s'affichait, sur lequel le clavier réagissait),
puis **rétablit tout seul** l'état d'origine, même si l'image ou le clavier ont disparu. Les boutons
« Tester cette entrée » et « Tester ce port USB » font la même chose pour un seul réglage. Pendant un
test vidéo, l'écran passe en plein écran pour que l'entrée testée soit bien visible.

### Interface

- **Écran** : le programme pilote l'écran qui répond en DDC/CI, de préférence un Dell, et le retient par son
  identifiant. Un laptop signale aussi **sa propre dalle**, qui ne répond pas en DDC/CI : s'il y a plusieurs
  écrans, une liste permet de choisir (chacun est testé et marqué « DDC/CI : oui » ou « pas de DDC/CI »).
  L'erreur « A device attached to the system is not functioning » signifie en général que le mauvais écran
  est sélectionné, ou que DDC/CI est désactivé dans le menu de l'écran. `dell-screen-manager.exe monitors`
  donne la même information.
- **Appliquer** lance un mode ; la progression s'affiche pendant les pauses entre étapes.
- Le champ de raccourci s'enregistre en cliquant dedans puis en appuyant sur la combinaison
  (au moins Ctrl, Alt ou Maj ; Retour arrière efface). Les raccourcis fonctionnent fenêtre fermée.
- Dans un mode libre, **Vérifier** relit la valeur après l'écriture et la réécrit tant que l'écran ne
  l'a pas prise (les modes calculés le font toujours pour `60` et `E9`).
- **Lancer au démarrage de Windows** : clé `HKCU\...\Run`, sans droits administrateur.
- **Langue** : Automatique (suit la langue d'affichage de Windows, anglais si ce n'est ni l'une ni l'autre),
  English ou Français. Elle s'applique à l'interface, au menu de l'icône, aux messages et à la ligne de commande.
- Un clic sur l'icône ouvre la fenêtre ; le menu contient les modes (10 maximum). Au premier
  lancement, le programme tente de demander à Windows 11 d'afficher l'icône en permanence plutôt que sous la
  flèche ; si Windows n'a pas d'entrée pour elle (cas observé sur certaines installations), il l'écrit dans
  le journal et l'icône peut être glissée à la main hors de la flèche.

La configuration est dans `%APPDATA%\DellScreenManager\config.json` (migrée automatiquement d'une
version à l'autre). [`config.example.json`](config.example.json) en est un exemple : copiez-le à cet endroit et
adaptez les noms, entrées vidéo et ports USB à votre installation. Le journal est `app.log` à côté : y consulter
les relectures de l'écran et les éventuels échecs, y compris au démarrage de Windows.

## Installation

**Depuis une release** (sans Go) : téléchargez `dell-screen-manager-vX.Y.Z-windows-amd64.zip` sur la page
[Releases](https://github.com/jcdauchy/dell-screen-manager/releases), extrayez-le, puis lancez
`.\install.ps1` depuis le dossier extrait. `SHA256SUMS.txt` permet de vérifier le téléchargement ; voir
[RELEASING.md](RELEASING.md) (en anglais), qui explique aussi comment une release est créée.

[`install.ps1`](install.ps1) installe le programme, crée un raccourci avec icône dans le menu Démarrer, l'ajoute
au démarrage de Windows (l'icône apparaît alors dans la zone de notification et les raccourcis clavier sont
actifs dès l'ouverture de session) et le lance. Il demande les droits administrateur et **se relance tout seul en
mode élevé** (fenêtre UAC).

```powershell
.\install.ps1                      # installe l'exe placé à côté du script (ou dans .\dist)
.\install.ps1 -Build -InstallGo    # compile depuis le dépôt (installe Go via winget si besoin)
.\install.ps1 -Uninstall           # désinstalle en gardant la configuration
```

Si l'exécution de scripts est bloquée : `powershell -ExecutionPolicy Bypass -File .\install.ps1`.

| Option | Effet |
|---|---|
| `-InstallDir <dossier>` | dossier d'installation (par défaut `C:\Program Files\DellScreenManager`) |
| `-ExePath <exe>` | installe un exe déjà compilé |
| `-Build` / `-InstallGo` | compile depuis les sources (Go requis) / installe Go avec winget |
| `-AllUsers` | démarrage automatique pour tous les utilisateurs (`HKLM`) au lieu de l'utilisateur actuel |
| `-NoStartup`, `-NoShortcut`, `-NoLaunch` | ne pas ajouter au démarrage / ne pas créer de raccourci / ne pas lancer |
| `-DesktopShortcut` | ajoute aussi un raccourci sur le bureau |
| `-Uninstall`, `-RemoveConfig` | désinstalle ; supprime aussi la configuration et le journal |
| `-Language auto\|en\|fr` | langue des messages du script |

La configuration est propre à chaque utilisateur Windows (`%APPDATA%\DellScreenManager`). Pour reprendre
sur un second ordinateur les modes déjà réglés sur le premier, copiez son `config.json` au même endroit :
il ne contient que des noms, des valeurs d'entrées et des raccourcis. Chaque ordinateur pilote l'écran par son
propre câble vidéo (DDC/CI doit être activé dans le menu de l'écran).

## Compilation

Go 1.27 ou plus récent (version indiquée dans `go.mod`), Windows uniquement.

```powershell
go test ./...
go build -trimpath -ldflags "-H=windowsgui -s -w" -o dist\dell-screen-manager.exe .
```

## Valeurs observées sur le U4323QE

Mesurées avec la lecture des commandes de l'écran ; ce sont des constats, pas une documentation Dell.

| Commande | Rôle | Valeurs |
|---|---|---|
| `60` | Entrée vidéo (standard VESA) | 15 = DP, 17 = HDMI 1, 18 = HDMI 2, 27 = USB-C |
| `E9` | Mode PBP (propriétaire Dell) | 36 = deux sources côte à côte, 0 = une seule source en plein écran |
| `E7` | KVM USB (propriétaire Dell) | 5440 = ordinateur principal, 1 = second ordinateur |

Dans le mode « côte à côte », la commande `60` choisit la source de la moitié principale. Pour passer à un seul
PC en plein écran, il faut régler l'entrée **puis** `E9`. Juste après une écriture de `E9`, l'écran **disparaît
1 à 2 secondes** pour Windows (changement de topologie) et peut ignorer l'écriture : le programme relit donc la
valeur et la réécrit jusqu'à ce qu'elle soit prise. Les valeurs lues sur `60` ont un octet haut sans importance
(4379 = 0x111B pour l'entrée 27).

## Limites et sécurité

- **DDC/CI doit être activé** dans le menu de l'écran, et le câble vidéo doit le transporter.
- Les commandes propriétaires (`E7`, `E9`) varient selon les modèles : à tester avec `read` et `set`,
  en restant devant l'écran, car une mauvaise valeur peut basculer l'image ou le clavier vers un autre
  ordinateur (les touches de l'écran permettent de revenir). L'assistant de détection rétablit seul l'état d'origine.
- L'interface est un petit serveur HTTP **local** (`127.0.0.1`, port aléatoire). Chaque requête exige un
  jeton généré à chaque lancement et le bon en-tête `Host`, ce qui empêche une page web quelconque
  de piloter l'écran.
- L'exécutable n'est pas signé : Windows SmartScreen peut le signaler.

## Traduction

Les messages du code Go sont écrits en anglais et traduits dans [`i18n_fr.go`](i18n_fr.go), les textes de
l'interface dans l'objet `FR` de [`ui/index.html`](ui/index.html), et ceux de l'installeur dans la table `$FR`
de [`install.ps1`](install.ps1). Des tests vérifient que chaque texte a une traduction et que les paramètres
correspondent (`go test ./...`). Pour ajouter une langue, suivez le même schéma et étendez `resolveLang`
(`i18n.go`) et le sélecteur de langue.

## Licence

[MIT](LICENSE) : vous pouvez cloner, utiliser, modifier et redistribuer ce projet librement, en gardant la
mention de copyright.

Projet indépendant, **non affilié à Dell Technologies**. « Dell » est une marque de ses propriétaires ; elle sert
ici uniquement à indiquer les écrans avec lesquels l'outil a été testé. Ce programme est fourni sans garantie :
écrire des valeurs inadaptées dans un écran peut le déstabiliser (voir « Limites et sécurité »).
