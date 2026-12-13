#!/bin/sh
# Started as root (a NAS or a plain docker run): give CINR its folders, then run
# it as PUID:PGID. Started as another user: run it as that user.
set -e
if [ "$(id -u)" = 0 ]; then
	owner="${PUID:-1000}:${PGID:-1000}"
	# Only CINR's own files. Nothing else in a mounted folder is touched.
	chown "$owner" /config || true
	for item in /config/cinr.db* /config/cinr.lock /config/secret.key /config/backups; do
		if [ -e "$item" ]; then chown -R "$owner" "$item" || true; fi
	done
	# Empty folders are new ones. A folder with files in it keeps its owner.
	if [ -z "$(ls -A /data)" ]; then
		mkdir /data/tv /data/movies 2>/dev/null && chown "$owner" /data /data/tv /data/movies || true
	fi
	if [ -z "$(ls -A /downloads)" ]; then chown "$owner" /downloads 2>/dev/null || true; fi
	exec su-exec "$owner" /usr/local/bin/cinr "$@"
fi
exec /usr/local/bin/cinr "$@"
