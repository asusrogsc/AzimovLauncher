package main

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Installe un faux client Retail, le « joue », puis contrôle les règles des fichiers variables.
func TestRetail(t *testing.T) {
	files := map[string]string{
		".build.info":              "x",
		"_retail_/Lanceur.exe":     "exe",
		"Data/data/data.000":       "archive zero",
		"Data/data/data.001":       "archive un",
		"Data/data/0000000005.idx": "index zero",
		"Data/data/0100000007.idx": "index un",
	}
	m := Manifest{Exe: "_retail_/Lanceur.exe", Portal: "exemple.test", Build: "12.1.7.71586", Base: "client/"}
	for p, b := range files {
		h := md5.Sum([]byte(b))
		f := FileEntry{P: p, S: int64(len(b)), H: hex.EncodeToString(h[:])}
		if strings.HasPrefix(p, "Data/data/") {
			f.V = 1
		}
		m.Files = append(m.Files, f)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/r/manifest.json", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(m) })
	mux.HandleFunc("/r/client/", func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "f", time.Now(), strings.NewReader(files[r.URL.Path[len("/r/client/"):]]))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	t.Setenv("APPDATA", t.TempDir())
	e := NewEngine(&Game{ManifestURL: srv.URL + "/r/manifest.json"}, nil)
	dir := t.TempDir()
	e.settings.GameDir = dir
	data := filepath.Join(dir, "Data", "data")
	expect := func(step string, want Phase, missing int) {
		t.Helper()
		if s := e.Snapshot(); s.Phase != want || len(e.missing) != missing {
			t.Fatalf("%s : phase %v (%s), manquants %v", step, s.Phase, s.Status, e.missing)
		}
	}
	e.refresh(false)
	expect("vide", PhaseNeedInstall, 6)
	e.Download()
	expect("installé", PhaseReady, 0)

	// une partie : archive allongée, index remplacé par une génération plus récente
	os.WriteFile(filepath.Join(data, "data.001"), []byte("archive un+cache"), 0o644)
	os.Remove(filepath.Join(data, "0100000007.idx"))
	os.WriteFile(filepath.Join(data, "0100000008.idx"), []byte("nouveau"), 0o644)
	os.WriteFile(filepath.Join(data, "shmem"), []byte("x"), 0o644)
	e.refresh(false)
	expect("après une partie", PhaseReady, 0)

	// vérification complète : seul l'index d'origine est remis, pas l'archive
	e.refresh(true)
	expect("vérification", PhaseNeedUpdate, 1)
	e.Download()
	expect("index remis", PhaseReady, 0)
	if exists(filepath.Join(data, "0100000008.idx")) || exists(filepath.Join(data, "shmem")) {
		t.Fatal("index périmé ou shmem conservé")
	}

	// archive perdue après une partie : l'archive ET l'index modifié reviennent à l'origine
	os.Remove(filepath.Join(data, "data.000"))
	os.Remove(filepath.Join(data, "0000000005.idx"))
	os.WriteFile(filepath.Join(data, "0000000006.idx"), []byte("nouveau"), 0o644)
	e.refresh(false)
	expect("archive perdue", PhaseNeedUpdate, 2)
	e.Download()
	expect("réparé", PhaseReady, 0)
	if exists(filepath.Join(data, "0000000006.idx")) {
		t.Fatal("index périmé conservé")
	}
	// archive abîmée : vue par la vérification complète
	os.WriteFile(filepath.Join(data, "data.000"), []byte("ARCHIVE ZERO"), 0o644)
	e.refresh(true)
	expect("archive abîmée", PhaseNeedUpdate, 1)
}

func TestRetailConfig(t *testing.T) {
	dir := t.TempDir()
	game := filepath.Join(dir, "_retail_")
	os.MkdirAll(filepath.Join(game, "WTF"), 0o755)
	cfg := filepath.Join(game, "WTF", "Config.wtf")
	os.WriteFile(cfg, []byte("SET portal \"EU\"\r\nSET Sound_MusicVolume \"0.4\"\r\n"), 0o644)
	os.WriteFile(filepath.Join(game, "l.sh"), nil, 0o755)
	if err := setupGame(dir, &Manifest{Exe: "_retail_/l.sh", Portal: "exemple.test"}, true); err == nil || err.Error() != "bureau introuvable" {
		t.Fatal(err)
	}
	if c := readFile(t, cfg); strings.Contains(c, "EU") || !strings.Contains(c, `SET portal "exemple.test"`) || !strings.Contains(c, "MusicVolume") {
		t.Fatal(c)
	}
	os.WriteFile(filepath.Join(dir, ".build.info"), []byte("Branch!STRING:0|Active!DEC:1|Version!STRING:0\neu|1|12.1.7.71586\n"), 0o644)
	if b := clientBuild(dir); b != "12.1.7.71586" {
		t.Fatal(b)
	}
}

// Le dossier Retail choisi avec une version 1.3 à 1.4.1 est repris ; celui du Cataclysm est ignoré et refusé.
func TestSettings(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	os.MkdirAll(filepath.Dir(settingsPath()), 0o755)
	os.WriteFile(settingsPath(), []byte(`{"dir":"C:\\Cata","clearCache":true,"retail":{"dir":"D:\\Retail","clearCache":false},"game":"cata"}`), 0o644)
	if s := loadSettings(game); s.GameDir != `D:\Retail` || s.ClearCache {
		t.Fatal(s)
	}
	os.WriteFile(settingsPath(), []byte(`{"dir":"C:\\Cata","clearCache":false}`), 0o644) // 1.2 : Cataclysm seul
	if s := loadSettings(game); strings.Contains(s.GameDir, "Cata") || !s.ClearCache {
		t.Fatal(s)
	}
	saveSettings(Settings{GameDir: `E:\Jeu`})
	if s := loadSettings(game); s.GameDir != `E:\Jeu` || s.ClearCache {
		t.Fatal(s)
	}
	cata, retail := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(cata, "Data"), 0o755)
	os.MkdirAll(filepath.Join(retail, "Data"), 0o755)
	os.MkdirAll(filepath.Join(retail, "_retail_"), 0o755)
	if refuseDir(cata) == "" || refuseDir(filepath.Join(retail, "_retail_")) == "" || refuseDir(retail) != "" || refuseDir(t.TempDir()) != "" {
		t.Fatal("refuseDir")
	}
}

// Mise à jour du launcher : seulement une version plus récente, et rien si le fichier est absent.
func TestNewLauncher(t *testing.T) {
	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if body == "" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(body))
	}))
	defer srv.Close()
	t.Setenv("APPDATA", t.TempDir())
	e := NewEngine(&Game{LauncherURL: srv.URL + "/launcher/manifest.json"}, nil)
	for b, want := range map[string]bool{
		"":             false,
		`{"files":[]}`: false,
		`{"launcher":{"version":"` + AppVersion + `","url":"a.exe","h":"x","s":1}}`: false,
		`{"launcher":{"version":"99.0.0","url":"a.exe","h":"x","s":1}}`:             true,
	} {
		body = b
		if got := e.newLauncher() != nil; got != want {
			t.Fatalf("%q : %v", b, got)
		}
	}
}

// Un client Battle.net de la même version est gardé tel quel ; seuls les fichiers du jeu sont contrôlés.
func TestOwnClient(t *testing.T) {
	info := func(version, tags string) string {
		return "Branch!STRING:0|Active!DEC:1|Tags!STRING:0|Version!STRING:0\neu|1|" + tags + "|" + version + "\n"
	}
	archive := strings.Repeat("a", 2<<20)
	files := map[string]string{
		".build.info":          info("12.1.7.71586", "frFR serveur"),
		"_retail_/Wow.exe":     "wow",
		"_retail_/Lanceur.exe": "lanceur",
		"Data/indices/x.index": "x",
		"Data/data/data.000":   archive,
	}
	m := Manifest{Build: "12.1.7.71586", Locale: "frFR", Base: "client/"}
	for p, b := range files {
		h := md5.Sum([]byte(b))
		f := FileEntry{P: p, S: int64(len(b)), H: hex.EncodeToString(h[:])}
		if strings.HasPrefix(p, "Data/data/") {
			f.V = 1
		}
		m.Files = append(m.Files, f)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/r/manifest.json", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(m) })
	mux.HandleFunc("/r/client/", func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "f", time.Now(), strings.NewReader(files[r.URL.Path[len("/r/client/"):]]))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	t.Setenv("APPDATA", t.TempDir())
	client := func(version, tags, data string) (*Engine, string) {
		dir := t.TempDir()
		os.MkdirAll(filepath.Join(dir, "_retail_"), 0o755)
		os.MkdirAll(filepath.Join(dir, "Data", "data"), 0o755)
		os.WriteFile(filepath.Join(dir, ".build.info"), []byte(info(version, tags)), 0o644)
		os.WriteFile(filepath.Join(dir, "_retail_", "Wow.exe"), []byte("wow"), 0o644)
		os.WriteFile(filepath.Join(dir, "Data", "data", "data.000"), []byte(data), 0o644)
		e := NewEngine(&Game{ManifestURL: srv.URL + "/r/manifest.json"}, nil)
		e.settings.GameDir = dir
		e.refresh(false)
		return e, dir
	}
	other := strings.Repeat("b", 2<<20)
	e, dir := client("12.1.7.71586", "frFR", other)
	if len(e.missing) != 1 || e.missing[0].P != "_retail_/Lanceur.exe" {
		t.Fatalf("même version : %v", e.missing)
	}
	e.Download()
	for _, full := range []bool{false, true} {
		e.refresh(full)
		if s := e.Snapshot(); s.Phase != PhaseReady || s.Detail == "" {
			t.Fatalf("%v %s %v", s.Phase, s.Status, e.missing)
		}
	}
	if readFile(t, filepath.Join(dir, "Data", "data", "data.000")) != other {
		t.Fatal("données du joueur modifiées")
	}
	for name, a := range map[string][3]string{
		"autre version": {"12.1.7.70000", "frFR", other},
		"autre langue":  {"12.1.7.71586", "enUS", other},
		"incomplet":     {"12.1.7.71586", "frFR", "b"},
	} {
		if e, _ := client(a[0], a[1], a[2]); len(e.missing) != 4 {
			t.Fatalf("%s : %v", name, e.missing)
		}
	}
	// client installé par le launcher : contrôle normal
	e, dir = client("12.1.7.70000", "frFR", other)
	e.Download()
	os.Remove(filepath.Join(dir, "Data", "indices", "x.index"))
	e.refresh(false)
	if len(e.missing) != 1 {
		t.Fatalf("installé par le launcher : %v", e.missing)
	}
}

// Fichiers ajoutés (files\ et mappings\) : installés, mis à jour, retirés avec le serveur, sans toucher
// à ceux que le joueur a posés lui-même.
func TestMods(t *testing.T) {
	files := map[string]string{
		"_retail_/Lanceur.exe":           "exe",
		"_retail_/files/item/a.blp":      "a",
		"_retail_/files/item/b.blp":      "b",
		"_retail_/mappings/azimov.txt":   "1;item/a.blp",
		"_retail_/mappings/azimov_2.txt": "2;item/b.blp",
	}
	var m Manifest
	build := func() {
		m = Manifest{Exe: "_retail_/Lanceur.exe", Portal: "exemple.test", Base: "client/"}
		for p, b := range files {
			h := md5.Sum([]byte(b))
			m.Files = append(m.Files, FileEntry{P: p, S: int64(len(b)), H: hex.EncodeToString(h[:])})
		}
	}
	build()
	mux := http.NewServeMux()
	mux.HandleFunc("/r/manifest.json", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(m) })
	mux.HandleFunc("/r/client/", func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "f", time.Now(), strings.NewReader(files[r.URL.Path[len("/r/client/"):]]))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	t.Setenv("APPDATA", t.TempDir())
	e := NewEngine(&Game{ManifestURL: srv.URL + "/r/manifest.json"}, nil)
	dir := t.TempDir()
	e.settings.GameDir = dir
	p := func(rel string) string { return filepath.Join(dir, "_retail_", filepath.FromSlash(rel)) }
	e.refresh(false)
	e.Download()
	if s := e.Snapshot(); s.Phase != PhaseReady || readFile(t, p("files/item/b.blp")) != "b" {
		t.Fatal(s.Phase, s.Status)
	}
	os.WriteFile(p("files/item/perso.blp"), []byte("perso"), 0o644)
	os.WriteFile(p("mappings/perso.txt"), []byte("perso"), 0o644)

	files["_retail_/mappings/azimov.txt"] = "1;item/a.blp;"
	delete(files, "_retail_/files/item/b.blp")
	delete(files, "_retail_/mappings/azimov_2.txt")
	build()
	e.refresh(true) // le retrait a aussi lieu avec « Vérifier les fichiers »
	if len(e.missing) != 1 || e.missing[0].P != "_retail_/mappings/azimov.txt" {
		t.Fatal(e.missing)
	}
	e.Download()
	if s := e.Snapshot(); s.Phase != PhaseReady || readFile(t, p("mappings/azimov.txt")) != "1;item/a.blp;" {
		t.Fatal(s.Phase, s.Status)
	}
	if exists(p("files/item/b.blp")) || exists(p("mappings/azimov_2.txt")) {
		t.Fatal("fichier retiré du serveur conservé")
	}
	if !exists(p("files/item/a.blp")) || !exists(p("files/item/perso.blp")) || !exists(p("mappings/perso.txt")) {
		t.Fatal("fichier à garder supprimé")
	}
	// modèle remplacé sur le serveur par un autre de même taille : l'empreinte du manifeste suffit à le voir
	files["_retail_/files/item/a.blp"] = "z"
	build()
	e.refresh(false)
	if len(e.missing) != 1 {
		t.Fatal(e.missing)
	}
	e.Download()
	if readFile(t, p("files/item/a.blp")) != "z" {
		t.Fatal("modèle de même taille non remplacé")
	}
	// fichier vide (Data\\wow\\.residency…) : rien à télécharger, mais il doit être créé
	files["Data/wow/.vide"] = ""
	build()
	e.refresh(false)
	e.Download()
	if s := e.Snapshot(); s.Phase != PhaseReady || !exists(filepath.Join(dir, "Data", "wow", ".vide")) {
		t.Fatal(s.Phase, s.Status)
	}
	if retailArgs(&m) != "--mods Add" || retailArgs(&Manifest{}) != "" {
		t.Fatal("retailArgs")
	}
}
