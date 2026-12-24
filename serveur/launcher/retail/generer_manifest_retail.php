<?php
// Azimov Retail — génère manifest.json (liste des fichiers du client Retail) pour le launcher.
//
//   C:\xampp\php\php.exe C:\xampp\htdocs\launcher\retail\generer_manifest_retail.php
//
// Le premier passage lit tout le client (environ 127 Go : compter plusieurs dizaines de minutes).
// Les suivants ne relisent que les fichiers modifiés (empreintes gardées dans empreintes.json).
// Ne pas lancer le jeu depuis ce dossier client : il modifie les archives Data, que tous les
// joueurs devraient alors retélécharger. Se servir d'une autre copie pour jouer.
declare(strict_types=1);
if (PHP_SAPI !== 'cli') { http_response_code(403); exit; }
set_time_limit(0);

// ---------- réglages ----------
$CLIENT  = array_values(array_filter(array_slice($argv, 1), fn($a) => $a[0] !== '-'))[0] ?? 'E:\Client Retail\Client Azimov Midnight';
$PORTAL  = 'azimovserveurs.duckdns.org';
$EXE     = '_retail_/Burralis Game Launcher.exe';
$LOCALE  = 'frFR';
$VERSION = '1';                 // version affichée dans le launcher (« Patch 1 »)
$DELETE  = [];                  // fichiers à supprimer chez les joueurs (chemins relatifs, avec /)

// seuls fichiers que les joueurs téléchargent (chemins en minuscules) : tout le reste du dossier est
// ignoré (extracteurs, DLL OpenSSL, WoW.txt, Battle.net…)
$INCLUS = '#^(\.build\.info$|data/|_retail_/)#';
// et, dans ces dossiers, jamais : réglages et comptes, journaux, caches
// Des addons, seul AzimovTalents est distribué : ceux des joueurs et TrinityAdmin (MJ) ne sont jamais touchés
$EXCLUS = '#^(_retail_/(wtf|logs|cache|errors|screenshots|gpucache)/|_retail_/interface/addons/(?!azimovtalents/)|_retail_/\.curseclient$'
        . '|data/.*/shmem$|.*\.(lru|azdl|tmp|bak)$)#';
// modifiés par le client en jouant : le launcher les contrôle autrement (voir retail.go)
$VARIABLES = '#^data/(data|ecache|wow)/#';
// ------------------------------

$root = rtrim(str_replace('\\', '/', $CLIENT), '/');
if (!is_dir($root)) { fwrite(STDERR, "Dossier introuvable : $root\n"); exit(1); }
if (!is_file("$root/$EXE")) { fwrite(STDERR, "Lanceur absent du client : $root/$EXE\nCopie-le à cet endroit puis relance.\n"); exit(1); }

// version du client, lue dans .build.info
$build = '';
$info = is_file("$root/.build.info") ? file("$root/.build.info", FILE_IGNORE_NEW_LINES) : [];
if ($info) {
    $cols = array_map(fn($c) => explode('!', $c)[0], explode('|', $info[0]));
    foreach (array_slice($info, 1) as $l) {
        $v = explode('|', $l);
        if (count($v) !== count($cols)) continue;
        $row = array_combine($cols, $v);
        if (($row['Active'] ?? '1') === '1') { $build = $row['Version'] ?? ''; break; }
    }
}
if ($build === '') { fwrite(STDERR, "Version du client illisible dans $root/.build.info\n"); exit(1); }

$cacheFile = __DIR__ . '/empreintes.json';
$cache = is_file($cacheFile) ? (json_decode((string)file_get_contents($cacheFile), true) ?: []) : [];

$list = []; $total = 0;
$it = new RecursiveIteratorIterator(new RecursiveDirectoryIterator($root, FilesystemIterator::SKIP_DOTS));
foreach ($it as $file) {
    if (!$file->isFile()) continue;
    $rel = substr(str_replace('\\', '/', $file->getPathname()), strlen($root) + 1);
    if (!preg_match($INCLUS, strtolower($rel)) || preg_match($EXCLUS, strtolower($rel))) continue;
    $list[$rel] = [$file->getSize(), $file->getMTime()];
    $total += $file->getSize();
}
ksort($list, SORT_STRING);
printf("Client %s : %d fichiers, %.1f Go\n", $build, count($list), $total / 1073741824);
if (in_array('--liste', $argv, true)) {   // aperçu sans calculer les empreintes
    foreach ($list as $rel => [$size]) printf("%12.1f Mo  %s\n", $size / 1048576, $rel);
    exit;
}

$files = []; $new = []; $done = 0; $saved = time();
foreach ($list as $rel => [$size, $mtime]) {
    $c = $cache[$rel] ?? null;
    if ($c && $c[0] === $size && $c[1] === $mtime) {
        $h = $c[2];
    } else {
        printf("[%3d %%] %s\n", $total ? (int)($done * 100 / $total) : 0, $rel);
        $h = md5_file("$root/$rel");
        clearstatcache(true, "$root/$rel");
        if ($h === false || filesize("$root/$rel") !== $size) {
            fwrite(STDERR, "Fichier illisible ou modifié pendant la lecture (jeu ouvert ?) : $rel\n");
            exit(1);
        }
    }
    $cache[$rel] = $new[$rel] = [$size, $mtime, $h];
    $done += $size;
    if (time() - $saved > 30) { ecrire($cacheFile, $cache); $saved = time(); }
    $f = ['p' => $rel, 's' => $size, 'h' => $h];
    if (preg_match($VARIABLES, strtolower($rel))) $f['v'] = 1;
    $files[] = $f;
}
ecrire($cacheFile, $new);
ecrire(__DIR__ . '/manifest.json', [
    'name' => 'Azimov Retail', 'version' => $VERSION, 'exe' => $EXE, 'portal' => $PORTAL, 'build' => $build,
    'locale' => $LOCALE, 'base' => 'client/', 'total' => $total, 'delete' => $DELETE, 'files' => $files,
]);
// le .htaccess du site interdit les .json : on autorise celui-ci
if (!is_file(__DIR__ . '/.htaccess')) {
    file_put_contents(__DIR__ . '/.htaccess', "<Files \"manifest.json\">\n  Require all granted\n</Files>\n<Files \"empreintes.json\">\n  Require all denied\n</Files>\n");
}
echo "OK : manifest.json\n";

function ecrire(string $f, array $data): void
{
    $json = json_encode($data, JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_THROW_ON_ERROR);
    if (file_put_contents("$f.tmp", $json) === false || !rename("$f.tmp", $f)) {
        fwrite(STDERR, "Écriture impossible : $f\n");
        exit(1);
    }
}
