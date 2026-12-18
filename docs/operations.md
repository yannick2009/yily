# Operations Guide: Backup, Restore and Upgrade

This guide covers how to back up a Yily instance, restore it, and upgrade it
without losing data. It applies to both deployment models described in the
[README](../README.md): the **Docker** image and the standalone **server
binary**.

> Every command in this guide was verified against a live instance (setup,
> write a secret, backup, restore, reveal), so the procedure below is known to
> work, not just written down.

## Running the server binary

Run the binary from the directory that contains `yily`, `dist/`, `instance/`
and `yily.env`. Load the environment file first so `YILY_MASTER_KEY` is
exported, then start the server:

```bash
set -a
. ./yily.env
set +a
./yily
```

The server listens on `http://localhost:52015`. Stop it with `Ctrl+C` (or send
`SIGTERM` to the process). For a long-running service, keep the process alive
with your process manager of choice, using the extracted directory as its
working directory.

## 1. What must be backed up

Yily stores all of its state in a single SQLite database. That database, and
nothing else, is what a backup captures. Secret values are encrypted at rest,
but the ciphertext is stored *in* the database, so the backup is complete on
its own.

The database lives in the `instance/` directory:

| Where (server binary) | Where (Docker) |
| :--- | :--- |
| `instance/` under the working directory (`database.db` + its `-wal`/`-shm` files) | the `yily-data` volume, mounted at `/data/instance` |

The `YILY_MASTER_KEY` is **not** part of the backup: it is a prerequisite the
operator already holds, and restoring reuses the same key. The
`YILY_SETUP_TOKEN` is consumed at first-run setup and is not needed for a
restore either: a restored database already contains the Super Admin.

## 2. The WAL caveat (read this first)

The database runs in SQLite **WAL** mode. Committed data lives in
`database.db-wal` and is only folded back into `database.db` when SQLite runs a
checkpoint.

Yily's server **does not checkpoint on shutdown**: the SQLite connection is
never closed before the process exits. After a clean `SIGTERM` stop you will
typically see a small `database.db` and a large `database.db-wal`; all of the
real data is still in the WAL file.

Consequences:

- **Never** back up `database.db` alone. Even after stopping the server, a copy
  of only `database.db` is incomplete and will lose data.
- Copy the **whole `instance/` directory** (including `-wal` and `-shm`), or
- Use `sqlite3`'s backup API (`.backup`) to produce a single, consistent file.

## 3. Backup

### 3.1 Offline backup (recommended: simple and always safe)

Stop the server, then copy the entire `instance/` directory. Permissions
(`instance/` = `0700`, `database.db` = `0600`) are preserved by `cp -a`.

**Server binary** (run from the directory that contains `instance/`):

```bash
# stop the server (Ctrl+C in its terminal, or send SIGTERM to the process)
cp -a instance/ "backups/instance-$(date +%F)"
```

**Docker with a named volume** (the README's `yily-data` volume). The image
ships no shell and no `sqlite3`, so copy the volume out with a throwaway
`alpine` container:

```bash
docker compose stop yily        # or: docker stop yily
ts="$(date +%F)"; mkdir -p backups
docker run --rm \
  -v yily-data:/data \
  -v "$PWD/backups":/backup \
  alpine sh -c "cp -a /data/instance /backup/instance-$ts"
```

**Docker with a bind mount** (if you mount `./data:/data` instead of a named volume):

```bash
docker compose stop yily
cp -a data/instance/ "backups/instance-$(date +%F)"
```

### 3.2 Online backup (no downtime) with `sqlite3 .backup`

If `sqlite3` is available on the host, you can take a consistent snapshot while
the server keeps running:

```bash
sqlite3 instance/database.db ".backup 'backups/database-$(date +%F).db'"
chmod 600 "backups/database-$(date +%F).db"
```

The `.backup` command uses SQLite's backup API, which is safe against concurrent
writes, and produces a single self-contained file (no separate `-wal` to track).
`VACUUM INTO '…'` is an equivalent one-liner if you prefer it.

> The Docker image does **not** contain `sqlite3` (nor a shell), so this online
> method only applies to the server-binary deployment, or to a bind-mounted
> `instance/` that you reach from a host that has `sqlite3`. For Docker, prefer
> the offline method above.

## 4. Restore

Restore is "same directory layout, same `YILY_MASTER_KEY`, same ownership".
The server must run with the **exact** master key that was in use when the data
was written; a different key will not be detected at startup: it fails only
when a secret is revealed (see [4.3](#43-verify-the-restore)).

### 4.1 Server binary

```bash
# stop the server
rm -rf instance
cp -a "backups/instance-2026-12-12" instance
chmod 700 instance
chmod 600 instance/database.db
# fix ownership if you restored as another user:
# chown -R yily:yily instance

# start the server again with the SAME YILY_MASTER_KEY
set -a
. ./yily.env
set +a
./yily
```

If you backed up with `sqlite3 .backup` (a single file), restore it directly:

```bash
mkdir -p instance && chmod 700 instance
cp "backups/database-2026-12-12.db" instance/database.db
chmod 600 instance/database.db
```

### 4.2 Docker

**Named volume:**

```bash
docker compose stop yily
docker run --rm \
  -v yily-data:/data \
  -v "$PWD/backups":/backup \
  alpine sh -c 'rm -rf /data/instance && cp -a /backup/instance-2026-12-12 /data/instance && chmod 700 /data/instance && chmod 600 /data/instance/database.db'
docker compose start yily
```

**Bind mount:**

```bash
docker compose stop yily
rm -rf data/instance
cp -a backups/instance-2026-12-12 data/instance
chmod 700 data/instance && chmod 600 data/instance/database.db
docker compose start yily
```

### 4.3 Verify the restore

**Logging in is not enough.** Passwords are hashed with Argon2id, so a login
succeeds even with a **wrong** master key. The real test of the key is
**revealing a secret**: only the correct key decrypts it back to the original
plaintext, while a wrong key makes the server return
`500 failed to decrypt secret value`.

Open the web UI, log in (with your TOTP code if two-factor authentication is
enabled), and reveal a secret whose value you remember. It must show the exact
original plaintext. If it errors with `failed to decrypt secret value`, the
master key you restored with does not match the data.

## 5. Upgrade

An upgrade replaces the code, **never** the data. Keep `instance/` and your
environment file (`yily.env`) untouched; only swap the binary/`dist` (binary
deployment) or the image tag (Docker).

### 5.1 Server binary

Set the version you are upgrading to, then run these commands from the
directory that contains `yily`, `dist/`, `instance/` and `yily.env`:

```bash
VERSION=1.0.0-rc.1   # the version, without the leading `v`

# stop the server (Ctrl+C in its terminal, or send SIGTERM to the process)

# extract the new release elsewhere and copy the new files over the old ones
curl -fsSLO "https://github.com/yannick2009/yily/releases/download/v${VERSION}/yily_${VERSION}_linux_amd64.tar.gz"
curl -fsSLO "https://github.com/yannick2009/yily/releases/download/v${VERSION}/checksums.txt"
sha256sum -c checksums.txt --ignore-missing

tar -xzf "yily_${VERSION}_linux_amd64.tar.gz"
chmod -R u+w "yily_${VERSION}_linux_amd64/dist"   # older archives ship a read-only dist/

cp "yily_${VERSION}_linux_amd64/yily" .
cp -r "yily_${VERSION}_linux_amd64/dist/" dist/

# instance/ and yily.env are left in place — start the server again
set -a
. ./yily.env
set +a
./yily
```

### 5.2 Docker

Pin the image tag (never run `latest`: it moves only on stable releases and
makes rollback impossible). In `docker-compose.yml`, bump the tag and pull:

```yaml
services:
  yily:
    image: ghcr.io/yannick2009/yily:1.0.0-beta.2   # ← bump this
```

```bash
docker compose pull yily
docker compose up -d yily
```

### 5.3 Rollback

Because the data never moves, rollback is just "point back at the previous
version" and start:

```bash
# server binary: restore the previous yily + dist/, then start it with:
# set -a; . ./yily.env; set +a; ./yily

# Docker: put the previous tag back in docker-compose.yml
docker compose up -d yily
```

> **Always back up before upgrading.** A rollback does not undo what the newer
> version already wrote to the database. Yily's schema migrations are additive
> (`AutoMigrate` adds tables and columns and never drops them), so a downgraded
> server normally just ignores the extra schema and keeps working. That is not a
> guarantee: if the newer version wrote data the older one cannot read (for
> example a newer encryption envelope, which older releases reject instead of
> mis-decrypting), the old binary fails to reveal those secrets. The only
> guaranteed rollback is to restore the pre-upgrade backup from section 3.

## 6. Release checklist

Before cutting a release, run the restore procedure once against a copy of a
real instance (not the production one):

- Take an offline backup (`cp -a instance/`) and a `sqlite3 .backup`.
- Restore each into a fresh directory with `chmod 700`/`chmod 600`.
- Start the server with the same `YILY_MASTER_KEY`.
- Log in **and reveal a secret**, then confirm the plaintext matches.
- Confirm a wrong master key fails the reveal (`500 failed to decrypt secret value`).
