@echo off
setlocal
rem Runs import-data.jmx without the JMeter window (no theme crash), then builds an HTML report.
rem Usage:  run-import.bat                          local API (http://localhost:4000), demo admin login
rem         run-import.bat chargespot.limogo.xyz    a server over HTTPS; asks for that server's admin login
rem         add "fast" to either for 500 sign-ups a minute (raise AUTH_RATE_PER_MINUTE on the API first)
rem Set JMETER_HOME if JMeter is not in one of the folders below.

if not defined JMETER_HOME if exist "C:\apache-jmeter-5.6.3\bin\jmeter.bat" set "JMETER_HOME=C:\apache-jmeter-5.6.3"
if not defined JMETER_HOME if exist "C:\Program Files\apache-jmeter-5.6.3\bin\jmeter.bat" set "JMETER_HOME=C:\Program Files\apache-jmeter-5.6.3"
if not defined JMETER_HOME (
  echo Could not find JMeter. Run:  set JMETER_HOME=C:\path\to\apache-jmeter-5.6.3
  exit /b 1
)

set "HERE=%~dp0"
cd /d "%HERE%"

set "SPEED="
set "SERVER="
:args
if "%~1"=="" goto argsdone
if /i "%~1"=="fast" (set "SPEED=-Jregister_per_minute=500") else (set "SERVER=%~1")
shift
goto args
:argsdone

for /f %%t in ('powershell -NoProfile -Command "Get-Date -Format yyyyMMdd-HHmmss"') do set "STAMP=%%t"
set "OUT=%HERE%results\%STAMP%"
mkdir "%OUT%" >nul 2>&1

set "TARGET="
if not defined SERVER goto run
rem Server login goes into a temporary properties file (never on the command line), deleted after the run.
set "PROPS=%OUT%\server.properties"
powershell -NoProfile -Command ^
  "$e = Read-Host 'Admin email on %SERVER%';" ^
  "$p = [Runtime.InteropServices.Marshal]::PtrToStringBSTR([Runtime.InteropServices.Marshal]::SecureStringToBSTR((Read-Host 'Admin password' -AsSecureString)));" ^
  "$esc = { param($v) $v.Replace('\','\\') };" ^
  "[IO.File]::WriteAllLines('%PROPS%', @('protocol=https','host=%SERVER%','port=443',('admin_email=' + (& $esc $e)),('admin_password=' + (& $esc $p))))"
if errorlevel 1 exit /b 1
set "TARGET=-q "%PROPS%""

:run
if defined SERVER (echo Importing into https://%SERVER% with JMeter from %JMETER_HOME%) else (echo Importing into http://localhost:4000 with JMeter from %JMETER_HOME%)
echo Results: %OUT%
call "%JMETER_HOME%\bin\jmeter.bat" -n -t "%HERE%import-data.jmx" %TARGET% %SPEED% ^
  -l "%OUT%\results.jtl" -j "%OUT%\jmeter.log" -e -o "%OUT%\report" ^
  -Jjmeter.save.saveservice.output_format=csv -Jjmeter.save.saveservice.assertion_results_failure_message=true
if defined PROPS del /q "%PROPS%" >nul 2>&1

echo.
echo Failed rows (if any):
powershell -NoProfile -Command "$r = Import-Csv '%OUT%\results.jtl'; $bad = $r | Where-Object { $_.success -eq 'false' }; '{0} requests, {1} failed' -f $r.Count, @($bad).Count; $bad | ForEach-Object { ' - ' + $_.label + ' : ' + $_.failureMessage + ' ' + $_.responseMessage }"
echo.
echo Full report: %OUT%\report\index.html
endlocal
