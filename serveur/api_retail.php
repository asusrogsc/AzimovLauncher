<?php
// Azimov Retail — statut du royaume et actualités pour le launcher, en JSON (même format que api.php).
//
// Facultatif, dans config.php :
//   'retail_char_db' => [...]   même forme que 'char_db', base « characters » du Retail : joueurs connectés
//   'retail_news'    => [...]   même forme que 'news'
require __DIR__ . '/inc/bootstrap.php';

header('Content-Type: application/json; charset=utf-8');
header('Cache-Control: no-cache');

function port_ouvert(int $port): bool
{
    $fp = @fsockopen('127.0.0.1', $port, $en, $es, 1.0);
    if (!$fp) return false;
    fclose($fp);
    return true;
}

$cache = __DIR__ . '/data/status_retail.json';
$st = is_file($cache) && filemtime($cache) > time() - 30 ? json_decode((string)file_get_contents($cache), true) : null;
if (!$st) {
    $st = ['auth' => port_ouvert(1119), 'world' => port_ouvert(8089), 'online' => null];
    if (isset($CFG['retail_char_db'])) {
        try {
            $st['online'] = (int)db('retail_char_db')->query('SELECT COUNT(*) FROM characters WHERE online = 1')->fetchColumn();
        } catch (Throwable $e) { /* base injoignable : nombre de joueurs masqué */ }
    }
    @file_put_contents($cache, json_encode($st));
}

$base = (!empty($_SERVER['HTTPS']) ? 'https' : 'http') . '://' . ($_SERVER['HTTP_HOST'] ?? 'localhost')
      . rtrim(str_replace('\\', '/', dirname($_SERVER['SCRIPT_NAME'] ?? '/')), '/');

echo json_encode([
    'server' => 'Azimov Retail',
    'realm'  => 'Azimov Retail',
    'auth'   => (bool)$st['auth'],
    'world'  => (bool)$st['world'],
    'online' => $st['online'],
    'site'   => $base . '/',
    'news'   => array_slice($CFG['retail_news'] ?? [], 0, 4),
], JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES);
