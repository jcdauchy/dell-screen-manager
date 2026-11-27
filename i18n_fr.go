package main

// frMessages holds the French translations of the English messages of the Go code, keyed by the
// English text (see i18n.go). A test checks that every message has a translation and that the
// translation uses the same format verbs.
var frMessages = map[string]string{
	// operations and status
	"an operation is already in progress": "une opération est déjà en cours",
	"%s: step %d/%d":                      "%s : étape %d/%d",
	"Error: %s":                           "Erreur : %s",
	"mode %q not found":                   "mode %q introuvable",
	"%s: done":                            "%s : terminé",
	"step %d (%s=%d): %w":                 "étape %d (%s=%d) : %w",
	"the monitor did not take the value %d for command %02X after %d tries": "l'écran n'a pas pris la valeur %d pour la commande %02X après %d essais",

	// tests of the detection assistant
	"video input out of range: %d":         "entrée vidéo hors limites : %d",
	"USB value out of range: %d":           "valeur USB hors limites : %d",
	"unknown test type: %q":                "type de test inconnu : %q",
	"Testing video input %d":               "Test de l'entrée vidéo %d",
	"Testing USB port %d":                  "Test du port USB %d",
	"preparing…":                           "préparation…",
	"%s: done, original state restored":    "%s : terminé, état d'origine rétabli",
	"automatic return in %d s":             "retour automatique dans %d s",
	"restoring the original state…":        "rétablissement de l'état d'origine…",
	"cannot read the current input: %w":    "lecture de l'entrée actuelle impossible : %w",
	"cannot read the current mode: %w":     "lecture du mode actuel impossible : %w",
	"cannot read the current USB port: %w": "lecture du port USB actuel impossible : %w",

	// monitor capabilities
	"%s (value %d)":                         "%s (valeur %d)",
	"Input %d":                              "Entrée %d",
	"monitor busy: default list":            "écran occupé : liste par défaut",
	"capabilities unreadable: default list": "capacités illisibles : liste par défaut",
	"the monitor does not announce its inputs: default list": "l'écran n'annonce pas ses entrées : liste par défaut",
	"the monitor does not answer: default list":              "l'écran ne répond pas : liste par défaut",
	"unknown language %q":                                    "langue inconnue : %q",

	// configuration
	"the mode %q targets a computer that no longer exists": "le mode %q cible un ordinateur qui n'existe plus",
	"the computer %q has no video input set":               "l'ordinateur %q n'a pas d'entrée vidéo définie",
	"the computer %q has no USB port set":                  "l'ordinateur %q n'a pas de port USB défini",
	"unknown mode type: %q":                                "type de mode inconnu : %q",
	"invalid VCP code %q (hexadecimal expected, e.g. E9)":  "code VCP %q invalide (hexadécimal attendu, ex. E9)",
	"computer #%d has no name":                             "l'ordinateur n°%d n'a pas de nom",
	"duplicate or empty identifier for the computer %q":    "identifiant en double ou vide pour l'ordinateur %q",
	"two computers are named %q":                           "deux ordinateurs s'appellent %q",
	"%s: video input out of range (0 to 255)":              "%s : entrée vidéo hors limites (0 à 255)",
	"%s: USB value out of range (0 to 65535)":              "%s : valeur USB hors limites (0 à 65535)",
	"mode #%d has no name":                                 "le mode n°%d n'a pas de nom",
	"duplicate or empty identifier for the mode %q":        "identifiant en double ou vide pour le mode %q",
	"%s: target computer not found":                        "%s : ordinateur ciblé introuvable",
	"%s: unknown mode type %q":                             "%s : type de mode inconnu %q",
	"%s, step %d: %v":                                      "%s, étape %d : %v",
	"%s, step %d: pause out of range (0 to 60000 ms)":      "%s, étape %d : pause hors limites (0 à 60000 ms)",
	"%s: %v":                               "%s : %v",
	"the shortcut %s is used by %q and %q": "le raccourci %s est utilisé par %q et %q",

	// DDC/CI access
	"no DDC/CI-capable monitor detected":  "aucun écran compatible DDC/CI détecté",
	"monitor #%d not found (%d detected)": "écran n°%d introuvable (%d détecté(s))",
	"cannot read command %02X: %v (is it the right monitor in the Monitor list? is DDC/CI enabled in its menu?)": "lecture de la commande %02X impossible : %v (est-ce le bon écran dans la liste « Écran » ? DDC/CI est-il activé dans son menu ?)",
	"cannot write command %02X=%d: %v":        "écriture de la commande %02X=%d impossible : %v",
	"cannot read the capabilities length: %v": "longueur des capacités illisible : %v",
	"cannot read the capabilities: %v":        "capacités illisibles : %v",

	// hotkeys
	"invalid shortcut %q":                                     "raccourci %q invalide",
	"unsupported key %q":                                      "touche %q non prise en charge",
	"shortcut %q has no key":                                  "raccourci %q sans touche",
	"a shortcut must include Ctrl, Alt, Shift or Win":         "un raccourci doit contenir Ctrl, Alt, Maj ou Win",
	"shortcut already used by Windows or another application": "raccourci déjà utilisé par Windows ou une autre application",

	// tray menu and command line
	"yes":                 "oui",
	"no":                  "non",
	"cannot start: %v":    "démarrage impossible : %v",
	"Open window":         "Ouvrir la fenêtre",
	"Quit":                "Quitter",
	"usage: apply <mode>": "usage : apply <mode>",
	"error: %s":           "erreur : %s",
	"done":                "terminé",
	"usage: set <VCP code in hexadecimal> <value>": "usage : set <code VCP hexadécimal> <valeur>",
	"invalid code or value":                        "code ou valeur invalide",
	"usage: icon <file.ico>":                       "usage : icon <fichier.ico>",

	// local web server
	"host refused":  "hôte refusé",
	"invalid token": "jeton invalide",
	"invalid token: open the interface from the notification-area icon": "jeton invalide : ouvrez l'interface depuis l'icône de la zone de notification",
	"invalid request": "requête invalide",
}
