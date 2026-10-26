@echo off
setlocal
cd /d "%~dp0"
set HTTP_ADDR=:8081
echo Starting Industrial test server on http://127.0.0.1:8081
echo Attendance overtime report: http://127.0.0.1:8081/reports/attendance-overtime
echo.
go run .\cmd\server
echo.
echo Server stopped. If SESSION_SECRET is required, set it in this Command Prompt before running this file.
pause
