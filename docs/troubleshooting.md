# Troubleshooting

Common problems with go-dist and how to fix them. `go-dist help` is the full reference, and [README.md](../README.md) covers installing and using it.

- **`command not found: go`, or the wrong `go`.** Your shell is not set up yet. `go-dist` tells you which `go` wins and prints the exact commands. To set it up by hand, put `eval "$(go-dist init)"` in `~/.zshrc`, `~/.bashrc`, or `~/.bash_profile` (fish: `go-dist init fish | source` in `~/.config/fish/conf.d/go-dist.fish`), then open a new terminal.
- **IDEs, `cron`, and scripts.** They do not read your startup file. Put `~/.go-dist/bin` first on their `PATH`.
- **Another place for the go-dist home.** Set `GODIST_HOME` to an absolute path. A directory that is not empty and not created by go-dist is refused.
- **Two terminals at once.** Fine. Commands take turns, and an interrupted install (Ctrl-C) cleans up after itself. Scratch left by a killed command is removed by the next `install` or `uninstall` once it has been untouched for ten minutes.
- **Sharing the home with a container or VM.** A bind-mounted `~/.go-dist` works: a command running on the other side keeps its scratch files as long as it keeps writing to them. This assumes the two clocks roughly agree (a VM resuming after sleep can lag), and every go-dist using the shared home must be upgraded; an older one still cleans up immediately and can remove a live install's files.
