& {
    $ErrorActionPreference = 'Stop'
    $base = 'https://download.hiq.earth/cli/fixer/latest'
    $cpu = $env:PROCESSOR_ARCHITEW6432
    if (!$cpu) { $cpu = $env:PROCESSOR_ARCHITECTURE }
    switch ($cpu) {
        'AMD64' { $arch = 'amd64' }
        'ARM64' { $arch = 'arm64' }
        default { throw "Unsupported architecture: $cpu" }
    }

    $archive = "fixer_windows_$arch.zip"
    $dest = Join-Path $env:LOCALAPPDATA 'Programs\Fixer'
    $tmp = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid().ToString()))
    try {
        $zip = Join-Path $tmp.FullName $archive
        Invoke-WebRequest -UseBasicParsing "$base/$archive" -OutFile $zip
        $checksums = Invoke-RestMethod "$base/checksums.txt"
        $hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $zip).Hash
        if ($checksums -notmatch "(?m)^$hash\s+$([regex]::Escape($archive))\r?$") {
            throw "Checksum mismatch for $archive"
        }
        Expand-Archive -LiteralPath $zip -DestinationPath $tmp.FullName
        New-Item -ItemType Directory -Path $dest -Force | Out-Null
        $exe = Join-Path $dest 'fixer.exe'
        $link = Join-Path $dest 'cortex-fixer.exe'
        Copy-Item -LiteralPath (Join-Path $tmp.FullName 'fixer.exe') -Destination $exe -Force
        if (Test-Path -LiteralPath $link) { Remove-Item -LiteralPath $link }
        New-Item -ItemType HardLink -Path $link -Target $exe | Out-Null
    } finally {
        Remove-Item -LiteralPath $tmp.FullName -Recurse -Force
    }

    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    if ($userPath -split ';' -notcontains $dest) {
        [Environment]::SetEnvironmentVariable('Path', "$dest;$userPath", 'User')
    }
    if ($env:Path -split ';' -notcontains $dest) { $env:Path = "$dest;$env:Path" }
    Write-Host "Installed $(& $exe --version) to $dest"
}
