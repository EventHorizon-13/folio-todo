# Build a portable package and matching corresponding MPL source from the exact commit.
param([Parameter(Mandatory)][ValidatePattern('^v[0-9]+\.[0-9]+\.[0-9]+$')][string]$Tag)
$ErrorActionPreference='Stop'
Push-Location (Join-Path $PSScriptRoot '..')
try{
 $ver=$Tag.Substring(1)
 if((Get-Content internal/updater/update.go -Raw) -notmatch ('(?m)^var Current = "'+[regex]::Escape($ver)+'"')){throw 'Tag does not match the built software version'}
 $dir=Join-Path ([IO.Path]::GetTempPath()) ('folio-release-'+[guid]::NewGuid().ToString('N'))
 $dest=Join-Path $PWD 'publish'
 if(Test-Path -LiteralPath $dest){throw 'Publish directory must be new'}
 New-Item -ItemType Directory $dir,$dest | Out-Null
 try{
  $asset=Join-Path $dest 'Folio-Windows-x64.exe'
  Copy-Item -LiteralPath Folio.exe -Destination $asset
  $portable=Join-Path $dir "Folio-$ver"
  New-Item -ItemType Directory -Path $portable|Out-Null
  $files=@('Folio.exe','README.md','LICENSE','GO-LICENSE','THIRD-PARTY.md','docs/VALIDATION.md','tools/Export-MicrosoftTodo.ps1','tools/Smoke-Windows.ps1','internal/todotxt/LICENSE')
  $files+=@(Get-ChildItem -Path docs/go-notices,examples -File -Recurse|ForEach-Object {[IO.Path]::GetRelativePath($PWD.Path,$_.FullName)})
  $files+=@(Get-ChildItem -Path vendor -File -Recurse|Where-Object {$_.Name -in 'LICENSE','PATENTS','COPYING'}|ForEach-Object {[IO.Path]::GetRelativePath($PWD.Path,$_.FullName)})
  foreach($f in $files){$p=Join-Path $portable $f;[IO.Directory]::CreateDirectory((Split-Path $p))|Out-Null;Copy-Item -LiteralPath $f -Destination $p}
  $zip=Join-Path $dest "Folio-$ver-Windows-x64.zip"
  Compress-Archive -LiteralPath $portable -DestinationPath $zip -CompressionLevel Optimal
  git archive --format=zip --prefix="Folio-$ver-source/" -o (Join-Path $dest "Folio-$ver-source.zip") HEAD
  if($LASTEXITCODE){throw 'Source zip creation failed'}
  $hashes=@(Get-ChildItem $dest -File | Sort-Object Name|ForEach-Object {"$((Get-FileHash -Algorithm SHA256 -LiteralPath $_.FullName).Hash.ToLowerInvariant())  $($_.Name)"})
  [IO.File]::WriteAllLines((Join-Path $dest 'SHA256SUMS.txt'),[string[]]$hashes,[Text.UTF8Encoding]::new($false))
  $hashes|Write-Output
 }finally{Remove-Item -LiteralPath $dir -Recurse -Force}
}finally{Pop-Location}
