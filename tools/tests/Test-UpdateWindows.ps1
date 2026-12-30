# CI only. Two separately built GUI binaries, synthetic fixture, no real Github calls or user data.
$ErrorActionPreference='Stop'
$d=Join-Path ([IO.Path]::GetTempPath()) ('folio-update-smoke-'+[guid]::NewGuid().ToString('N'))
New-Item $d -ItemType Directory|Out-Null
$exe=Join-Path $d 'Folio.exe'; $new=Join-Path $d 'new.exe'
$env:FOLIO_HOME=Join-Path $d 'synthetic-home'
try {
 go build -buildvcs=false -mod=vendor -tags folio_update_fixture -ldflags='-s -w -H windowsgui' -o $exe ./cmd/folio
 if($LASTEXITCODE){throw 'build updater fixture'}
 go build -buildvcs=false -mod=vendor -ldflags='-s -w -H windowsgui -X folio/internal/updater.Current=0.2.1' -o $new ./cmd/folio
 if($LASTEXITCODE){throw 'build updated fixture'}
 $w=New-Object -ComObject WScript.Shell
 New-Item $env:FOLIO_HOME -ItemType Directory -Force|Out-Null
 $marker=Join-Path $env:FOLIO_HOME 'must-remain.txt';[IO.File]::WriteAllText($marker,'synthetic')
 $oldHash=(Get-FileHash $exe).Hash
 foreach($scenario in @('rollback','success')){
  $env:FOLIO_CI_ASSET=$new
  if($scenario -eq 'rollback'){$env:FOLIO_CI_ASSET=Join-Path $d 'invalid.bin';[IO.File]::WriteAllText($env:FOLIO_CI_ASSET,'invalid PE')}
  $p=Start-Process $exe -PassThru
  for($i=0;$i -lt 100;$i++){Start-Sleep -Milliseconds 100;$p.Refresh();if($p.MainWindowTitle -like '*Folio*'){break}}
  if(!$w.AppActivate($p.Id)){throw 'could not activate test app'}
  $w.SendKeys('^u')
  $ready=$false;for($i=0;$i -lt 100;$i++){Start-Sleep -Milliseconds 100;if($w.AppActivate('发现更新 v0.2.1')){$ready=$true;break}}
  if(!$ready){throw 'update confirmation not visible'}
  $w.SendKeys('{ENTER}')
  if(!$p.WaitForExit(20000)){throw 'parent did not hand off'}
  if($scenario -eq 'rollback'){
   $rolled=$false;for($i=0;$i -lt 150;$i++){Start-Sleep -Milliseconds 100;if($w.AppActivate('更新未完成')){$rolled=$true;break}}
   if(!$rolled -or (Get-FileHash $exe).Hash -ne $oldHash){throw 'failed to restore original executable'}
   $w.SendKeys('{ENTER}'); Start-Sleep -Milliseconds 800
  }else{
   $next=$null;for($i=0;$i -lt 200;$i++){Start-Sleep -Milliseconds 100;$next=@(Get-Process -Name Folio -ErrorAction SilentlyContinue|Where-Object {$_.Path -eq $exe -and $_.MainWindowTitle -like '*Folio*'})|Select-Object -First 1;if($next){break}}
   if(!$next -or (Get-FileHash $exe).Hash -ne (Get-FileHash $new).Hash){throw 'new GUI did not start'}
   $null=$next.CloseMainWindow();[void]$next.WaitForExit(3500)
  }
  if([IO.File]::ReadAllText($marker) -ne 'synthetic'){throw 'user data changed'}
 }
 Write-Output 'PASS: GUI confirmation, helper handoff, failed launch restores original, successful launch of new version, original data remains.'
}finally{
 Get-Process -Name Folio,installer -ErrorAction SilentlyContinue|Where-Object {$_.Path -and $_.Path.StartsWith($d+[IO.Path]::DirectorySeparatorChar)}|Stop-Process
 Remove-Item Env:FOLIO_HOME,Env:FOLIO_CI_ASSET -ErrorAction SilentlyContinue
 Remove-Item -LiteralPath $d -Recurse -Force -ErrorAction SilentlyContinue
}
