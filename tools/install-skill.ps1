# Copy skill/project-inventory/SKILL.md to the user's skills. The copy in this project is the
# source; a different installed copy is kept beside it as SKILL.md.<utc time>.bak.
[CmdletBinding(SupportsShouldProcess)]
param()
$ErrorActionPreference = 'Stop'

$source = Join-Path $PSScriptRoot '../skill/project-inventory/SKILL.md' -Resolve
$folder = Join-Path $HOME '.claude/skills/project-inventory'
$target = Join-Path $folder 'SKILL.md'

if (Test-Path $target) {
    if ((Get-FileHash $source).Hash -eq (Get-FileHash $target).Hash) { return }
    $backup = "$target.$([DateTime]::UtcNow.ToString('yyyyMMddTHHmmssZ')).bak"
    if ($PSCmdlet.ShouldProcess($backup, 'back up')) {
        Copy-Item $target $backup
        " backup $backup"
    }
}
if ($PSCmdlet.ShouldProcess($target, 'install')) {
    New-Item -ItemType Directory -Force $folder | Out-Null
    Copy-Item $source $target
    "install $source -> $target"
}
