# Synthetic Graph pages only. No network connection, sign-in or access to real data.
$ErrorActionPreference='Stop'
$orig=$env:PSModulePath
$env:PSModulePath=(Join-Path $PSScriptRoot 'mock')+[IO.Path]::PathSeparator+$orig
$dest=Join-Path ([IO.Path]::GetTempPath()) ('folio-export-fixture-'+[guid]::NewGuid().ToString('N')+'.json')
try{
 & (Join-Path $PSScriptRoot '../Export-MicrosoftTodo.ps1') -Out $dest
 $obj=Get-Content -Raw -LiteralPath $dest -Encoding UTF8|ConvertFrom-Json
 if($obj.format -ne 'folio-ms-todo/1' -or $obj.lists.Count -lt 2){throw 'Missing list pages'}
 $tasks=@($obj.lists|ForEach-Object{$_.tasks}|Where-Object{$_})
 if($tasks.Count -lt 2 -or !($tasks|Where-Object{$_.checklistItems.Count -gt 0})){throw 'Missing tasks or checklist'}
 Write-Output 'PASS: E5 export helper on synthetic paginated responses.'
}finally{$env:PSModulePath=$orig;if(Test-Path $dest){Remove-Item -LiteralPath $dest}}
