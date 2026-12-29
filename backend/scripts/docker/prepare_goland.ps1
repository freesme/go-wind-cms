# Generate local copies only. Keep the deployment YAML unchanged.
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$backend = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$project = Split-Path -Parent $backend
$module = Split-Path -Leaf $project
$runDir = Join-Path $project '.idea\runConfigurations'
$localDir = Join-Path $backend 'build\goland'
$utf8 = [Text.UTF8Encoding]::new($false)
[IO.Directory]::CreateDirectory($runDir) | Out-Null
[IO.Directory]::CreateDirectory($localDir) | Out-Null

# Keep the same local encryption key across restarts and all three services.
$keyFile = Join-Path $localDir 'encryption.key'
if (!(Test-Path -LiteralPath $keyFile)) {
    $bytes = New-Object byte[] 32
    $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
    [IO.File]::WriteAllText($keyFile, [BitConverter]::ToString($bytes).Replace('-', ''), $utf8)
}
$key = [IO.File]::ReadAllText($keyFile)
if ($key -notmatch '^[a-f0-9]{64}$') { throw "Invalid local key in $keyFile" }

$replacements = @{
    'host=postgres port=5432' = 'host=127.0.0.1 port=35432'
    'redis:6379' = '127.0.0.1:36379'
    'localhost:2379' = '127.0.0.1:32379'
    'localhost:9200' = '127.0.0.1:39200'
    '127.0.0.1:9000' = '127.0.0.1:39000'
    'localhost:4317' = '127.0.0.1:34317'
    'jaeger:4317' = '127.0.0.1:34317'
    'addr: "0.0.0.0:' = 'addr: "127.0.0.1:'
    'addr: ":' = 'addr: "127.0.0.1:'
}
$members = foreach ($name in 'Core', 'Admin', 'App') {
    $service = $name.ToLowerInvariant()
    $dest = Join-Path $localDir $service
    [IO.Directory]::CreateDirectory($dest) | Out-Null
    foreach ($file in Get-ChildItem "$backend\app\$service\service\configs" -File -Filter '*.yaml') {
        $yaml = [IO.File]::ReadAllText($file.FullName)
        foreach ($from in $replacements.Keys) {
            $yaml = $yaml.Replace($from, $replacements[$from])
        }
        [IO.File]::WriteAllText((Join-Path $dest $file.Name), $yaml, $utf8)
    }

    $xml = @"
<component name="ProjectRunConfigurationManager">
  <configuration default="false" name="CMS - $name" type="GoApplicationRunConfiguration" factoryName="Go Application">
    <module name="$module" />
    <working_directory value="`$PROJECT_DIR`$/backend/app/$service/service" />
    <parameters value="--conf ../../../build/goland/$service" />
    <envs>
      <env name="ENCRYPTION_KEY" value="$key" />
      <env name="COLLAB_ADDR" value="127.0.0.1:6602" />
      <env name="GRAPHQL_ADDR" value="127.0.0.1:6702" />
    </envs>
    <kind value="PACKAGE" />
    <package value="go-wind-cms/app/$service/service/cmd/server" />
    <directory value="`$PROJECT_DIR`$/backend/app/$service/service/cmd/server" />
    <method v="2" />
  </configuration>
</component>
"@
    [IO.File]::WriteAllText("$runDir\CMS_$name.xml", $xml, $utf8)
    "    <toRun name=""CMS - $name"" type=""GoApplicationRunConfiguration"" />"
}

$compound = @"
<component name="ProjectRunConfigurationManager">
  <configuration default="false" name="CMS - All" type="CompoundRunConfigurationType">
$($members -join [Environment]::NewLine)
    <method v="2" />
  </configuration>
</component>
"@
[IO.File]::WriteAllText("$runDir\CMS_All.xml", $compound, $utf8)
