package main

import (
	"strconv"
	"strings"
)

// capabilityValues extrait d'une chaîne de capacités MCCS (celle que l'écran renvoie sur
// demande) les valeurs permises d'une commande VCP. Exemple de chaîne :
//
//	(prot(monitor)type(lcd)vcp(10 12 60(0F 11 12 1B) E7(00 01))mccs_ver(2.2))
//
// capabilityValues(chaîne, 0x60) renvoie 15, 17, 18, 27. Renvoie nil si la commande est absente
// ou n'a pas de liste de valeurs.
func capabilityValues(caps string, code byte) []uint32 {
	low := strings.ToLower(caps)
	start := strings.Index(low, "vcp(")
	if start < 0 {
		return nil
	}
	s := low[start+len("vcp("):]
	want := strconv.FormatUint(uint64(code)|0x100, 16)[1:] // deux chiffres hexadécimaux, ex. "0f"
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case c == ')':
			return nil // fin de la section vcp(...)
		case c == ' ':
			i++
			continue
		}
		j := i
		for j < len(s) && isHex(s[j]) {
			j++
		}
		if j == i {
			i++ // caractère inattendu
			continue
		}
		tok := s[i:j]
		i = j
		for i < len(s) && s[i] == ' ' {
			i++
		}
		var vals []uint32
		if i < len(s) && s[i] == '(' {
			vals, i = readGroup(s, i)
		}
		if tok == want {
			return vals
		}
	}
	return nil
}

// readGroup lit un groupe « (… ) » à partir de s[i] == '(' et renvoie ses valeurs de premier
// niveau (les sous-groupes sont ignorés), ainsi que l'index qui suit la parenthèse fermante.
func readGroup(s string, i int) ([]uint32, int) {
	depth := 0
	var vals []uint32
	for i < len(s) {
		switch s[i] {
		case '(':
			depth++
			i++
		case ')':
			depth--
			i++
			if depth == 0 {
				return vals, i
			}
		case ' ':
			i++
		default:
			j := i
			for j < len(s) && isHex(s[j]) {
				j++
			}
			if j == i {
				i++
				continue
			}
			if depth == 1 {
				if n, err := strconv.ParseUint(s[i:j], 16, 32); err == nil {
					vals = append(vals, uint32(n))
				}
			}
			i = j
		}
	}
	return vals, i
}

func isHex(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')
}
