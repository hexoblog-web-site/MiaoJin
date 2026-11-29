@echo off
chcp 65001 >nul
cd /d "%~dp0source"
echo 正在编译 描金 MiaoJin ...
go build -ldflags="-H windowsgui -s -w" -o ..\miaojin.exe .
if errorlevel 1 (
  echo.
  echo 编译失败，请确认已安装 Go 1.21+ 并加入 PATH。
  pause
  exit /b 1
)
echo.
echo 编译完成：%~dp0miaojin.exe
pause
