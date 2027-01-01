package cli

import (
	"errors"
	"fmt"
)

func cmdCompletion(args []string) error {
	if len(args) == 0 {
		return errors.New("completion: shell is required (use bash, zsh, fish or powershell)")
	}
	switch args[0] {
	case "bash":
		fmt.Print(bashCompletion)
	case "zsh":
		fmt.Print(zshCompletion)
	case "fish":
		fmt.Print(fishCompletion)
	case "powershell", "pwsh":
		fmt.Print(powershellCompletion)
	default:
		return fmt.Errorf("unknown shell %q (use bash, zsh, fish or powershell)", args[0])
	}
	return nil
}

const bashCompletion = `# bash completion for finmgmt
_finmgmt_completions() {
    local cur="${COMP_WORDS[COMP_CWORD]}"
    local cmds="tui init account category add edit transfer list rm import rule tag filter fx friend split lend borrow settle calc sync serve mcp export report forecast budget goal bill recurring backup config db version completion doctor help"
    if [ "$COMP_CWORD" -eq 1 ]; then
        COMPREPLY=( $(compgen -W "$cmds" -- "$cur") )
    fi
}
complete -F _finmgmt_completions finmgmt
`

const zshCompletion = `#compdef finmgmt
_finmgmt() {
    local -a commands
    commands=(
        'tui:launch the TUI'
        'init:create the database and seed defaults'
        'account:manage accounts'
        'category:manage categories'
        'add:add a transaction'
        'edit:edit a transaction'
        'transfer:transfer between accounts'
        'list:list transactions'
        'rm:delete a transaction'
        'import:import a CSV statement'
        'rule:manage CSV import auto-categorization rules'
        'tag:manage transaction tags'
        'filter:save, list, apply or delete saved filters'
        'fx:manage exchange rates for multi-currency accounts'
        'friend:manage friends and split/loan balances'
        'split:split an expense among friends'
        'lend:record money you lent to a friend'
        'borrow:record money you borrowed from a friend'
        'settle:record a repayment with a friend'
        'calc:evaluate a quick calculation'
        'sync:sync the local database with a hosted server'
        'serve:host the web dashboard, sync API and hosted MCP'
        'mcp:run an MCP server on stdio'
        'export:export transactions as CSV'
        'report:monthly, yearly or range report'
        'forecast:projected balance after upcoming bills'
        'budget:manage budgets'
        'goal:manage savings goals'
        'bill:manage recurring bills and income (alias: recurring)'
        'backup:list, create or restore backups'
        'config:get or set settings'
        'db:print the database location'
        'version:print the version'
        'completion:print shell completion'
        'doctor:check the local setup'
        'help:show usage'
    )
    if (( CURRENT == 2 )); then
        _describe 'command' commands
    fi
}
if [ "$funcstack[1]" = "_finmgmt" ]; then _finmgmt "$@"; else compdef _finmgmt finmgmt; fi
`

const fishCompletion = `# fish completion for finmgmt
complete -c finmgmt -f -n "__fish_use_subcommand" -a "tui init account category add edit transfer list rm import rule tag filter fx friend split lend borrow settle calc sync serve mcp export report forecast budget goal bill recurring backup config db version completion doctor help"
complete -c finmgmt -n "__fish_seen_subcommand_from completion" -a "bash zsh fish powershell"
`

const powershellCompletion = `# powershell completion for finmgmt
Register-ArgumentCompleter -Native -CommandName finmgmt -ScriptBlock {
    param($wordToComplete, $commandAst, $cursorPosition)
    $commands = @('tui','init','account','category','add','edit','transfer','list','rm','import','rule','tag','filter','fx','friend','split','lend','borrow','settle','calc','sync','serve','mcp','export','report','forecast','budget','goal','bill','recurring','backup','config','db','version','completion','doctor','help')
    $commands | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
        [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
    }
}
`
