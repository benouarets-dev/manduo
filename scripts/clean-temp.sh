#!/usr/bin/env bash
# Entfernt temporäre Build- und Prüfdateien des Projekts. Quellcode, Abhängigkeiten,
# der laufende Dev-Build (web/.next/dev) und lokale Daten bleiben unberührt.
set -euo pipefail
cd "$(dirname "$0")/.."

before=$(du -sk . 2>/dev/null | cut -f1)

# Alte Build-Ausgaben einzelner Gateway-Läufe und der Build-Cache von Next.js.
rm -rf web/.next/opngw-* web/.next/cache web/.next/dev/cache
# Screenshots und Zwischenstände der Design-Prüfungen.
rm -rf .impeccable/review .impeccable/questions .impeccable/hook.cache.json
# Versehentlich im Repository abgelegte Screenshots und Logs (nur ungetrackte Dateien).
git ls-files --others --exclude-standard -- '*.png' '*.log' | xargs -r rm -f
# TypeScript-Inkrementalstand; wird beim nächsten Typecheck neu erzeugt.
rm -f web/tsconfig.tsbuildinfo

after=$(du -sk . 2>/dev/null | cut -f1)
echo "Freigegeben: $(( (before - after) / 1024 )) MB"
