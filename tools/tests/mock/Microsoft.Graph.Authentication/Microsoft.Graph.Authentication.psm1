function Connect-MgGraph { param($Scopes,$TenantId,$ContextScope,[switch]$UseDeviceCode,[switch]$NoWelcome,$ClientId) if($Scopes -ne 'Tasks.Read' -or !$UseDeviceCode){throw 'wrong auth scope'} }
function Disconnect-MgGraph {}
function Invoke-MgGraphRequest { param($Method,$Uri,$OutputType)
 if($Method -ne 'GET'){throw 'non-read request'}
 $u=[string]$Uri
 if($env:FOLIO_MOCK_LOOP -eq '1'){return [pscustomobject]@{value=@();'@odata.nextLink'=$u}}
 if($env:FOLIO_MOCK_HOST -eq '1'){return [pscustomobject]@{value=@();'@odata.nextLink'='https://example.com/evil'}}
 switch -Wildcard ($u) {
 'https://graph.microsoft.com/v1.0/me/todo/lists' {return [pscustomobject]@{value=@([pscustomobject]@{id='sales/1';displayName='销售甲'});'@odata.nextLink'='https://graph.microsoft.com/v1.0/me/todo/lists?page=2'}}
 'https://graph.microsoft.com/v1.0/me/todo/lists?page=2' {return [pscustomobject]@{value=@([pscustomobject]@{id='sales2';displayName='销售乙'})}}
 '*/lists/sales%2F1/tasks' {return [pscustomobject]@{value=@([pscustomobject]@{id='t1';title='报价';status='completed';body=@{content='测试备注';contentType='text'}});'@odata.nextLink'='https://graph.microsoft.com/v1.0/me/todo/lists/sales%2F1/tasks?page=2'}}
 '*/lists/sales%2F1/tasks?page=2' {return [pscustomobject]@{value=@([pscustomobject]@{id='t2';title='审图';status='notStarted'})}}
 '*/lists/sales2/tasks' {return [pscustomobject]@{value=@()}}
 '*/tasks/t1/checklistItems' {return [pscustomobject]@{value=@([pscustomobject]@{displayName='复核';isChecked=$true});'@odata.nextLink'='https://graph.microsoft.com/v1.0/me/todo/lists/sales%2F1/tasks/t1/checklistItems?page=2'}}
 '*/tasks/t1/checklistItems?page=2' {return [pscustomobject]@{value=@([pscustomobject]@{displayName='签字';isChecked=$false})}}
 '*/tasks/t2/checklistItems' {return [pscustomobject]@{value=@()}}
 '*/linkedResources' {return [pscustomobject]@{value=@()}}
 default {throw "Unexpected URL: $u"}
 }
}
Export-ModuleMember -Function *
