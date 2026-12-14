@echo off
setlocal
rem Runs import-data.jmx without the JMeter window (no theme crash), then builds an HTML report.
rem Usage:  run-import.bat                 (normal speed: 9 client sign-ups a minute)
rem         run-import.bat fast            (500 a minute; set AUTH_RATE_PER_MINUTE=600 in backend\.env first)
rem Set JMETER_HOME if JMeter is not in one of the folders below.

if not defined JMETER_HOME if exist "C:\apache-jmeter-5.6.3\bin\jmeter.bat" set "JMETER_HOME=C:\apache-jmeter-5.6.3"
if not defined JMETER_HOME if exist "C:\Program Files\apache-jmeter-5.6.3\bin\jmeter.bat" set "JMETER_HOME=C:\Program Files\apache-jmeter-5.6.3"
if not defined JMETER_HOME (
  echo Could not find JMeter. Run:  set JMETER_HOME=C:\path\to\apache-jmeter-5.6.3
  exit /b 1
)

set "HERE=%~dp0"
cd /d "%HERE%"

for /f %%t in ('powershell -NoProfile -Command "Get-Date -Format yyyyMMdd-HHmmss"') do set "STAMP=%%t"
set "OUT=%HERE%results\%STAMP%"
mkdir "%OUT%" >nul 2>&1

set "SPEED="
if /i "%~1"=="fast" set "SPEED=-Jregister_per_minute=500"

echo Importing with JMeter from %JMETER_HOME%
echo Results: %OUT%
call "%JMETER_HOME%\bin\jmeter.bat" -n -t "%HERE%import-data.jmx" %SPEED% ^
  -l "%OUT%\results.jtl" -j "%OUT%\jmeter.log" -e -o "%OUT%\report" ^
  -Jjmeter.save.saveservice.output_format=csv -Jjmeter.save.saveservice.assertion_results_failure_message=true

echo.
echo Failed rows (if any):
powershell -NoProfile -Command "$r = Import-Csv '%OUT%\results.jtl'; $bad = $r | Where-Object { $_.success -eq 'false' }; '{0} requests, {1} failed' -f $r.Count, @($bad).Count; $bad | ForEach-Object { ' - ' + $_.label + ' : ' + $_.failureMessage + ' ' + $_.responseMessage }"
echo.
echo Full report: %OUT%\report\index.html
endlocal
