#requires -Version 5.1

<#
.SYNOPSIS
  Measures background load and CS2 frame times, and compares before with after. Changes no setting.
.DESCRIPTION
  Measures before and after, so that you see numbers instead of promises. Changes no setting. How to do it fairly: docs\BENCHMARKING.md

  Background load (processes, services, RAM, CPU, GPU, interrupts, router ping, boot time). Not FPS.
    Benchmark.ps1 -Save before                       about a minute; restart and wait 5 minutes first. Again after another
                                                     restart: one entry per boot, and 3 boots on each side are needed
    Benchmark.ps1 -Compare before,after [-Html]

  CS2 frame times
    Benchmark.ps1 -ImportFrames run1.csv,run2.csv -Name before      files of PresentMon or CapFrameX (CSV, JSON), or console.log
    Benchmark.ps1 -ImportFrames console.log -Last 3 -Name before    only the last 3 results in the log
    Benchmark.ps1 -ImportText "[VProf] FPS: Avg=517.3, P1=183.5" -Name before     the line CS2 prints after a benchmark map
    Benchmark.ps1 -Capture -PresentMonPath <PresentMon.exe> -Name before [-Seconds 60] [-Delay 10]
                                                     with your own copy of PresentMon, offline only, not on FACEIT
    Benchmark.ps1 -CompareFrames before,after [-Html]
    -DisplayedOnly  count only frames that reached the screen     -Replace  start the set again

    Benchmark.ps1 -List                              what you have measured (also without any parameter)

  -Html writes one report file, to the folder reports in %LOCALAPPDATA%\Zazzop-CS2 or to -OutputFolder.
#>
[CmdletBinding(DefaultParameterSetName = 'List')]
param(
    [Parameter(ParameterSetName = 'Save', Mandatory)][string]$Save,
    [Parameter(ParameterSetName = 'Save')][ValidateRange(1, 60)][int]$Windows = 12,
    [Parameter(ParameterSetName = 'Compare', Mandatory)][string[]]$Compare,
    [Parameter(ParameterSetName = 'ImportFrames', Mandatory)][string[]]$ImportFrames,
    [Parameter(ParameterSetName = 'ImportText', Mandatory)][string]$ImportText,
    [Parameter(ParameterSetName = 'CompareFrames', Mandatory)][string[]]$CompareFrames,
    [Parameter(ParameterSetName = 'Capture', Mandatory)][switch]$Capture,
    [Parameter(ParameterSetName = 'Capture', Mandatory)][string]$PresentMonPath,
    [Parameter(ParameterSetName = 'ImportFrames', Mandatory)][Parameter(ParameterSetName = 'ImportText', Mandatory)][Parameter(ParameterSetName = 'Capture', Mandatory)][string]$Name,
    [Parameter(ParameterSetName = 'ImportFrames')][int]$Last,
    [Parameter(ParameterSetName = 'ImportFrames')][switch]$DisplayedOnly,
    [Parameter(ParameterSetName = 'ImportFrames')][Parameter(ParameterSetName = 'ImportText')][switch]$Replace,
    [Parameter(ParameterSetName = 'Save')][Parameter(ParameterSetName = 'Capture')][int]$Seconds,   # one of the -Windows parts (5), or the whole capture (60)
    [Parameter(ParameterSetName = 'Capture')][int]$Delay = 10,
    [Parameter(ParameterSetName = 'Compare')][Parameter(ParameterSetName = 'CompareFrames')][switch]$Html,
    [Parameter(ParameterSetName = 'Compare')][Parameter(ParameterSetName = 'CompareFrames')][string]$OutputFolder,
    [Parameter(ParameterSetName = 'List')][switch]$List
)
if ($PSVersionTable.PSEdition -ne 'Core' -and ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    # Not from Documents: every program of the user can put a module there, and here it would run as administrator.
    $env:PSModulePath = "$PSHOME\Modules;$([Environment]::GetFolderPath('ProgramFiles'))\WindowsPowerShell\Modules"
}
Import-Module ([WildcardPattern]::Escape((Join-Path $PSScriptRoot '..\src\ZazzopCS2.psm1'))) -Force -DisableNameChecking

# "powershell -File" passes "a,b" as one text.
function Split-Names([string[]]$Text) {
    $names = @($Text -split ',' | ForEach-Object { $_.Trim() } | Where-Object { $_ })
    if ($names.Count -ne 2) { throw 'Give two names, for example: before,after' }
    $names
}
function Get-ReportPath([string]$Kind, [bool]$Wanted, [string]$Folder) {
    if (-not $Wanted -and -not $Folder) { return '' }
    $path = Get-CsReportFile $Kind
    if ($Folder) { Join-Path $Folder (Split-Path $path -Leaf) } else { $path }
}

switch ($PSCmdlet.ParameterSetName) {
    'Save' { Save-CsSnapshot -Name $Save -Windows $Windows -Seconds $(if ($Seconds) { $Seconds } else { 5 }) }
    'Compare' { $n = @(Split-Names $Compare); Compare-CsSnapshot -Before $n[0] -After $n[1] -Html (Get-ReportPath 'load' $Html $OutputFolder) }
    'ImportFrames' {
        $files = @(foreach ($f in $ImportFrames) { if (Test-Path -LiteralPath $f) { $f } else { $f -split ',' | ForEach-Object { $_.Trim() } | Where-Object { $_ } } })
        Import-CsFrames -File $files -Name $Name -Last $Last -DisplayedOnly:$DisplayedOnly -Replace:$Replace
    }
    'ImportText' { Import-CsFrames -Text $ImportText -Name $Name -Replace:$Replace }
    'CompareFrames' { $n = @(Split-Names $CompareFrames); Compare-CsFrames -Before $n[0] -After $n[1] -Html (Get-ReportPath 'frames' $Html $OutputFolder) }
    'Capture' { if ($Capture) { Start-CsFrameCapture -PresentMonPath $PresentMonPath -Name $Name -Seconds $(if ($Seconds) { $Seconds } else { 60 }) -Delay $Delay } }
    default { if (-not $List) { Write-Host '  Measure: -Save <name>. CS2: -ImportFrames <file> -Name <name>. All commands: Get-Help .\scripts\Benchmark.ps1' }; Show-CsBenchmarkList }
}
