# Optional frame time capture with the user's own copy of PresentMon. This tool never downloads it.
# Options checked in https://github.com/GameTechDev/PresentMon/blob/main/README-ConsoleApplication.md (2.6.1).

$script:PresentMonSession = 'ZazzopCs2'

# Throws unless the file is signed by Intel, who publishes PresentMon.
function Confirm-CsPresentMon([string]$Path) {
    $s = Get-AuthenticodeSignature -LiteralPath $Path
    $signer = if ($s.SignerCertificate) { $s.SignerCertificate.GetNameInfo('SimpleName', $false) } else { 'nobody' }
    Write-Host "  $(Split-Path $Path -Leaf): signature $($s.Status), signed by $signer"
    if ("$($s.Status)" -ne 'Valid' -or $signer -ne 'Intel Corporation') {
        throw 'This file is not started: PresentMon carries a valid signature of Intel Corporation. It is published at https://github.com/GameTechDev/PresentMon/releases'
    }
}

# --v1_metrics: gives MsBetweenPresents and Dropped in every 2.x version. The default columns changed several times.
function Get-CsPresentMonArguments([string]$OutFile, [int]$Seconds, [int]$Delay) {
    "--process_name cs2.exe --output_file `"$OutFile`" --delay $Delay --timed $Seconds --terminate_after_timed --no_console_stats --v1_metrics --session_name $script:PresentMonSession"
}

function Start-CsFrameCapture {
    <# Records the frame times of a running cs2.exe with PresentMon for -Seconds and adds them to the set -Name. #>
    [CmdletBinding()]
    param(
        [Parameter(Mandatory)][string]$PresentMonPath, [Parameter(Mandatory)][string]$Name,
        [ValidateRange(10, 600)][int]$Seconds = 60, [ValidateRange(0, 120)][int]$Delay = 10
    )
    [void](Get-CsFrameSetFile $Name)   # a bad name fails before the capture, not after it
    $exe = [IO.Path]::GetFullPath($ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($PresentMonPath))
    if (-not [IO.File]::Exists($exe) -or [IO.Path]::GetExtension($exe) -ne '.exe') { throw "PresentMon not found: $exe" }
    Write-Step 'Frame time capture'
    Write-Bad 'Offline only: a benchmark map or a local game. We found no statement of FACEIT on whether PresentMon is allowed, so do not run it while you play there.'
    # Held open without write access for others, so that the file that was checked is the file that runs.
    $lock = [IO.File]::Open($exe, [IO.FileMode]::Open, [IO.FileAccess]::Read, [IO.FileShare]::Read)
    $csv = Join-Path ([IO.Path]::GetTempPath()) "zazzop-cs2-frames-$([guid]::NewGuid().ToString('N')).csv"
    try {
        Confirm-CsPresentMon $exe
        if (-not @(Get-Process -Name cs2 -ErrorAction SilentlyContinue).Count) { throw 'CS2 is not running. Start it, load the map, then run this again.' }
        Write-Host "  Go back to the game: the capture starts in $Delay s and takes $Seconds s." -ForegroundColor White
        $p = Start-Process -FilePath $exe -ArgumentList (Get-CsPresentMonArguments $csv $Seconds $Delay) -PassThru -WindowStyle Hidden -ErrorAction Stop
        [void]$p.Handle   # without this, 5.1 does not know the exit code later
        if (-not $p.WaitForExit(1000 * ($Seconds + $Delay + 30))) {
            $p.Kill()
            # Its trace session goes on without it until somebody ends it.
            $stop = Start-Process -FilePath $exe -ArgumentList "--terminate_existing_session --session_name $script:PresentMonSession" -PassThru -WindowStyle Hidden -ErrorAction Stop
            [void]$stop.WaitForExit(10000)
            throw 'PresentMon did not end by itself and was stopped'
        }
        if ($p.ExitCode) { throw "PresentMon ended with code $($p.ExitCode). It needs administrator rights, or an account in the group Performance Log Users" }
        if (-not [IO.File]::Exists($csv)) { throw 'PresentMon wrote no file: no frame of cs2.exe was seen' }
        Import-CsFrames -File $csv -Name $Name
    } finally {
        $lock.Dispose()
        if ([IO.File]::Exists($csv)) { [IO.File]::Delete($csv) }
    }
}
