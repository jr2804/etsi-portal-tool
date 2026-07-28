#!/usr/bin/env pwsh
# Idempotent: rewrites `etsi-portal-tool login <args>` -> `etsi-portal-tool auth login <args>`
# and standalone `login --<flag>` references in prose to `auth login --<flag>`.
# Also handles the isolated `login` noun reference in the troubleshooting block.

$ErrorActionPreference = 'Stop'

$files = @(
    'skills/etsi-portal-tool/SKILL.md',
    'docs/AUTHENTICATION.md'
)

foreach ($f in $files) {
    if (-not (Test-Path $f)) {
        Write-Warning "skip (not found): $f"
        continue
    }

    $before = Get-Content -Raw -LiteralPath $f
    $after = $before

    # 1. CLI invocation patterns: `etsi-portal-tool login <args>`
    #    -> `etsi-portal-tool auth login <args>`
    #    Also covers `--profile <x> login <args>` because the regex matches
    #    the trailing `login` after whitespace.
    $after = [regex]::Replace($after, 'etsi-portal-tool login(\b)', 'etsi-portal-tool auth login$1')
    $after = [regex]::Replace($after, '(etsi-portal-tool --profile) ([^\s<>]+) login(\b)', '$1 $2 auth login$3')

    # 2. Subcommand help / prose references: ``login`` (in backticks, used as
    #    the standalone command label in the SKILL.md troubleshooting block)
    #    -> ``auth login`` (without breaking adjacent phrases like "re-run login")
    $after = [regex]::Replace($after, 're-run `login`', 're-run `auth login`')
    $after = [regex]::Replace($after, '`login` (--browser|--cookies|--vault)', '`auth login` $1')
    # Backstop for prose like "`login --vault` to refresh" and "`login` fails repeatedly":
    $after = [regex]::Replace($after, '`login --vault`', '`auth login --vault`')
    $after = [regex]::Replace($after, 'If `login` fails', 'If `auth login` fails')

    # 3. AUTHENTICATION.md troubleshooting prose:
    #    "use `login --browser` (Camoufox) or `login --cookies`"
    #    -> "use `auth login --browser` (Camoufox) or `auth login --cookies`"
    $after = [regex]::Replace($after, 'use `login --', 'use `auth login --')

    # 4. AUTHENTICATION.md example line at line 332:
    #    "etsi-portal-tool login --cookies \"...\""
    #    -> "etsi-portal-tool auth login --cookies \"...\""
    #    Already covered by rule 1, but the rule above for #3 leaves the
    #    `login --cookies` standalone alone — confirm with a backstop:
    $after = [regex]::Replace($after, '`login --cookies`', '`auth login --cookies`')

    if ($after -ne $before) {
        Set-Content -NoNewline -LiteralPath $f -Value $after
        Write-Host "updated: $f"
    } else {
        Write-Host "no change: $f"
    }
}