# Database backups

`pocket-backup.sh` writes one `pg_dump` custom-format file per night to
`/var/backups/pocket/pocket-<UTC timestamp>.dump`, checks that `pg_restore`
can read it, and deletes dumps older than `RETENTION_DAYS` (default 14). The
newest dump is never deleted.

Copy the dumps off the server too (rsync, restic, object storage). A backup
on the same disk as the database doesn't survive losing that disk.

## Install (on the VM, once)

```sh
sudo install -m 0755 ops/backup/pocket-backup.sh /usr/local/bin/pocket-backup
sudo install -m 0644 ops/backup/pocket-backup.service ops/backup/pocket-backup.timer /etc/systemd/system/
sudo install -d -m 0700 -o postgres -g postgres /var/backups/pocket

sudo install -d -m 0750 /etc/pocket
sudo tee /etc/pocket/backup.env >/dev/null <<'EOF'
DATABASE_URL=postgres://pocket:<password>@localhost:5432/pocket?sslmode=disable
BACKUP_DIR=/var/backups/pocket
RETENTION_DAYS=14
EOF
sudo chmod 0600 /etc/pocket/backup.env

sudo systemctl daemon-reload
sudo systemctl enable --now pocket-backup.timer
sudo systemctl start pocket-backup.service   # take the first backup now
```

Check it:

```sh
systemctl list-timers pocket-backup.timer
journalctl -u pocket-backup.service -n 20
ls -lh /var/backups/pocket
```

`pg_dump` must be the same major version as the server or newer.

## Restore

Restoring replaces the database's contents. Take a fresh dump first if the
current data might still be needed.

1. Stop the app so nothing writes during the restore:
   ```sh
   sudo systemctl stop pocket
   ```
2. Pick a dump:
   ```sh
   ls -lt /var/backups/pocket | head
   ```
3. Restore it over the live database. `--clean --if-exists` drops each object
   before recreating it, and `--single-transaction` means a failure leaves the
   database as it was:
   ```sh
   sudo -u postgres pg_restore --clean --if-exists --no-owner --no-privileges \
     --single-transaction --exit-on-error \
     -d "postgres://pocket:<password>@localhost:5432/pocket?sslmode=disable" \
     /var/backups/pocket/pocket-<timestamp>.dump
   ```
4. Start the app and check it:
   ```sh
   sudo systemctl start pocket
   curl -sf localhost:8011/api/v1/healthz
   ```
   On start the server applies any migrations newer than the dump.

To try a dump without touching production, restore it into a scratch database
instead (`createdb pocket_restore_check`, then the same `pg_restore` with that
name in the URL), look around, and drop it.
