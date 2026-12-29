$ErrorActionPreference = 'Stop'
$toolsDir = "$(Split-Path -Parent $MyInvocation.MyCommand.Definition)"

$packageArgs = @{
  packageName  = $env:ChocolateyPackageName
  fileFullPath = Join-Path $toolsDir 'supabird.exe'
  url64bit     = 'https://github.com/Farid18baku/supabird-cli/releases/download/v1.0.1/supabird-windows-amd64.exe'
  checksum64   = 'd2ef9eb84425fd2f70fdb553035744856d8bb653ac16923834ce146c74159bda'
  checksumType64 = 'sha256'
}

Get-ChocolateyWebFile @packageArgs
