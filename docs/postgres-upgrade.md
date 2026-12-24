# Backup, restore and PostgreSQL upgrade

Everything the app stores is in PostgreSQL, so a database dump is a complete backup. Run the commands in the folder with your `compose.yaml`.

## Make a backup

```sh
(umask 077; docker compose exec -T db pg_dump -U your_spoti -Fc your_spoti > your_spoti.dump)
```

The app can keep running. Check that the file is not empty, and keep it private: it holds your listening history and the Spotify logins of every account. The Spotify logins in the dump are encrypted with `SESSION_KEY`.

Keep a copy of `.env` as well, because sessions, API keys, MCP connections and the encrypted Spotify logins only work with the same `SESSION_KEY`. A dump together with `.env` gives access to the Spotify accounts, so protect both, preferably apart from each other.

## Restore a backup

First check that the dump can be read to the end:

```sh
docker compose up -d --wait db
docker compose exec -T db pg_restore -f /dev/null < your_spoti.dump && echo "dump is complete"
```

Go on only if it says `dump is complete`. The next commands **delete the current database** and replace it with the dump.

```sh
docker compose down -v                       # removes the containers and the database volume
docker compose up -d --wait db               # an empty database
docker compose exec -T db pg_restore -U your_spoti -d your_spoti --no-owner --exit-on-error < your_spoti.dump
docker compose up -d
```

## PostgreSQL versions

A PostgreSQL major version cannot open the data files of an older one. The official image then refuses to start (`there appears to be PostgreSQL data in: /var/lib/postgresql/18/docker`). Your data is not touched; you have to dump it with the old version and restore it into an empty database of the new one. This is why the major version in [`compose.yaml`](../compose.yaml) is never updated automatically.

Minor updates (e.g. 19.0 to 19.1) need nothing but `docker compose pull && docker compose up -d`.

## New major version (Docker Compose)

The example goes from 18 to 19. Run it in the folder with your `compose.yaml`.

1. With the old `compose.yaml` (still `postgres:18`), stop the app and dump the database:

   ```sh
   docker compose stop app
   (umask 077; docker compose exec -T db pg_dump -U your_spoti -Fc your_spoti > your_spoti.dump)
   docker compose down
   ```

2. Check that `your_spoti.dump` is not empty.
3. In `compose.yaml` set `postgres:19` and rename the volume `db-data` in both places (under `db.volumes` and at the bottom), e.g. to `db-data-19`. The old volume stays as a fallback.
4. Start only the database, restore, then start the app:

   ```sh
   docker compose up -d --wait db
   docker compose exec -T db pg_restore -U your_spoti -d your_spoti --no-owner --exit-on-error < your_spoti.dump
   docker compose up -d
   ```

5. When everything works, remove the old volume (`docker volume ls`, then `docker volume rm <name>`).
