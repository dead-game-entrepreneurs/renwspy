# Deployment

## First start

Requires Docker with Compose on a Linux host with a public IPv4 address.

```sh
cp .env.example .env
chmod 600 .env
# Set RENWSPY_ADVERTISE_IP (the IPv4 players reach) and POSTGRES_PASSWORD.
make secrets    # then add the settings it prints to .env
docker compose up -d --build
curl --noproxy '*' 'http://127.0.0.1:18120/healthz'
python3 tools/smoke.py 127.0.0.1
```

Then open the [ports](ports.md) in the firewall, point the games' [DNS
names](dns.md) at the server, and put the [web services](services/web.md)
behind the host's reverse proxy on port 80.

Keys and certificates go in `RENWSPY_SECRETS_DIR` (default `./secrets`,
mounted read-only at `/secrets`), readable by the container's user (UID
10001): the pre-auth signing key (`RENWSPY_PREAUTH_KEY_FILE`; without it,
tickets are signed with a key generated at each start), the web services' signing key, the [EA link](services/ealink.md) token and the [admin API](#admin-api) token.
`make secrets` makes all of them in `./secrets` (`SECRETS_DIR=` names another
directory), runs openssl in the pinned golang image so the host needs only
Docker, never overwrites a file, and prints the `.env` settings and the
`chown` to UID 10001. By hand: the pre-auth key is
`openssl genrsa -traditional -out secrets/preauth_key.pem 512` (512 bits:
Battlefield 2142 cannot carry longer tickets), and the password key
(`RENWSPY_PASSWORD_KEY_FILE`, needed by games such as Black Hawk Down:
Team Sabre to save stats) is `openssl rand -hex 32 > secrets/password_key`.
The web services' keys (`RENWSPY_WEB_AUTH_KEY_FILE`,
`RENWSPY_WEB_PEER_KEY_FILE`) are 1024-bit RSA; set them, or every restart
changes the AuthService key clients check.
Keep the password key out of database backups: together they reveal every
password.

## Admin API

The [admin API](admin-api.md) lets Revival Hub edit news. It is served on
the health listener (`127.0.0.1:18120` by default) under `/api/admin/v1`,
only to loopback clients, and never on the web services listener the
reverse proxy forwards; do not proxy it. It is off until
`RENWSPY_ADMIN_TOKEN_FILE` names a token file, which goes with the other
secrets. On the host, generate the token there and never print it:

```sh
cd ~/renwspy-service
openssl rand -hex 32 | sudo install -o 10001 -g 10001 -m 0400 /dev/stdin shared/secrets/admin_token
echo 'RENWSPY_ADMIN_TOKEN_FILE=/secrets/admin_token' >> shared/.env
bin/save-logs    # recreating the container deletes its logs (see Logs)
bin/renwspy up -d --no-build --wait game-service
```

In a checkout started as in [First start](#first-start), the token goes in
`secrets/admin_token`, the setting in `.env`, and the restart is
`docker compose up -d --no-build --wait game-service`.

`shared/secrets` is the directory `RENWSPY_SECRETS_DIR` names in
`shared/.env`, mounted at `/secrets`. Give the hub its own copy of the token
the same way (readable only by the hub's user, never through chat, logs or
the repository), and check it without echoing it:

```sh
sudo sh -c 'printf "Authorization: Bearer %s\n" "$(cat shared/secrets/admin_token)" |
  curl -s --noproxy "*" -o /dev/null -w "%{http_code}\n" -H @- \
  http://127.0.0.1:18120/api/admin/v1/capabilities'    # 200
```

(`printf` is a shell builtin and `-H @-` reads the header from standard input,
so the token never appears in a process list.)

A token shorter than 32 characters, or an unreadable file, stops the game
service at start. To rotate it, run the `install` line again (it replaces
the file as root, keeping the owner and mode), restart the game service and
update the hub's copy.

## EA account links

Rei Nation serves Battlefield 2142's FESL sign-in and asks renwspy for the
soldiers' GameSpy profiles and tickets ([ealink](services/ealink.md)). The
endpoint is on the same loopback health listener and is off until
`RENWSPY_EA_LINK_TOKEN_FILE` names a token file. Make the token once and give
Rei Nation its own copy (its `REI_NATION_BF2142_LINK_TOKEN_FILE`), never
printing it:

```sh
cd ~/renwspy-service
openssl rand -hex 32 | sudo install -o 10001 -g 10001 -m 0400 /dev/stdin shared/secrets/ea_link_token
echo 'RENWSPY_EA_LINK_TOKEN_FILE=/secrets/ea_link_token' >> shared/.env
bin/save-logs
bin/renwspy up -d --no-build --wait game-service
```

Rei Nation reaches it at `http://127.0.0.1:18120` (both stacks use host
networking). Keep `RENWSPY_PREAUTH_KEY_FILE` set so tickets survive restarts.

## Configuration

[configuration.md](configuration.md) lists every setting. Change `.env` and
run `docker compose up -d` to apply it.

## Backup and restore

Everything persistent is in PostgreSQL (the `renwspy-postgres` volume, or the
external database). Back up with:

```sh
docker compose exec -T postgres pg_dump -U renwspy -d renwspy -Fc > renwspy.dump
```

`deploy/renwspy-backup` does this daily when installed as `bin/backup` next to
`deploy/renwspy` as `bin/renwspy` (it keeps the 14 newest dumps and handles an
external database through the `pg-client` service). Restore into a stopped
game service:

```sh
docker compose stop game-service
docker compose exec -T postgres sh -c 'pg_restore --no-owner -f /tmp/r.sql && psql -1 -q -v ON_ERROR_STOP=1 -U renwspy -d renwspy -c "DROP OWNED BY CURRENT_USER" -f /tmp/r.sql' < renwspy.dump
docker compose up -d
```

Dumps contain accounts and their password hashes: keep them private.

## Upgrades

`git pull && docker compose up -d --build`. Migrations run at start under an
advisory lock; a binary refuses a database migrated by a newer one, so roll
back by restoring the pre-upgrade dump with the older release.

Battlefield 2142's FESL moved to Rei Nation in December 2026: before
upgrading past that, remove `fesl` from `RENWSPY_SERVICES` if it is listed,
or the game service refuses to start. A process that ran only `fesl` is
retired rather than upgraded: an empty `RENWSPY_SERVICES` runs every other
service, which would bind ports the main process already holds. Migration
0013 drops the FESL tables ([EA account links](services/ealink.md)).

## Automatic deployment

[`.github/workflows/deploy.yml`](../.github/workflows/deploy.yml) runs when
"Test and audit" succeeds on a push to `main`. In the `production` environment
(restricted to `main`) it streams `git archive` of that revision over SSH with a
key that may run only [`deploy/renwspy-deploy`](../deploy/renwspy-deploy), installed
root-owned as `/usr/local/sbin/renwspy-deploy`. The script:

1. accepts only `deploy <40-hex revision>`, under `shared/deployment.lock`;
2. refuses archive paths that are absolute or contain `..`, and unpacks the
   revision into `releases/<revision>`;
3. validates the Compose configuration and builds `renwspy-game-service:<revision>`;
4. starts the bundled PostgreSQL if it is stopped and takes a `pg_dump` into
   `backups/pre-deploy-<timestamp>-<revision>/renwspy.dump`, using the deployed
   release's Compose file (migrations cannot be undone by an older image);
   only a host's first deployment skips it. With an
   [external database](#using-an-external-postgresql) it dumps through
   `pg-client` instead, on every deployment. A revision that would switch
   between the bundled and an external database is refused: switch with
   `bin/renwspy` as described there;
5. saves the game service's logs with `bin/save-logs` (see [Logs](#logs)),
   tags the running image `:rollback`, makes the new one `:local`, and runs
   `docker compose up -d --no-build --wait`;
6. if the service is not healthy within 120 s, saves the failed container's
   logs and brings the previous release back up. If that also fails, or
   there is no previous image, it writes
   `shared/recovery-required` naming the dump, and refuses every deployment
   until an operator restores it and removes the file. On success it points `current` at the release and keeps
   the ten newest pre-deploy dumps.

A deploy that changes the image restarts the game service: GP, peerchat and
server-browsing connections drop and reconnect, and listed servers re-register
with their next heartbeat. Games already connected peer to peer keep playing.
After changing `deploy/renwspy-deploy`, copy it to `/usr/local/sbin/renwspy-deploy`
by hand (and `deploy/renwspy-save-logs` to `bin/save-logs`).

To restore after a failed migration, stop the game service, restore the
pre-deploy dump the failed deployment printed (not the newest daily backup,
which may postdate the migration), start it again and remove the marker:

```sh
cd ~/renwspy-service && exec 9>shared/deployment.lock && flock 9
bin/renwspy stop game-service
bin/renwspy exec -T postgres dropdb -U renwspy --if-exists renwspy < /dev/null
bin/renwspy exec -T postgres createdb -U renwspy renwspy < /dev/null
bin/renwspy exec -T postgres pg_restore -U renwspy -d renwspy --no-owner --exit-on-error \
  --single-transaction < backups/pre-deploy-<timestamp>-<revision>/renwspy.dump
bin/renwspy up -d --no-build --wait --wait-timeout 120 game-service
rm -f shared/recovery-required
```

With an external database, replace the `dropdb`, `createdb` and `pg_restore`
lines with:

```sh
bin/renwspy run --rm --no-deps -T pg-client sh -c 'pg_restore --no-owner -f /tmp/restore.sql && psql -1 -q -v ON_ERROR_STOP=1 -d "$RENWSPY_DATABASE_URL" -c "DROP OWNED BY CURRENT_USER" -f /tmp/restore.sql' \
  < backups/pre-deploy-<timestamp>-<revision>/renwspy.dump
```

with `current` and the `:local` image pointing at the release the dump belongs
to (the previous image is `renwspy-game-service:rollback`).

### Host layout

`~/renwspy-service/{releases/<revision>, current, shared/.env,
shared/compose.local.yaml, shared/logs/, bin/renwspy, bin/backup,
bin/save-logs, backups/}`:

- [`bin/renwspy`](../deploy/renwspy) runs `docker compose --project-name renwspy
  --env-file shared/.env -f current/compose.yaml -f shared/compose.local.yaml`,
  with `COMPOSE_PROFILES=postgres` when `shared/.env` does not set it.
  Use it instead of bare `docker compose`.
- [`bin/backup`](../deploy/renwspy-backup) takes a verified `pg_dump` into
  `backups/<timestamp>/renwspy.dump` and keeps the fourteen newest, from the
  bundled database or through `pg-client` from an external one. It skips its
  run while `shared/recovery-required` exists. A daily cron
  entry runs it, logging to `shared/backup.log`.
- `shared/compose.local.yaml` holds host-only Compose overrides. Production
  logs at `debug` (`RENWSPY_LOG_LEVEL=debug`), so it raises the game service's
  log rotation to 10 files of 50 MB.
- [`bin/save-logs`](../deploy/renwspy-save-logs) copies the game
  service container's logs into `shared/logs/` before it is recreated (see
  [Logs](#logs)).

To set up a new host, as the deploy user (in the `docker` group):

1. `mkdir -m 700 -p ~/renwspy-service/{releases,shared,bin,backups}`.
2. Write `shared/.env` (mode 0600, as under [Configuration](#configuration))
   and `shared/compose.local.yaml`.
3. Install `deploy/renwspy` as `bin/renwspy`, `deploy/renwspy-backup` as `bin/backup`
   and `deploy/renwspy-save-logs` as `bin/save-logs`, and a cron entry such as
   `57 3 * * * <user> ~/renwspy-service/bin/backup >> ~/renwspy-service/shared/backup.log 2>&1`
   in `/etc/cron.d/renwspy-backup`.
4. Install `deploy/renwspy-deploy` as root-owned `/usr/local/sbin/renwspy-deploy`,
   and add the deploy key to `~/.ssh/authorized_keys` as
   `restrict,command="/usr/local/sbin/renwspy-deploy" ssh-ed25519 ...`.
5. Open the firewall for the [ports](ports.md) of the enabled services (all
   sit below Linux's ephemeral range, so none needs reserving).
6. Add the `production` environment's secrets: `RENWSPY_DEPLOY_KEY` (the private
   key), `RENWSPY_KNOWN_HOSTS` (the host's pinned key), `RENWSPY_RACK_HOST` and
   `RENWSPY_RACK_USER`.

The first push to `main` after that deploys.

### Logs

The game service logs to Docker's `json-file` driver, rotated at 10 files
of 50 MB in production, and `bin/renwspy logs game-service` reads them.
Docker deletes those files with the container, and every deployment that
changes the image recreates it, so before `docker compose up` (and again
before a rollback) the deploy script runs `bin/save-logs`. It writes the
container's logs, as `docker logs` prints them (one JSON object per line),
to `shared/logs/game-service-<UTC save time>-<container ID>.jsonl.gz`. A
container that was saved before is saved again only from that save's time
on, so each file holds one stretch of logs; read a period with `zcat` or
`zgrep`:

```sh
zgrep -h '"ip":"198.51.100.7"' shared/logs/game-service-20261215*.jsonl.gz | less
```

The saved files are kept for 14 days (each run of `bin/save-logs` deletes
older ones); the running container's logs reach back to its creation or
500 MB, whichever is shorter. Anything else that recreates or removes the
container (`bin/renwspy up` after changing `shared/.env` or
`compose.local.yaml`, `down`, `rm`) also deletes its logs: run
`bin/save-logs` first. Logs contain client IPs and account names
([logging](logging.md)): `shared/logs` is mode 0700 and its files 0600;
never copy them into the repository.

## Renaming from reopenedspy

The project was called ReOpenedSpy until December 2026. A host set up under
that name has `~/reopenedspy-service`, `REOPENEDSPY_*` settings, the
`reopenedspy` database, role, Compose project and volume, the
`reopenedspy-deploy` forced command and `REOPENEDSPY_*` deploy secrets. The
renamed release reads none of them, and the old deploy script refuses it
(`compose config` stops on the missing `RENWSPY_ADVERTISE_IP`), so nothing
breaks before the host is moved. Move it once:

1. Merge the rename. Its deployment fails at the SSH step, because the
   `RENWSPY_*` secrets do not exist yet; the old release keeps running.
2. On the host, as the deploy user, from a clean clone of `main`, run
   [`deploy/renwspy-migrate`](../deploy/renwspy-migrate). It builds the image
   while the old release serves, then, with players offline for about a
   minute:
   - dumps the database to `backups/pre-rename-<timestamp>/reopenedspy.dump`,
     saves the logs and stops the old stack (`down`, keeping its volume);
   - copies the bundled volume `reopenedspy_reopenedspy-postgres` to
     `renwspy_renwspy-postgres`, leaving the old one untouched;
   - moves `~/reopenedspy-service` to `~/renwspy-service`, renames the
     `REOPENEDSPY_` keys in `shared/.env` and `shared/compose.local.yaml`, and
     paths under `~/reopenedspy-service` in their values (keeping
     `*.pre-rename` copies), installs `bin/renwspy`, `bin/backup` and
     `bin/save-logs`, and points `current` at the new revision;
   - renames the bundled database and role to `renwspy` (setting the role's
     password again from `POSTGRES_PASSWORD`) and starts the stack; on first
     start the game service renames `reopenedspy_migrations` to
     `renwspy_migrations`, keeping the schema version;
   - points the deploy key in `~/.ssh/authorized_keys` at
     `/usr/local/sbin/renwspy-deploy`.

   An external database keeps its name; only the setting's key changes.
3. As root, run the commands the script prints: install
   `deploy/renwspy-deploy` as `/usr/local/sbin/renwspy-deploy`, remove
   `reopenedspy-deploy`, and replace `/etc/cron.d/reopenedspy-backup` with
   `renwspy-backup`, which runs `~/renwspy-service/bin/backup`.
4. In the repository's `production` environment, add `RENWSPY_DEPLOY_KEY`,
   `RENWSPY_KNOWN_HOSTS`, `RENWSPY_RACK_HOST` and `RENWSPY_RACK_USER` with the
   values of the `REOPENEDSPY_*` secrets (GitHub cannot copy them; without the
   old private key, make a new key pair and replace the deploy key in
   `authorized_keys`), then delete the old four and re-run the failed
   deployment.
5. Revival Hub reads this service as `renwspy` in the
   [stats](stats-api.md) and [admin](admin-api.md) documents: update its
   service entry.

To roll back before anything new is written, stop the new stack and restore
the old layout; the old volume, image and `bin/reopenedspy` are still there:

```sh
~/renwspy-service/bin/renwspy down
mv ~/renwspy-service ~/reopenedspy-service && cd ~/reopenedspy-service
cp -p shared/.env.pre-rename shared/.env
cp -p shared/compose.local.yaml.pre-rename shared/compose.local.yaml
ln -sfn "$(cat shared/pre-rename-current)" current
bin/reopenedspy up -d --no-build --wait --wait-timeout 120
```

and restore `authorized_keys.pre-rename`. Accounts created after the move
exist only in the new volume. Once the new release has run for a while,
remove the leftovers: `docker volume rm reopenedspy_reopenedspy-postgres`,
the `reopenedspy-game-service` images, `bin/reopenedspy` and the
`*.pre-rename` files.

## Using an external PostgreSQL

1. Create a role and database for renwspy on the server:

   ```sql
   CREATE ROLE renwspy LOGIN PASSWORD '...';
   CREATE DATABASE renwspy OWNER renwspy;
   REVOKE CONNECT ON DATABASE renwspy FROM PUBLIC;
   ```

2. In `.env`, turn off the bundled database and point renwspy at the server,
   keeping the password out of the URL:

   ```sh
   COMPOSE_PROFILES=
   RENWSPY_DATABASE_URL=postgres://renwspy@127.0.0.1:55430/renwspy?sslmode=disable
   POSTGRES_PASSWORD=<the renwspy role's password>
   ```

3. To move existing data, dump the bundled database first, then restore it
   with the `pg-client` service:
   `docker compose run --rm -T pg-client sh -c 'pg_restore --no-owner -d "$RENWSPY_DATABASE_URL"' < renwspy.dump`.

## Publication boundary

The repository is public. Never commit `.env` files, credentials or keys,
database dumps, logs, packet captures, or game files. Docs, tests and
fixtures use only documentation addresses (192.0.2.0/24, 198.51.100.0/24,
203.0.113.0/24) and loopback. `python3 tools/publication_audit.py --git`
checks tracked and staged files, and CI runs it on every push. The catalog's
game secret keys are public identifiers every client ships with.
