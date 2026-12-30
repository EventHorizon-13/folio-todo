$ErrorActionPreference='Stop'
Push-Location $PSScriptRoot
try{
  $env:CGO_ENABLED='0';$env:GOOS='windows';$env:GOARCH='amd64'
  go build -buildvcs=false -mod=vendor -trimpath -ldflags='-s -w -H windowsgui' -o Folio.exe ./cmd/folio
  if($LASTEXITCODE -ne 0){throw "go build failed"}
  Get-FileHash ./Folio.exe -Algorithm SHA256
}finally{Pop-Location}
