# Export locked Buf dependencies for the bundled GoLand Protocol Buffers plugin.
# This does not generate Go code or update buf.lock.
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$backend = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..\..')).Path
$api = Join-Path $backend 'api'
$sources = Join-Path $api 'protos'
$deps = Join-Path $backend 'build\goland\proto-deps'
$tempRoot = [IO.Path]::GetTempPath()
$temp = Join-Path $tempRoot ('rarcms-buf-' + [Guid]::NewGuid().ToString('N'))

Push-Location -LiteralPath $api
try {
    # A normal export includes project files. Keep just the external imports
    # so that GoLand always navigates to the editable project sources.
    buf export . --output $temp
    if ($LASTEXITCODE -ne 0) { throw 'buf export failed. Check your Buf cache and access to buf.build.' }
    $count = 0
    foreach ($file in Get-ChildItem -LiteralPath $temp -Filter '*.proto' -File -Recurse) {
        $relative = $file.FullName.Substring($temp.Length + 1)
        if (Test-Path -LiteralPath (Join-Path $sources $relative)) { continue }
        $target = Join-Path $deps $relative
        [IO.Directory]::CreateDirectory((Split-Path -Parent $target)) | Out-Null
        Copy-Item -LiteralPath $file.FullName -Destination $target -Force
        $count++
    }
    Write-Host "Exported $count external proto files to $deps"
} finally {
    Pop-Location
    if (Test-Path -LiteralPath $temp -PathType Container) {
        $dir = Get-Item -LiteralPath $temp
        if ($dir.FullName -eq $temp -and $dir.Parent.FullName -eq $tempRoot.TrimEnd('\') -and
            $dir.Name -match '^rarcms-buf-[0-9a-f]{32}$' -and !($dir.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
            Remove-Item -LiteralPath $dir.FullName -Recurse -Force
        }
    }
}

$idea = Join-Path (Split-Path -Parent $backend) '.idea'
$settings = Join-Path $idea 'protoeditor.xml'
if (!(Test-Path -LiteralPath $settings)) {
    [IO.Directory]::CreateDirectory($idea) | Out-Null
    $xml = @'
<?xml version="1.0" encoding="UTF-8"?>
<project version="4">
  <component name="ProtobufLanguageSettings">
    <option name="importPathEntries">
      <list>
        <ImportPathEntry>
          <option name="location" value="file://$PROJECT_DIR$/backend/api/protos" />
        </ImportPathEntry>
        <ImportPathEntry>
          <option name="location" value="file://$PROJECT_DIR$/backend/build/goland/proto-deps" />
        </ImportPathEntry>
      </list>
    </option>
  </component>
</project>
'@
    [IO.File]::WriteAllText($settings, $xml, [Text.UTF8Encoding]::new($false))
    Write-Host "Created $settings"
} else {
    Write-Host "Preserved existing $settings"
}
Write-Host "GoLand > Languages & Frameworks > Protocol Buffers > Import Paths:"
Write-Host "  $sources"
Write-Host "  $deps"
