# Shell setup

Add these to your shell config, completion first so `agt` gets tab completion too:

```bash
# ~/.zshrc or ~/.bashrc (use bash in place of zsh)
source <(agentic completion zsh)
source <(agentic aliases)

# ~/.config/fish/config.fish
agentic completion fish | source
agentic aliases | source

# PowerShell $PROFILE
agentic completion powershell | Out-String | Invoke-Expression
agentic aliases | Out-String | Invoke-Expression
```

- **Zsh** needs `autoload -U compinit; compinit` above these lines, unless your setup already runs it.
- **Bash** needs the `bash-completion` package.
- **Completion** looks up tool names when you press tab, so new tools need no new script.
- **Aliases** let you type `claude` for `agentic run claude` and `agt` for `agentic`. Only tools with a built image get one, so run `agentic-reload` or open a new shell after building another.
- Arguments after an alias go to the tool, so use `agentic run` for agentic's flags.
