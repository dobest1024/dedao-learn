#!/usr/bin/env bash
# macOS Developer ID 签名、Apple Notarization 公证与装订脚本
# 用法：
#   APPLE_SIGN_IDENTITY="Developer ID Application: Your Name (TEAMID)" \
#   APPLE_ID="you@example.com" \
#   APPLE_TEAM_ID="TEAMID" \
#   APPLE_APP_PASSWORD="xxxx-xxxx-xxxx-xxxx" \
#   ./scripts/notarize-mac.sh build/bin/DedaoSip.app build/bin/DedaoSip-1.0.0-arm64.dmg
set -euo pipefail

APP_PATH="${1:-build/bin/DedaoSip.app}"
DMG_PATH="${2:-build/bin/DedaoSip-1.0.0-arm64.dmg}"

if [[ ! -d "$APP_PATH" ]]; then
  echo "未找到应用包: $APP_PATH（请先运行 make desktop）" >&2
  exit 1
fi

if [[ -z "${APPLE_SIGN_IDENTITY:-}" ]]; then
  echo "未配置 APPLE_SIGN_IDENTITY，跳过 Developer ID 签名与 Apple 公证（当前保留本地自签名）。"
  exit 0
fi

echo "==> 1. 使用 Hardened Runtime 签名应用包..."
codesign --force --deep --options runtime --timestamp \
  --sign "${APPLE_SIGN_IDENTITY}" \
  "${APP_PATH}"
codesign --verify --deep --strict --verbose=2 "${APP_PATH}"

echo "==> 2. 重新封装并签名 DMG..."
STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT
cp -R "${APP_PATH}" "${STAGE}/$(basename "${APP_PATH}")"
ln -s /Applications "${STAGE}/Applications"
rm -f "${DMG_PATH}"
hdiutil create -volname "细品得到 DedaoSip" -srcfolder "${STAGE}" -ov -format UDZO "${DMG_PATH}"
codesign --force --timestamp --sign "${APPLE_SIGN_IDENTITY}" "${DMG_PATH}"

if [[ -n "${APPLE_ID:-}" && -n "${APPLE_TEAM_ID:-}" && -n "${APPLE_APP_PASSWORD:-}" ]]; then
  echo "==> 3. 提交 Apple notarytool 公证并等待结果..."
  xcrun notarytool submit "${DMG_PATH}" \
    --apple-id "${APPLE_ID}" \
    --team-id "${APPLE_TEAM_ID}" \
    --password "${APPLE_APP_PASSWORD}" \
    --wait
  echo "==> 4. 装订公证票据 (stapler)..."
  xcrun stapler staple "${DMG_PATH}"
  xcrun stapler validate "${DMG_PATH}"
  spctl -a -t open --context context:primary-signature -v "${DMG_PATH}"
  echo "macOS Developer ID 签名与 Apple 公证全部完成: ${DMG_PATH}"
else
  echo "已完成 Developer ID 签名，未提供 APPLE_ID/APPLE_TEAM_ID/APPLE_APP_PASSWORD，跳过在线公证。"
fi
