#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
VERSION="${VERSION:-1.0.0}"
OUT_TAR="${ROOT_DIR}/build/bin/dedao-website-1panel.tar.gz"
DEPLOY_SSH=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --deploy-ssh)
      DEPLOY_SSH="${2:-}"
      shift 2
      ;;
    *)
      echo "未知参数: $1" >&2
      exit 1
      ;;
  esac
done

DMG_SRC="${ROOT_DIR}/build/bin/DedaoSip-${VERSION}-arm64.dmg"
WIN_INST_SRC="${ROOT_DIR}/build/bin/DedaoSip-windows-amd64-installer.exe"
WIN_PORT_SRC="${ROOT_DIR}/build/bin/细品得到.exe"

STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT

mkdir -p "${STAGE}/assets" "${STAGE}/downloads"
cp "${ROOT_DIR}/website/index.html" \
   "${ROOT_DIR}/website/styles.css" \
   "${ROOT_DIR}/website/app.js" \
   "${ROOT_DIR}/website/releases.json" \
   "${STAGE}/"
cp -R "${ROOT_DIR}/website/assets/." "${STAGE}/assets/"

copy_if_exists() {
  local src="$1"
  local dst="$2"
  if [[ -f "$src" ]]; then
    cp "$src" "$dst"
    echo "  + $(basename "$dst") ($(du -h "$dst" | awk '{print $1}'))"
  else
    echo "  ! 跳过缺失安装包: $src" >&2
  fi
}

echo "打包官网与下载产物 (v${VERSION})..."
copy_if_exists "$DMG_SRC" "${STAGE}/downloads/DedaoSip-${VERSION}-arm64.dmg"
copy_if_exists "$WIN_INST_SRC" "${STAGE}/downloads/DedaoSip-${VERSION}-windows-amd64-installer.exe"
copy_if_exists "$WIN_PORT_SRC" "${STAGE}/downloads/DedaoSip-${VERSION}-windows-amd64-portable.exe"

mkdir -p "$(dirname "$OUT_TAR")"
tar -C "$STAGE" -czf "$OUT_TAR" .
echo "已生成 1Panel 站点归档: ${OUT_TAR} ($(du -h "$OUT_TAR" | awk '{print $1}'))"

if [[ -n "$DEPLOY_SSH" ]]; then
  echo "同步至远程 1Panel 站点: ${DEPLOY_SSH}"
  rsync -avz --delete -e "/usr/bin/ssh" "${STAGE}/" "${DEPLOY_SSH%/}/"
  echo "同步完成。"
fi
