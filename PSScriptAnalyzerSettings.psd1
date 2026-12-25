@{
    Severity     = @('Error', 'Warning')
    ExcludeRules = @(
        'PSAvoidUsingWriteHost'                        # interactive console tool: coloured output is the UI
        'PSUseApprovedVerbs'                           # Step-* names map 1:1 to menu steps
        'PSUseSingularNouns'
        'PSUseShouldProcessForStateChangingFunctions'  # -Preview is the dry-run switch
        'PSAvoidUsingPositionalParameters'
    )
}
