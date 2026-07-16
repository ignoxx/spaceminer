#!/usr/bin/env bash
set -euo pipefail

root="${1:-network-results/$(date -u +%Y%m%dT%H%M%SZ)}"
for profile in clean_local good_broadband distant_broadband unstable_mobile temporary_outage; do
  scripts/run-network-profile.sh "$profile" "$root/$profile"
done

