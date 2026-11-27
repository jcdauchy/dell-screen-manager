# Dell Screen Manager

Petit outil Windows (Go, un seul `.exe`, sans dépendance) pour piloter un écran Dell en **DDC/CI** :
changer de mode **PBP** (un PC par moitié d'écran / un seul PC en plein écran), d'**entrée vidéo** et de
**KVM USB**, depuis une mini interface, l'icône de la zone de notification, des **raccourcis clavier
globaux** ou la ligne de commande. Alternative légère à Dell Display Manager pour ces fonctions-là.

*English: a tiny Windows tray app (Go, single exe) that switches a Dell monitor's PBP mode, video input
and USB KVM over DDC/CI, with a small UI, configurable global hotkeys and a CLI.*

Testé sur un **Dell U4323QE**. Les valeurs fournies par défaut sont propres à ce modèle (voir plus bas) :
la mini interface permet de les modifier pour un autre écran.

## Utilisation

```text
dell-screen-manager.exe              icône dans la zone de notification + fenêtre de l'interface
dell-screen-manager.exe --background icône seule (utilisé par le démarrage automatique)
dell-screen-manager.exe list         liste les modes et leurs raccourcis
dell-screen-manager.exe read         affiche les valeurs actuelles (60, E9, E7)
dell-screen-manager.exe apply <mode> applique un mode (identifiant ou nom)
dell-screen-manager.exe set <vcp> <valeur>   écrit une commande DDC/CI (code en hexadécimal)
dell-screen-manager.exe icon <fichier.ico>   écrit l'icône du programme (utilisé par install.ps1)
```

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

- **Appliquer** lance un mode ; la progression s'affiche pendant les pauses entre étapes.
- Le champ de raccourci s'enregistre en cliquant dedans puis en appuyant sur la combinaison
  (au moins Ctrl, Alt ou Maj ; Retour arrière efface). Les raccourcis fonctionnent fenêtre fermée.
- Dans un mode libre, **Vérifier** relit la valeur après l'écriture et la réécrit tant que l'écran ne
  l'a pas prise (les modes calculés le font toujours pour `60` et `E9`).
- Case **Lancer au démarrage de Windows** : clé `HKCU\...\Run`, sans droits administrateur.
- Un clic sur l'icône ouvre la fenêtre ; le menu contient les modes (10 maximum). Au premier
  lancement, le programme tente de demander à Windows 11 d'afficher l'icône en permanence plutôt que sous la
  flèche ; si Windows n'a pas d'entrée pour elle (cas observé sur certaines installations), il l'écrit dans
  le journal et l'icône peut être glissée à la main hors de la flèche.

La configuration est dans `%APPDATA%\DellScreenManager\config.json` (migrée automatiquement d'une
version à l'autre ; un exemple commenté par ses valeurs se trouve dans [`config.example.json`](config.example.json) :
copiez-le à cet endroit et adaptez les noms, entrées vidéo et ports USB à votre installation) et le journal dans `app.log` à côté : y consulter les relectures de l'écran et les
éventuels échecs, y compris au démarrage de Windows.

## Compilation

Go 1.27 ou plus récent (version indiquée dans `go.mod`), Windows uniquement.

```powershell
go test ./...
go build -trimpath -ldflags "-H=windowsgui -s -w" -o dist\dell-screen-manager.exe .
```

## Installation sur un ordinateur

Le script [`install.ps1`](install.ps1) installe le programme, crée un raccourci avec icône dans le menu
Démarrer, l'ajoute au démarrage de Windows (l'icône apparaît alors dans la zone de notification et les
raccourcis clavier sont actifs dès l'ouverture de session) et le lance. Il demande les droits
administrateur et **se relance tout seul en mode élevé** (fenêtre UAC).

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

La configuration est propre à chaque utilisateur Windows (`%APPDATA%\DellScreenManager`). Pour reprendre
sur un second ordinateur les modes déjà réglés sur le premier, copiez son `config.json` au même endroit :
il ne contient que des noms, des valeurs d'entrées et des raccourcis. Chaque ordinateur pilote l'écran par son
propre câble vidéo (DDC/CI doit être activé dans le menu de l'écran).

## Valeurs observées sur le U4323QE

Mesurées avec la lecture des commandes de l'écran ; ce sont des constats, pas une documentation Dell.

| Commande | Rôle | Valeurs |
|---|---|---|
| `60` | Entrée vidéo (standard VESA) | 15 = DP, 17 = HDMI 1, 18 = HDMI 2, 27 = USB-C |
| `E9` | Mode PBP (propriétaire Dell) | 36 = deux sources côte à côte, 0 = une seule source en plein écran |
| `E7` | KVM USB (propriétaire Dell) | 5440 = ordinateur principal, 1 = second ordinateur |

Dans le mode « un PC par moitié », la commande `60` choisit la source de la moitié principale.
Pour passer à un seul PC en plein écran, il faut régler l'entrée **puis** `E9`. Juste après une
écriture de `E9`, l'écran **disparaît 1 à 2 secondes** pour Windows (changement de topologie) et peut
ignorer l'écriture : le programme relit donc la valeur et la réécrit jusqu'à ce qu'elle soit prise.
Les valeurs lues sur `60` ont un octet haut sans importance (4379 = 0x111B pour l'entrée 27).

## Limites et sécurité

- **DDC/CI doit être activé** dans le menu de l'écran, et le câble vidéo doit le transporter.
- Les commandes propriétaires (`E7`, `E9`) varient selon les modèles : à tester avec `read` et `set`,
  en restant devant l'écran, car une mauvaise valeur peut basculer l'image ou le clavier vers un autre
  ordinateur (les touches de l'écran permettent de revenir).
- L'interface est un petit serveur HTTP **local** (`127.0.0.1`, port aléatoire). Chaque requête exige un
  jeton généré à chaque lancement et le bon en-tête `Host`, ce qui empêche une page web quelconque
  de piloter l'écran.
- L'exécutable n'est pas signé : Windows SmartScreen peut le signaler.

## Licence

[MIT](LICENSE) : vous pouvez cloner, utiliser, modifier et redistribuer ce projet librement, en gardant la
mention de copyright.

Projet indépendant, **non affilié à Dell Technologies**. « Dell » est une marque de ses propriétaires ;
elle sert ici uniquement à indiquer les écrans avec lesquels l'outil a été testé. Ce programme est fourni
sans garantie : écrire des valeurs inadaptées dans un écran peut le déstabiliser (voir « Limites »).
