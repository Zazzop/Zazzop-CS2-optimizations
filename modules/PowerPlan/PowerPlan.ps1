# Power plan.
Register-CsStep 'PowerPlan' 70 'Power plan'

function Step-PowerPlan($C, $O) {
    Write-Step 'Power plan'
    Write-Skip 'left as it is'
}
