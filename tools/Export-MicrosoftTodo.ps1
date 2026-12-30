# SPDX-License-Identifier: MPL-2.0
# Runs in the user's own terminal. Read-only: never changes Microsoft 365.
param([string]$Out=(Join-Path (Get-Location) ("Microsoft-Todo-"+(Get-Date -Format yyyyMMdd-HHmmss)+".json")),[string]$TenantId="organizations",[string]$ClientId="")
$ErrorActionPreference="Stop"
if(Test-Path -LiteralPath $Out){throw "Output exists. Pick a new file."}
if(-not (Get-Module -ListAvailable Microsoft.Graph.Authentication)){throw "Install the official module first: Install-Module Microsoft.Graph.Authentication -Scope CurrentUser"}
Import-Module Microsoft.Graph.Authentication
$auth=@{Scopes=@("Tasks.Read");TenantId=$TenantId;ContextScope="Process";UseDeviceCode=$true;NoWelcome=$true}
if($ClientId){$auth.ClientId=$ClientId}
function Read-Pages([string]$Uri){
  $visited=@{}
  while($Uri){
    $u=[uri]$Uri
    if($u.Scheme -ne "https" -or $u.Host -ne "graph.microsoft.com" -or $u.UserInfo -or $u.Port -ne 443){throw "Unexpected pagination host"}
    if($visited[$Uri]){throw "Pagination loop"};$visited[$Uri]=$true
    $page=Invoke-MgGraphRequest -Method GET -Uri $Uri -OutputType PSObject
    if($null -eq $page.value){throw "Incomplete Graph response"}
    foreach($v in $page.value){$v}
    $Uri=$page.'@odata.nextLink'
  }
}
$tmp=$Out+".partial-"+[guid]::NewGuid().ToString("N")
try{
  Connect-MgGraph @auth | Out-Null
  $lists=@(Read-Pages 'https://graph.microsoft.com/v1.0/me/todo/lists')
  foreach($list in $lists){
    $lid=[uri]::EscapeDataString($list.id)
    $base="https://graph.microsoft.com/v1.0/me/todo/lists/$lid/tasks"
    $tasks=@(Read-Pages $base)
    foreach($task in $tasks){
      $tid=[uri]::EscapeDataString($task.id)
      $steps=@(Read-Pages "$base/$tid/checklistItems")
      $task | Add-Member -Force -NotePropertyName checklistItems -NotePropertyValue $steps
    }
    $list | Add-Member -Force -NotePropertyName tasks -NotePropertyValue $tasks
    Write-Host ("{0}: {1} tasks" -f $list.displayName,$tasks.Count)
  }
  $json=([ordered]@{format="folio-ms-todo/1";exportedAt=[datetime]::UtcNow.ToString("o");lists=$lists}|ConvertTo-Json -Depth 60)
  [IO.File]::WriteAllText($tmp,$json,(New-Object Text.UTF8Encoding($false)))
  [IO.File]::Move($tmp,$Out)
  Write-Host "Backup ready: $Out"
} finally {
  if(Test-Path -LiteralPath $tmp){Remove-Item -LiteralPath $tmp}
  Disconnect-MgGraph -ErrorAction SilentlyContinue | Out-Null
}
