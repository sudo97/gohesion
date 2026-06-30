#!/usr/bin/env bash
set -u -o pipefail

if [ "$#" -ne 1 ]; then
  echo "Usage: $0 <directory>"
  exit 2
fi

TARGET_DIR="$1"
if [ ! -d "$TARGET_DIR" ]; then
  echo "Error: '$TARGET_DIR' is not a directory"
  exit 2
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPORT_FILE="${SCRIPT_DIR}/report"
TOOL_BIN="${SCRIPT_DIR}/.ts-cohesion-report-bin"

cleanup() {
  rm -f "$TOOL_BIN"
}
trap cleanup EXIT

: > "$REPORT_FILE"

echo "ts-cohesion report" >> "$REPORT_FILE"
echo "generated_at: $(date -u +"%Y-%m-%dT%H:%M:%SZ")" >> "$REPORT_FILE"
echo "target_dir: $TARGET_DIR" >> "$REPORT_FILE"
echo >> "$REPORT_FILE"

echo "Building analyzer..."
if ! (cd "$SCRIPT_DIR" && go build -o "$TOOL_BIN" .); then
  echo "Failed to build analyzer binary" | tee -a "$REPORT_FILE"
  exit 1
fi

count=0
while IFS= read -r -d '' ts_file; do
  count=$((count + 1))

  {
    echo "================================================================================"
    echo "FILE: $ts_file"
    echo "================================================================================"
  } >> "$REPORT_FILE"

  if "$TOOL_BIN" --json "$ts_file" >> "$REPORT_FILE" 2>&1; then
    echo >> "$REPORT_FILE"
  else
    {
      echo
      echo "[ERROR] analysis failed for: $ts_file"
      echo
    } >> "$REPORT_FILE"
  fi
done < <(find "$TARGET_DIR" -type f \( -name '*.ts' -o -name '*.tsx' \) -print0)

if [ "$count" -eq 0 ]; then
  echo "No .ts/.tsx files found under: $TARGET_DIR" >> "$REPORT_FILE"
fi

echo "Done. Processed $count .ts/.tsx files. Report written to: $REPORT_FILE"
