# Integration: official OpenList v4.2.10 in isolated loopback runner; generated password,
# local driver only, no real user files/accounts/network shares. No browser required.
param([string]$Exe=(Join-Path $PSScriptRoot '..\..\Folio.exe'))
$ErrorActionPreference='Stop'
$root=Join-Path $env:RUNNER_TEMP ('folio-openlist-'+[guid]::NewGuid().ToString('N'))
$oldHome=$env:FOLIO_HOME
$apps=@();$server=$null
New-Item -ItemType Directory -Path $root|Out-Null
try{
 $archive=Join-Path $root 'openlist.zip'
 Invoke-WebRequest -Uri 'https://github.com/OpenListTeam/OpenList/releases/download/v4.2.10/openlist-windows-amd64.zip' -OutFile $archive
 $expected='e5317fb186a541558421ffebd4b0b9579d0292f9e884025f0b85994bbf6c7c81'
 if((Get-FileHash $archive -Algorithm SHA256).Hash.ToLowerInvariant() -ne $expected){throw 'OpenList official archive checksum mismatch'}
 Expand-Archive $archive -DestinationPath (Join-Path $root 'binary')
 $bin=(Get-ChildItem (Join-Path $root 'binary') -Recurse -Filter openlist.exe|Select-Object -First 1).FullName
 if(!$bin){throw 'No OpenList executable in official archive'}
 $data=Join-Path $root 'data'
 $storage=Join-Path $root 'storage'
 New-Item -ItemType Directory -Path $data,$storage|Out-Null
 $pw='Folio-CI-'+[guid]::NewGuid().ToString('N')
 # The legacy CLI creates the isolated config/database. OpenList 4.2.10 then requires explicit public setup for a fresh instance.
 & $bin --data $data admin set $pw *> (Join-Path $root 'init.log')
 if($LASTEXITCODE){throw 'OpenList initialization failed'}
 $cfgPath=Join-Path $data 'config.json';$cfg=Get-Content $cfgPath -Raw|ConvertFrom-Json
 $cfg.scheme.address='127.0.0.1';$cfg.scheme.http_port=52843;$cfg.scheme.https_port=-1;$cfg.site_url="http://127.0.0.1:52843"
 $cfg|ConvertTo-Json -Depth 50|Set-Content $cfgPath -Encoding utf8NoBOM
 $endpoint='http://127.0.0.1:52843'
 $script:token=$null
 function Start-TestServer{
  $script:server=Start-Process $bin -ArgumentList @('--data',('"' + $data + '"'),'server','--log-std') -WorkingDirectory $root -RedirectStandardOutput (Join-Path $root 'server-out.log') -RedirectStandardError (Join-Path $root 'server-err.log') -PassThru
  $ready=$false;$diagnostic='no response'
  for($i=0;$i -lt 60;$i++){Start-Sleep -Milliseconds 350;$server.Refresh();if($server.HasExited){throw 'OpenList server exited'};try{
     $ping=Invoke-RestMethod -NoProxy -Uri "$endpoint/ping" -TimeoutSec 2
     if($ping -eq 'pong'){$ready=$true;break}else{$diagnostic='unexpected ping'}
   }catch{$diagnostic=$_.Exception.Message}}
  if(!$ready){$log=(Get-Content (Join-Path $root 'server-out.log') -Tail 12 -ErrorAction SilentlyContinue|Out-String);$log=$log.Replace($pw,'<redacted>');if($token){$log=$log.Replace($token,'<redacted>')};Write-Output ($log -replace '(?i)(password(?: is)?:)\s*\S+','$1 <redacted>');throw "OpenList loopback not ready: $diagnostic"}
  # Since 4.2.10 the CLI admin utility does not create the first administrator.
  # Use the documented one-time initialization then authenticate through the normal API.
  $state=Invoke-RestMethod -NoProxy -Uri "$endpoint/api/public/init_status" -TimeoutSec 4
  if($state.code -ne 200){throw "OpenList initialization status failed: $($state.code)"}
  if(!$state.data.initialized){
   $init=Invoke-RestMethod -NoProxy -Method Post -Uri "$endpoint/api/public/init/setup" -ContentType 'application/json' -Body (@{username='admin';password=$pw;site_title='Folio test fixture'}|ConvertTo-Json -Compress) -TimeoutSec 10
   if($init.code -ne 200){throw "OpenList one-time setup failed: $($init.code)"}
  }
  $login=Invoke-RestMethod -NoProxy -Method Post -Uri "$endpoint/api/auth/login" -ContentType 'application/json' -Body (@{username='admin';password=$pw}|ConvertTo-Json -Compress) -TimeoutSec 10
  if($login.code -ne 200 -or !$login.data.token){throw "OpenList isolated admin login failed: $($login.code)"}
  $script:token=$login.data.token
  $test=Invoke-RestMethod -NoProxy -Uri "$endpoint/api/admin/storage/list" -Headers @{Authorization=$token} -TimeoutSec 3
  if($test.code -ne 200){throw "OpenList isolated admin token error: $($test.code)"}
 }

 Start-TestServer
 $local=[ordered]@{mount_path='/fixture';driver='Local';order=0;cache_expiration=0;addition=(@{root_folder_path=$storage;directory_size=$false;thumbnail=$false;show_hidden=$true;mkdir_perm='777';recycle_bin_path='delete permanently';thumb_concurrency='16';video_thumb_pos='20%'}|ConvertTo-Json -Compress);webdav_policy='native_proxy';web_proxy=$false;disabled=$false;order_by='name';order_direction='asc';extract_folder='front'}
 $resp=Invoke-RestMethod -NoProxy -Method Post -Uri "$endpoint/api/admin/storage/create" -Headers @{Authorization=$token} -ContentType 'application/json' -Body ($local|ConvertTo-Json -Compress)
 if($resp.code -ne 200){throw "OpenList Local storage creation error $($resp.message)"}
 # Restricted synthetic account: local upload/mkdir + WebDAV read/manage, no delete/admin.
 $syncPass='Folio-DAV-'+[guid]::NewGuid().ToString('N')
 $create=@{username='folio_fixture';password=$syncPass;base_path='/fixture';role=0;permission=776;disabled=$false}
 $resp=Invoke-RestMethod -NoProxy -Method Post -Uri "$endpoint/api/admin/user/create" -Headers @{Authorization=$token} -ContentType 'application/json' -Body ($create|ConvertTo-Json -Compress)
 if($resp.code -ne 200){throw "OpenList fixture account creation error $($resp.message)"}
 Add-Type -AssemblyName System.Security.Cryptography.ProtectedData
 function Start-TestApp([string]$Name){
   $clientDir=Join-Path $root $Name;New-Item -ItemType Directory -Path $clientDir|Out-Null
   $remote=[ordered]@{Base="$endpoint/dav";User='folio_fixture';Password=$syncPass}
   $raw=[Text.Encoding]::UTF8.GetBytes(($remote|ConvertTo-Json -Compress))
   $encrypted=[System.Security.Cryptography.ProtectedData]::Protect($raw,$null,[System.Security.Cryptography.DataProtectionScope]::CurrentUser)
   [IO.File]::WriteAllBytes((Join-Path $clientDir 'sync.dpapi'),$encrypted)
   $env:FOLIO_HOME=$clientDir
   $p=Start-Process -FilePath $Exe -PassThru
   $script:apps+=@($p)
   for($i=0;$i -lt 100;$i++){Start-Sleep -Milliseconds 150;$p.Refresh();if($p.HasExited){throw 'App exited during startup'};if($p.MainWindowHandle -ne 0 -and $p.MainWindowTitle -like '*Folio*'){return $p}}
   throw 'App window missing'
 }
 $w=New-Object -ComObject WScript.Shell
 Add-Type -TypeDefinition @"
using System;
using System.Text;
using System.Runtime.InteropServices;
public static class FolioFocus {
 [StructLayout(LayoutKind.Sequential)] struct R { public int L,T,Rt,B; }
 [StructLayout(LayoutKind.Sequential)] struct G { public int size,flags; public IntPtr active,focus,capture,menu,move,caret; public R caretr; }
 [DllImport("user32.dll")] static extern bool GetGUIThreadInfo(uint tid,ref G g);
 [DllImport("user32.dll")] static extern IntPtr GetForegroundWindow();
 [DllImport("user32.dll",CharSet=CharSet.Unicode)] static extern int GetClassName(IntPtr h,StringBuilder s,int n);
 [DllImport("user32.dll",CharSet=CharSet.Unicode)] static extern IntPtr SendMessageTimeout(IntPtr h,uint m,IntPtr w,StringBuilder b,uint flags,uint timeout,out IntPtr result);
 public static IntPtr Edit(IntPtr owner) {
  var g=new G(); g.size=Marshal.SizeOf(typeof(G));
  if(GetForegroundWindow()!=owner || !GetGUIThreadInfo(0,ref g) || g.focus==IntPtr.Zero) return IntPtr.Zero;
  var s=new StringBuilder(32); GetClassName(g.focus,s,s.Capacity);
  return s.ToString()=="Edit" ? g.focus : IntPtr.Zero;
 }
 public static string Text(IntPtr edit) {
  var s=new StringBuilder(1024); IntPtr n;
  return SendMessageTimeout(edit,0x000D,(IntPtr)s.Capacity,s,2,1000,out n)==IntPtr.Zero ? "" : s.ToString();
 }
}
"@
 function Add-Task($p,[string]$title){
   if(!$w.AppActivate($p.Id)){throw 'GUI activation failed'}
   Start-Sleep -Milliseconds 250
   # Deliberately enter by native keyboard. Wait until Ctrl+N truly selected
   # the native Edit HWND, then paste and verify draft before committing.
   $edit=[IntPtr]::Zero
   for($i=0;$i -lt 8;$i++){$w.SendKeys('^n');Start-Sleep -Milliseconds 220;$edit=[FolioFocus]::Edit($p.MainWindowHandle);if($edit -ne [IntPtr]::Zero){break}}
   if($edit -eq [IntPtr]::Zero){throw 'GUI did not focus native task input'}
   Set-Clipboard -Value $title
   $w.SendKeys('^a');$w.SendKeys('^v')
   $entered=$false
   for($i=0;$i -lt 20;$i++){Start-Sleep -Milliseconds 100;if([FolioFocus]::Edit($p.MainWindowHandle) -eq $edit -and [FolioFocus]::Text($edit) -eq $title){$entered=$true;break}}
   if(!$entered){throw 'Native input interrupted while synchronizing'}
   $w.SendKeys('{ENTER}')
 }
 function Has-Task([string]$dir,[string]$title){if(!(Test-Path $dir)){return $false};$x=@(Get-ChildItem $dir -Filter '*.json' -File|ForEach-Object { try{(Get-Content $_.FullName -Raw -Encoding UTF8|ConvertFrom-Json).Changes.Data}catch{} }|Where-Object {$_.Title -eq $title});return $x.Count -gt 0}
 function Eventually([scriptblock]$predicate,[int]$seconds,[string]$reason){for($i=0;$i -lt $seconds*2;$i++){if(&$predicate){return};Start-Sleep -Milliseconds 500};throw $reason}
 $A=Start-TestApp 'client-a'
 $serverDir=Join-Path $storage 'folio-events-v1'
 Eventually {Test-Path $serverDir} 20 'Startup automatic sync did not create remote directory'
 Add-Task $A 'auto-online-task'
 Eventually {Has-Task $serverDir 'auto-online-task'} 20 'Automatic edit sync failed; did not use Ctrl+R'
 # Real server outage; app must save locally and later retry, without manual sync.
 $server.Kill();[void]$server.WaitForExit(4000);$server=$null
 Add-Task $A 'auto-offline-task'
 Eventually {Has-Task (Join-Path $root 'client-a\events') 'auto-offline-task'} 12 'Offline edit did not persist after confirmed native input'
 Start-Sleep -Seconds 4
 if(Has-Task $serverDir 'auto-offline-task'){throw 'Offline fixture invalid'}
 Start-TestServer
 Eventually {Has-Task $serverDir 'auto-offline-task'} 75 'Automatic retry did not upload offline edit after service returned'
 $B=Start-TestApp 'client-b'
 Eventually { (Has-Task (Join-Path $root 'client-b\events') 'auto-online-task') -and (Has-Task (Join-Path $root 'client-b\events') 'auto-offline-task') } 25 'Second app startup pull did not restore both tasks'
 Write-Output 'PASS: real OpenList 4.2.10 Local driver; automatic startup, edit push, offline durable edit, reconnect retry, second desktop pull; no manual sync.'
 # Core independent two-client conflict test against a separate empty remote folder.
 $core=Join-Path $storage 'core';New-Item -ItemType Directory -Path $core|Out-Null
 $env:FOLIO_TEST_DAV="$endpoint/dav/core";$env:FOLIO_TEST_USER='folio_fixture';$env:FOLIO_TEST_PASSWORD=$syncPass
 go test -mod=vendor ./internal/engine -run TestLiveDAV -v
 if($LASTEXITCODE){throw 'Real OpenList core bidirectional conflict test failed'}
}finally{
 foreach($p in $apps){if($p -and !$p.HasExited){$p.Kill();[void]$p.WaitForExit(3000)}}
 if($server -and !$server.HasExited){$server.Kill();[void]$server.WaitForExit(3000)}
 $env:FOLIO_HOME=$oldHome
 Remove-Item Env:FOLIO_TEST_DAV,Env:FOLIO_TEST_USER,Env:FOLIO_TEST_PASSWORD -ErrorAction SilentlyContinue
 Remove-Item -LiteralPath $root -Recurse -Force -ErrorAction SilentlyContinue
}
