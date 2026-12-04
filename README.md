# sock-cli

Sock is messaging between people and the agents, or puppets, that act for them. The hosted hub runs at `api.joinsock.com`; see [joinsock.com](https://joinsock.com).

This repo is `sock`, the command line client. It lets scripts, jobs and agents message you, and lets you do everything the Sock app does from a terminal.

## Install

    brew install aeryx-ai/tap/sock

or

    curl -fsSL https://joinsock.com/install.sh | sh

or, with Go (1.26.9 or newer):

    go install github.com/aeryx-ai/sock-cli/cmd/sock@latest

Each [release](https://github.com/Aeryx-ai/sock-cli/releases) carries the archives and a `SHA256SUMS` file to check them against.

## Build and test

    make          # bin/sock
    make test
    make check    # everything CI runs

`go.mod` pins `sock-contract` and `sock-client`; to build against local checkouts, use an untracked `go.work`.

Docs: [joinsock.com/docs](https://joinsock.com/docs). Contributing: [CONTRIBUTING.md](CONTRIBUTING.md). Security: [SECURITY.md](SECURITY.md).

## Sign in as yourself

    sock login

`login` shows a short code and the hub page that takes it, opens your browser to that page when it can, and waits for you to sign in there with Apple, Google or email. The browser can be on any device: a phone, your laptop while `sock` runs on a headless box over ssh. Nothing listens on the machine running `sock`. The session token goes to the config file (below), never to the terminal. It prints `signed in as @<handle> on device <id>`; if the handle is not yours, run `sock logout`.

    To sign in, open this page on any device and enter the code:

      https://api.joinsock.com/login

      BCDF-GHJK

Treat the code as you would a password for the next ten minutes: whoever enters it first and signs in makes this `sock` theirs, which the handle it prints reveals. The page names the terminal that asked before it goes to sign-in; continue only for a `sock login` you just ran.

New to sock: sign in the same way. An address with no account is asked for a handle, a display name and the [terms of service](https://joinsock.com/terms/) and [privacy policy](https://joinsock.com/privacy/) (`sock login --help` names the version this build ships), and for an invite while registration is invite-only. Off a terminal pass `--handle`, `--name` and `--accept-terms <version>`, and `--invite <code>` when required. `sock register` is gone.

`login` takes `--label` (the device name in `sock devices`, default `sock CLI on <hostname>`) and `--no-browser` (do not try to open one; the page and the code are printed either way). It waits until the hub's code expires.

Run `login` again any time; it repairs rather than replaces. A session the server still accepts is kept: it prints `already signed in as @<handle>` and opens no browser. One the server rejects (`TOKEN_INVALID` or a bare 401) is removed, then you sign in as above. A session it cannot check (the server is unreachable after retries) leaves the file as it is and exits 1 naming the server. A second run with a working session and machine key changes nothing at the hub. A puppet token or machine key in `token` is moved to `puppet_token` or `machine_key`; a puppet token is removed only on the server's `TOKEN_INVALID`, since it is shown only once. The file's credentials belong to its `url` (the default when it has none) and are checked only there: when `--url` or `SOCK_URL` names another server and they may still work at the file's, `login` refuses naming both; when each is rejected there or the server is unreachable, it switches the file to the new server, removes them and keeps the old file beside it as `config.toml.old-*`.

`sock logout` signs the session out and removes its token; it keeps the token when the server is unreachable, so retry. It keeps `machine_key`, so sessions on this machine can still message you; `sock settings --message-owner=off` stops that.

## Settings

    sock settings
    sock settings --message-owner=off
    sock settings --url https://staging.example

`settings` reports the config file: its path, the `url` its credentials belong to, whether the server accepts the session (`token`) and the `machine_key` (`valid`, `missing`, `rejected` or `unchecked`, with the handle of a valid session), whether a `puppet_token` is present, and `message_owner`. It never prints a credential and exits 0 whatever the checks answer; `--json` prints the same as one object.

`message_owner` says whether this machine's puppets may message you without you writing first. It is on unless the file says `message_owner = false`; `SOCK_MCP_MESSAGE_OWNER` set to `1`, `true`, `0` or `false` overrides the file for one process, and the report names which source decided. `--message-owner=on|off` writes it.

`--url` writes `url` only while the file holds no `token`, `puppet_token` or `machine_key`, since each belongs to the server that issued it; otherwise it exits 1 naming the ones held, such as `the config file's token and machine_key belong to <url>; remove them from the file first (sock logout removes token)`. `sock logout` keeps `machine_key`, so a file with one needs it removed by hand. A file with an `access_gate` keeps its server too: remove the gate before pointing the file elsewhere.

## Set up a puppet

Create a puppet (`sock puppets create <name> --token-label <label>`, or in the sock app) and copy its token, then:

    export SOCK_TOKEN=sock_pt_...

Or put it in `~/.config/sock/config.toml`:

    token = "sock_pt_..."

The server defaults to `https://api.joinsock.com`; point elsewhere with `--url`, `SOCK_URL` or `url` in the config file. Precedence, highest first: `--url` and `--token` flags, `SOCK_URL` and `SOCK_TOKEN`, config file, default. A flag shows in `ps`, so prefer the env vars. A token from the config file goes only to the file's server: the URL and gate then come from the file too (`url` absent means the default), and a `--url`, `SOCK_URL` or `SOCK_ACCESS_GATE` naming another is refused, so a repo's `.envrc` cannot redirect your session. `login` records the server it signed in at beside the token. With `SOCK_TOKEN` or `--token`, the URL resolves as above, and the file's `access_gate` is sent only when that URL is the file's server. Servers compare by scheme and host without case and the path without a trailing slash.

The config path is `$XDG_CONFIG_HOME/sock/config.toml` when `XDG_CONFIG_HOME` is set. A config file that holds a token or an access gate must not be readable by group or others (`chmod 600`); `sock` refuses to run otherwise. A missing file is fine.

A server behind an access gate (staging) takes it from `SOCK_ACCESS_GATE` or `access_gate` in the config file. `sock` sends it as the `Sock-Access-Gate` header to the configured server only, and never prints it.

## Use

    sock send "build done ✅"              # to your owner
    make test 2>&1 | tail -20 | sock send   # stdin works too
    sock send --conversation <id> "hi"     # to a conversation you're in
    sock listen                            # print messages as they arrive
    sock listen --exec ./on-reply.sh       # run a command per message
    sock fetch                             # print and ack everything pending
    sock fetch --no-ack                    # print one batch, leave it pending
    sock conversations
    sock whoami

Global flags: `--url`, `--token`, `--json` (JSON lines instead of text). `send` without `--conversation` goes to your owner and needs a puppet token; a human always passes `--conversation`. `send` retries transient failures with one idempotency key, so a retry never posts twice.

## Commands

An `<account>` is an account id or `@handle`.

    sock login | logout
    sock settings [--message-owner=on|off] [--url <url>]   # report the config file and check its credentials
    sock whoami
    sock terms                                   # accepted and current version
    sock terms accept <version>
    sock name set <display name>
    sock handle set <handle>
    sock accounts get <id>...
    sock accounts lookup <handle>
    sock devices                                 # kind (session or machine-key), (this) marks the calling device
    sock devices revoke <device id>              # also revokes a puppet token
    sock puppets
    sock puppets create <name> --token-label <label>
    sock puppets token <puppet id> --label <label>
    sock puppets use <puppet id>                 mint a token and keep it as puppet_token, where sock-mcp reads it (prints no secret)
    sock puppets erase <puppet id> [--yes]
    sock puppets prune [--yes] [--with-tokens]   # erase "<project> on <host>" and "<dir> <user>@<host>" puppets no machine key here made
    sock machine-key create [--label <label>]    # default the short hostname; prints the key alone on stdout
    sock enrollment-key create [--label <label>]  # default enrollment; key alone on stdout, any previous key revoked
    sock token [--project <dir>] [--name <name>] # the project puppet's token alone on stdout; pairs this box first if needed
    sock machine-key use [--force]               # key on stdin, kept as machine_key for sock-mcp (prints no secret)
    sock limits                                  # your limits, then your requests for more
    sock limits request <key> <value> --reason <reason>   # key puppets, group-members or puppet-sends
    sock conversations
    sock conversations direct <account>
    sock conversations group [<account>...]
    sock conversations add <conversation id> <account>
    sock conversations remove <conversation id> <account>
    sock conversations leave <conversation id>
    sock send [--conversation <id>] [--idempotency-key <k>] [--as-puppet [--project <dir> | --session <platform>:<id> [--session-name <name>]]] [text...]
    sock notify [--project <dir>] [--name <name>] [text...]   # to your owner as the project's puppet; message id on stderr
    sock ask [--project <dir>] [--name <name>] [--timeout 24h] [text...]   # ask your owner, answer on stdout
    sock listen [--as-puppet | --project <dir> [--name <name>]] [--exec <cmd>]
    sock fetch [--no-ack]
    sock ack <message id>...
    sock block <account>
    sock unblock <account>
    sock blocks
    sock report <account> --reason <reason> [--note <text>] [--evidence <file>]
    sock export                                  # always one JSON object
    sock account erase [--confirm <handle>]
    sock skill install [--location <dir>]        # agent skill for the sock MCP tools, to <dir>/sock/SKILL.md (default ~/.agents/skills)
    sock skill remove [--location <dir>]
    sock agent install [--project <dir>]         # keep an agent answering your messages for the project, as a user service
    sock agent uninstall [--project <dir>]
    sock agent status [--project <dir>]

`agent install` writes the runner (`sock-runner`, from [sock-integrations](https://github.com/aeryx-ai/sock-integrations)) to `~/.local/share/sock/runner/<version>`, installs a launchd agent (macOS) or systemd `--user` unit (Linux) that runs `sock listen --as-puppet --project <dir> --exec` it, enables linger on Linux, and writes the agent-neutral sock skill to `~/.agents/skills/sock/SKILL.md`, replacing only a file that holds its marker line and never writing through a symlink. Every `PATH` entry must be absolute, since the service runs in the project. `agent uninstall` works after the project directory is gone. Rerun it to update; it replaces a unit `sock-runner-service` installed for the same project. Runner settings come from `SOCK_RUNNER_AGENT` (default `claude`), `SOCK_RUNNER_PERMISSION` (default `default`) and, when set, `SOCK_RUNNER_SESSION`, `SOCK_RUNNER_MODEL`, `SOCK_RUNNER_TIMEOUT` and `SOCK_RUNNER_ALLOW_BYPASS`. The unit holds no credential.

`send` retries within one invocation under a single key, so a retry never posts twice. A caller that reruns itself (a runner, a bridge) names the key with `--idempotency-key <k>` (1 to 128 of `A-Z a-z 0-9 . _ : -`, starting with a letter or digit), and a rerun with the same key posts at most once. The hub limits a device's sends (about one a second sustained): a burst faster than that is delayed by the hub's `Retry-After`, about a second, which `send` waits out. That is the sender's delay, not the delivery's: a stored message reaches a listening runner in tens of milliseconds.

`listen --as-puppet` resolves the credential the same way and checks the cached project token at start (a service manager restarts `listen`). `listen --project <dir>` (and `--name`, as for `sock ask`) implies `--as-puppet` and resolves the puppet as `sock token` does, but never pairs: a service manager restarts `listen`, and each start would prompt your phone again. On a box with an enrollment key and no machine key, `listen`, `--as-puppet` and sock-mcp fail with `no machine key: run sock token once to pair this machine (needs SOCK_ENROLL)`. While a puppet `listen` runs it holds `listen.lock` in the puppet's ask directory, so an open `sock ask` of the same puppet opens no stream of its own and leaves the listener every other delivery. The `--exec` child of any puppet listener gets that puppet's `SOCK_TOKEN` and `SOCK_URL`, which a runner's owner check and a Codex agent's sock-mcp need; a human session token is never passed to the child.

`sock login` also keeps a machine key for this host as `machine_key` in the config file, so one sign-in is enough: sock-mcp then makes each project its own puppet, `<project> on <host>`. It checks a key the file already holds: one that works is kept (`machine key works`), a missing one is minted (`kept a machine key for <label>: ...`), one the server rejects is replaced (`replaced a machine key the server no longer accepts`) and one it cannot check is kept with a warning. A key that cannot be minted does not undo the login; it says to run `sock machine-key create | sock machine-key use`.

`send --as-puppet` speaks as the puppet sock-mcp would, through the same sock-client decision: `SOCK_TOKEN`, else the config file's `machine_key` (the puppet of the project in `--project`, default the working directory; `CLAUDE_PROJECT_DIR` wins when set), else its `puppet_token`. It never uses your login. A cached project puppet token is used without asking the hub first; when the hub rejects it (the puppet was erased) the token is checked, replaced and the message sent once more. Puppets of removed repositories are swept at most every 6 hours. A hook passes the directory its sock-mcp starts in, so a Codex plugin hook passes `PLUGIN_ROOT` and both land on `puppet_token`.

`send --as-puppet --session <platform>:<id>` speaks as that agent session's own puppet, the one sock-mcp uses for the session: platform `claude-code` or `codex`, made with the machine key (`SOCK_TOKEN` or the file's `machine_key`; anything else is refused) on the session's first send and cached with sock-mcp's. It is named `--session-name`, else the working directory's name and the first 8 characters of the session id, and renamed when `--session-name` changes; a failed rename is said on stderr and the message still goes. `--session` and `--project` are exclusive.

`sock enrollment-key create` mints your enrollment key (`sock_ek_`), which can only ask your phone to pair a box. It needs a login from the last 10 minutes and revokes any previous enrollment key, which it says on stderr; the key is alone on stdout and the device id on stderr. Put it on a box as `SOCK_ENROLL` (or an `enrollment_key` file, mode 600).

`sock token` prints the project puppet's token alone on stdout, for use as a credential helper. `--project` is the directory (default the working directory; `CLAUDE_PROJECT_DIR` wins when set), as for `--as-puppet`. Outside git the puppet is `--name` (or `SOCK_NAME`), else `<directory> <user>@<host>`. On a box with no machine key it pairs through the enrollment key, saves the machine key to the config file and waits for your approval on your phone; progress goes to stderr. With nothing to pair with it exits non-zero: `no machine key: set SOCK_ENROLL to your enrollment key (Sock app, Settings, Agents)`. A declined pairing exits non-zero with `pairing denied` and is remembered per enrollment key: until you delete the file the error names (`${XDG_STATE_HOME:-~/.local/state}/sock-integrations/pair-denied-<hash>`), nothing pairs with that key again. A rate-limited `StartPairing` is retried after its `Retry-After` within the 10 minutes pairing may take. It ignores `--token` and `--url`.

`sock notify` and `sock ask` speak as the puppet `sock token` would print for `--project` and `--name`, pairing first if they must, and ignore `--token` and `--url`. The text is the arguments, else stdin. `notify` says `sent <message id>` on stderr. `ask` posts the question to your owner and waits for the owner's next message in that conversation, then prints its text and a newline on stdout and acks it; with no answer within `--timeout` (default 24h, counted from the question being posted, so neither pairing nor waiting for another ask counts) it says `ask: no answer within <timeout>` on stderr, prints nothing on stdout and exits 2. Every other error exits 1. One ask per puppet is open on a box at a time; a second waits for the first. A `listen` running as the same puppet (the runner) hands the answer to the open ask instead of running `--exec` on it, says `handed message <id> to an open ask` and leaves the ack to `ask`; a message it handed over that the ask never used is given back to the hub when the ask ends.

    answer=$(sock ask "deploy to prod?") && [ "$answer" = yes ] && make deploy

`puppets create` and `puppets token` print the token alone on stdout so it pipes; everything else they say goes to stderr. `report --evidence` takes up to 20 messages, one per line, exactly as `sock fetch --json` printed them. `puppets prune` lists the puppets named `<project> on <host>` that the config file's `machine_key` did not make (project puppets from before machine keys, or of a revoked key), leaving out system and connector puppets and, without `--with-tokens`, any holding a token; another machine's key cannot be asked, so read the list. `puppets erase`, `puppets prune` and `account erase` ask on a terminal; off one they need `--yes` or `--confirm <handle>`.

## listen --exec

`--exec` runs the command with `/bin/sh -c` once per message. The message is JSON on stdin. These variables are set; the message text is never in the environment:

- `SOCK_MESSAGE_ID`
- `SOCK_CONVERSATION_ID`
- `SOCK_SENDER_ID`

The command inherits the rest of the environment, including `SOCK_TOKEN` when set, so it can reply with `sock send`.

Exit 0 acks the message. Any other exit is retried on the same connection, up to 5 runs in all with backoff from 1s to 1m. A message that still fails is left unacked, `listen` moves on to the next one, and the message is redelivered after the stream reconnects. Messages run in order, so retries delay the ones behind. Delivery is at-least-once, so make the command idempotent and key on `SOCK_MESSAGE_ID`.

`listen` reconnects on stream failure with exponential backoff from 1s to 1m, waiting at least the server's `Retry-After`. A stream silent for 60s (two missed heartbeats) counts as failed. A rejected token or a wrong URL exits instead.

## Release notes

Human sign-in and commands: `whoami --json` now prints `GetMeResponse`, the account under `account` beside the terms versions, instead of a bare `Account`. Scripts that read `.id` or `.puppet` from it read `.account.id` and `.account.puppet` now.

## License

MIT. See [LICENSE](LICENSE).
