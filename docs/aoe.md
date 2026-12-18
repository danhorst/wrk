# Agent of Empires

[Agent of Empires](https://github.com/agent-of-empires/agent-of-empires) (`aoe`) is a TUI and web dashboard for AI coding agents, also built on tmux.
`wrk` uses plain tmux sessions unless `WRK_BACKEND` is `aoe` or `auto`. The `auto` setting uses `aoe` when it is installed and falls back to plain tmux otherwise.
Under `aoe`, `wrk` still discovers projects, picks branches, and provisions worktrees, then calls `aoe add` instead of `tmux new-session`.
Sessions created this way show up in the `aoe` TUI, its web dashboard, and its status polling.

Worktree sessions launch `claude`.
Plain project sessions and vault sessions open a shell, as they always have.

The `<org>` directory becomes the `aoe` group and `<repo>` or `<repo>-<branch>` becomes the session title, so `~/git/acme/webapp` on branch `fix-login` lands in group `acme` titled `webapp-fix-login`.

`wrk` keeps ownership of the worktrees it creates.
They stay at `$WRK_WORKTREE_ROOT/<org>/<repo>/<branch>`, `aoe` adopts them as unmanaged (`managed_by_aoe: false`), and it will never move or delete one.
Do not set `aoe`'s `worktree.path_template` — its templates have no `<org>` component, so letting `aoe` place worktrees would make `acme/webapp` and `other/webapp` collide.

wrk matches aoe sessions by path and title.
A worktree session is tied to its project through `aoe`'s own record of the repo it was cut from, not by where the directory sits, so the two tools can disagree about layout without the grouping breaking.

The picker hides trashed sessions. Opening the same path and title restores a matching trashed session.

Two entries are required in `~/.config/agent-of-empires/config.toml` (or `~/.agent-of-empires/config.toml` if you don't use XDG):

```toml
environment = ["SSH_AUTH_SOCK"]

[session]
custom_agents = { shell = "zsh" }
```

`aoe` refuses to launch anything outside its agent allowlist, so shell sessions run through a custom agent.
Name it something else and point `WRK_AOE_SHELL_TOOL` at that name.

The `environment` entry forwards the SSH agent symlink, so sessions keep working when you reattach over a different SSH connection.
`wrk` exports `SSH_AUTH_SOCK` pointing at the symlink before handing off, so a bare passthrough is enough — no absolute path, which matters because `aoe` does not expand `~`.
If this entry is missing, `wrk` warns on stderr rather than failing silently — the alternative is a session where `git push` mysteriously can't reach your SSH agent.

> [!NOTE]
> Leave `aoe`'s `tmux.socket_name` unset.
> Setting it moves `aoe`'s sessions to a private tmux server, where `wrk` can no longer see them or switch between them and its own.

> [!NOTE]
> Reaching this machine over SSH from Ghostty can make `aoe session attach` fail with `missing or unsuitable terminal: xterm-ghostty`.
> Ghostty's terminfo entry lives in its own `.app` bundle, not on the remote host's search path, so SSH forwards `TERM=xterm-ghostty` with nothing able to resolve it.
> Fix per host with `infocmp -x xterm-ghostty | ssh <host> -- tic -x -`, run from a machine with Ghostty installed, or turn on Ghostty's `shell-integration-features = ssh-terminfo` to have it install itself on every new host automatically.
