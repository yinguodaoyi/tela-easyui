@echo off
rem tela MiniMax-H3 launcher shim: tela-h3.cmd t2v|i2v|ref2v [tela flags...]
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0tela-h3.ps1" %*
