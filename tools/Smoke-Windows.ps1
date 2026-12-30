# Requires an interactive Windows desktop; never points at a real data directory.
param([string]$Exe=(Join-Path $PSScriptRoot '..\Folio.exe'),[string]$Screenshot='')
$ErrorActionPreference='Stop'
$dir=Join-Path ([IO.Path]::GetTempPath()) ('folio-smoke-'+[guid]::NewGuid().ToString('N'))
$previous=$env:FOLIO_HOME;$env:FOLIO_HOME=$dir;$app=$null
try{
 $app=Start-Process -FilePath $Exe -PassThru
 $w=New-Object -ComObject WScript.Shell
 $alive=$false
 for($i=0;$i -lt 90;$i++){Start-Sleep -Milliseconds 200;$app.Refresh();if($app.HasExited){throw 'Application exited during startup'};if($app.MainWindowHandle -ne 0 -and $app.MainWindowTitle -like '*Folio*'){$alive=$true;break}}
 if(!$alive){throw 'No Folio main window'}
 if(!($w.AppActivate($app.Id))){throw 'Session has no foreground desktop'}
 Start-Sleep -Milliseconds 350
 $w.SendKeys('^l');Start-Sleep -Milliseconds 400;$w.SendKeys('sales-fixture');$w.SendKeys('{ENTER}');Start-Sleep -Milliseconds 500
 $w.SendKeys('^n');Start-Sleep -Milliseconds 150;$w.SendKeys('smoke-task');$w.SendKeys('{ENTER}');Start-Sleep -Milliseconds 700
 $events=@(Get-ChildItem -LiteralPath (Join-Path $dir events) -Filter '*.json' | ForEach-Object { Get-Content $_.FullName -Raw -Encoding UTF8 | ConvertFrom-Json })
 $entries=@($events | ForEach-Object { $_.Changes } | ForEach-Object { $_.Data })
 $ls=@($entries|Where-Object {$_.Kind -eq 'list' -and $_.Title -eq 'sales-fixture'})
 $tsk=@($entries|Where-Object {$_.Kind -eq 'task' -and $_.Title -eq 'smoke-task'})
 if($ls.Count -ne 1 -or $tsk.Count -ne 1 -or $tsk[0].List -ne $ls[0].ID){throw 'GUI failed to create a list and task through keyboard input'}
 # Drive the real file chooser and confirmation dialog using our private test file.
 $csv=Join-Path $dir 'fixture.csv'
 [IO.File]::WriteAllText($csv,"id,title,list,done`r`n001,import-one,sales-import,false`r`n")
 $w.SendKeys('^o');Start-Sleep -Milliseconds 600;$w.SendKeys($csv);$w.SendKeys('{ENTER}');Start-Sleep -Milliseconds 600;$w.SendKeys('{ENTER}');Start-Sleep -Milliseconds 700
 $entries=@(Get-ChildItem -LiteralPath (Join-Path $dir events) -Filter '*.json' | ForEach-Object { (Get-Content $_.FullName -Raw -Encoding UTF8 | ConvertFrom-Json).Changes } | ForEach-Object { $_.Data })
 if(!($entries | Where-Object { $_.Kind -eq 'task' -and $_.Title -eq 'import-one' })){throw 'Native file picker and import confirmation did not persist CSV task'}
 $app.Refresh()
 $moduleNames=@($app.Modules|ForEach-Object {$_.ModuleName})
 $bad=@($moduleNames|Where-Object {$_ -match '(?i)(WebView2|libcef|electron|Qt[56]WebEngine|mshtml\.dll)'})
 $children=@(Get-CimInstance Win32_Process -Filter ("ParentProcessId="+$app.Id) | ForEach-Object {$_.Name})
 if($bad.Count -or $children.Count){throw ("Unexpected browser module/child process: "+($bad -join ',')+' '+($children -join ','))}
 $samples=@(1..5|ForEach-Object {Start-Sleep -Milliseconds 600;$app.Refresh();[pscustomobject]@{workingSetMiB=[math]::Round($app.WorkingSet64/1MB,2);privateMiB=[math]::Round($app.PrivateMemorySize64/1MB,2)}})
 [ordered]@{os=[Environment]::OSVersion.VersionString;scenario='Two synthetic tasks after UI import, five idle samples';samples=$samples;browserModules=$bad;childProcesses=$children} | ConvertTo-Json -Depth 4 | Set-Content -Encoding utf8 folio-windows-metrics.json
 if($Screenshot){
  Add-Type -AssemblyName System.Drawing
  Add-Type -TypeDefinition 'using System; using System.Runtime.InteropServices; public class CaptureFolio { [StructLayout(LayoutKind.Sequential)] public struct R {public int L,T,Rt,B;} [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h,out R r); [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h,IntPtr dc,uint f); }'
  $r=New-Object 'CaptureFolio+R'; if(![CaptureFolio]::GetWindowRect($app.MainWindowHandle,[ref]$r)){throw 'Cannot measure test window'}
  $im=New-Object System.Drawing.Bitmap ($r.Rt-$r.L),($r.B-$r.T);$g=[System.Drawing.Graphics]::FromImage($im)
  try{$dc=$g.GetHdc();try{if(![CaptureFolio]::PrintWindow($app.MainWindowHandle,$dc,2)){throw 'Window-only capture failed'}}finally{$g.ReleaseHdc($dc)}
  $im.Save([IO.Path]::GetFullPath($Screenshot),[System.Drawing.Imaging.ImageFormat]::Png)}finally{$g.Dispose();$im.Dispose()}
 }
 Write-Output ("PASS: GUI -> create list -> create task -> durable record. Working set: {0:N1} MiB, private: {1:N1} MiB at one idle sample." -f ($app.WorkingSet64/1MB),($app.PrivateMemorySize64/1MB))
}finally{
 if($app -and !$app.HasExited){$null=$app.CloseMainWindow();$null=$app.WaitForExit(2500);if(!$app.HasExited){$app.Kill()}}
 $env:FOLIO_HOME=$previous
 if(Test-Path $dir){Remove-Item -LiteralPath $dir -Recurse -Force}
}
