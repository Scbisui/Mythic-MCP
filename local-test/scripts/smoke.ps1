param(
  [string]$HostAddr = '127.0.0.1',
  [int]$Port = 3333
)

$ErrorActionPreference = 'Stop'

$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$script = Join-Path $here 'call_mcp_tool.py'
$url = "http://${HostAddr}:${Port}/mcp"

& python $script --url $url --tool mythic_is_authenticated
if ($LASTEXITCODE -ne 0) {
  exit $LASTEXITCODE
}
