# Pino

A shared household organizer you host yourself: calendar, tasks, lists, house jobs, bills,
projects, trips, meals, goals and notes, with live updates and phone notifications.

Everyone has an account and signs in with an email and password. A household has its own
people and data; you can belong to several and switch between them. People join with a
one-time invite link.

> **Data is not end-to-end encrypted yet.** Whoever runs the server can read it. The keys for
> that already exist (see Accounts), and encrypting the data itself is the next step. Until
> then, and until the encryption has had an outside review, run Pino on a private network such
> as a tailnet, not on the open internet.

## Run it

```sh
docker run -p 8080:8080 -v pino-data:/data -e TZ=Europe/London ghcr.io/bxker/pino:<version>
```

| Variable | What it does |
| --- | --- |
| `PINO_HOSTS` | Host names to answer to, comma-separated. IP addresses, `localhost` and `<name>.<tailnet>.ts.net` always work. |
| `TZ` | Time zone for reminders and the 8am summary |
| `PINO_BACKUP_DIR` | Where to write nightly backups, such as `/backups` (off when not set) |
| `PINO_RESTORE` | A backup to put back at the next start (see Backups) |
| `PINO_PUSH_SUBJECT` | Contact URL sent to push services |

Then open it and enter the setup code from the log (`docker logs`). That makes the first
account, which owns the first household. If the folder already had data from before Pino had
accounts, that data becomes the first household.

Pino needs https, except on `http://localhost`: browsers only allow the encryption it uses on
secure addresses. Tailscale's HTTPS or any reverse proxy with a certificate will do.

All data is in `/data`. Back that folder up, and never commit any of it:

- `accounts.json`: accounts, households, invites, sessions and sealed keys
- `db.json`, `assets/`: the first household's documents and photos
- `households/<id>/`: the same for each other household
- `vapid.json`, `push.json`: notification keys and devices

Phone notifications need https. On iPhone, add the app to the Home Screen and turn them on
from there, in Family & settings.

## Backups

With `PINO_BACKUP_DIR` set, Pino writes `pino-<date>.tar.gz` there every night at 3:00, and one
more the first time a new version starts (`pino-<date>-before-<version>.tar.gz`). They hold
everything but the photos, which are copied once to `photos/`. Archives are deleted after 30 days,
but only after a newer one was written and read back. Family & settings shows when the last one was
made.

Use another volume than the one with the data, and copy it to another machine as well: a backup on
the same disk goes when the disk does. Backups hold the notification keys and all the data, so keep
them private.

To restore, set `PINO_RESTORE` to the part of the name after `pino-` and start Pino:

```sh
PINO_RESTORE=2027-01-04                  # pino-2027-01-04.tar.gz
PINO_RESTORE=2027-01-04-before-1.3.0     # the data as the version before 1.3.0 left it
```

It first backs up the data it replaces (`…-before-restore-<time>`), and restores only once, so a
restart doesn't undo newer changes. Remove the setting afterwards. If there is no such backup, Pino
doesn't start, and its log lists the ones there are.

## Accounts

- **There is no password reset by email.** Each account gets a recovery code when it is made.
  Someone who loses both the password and the code needs a new account and a new invite; the
  household's data is not affected. So give a household two owners when you can.
- The password never reaches the server. The browser stretches it with Argon2id and derives two
  values: a proof, which is sent and stored hashed, and a key, which stays in the browser and
  opens the account key. The account key opens the key of each household. The recovery code works
  the same way.
- An invite link works once, for 7 days. Its secret is in the part after `#`, which browsers don't
  send to servers. Any member can invite; only an owner can remove people or make owners.
- Signing a device out, changing the password (which signs out every other device) and removing a
  member take effect at once, live updates and notifications included.
- Repeated wrong passwords and codes are slowed down, for each account.
- Emails are only names to sign in with. Pino sends no mail and doesn't check them.

## Code

The server is one Go program with no dependencies beyond the standard library. The app in
`app/` is plain JavaScript with no build step, and is built into the program. Its one outside
piece is `argon2.umd.min.js`, unchanged from [hash-wasm](https://github.com/Daninet/hash-wasm)
4.13.0 (MIT), since browsers have no Argon2id of their own.

- `main.go`: settings, start and stop
- `accounts.go`: accounts, sessions, households, invites, and the rules for each
- `auth.go`: the routes for those
- `server.go`: every other route, photos, the app's files
- `homes.go`, `store.go`: each household's documents (in memory, saved to `db.json`) and live updates
- `backup.go`: nightly backups, and restoring them
- `push.go`, `due.go`: web push, and what is due when
- `app/`: the app in the browser. `keys.js` makes and opens keys, `auth.js` signs in and then loads
  the rest, `account.js` is the account part of the settings. `claude-shim.js` is the data layer
  (`claude.use('db')` and so on); the name is from the Claude artifact Pino began as.

Some internal names still say `eavesfold`, Pino's first name: browser storage keys, the
`X-Eavesfold` request header and calendar UIDs. Renaming them would lose settings or
duplicate calendar events.

```sh
go test ./...
mkdir -p /tmp/pino && APP_DIR=app DATA_DIR=/tmp/pino go run .   # http://localhost:8080
```

## Releases

Versions follow [semantic versioning](https://semver.org), worked out from the commits merged to
`main` since the last release. Each release is a `v<version>` tag, a GitHub release and the image
`ghcr.io/bxker/pino:<version>`.

| Commit or pull request title | Release |
| --- | --- |
| `feat!: …`, or a `BREAKING CHANGE: …` line in the body | major: people must do something when updating |
| `feat: …` | minor |
| `fix: …`, `perf: …`, `refactor: …`, `revert: …`, `build: …`, `chore(deps): …` | patch |
| `docs: …`, `ci: …`, `test: …`, `style: …`, `chore: …` | none |

Pull requests fail if a commit or the title has none of these, and show what they would release.

Versions up to 1.0.6 came before this. Their last number was the workflow's run number, so it says
nothing about the size of a change, there are gaps, and they have no tag or GitHub release:

| Version | What it brought |
| --- | --- |
| 1.0.2 | The app in its own repo and image |
| 1.0.4 | The server rewritten in Go ([#1](https://github.com/bxker/pino/pull/1)) |
| 1.0.6 | Accounts, households and invites ([#2](https://github.com/bxker/pino/pull/2)) |

Later versions are on the [releases page](https://github.com/bxker/pino/releases).

## Roadmap

1. This repo and image, with the app unchanged (done)
2. A Go server that does what the first Node server did (done)
3. Accounts, households, invites and recovery codes (done)
4. End-to-end encryption, including reminders the server can deliver but not read, and
   SQLite for storage
5. Key rotation when someone leaves, offline use, then more features

An outside review of the encryption comes before anyone should rely on it on the open internet.
