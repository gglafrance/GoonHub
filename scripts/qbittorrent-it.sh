#!/usr/bin/env bash
# Disposable qBittorrent 5.x for the integration tests (docs/TORRENTS.md, "Testing").
#
#   scripts/qbittorrent-it.sh start <name> <host-data-dir>
#   scripts/qbittorrent-it.sh stop <name>
#
# start runs qBittorrent (image $QBT_IT_IMAGE, default qbittorrentofficial/qbittorrent-nox:5.2.3-lt2-1)
# (qBittorrent 5.2.3 with libtorrent 2.0, like production: the plain "5.x.y-1" tags of this
# image are built with libtorrent 1.2, which reads hybrid torrents as v1 only)
# as the container <name> on the docker network gh-it (created if missing), with a pre-seeded
# configuration (scripts/qbittorrent-it/qBittorrent.conf): WebUI user admin / adminadmin,
# CSRF protection on, host header validation off, DHT/PeX/LSD and queueing off. The host data
# directory is mounted at /qbt-data: mount it at the same path in the test container, so that
# torrents added with a save path under /qbt-data find the data the tests wrote.
# It waits until the WebUI answers, then prints the environment of the tests:
#
#   GOONHUB_TEST_QBITTORRENT_URL=http://<name>:8080
#   GOONHUB_TEST_QBITTORRENT_USERNAME=admin
#   GOONHUB_TEST_QBITTORRENT_PASSWORD=adminadmin
#   GOONHUB_TEST_QBITTORRENT_DATA_DIR=/qbt-data
#
# Example (Git Bash on Windows; use one container name per worktree, gh-it-qbt-<wt>):
#
#   mkdir -p F:/GitHub/gh/tmp-qbt-it
#   scripts/qbittorrent-it.sh start gh-it-qbt-qbt F:/GitHub/gh/tmp-qbt-it
#   MSYS_NO_PATHCONV=1 docker run --rm --network gh-it -v F:/GitHub/gh/GoonHub-qbt:/src \
#     -v F:/GitHub/gh/tmp-qbt-it:/qbt-data -v gh-gomod:/go/pkg/mod -v gh-gobuild:/root/.cache/go-build \
#     -e GOONHUB_TEST_QBITTORRENT_URL=http://gh-it-qbt-qbt:8080 -e GOONHUB_TEST_QBITTORRENT_USERNAME=admin \
#     -e GOONHUB_TEST_QBITTORRENT_PASSWORD=adminadmin -e GOONHUB_TEST_QBITTORRENT_DATA_DIR=/qbt-data \
#     -w /src golang:1.24 go test -race -run Integration ./internal/infrastructure/qbittorrent/...
#   scripts/qbittorrent-it.sh stop gh-it-qbt-qbt
#
# stop removes the container and its configuration volume (never the data directory).
set -euo pipefail
export MSYS_NO_PATHCONV=1

IMAGE="${QBT_IT_IMAGE:-qbittorrentofficial/qbittorrent-nox:5.2.3-lt2-1}"
NETWORK="gh-it"
SCRIPT_DIR="$(dirname "${BASH_SOURCE[0]}")"
CONF="$SCRIPT_DIR/qbittorrent-it/qBittorrent.conf"

usage() {
	echo "usage: $0 start <name> <host-data-dir> | stop <name>" >&2
	exit 2
}

cmd="${1:-}"
name="${2:-}"
[ -n "$cmd" ] && [ -n "$name" ] || usage

case "$cmd" in
start)
	data="${3:-}"
	[ -n "$data" ] || usage
	[ -f "$CONF" ] || { echo "missing $CONF" >&2; exit 1; }
	docker network inspect "$NETWORK" >/dev/null 2>&1 || docker network create "$NETWORK" >/dev/null
	docker rm -f "$name" >/dev/null 2>&1 || true
	docker volume rm "$name-config" >/dev/null 2>&1 || true
	docker volume create "$name-config" >/dev/null
	# Seed the profile (the entrypoint keeps an existing qBittorrent.conf and chowns /config)
	docker run --rm -i --entrypoint sh -v "$name-config:/config" "$IMAGE" \
		-c 'mkdir -p /config/qBittorrent/config && cat > /config/qBittorrent/config/qBittorrent.conf' <"$CONF"
	docker run -d --name "$name" --network "$NETWORK" \
		-e QBT_LEGAL_NOTICE=confirm -e QBT_WEBUI_PORT=8080 -e UMASK=000 \
		-v "$name-config:/config" -v "$data:/qbt-data" \
		"$IMAGE" >/dev/null
	for _ in $(seq 1 60); do
		code="$(docker exec "$name" sh -c 'curl -s -o /dev/null -w "%{http_code}" http://127.0.0.1:8080/api/v2/app/version' 2>/dev/null || true)"
		if [ "$code" = "200" ] || [ "$code" = "403" ]; then
			# the data directory must be writable by qBittorrent (it writes .parts files)
			docker exec "$name" sh -c 'chmod 0777 /qbt-data' >/dev/null 2>&1 || true
			echo "GOONHUB_TEST_QBITTORRENT_URL=http://$name:8080"
			echo "GOONHUB_TEST_QBITTORRENT_USERNAME=admin"
			echo "GOONHUB_TEST_QBITTORRENT_PASSWORD=adminadmin"
			echo "GOONHUB_TEST_QBITTORRENT_DATA_DIR=/qbt-data"
			exit 0
		fi
		sleep 1
	done
	echo "qBittorrent did not start; logs:" >&2
	docker logs "$name" >&2 || true
	exit 1
	;;
stop)
	docker rm -f "$name" >/dev/null 2>&1 || true
	docker volume rm "$name-config" >/dev/null 2>&1 || true
	;;
*)
	usage
	;;
esac
