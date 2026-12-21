$ErrorActionPreference = 'Stop'
$toolsDir = "$(Split-Path -Parent $MyInvocation.MyCommand.Definition)"

$packageArgs = @{
  packageName  = $env:ChocolateyPackageName
  fileFullPath = Join-Path $toolsDir 'supabird.exe'
  url64bit     = 'https://github.com/Farid18baku/supabird-cli/releases/download/v1.0.0/supabird-windows-amd64.exe'
  checksum64   = '9cf3fc3d6eb71f1c66362fc68400d4135f6f705f7fc036fe6e21a27ed8d8a75c'
  checksumType64 = 'sha256'
}

Get-ChocolateyWebFile @packageArgs
