// Particularités du client Retail (stockage CASC, portail, version).
//
// En jouant, le client ajoute des données à la fin des archives Data\...\data.NNN et remplace les
// index Data\...\XXYYYYYYYY.idx (XX = compartiment, YYYYYYYY = génération). Ces fichiers, marqués
// « v » dans le manifeste, changent donc normalement chez le joueur : les comparer comme les autres
// ferait retélécharger des gigaoctets après chaque partie.
package main

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

// Index CASC : compartiment (dossier + 2 premiers caractères) et génération.
func idxParts(p string) (bucket, gen string, ok bool) {
	d, n := path.Split(strings.ToLower(p))
	if len(n) != 14 || !strings.HasSuffix(n, ".idx") {
		return "", "", false
	}
	return d + n[:2], n[2:10], true
}

// Empreinte des n premiers octets.
func md5Prefix(p string, n int64, progress func(int64)) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := md5.New()
	r := io.LimitReader(f, n)
	buf := make([]byte, 1<<20)
	for {
		k, err := r.Read(buf)
		if k > 0 {
			h.Write(buf[:k])
			if progress != nil {
				progress(int64(k))
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type varPlan struct {
	toHash    []FileEntry
	hashBytes int64
	present   int
	missing   []FileEntry
	log       []string
	idx       []FileEntry // tous les index du manifeste
	idxSame   map[string]bool
	idxBad    map[string]string // chemin -> raison
	dataBad   bool
}

// État des fichiers variables. Un fichier déjà installé par le launcher (présent dans st avec la même
// empreinte) est accepté même si le client l'a modifié. st vide = vérification complète.
func planVariable(dir string, files []FileEntry, st map[string]stateEntry) *varPlan {
	v := &varPlan{idxSame: map[string]bool{}, idxBad: map[string]string{}}
	newest := map[string]string{} // compartiment -> génération la plus récente sur le disque
	seen := map[string]bool{}
	for _, f := range files {
		if _, _, ok := idxParts(f.P); f.V == 0 || !ok || seen[path.Dir(f.P)] {
			continue
		}
		d := path.Dir(f.P)
		seen[d] = true
		ents, _ := os.ReadDir(filepath.Join(dir, filepath.FromSlash(d)))
		for _, en := range ents {
			if b, g, ok := idxParts(d + "/" + en.Name()); ok && g > newest[b] {
				newest[b] = g
			}
		}
	}
	for _, f := range files {
		if f.V == 0 {
			continue
		}
		c, known := st[f.P]
		known = known && strings.EqualFold(c.H, f.H)
		fi, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f.P)))
		b, g, isIdx := idxParts(f.P)
		if isIdx {
			v.idx = append(v.idx, f)
		}
		if err == nil {
			v.present++
		}
		switch {
		case err != nil && isIdx && known && newest[b] > g:
			// remplacé par le client en jouant
		case err != nil:
			v.bad(f, isIdx, "absent : ")
		case known:
			v.idxSame[f.P] = isIdx && c.S == fi.Size() && c.M == fi.ModTime().Unix()
		case fi.Size() < f.S || isIdx && fi.Size() != f.S:
			v.bad(f, isIdx, "taille différente : ")
		default:
			v.toHash = append(v.toHash, f)
			v.hashBytes += f.S
		}
	}
	return v
}

func (v *varPlan) bad(f FileEntry, isIdx bool, why string) {
	if isIdx {
		v.idxBad[f.P] = why
		return
	}
	v.dataBad = true
	v.missing = append(v.missing, f)
	v.log = append(v.log, why+f.P)
}

func (v *varPlan) hash(dir string, st map[string]stateEntry, progress func(string) func(int64)) {
	for _, f := range v.toHash {
		fp := filepath.Join(dir, filepath.FromSlash(f.P))
		_, _, isIdx := idxParts(f.P)
		h, err := md5Prefix(fp, f.S, progress(f.P))
		if err != nil || !strings.EqualFold(h, f.H) {
			v.bad(f, isIdx, "contenu différent : ")
			delete(st, f.P)
			continue
		}
		if fi, err := os.Stat(fp); err == nil {
			st[f.P] = stateEntry{S: fi.Size(), M: fi.ModTime().Unix(), H: f.H}
			v.idxSame[f.P] = isIdx
		}
	}
}

// Fichiers à télécharger. Si une archive doit être remplacée, les index d'origine le sont aussi :
// ceux du joueur peuvent pointer vers des données que l'archive d'origine n'a pas.
func (v *varPlan) finish() ([]FileEntry, []string) {
	for _, f := range v.idx {
		why, bad := v.idxBad[f.P]
		if !bad && v.dataBad && !v.idxSame[f.P] {
			why, bad = "index à réinstaller : ", true
		}
		if bad {
			v.missing = append(v.missing, f)
			v.log = append(v.log, why+f.P)
		}
	}
	return v.missing, v.log
}

// Avant de réinstaller des index : retire les générations créées par le client dans les mêmes
// compartiments (le jeu prend toujours la plus récente) et la mémoire partagée du dossier.
func removeStaleIndexes(dir string, all, download []FileEntry) {
	keep := map[string]bool{}
	for _, f := range all {
		keep[strings.ToLower(f.P)] = true
	}
	buckets, dirs := map[string]bool{}, map[string]bool{}
	for _, f := range download {
		if b, _, ok := idxParts(f.P); ok && f.V != 0 {
			buckets[b] = true
			dirs[path.Dir(f.P)] = true
		}
	}
	for d := range dirs {
		full := filepath.Join(dir, filepath.FromSlash(d))
		os.Remove(filepath.Join(full, "shmem"))
		ents, _ := os.ReadDir(full)
		for _, en := range ents {
			p := d + "/" + en.Name()
			if b, _, ok := idxParts(p); ok && buckets[b] && !keep[strings.ToLower(p)] {
				os.Remove(filepath.Join(full, en.Name()))
			}
		}
	}
}

// Ligne active de .build.info : nom de colonne -> valeur.
func buildInfo(dir string) map[string]string {
	b, err := os.ReadFile(filepath.Join(dir, ".build.info"))
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	head := strings.Split(lines[0], "|")
	for _, l := range lines[1:] {
		f := strings.Split(l, "|")
		if len(f) != len(head) {
			continue
		}
		row := map[string]string{}
		for i, h := range head {
			name, _, _ := strings.Cut(h, "!")
			row[name] = f[i]
		}
		if a, ok := row["Active"]; !ok || a == "1" {
			return row
		}
	}
	return nil
}

// Version du client présent dans le dossier, "" si inconnue.
func clientBuild(dir string) string { return buildInfo(dir)["Version"] }

// Client complet de la bonne version que le launcher n'a pas installé (copie Battle.net…).
// Battle.net range les mêmes données dans un ordre propre à chaque installation : ses archives
// diffèrent toujours de celles du serveur sans que rien ne manque. On les garde donc telles quelles.
func ownClient(dir string, m *Manifest, st map[string]stateEntry) bool {
	info := buildInfo(dir)
	if m.Build == "" || info["Version"] != m.Build || m.Locale != "" && !strings.Contains(info["Tags"], m.Locale) {
		return false
	}
	var want, have int64
	dirs := map[string]bool{}
	for _, f := range m.Files {
		if _, _, isIdx := idxParts(f.P); f.V == 0 || isIdx {
			continue
		}
		// archive déjà installée par le launcher, ou en cours de téléchargement : ce n'est pas ce cas
		if c, ok := st[f.P]; ok && f.S > 1<<20 && strings.EqualFold(c.H, f.H) {
			return false
		}
		if exists(filepath.Join(dir, filepath.FromSlash(f.P)) + ".azdl") {
			return false
		}
		want += f.S
		dirs[path.Dir(f.P)] = true
	}
	for d := range dirs {
		ents, _ := os.ReadDir(filepath.Join(dir, filepath.FromSlash(d)))
		for _, en := range ents {
			if fi, err := en.Info(); err == nil && strings.HasPrefix(en.Name(), "data.") {
				have += fi.Size()
			}
		}
	}
	return want > 0 && have >= want/10*9 // installation Battle.net terminée
}

// Fichiers contrôlés dans un tel client : le jeu lui-même, pas ses données.
func gameFiles(files []FileEntry) []FileEntry {
	var out []FileEntry
	for _, f := range files {
		if strings.HasPrefix(f.P, "_retail_/") {
			out = append(out, f)
		}
	}
	return out
}

// Raccourci du bureau avec lequel le joueur lance le Retail, "" si le bureau est introuvable.
func retailShortcut() string {
	d := desktopDir()
	if d == "" {
		return ""
	}
	return filepath.Join(d, gameRetail.Folder+".lnk")
}

// Fichiers ajoutés au jeu (modèles, textures) : files\ et la liste mappings\ que Burralis lit pour les charger.
const (
	modFiles    = "_retail_/files/"
	modMappings = "_retail_/mappings/"
)

// Burralis ne charge les fichiers ajoutés qu'avec cette option ; "" si le serveur n'en distribue pas.
func retailArgs(m *Manifest) string {
	for _, f := range m.Files {
		if strings.HasPrefix(strings.ToLower(f.P), modMappings) {
			return "--mods Add"
		}
	}
	return ""
}

// Retire les fichiers ajoutés que le serveur ne distribue plus : une ancienne liste mappings\ serait
// toujours chargée. Seuls ceux que le launcher a installés ou contrôlés (présents dans st) sont touchés.
// true = st a changé.
func removeOldMods(dir string, files []FileEntry, st map[string]stateEntry) bool {
	keep := map[string]bool{}
	for _, f := range files {
		keep[strings.ToLower(f.P)] = true
	}
	changed := false
	for p := range st {
		l := strings.ToLower(p)
		if keep[l] || strings.Contains(p, "..") || !strings.HasPrefix(l, modFiles) && !strings.HasPrefix(l, modMappings) {
			continue
		}
		// fichier utilisé par le jeu : nouvel essai au prochain contrôle
		if err := os.Remove(filepath.Join(dir, filepath.FromSlash(p))); err == nil || os.IsNotExist(err) {
			delete(st, p)
			changed = true
		}
	}
	return changed
}

// Un raccourci .lnk garde ses options en UTF-16. args vide : il ne doit pas charger de fichiers ajoutés.
func shortcutUpToDate(lnk []byte, args string) bool {
	has := func(s string) bool {
		var b []byte
		for _, c := range utf16.Encode([]rune(s)) {
			b = append(b, byte(c), byte(c>>8))
		}
		return bytes.Contains(lnk, b)
	}
	if args == "" {
		return !has("--mods")
	}
	return has(args)
}

// Met à jour le raccourci d'un joueur qui l'a déjà (créé par la version 1.3, sans option).
func refreshShortcut(lnk, dir string, m *Manifest) error {
	if lnk == "" || m.Exe == "" {
		return nil
	}
	b, err := os.ReadFile(lnk)
	if os.IsNotExist(err) || err == nil && shortcutUpToDate(b, retailArgs(m)) {
		return nil
	}
	return writeShortcut(lnk, dir, m)
}

func writeShortcut(lnk, dir string, m *Manifest) error {
	exe := filepath.Join(dir, filepath.FromSlash(m.Exe))
	return createShortcut(lnk, exe, retailArgs(m), filepath.Join(filepath.Dir(exe), "Wow.exe"))
}

// Règle le portail et la langue, puis crée le raccourci du bureau vers le lanceur Retail. Le joueur le
// démarre lui-même : lancé par ce launcher, qui n'est pas signé, il s'arrête (« Signature verification
// failed: InvalidSignature »).
func setupRetail(dir string, m *Manifest, clearCache bool) error {
	if m.Portal == "" || m.Exe == "" {
		return errors.New("manifeste Retail incomplet (portal ou exe)")
	}
	exe := filepath.Join(dir, filepath.FromSlash(m.Exe))
	game := filepath.Dir(exe) // dossier _retail_
	if !exists(exe) {
		return errors.New("fichier absent : " + exe)
	}
	cfg := filepath.Join(game, "WTF", "Config.wtf")
	if !exists(cfg) {
		locale := m.Locale
		if locale == "" {
			locale = "frFR"
		}
		setConfigWtf(cfg, "textLocale", locale)
		setConfigWtf(cfg, "audioLocale", locale)
	}
	setConfigWtf(cfg, "portal", m.Portal)
	if clearCache {
		os.RemoveAll(filepath.Join(game, "Cache"))
	}
	lnk := retailShortcut()
	if lnk == "" {
		return errors.New("bureau introuvable")
	}
	return writeShortcut(lnk, dir, m)
}
