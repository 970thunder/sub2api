param([string]$Destination = "$env:TEMP\hyconsole-out", [string]$KeyDirectory="$env:LOCALAPPDATA\HyModel\Signing")
$ErrorActionPreference='Stop'
Set-Location $PSScriptRoot
$bt=Join-Path $env:ANDROID_HOME 'build-tools\35.0.0'
$android=Join-Path $env:ANDROID_HOME 'platforms\android-36\android.jar'
function Invoke-CheckedProgram([string]$program,[string[]]$parameters){
 & $program @parameters
 if($LASTEXITCODE -ne 0){throw "Tool failed: $program ($LASTEXITCODE)"}
}
$work=Join-Path $env:TEMP ("hyconsole-build-"+[guid]::NewGuid().ToString('N'))
foreach($d in @("$work\classes","$work\dex","$work\java",$KeyDirectory,$Destination)){[void][IO.Directory]::CreateDirectory($d)}
$store=Join-Path $KeyDirectory 'hyconsole.p12'
$pass=Join-Path $KeyDirectory 'hyconsole.dpapi'
Add-Type -AssemblyName System.Security
try {
 if(!(Test-Path -LiteralPath $store)){
  if(Test-Path -LiteralPath $pass){throw 'Keystore missing. Restore the original signing pair.'}
  $buf=New-Object byte[] 36
  [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($buf)
  $env:HY_LOCAL_SIGNING_PASS=[Convert]::ToBase64String($buf)
  [IO.File]::WriteAllBytes($pass,[Security.Cryptography.ProtectedData]::Protect($buf,$null,[Security.Cryptography.DataProtectionScope]::CurrentUser))
  Invoke-CheckedProgram keytool @('-genkeypair','-alias','console','-keystore',$store,'-storetype','PKCS12','-storepass:env','HY_LOCAL_SIGNING_PASS','-dname','CN=HyModel Console','-keyalg','RSA','-keysize','3072','-validity','10950')
 }else{
  $env:HY_LOCAL_SIGNING_PASS=[Convert]::ToBase64String([Security.Cryptography.ProtectedData]::Unprotect([IO.File]::ReadAllBytes($pass),$null,[Security.Cryptography.DataProtectionScope]::CurrentUser))
 }
 Invoke-CheckedProgram "$bt\aapt2.exe" @('compile','--dir','res','-o',"$work\res.zip")
 Invoke-CheckedProgram "$bt\aapt2.exe" @('link','--manifest','AndroidManifest.xml','-I',$android,'--java',"$work\java",'-o',"$work\base.apk","$work\res.zip")
 $sources=(Get-ChildItem -Path 'src',"$work\java" -Filter '*.java' -Recurse).FullName
 Invoke-CheckedProgram javac (@('-encoding','UTF-8','-source','8','-target','8','-bootclasspath',"$android;$bt\core-lambda-stubs.jar",'-d',"$work\classes")+$sources)
 Invoke-CheckedProgram jar @('cf',"$work\classes.jar",'-C',"$work\classes",'.')
 Invoke-CheckedProgram "$bt\d8.bat" @('--release','--lib',$android,'--min-api','30','--output',"$work\dex","$work\classes.jar")
 Invoke-CheckedProgram jar @('uf',"$work\base.apk",'-C',"$work\dex",'classes.dex')
 Invoke-CheckedProgram "$bt\zipalign.exe" @('-f','-p','4',"$work\base.apk","$work\aligned.apk")
 $out=Join-Path $Destination 'HyModel-Console-1.0.0.apk'
 Invoke-CheckedProgram "$bt\apksigner.bat" @('sign','--ks',$store,'--ks-key-alias','console','--ks-pass','env:HY_LOCAL_SIGNING_PASS','--out',$out,"$work\aligned.apk")
 Invoke-CheckedProgram "$bt\apksigner.bat" @('verify','--verbose','--print-certs',$out)
 Get-FileHash $out
}finally{
 Remove-Item Env:HY_LOCAL_SIGNING_PASS -ErrorAction SilentlyContinue
}
