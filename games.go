// Jeux proposés par le launcher (Cataclysm, Retail) : adresses, launcher.ini et réglages du joueur.
package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type Game struct {
	ID          string
	Name        string // nom affiché
	Tab         string // libellé de l'onglet
	Realm       string // nom du royaume tant que api.php n'a pas répondu
	Folder      string // dossier d'installation par défaut
	Retail      bool
	ManifestURL string
	APIURL      string
	SiteURL     string
	VoteURL     string
	RegisterURL string
	DiscordURL  string
}

// Adresses par défaut (modifiables avec launcher.ini à côté de l'exe).
var (
	gameCata = &Game{
		ID: "cata", Name: "Cataclysm", Tab: "CATACLYSM 4.3.4", Realm: "Azimov", Folder: "Azimov Online",
		ManifestURL: "http://163.172.102.172/launcher/manifest.json",
		APIURL:      "http://163.172.102.172/api.php",
		SiteURL:     "http://163.172.102.172/",
		DiscordURL:  "https://discord.gg/hYSxUaxaxN",
	}
	gameRetail = &Game{
		ID: "retail", Name: "Retail", Tab: "RETAIL MIDNIGHT", Realm: "Azimov Retail", Folder: "Azimov Retail", Retail: true,
		ManifestURL: "http://163.172.102.172/launcher/retail/manifest.json",
		APIURL:      "http://163.172.102.172/api_retail.php",
		SiteURL:     "http://163.172.102.172/",
		DiscordURL:  "https://discord.gg/hYSxUaxaxN",
	}
)

// launcher.ini (facultatif, à côté de l'exe) : manifest=, api=, site=, vote=, register=, discord=
// Les mêmes clés précédées de « retail_ » concernent le Retail.
func loadIni() {
	f, err := os.Open(filepath.Join(exeDir(), "launcher.ini"))
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
		g := gameCata
		if rest, found := strings.CutPrefix(k, "retail_"); found {
			g, k = gameRetail, rest
		}
		switch k {
		case "manifest":
			g.ManifestURL = v
		case "api":
			g.APIURL = v
		case "site":
			g.SiteURL = v
		case "vote":
			g.VoteURL = v
		case "register":
			g.RegisterURL = v
		case "discord":
			g.DiscordURL = v
		}
	}
}

// ---------------------------------------------------------------- réglages

type Settings struct {
	GameDir    string `json:"dir"`
	ClearCache bool   `json:"clearCache"`
}

// settings.json : les réglages Cataclysm restent à la racine, comme avant la version 1.3.
type settingsFile struct {
	Settings
	Retail   Settings `json:"retail"`
	LastGame string   `json:"game"`
}

func (f *settingsFile) of(g *Game) *Settings {
	if g.Retail {
		return &f.Retail
	}
	return &f.Settings
}

var settingsMu sync.Mutex

func settingsPath() string {
	base := os.Getenv("APPDATA")
	if base == "" {
		base = exeDir()
	}
	return filepath.Join(base, "AzimovLauncher", "settings.json")
}

func readSettings() settingsFile {
	f := settingsFile{Settings: Settings{ClearCache: true}, Retail: Settings{ClearCache: true}}
	if b, err := os.ReadFile(settingsPath()); err == nil {
		json.Unmarshal(b, &f)
	}
	return f
}

func updateSettings(fn func(*settingsFile)) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	f := readSettings()
	fn(&f)
	p := settingsPath()
	os.MkdirAll(filepath.Dir(p), 0o755)
	b, _ := json.MarshalIndent(f, "", "  ")
	os.WriteFile(p, b, 0o644)
}

func saveSettings(g *Game, s Settings) {
	updateSettings(func(f *settingsFile) { *f.of(g) = s })
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func isRetailDir(dir string) bool { return exists(filepath.Join(dir, "_retail_")) }

func loadSettings(g *Game) Settings {
	settingsMu.Lock()
	f := readSettings()
	settingsMu.Unlock()
	s := *f.of(g)
	if s.GameDir == "" {
		// l'exe est posé dans un client existant ? on l'utilise
		if d := exeDir(); exists(filepath.Join(d, "Data")) && isRetailDir(d) == g.Retail {
			s.GameDir = d
		} else {
			s.GameDir = filepath.Join(os.Getenv("SystemDrive")+`\`, "Jeux", g.Folder)
		}
	}
	return s
}

// Dossier choisi par le joueur : "" = accepté, sinon la raison du refus.
// Les deux clients ont chacun un dossier Data : ils ne doivent jamais être mélangés.
func (e *Engine) refuseDir(dir string) string {
	for _, o := range e.others {
		if strings.EqualFold(filepath.Clean(o.gameDir()), filepath.Clean(dir)) {
			return "Ce dossier est déjà utilisé par " + o.game.Name + ". Choisis un dossier différent pour chaque jeu."
		}
	}
	if !e.game.Retail && isRetailDir(dir) {
		return "Ce dossier contient un client Retail. Choisis un autre dossier pour Cataclysm."
	}
	if e.game.Retail && !isRetailDir(dir) && exists(filepath.Join(dir, "Data")) {
		return "Ce dossier contient un autre client. Choisis un dossier vide pour le Retail."
	}
	if e.game.Retail && strings.EqualFold(filepath.Base(dir), "_retail_") {
		return "Choisis le dossier qui contient « _retail_ », pas « _retail_ » lui-même."
	}
	return ""
}
