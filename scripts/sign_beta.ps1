using namespace System.Security.Cryptography
# Requires PowerShell 7 on Windows. The key stays in the current user's CNG store.
param([Parameter(Mandatory)][string]$Directory)
$ErrorActionPreference = 'Stop'
$root = (Resolve-Path $Directory).Path
$keyName = 'KIKI-LLM-Gateway-Beta-v1'
if (![CngKey]::Exists($keyName)) {
    $options = [CngKeyCreationParameters]::new()
    $options.ExportPolicy = [CngExportPolicies]::None
    $options.KeyUsage = [CngKeyUsages]::Signing
    $options.Parameters.Add([CngProperty]::new('Length',[BitConverter]::GetBytes(3072),[CngPropertyOptions]::None))
    [CngKey]::Create([CngAlgorithm]::Rsa,$keyName,$options).Dispose()
}
$key = [CngKey]::Open($keyName)
$rsa = [RSACng]::new($key)
try {
    $names = foreach ($line in Get-Content "$root/SHA256SUMS") {
        if ($line -cnotmatch '^([0-9a-f]{64})  (release\.json|kiki-v[\d.]+-beta\.\d+-(windows-amd64\.zip|linux-amd64\.tar\.gz))$') {throw 'Invalid checksum record'}
        $name = $Matches[2]
        if ((Get-FileHash "$root/$name").Hash -ne $Matches[1]) {throw "Checksum mismatch $name"}
        $name
    }
    if (($names | Sort-Object -Unique).Count -ne 3) {throw 'Missing artifacts'}
    [IO.File]::WriteAllText("$root/beta-public.pem",$rsa.ExportSubjectPublicKeyInfoPem()+"`n")
    foreach ($name in @($names) + 'SHA256SUMS') {
        $bytes = [IO.File]::ReadAllBytes("$root/$name")
        $sig = $rsa.SignData($bytes,[HashAlgorithmName]::SHA256,[RSASignaturePadding]::Pkcs1)
        [IO.File]::WriteAllBytes("$root/$name.sig",$sig)
    }
    (Get-FileHash "$root/beta-public.pem").Hash
} finally {
    $rsa.Dispose()
    $key.Dispose()
}
