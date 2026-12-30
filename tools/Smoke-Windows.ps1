# Real Windows interactive GUI, strictly synthetic data.
param([string]$Exe=(Join-Path $PSScriptRoot '..\Folio.exe'),[string]$Screenshot='')
$ErrorActionPreference='Stop'
$dir=Join-Path ([IO.Path]::GetTempPath()) ('folio-smoke-'+[guid]::NewGuid().ToString('N'))
$previous=$env:FOLIO_HOME;$env:FOLIO_HOME=$dir;$app=$null
$themeKey='HKCU:\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize'
$themeExisted=Test-Path $themeKey
if(!$themeExisted){New-Item $themeKey -Force|Out-Null}
$themeProp=Get-ItemProperty -Path $themeKey -Name AppsUseLightTheme -ErrorAction SilentlyContinue
$prevTheme=if($themeProp){$themeProp.AppsUseLightTheme}else{$null}
function Set-TestTheme([int]$v){New-ItemProperty -Path $themeKey -Name AppsUseLightTheme -Value $v -PropertyType DWord -Force|Out-Null;if($hwnd){[void][CaptureFolio]::NotifySystemTheme($hwnd)}}
Add-Type -AssemblyName System.Drawing
Add-Type -TypeDefinition 'using System; using System.Runtime.InteropServices; public class CaptureFolio { [StructLayout(LayoutKind.Sequential)] public struct R {public int L,T,Rt,B;} [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h,out R r); [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h,IntPtr dc,uint f); [DllImport("user32.dll")] public static extern bool SetWindowPos(IntPtr h,IntPtr after,int x,int y,int w,int ht,uint f); [DllImport("user32.dll")] public static extern bool SetCursorPos(int x,int y); [DllImport("user32.dll")] public static extern void mouse_event(uint f,uint x,uint y,uint data,UIntPtr extra);
 public delegate bool EnumChildProc(IntPtr h,IntPtr p); [DllImport("user32.dll")] public static extern bool EnumChildWindows(IntPtr h,EnumChildProc proc,IntPtr p);
 [DllImport("user32.dll",CharSet=CharSet.Unicode)] public static extern int GetClassName(IntPtr h,System.Text.StringBuilder s,int n);
 [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
 [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
 [DllImport("dwmapi.dll")] private static extern int DwmGetWindowAttribute(IntPtr h,int attr,out R r,int n);
 public static bool VisibleFrame(IntPtr h,out R r) {return DwmGetWindowAttribute(h,9,out r,Marshal.SizeOf(typeof(R)))==0;}
 public static bool CaptionButtons(IntPtr h,out R r) {return DwmGetWindowAttribute(h,5,out r,Marshal.SizeOf(typeof(R)))==0;}
 [DllImport("user32.dll")] public static extern bool IsZoomed(IntPtr h);
 [DllImport("user32.dll")] public static extern bool IsIconic(IntPtr h);
 [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h,int command);
 [DllImport("user32.dll",EntryPoint="GetWindowLongW")] public static extern int WindowStyle(IntPtr h,int index);
 [DllImport("user32.dll")] private static extern uint GetWindowThreadProcessId(IntPtr h,out uint p);
 [StructLayout(LayoutKind.Sequential)] private struct GUI {public int size,flags;public IntPtr active,focus,capture,menu,move,caret;public R caretr;}
 [DllImport("user32.dll")] private static extern bool GetGUIThreadInfo(uint t,ref GUI info);
 public static bool HasSystemMenu(IntPtr hwnd) {uint p;uint t=GetWindowThreadProcessId(hwnd,out p);var g=new GUI();g.size=Marshal.SizeOf(typeof(GUI));return GetGUIThreadInfo(t,ref g) && (g.flags & 12)!=0;}

 [DllImport("user32.dll",EntryPoint="SendMessageW")] public static extern IntPtr SendMessagePoint(IntPtr h,uint m,IntPtr w,IntPtr l);
 public static int Hit(IntPtr h,int x,int y) {return SendMessagePoint(h,0x0084,IntPtr.Zero,(IntPtr)(unchecked((int)((uint)(ushort)x | ((uint)(ushort)y<<16))))).ToInt32();}

 [DllImport("user32.dll", CharSet=CharSet.Unicode)] private static extern IntPtr SendMessageTimeout(IntPtr h,uint m,IntPtr w,string l,uint flags,uint ms,out IntPtr result);
 public static void NotifySystemTheme(IntPtr h) {IntPtr result;SendMessageTimeout(h,0x001A,IntPtr.Zero,"ImmersiveColorSet",2,2000,out result);}
 [DllImport("user32.dll")] public static extern IntPtr SendMessage(IntPtr h,uint m,IntPtr w,ref R l);
 [StructLayout(LayoutKind.Sequential)] public struct P {public int X,Y;}
 [DllImport("user32.dll")] public static extern bool ClientToScreen(IntPtr h,ref P p);
 public static P FirstRowPoint(IntPtr main,bool star) {IntPtr found=IntPtr.Zero;EnumChildWindows(main,delegate(IntPtr h,IntPtr p){var s=new System.Text.StringBuilder(64);GetClassName(h,s,64);if(IsWindowVisible(h)&&s.ToString().Equals("ListBox",StringComparison.OrdinalIgnoreCase)){found=h;return false;}return true;},IntPtr.Zero);if(found==IntPtr.Zero)throw new Exception("No visible task listbox"); R r=new R();if(SendMessage(found,0x0198,IntPtr.Zero,ref r).ToInt64()<0)throw new Exception("No visible row");P point=new P();point.X=star?r.Rt-24:r.L+22;point.Y=(r.T+r.B)/2;if(!ClientToScreen(found,ref point))throw new Exception("Cannot locate row");return point;} }'
function Bounds([IntPtr]$h){$r=New-Object 'CaptureFolio+R';if(![CaptureFolio]::GetWindowRect($h,[ref]$r)){throw 'Cannot measure test HWND'};return $r}
function Assert-Bounds($before,$after){if($before.L -ne $after.L -or $before.T -ne $after.T -or $before.Rt -ne $after.Rt -or $before.B -ne $after.B){throw 'Theme change moved or resized the visible window'}}
function Capture([string]$Path,[int]$width,[int]$height,[bool]$expectedDark){
 # Do not resize for the same nominal size. This specifically verifies live
 # non-client color changes without user/window geometry interaction.
 $before=Bounds $hwnd
 if($width -gt 0 -and ($before.Rt-$before.L -ne $width -or $before.B-$before.T -ne $height)){
  [void][CaptureFolio]::SetWindowPos($hwnd,[IntPtr]::Zero,20,20,$width,$height,0x14);$before=Bounds $hwnd
 }
 [void][CaptureFolio]::SetCursorPos(2,2)
 Start-Sleep -Milliseconds 900
 Assert-Bounds $before (Bounds $hwnd)
 $r=New-Object 'CaptureFolio+R'
 if(![CaptureFolio]::VisibleFrame($hwnd,[ref]$r)){throw 'Cannot obtain native DWM frame bounds'}
 if([CaptureFolio]::GetForegroundWindow() -ne $hwnd){throw 'App is not the foreground window; cannot verify DWM screenshot'}
 # Crop directly to native visible frame, excluding the transparent resize
 # margins and other desktop content; these are real compositor pixels.
 $im=New-Object System.Drawing.Bitmap ($r.Rt-$r.L),($r.B-$r.T);$g=[System.Drawing.Graphics]::FromImage($im)
 try{
  $g.CopyFromScreen($r.L,$r.T,0,0,$im.Size)
  if($Path){$im.Save([IO.Path]::GetFullPath($Path),[System.Drawing.Imaging.ImageFormat]::Png)}
  $px=$im.GetPixel($im.Width-29,100);$lum=($px.R+$px.G+$px.B)/3
  $caption=$im.GetPixel([int]($im.Width/2),14);$capLum=($caption.R+$caption.G+$caption.B)/3
  Write-Output ("Theme capture: {0}x{1}; client={2}; caption={3}; dark={4}; capture=DWM screen" -f $im.Width,$im.Height,$lum,$capLum,$expectedDark)
  if(($expectedDark -and ($lum -gt 112 -or $lum -lt 10)) -or (!$expectedDark -and $lum -lt 150)){throw 'Live client theme pixel check failed'}
  if(($expectedDark -and $capLum -gt 105) -or (!$expectedDark -and $capLum -lt 160)){throw 'Native titlebar still has opposite theme'}
 }finally{$g.Dispose();$im.Dispose()}
}
function Switch-Theme([int]$v){$b=Bounds $hwnd;Set-TestTheme $v;Start-Sleep -Milliseconds 2700;Assert-Bounds $b (Bounds $hwnd);if($app.MainWindowHandle -ne $hwnd){throw 'Theme change replaced native HWND'}}
function Hit-Point([int]$hit){
 $r=New-Object 'CaptureFolio+R';[void][CaptureFolio]::VisibleFrame($hwnd,[ref]$r)
 $positions=@();$y=$r.T+14
 for($x=$r.L+6;$x -lt $r.Rt-5;$x+=3){if([CaptureFolio]::Hit($hwnd,$x,$y) -eq $hit){$positions+=@($x)}}
 if(!$positions.Count){throw "Native titlebar hit region missing: $hit"}
 # Choose the center of the actual native hit region, not its edge.
 $x=$positions[[math]::Floor($positions.Count/2)]
 return @($x,$y)
}
function Caption-ButtonPoint([int]$n){
 # DWM's caption buttons use compositor bounds that can be wider than
 # DefWindowProc's WM_NCHITTEST regions on Windows Server / classic themes.
 # Use the actual visual button group for real mouse clicks, not the old
 # narrower hit-test cell. Indices 0/1/2 are minimize/maximize/close.
 $b=New-Object 'CaptureFolio+R'
 if(![CaptureFolio]::CaptionButtons($hwnd,[ref]$b)){throw 'DWM caption button bounds unavailable'}
 $outer=Bounds $hwnd
 $visible=New-Object 'CaptureFolio+R';[void][CaptureFolio]::VisibleFrame($hwnd,[ref]$visible)
 $x=[int]($outer.L+$b.L+($b.Rt-$b.L)*($n+0.5)/3)
 $y=[int]($outer.T+($b.T+$b.B)/2)
 if($x -lt $visible.L -or $x -ge $visible.Rt -or $y -lt $visible.T -or $y -ge $visible.B){throw "DWM caption button bounds outside app: $x,$y"}
 Write-Host "DWM caption button $n at $x,$y"
 return @($x,$y)
}
function Click-Point($pt){
 [void][CaptureFolio]::SetCursorPos($pt[0],$pt[1]);Start-Sleep -Milliseconds 130
 [CaptureFolio]::mouse_event(2,0,0,0,[UIntPtr]::Zero);Start-Sleep -Milliseconds 70
 [CaptureFolio]::mouse_event(4,0,0,0,[UIntPtr]::Zero)
}
function Wait-State([scriptblock]$condition,[string]$reason){for($i=0;$i -lt 20;$i++){if(&$condition){return};Start-Sleep -Milliseconds 100};throw $reason}

function Entries {if(!(Test-Path (Join-Path $dir events))){return @()};return @(Get-ChildItem -LiteralPath (Join-Path $dir events) -Filter '*.json' | ForEach-Object { (Get-Content $_.FullName -Raw -Encoding UTF8 | ConvertFrom-Json).Changes } | ForEach-Object { $_.Data })}
function Keys([string]$s,[int]$ms=250){$w.SendKeys($s);Start-Sleep -Milliseconds $ms}
try{
 Set-TestTheme 1
 $app=Start-Process -FilePath $Exe -PassThru
 $w=New-Object -ComObject WScript.Shell
 $alive=$false
 for($i=0;$i -lt 100;$i++){Start-Sleep -Milliseconds 200;$app.Refresh();if($app.HasExited){throw "Application exited during startup: $($app.ExitCode)"};if($app.MainWindowHandle -ne 0 -and $app.MainWindowTitle -like '*Folio*'){$hwnd=$app.MainWindowHandle;$alive=$true;break}}
 if(!$alive){throw 'No Folio main window'}
 if(!($w.AppActivate($app.Id))){throw 'Session has no foreground desktop'}
 Start-Sleep -Milliseconds 350
 Keys '^l' 400;Set-Clipboard -Value '测试销售甲';Keys '^v';Keys '{ENTER}' 550
 Keys '^n' 150;Keys 'smoke-task';Keys '{ENTER}' 700
 $entries=Entries
 $ls=@($entries|Where-Object {$_.Kind -eq 'list' -and $_.Title -eq '测试销售甲'})
 $tsk=@($entries|Where-Object {$_.Kind -eq 'task' -and $_.Title -eq 'smoke-task'})
 if($ls.Count -ne 1 -or $tsk.Count -ne 1 -or $tsk[0].List -ne $ls[0].ID){throw "GUI failed to create list/task: lists=$($ls.Count) tasks=$($tsk.Count)"}
 # Native chooser and real import confirmation.
 $csv=Join-Path $dir 'fixture.csv';[IO.File]::WriteAllText($csv,"id,title,list,done`r`n001,import-one,测试销售乙,false`r`n")
 Keys '^o' 600;Keys $csv;Keys '{ENTER}' 600;Keys '{ENTER}' 700
 if(!(Entries|Where-Object {$_.Kind -eq 'task' -and $_.Title -eq 'import-one'})){throw 'Native import did not persist CSV task'}
 # Click the actual narrow hamburger to show navigation, then quick-search.
 [void][CaptureFolio]::SetWindowPos($hwnd,[IntPtr]::Zero,20,20,485,686,0x14);Start-Sleep -Milliseconds 400
 $r=New-Object 'CaptureFolio+R';[void][CaptureFolio]::GetWindowRect($hwnd,[ref]$r)
 [void][CaptureFolio]::SetCursorPos($r.L+44,$r.T+58);[CaptureFolio]::mouse_event(2,0,0,0,[UIntPtr]::Zero);[CaptureFolio]::mouse_event(4,0,0,0,[UIntPtr]::Zero);Start-Sleep -Milliseconds 350
 Keys '^k' 300;Keys '^a';Keys '{BACKSPACE}';Keys '{ENTER}' 550
 Keys '^n' 100
 foreach($name in @('核对演示图纸尺寸','确认样件交付时间','复核模拟报价版本','确认演示订单的尺寸、数量、包装方式以及最终交付时间，等待模拟审批通过后再提交')){Set-Clipboard -Value $name;Keys '^v' 90;Keys '{ENTER}' 250}
 $todayEntries=@(Entries|Where-Object {$_.Kind -eq 'task' -and $_.Title -eq '核对演示图纸尺寸' -and $_.Day})
 if($todayEntries.Count -ne 1 -or $todayEntries[0].List -ne $ls[0].ID){throw 'My Day or salesperson destination not persisted'}
 # Click native bottom category selector and choose the second synthetic salesperson.
 [void][CaptureFolio]::GetWindowRect($hwnd,[ref]$r)
 [void][CaptureFolio]::SetCursorPos($r.Rt-81,$r.B-43);[CaptureFolio]::mouse_event(2,0,0,0,[UIntPtr]::Zero);[CaptureFolio]::mouse_event(4,0,0,0,[UIntPtr]::Zero);Start-Sleep -Milliseconds 350
 Keys '{HOME}';Keys '{DOWN}';Keys '{DOWN}';Keys '{ENTER}' 300
 foreach($name in @('检查样品数量','整理包装清单','准备演示交接记录')){Set-Clipboard -Value $name;Keys '^v' 90;Keys '{ENTER}' 250}
 $second=@(Entries|Where-Object {$_.Kind -eq 'list' -and $_.Title -eq '测试销售乙'})
 $third=@(Entries|Where-Object {$_.Kind -eq 'task' -and $_.Title -eq '准备演示交接记录' -and $_.Day})
 if($second.Count -ne 1 -or $third.Count -ne 1 -or $third[0].List -ne $second[0].ID){throw 'Bottom category selector did not assign correct salesperson'}
 # Star and round completion buttons are real clickable regions. At narrow layout
 # first task begins ~150px under window top. Search known title by selecting list row via click.
 [void][CaptureFolio]::SetWindowPos( $hwnd,[IntPtr]::Zero,20,20,485,686,0x14)
 Start-Sleep -Milliseconds 400
 Capture 'folio-windows-light-beforeclick.png' 485 686 $false
 $point=[CaptureFolio]::FirstRowPoint( $hwnd,$true);Write-Output "Star hit at $($point.X),$($point.Y)"
 [void][CaptureFolio]::SetCursorPos($point.X,$point.Y);[CaptureFolio]::mouse_event(2,0,0,0,[UIntPtr]::Zero);[CaptureFolio]::mouse_event(4,0,0,0,[UIntPtr]::Zero);Start-Sleep -Milliseconds 450
 if(!(Entries|Where-Object {$_.Priority -eq 'high'})){throw 'Clicking star did not save importance'}
 $point=[CaptureFolio]::FirstRowPoint( $hwnd,$false)
 [void][CaptureFolio]::SetCursorPos($point.X,$point.Y);[CaptureFolio]::mouse_event(2,0,0,0,[UIntPtr]::Zero);[CaptureFolio]::mouse_event(4,0,0,0,[UIntPtr]::Zero);Start-Sleep -Milliseconds 450
 if(!(Entries|Where-Object {$_.Done -eq $true})){throw 'Clicking round control did not save completion'}
 Capture 'folio-windows-light-narrow.png' 485 686 $false
 $app.Refresh()
 Switch-Theme 0
 Capture 'folio-windows-dark-narrow.png' 485 686 $true
 Capture 'folio-windows-dark-wide.png' 980 700 $true
 Switch-Theme 1
 Capture 'folio-windows-light-wide.png' 980 700 $false
 # Native non-client hit test paths: system menu, drag, minimize, maximize,
 # close remain system-owned, and actual max/restore works across theme changes.
 # WS_CAPTION, WS_SYSMENU, WS_THICKFRAME, WS_MINIMIZEBOX, WS_MAXIMIZEBOX.
 if(([CaptureFolio]::WindowStyle($hwnd,-16) -band 0x00cf0000) -ne 0x00cf0000){throw 'Native titlebar/resizable window style missing'}
 foreach($hit in @(2,3,8,9,20)){ $p=Hit-Point $hit;Write-Output "Native hit $hit at $($p[0]),$($p[1])" }
 $normal=Bounds $hwnd
 $cap=Hit-Point 2
 [void][CaptureFolio]::SetCursorPos($cap[0],$cap[1]);Start-Sleep -Milliseconds 100
 [CaptureFolio]::mouse_event(2,0,0,0,[UIntPtr]::Zero);Start-Sleep -Milliseconds 100
 [void][CaptureFolio]::SetCursorPos($cap[0]+15,$cap[1]+15);Start-Sleep -Milliseconds 300
 [CaptureFolio]::mouse_event(4,0,0,0,[UIntPtr]::Zero);Start-Sleep -Milliseconds 300
 $moved=Bounds $hwnd
 if($moved.L -eq $normal.L -and $moved.T -eq $normal.T){throw 'Native caption drag did not move window'}
 [void][CaptureFolio]::SetWindowPos($hwnd,[IntPtr]::Zero,$normal.L,$normal.T,0,0,0x15);Start-Sleep -Milliseconds 200
 Assert-Bounds $normal (Bounds $hwnd)
 Click-Point (Caption-ButtonPoint 1)
 Wait-State {[CaptureFolio]::IsZoomed($hwnd)} 'Native maximize caption button failed'
 Switch-Theme 0
 Capture 'folio-windows-dark-maximized.png' 0 0 $true
 if(![CaptureFolio]::IsZoomed($hwnd)){throw 'Theme change lost maximized state'}
 Switch-Theme 1
 Capture 'folio-windows-light-maximized.png' 0 0 $false
 Click-Point (Caption-ButtonPoint 1)
 Wait-State {!([CaptureFolio]::IsZoomed($hwnd))} 'Native restore caption button failed'
 Start-Sleep -Milliseconds 650
 Assert-Bounds $normal (Bounds $hwnd)
 Click-Point (Caption-ButtonPoint 0)
 Wait-State {[CaptureFolio]::IsIconic($hwnd)} 'Native minimize caption button failed'
 [void][CaptureFolio]::ShowWindow($hwnd,9)
 Wait-State {!([CaptureFolio]::IsIconic($hwnd))} 'Native restore after minimize failed'
 if(!$w.AppActivate($app.Id)){throw 'Cannot reactivate native app'}
 Start-Sleep -Milliseconds 350
 Keys '% ' 350
 Wait-State {[CaptureFolio]::HasSystemMenu($hwnd)} 'Alt+Space native system menu did not open'
 Keys '{ESC}' 250
 # Double click the normal titlebar (Win32 DefWindowProc handles this natively).
 $cap=Hit-Point 2
 [void][CaptureFolio]::SetCursorPos($cap[0],$cap[1]);Start-Sleep -Milliseconds 100
 for($i=0;$i -lt 2;$i++){[CaptureFolio]::mouse_event(2,0,0,0,[UIntPtr]::Zero);[CaptureFolio]::mouse_event(4,0,0,0,[UIntPtr]::Zero);Start-Sleep -Milliseconds 80}
 Wait-State {[CaptureFolio]::IsZoomed($hwnd)} 'Native caption double-click failed'
 Click-Point (Caption-ButtonPoint 1)
 Wait-State {!([CaptureFolio]::IsZoomed($hwnd))} 'Native restore after double click failed'
 Start-Sleep -Milliseconds 650
 Write-Output 'PASS: real caption dark/light at fixed size and maximized; native titlebar drag, buttons, double-click, and Alt+Space system menu.'
 if($Screenshot){Copy-Item 'folio-windows-dark-narrow.png' $Screenshot -Force}
 $app.Refresh()
 $moduleNames=@($app.Modules|ForEach-Object {$_.ModuleName})
 $bad=@($moduleNames|Where-Object {$_ -match '(?i)(WebView2|libcef|electron|Qt[56]WebEngine|mshtml\.dll)'})
 $children=@(Get-CimInstance Win32_Process -Filter ("ParentProcessId="+$app.Id) | ForEach-Object {$_.Name})
 if($bad.Count -or $children.Count){throw ("Unexpected browser module/child process: "+($bad -join ',')+' '+($children -join ','))}
 $samples=@(1..5|ForEach-Object {Start-Sleep -Milliseconds 600;$app.Refresh();[pscustomobject]@{workingSetMiB=[math]::Round($app.WorkingSet64/1MB,2);privateMiB=[math]::Round($app.PrivateMemorySize64/1MB,2)}})
 [ordered]@{os=[Environment]::OSVersion.VersionString;scenario='Nine synthetic tasks including Chinese titles and a long title; light wide after live theme and layout changes';samples=$samples;browserModules=$bad;childProcesses=$children} | ConvertTo-Json -Depth 4 | Set-Content -Encoding utf8 folio-windows-metrics.json
 Write-Output ("PASS: native GUI, quick list selection, My Day, star, completion, import, light/dark live, wide/narrow. Working set: {0:N1} MiB, private: {1:N1} MiB." -f ($app.WorkingSet64/1MB),($app.PrivateMemorySize64/1MB))

 # Click the real DWM close button, then relaunch using the same isolated local
 # data with explicit dark/light preferences opposite to the system setting.
 Click-Point (Caption-ButtonPoint 2)
 if(!$app.WaitForExit(3500)){throw 'Native close caption button failed'}
 $hwnd=[IntPtr]::Zero
 foreach($entry in @(@('dark',1,$true),@('light',0,$false))){
  $mode=$entry[0];Set-TestTheme ([int]$entry[1])
  [IO.File]::WriteAllText((Join-Path $dir 'appearance.json'),('{"Theme":"'+$mode+'"}'))
  $app=Start-Process -FilePath $Exe -PassThru
  for($i=0;$i -lt 80;$i++){Start-Sleep -Milliseconds 125;$app.Refresh();if($app.HasExited){throw 'App exited on explicit-theme launch'};if($app.MainWindowHandle -ne 0){$hwnd=$app.MainWindowHandle;break}}
  if($hwnd -eq [IntPtr]::Zero -or !$w.AppActivate($app.Id)){throw 'Explicit-theme app did not activate'}
  Start-Sleep -Milliseconds 400
  Capture ("folio-windows-explicit-"+$mode+".png") 485 686 ([bool]$entry[2])
  if(!(Entries|Where-Object {$_.Title -eq '核对演示图纸尺寸'})){throw 'Relaunch did not preserve work data'}
  Click-Point (Caption-ButtonPoint 2)
  if(!$app.WaitForExit(3500)){throw 'Close after explicit theme test failed'}
  $hwnd=[IntPtr]::Zero
 }
 Write-Output 'PASS: persisted explicit dark and light override opposite Windows theme; raw DWM caption correct; native close/relaunch preserved tasks.'
}finally{
 if($app -and !$app.HasExited){$null=$app.CloseMainWindow();$null=$app.WaitForExit(2500);if(!$app.HasExited){$app.Kill()}}
 if($null -ne $prevTheme){Set-TestTheme $prevTheme}else{Remove-ItemProperty -Path $themeKey -Name AppsUseLightTheme -ErrorAction SilentlyContinue}
 $env:FOLIO_HOME=$previous
 if(Test-Path $dir){Remove-Item -LiteralPath $dir -Recurse -Force}
}
