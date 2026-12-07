# Uses memrc on Windows the way people and Claude would. Everything happens in a
# made-up home folder, with a space in its name.
param([Parameter(Mandatory)] [string] $memrc)
$ErrorActionPreference = 'Stop'

$home_ = Join-Path ([IO.Path]::GetTempPath()) "some one $PID"
New-Item -ItemType Directory -Force "$home_\.claude\projects", "$home_\app\.git" | Out-Null
$settings = "$home_\.claude\settings.json"
[IO.File]::WriteAllText($settings, "{`n  `"model`": `"opus`"`n}`n")
$before = (Get-FileHash $settings).Hash
$env:USERPROFILE = $home_
Set-Location "$home_\app"

function Memrc { $out = & $memrc @args; if ($LASTEXITCODE) { throw "memrc $args ended with $LASTEXITCODE" }; $out }
function Expect($what, $in) { if (-not ("$in" -like "*$what*")) { throw "expected '$what' in: $in" }; Write-Host "ok  $what" }

Memrc setup | Out-Null
Memrc add --title 'Use pnpm, not npm' --body 'npm breaks the lockfile' | Out-Null
Expect 'Use pnpm' (Memrc recall pnpm)

Memrc link claude --yes | Out-Null
$hook = (Get-Content $settings -Raw | ConvertFrom-Json).hooks.SessionStart[0].hooks[0]
$in = @{ cwd = "$home_\app"; hook_event_name = 'SessionStart' } | ConvertTo-Json -Compress
$arguments = $hook.args
Expect 'Use pnpm' ($in | & $hook.command @arguments)

Memrc unlink claude --yes | Out-Null
if ((Get-FileHash $settings).Hash -ne $before) { throw 'the settings are not what they were' }
Write-Host 'ok  settings restored'

'a1b2c3d4e5f6' | & $memrc secret save 'Test' --param 'TEST_PASSWORD=-' --note 'trying it out' | Out-Null
$out = Memrc secret run Test --note 'trying it out' '--' cmd /c 'echo %TEST_PASSWORD%'
if ("$out" -like '*a1b2c3*') { throw 'the key got out' }
if (-not "$out".Contains('***')) { throw "expected it hidden, got: $out" }
Write-Host 'ok  keys stay hidden'
