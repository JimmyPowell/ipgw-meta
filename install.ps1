[CmdletBinding()]
param(
    [string]$BundlePath,
    [string]$BundleSha256,
    [string]$Version = $env:IPGW_VERSION,
    [string]$InstallRoot = $env:IPGW_INSTALL_ROOT,
    [string]$BinDir = $env:IPGW_BIN_DIR,
    [switch]$Uninstall
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
Set-StrictMode -Version Latest

$MaximumArchiveBytes = 100MB
$MaximumChecksumBytes = 1MB
$MaximumExpandedBytes = (3 * 64MB) + 4MB + (3 * 64KB)
$MaximumCompressionRatio = 200
$EntryNames = @('ipgw.exe', 'ipgw-meta.exe', 'ipgw-legacy.exe')
$LayoutName = '.ipgw-meta-layout'
$LockName = '.ipgw-meta-lock'
$HistoricalWindowsEntries = @'
# v1.5.0
# ipgw-meta-windows-amd64.zip b6ba6af526b191603055ede4d8ba967085465427285afc88872c1361841f2a2b
windows-amd64 ipgw.exe 2959872 ca2d82a647487f873eafa0a66168843d38c0ffc251f3387d8fbed0830121f069
windows-amd64 ipgw-meta.exe 9036800 c74f92ef05e7a0361d2c81814b28ba70f81e30ca9e7725bb0406c94f94c58b6a
windows-amd64 ipgw-legacy.exe 9036800 b6129c5f7397282c7f26419b93d011da2d373d31a7fb809cedbe3691c3e2b785
# ipgw-meta-windows-arm64.zip 7743275ca20b740d00165fcab55c972bf159d84ec5f3ca76fe33a8792fe12cc5
windows-arm64 ipgw.exe 2789376 9f18858f5fb63906576160548da66716bf2b73742392711cd44aa10acfb1c66a
windows-arm64 ipgw-meta.exe 8274432 81412a5222e4412e1503b13a9409843f2afce1d0eb5f6bd674acd51d99a8992c
windows-arm64 ipgw-legacy.exe 8274432 2a92a45faa9be93dc1ec767b6f7020ace1d3091d76995e4c37e2b7f9714aba06
# v1.5.1
# ipgw-meta-windows-amd64.zip 6539a7b737aa07879956c8bc253fa36697776c4796e552e6ede943e8b3080159
windows-amd64 ipgw.exe 2959872 3cb5d77d016491b19858cb56905268ff44682b112844bac5f282daafa32b453a
windows-amd64 ipgw-meta.exe 9036800 37b08647c18f515d319029ea1c82db53055877abe6356310439af17654d0afee
windows-amd64 ipgw-legacy.exe 9036800 2c2baf41fac73543aa0dd91be7c87634b7d5e2b36777aa282e8e65d98c1e2d7b
# ipgw-meta-windows-arm64.zip 3ac1a7ba15366fd22e71fd989e8469cd1bdefc151c62ed037c5221b56c48052b
windows-arm64 ipgw.exe 2789376 314522b0cef238d7ca76f92b013617a37bb1a0b873ee2e5a17cd08e008aa0154
windows-arm64 ipgw-meta.exe 8274432 78213cfe4e3910395d35c0ab60aaac3c1eff8a911a7a4c779374c1565a485d16
windows-arm64 ipgw-legacy.exe 8274432 e72fe395518e2859d0abc2e9d90264ef7e07ef91cfa42146f10a5e0402ae9933
# v1.5.2
# ipgw-meta-windows-amd64.zip 5262067a2103dd7e74c9a604fa9d2af35cee5e822d99d89e9a3983673a6f96f0
windows-amd64 ipgw.exe 2959872 fcdb7d059681bd1a2e9d00ea225625ce632fad1328fc1284c4879d9656c6b3cc
windows-amd64 ipgw-meta.exe 9036800 58346f5bf1d634a79fc6876cab142ddc484eb79c3fc5b26033cd9d91b76ec5d2
windows-amd64 ipgw-legacy.exe 9036800 298d3f082f45972c39c6220c073b50f41ef6ad2f85333aab94a9354e6c33e90e
# ipgw-meta-windows-arm64.zip ef92e1e934c8a45fbfde655e0119850c751c52e09e8744f00897be2cda08cbcb
windows-arm64 ipgw.exe 2789376 96955bddfdbc8efd698ea9d80355c13bf8023798f16544e1e35b6c0227ba0524
windows-arm64 ipgw-meta.exe 8274432 f03dbd1e567697189dd753bf3b3b53e6dde6ef368227865545dd1495b0c405bd
windows-arm64 ipgw-legacy.exe 8274432 117ed23320cd7588957ff6ac26c6df58e09cd0c80d115de73ab64953974180e4
# v1.6.0
# ipgw-meta-windows-amd64.zip 74a177b98ffa75c249c99fd72556bdd6b2a9c6effccb041289e8059828d1118e
windows-amd64 ipgw.exe 2959872 21d15feddff20301bae8f33e38cd57212980329d0113a2427c7078bfdfa1c59a
windows-amd64 ipgw-meta.exe 9049600 ca7e4b902eaa3070c609e49524ced8c1397fae565cc8bfc2a466e5456da7b44f
windows-amd64 ipgw-legacy.exe 9049600 e2ed709b423b67ac0295160a61630f691562546d74262e18c3b15e332c3886ab
# ipgw-meta-windows-arm64.zip 7dc924a7cad37891619138f5656814d137b565e1f49eb7d3b5ec264040612aa0
windows-arm64 ipgw.exe 2789376 f2f192d5f7be86cddb5cc4cc58c0ebe782dbcfd9534e5affc7bbee731d3da48e
windows-arm64 ipgw-meta.exe 8287232 ab85a0438bcdb2c1d1e18db135f2e8d2dc5744a6fa794febeb6795c4ddc908c9
windows-arm64 ipgw-legacy.exe 8287232 e3e68a676738555326cfb0e0cbf6de8eac68cd7a96626e0e3b79fc4522a9700a
# v1.7.0
# ipgw-meta-windows-amd64.zip 32d4b2c76058d945ce1c7060d82c42675c284d100b20c42ddfe97f8663a9e869
windows-amd64 ipgw.exe 2959872 5d66a123864666f89465bc4d3b4bd9e6f51aa3cdc8d926b123ca8f09a39b47c7
windows-amd64 ipgw-meta.exe 9131520 5f44163a09c5aeff4e922c04ab34470f2fc4622caa488d12b28ee9d8a6142662
windows-amd64 ipgw-legacy.exe 9131520 ea97473e898368dcd3f5a93bcd8e34e55ebc1179fd6b4613995667e064ce0ac1
# ipgw-meta-windows-arm64.zip af8371d1b9adaf61753217c3f21cf609b8ef447da06438a9f71a84da781858cf
windows-arm64 ipgw.exe 2789376 98b6921644ac7f96bd874a7b7f6133a7f2c14b5216d785b86c26ddbc5361d54e
windows-arm64 ipgw-meta.exe 8360448 d3b386f7a3c0eaa6ffb9b0e8d5d11494563d9b519c7774411928389183c3e6be
windows-arm64 ipgw-legacy.exe 8360448 f7bf04bc2dc0bc715e634e2b3a67040ee1a97330376c2f71958af618d0ee9be6
# v1.7.1
# ipgw-meta-windows-amd64.zip c64adcdad936859168afbf6475c88439f2fbdc32895bedb005aa5a6f6a9d4df6
windows-amd64 ipgw.exe 3641344 84d9276871037b83939d46cf16796a2acbe135ba54e5d9a020b93b5742d3b486
windows-amd64 ipgw-meta.exe 9955840 029f81f1f075cc4dd664fe2629b817880be4e01e61f760a128811fdb7397bc42
windows-amd64 ipgw-legacy.exe 9955840 3c208a08a654c879f0bce3ac42acc43b3eac469997fbae0fd957250d2c2052cb
# ipgw-meta-windows-arm64.zip 6b66552b22feaa0f498ffe35829f79dca2d8a89a47521133fa243712a8e6c516
windows-arm64 ipgw.exe 3353088 d4d4857157ca5caeb403cedb7296ae12e1eb8a89b410aa6934230446a40b5efa
windows-arm64 ipgw-meta.exe 9022464 ee845a47cd7101bbc9abea421a780ffd6e877909f2fbf4b5bf145c4c4aa41fe2
windows-arm64 ipgw-legacy.exe 9022464 9bc4c15b0dd7ce7366daeb751ef300c2a142f22fb333f6715dc0c59060bb6ba1
# v1.8.0
# ipgw-meta-windows-amd64.zip a787275a3a72917497137677d8156c849ef6954dcd0b505663302f70201b5d55
windows-amd64 ipgw.exe 3641344 018df132f66b38329770eac40db417cdb07c0042a06ccab7f9774265d0ca5343
windows-amd64 ipgw-meta.exe 10078208 063337b44eaeec91fa4b454e2d8d50105470bbd2f71ec54a4652feecb6b52ecf
windows-amd64 ipgw-legacy.exe 10078208 18ea1362751335ab4e1c67b87c9d2305739bb27d71cf7a6d137beee737b06f06
# ipgw-meta-windows-arm64.zip 5041f58748a28085157f2cf6ceda6e6ba90754db863db5d148d02564f643ee6e
windows-arm64 ipgw.exe 3353088 fdce2f49dba621f806f4937efbfa570081d1a9d52c4694229d7c976b23eb3ea3
windows-arm64 ipgw-meta.exe 9129472 b5bd9bf67f0d23cb9914747c353056a7cad29d0c8273df91e641a147e45c5e4c
windows-arm64 ipgw-legacy.exe 9129472 d9bc71e9944f4978321a0f33b0bb1e233d011bf0ead59258434b8001aee4f029
# v1.8.1
# ipgw-meta-windows-amd64.zip 2db4cb5e850051d0f34f6028803c9848938d2d3611c0a51ca8850795314b8fe1
windows-amd64 ipgw.exe 3641344 e1db28e93bf95fcc34567aa2f258bcfdb4453bb3d3911051bf8a0435f2f884f2
windows-amd64 ipgw-meta.exe 10077696 a6aaefe82ad0a7b7438a22ae109dc2ffc2a91a32c83162609e9eb178cb0447aa
windows-amd64 ipgw-legacy.exe 10077696 f0242375b68783e4de017489bf4206272429bdd779e47c65ad24bbb07e2dd4e1
# ipgw-meta-windows-arm64.zip 399dcee4d98f47c92a07e229dc11f64eee52d85c6e729881ea3052f4a5505004
windows-arm64 ipgw.exe 3353088 1e3ace89b208656794a356becea3162378a5408f2b45309f002752031f1d62cd
windows-arm64 ipgw-meta.exe 9128448 facf4dda26b98aa583be4fd0e80fa14b66757d9a291e6d892796d147af05003d
windows-arm64 ipgw-legacy.exe 9128448 26ba2ff0ed708f13219519bf8606372b76bdefaed50dd46cca7d91accf6c832d
'@
$ArchiveNames = @(
    'ipgw.exe',
    'ipgw-meta.exe',
    'ipgw-legacy.exe',
    'LICENSE',
    'launcher-default.yaml',
    'bundle-manifest.json',
    'SHA256SUMS'
)
$EntryLimits = @{
    'ipgw.exe'              = 64MB
    'ipgw-meta.exe'         = 64MB
    'ipgw-legacy.exe'       = 64MB
    'LICENSE'               = 4MB
    'launcher-default.yaml' = 64KB
    'bundle-manifest.json'  = 64KB
    'SHA256SUMS'            = 64KB
}
$AllowedForwardFailpoints = @(
    'after_verified_stage',
    'after_version_publish',
    'after_old_active_detach',
    'after_active_switch',
    'after_entry_1',
    'after_entry_2',
    'after_launcher_publish',
    'after_path_update',
    'before_commit'
)
$AllowedRollbackFailpoints = @(
    'before_restore_active',
    'before_restore_entry_1',
    'before_remove_new_version'
)
$CurrentUserSid = [Security.Principal.WindowsIdentity]::GetCurrent().User
$SystemSid = New-Object Security.Principal.SecurityIdentifier('S-1-5-18')
$AdministratorsSid = New-Object Security.Principal.SecurityIdentifier('S-1-5-32-544')
$AllowedPrivateSids = @($CurrentUserSid.Value, $SystemSid.Value, $AdministratorsSid.Value)

function Test-StringPresent {
    param([AllowNull()][string]$Value)
    return -not [string]::IsNullOrWhiteSpace($Value)
}

function Show-LauncherPathAdvice {
    # Resolve the command without running a potentially unrelated program.
    $Expected = Join-Path $BinDir 'ipgw.exe'
    $SavedPath = $env:Path
    try {
        if ($script:TestMode) {
            $env:Path = [Environment]::ExpandEnvironmentVariables([IO.File]::ReadAllText($TestPathFile))
        }
        $Selected = Get-Command -Name ipgw -CommandType Application,ExternalScript -ErrorAction SilentlyContinue |
            Select-Object -First 1
    } finally {
        if ($script:TestMode) { $env:Path = $SavedPath }
    }
    if ($null -eq $Selected) {
        Write-Warning "Open a new terminal and run Get-Command ipgw -All to check that PATH finds $Expected."
    } elseif ($Selected.Path -ine $Expected) {
        Write-Warning "PATH shadowing detected. ipgw resolves to $($Selected.Path) instead of $Expected."
        Write-Warning "Move $BinDir ahead of the other directory in PATH. Keep the .ipgw configuration directory. Reopen the terminal and check with Get-Command ipgw -All."
    }
}

function Get-LocalFixedPath {
    param(
        [Parameter(Mandatory = $true)][string]$LiteralPath,
        [Parameter(Mandatory = $true)][string]$Label
    )
    if ([string]::IsNullOrWhiteSpace($LiteralPath) -or
        $LiteralPath -match '[\x00-\x1F]' -or
        $LiteralPath.StartsWith('\\') -or
        $LiteralPath.StartsWith('//') -or
        $LiteralPath -notmatch '^[A-Za-z]:[\\/]') {
        throw "$Label must be an absolute path on a local Windows volume"
    }
    $RawComponents = @($LiteralPath.Substring(3) -split '[\\/]')
    foreach ($Component in $RawComponents) {
        if ($Component -ceq '.' -or $Component -ceq '..' -or $Component.Contains(':')) {
            throw "$Label contains an unsafe path component"
        }
    }
    $FullPath = [IO.Path]::GetFullPath($LiteralPath)
    $Root = [IO.Path]::GetPathRoot($FullPath)
    if ([string]::IsNullOrWhiteSpace($Root) -or
        $FullPath.TrimEnd([char[]]'\/') -ieq $Root.TrimEnd([char[]]'\/')) {
        throw "$Label must not be a volume root"
    }
    try {
        $Drive = New-Object IO.DriveInfo($Root)
    } catch {
        throw "$Label does not identify a Windows disk volume"
    }
    if ($Drive.DriveType -ne [IO.DriveType]::Fixed) {
        throw "$Label must be on a fixed local disk"
    }
    return $FullPath.TrimEnd([char[]]'\/')
}

function Test-PathWithin {
    param(
        [Parameter(Mandatory = $true)][string]$Child,
        [Parameter(Mandatory = $true)][string]$Parent
    )
    $Prefix = $Parent.TrimEnd([char[]]'\/') + '\'
    return -not [string]::Equals($Child, $Parent, [StringComparison]::OrdinalIgnoreCase) -and
        $Child.StartsWith($Prefix, [StringComparison]::OrdinalIgnoreCase)
}

function Test-PathsOverlap {
    param(
        [Parameter(Mandatory = $true)][string]$Left,
        [Parameter(Mandatory = $true)][string]$Right
    )
    return [string]::Equals($Left, $Right, [StringComparison]::OrdinalIgnoreCase) -or
        (Test-PathWithin -Child $Left -Parent $Right) -or
        (Test-PathWithin -Child $Right -Parent $Left)
}

function Assert-DirectoryAncestors {
    param(
        [Parameter(Mandatory = $true)][string]$LiteralPath,
        [Parameter(Mandatory = $true)][string]$Label
    )
    $FullPath = [IO.Path]::GetFullPath($LiteralPath)
    $Root = [IO.Path]::GetPathRoot($FullPath)
    $Current = $Root.TrimEnd([char[]]'\/')
    $Relative = $FullPath.Substring($Root.Length)
    foreach ($Component in @($Relative -split '[\\/]')) {
        if ([string]::IsNullOrEmpty($Component)) { continue }
        $Current = Join-Path $Current $Component
        $Item = Get-Item -LiteralPath $Current -Force -ErrorAction SilentlyContinue
        if ($null -eq $Item) { continue }
        if (-not $Item.PSIsContainer -or
            (($Item.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0)) {
            throw "$Label contains a non-directory or reparse-point component"
        }
    }
}

function New-PrivateDirectorySecurity {
    $Acl = New-Object Security.AccessControl.DirectorySecurity
    $Acl.SetOwner($CurrentUserSid)
    $Acl.SetAccessRuleProtection($true, $false)
    $Inheritance = [Security.AccessControl.InheritanceFlags]::ContainerInherit -bor
        [Security.AccessControl.InheritanceFlags]::ObjectInherit
    foreach ($Sid in @($CurrentUserSid, $SystemSid, $AdministratorsSid)) {
        $Rule = New-Object Security.AccessControl.FileSystemAccessRule(
            $Sid,
            [Security.AccessControl.FileSystemRights]::FullControl,
            $Inheritance,
            [Security.AccessControl.PropagationFlags]::None,
            [Security.AccessControl.AccessControlType]::Allow
        )
        [void]$Acl.AddAccessRule($Rule)
    }
    return $Acl
}

function New-PrivateFileSecurity {
    $Acl = New-Object Security.AccessControl.FileSecurity
    $Acl.SetOwner($CurrentUserSid)
    $Acl.SetAccessRuleProtection($true, $false)
    foreach ($Sid in @($CurrentUserSid, $SystemSid, $AdministratorsSid)) {
        $Rule = New-Object Security.AccessControl.FileSystemAccessRule(
            $Sid,
            [Security.AccessControl.FileSystemRights]::FullControl,
            [Security.AccessControl.AccessControlType]::Allow
        )
        [void]$Acl.AddAccessRule($Rule)
    }
    return $Acl
}

function Set-PrivateDirectoryAcl {
    param([Parameter(Mandatory = $true)][string]$LiteralPath)
    [IO.Directory]::SetAccessControl($LiteralPath, (New-PrivateDirectorySecurity))
}

function Set-PrivateFileAcl {
    param([Parameter(Mandatory = $true)][string]$LiteralPath)
    [IO.File]::SetAccessControl($LiteralPath, (New-PrivateFileSecurity))
}

function Assert-PrivateDirectory {
    param(
        [Parameter(Mandatory = $true)][string]$LiteralPath,
        [Parameter(Mandatory = $true)][string]$Label
    )
    $Item = Get-Item -LiteralPath $LiteralPath -Force -ErrorAction Stop
    if (-not $Item.PSIsContainer -or
        (($Item.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0)) {
        throw "$Label must be a real directory"
    }
    $Sections = [Security.AccessControl.AccessControlSections]::Owner -bor
        [Security.AccessControl.AccessControlSections]::Access
    $Acl = [IO.Directory]::GetAccessControl($LiteralPath, $Sections)
    $Owner = $Acl.GetOwner([Security.Principal.SecurityIdentifier]).Value
    if ($Owner -cne $CurrentUserSid.Value -or -not $Acl.AreAccessRulesProtected) {
        throw "$Label must be owned by the current user with protected ACL inheritance"
    }
    foreach ($Rule in $Acl.GetAccessRules($true, $true, [Security.Principal.SecurityIdentifier])) {
        if ($Rule.AccessControlType -eq [Security.AccessControl.AccessControlType]::Allow -and
            $AllowedPrivateSids -cnotcontains $Rule.IdentityReference.Value) {
            throw "$Label grants access to an unexpected identity"
        }
    }
}

function Assert-RegularFile {
    param(
        [Parameter(Mandatory = $true)][string]$LiteralPath,
        [Parameter(Mandatory = $true)][string]$Label
    )
    $Item = Get-Item -LiteralPath $LiteralPath -Force -ErrorAction Stop
    if ($Item.PSIsContainer -or
        (($Item.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0)) {
        throw "$Label must be a non-reparse regular file"
    }
    return $Item
}

function Assert-PrivateFileAcl {
    param(
        [Parameter(Mandatory = $true)][string]$LiteralPath,
        [Parameter(Mandatory = $true)][string]$Label
    )
    [void](Assert-RegularFile -LiteralPath $LiteralPath -Label $Label)
    $Acl = [IO.File]::GetAccessControl(
        $LiteralPath,
        [Security.AccessControl.AccessControlSections]::Access
    )
    foreach ($Rule in $Acl.GetAccessRules($true, $true, [Security.Principal.SecurityIdentifier])) {
        if ($Rule.AccessControlType -eq [Security.AccessControl.AccessControlType]::Allow -and
            $AllowedPrivateSids -cnotcontains $Rule.IdentityReference.Value) {
            throw "$Label grants access to an unexpected identity"
        }
    }
}

function Assert-UntrustedPrincipalsCannotWrite {
    param([Parameter(Mandatory = $true)][string]$LiteralPath)
    $Untrusted = @('S-1-1-0', 'S-1-5-11', 'S-1-5-32-545')
    $WriteMask = [Security.AccessControl.FileSystemRights]::Write -bor
        [Security.AccessControl.FileSystemRights]::Modify -bor
        [Security.AccessControl.FileSystemRights]::FullControl -bor
        [Security.AccessControl.FileSystemRights]::Delete -bor
        [Security.AccessControl.FileSystemRights]::ChangePermissions -bor
        [Security.AccessControl.FileSystemRights]::TakeOwnership
    $Acl = [IO.File]::GetAccessControl(
        $LiteralPath,
        [Security.AccessControl.AccessControlSections]::Access
    )
    foreach ($Rule in $Acl.GetAccessRules($true, $true, [Security.Principal.SecurityIdentifier])) {
        if ($Rule.AccessControlType -eq [Security.AccessControl.AccessControlType]::Allow -and
            $Untrusted -ccontains $Rule.IdentityReference.Value -and
            (($Rule.FileSystemRights -band $WriteMask) -ne 0)) {
            throw 'Offline bundle must not be writable by Users, Authenticated Users, or Everyone'
        }
    }
}

function Ensure-PrivateDirectory {
    param([Parameter(Mandatory = $true)][string]$LiteralPath)
    Assert-DirectoryAncestors -LiteralPath $LiteralPath -Label 'directory target'
    $FullPath = [IO.Path]::GetFullPath($LiteralPath)
    $Root = [IO.Path]::GetPathRoot($FullPath)
    $Current = $Root.TrimEnd([char[]]'\/')
    $Relative = $FullPath.Substring($Root.Length)
    foreach ($Component in @($Relative -split '[\\/]')) {
        if ([string]::IsNullOrEmpty($Component)) { continue }
        $Current = Join-Path $Current $Component
        $Item = Get-Item -LiteralPath $Current -Force -ErrorAction SilentlyContinue
        if ($null -eq $Item) {
            [void](New-Item -ItemType Directory -Path $Current)
            Set-PrivateDirectoryAcl -LiteralPath $Current
            $Item = Get-Item -LiteralPath $Current -Force -ErrorAction Stop
        }
        if (-not $Item.PSIsContainer -or
            (($Item.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0)) {
            throw "Refusing a non-directory or reparse-point target: $Current"
        }
    }
    Set-PrivateDirectoryAcl -LiteralPath $FullPath
    Assert-PrivateDirectory -LiteralPath $FullPath -Label 'private directory'
}

function Remove-SafeTree {
    param([Parameter(Mandatory = $true)][string]$LiteralPath)
    $Item = Get-Item -LiteralPath $LiteralPath -Force -ErrorAction SilentlyContinue
    if ($null -eq $Item) { return }
    if (($Item.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0) {
        if ($Item.PSIsContainer) {
            [IO.Directory]::Delete($LiteralPath)
        } else {
            [IO.File]::Delete($LiteralPath)
        }
        return
    }
    if (-not $Item.PSIsContainer) {
        [IO.File]::Delete($LiteralPath)
        return
    }
    foreach ($Child in @(Get-ChildItem -LiteralPath $LiteralPath -Force)) {
        Remove-SafeTree -LiteralPath $Child.FullName
    }
    [IO.Directory]::Delete($LiteralPath)
}

function Write-PrivateFile {
    param(
        [Parameter(Mandatory = $true)][string]$LiteralPath,
        [AllowEmptyString()][Parameter(Mandatory = $true)][string]$Content
    )
    $Encoding = New-Object Text.UTF8Encoding($false)
    [IO.File]::WriteAllText($LiteralPath, $Content, $Encoding)
    Set-PrivateFileAcl -LiteralPath $LiteralPath
    $Stream = [IO.File]::Open($LiteralPath, [IO.FileMode]::Open, [IO.FileAccess]::ReadWrite, [IO.FileShare]::None)
    try { $Stream.Flush($true) } finally { $Stream.Dispose() }
}

function Get-ManagedJunctionTarget {
    param(
        [Parameter(Mandatory = $true)][string]$LiteralPath,
        [Parameter(Mandatory = $true)][string]$VersionsPath,
        [Parameter(Mandatory = $true)][string]$Label
    )
    $Item = Get-Item -LiteralPath $LiteralPath -Force -ErrorAction Stop
    if (-not $Item.PSIsContainer -or
        (($Item.Attributes -band [IO.FileAttributes]::ReparsePoint) -eq 0) -or
        $null -eq $Item.PSObject.Properties['LinkType'] -or
        $Item.LinkType -cne 'Junction' -or
        $null -eq $Item.PSObject.Properties['Target']) {
        throw "$Label is not a managed junction"
    }
    $Targets = @($Item.Target)
    if ($Targets.Count -ne 1 -or -not [IO.Path]::IsPathRooted([string]$Targets[0])) {
        throw "$Label has an invalid target"
    }
    $TargetPath = [IO.Path]::GetFullPath([string]$Targets[0]).TrimEnd([char[]]'\/')
    $VersionsPrefix = [IO.Path]::GetFullPath($VersionsPath).TrimEnd([char[]]'\/') + '\'
    if (-not $TargetPath.StartsWith($VersionsPrefix, [StringComparison]::OrdinalIgnoreCase)) {
        throw "$Label targets a path outside the managed versions directory"
    }
    $Leaf = $TargetPath.Substring($VersionsPrefix.Length)
    if ($Leaf -cnotmatch '^[0-9a-f]{16}-[0-9]{14}-[0-9a-f]{8}$' -or $Leaf.Contains('\')) {
        throw "$Label does not target one managed version directory"
    }
    $TargetItem = Get-Item -LiteralPath $TargetPath -Force -ErrorAction Stop
    if (-not $TargetItem.PSIsContainer -or
        (($TargetItem.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0)) {
        throw "$Label target is not a real version directory"
    }
    return $TargetPath
}

function Add-InstallerLock {
    param([string]$Directory)
    Assert-DirectoryAncestors -LiteralPath $Directory -Label 'installer lock directory'
    if (-not ('IPGWMetaInstaller.NativeDirectory' -as [type])) {
        Add-Type -TypeDefinition @'
using System.Runtime.InteropServices;

namespace IPGWMetaInstaller {
    public static class NativeDirectory {
        [DllImport("kernel32.dll", EntryPoint = "CreateDirectoryW", CharSet = CharSet.Unicode, ExactSpelling = true, SetLastError = true)]
        public static extern bool Create(string path, System.IntPtr securityAttributes);
    }
}
'@
    }
    $LockPath = Join-Path $Directory $LockName
    if (-not [IPGWMetaInstaller.NativeDirectory]::Create($LockPath, [IntPtr]::Zero)) {
        $ErrorCode = [Runtime.InteropServices.Marshal]::GetLastWin32Error()
        if ($ErrorCode -eq 183 -or $ErrorCode -eq 80) {
            throw 'An installer operation or stale installer lock requires attention before continuing'
        }
        throw [ComponentModel.Win32Exception]::new($ErrorCode)
    }
    [void]$script:InstallerLocks.Add($LockPath)
}

function Remove-InstallerLocks {
    for ($Index = $script:InstallerLocks.Count - 1; $Index -ge 0; $Index--) {
        try { [IO.Directory]::Delete($script:InstallerLocks[$Index]) } catch {
            Write-Warning "Could not release installer lock: $($script:InstallerLocks[$Index])"
        }
    }
    $script:InstallerLocks.Clear()
}

function Remove-EmptyInstallerDirectory {
    param([string]$Directory)
    if (-not (Test-Path -LiteralPath $Directory) -or @(Get-ChildItem -LiteralPath $Directory -Force).Count -ne 0) {
        return
    }
    try {
        [IO.Directory]::Delete($Directory)
    } catch {
        if ((Test-Path -LiteralPath $Directory) -and @(Get-ChildItem -LiteralPath $Directory -Force).Count -eq 0) { throw }
    }
}

function Clear-CommittedInstallerTransaction {
    param([string]$Transaction, [string]$RootPath, [string]$BinPath)
    $JournalPath = Join-Path $Transaction 'journal'
    if (-not (Test-Path -LiteralPath $JournalPath)) { return $false }
    Assert-PrivateDirectory -LiteralPath $Transaction -Label 'installer transaction directory'
    Assert-PrivateFileAcl -LiteralPath $JournalPath -Label 'installer transaction journal'
    if ((Get-Item -LiteralPath $JournalPath).Length -gt 4KB) { throw 'Installer transaction journal is too large' }
    $Journal = [IO.File]::ReadAllText($JournalPath)
    if ($Journal -cnotmatch '\Aschema_version=1\nphase=committed\nversion_name=([0-9a-f]{16}-[0-9]{14}-[0-9a-f]{8})\nhad_active=[01]\nentry_count=3\nbackup_name=(\.ipgw-meta-backup\.[0-9a-f]{32})\n\z') {
        return $false
    }
    $CommittedVersion = $Matches[1]
    $BackupPath = Join-Path $BinPath $Matches[2]
    $VersionsPath = Join-Path $RootPath 'versions'
    $Selected = Get-ManagedJunctionTarget -LiteralPath (Join-Path $RootPath 'active') -VersionsPath $VersionsPath -Label 'active path'
    if ($Selected -ine (Join-Path $VersionsPath $CommittedVersion)) {
        throw 'Committed installer journal does not match the active version'
    }
    $TransactionFiles = @(Get-ChildItem -LiteralPath $Transaction -Force)
    foreach ($Item in $TransactionFiles) {
        if ($Item.Name -ceq 'active.previous') {
            [void](Get-ManagedJunctionTarget -LiteralPath $Item.FullName -VersionsPath $VersionsPath -Label 'previous active path')
        } elseif ($Item.Name -ceq 'journal' -or $Item.Name -cmatch '^\.journal\.previous\.[0-9a-f]{32}$') {
            Assert-PrivateFileAcl -LiteralPath $Item.FullName -Label 'installer transaction file'
        } else {
            throw 'Unexpected file in a committed installer transaction'
        }
    }
    if ($null -ne (Get-Item -LiteralPath $BackupPath -Force -ErrorAction SilentlyContinue)) {
        Assert-PrivateDirectory -LiteralPath $BackupPath -Label 'installer backup directory'
        $Backups = @(Get-ChildItem -LiteralPath $BackupPath -Force)
        foreach ($Item in $Backups) {
            if ($Item.Name -cne $LayoutName -and $EntryNames -cnotcontains $Item.Name) {
                throw 'Unexpected file in a committed installer backup'
            }
            [void](Assert-RegularFile -LiteralPath $Item.FullName -Label 'committed installer backup')
        }
        foreach ($Item in $Backups) { [IO.File]::Delete($Item.FullName) }
        [IO.Directory]::Delete($BackupPath)
    }
    foreach ($Item in $TransactionFiles) {
        if ($Item.Name -ceq 'active.previous') {
            [IO.Directory]::Delete($Item.FullName)
        } elseif ($Item.Name -cne 'journal') {
            [IO.File]::Delete($Item.FullName)
        }
    }
    [IO.File]::Delete($JournalPath)
    [IO.Directory]::Delete($Transaction)
    return $true
}

function Assert-NoPendingInstallerTransaction {
    param([string]$RootPath, [string]$BinPath)
    foreach ($Pending in @(Get-ChildItem -LiteralPath $RootPath -Force -ErrorAction SilentlyContinue | Where-Object {
        $_.Name -like '.transaction.*' -or $_.Name -like '.staging.*' -or $_.Name -like '.active-next.*'
    })) {
        if ($Pending.Name -cmatch '^\.transaction\.[0-9a-f]{32}$' -and
            (Clear-CommittedInstallerTransaction -Transaction $Pending.FullName -RootPath $RootPath -BinPath $BinPath)) {
            continue
        }
        throw 'An unfinished installer transaction requires recovery before continuing'
    }
    foreach ($Pending in @(Get-ChildItem -LiteralPath $BinPath -Force -ErrorAction SilentlyContinue | Where-Object {
        $_.Name -like '.ipgw-meta-backup.*' -or $_.Name -like '.*.next.*'
    })) {
        throw 'An unfinished binary entry transaction requires recovery before continuing'
    }
}

function Get-Layout {
    param([string]$LiteralPath, [string]$ExpectedRoot, [string]$ExpectedBin)
    $Item = Get-Item -LiteralPath $LiteralPath -Force -ErrorAction SilentlyContinue
    if ($null -eq $Item) { return $null }
    Assert-PrivateFileAcl -LiteralPath $LiteralPath -Label 'CLI installation layout metadata'
    if ($Item.Length -gt 16KB) { throw 'Invalid CLI installation layout metadata' }
    $Content = [Text.UTF8Encoding]::new($false, $true).GetString([IO.File]::ReadAllBytes($LiteralPath))
    if ($Content -cnotmatch '\Aschema_version=1\ninstall_root=([^\r\n]+)\nbin_dir=([^\r\n]+)\npath_owned=([01])\n\z') {
        throw 'Invalid CLI installation layout metadata'
    }
    $RecordedRootText = $Matches[1]
    $RecordedBinText = $Matches[2]
    $PathOwned = $Matches[3] -ceq '1'
    $RecordedRoot = Get-LocalFixedPath -LiteralPath $RecordedRootText -Label 'recorded install root'
    $RecordedBin = Get-LocalFixedPath -LiteralPath $RecordedBinText -Label 'recorded binary directory'
    if ($RecordedRoot -ine $ExpectedRoot -or $RecordedBin -ine $ExpectedBin) {
        throw 'CLI installation layout metadata does not match the selected directories'
    }
    return @{ Content = $Content; PathOwned = $PathOwned }
}

function Get-EntryFingerprint {
    param([string]$LiteralPath)
    $Item = Assert-RegularFile -LiteralPath $LiteralPath -Label 'binary entry'
    if ($Item.Length -lt 1 -or $Item.Length -gt 64MB) { throw 'Binary entry size is outside the supported range' }
    $Hash = (Get-FileHash -LiteralPath $LiteralPath -Algorithm SHA256).Hash.ToLowerInvariant()
    return "$($Item.Length) $Hash"
}

function Get-VerifiedVersionEntries {
    param([string]$VersionPath, [string]$ExpectedPlatform)
    Assert-PrivateDirectory -LiteralPath $VersionPath -Label 'managed version directory'
    $ChecksumPath = Join-Path $VersionPath 'SHA256SUMS'
    Assert-PrivateFileAcl -LiteralPath $ChecksumPath -Label 'managed version checksum manifest'
    if ((Get-Item -LiteralPath $ChecksumPath).Length -gt $EntryLimits['SHA256SUMS']) {
        throw 'Managed version checksum manifest is too large'
    }
    $Members = @{}
    foreach ($Line in [IO.File]::ReadAllLines($ChecksumPath)) {
        if ($Line -cnotmatch '^([0-9a-f]{64})  ([A-Za-z0-9.-]+)$') { throw 'Invalid managed version checksum record' }
        $ExpectedHash = $Matches[1]
        $Name = $Matches[2]
        if ($ArchiveNames -cnotcontains $Name -or $Name -ceq 'SHA256SUMS' -or $Members.ContainsKey($Name)) {
            throw 'Unexpected or duplicate managed version member'
        }
        $Member = Join-Path $VersionPath $Name
        Assert-PrivateFileAcl -LiteralPath $Member -Label 'managed version member'
        $Item = Get-Item -LiteralPath $Member -Force
        if ($Item.Length -gt $EntryLimits[$Name] -or
            (Get-FileHash -LiteralPath $Member -Algorithm SHA256).Hash.ToLowerInvariant() -cne $ExpectedHash) {
            throw 'Managed version member failed SHA-256 verification'
        }
        $Members[$Name] = "$($Item.Length) $ExpectedHash"
    }
    if ($Members.Count -ne $ArchiveNames.Count - 1) { throw 'Managed version checksum manifest is incomplete' }
    $Manifest = [IO.File]::ReadAllText((Join-Path $VersionPath 'bundle-manifest.json')) | ConvertFrom-Json
    if ($Manifest.schema_version -ne 1 -or $Manifest.product -cne 'ipgw-meta' -or
        $Manifest.module -cne 'github.com/UnbalancedCat/ipgw-meta' -or
        $Manifest.layout -cne 'versioned-bundle-v1' -or $Manifest.platform -cne $ExpectedPlatform -or
        @($Manifest.entries).Count -ne $EntryNames.Count) {
        throw 'Managed version bundle manifest is incompatible'
    }
    for ($Index = 0; $Index -lt $EntryNames.Count; $Index++) {
        $Name = $EntryNames[$Index]
        $Entry = $Manifest.entries[$Index]
        if ($Entry.path -cne $Name -or "$($Entry.size) $($Entry.sha256)" -cne $Members[$Name]) {
            throw 'Managed version bundle manifest does not match the entry contents'
        }
    }
    return $Members
}

function Test-KnownHistoricalEntry {
    param([string]$Platform, [string]$Name, [string]$Fingerprint)
    return $HistoricalWindowsEntries -split '\r?\n' -ccontains "$Platform $Name $Fingerprint"
}

function Invoke-HttpsDownload {
    param(
        [Parameter(Mandatory = $true)][Uri]$Uri,
        [Parameter(Mandatory = $true)][string]$LiteralPath,
        [Parameter(Mandatory = $true)][long]$MaxBytes,
        [string]$Label = ''
    )
    if (-not $Uri.IsAbsoluteUri -or $Uri.Scheme -ine [Uri]::UriSchemeHttps) {
        throw 'Release downloads require an absolute HTTPS URI'
    }
    Add-Type -AssemblyName System.Net.Http
    $Handler = New-Object System.Net.Http.HttpClientHandler
    $Handler.AllowAutoRedirect = $false
    $Client = New-Object System.Net.Http.HttpClient($Handler)
    $Client.Timeout = [TimeSpan]::FromMinutes(5)
    try {
        $CurrentUri = $Uri
        for ($RedirectCount = 0; $RedirectCount -le 5; $RedirectCount++) {
            $Request = New-Object System.Net.Http.HttpRequestMessage([System.Net.Http.HttpMethod]::Get, $CurrentUri)
            $Response = $null
            try {
                $Response = $Client.SendAsync($Request, [System.Net.Http.HttpCompletionOption]::ResponseHeadersRead).GetAwaiter().GetResult()
                $StatusCode = [int]$Response.StatusCode
                if ($StatusCode -in @(301, 302, 303, 307, 308)) {
                    if ($RedirectCount -ge 5 -or $null -eq $Response.Headers.Location) {
                        throw 'Release download exceeded its redirect policy'
                    }
                    $NextUri = if ($Response.Headers.Location.IsAbsoluteUri) {
                        $Response.Headers.Location
                    } else {
                        [Uri]::new($CurrentUri, $Response.Headers.Location)
                    }
                    if ($NextUri.Scheme -ine [Uri]::UriSchemeHttps) {
                        throw 'Release redirect attempted to leave HTTPS'
                    }
                    $CurrentUri = $NextUri
                    continue
                }
                if (-not $Response.IsSuccessStatusCode) {
                    throw "Release download failed with HTTP status $StatusCode"
                }
                $DeclaredLength = $Response.Content.Headers.ContentLength
                if ($null -ne $DeclaredLength -and [long]$DeclaredLength -gt $MaxBytes) {
                    throw 'Release download exceeds its declared size limit'
                }
                $ShowBar = Test-StringPresent $Label
                $Stopwatch = [Diagnostics.Stopwatch]::StartNew()
                [long]$LastReportMs = -200
                $InputStream = $null
                $OutputStream = $null
                try {
                    $InputStream = $Response.Content.ReadAsStreamAsync().GetAwaiter().GetResult()
                    $OutputStream = [IO.File]::Open($LiteralPath, [IO.FileMode]::CreateNew, [IO.FileAccess]::Write, [IO.FileShare]::None)
                    $Buffer = [byte[]]::new(81920)
                    [long]$Total = 0
                    while (($Read = $InputStream.Read($Buffer, 0, $Buffer.Length)) -gt 0) {
                        $Total += $Read
                        if ($Total -gt $MaxBytes) { throw 'Release download exceeded its actual size limit' }
                        $OutputStream.Write($Buffer, 0, $Read)
                        if ($ShowBar -and ($Stopwatch.ElapsedMilliseconds - $LastReportMs -ge 100)) {
                            $LastReportMs = $Stopwatch.ElapsedMilliseconds
                            $ElapsedSec = $Stopwatch.Elapsed.TotalSeconds
                            $SpeedText = ''
                            if ($ElapsedSec -gt 0.05) {
                                $Bps = $Total / $ElapsedSec
                                if ($Bps -ge 1MB) {
                                    $SpeedText = (' {0:N2} MB/s' -f ($Bps / 1MB))
                                } elseif ($Bps -ge 1KB) {
                                    $SpeedText = (' {0:N0} KB/s' -f ($Bps / 1KB))
                                } else {
                                    $SpeedText = (' {0:N0} B/s' -f $Bps)
                                }
                            }
                            if ($null -ne $DeclaredLength -and [long]$DeclaredLength -gt 0) {
                                $Pct = [Math]::Min(100, [int]([Math]::Floor(($Total * 100.0) / [long]$DeclaredLength)))
                                $Filled = [int]([Math]::Floor($Pct / 5))
                                $Bar = ('#' * $Filled) + ('-' * (20 - $Filled))
                                [Console]::Error.Write(("`r  {0} [{1}] {2,3}% ({3:N2} / {4:N2} MB){5}   " -f $Label, $Bar, $Pct, ($Total / 1MB), ([long]$DeclaredLength / 1MB), $SpeedText))
                            } else {
                                [Console]::Error.Write(("`r  {0} ({1:N2} MB){2}   " -f $Label, ($Total / 1MB), $SpeedText))
                            }
                        }
                    }
                    $OutputStream.Flush($true)
                    if ($ShowBar) {
                        if ($null -ne $DeclaredLength -and [long]$DeclaredLength -gt 0) {
                            [Console]::Error.WriteLine(("`r  {0} [####################] 100% ({1:N2} / {1:N2} MB)   " -f $Label, ($Total / 1MB)))
                        } else {
                            [Console]::Error.WriteLine(("`r  {0} ({1:N2} MB) done   " -f $Label, ($Total / 1MB)))
                        }
                    }
                } finally {
                    if ($null -ne $OutputStream) { $OutputStream.Dispose() }
                    if ($null -ne $InputStream) { $InputStream.Dispose() }
                }
                Set-PrivateFileAcl -LiteralPath $LiteralPath
                return
            } finally {
                if ($null -ne $Response) { $Response.Dispose() }
                $Request.Dispose()
            }
        }
    } finally {
        $Client.Dispose()
        $Handler.Dispose()
    }
    throw 'Release download exceeded the five-redirect limit'
}

function Expand-VerifiedBundleArchive {
    param(
        [Parameter(Mandatory = $true)][string]$ArchivePath,
        [Parameter(Mandatory = $true)][string]$DestinationPath
    )
    [void](Assert-RegularFile -LiteralPath $ArchivePath -Label 'acquired archive')
    Assert-PrivateDirectory -LiteralPath $DestinationPath -Label 'bundle extraction destination'
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $EntriesByName = @{}
    [long]$DeclaredTotal = 0
    [long]$ArchiveLength = (Get-Item -LiteralPath $ArchivePath -Force).Length
    $Zip = [IO.Compression.ZipFile]::OpenRead($ArchivePath)
    try {
        foreach ($Entry in $Zip.Entries) {
            $Name = $Entry.FullName
            if ($ArchiveNames -cnotcontains $Name -or $Entry.Name -cne $Name) {
                throw 'Release archive contains a non-root or unexpected entry'
            }
            if ($EntriesByName.ContainsKey($Name)) { throw 'Release archive contains a duplicate or colliding entry' }
            $UnixMode = (([long]$Entry.ExternalAttributes -shr 16) -band 0xFFFF)
            $UnixType = ($UnixMode -band 0xF000)
            if ($UnixType -notin @(0, 0x8000)) { throw "Release archive entry is not a regular file: $Name" }
            $DOSAttributes = ([long]$Entry.ExternalAttributes -band 0xFFFF)
            if (($DOSAttributes -band [int][IO.FileAttributes]::Directory) -ne 0 -or
                ($DOSAttributes -band [int][IO.FileAttributes]::ReparsePoint) -ne 0) {
                throw "Release archive entry has directory or reparse semantics: $Name"
            }
            [long]$Limit = $EntryLimits[$Name]
            if ($Entry.Length -le 0 -or $Entry.Length -gt $Limit) {
                throw "Release archive entry exceeds its declared size limit: $Name"
            }
            $DeclaredTotal += $Entry.Length
            if ($DeclaredTotal -gt $MaximumExpandedBytes) { throw 'Release archive exceeds its total decompressed size limit' }
            $EntriesByName[$Name] = $Entry
        }
        if ($EntriesByName.Count -ne $ArchiveNames.Count) {
            throw 'Release archive does not contain exactly seven required entries'
        }
        if ($DeclaredTotal -gt ($ArchiveLength * $MaximumCompressionRatio)) {
            throw 'Release archive exceeds the maximum compression ratio'
        }
        [long]$ActualTotal = 0
        $DestinationPrefix = [IO.Path]::GetFullPath($DestinationPath).TrimEnd([char[]]'\/') + '\'
        foreach ($Name in $ArchiveNames) {
            $Entry = $EntriesByName[$Name]
            [long]$Limit = $EntryLimits[$Name]
            $TargetPath = [IO.Path]::GetFullPath((Join-Path $DestinationPath $Name))
            if (-not $TargetPath.StartsWith($DestinationPrefix, [StringComparison]::OrdinalIgnoreCase)) {
                throw 'Release archive entry escaped the extraction directory'
            }
            $InputStream = $null
            $OutputStream = $null
            [long]$EntryTotal = 0
            try {
                $InputStream = $Entry.Open()
                $OutputStream = [IO.File]::Open($TargetPath, [IO.FileMode]::CreateNew, [IO.FileAccess]::Write, [IO.FileShare]::None)
                $Buffer = [byte[]]::new(81920)
                while (($Read = $InputStream.Read($Buffer, 0, $Buffer.Length)) -gt 0) {
                    $EntryTotal += $Read
                    $ActualTotal += $Read
                    if ($EntryTotal -gt $Limit -or $ActualTotal -gt $MaximumExpandedBytes) {
                        throw "Release archive entry exceeded its actual size limit: $Name"
                    }
                    $OutputStream.Write($Buffer, 0, $Read)
                }
                $OutputStream.Flush($true)
            } finally {
                if ($null -ne $OutputStream) { $OutputStream.Dispose() }
                if ($null -ne $InputStream) { $InputStream.Dispose() }
            }
            if ($EntryTotal -ne $Entry.Length) { throw "Release archive entry length changed during extraction: $Name" }
            Set-PrivateFileAcl -LiteralPath $TargetPath
            [void](Assert-RegularFile -LiteralPath $TargetPath -Label "extracted bundle member $Name")
        }
        if ($ActualTotal -ne $DeclaredTotal -or $ActualTotal -gt ($ArchiveLength * $MaximumCompressionRatio)) {
            throw 'Release archive decompressed size did not match its bounded declaration'
        }
    } finally {
        $Zip.Dispose()
    }
}

function Invoke-MaybeFail {
    param([Parameter(Mandatory = $true)][string]$Point)
    if ($script:TestMode -and $script:TestFailpoint -ceq $Point) {
        throw "installer test failpoint triggered: $Point"
    }
}

function Test-RollbackFailpoint {
    param([Parameter(Mandatory = $true)][string]$Point)
    return $script:TestMode -and $script:TestRollbackFailpoint -ceq $Point
}

function Write-Journal {
    param([Parameter(Mandatory = $true)][string]$Phase)
    $VersionName = if ($null -eq $script:VersionDir) { '' } else { Split-Path -Leaf $script:VersionDir }
    $BackupName = if ($null -eq $script:BackupDir) { '' } else { Split-Path -Leaf $script:BackupDir }
    $Content = "schema_version=1`nphase=$Phase`nversion_name=$VersionName`nhad_active=$([int]$script:HadActive)`nentry_count=$($script:InstalledEntries.Count)`nbackup_name=$BackupName`n"
    $Next = Join-Path $script:TransactionDir ('.journal.next.' + [guid]::NewGuid().ToString('N'))
    Write-PrivateFile -LiteralPath $Next -Content $Content
    if (Test-Path -LiteralPath $script:JournalFile) {
        $Previous = Join-Path $script:TransactionDir ('.journal.previous.' + [guid]::NewGuid().ToString('N'))
        [IO.File]::Replace($Next, $script:JournalFile, $Previous)
        try { [IO.File]::Delete($Previous) } catch {
            Write-Warning 'Could not clean previous installer journal; it will be retained for transaction cleanup'
        }
    } else {
        Move-Item -LiteralPath $Next -Destination $script:JournalFile
    }
}

function Test-JournalCommitted {
    if ($null -eq $script:JournalFile) { return $false }
    $Item = Get-Item -LiteralPath $script:JournalFile -Force -ErrorAction SilentlyContinue
    if ($null -eq $Item -or $Item.PSIsContainer -or
        (($Item.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0) -or $Item.Length -gt 1024) {
        return $false
    }
    return ([IO.File]::ReadAllText($script:JournalFile) -split "`n") -ccontains 'phase=committed'
}

$HasBundlePath = Test-StringPresent $BundlePath
$HasBundleSha = Test-StringPresent $BundleSha256
if ($Uninstall) {
    if ($HasBundlePath -or $HasBundleSha -or $PSBoundParameters.ContainsKey('Version')) {
        throw '-Uninstall cannot be combined with -BundlePath, -BundleSha256, or -Version'
    }
    $Version = ''
} else {
    $ReleasePin = Get-Variable -Name PinnedReleaseVersion -Scope Local -ValueOnly -ErrorAction SilentlyContinue
    if (Test-StringPresent $ReleasePin) {
        if ((Test-StringPresent $Version) -and $Version -cne $ReleasePin) {
            throw 'Expected version does not match the pinned installer'
        }
        $Version = $ReleasePin
    }
}
if ($HasBundlePath -xor $HasBundleSha) {
    throw '-BundlePath and -BundleSha256 must be provided together'
}
$Offline = $HasBundlePath -and $HasBundleSha
$ExpectedActiveGeneration = $env:IPGW_MANAGED_ACTIVE
if ((Test-StringPresent $ExpectedActiveGeneration) -and
    (-not $Offline -or $ExpectedActiveGeneration -cnotmatch '^[0-9a-f]{16}-[0-9]{14}-[0-9a-f]{8}$')) {
    throw 'Expected active generation requires offline mode and a managed version directory name'
}
if ($HasBundleSha -and $BundleSha256 -cnotmatch '^[0-9A-Fa-f]{64}$') {
    throw '-BundleSha256 must be exactly 64 hexadecimal characters'
}
if ((Test-StringPresent $Version) -and $Version -cnotmatch '^v?[0-9A-Za-z][0-9A-Za-z._+-]*$') {
    throw 'Invalid expected version'
}

$LocalAppData = if (Test-StringPresent $env:LOCALAPPDATA) {
    $env:LOCALAPPDATA
} else {
    [Environment]::GetFolderPath([Environment+SpecialFolder]::LocalApplicationData)
}
if (-not (Test-StringPresent $LocalAppData)) { throw 'Unable to resolve the Windows local application data directory' }
if (-not (Test-StringPresent $InstallRoot)) {
    $InstallRoot = Join-Path (Join-Path $LocalAppData 'Programs') 'IPGW-Meta'
}
if (-not (Test-StringPresent $BinDir)) {
    $BinDir = Join-Path (Join-Path $LocalAppData 'IPGW-Meta') 'bin'
}
$ConfigBase = if (Test-StringPresent $env:APPDATA) {
    $env:APPDATA
} else {
    [Environment]::GetFolderPath([Environment+SpecialFolder]::ApplicationData)
}
if (-not (Test-StringPresent $ConfigBase)) { throw 'Unable to resolve the Windows user configuration directory' }
$UserHome = if (Test-StringPresent $env:USERPROFILE) {
    $env:USERPROFILE
} else {
    [Environment]::GetFolderPath([Environment+SpecialFolder]::UserProfile)
}

$InstallRoot = Get-LocalFixedPath -LiteralPath $InstallRoot -Label 'install root'
$BinDir = Get-LocalFixedPath -LiteralPath $BinDir -Label 'binary directory'
$ConfigBase = Get-LocalFixedPath -LiteralPath $ConfigBase -Label 'configuration directory'
$ConfigDir = Get-LocalFixedPath -LiteralPath (Join-Path $ConfigBase 'ipgw-meta') -Label 'launcher directory'
if ($Offline) { $BundlePath = Get-LocalFixedPath -LiteralPath $BundlePath -Label 'bundle path' }
if (Test-StringPresent $UserHome) { $UserHome = [IO.Path]::GetFullPath($UserHome).TrimEnd([char[]]'\/') }

foreach ($PathCheck in @(
    @($InstallRoot, 'install root'),
    @($BinDir, 'binary directory'),
    @($ConfigDir, 'launcher directory')
)) {
    Assert-DirectoryAncestors -LiteralPath $PathCheck[0] -Label $PathCheck[1]
}
if ($Offline) {
    Assert-DirectoryAncestors -LiteralPath (Split-Path -Parent $BundlePath) -Label 'bundle path'
}
if ((Test-PathsOverlap -Left $InstallRoot -Right $BinDir) -or
    (Test-PathsOverlap -Left $InstallRoot -Right $ConfigDir) -or
    (Test-PathsOverlap -Left $BinDir -Right $ConfigDir)) {
    throw 'Install root, binary directory, and launcher directory must not overlap'
}
if ((Test-StringPresent $UserHome) -and @($InstallRoot, $BinDir, $ConfigDir) -icontains $UserHome) {
    throw 'Refusing to use the user profile directory as an installation target'
}
if (Test-StringPresent $PSScriptRoot) {
    $RepositoryRoot = [IO.Path]::GetFullPath($PSScriptRoot).TrimEnd([char[]]'\/')
    if (Test-Path -LiteralPath (Join-Path $RepositoryRoot '.git')) {
        foreach ($TargetPath in @($InstallRoot, $BinDir, $ConfigDir)) {
            if (Test-PathsOverlap -Left $TargetPath -Right $RepositoryRoot) {
                throw 'Refusing an installation target that overlaps the repository'
            }
        }
    }
}
if (-not [string]::Equals(
    [IO.Path]::GetPathRoot($InstallRoot),
    [IO.Path]::GetPathRoot($BinDir),
    [StringComparison]::OrdinalIgnoreCase
)) {
    throw 'Install root and binary directory must be on the same volume for atomic entry publication'
}

$script:TestRoot = $env:IPGW_INSTALL_TEST_ROOT
$TestToken = $env:IPGW_INSTALL_TEST_TOKEN
$script:TestFailpoint = $env:IPGW_INSTALL_TEST_FAILPOINT
$script:TestRollbackFailpoint = $env:IPGW_INSTALL_TEST_ROLLBACK_FAILPOINT
$script:TestMode = $false
$AnyTestControl = (Test-StringPresent $script:TestRoot) -or
    (Test-StringPresent $TestToken) -or
    (Test-StringPresent $script:TestFailpoint) -or
    (Test-StringPresent $script:TestRollbackFailpoint)
if ($AnyTestControl) {
    if (-not $Offline -and -not $Uninstall) { throw 'Installer test controls require offline or uninstall mode' }
    if ($Uninstall -and ((Test-StringPresent $script:TestFailpoint) -or (Test-StringPresent $script:TestRollbackFailpoint))) {
        throw 'Installer failpoints are not supported in uninstall mode'
    }
    if (-not (Test-StringPresent $script:TestRoot) -or
        $TestToken -cnotmatch '^[0-9A-Za-z._+-]{1,128}$') {
        throw 'Installer test root and safe token are required'
    }
    $script:TestRoot = Get-LocalFixedPath -LiteralPath $script:TestRoot -Label 'installer test root'
    Assert-DirectoryAncestors -LiteralPath $script:TestRoot -Label 'installer test root'
    Assert-PrivateDirectory -LiteralPath $script:TestRoot -Label 'installer test root'
    $TokenFile = Join-Path $script:TestRoot '.ipgw-install-test-token'
    Assert-PrivateFileAcl -LiteralPath $TokenFile -Label 'installer test token file'
    $TokenItem = Get-Item -LiteralPath $TokenFile -Force
    if ($TokenItem.Length -lt 1 -or $TokenItem.Length -gt 128 -or
        -not [string]::Equals([IO.File]::ReadAllText($TokenFile), $TestToken, [StringComparison]::Ordinal)) {
        throw 'Installer test token does not match'
    }
    if ((Test-StringPresent $script:TestFailpoint) -and $AllowedForwardFailpoints -cnotcontains $script:TestFailpoint) {
        throw 'Invalid installer failpoint'
    }
    if ((Test-StringPresent $script:TestRollbackFailpoint) -and $AllowedRollbackFailpoints -cnotcontains $script:TestRollbackFailpoint) {
        throw 'Invalid installer rollback failpoint'
    }
    $TestPaths = if ($Uninstall) { @($InstallRoot, $BinDir, $ConfigDir) } else { @($BundlePath, $InstallRoot, $BinDir, $ConfigDir) }
    foreach ($TestPath in $TestPaths) {
        if (-not (Test-PathWithin -Child $TestPath -Parent $script:TestRoot)) {
            throw 'All installer test inputs and targets must be inside the private test root'
        }
    }
    $script:TestMode = $true
}

if ($Offline) {
    $BundleItem = Assert-RegularFile -LiteralPath $BundlePath -Label 'offline bundle'
    if ($BundleItem.Length -lt 1 -or $BundleItem.Length -gt $MaximumArchiveBytes) {
        throw 'Offline bundle size must be between 1 byte and 100 MiB'
    }
    Assert-UntrustedPrincipalsCannotWrite -LiteralPath $BundlePath
}

$NativeArch = if (Test-StringPresent $env:PROCESSOR_ARCHITEW6432) {
    $env:PROCESSOR_ARCHITEW6432
} else {
    $env:PROCESSOR_ARCHITECTURE
}
switch ($NativeArch.ToUpperInvariant()) {
    'AMD64' { $GoArch = 'amd64' }
    'ARM64' { $GoArch = 'arm64' }
    default { throw "Unsupported Windows architecture: $NativeArch" }
}
$Target = "windows-$GoArch"
$ArchiveName = "ipgw-meta-$Target.zip"
$script:InstallerLocks = New-Object Collections.Generic.List[string]

if ($Uninstall) {
    if (-not (Test-Path -LiteralPath $InstallRoot)) {
        Write-Output "IPGW-Meta CLI is not installed in $InstallRoot / $BinDir (nothing to remove)."
        return
    }
    $RemovedAny = $false
    $BinOwned = $false
    $TemporaryBin = $false
    $VersionsDir = Join-Path $InstallRoot 'versions'
    $ActivePath = Join-Path $InstallRoot 'active'
    try {
        if (-not (Test-Path -LiteralPath $BinDir)) {
            Ensure-PrivateDirectory -LiteralPath $BinDir
            $TemporaryBin = $true
        }
        foreach ($Directory in @($BinDir, $InstallRoot)) {
            Add-InstallerLock -Directory $Directory
        }
        Assert-NoPendingInstallerTransaction -RootPath $InstallRoot -BinPath $BinDir
        Assert-DirectoryAncestors -LiteralPath $VersionsDir -Label 'versions directory'
        $ActiveTarget = $null
        $ActiveLayout = $null
        $BinLayoutPath = Join-Path $BinDir $LayoutName
        $BinLayout = Get-Layout -LiteralPath $BinLayoutPath -ExpectedRoot $InstallRoot -ExpectedBin $BinDir
        if ($null -ne (Get-Item -LiteralPath $ActivePath -Force -ErrorAction SilentlyContinue)) {
            $ActiveTarget = Get-ManagedJunctionTarget -LiteralPath $ActivePath -VersionsPath $VersionsDir -Label 'active path'
            $ActiveLayout = Get-Layout -LiteralPath (Join-Path $ActiveTarget $LayoutName) -ExpectedRoot $InstallRoot -ExpectedBin $BinDir
            if ($null -ne $BinLayout -and ($null -eq $ActiveLayout -or $BinLayout.Content -cne $ActiveLayout.Content)) {
                throw 'CLI installation layout metadata does not match the active version'
            }
        }

        $ManagedVersions = @{}
        foreach ($Candidate in @(Get-ChildItem -LiteralPath $VersionsDir -Directory -Force -ErrorAction SilentlyContinue)) {
            if ($Candidate.Name -cnotmatch '^[0-9a-f]{16}-[0-9]{14}-[0-9a-f]{8}$') { continue }
            try {
                $Members = Get-VerifiedVersionEntries -VersionPath $Candidate.FullName -ExpectedPlatform $Target
                $Layout = Get-Layout -LiteralPath (Join-Path $Candidate.FullName $LayoutName) -ExpectedRoot $InstallRoot -ExpectedBin $BinDir
                $ManagedVersions[$Candidate.FullName] = @{ Members = $Members; Layout = $Layout }
            } catch {
                if ($Candidate.FullName -ieq $ActiveTarget) { throw }
                Write-Warning 'Leaving an unverified version directory untouched'
            }
        }
        if ($null -ne $ActiveTarget -and -not $ManagedVersions.ContainsKey($ActiveTarget)) {
            throw 'The active CLI version directory could not be verified for uninstall'
        }
        if ($ManagedVersions.Count -eq 0) {
            $UnrelatedRootChildren = @(Get-ChildItem -LiteralPath $InstallRoot -Force -ErrorAction SilentlyContinue | Where-Object {
                $_.Name -notin @($LockName, 'versions', 'ipgw-gui.exe', 'ipgw-gui.exe.old', 'ipgw-web.exe', 'ipgw-web.exe.old')
            })
            if ($UnrelatedRootChildren.Count -gt 0 -or $null -ne $BinLayout) {
                throw "Refusing to remove ${InstallRoot}: directory does not look like a managed IPGW-Meta install root"
            }
        }
        $OwnedBinEntries = @{}
        foreach ($Name in $EntryNames) {
            $EntryPath = Join-Path $BinDir $Name
            $EntryItem = Get-Item -LiteralPath $EntryPath -Force -ErrorAction SilentlyContinue
            if ($null -eq $EntryItem) { continue }
            if ($ManagedVersions.Count -gt 0 -and -not $EntryItem.PSIsContainer -and
                ($EntryItem.Attributes -band [IO.FileAttributes]::ReparsePoint) -eq 0 -and
                $EntryItem.Length -gt 0 -and $EntryItem.Length -le $EntryLimits[$Name]) {
                $Fingerprint = Get-EntryFingerprint -LiteralPath $EntryPath
                foreach ($Managed in $ManagedVersions.Values) {
                    if ($Fingerprint -ceq $Managed.Members[$Name]) {
                        $OwnedBinEntries[$Name] = $Fingerprint
                        break
                    }
                }
                if ($null -ne $ActiveTarget -and (Test-KnownHistoricalEntry -Platform $Target -Name $Name -Fingerprint $Fingerprint)) {
                    $OwnedBinEntries[$Name] = $Fingerprint
                }
            }
            if (-not $OwnedBinEntries.ContainsKey($Name)) {
                [Console]::Error.WriteLine("Leaving unmanaged entry untouched: $EntryPath")
            }
        }

        foreach ($Name in $EntryNames) {
            if (-not $OwnedBinEntries.ContainsKey($Name)) { continue }
            $EntryPath = Join-Path $BinDir $Name
            if ((Get-EntryFingerprint -LiteralPath $EntryPath) -cne $OwnedBinEntries[$Name]) {
                throw 'A managed entry changed during uninstall'
            }
            [IO.File]::Delete($EntryPath)
            $RemovedAny = $true
        }
        if ($null -ne $ActiveTarget) {
            if ((Get-ManagedJunctionTarget -LiteralPath $ActivePath -VersionsPath $VersionsDir -Label 'active path') -ine $ActiveTarget) {
                throw 'The active path changed during uninstall'
            }
            [IO.Directory]::Delete($ActivePath)
            $RemovedAny = $true
        }
        foreach ($Candidate in $ManagedVersions.Keys) {
            $Snapshot = $ManagedVersions[$Candidate]
            $Actual = Get-VerifiedVersionEntries -VersionPath $Candidate -ExpectedPlatform $Target
            foreach ($Name in $Snapshot.Members.Keys) {
                if ($Snapshot.Members[$Name] -cne $Actual[$Name]) { throw 'A managed version changed during uninstall' }
            }
            $ActualLayout = Get-Layout -LiteralPath (Join-Path $Candidate $LayoutName) -ExpectedRoot $InstallRoot -ExpectedBin $BinDir
            if (($null -eq $ActualLayout) -ne ($null -eq $Snapshot.Layout) -or
                ($null -ne $ActualLayout -and $ActualLayout.Content -cne $Snapshot.Layout.Content)) {
                throw 'A managed version layout changed during uninstall'
            }
            foreach ($Name in $ArchiveNames) { [IO.File]::Delete((Join-Path $Candidate $Name)) }
            if ($null -ne $ActualLayout) { [IO.File]::Delete((Join-Path $Candidate $LayoutName)) }
            if (@(Get-ChildItem -LiteralPath $Candidate -Force).Count -eq 0) { [IO.Directory]::Delete($Candidate) }
            $RemovedAny = $true
        }
        if ($ManagedVersions.Count -gt 0 -and @(Get-ChildItem -LiteralPath $VersionsDir -Force).Count -eq 0) {
            [IO.Directory]::Delete($VersionsDir)
        }
        if ($null -ne $ActiveLayout -and $null -ne $BinLayout) {
            $CurrentLayout = Get-Layout -LiteralPath $BinLayoutPath -ExpectedRoot $InstallRoot -ExpectedBin $BinDir
            if ($null -eq $CurrentLayout -or $CurrentLayout.Content -cne $BinLayout.Content) {
                throw 'The binary directory layout changed during uninstall'
            }
            [IO.File]::Delete($BinLayoutPath)
            $BinOwned = $BinLayout.PathOwned
        }

        $RemainingBinEntries = @(Get-ChildItem -LiteralPath $BinDir -Force -ErrorAction SilentlyContinue | Where-Object { $_.Name -cne $LockName })
        if ($BinOwned -and $RemainingBinEntries.Count -eq 0) {
            $TestPathFile = if ($script:TestMode) { Join-Path $script:TestRoot '.ipgw-user-path' } else { $null }
            $CurrentUserPath = if ($script:TestMode) {
                if (Test-Path -LiteralPath $TestPathFile) { [IO.File]::ReadAllText($TestPathFile) } else { '' }
            } else {
                [Environment]::GetEnvironmentVariable('Path', [EnvironmentVariableTarget]::User)
            }
            $OriginalParts = @($CurrentUserPath -split ';')
            $FilteredParts = @($OriginalParts | Where-Object { $_.TrimEnd([char[]]'\/') -ine $BinDir })
            if ($FilteredParts.Count -ne $OriginalParts.Count) {
                $UpdatedUserPath = $FilteredParts -join ';'
                if ($script:TestMode) {
                    Write-PrivateFile -LiteralPath $TestPathFile -Content $UpdatedUserPath
                } else {
                    [Environment]::SetEnvironmentVariable('Path', $UpdatedUserPath, [EnvironmentVariableTarget]::User)
                    $env:Path = @($env:Path -split ';' | Where-Object { $_.TrimEnd([char[]]'\/') -ine $BinDir }) -join ';'
                }
            }
        }
    } finally {
        Remove-InstallerLocks
        if ($TemporaryBin) { Remove-EmptyInstallerDirectory -Directory $BinDir }
    }
    if ($RemovedAny) {
        $CleanupDirectories = if ($BinOwned) { @($BinDir, $InstallRoot) } else { @($InstallRoot) }
        foreach ($Directory in $CleanupDirectories) {
            Remove-EmptyInstallerDirectory -Directory $Directory
        }
        Write-Output "IPGW-Meta CLI uninstalled from $InstallRoot and $BinDir."
        Write-Output "User configuration ($(Join-Path $ConfigDir 'config.yaml')) and Windows Credential Manager entries were preserved."
    } else {
        Write-Output "IPGW-Meta CLI is not installed in $InstallRoot / $BinDir (nothing to remove)."
    }
    return
}

$ReleaseBase = $null
if (-not $Offline) {
    $RepositoryURL = 'https://github.com/UnbalancedCat/ipgw-meta'
    if (Test-StringPresent $Version) {
        $ReleaseBase = "$RepositoryURL/releases/download/$Version"
    } else {
        $ReleaseBase = "$RepositoryURL/releases/latest/download"
    }
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
}

$TempParent = if ($script:TestMode) {
    Join-Path $script:TestRoot '.installer-tmp'
} else {
    Get-LocalFixedPath -LiteralPath ([IO.Path]::GetTempPath()) -Label 'temporary directory'
}
if ($script:TestMode) {
    Ensure-PrivateDirectory -LiteralPath $TempParent
} else {
    Assert-DirectoryAncestors -LiteralPath $TempParent -Label 'temporary directory'
    $TempItem = Get-Item -LiteralPath $TempParent -Force -ErrorAction Stop
    if (-not $TempItem.PSIsContainer -or (($TempItem.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0)) {
        throw 'Temporary directory must be an existing real directory'
    }
}

$AcquisitionDir = Join-Path $TempParent ('ipgw-meta-acquire.' + [guid]::NewGuid().ToString('N'))
[void](New-Item -ItemType Directory -Path $AcquisitionDir)
Set-PrivateDirectoryAcl -LiteralPath $AcquisitionDir
$ArchiveFile = Join-Path $AcquisitionDir $ArchiveName
$ChecksumsFile = Join-Path $AcquisitionDir 'SHA256SUMS'
$script:Stage = $null
$script:TransactionDir = $null
$script:JournalFile = $null
$script:VersionDir = $null
$script:BackupDir = $null
$script:InstalledEntries = New-Object Collections.Generic.List[string]
$script:BackedEntries = New-Object Collections.Generic.List[string]
$script:HadActive = $false
$script:ActiveDetached = $false
$script:ActiveSwitched = $false
$script:VersionInstalled = $false
$script:LauncherInstalled = $false
$script:PathChanged = $false
$script:Committed = $false
$RollbackFailed = $false
$ActiveNext = $null
$EntryNext = $null
$BinLayoutNext = $null
$BinLayoutBackedUp = $false
$BinLayoutPublished = $false
$BinLayoutPath = Join-Path $BinDir $LayoutName
$BinLayout = $null
$LayoutContent = $null
$ExistingEntries = @{}
$StagedEntries = @{}
$LauncherTemp = $null
$OldActiveTarget = $null
$OldUserPath = $null
$OldUserPathExists = $false
$OldProcessPath = $env:Path
$TestPathFile = if ($script:TestMode) { Join-Path $script:TestRoot '.ipgw-user-path' } else { $null }

try {
    if ($Offline) {
        $SourceStream = $null
        $DestinationStream = $null
        try {
            $SourceStream = [IO.File]::Open($BundlePath, [IO.FileMode]::Open, [IO.FileAccess]::Read, [IO.FileShare]::Read)
            if ($SourceStream.Length -lt 1 -or $SourceStream.Length -gt $MaximumArchiveBytes) {
                throw 'Offline bundle size changed while being opened'
            }
            $PathItem = Assert-RegularFile -LiteralPath $BundlePath -Label 'offline bundle'
            if ($PathItem.Length -ne $SourceStream.Length) { throw 'Offline bundle changed while being opened' }
            Assert-UntrustedPrincipalsCannotWrite -LiteralPath $BundlePath
            $DestinationStream = [IO.File]::Open($ArchiveFile, [IO.FileMode]::CreateNew, [IO.FileAccess]::Write, [IO.FileShare]::None)
            $SourceStream.CopyTo($DestinationStream, 81920)
            $DestinationStream.Flush($true)
        } finally {
            if ($null -ne $DestinationStream) { $DestinationStream.Dispose() }
            if ($null -ne $SourceStream) { $SourceStream.Dispose() }
        }
        Set-PrivateFileAcl -LiteralPath $ArchiveFile
        if ((Get-Item -LiteralPath $ArchiveFile -Force).Length -ne $PathItem.Length) {
            throw 'Offline bundle copy did not preserve the opened source'
        }
        $ExpectedArchiveHash = $BundleSha256.ToLowerInvariant()
    } else {
        [Console]::Error.WriteLine("[1/3] Downloading SHA256SUMS...")
        Invoke-HttpsDownload -Uri "$ReleaseBase/SHA256SUMS" -LiteralPath $ChecksumsFile -MaxBytes $MaximumChecksumBytes
        [Console]::Error.WriteLine("[2/3] Downloading $ArchiveName...")
        Invoke-HttpsDownload -Uri "$ReleaseBase/$ArchiveName" -LiteralPath $ArchiveFile -MaxBytes $MaximumArchiveBytes -Label $ArchiveName
        [Console]::Error.WriteLine("[3/3] Verifying SHA-256 and installing...")
        $AllowedOuter = @(
            'install.sh',
            'install.ps1',
            'ipgw-meta-darwin-amd64.tar.gz',
            'ipgw-meta-darwin-arm64.tar.gz',
            'ipgw-meta-linux-amd64.tar.gz',
            'ipgw-meta-linux-arm64.tar.gz',
            'ipgw-meta-windows-amd64.zip',
            'ipgw-meta-windows-arm64.zip'
        )
        $SeenOuter = @{}
        $ExpectedArchiveHash = $null
        foreach ($Line in Get-Content -LiteralPath $ChecksumsFile) {
            if ($Line -cnotmatch '^([0-9A-Fa-f]{64})  ([0-9A-Za-z.-]+)$') { throw 'Invalid release checksum record' }
            $Hash = $Matches[1].ToLowerInvariant()
            $Name = $Matches[2]
            if ($AllowedOuter -cnotcontains $Name) { throw 'Unexpected release checksum target' }
            if ($SeenOuter.ContainsKey($Name)) { throw 'Duplicate release checksum target' }
            $SeenOuter[$Name] = $true
            if ($Name -ceq $ArchiveName) { $ExpectedArchiveHash = $Hash }
        }
        if ($SeenOuter.Count -ne $AllowedOuter.Count -or $null -eq $ExpectedArchiveHash) {
            throw 'Release checksum manifest is incomplete'
        }
    }

    $ArchiveItem = Assert-RegularFile -LiteralPath $ArchiveFile -Label 'acquired archive'
    if ($ArchiveItem.Length -lt 1 -or $ArchiveItem.Length -gt $MaximumArchiveBytes) {
        throw 'Release archive must be between 1 byte and 100 MiB'
    }
    $ActualHash = (Get-FileHash -LiteralPath $ArchiveFile -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($ActualHash -cne $ExpectedArchiveHash) { throw 'Acquired archive failed SHA-256 verification' }

    foreach ($Directory in @($BinDir, $InstallRoot)) {
        if (-not (Test-Path -LiteralPath $Directory)) {
            Ensure-PrivateDirectory -LiteralPath $Directory
        }
        Add-InstallerLock -Directory $Directory
    }
    Ensure-PrivateDirectory -LiteralPath $InstallRoot
    $VersionsDir = Join-Path $InstallRoot 'versions'
    Ensure-PrivateDirectory -LiteralPath $VersionsDir
    Ensure-PrivateDirectory -LiteralPath $BinDir
    Assert-NoPendingInstallerTransaction -RootPath $InstallRoot -BinPath $BinDir

    $script:Stage = Join-Path $InstallRoot ('.staging.' + [guid]::NewGuid().ToString('N'))
    [void](New-Item -ItemType Directory -Path $script:Stage)
    Set-PrivateDirectoryAcl -LiteralPath $script:Stage
    Expand-VerifiedBundleArchive -ArchivePath $ArchiveFile -DestinationPath $script:Stage

    $AllowedInner = @('ipgw.exe', 'ipgw-meta.exe', 'ipgw-legacy.exe', 'LICENSE', 'launcher-default.yaml', 'bundle-manifest.json')
    $SeenInner = @{}
    foreach ($Line in Get-Content -LiteralPath (Join-Path $script:Stage 'SHA256SUMS')) {
        if ($Line -cnotmatch '^([0-9A-Fa-f]{64})  ([0-9A-Za-z.-]+)$') { throw 'Invalid internal checksum record' }
        $Expected = $Matches[1].ToLowerInvariant()
        $Name = $Matches[2]
        if ($AllowedInner -cnotcontains $Name -or $SeenInner.ContainsKey($Name)) {
            throw 'Unexpected or duplicate internal checksum target'
        }
        $Member = Join-Path $script:Stage $Name
        [void](Assert-RegularFile -LiteralPath $Member -Label "bundle member $Name")
        if ((Get-FileHash -LiteralPath $Member -Algorithm SHA256).Hash.ToLowerInvariant() -cne $Expected) {
            throw "Bundle member failed SHA-256 verification: $Name"
        }
        $SeenInner[$Name] = $true
    }
    if ($SeenInner.Count -ne $AllowedInner.Count) { throw 'Bundle checksum manifest is incomplete' }

    $ManifestPath = Join-Path $script:Stage 'bundle-manifest.json'
    $ManifestRaw = [IO.File]::ReadAllText($ManifestPath)
    try { $Manifest = $ManifestRaw | ConvertFrom-Json -ErrorAction Stop } catch { throw 'Bundle manifest is not valid JSON' }
    $ExpectedRootProperties = @('schema_version', 'product', 'module', 'version', 'platform', 'entries', 'launcher_default', 'layout', 'self_update', 'uninstall')
    $ActualRootProperties = @($Manifest.PSObject.Properties | ForEach-Object { $_.Name })
    $RootDifference = @(Compare-Object -CaseSensitive -ReferenceObject $ExpectedRootProperties -DifferenceObject $ActualRootProperties)
    if ($ActualRootProperties.Count -ne $ExpectedRootProperties.Count -or $RootDifference.Count -ne 0) {
        throw 'Bundle manifest has missing, duplicate, or unknown root properties'
    }
    if ($Manifest.schema_version -ne 1 -or
        $Manifest.product -cne 'ipgw-meta' -or
        $Manifest.module -cne 'github.com/UnbalancedCat/ipgw-meta' -or
        $Manifest.version -isnot [string] -or
        $Manifest.version -cnotmatch '^[0-9A-Za-z._+-]+$' -or
        $Manifest.platform -cne $Target -or
        $Manifest.launcher_default -cne 'meta' -or
        $Manifest.layout -cne 'versioned-bundle-v1' -or
        $Manifest.self_update -isnot [bool] -or $Manifest.self_update -ne $false) {
        throw 'Bundle manifest is incompatible with this installer'
    }
    if ((Test-StringPresent $Version) -and $Manifest.version -cne $Version) {
        throw 'Bundle manifest version does not match the pinned installer'
    }
    $ExpectedUninstallProperties = @('remove_all_three_entries', 'preserve_user_config')
    $ActualUninstallProperties = @($Manifest.uninstall.PSObject.Properties | ForEach-Object { $_.Name })
    $UninstallDifference = @(Compare-Object -CaseSensitive -ReferenceObject $ExpectedUninstallProperties -DifferenceObject $ActualUninstallProperties)
    if ($ActualUninstallProperties.Count -ne 2 -or $UninstallDifference.Count -ne 0 -or
        $Manifest.uninstall.remove_all_three_entries -isnot [bool] -or $Manifest.uninstall.remove_all_three_entries -ne $true -or
        $Manifest.uninstall.preserve_user_config -isnot [bool] -or $Manifest.uninstall.preserve_user_config -ne $true) {
        throw 'Bundle manifest uninstall metadata is invalid'
    }
    $ManifestEntries = @($Manifest.entries)
    if ($ManifestEntries.Count -ne $EntryNames.Count) { throw 'Bundle manifest does not describe all three entry points' }
    $ExpectedEntryProperties = @('path', 'sha256', 'size')
    $EntryHashes = @()
    $EntrySizes = @()
    for ($Index = 0; $Index -lt $EntryNames.Count; $Index++) {
        $Entry = $ManifestEntries[$Index]
        $Properties = @($Entry.PSObject.Properties | ForEach-Object { $_.Name })
        $Difference = @(Compare-Object -CaseSensitive -ReferenceObject $ExpectedEntryProperties -DifferenceObject $Properties)
        if ($Properties.Count -ne 3 -or $Difference.Count -ne 0) { throw 'Bundle manifest entry has invalid properties' }
        $ExpectedPath = $EntryNames[$Index]
        $EntryFile = Join-Path $script:Stage $ExpectedPath
        $Hash = (Get-FileHash -LiteralPath $EntryFile -Algorithm SHA256).Hash.ToLowerInvariant()
        [long]$Size = (Get-Item -LiteralPath $EntryFile -Force).Length
        if ($Entry.path -isnot [string] -or $Entry.path -cne $ExpectedPath -or
            $Entry.sha256 -isnot [string] -or $Entry.sha256 -cnotmatch '^[0-9a-f]{64}$' -or $Entry.sha256 -cne $Hash -or
            ($Entry.size -isnot [int] -and $Entry.size -isnot [long]) -or [long]$Entry.size -ne $Size) {
            throw "Bundle manifest entry does not bind the actual path, hash, and size: $ExpectedPath"
        }
        $EntryHashes += $Hash
        $EntrySizes += $Size
    }
    $CanonicalManifestLines = @(
        '{',
        '  "schema_version": 1,',
        '  "product": "ipgw-meta",',
        '  "module": "github.com/UnbalancedCat/ipgw-meta",',
        ('  "version": "' + $Manifest.version + '",'),
        ('  "platform": "' + $Target + '",'),
        '  "entries": [',
        ('    {"path": "ipgw.exe", "sha256": "' + $EntryHashes[0] + '", "size": ' + $EntrySizes[0] + '},'),
        ('    {"path": "ipgw-meta.exe", "sha256": "' + $EntryHashes[1] + '", "size": ' + $EntrySizes[1] + '},'),
        ('    {"path": "ipgw-legacy.exe", "sha256": "' + $EntryHashes[2] + '", "size": ' + $EntrySizes[2] + '}'),
        '  ],',
        '  "launcher_default": "meta",',
        '  "layout": "versioned-bundle-v1",',
        '  "self_update": false,',
        '  "uninstall": {"remove_all_three_entries": true, "preserve_user_config": true}',
        '}'
    )
    if (-not [string]::Equals($ManifestRaw, (($CanonicalManifestLines -join "`n") + "`n"), [StringComparison]::Ordinal)) {
        throw 'Bundle manifest is not in the canonical v1 format'
    }
    $LauncherDefault = [IO.File]::ReadAllText((Join-Path $script:Stage 'launcher-default.yaml'))
    if (-not [string]::Equals($LauncherDefault, "schema_version: 1`nmode: meta`ncohort: new-install`n", [StringComparison]::Ordinal)) {
        throw 'Bundle launcher metadata is invalid'
    }

    Invoke-MaybeFail -Point 'after_verified_stage'

    $ActivePath = Join-Path $InstallRoot 'active'
    $ActiveItem = Get-Item -LiteralPath $ActivePath -Force -ErrorAction SilentlyContinue
    $ActiveLayout = $null
    if ($null -ne $ActiveItem) {
        $script:HadActive = $true
        $OldActiveTarget = Get-ManagedJunctionTarget -LiteralPath $ActivePath -VersionsPath $VersionsDir -Label 'active path'
    }
    if ((Test-StringPresent $ExpectedActiveGeneration) -and
        ($null -eq $OldActiveTarget -or (Split-Path -Leaf $OldActiveTarget) -cne $ExpectedActiveGeneration)) {
        throw 'The managed active version changed before installation; retry the update'
    }
    if ($script:HadActive) {
        $ActiveEntries = Get-VerifiedVersionEntries -VersionPath $OldActiveTarget -ExpectedPlatform $Target
        $ActiveLayout = Get-Layout -LiteralPath (Join-Path $OldActiveTarget $LayoutName) -ExpectedRoot $InstallRoot -ExpectedBin $BinDir
    }
    $BinLayout = Get-Layout -LiteralPath $BinLayoutPath -ExpectedRoot $InstallRoot -ExpectedBin $BinDir
    if ($null -ne $BinLayout -and ($null -eq $ActiveLayout -or $BinLayout.Content -cne $ActiveLayout.Content)) {
        throw 'CLI installation layout metadata does not match the active version'
    }
    $NeedsRepair = $false
    for ($Index = 0; $Index -lt $EntryNames.Count; $Index++) {
        $Name = $EntryNames[$Index]
        $StagedEntries[$Name] = "$($EntrySizes[$Index]) $($EntryHashes[$Index])"
        $Destination = Join-Path $BinDir $Name
        $Existing = Get-Item -LiteralPath $Destination -Force -ErrorAction SilentlyContinue
        if ($null -eq $Existing) {
            if ($script:HadActive) { $NeedsRepair = $true }
            continue
        }
        if (-not $script:HadActive) {
            throw 'Refusing to replace an unmanaged binary entry'
        }
        if ($Existing.PSIsContainer -or ($Existing.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0 -or
            $Existing.Length -lt 1 -or $Existing.Length -gt $EntryLimits[$Name]) {
            throw "Existing binary entries do not match the managed active version: $Name is not a recognized CLI binary"
        }
        $Fingerprint = Get-EntryFingerprint -LiteralPath $Destination
        if ($Fingerprint -cne $ActiveEntries[$Name]) {
            if ($Fingerprint -cne $StagedEntries[$Name] -and
                -not (Test-KnownHistoricalEntry -Platform $Target -Name $Name -Fingerprint $Fingerprint)) {
                throw "Existing binary entries do not match the managed active version: $Name is not a verified IPGW-Meta release binary"
            }
            $NeedsRepair = $true
        }
        $ExistingEntries[$Name] = $Fingerprint
    }

    if ($script:TestMode) {
        $OldUserPathExists = Test-Path -LiteralPath $TestPathFile
        $OldUserPath = if ($OldUserPathExists) { [IO.File]::ReadAllText($TestPathFile) } else { '' }
    } else {
        $OldUserPath = [Environment]::GetEnvironmentVariable('Path', [EnvironmentVariableTarget]::User)
        $OldUserPathExists = $null -ne $OldUserPath
    }
    $PathParts = @($OldUserPath -split ';' | Where-Object { -not [string]::IsNullOrWhiteSpace($_) })
    $PathNeedsEntry = -not ($PathParts | Where-Object { $_.TrimEnd([char[]]'\/') -ieq $BinDir })
    $PathOwned = $PathNeedsEntry -or ($null -ne $ActiveLayout -and $ActiveLayout.PathOwned)
    $LayoutContent = "schema_version=1`ninstall_root=$InstallRoot`nbin_dir=$BinDir`npath_owned=$([int]$PathOwned)`n"
    Write-PrivateFile -LiteralPath (Join-Path $script:Stage $LayoutName) -Content $LayoutContent

    $HadInstall = $script:HadActive
    if (-not $HadInstall) {
        $LegacyMetaConfig = Join-Path (Join-Path $ConfigBase 'ipgw') 'config.yaml'
        $LegacyUpstream = if (Test-StringPresent $UserHome) { Join-Path $UserHome '.ipgw' } else { $null }
        if ((Test-Path -LiteralPath $LegacyMetaConfig) -or
            ((Test-StringPresent $LegacyUpstream) -and (Test-Path -LiteralPath $LegacyUpstream))) {
            $HadInstall = $true
        }
    }

    Ensure-PrivateDirectory -LiteralPath $ConfigDir
    foreach ($Pending in @(Get-ChildItem -LiteralPath $ConfigDir -Force | Where-Object { $_.Name -like '.launcher.*' })) {
        throw 'An unfinished launcher transaction requires recovery before continuing'
    }
    $LauncherFile = Join-Path $ConfigDir 'launcher.yaml'
    $ExistingLauncher = Get-Item -LiteralPath $LauncherFile -Force -ErrorAction SilentlyContinue
    if ($null -ne $ExistingLauncher) {
        [void](Assert-RegularFile -LiteralPath $LauncherFile -Label 'launcher configuration')
        Set-PrivateFileAcl -LiteralPath $LauncherFile
    } else {
        $Mode = if ($HadInstall) { 'legacy' } else { 'meta' }
        $Cohort = if ($HadInstall) { 'existing-install' } else { 'new-install' }
        $LauncherTemp = Join-Path $ConfigDir ('.launcher.' + [guid]::NewGuid().ToString('N'))
        $ChosenAt = [DateTime]::UtcNow.ToString('yyyy-MM-ddTHH:mm:ssZ')
        Write-PrivateFile -LiteralPath $LauncherTemp -Content "schema_version: 1`nmode: $Mode`ncohort: $Cohort`nchosen_at: $ChosenAt`n"
    }

    $VersionID = $ActualHash.Substring(0, 16) + '-' + [DateTime]::UtcNow.ToString('yyyyMMddHHmmss') + '-' + [guid]::NewGuid().ToString('N').Substring(0, 8)
    $script:VersionDir = Join-Path $VersionsDir $VersionID
    if (Test-Path -LiteralPath $script:VersionDir) { throw 'Refusing to overwrite an existing version directory' }
    $script:TransactionDir = Join-Path $InstallRoot ('.transaction.' + [guid]::NewGuid().ToString('N'))
    [void](New-Item -ItemType Directory -Path $script:TransactionDir)
    Set-PrivateDirectoryAcl -LiteralPath $script:TransactionDir
    $script:JournalFile = Join-Path $script:TransactionDir 'journal'
    Write-Journal -Phase 'verified-stage'

    Move-Item -LiteralPath $script:Stage -Destination $script:VersionDir
    $script:Stage = $null
    $script:VersionInstalled = $true
    Set-PrivateDirectoryAcl -LiteralPath $script:VersionDir
    Write-Journal -Phase 'version-published'
    Invoke-MaybeFail -Point 'after_version_publish'

    $ActiveNext = Join-Path $InstallRoot ('.active-next.' + [guid]::NewGuid().ToString('N'))
    [void](New-Item -ItemType Junction -Path $ActiveNext -Target $script:VersionDir)
    if ($script:HadActive) {
        $CurrentTarget = Get-ManagedJunctionTarget -LiteralPath $ActivePath -VersionsPath $VersionsDir -Label 'active path'
        if (-not [string]::Equals($CurrentTarget, $OldActiveTarget, [StringComparison]::OrdinalIgnoreCase)) {
            throw 'Managed active junction changed during installation'
        }
        Move-Item -LiteralPath $ActivePath -Destination (Join-Path $script:TransactionDir 'active.previous')
        $script:ActiveDetached = $true
    }
    Write-Journal -Phase 'old-active-detached'
    Invoke-MaybeFail -Point 'after_old_active_detach'

    if (Test-Path -LiteralPath $ActivePath) { throw 'Active path appeared during installation' }
    Move-Item -LiteralPath $ActiveNext -Destination $ActivePath
    $ActiveNext = $null
    $script:ActiveSwitched = $true
    [void](Get-ManagedJunctionTarget -LiteralPath $ActivePath -VersionsPath $VersionsDir -Label 'active path')
    Write-Journal -Phase 'active-switched'
    Invoke-MaybeFail -Point 'after_active_switch'

    $script:BackupDir = Join-Path $BinDir ('.ipgw-meta-backup.' + [guid]::NewGuid().ToString('N'))
    [void](New-Item -ItemType Directory -Path $script:BackupDir)
    Set-PrivateDirectoryAcl -LiteralPath $script:BackupDir
    for ($Index = 0; $Index -lt $EntryNames.Count; $Index++) {
        $Name = $EntryNames[$Index]
        $Destination = Join-Path $BinDir $Name
        $BackupEntry = Join-Path $script:BackupDir $Name
        if ($ExistingEntries.ContainsKey($Name)) {
            if ((Get-EntryFingerprint -LiteralPath $Destination) -cne $ExistingEntries[$Name]) {
                throw 'Managed binary entry changed during installation'
            }
            [IO.File]::Move($Destination, $BackupEntry)
            [void]$script:BackedEntries.Add($Name)
            if ((Get-EntryFingerprint -LiteralPath $BackupEntry) -cne $ExistingEntries[$Name]) {
                throw 'Managed binary entry changed while being backed up'
            }
        }
        $EntryNext = Join-Path $BinDir ('.' + $Name + '.next.' + [guid]::NewGuid().ToString('N'))
        [void](New-Item -ItemType HardLink -Path $EntryNext -Target (Join-Path $script:VersionDir $Name))
        [IO.File]::Move($EntryNext, $Destination)
        [void]$script:InstalledEntries.Add($Name)
        $EntryNext = $null
        Write-Journal -Phase ('entry-' + ($Index + 1) + '-published')
        if ($Index -eq 0) { Invoke-MaybeFail -Point 'after_entry_1' }
        if ($Index -eq 1) { Invoke-MaybeFail -Point 'after_entry_2' }
    }

    if ($null -ne $BinLayout) {
        $CurrentLayout = Get-Layout -LiteralPath $BinLayoutPath -ExpectedRoot $InstallRoot -ExpectedBin $BinDir
        if ($null -eq $CurrentLayout -or $CurrentLayout.Content -cne $BinLayout.Content) {
            throw 'The binary directory layout changed during installation'
        }
        $LayoutBackup = Join-Path $script:BackupDir $LayoutName
        [IO.File]::Move($BinLayoutPath, $LayoutBackup)
        $BinLayoutBackedUp = $true
        [void](Assert-RegularFile -LiteralPath $LayoutBackup -Label 'backed-up CLI installation layout')
        if ([IO.File]::ReadAllText($LayoutBackup) -cne $BinLayout.Content) {
            throw 'The binary directory layout changed while being backed up'
        }
    }
    $BinLayoutNext = Join-Path $BinDir ($LayoutName + '.next.' + [guid]::NewGuid().ToString('N'))
    Write-PrivateFile -LiteralPath $BinLayoutNext -Content $LayoutContent
    [IO.File]::Move($BinLayoutNext, $BinLayoutPath)
    $BinLayoutNext = $null
    $BinLayoutPublished = $true

    if ($null -ne $LauncherTemp) {
        if (Test-Path -LiteralPath $LauncherFile) {
            Remove-Item -LiteralPath $LauncherTemp -Force
        } else {
            Move-Item -LiteralPath $LauncherTemp -Destination $LauncherFile
            $script:LauncherInstalled = $true
        }
        $LauncherTemp = $null
    }
    Write-Journal -Phase 'launcher-published'
    Invoke-MaybeFail -Point 'after_launcher_publish'

    if ($PathNeedsEntry) {
        $CurrentUserPath = if ($script:TestMode) {
            if (Test-Path -LiteralPath $TestPathFile) { [IO.File]::ReadAllText($TestPathFile) } else { '' }
        } else {
            [Environment]::GetEnvironmentVariable('Path', [EnvironmentVariableTarget]::User)
        }
        if ($CurrentUserPath -cne $OldUserPath) { throw 'User PATH changed during installation' }
        $NewUserPath = if ([string]::IsNullOrWhiteSpace($OldUserPath)) { $BinDir } else { "$OldUserPath;$BinDir" }
        if ($script:TestMode) {
            Write-PrivateFile -LiteralPath $TestPathFile -Content $NewUserPath
        } else {
            [Environment]::SetEnvironmentVariable('Path', $NewUserPath, [EnvironmentVariableTarget]::User)
            $env:Path = if ([string]::IsNullOrWhiteSpace($env:Path)) { $BinDir } else { "$env:Path;$BinDir" }
        }
        $script:PathChanged = $true
    }
    Write-Journal -Phase 'path-handled'
    Invoke-MaybeFail -Point 'after_path_update'
    if ((Get-ManagedJunctionTarget -LiteralPath $ActivePath -VersionsPath $VersionsDir -Label 'active path') -ine $script:VersionDir) {
        throw 'The active path changed before commit'
    }
    foreach ($Name in $EntryNames) {
        if ((Get-EntryFingerprint -LiteralPath (Join-Path $BinDir $Name)) -cne $StagedEntries[$Name] -or
            (Get-EntryFingerprint -LiteralPath (Join-Path $script:VersionDir $Name)) -cne $StagedEntries[$Name]) {
            throw 'A binary entry changed before commit'
        }
    }
    if ((Get-Layout -LiteralPath $BinLayoutPath -ExpectedRoot $InstallRoot -ExpectedBin $BinDir).Content -cne $LayoutContent) {
        throw 'The binary directory layout changed before commit'
    }
    Write-Journal -Phase 'ready-to-commit'
    Invoke-MaybeFail -Point 'before_commit'
    Write-Journal -Phase 'committed'
    $script:Committed = $true
    $script:VersionInstalled = $false

    try {
        if (-not (Clear-CommittedInstallerTransaction -Transaction $script:TransactionDir -RootPath $InstallRoot -BinPath $BinDir)) {
            throw 'Committed installer journal could not be validated'
        }
        $script:BackupDir = $null
        $script:TransactionDir = $null
        $script:JournalFile = $null
    } catch {
        Write-Warning "Installation completed; backup cleanup will be retried during the next installer run. $($_.Exception.Message)"
    }

    Write-Output "IPGW-Meta installed as one three-entry bundle in $($script:VersionDir)"
    if ($NeedsRepair) { Write-Output 'Restored the managed CLI installation layout.' }
    Write-Output 'Launcher mode was preserved for existing installs; new installs default to meta.'
    try {
        Show-LauncherPathAdvice
    } catch {
        Write-Warning 'Installation completed. Check the launcher path with Get-Command ipgw -All.' -WarningAction Continue
    }
} catch {
    $OriginalError = $_
    if (-not $script:Committed -and (Test-JournalCommitted)) {
        $script:Committed = $true
        Write-Warning 'Installation commit was persisted; recovery cleanup remains pending'
    }
    if (-not $script:Committed) {
        $RollbackErrors = New-Object Collections.Generic.List[string]
        if ($script:PathChanged) {
            try {
                $CurrentUserPath = if ($script:TestMode) {
                    if (Test-Path -LiteralPath $TestPathFile) { [IO.File]::ReadAllText($TestPathFile) } else { '' }
                } else {
                    [Environment]::GetEnvironmentVariable('Path', [EnvironmentVariableTarget]::User)
                }
                if ($CurrentUserPath -cne $NewUserPath) { throw 'Refusing to replace a changed User PATH during rollback' }
                if ($script:TestMode) {
                    if ($OldUserPathExists) {
                        Write-PrivateFile -LiteralPath $TestPathFile -Content $OldUserPath
                    } elseif (Test-Path -LiteralPath $TestPathFile) {
                        Remove-Item -LiteralPath $TestPathFile -Force
                    }
                } else {
                    [Environment]::SetEnvironmentVariable('Path', $(if ($OldUserPathExists) { $OldUserPath } else { $null }), [EnvironmentVariableTarget]::User)
                    $env:Path = $OldProcessPath
                }
            } catch { [void]$RollbackErrors.Add($_.Exception.Message) }
        }
        if ($script:LauncherInstalled) {
            try {
                [void](Assert-RegularFile -LiteralPath $LauncherFile -Label 'installed launcher configuration')
                Remove-Item -LiteralPath $LauncherFile -Force
            } catch { [void]$RollbackErrors.Add($_.Exception.Message) }
        }
        if ($BinLayoutPublished -or $BinLayoutBackedUp) {
            try {
                if ($BinLayoutPublished) {
                    $CurrentLayout = Get-Layout -LiteralPath $BinLayoutPath -ExpectedRoot $InstallRoot -ExpectedBin $BinDir
                    if ($null -eq $CurrentLayout -or $CurrentLayout.Content -cne $LayoutContent) {
                        throw 'Refusing to remove a changed binary directory layout during rollback'
                    }
                    [IO.File]::Delete($BinLayoutPath)
                }
                if ($BinLayoutBackedUp) {
                    [void](Assert-RegularFile -LiteralPath $LayoutBackup -Label 'backed-up CLI installation layout')
                    [IO.File]::Move($LayoutBackup, $BinLayoutPath)
                }
            } catch { [void]$RollbackErrors.Add($_.Exception.Message) }
        }
        if ($script:InstalledEntries.Count -gt 0 -or $script:BackedEntries.Count -gt 0) {
            if (Test-RollbackFailpoint -Point 'before_restore_entry_1') {
                [void]$RollbackErrors.Add('installer rollback failpoint triggered: before_restore_entry_1')
            } else {
                for ($Index = $script:InstalledEntries.Count - 1; $Index -ge 0; $Index--) {
                    $Name = $script:InstalledEntries[$Index]
                    $Destination = Join-Path $BinDir $Name
                    try {
                        if ((Get-EntryFingerprint -LiteralPath $Destination) -cne $StagedEntries[$Name]) {
                            throw 'Refusing to remove an entry that no longer matches the new version'
                        }
                        Remove-Item -LiteralPath $Destination -Force
                    } catch { [void]$RollbackErrors.Add($_.Exception.Message) }
                }
                for ($Index = $script:BackedEntries.Count - 1; $Index -ge 0; $Index--) {
                    $Name = $script:BackedEntries[$Index]
                    try {
                        $Destination = Join-Path $BinDir $Name
                        $BackupEntry = Join-Path $script:BackupDir $Name
                        if (Test-Path -LiteralPath $Destination) { throw 'Binary destination reappeared during rollback' }
                        [void](Assert-RegularFile -LiteralPath $BackupEntry -Label 'backed-up binary entry')
                        [IO.File]::Move($BackupEntry, $Destination)
                    } catch { [void]$RollbackErrors.Add($_.Exception.Message) }
                }
            }
        }
        if ($RollbackErrors.Count -eq 0 -and ($script:ActiveSwitched -or $script:ActiveDetached)) {
            if (Test-RollbackFailpoint -Point 'before_restore_active') {
                [void]$RollbackErrors.Add('installer rollback failpoint triggered: before_restore_active')
            } else {
                try {
                    if ($script:ActiveSwitched) {
                        $CurrentTarget = Get-ManagedJunctionTarget -LiteralPath $ActivePath -VersionsPath $VersionsDir -Label 'active path'
                        if (-not [string]::Equals($CurrentTarget, $script:VersionDir, [StringComparison]::OrdinalIgnoreCase)) {
                            throw 'Active path no longer selects the new version'
                        }
                        Remove-SafeTree -LiteralPath $ActivePath
                    }
                    if ($script:ActiveDetached) {
                        $Previous = Join-Path $script:TransactionDir 'active.previous'
                        if (Test-Path -LiteralPath $ActivePath) { throw 'Active path reappeared during rollback' }
                        [void](Get-ManagedJunctionTarget -LiteralPath $Previous -VersionsPath $VersionsDir -Label 'previous active path')
                        Move-Item -LiteralPath $Previous -Destination $ActivePath
                    }
                } catch { [void]$RollbackErrors.Add($_.Exception.Message) }
            }
        }
        if ($RollbackErrors.Count -eq 0 -and $script:VersionInstalled) {
            if (Test-RollbackFailpoint -Point 'before_remove_new_version') {
                [void]$RollbackErrors.Add('installer rollback failpoint triggered: before_remove_new_version')
            } else {
                try {
                    $VersionsPrefix = $VersionsDir.TrimEnd([char[]]'\/') + '\'
                    $Leaf = Split-Path -Leaf $script:VersionDir
                    if (-not $script:VersionDir.StartsWith($VersionsPrefix, [StringComparison]::OrdinalIgnoreCase) -or
                        $Leaf -cnotmatch '^[0-9a-f]{16}-[0-9]{14}-[0-9a-f]{8}$') {
                        throw 'Refusing to remove an unexpected rollback version path'
                    }
                    Assert-PrivateDirectory -LiteralPath $script:VersionDir -Label 'rollback version directory'
                    Remove-SafeTree -LiteralPath $script:VersionDir
                    $script:VersionInstalled = $false
                } catch { [void]$RollbackErrors.Add($_.Exception.Message) }
            }
        }
        if ($RollbackErrors.Count -eq 0) {
            try {
                if ($null -ne $script:BackupDir -and (Test-Path -LiteralPath $script:BackupDir)) {
                    Remove-SafeTree -LiteralPath $script:BackupDir
                    $script:BackupDir = $null
                }
                if ($null -ne $script:TransactionDir -and (Test-Path -LiteralPath $script:TransactionDir)) {
                    Remove-SafeTree -LiteralPath $script:TransactionDir
                    $script:TransactionDir = $null
                    $script:JournalFile = $null
                }
            } catch { [void]$RollbackErrors.Add($_.Exception.Message) }
        }
        if ($RollbackErrors.Count -gt 0) {
            $RollbackFailed = $true
            foreach ($RollbackError in $RollbackErrors) { Write-Warning $RollbackError }
            Write-Warning 'Rollback was incomplete; recovery materials remain under the install root'
        }
    }
    throw $OriginalError
} finally {
    try {
        if ($null -ne $ActiveNext -and (Test-Path -LiteralPath $ActiveNext)) { Remove-SafeTree -LiteralPath $ActiveNext }
        if ($null -ne $EntryNext -and (Test-Path -LiteralPath $EntryNext)) { Remove-SafeTree -LiteralPath $EntryNext }
        if ($null -ne $BinLayoutNext -and (Test-Path -LiteralPath $BinLayoutNext)) { Remove-SafeTree -LiteralPath $BinLayoutNext }
        if ($null -ne $LauncherTemp -and (Test-Path -LiteralPath $LauncherTemp)) { Remove-SafeTree -LiteralPath $LauncherTemp }
        if (-not $RollbackFailed -and $null -ne $script:Stage -and (Test-Path -LiteralPath $script:Stage)) {
            Remove-SafeTree -LiteralPath $script:Stage
        }
        if (Test-Path -LiteralPath $AcquisitionDir) { Remove-SafeTree -LiteralPath $AcquisitionDir }
        if ($script:TestMode -and (Test-Path -LiteralPath $TempParent)) {
            $Children = @(Get-ChildItem -LiteralPath $TempParent -Force)
            if ($Children.Count -eq 0) { Remove-Item -LiteralPath $TempParent -Force }
        }
    } finally {
        Remove-InstallerLocks
    }
}
