#!/usr/bin/env sh
set -eu

pattern='TestDevAuthEntersUniverseFromCompleteInitialState|TestIncompatibleHandshakeIsRejectedBeforeWorldEntry|TestCompatibleConnectedAndNewClientsReceiveActivatedPublicRevision|TestExpeditionLifecycleRecoveryStatisticsAndRepeat|TestAsteroidMiningCommandsRangeAndPrivacy|TestDockedSaleClearsCargoAndImmediatelyGrantsProgression|TestSQLiteProgressionSurvivesProcessRestart|TestChatOrdersGloballyAndJoinGetsOnlyLastHundredBeforeLive|TestReconnectTransfersAuthorityAndSendsCurrentState|TestApplicationLifecycle'
GOCACHE=${GOCACHE:-/tmp/spaceminer-go-cache} go test -count=1 -run "$pattern" ./internal/server ./internal/persistence

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM
scripts/build-linux-server.sh "$tmp/linux-server"
scripts/verify-release.sh linux-server "$tmp/linux-server"
scripts/test-release-layouts.sh
scripts/test-release-operations.sh
mkdir -p "$tmp/native-release"
GOCACHE=${GOCACHE:-/tmp/spaceminer-go-cache} go build -trimpath -o "$tmp/native-release/spaceminer-server" ./cmd/server
cp -R "$tmp/linux-server/content" "$tmp/native-release/content"
cp -R "$tmp/linux-server/content-assets" "$tmp/native-release/content-assets"
STEAM_WEB_API_PUBLISHER_KEY=preflight-not-a-real-key "$tmp/native-release/spaceminer-server" \
  -preflight -production -auth steam -steam-app-id 480 \
  -steam-web-api-identity spaceminer-production -metrics-listen '' \
  -content "$tmp/native-release/content" -content-assets "$tmp/native-release/content-assets" \
  -content-reload=false -database "$tmp/source.db"
scripts/backup-release-data.sh "$tmp/source.db" "$tmp/backup.tar.gz"
scripts/verify-restore.sh "$tmp/backup.tar.gz" "$tmp/native-release"
GOCACHE=${GOCACHE:-/tmp/spaceminer-go-cache} GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -trimpath -tags production -o "$tmp/spaceminer.exe" ./cmd/client
echo 'release smoke passed (Steam partner login remains a manual sign-off gate)'
