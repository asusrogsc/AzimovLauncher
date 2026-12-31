#!/usr/bin/env python3
"""Prépare la publication du launcher : écrit manifest.json à côté de l'exe compilé.

Usage : python tools/publier.py <dossier contenant AzimovLauncher.exe>
Les deux fichiers vont ensuite dans htdocs\\launcher\\ (l'exe d'abord).
"""
import hashlib
import json
import re
import sys
from pathlib import Path

root = Path(__file__).resolve().parent.parent
dst = Path(sys.argv[1] if len(sys.argv) > 1 else root)
exe = (dst / "AzimovLauncher.exe").read_bytes()
version = re.search(r'const AppVersion = "([0-9.]+)"', (root / "core.go").read_text(encoding="utf-8")).group(1)
if version.encode() not in exe:
    sys.exit(f"AzimovLauncher.exe n'est pas en version {version} : recompile-le.")
# « files » vide : l'onglet Cataclysm des launchers 1.4.1 et avant n'a plus rien à télécharger.
(dst / "manifest.json").write_text(json.dumps({
    "name": "Azimov Retail", "version": "1", "delete": [], "files": [],
    "launcher": {"version": version, "url": "AzimovLauncher.exe", "h": hashlib.md5(exe).hexdigest(), "s": len(exe)},
}, ensure_ascii=False, indent=1) + "\n", encoding="utf-8")
print(f"manifest.json : version {version}, {len(exe)} octets")
