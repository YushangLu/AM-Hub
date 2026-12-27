# A local build follows the current release notes. CI also requires an exact tag match.
[CmdletBinding()]
param([string]$Tag)

$ErrorActionPreference = 'Stop'
$notes = Join-Path $PSScriptRoot 'RELEASE_NOTES.md'
$heading = Get-Content -LiteralPath $notes -Encoding UTF8 -TotalCount 1
if ($heading -cnotmatch '^# AM Hub (v[0-9]{4}\.[0-9]{2}\.[0-9]{2}\.[0-9]{1,5})\s') {
    throw 'Expected RELEASE_NOTES.md to start with "# AM Hub vYYYY.MM.DD.N ".'
}
$notesTag = $Matches[1]
if ($PSBoundParameters.ContainsKey('Tag') -and $Tag -cne $notesTag) {
    throw "Release tag '$Tag' does not match the release notes for '$notesTag'."
}
$version = $notesTag.Substring(1)
$null = [datetime]::ParseExact($version.Substring(0, 10), 'yyyy.MM.dd', [cultureinfo]::InvariantCulture)
if ([int]$version.Split('.')[3] -gt 65535) {
    throw 'Windows version components must fit in 16 bits.'
}
$version
