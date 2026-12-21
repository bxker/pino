# Pino

A shared household organizer you host yourself: calendar, tasks, lists, house jobs, bills,
projects, trips, meals, goals and notes, with live updates and phone notifications.

> **There is no login yet.** Anyone who can open the address can read and change everything.
> Run it only on a private network, such as a tailnet. Accounts and end-to-end encryption
> are planned (see Roadmap).

## Run it

```sh
docker run -p 8080:8080 -v pino-data:/data -e TZ=Europe/London ghcr.io/bxker/pino:<version>
```

| Variable | What it does |
| --- | --- |
| `PINO_HOSTS` | Host names to answer to, comma-separated. IP addresses, `localhost` and `<name>.<tailnet>.ts.net` always work. |
| `TZ` | Time zone for reminders and the 8am summary |
| `PINO_IMPORT` | `1` turns on `POST /api/db/import` (off by default) |
| `PINO_PUSH_SUBJECT` | Contact URL sent to push services |

All data is in `/data`: `db.json`, uploaded photos in `assets/`, and the notification keys
(`vapid.json`, `push.json`). Back that folder up, and never commit any of it.

Phone notifications need https. On iPhone, add the app to the Home Screen and turn them on
from there, in Family & settings.

## Code

Everything is in `app/`, with no dependencies and no build step.

- `index.html`, `app.css`, `core.js`, `editor.js`, `views1.js`, `views2.js`, `sheets.js`,
  `actions.js`: the app in the browser
- `claude-shim.js`: the app's data layer (`claude.use('db')` and so on). The name is from
  the Claude artifact Pino began as.
- `server.js`: static files, a JSON document store, live updates over SSE, photo uploads
- `push.js`, `push-client.js`, `sw.js`: web push and the reminder schedule

Some internal names still say `eavesfold`, Pino's first name: browser storage keys, the
`X-Eavesfold` request header and calendar UIDs. Renaming them would lose settings or
duplicate calendar events.

```sh
cd app && node --test
APP_DIR=$PWD DATA_DIR=/tmp/pino PORT=8080 node server.js
```

## Releases

Each push to `main` that passes the tests publishes `ghcr.io/bxker/pino:1.0.<run number>`.

## Roadmap

1. This repo and image, with the app unchanged
2. A Go server that does what `server.js` does, with SQLite
3. One design for sign-in and encryption, written down before any code
4. Accounts: passphrase, recovery code, invites
5. End-to-end encryption, including reminders the server can deliver but not read
6. Lost-device removal, key rotation, offline use, then more features

An outside review of the encryption comes before anyone should rely on it on the open internet.
