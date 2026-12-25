# CPU: scheduler related settings that are documented.
Register-CsStep 'CPU' 60 'CPU scheduling settings'

function Step-CPU($C, $O) {
    Write-Step 'CPU'
    New-CsRegChanges @(Get-CsTierItems $C.CPU $O 'Registry')
}
