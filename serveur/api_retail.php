<?php
// Azimov Retail — statut du royaume et actualités pour le launcher, en JSON (même format que api.php).
require __DIR__ . '/inc/bootstrap.php';

header('Content-Type: application/json; charset=utf-8');
header('Cache-Control: no-cache');

$st = retail_status();
$base = (!empty($_SERVER['HTTPS']) ? 'https' : 'http') . '://' . ($_SERVER['HTTP_HOST'] ?? 'localhost')
      . rtrim(str_replace('\\', '/', dirname($_SERVER['SCRIPT_NAME'] ?? '/')), '/');

$out = [
    'server' => RETAIL_NAME,
    'realm'  => RETAIL_NAME,
    'auth'   => (bool)$st['auth'],
    'world'  => (bool)$st['world'],
    'online' => $st['online'],
    'site'   => $base . '/',
    'news'   => array_slice($CFG['retail_news'] ?? [], 0, 4),
];
if (retail_ready()) {                                   // affiche « Créer un compte » et « Voter » dans le launcher
    $out['register'] = $base . '/inscription.php';
    $out['vote']     = $base . '/voter.php';
}
echo json_encode($out, JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES);
