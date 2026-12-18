package main

import (
	"os"
	"path/filepath"
	"strings"
)

// appVersion identifies this GUI build. It is printed by --version and used in
// the release package name; keep it in sync with the development log.
const appVersion = "0.1.4"

// vcRedistDLLs are the Microsoft C++ runtime files tela.exe and tela.dll import.
// A green package ships copies in bin\ so the engine also starts on machines
// that have no Visual C++ redistributable installed.
var vcRedistDLLs = []string{
	"msvcp140.dll",
	"msvcp140_atomic_wait.dll",
	"vcruntime140.dll",
	"vcruntime140_1.dll",
}

// missingVCRuntime lists runtime DLLs that cannot be resolved next to the
// engine (bin\) or from the system directories. Empty means tela.exe can load.
func missingVCRuntime(s Settings) []string {
	sys := os.Getenv("SystemRoot")
	if strings.TrimSpace(sys) == "" {
		sys = `C:\Windows`
	}
	roots := []string{
		filepath.Dir(s.ExePath()),
		filepath.Join(s.WorkDir, "bin"),
		filepath.Join(sys, "System32"),
		filepath.Join(sys, "SysWOW64"),
	}
	var miss []string
	for _, dll := range vcRedistDLLs {
		found := false
		for _, root := range roots {
			if strings.TrimSpace(root) != "" && fileExists(filepath.Join(root, dll)) {
				found = true
				break
			}
		}
		if !found {
			miss = append(miss, dll)
		}
	}
	return miss
}

// vcRuntimeHint is the actionable text appended when the runtime is missing.
func vcRuntimeHint(miss []string) string {
	if len(miss) == 0 {
		return ""
	}
	return L("\r\n\r\n缺少 Microsoft Visual C++ 运行库："+strings.Join(miss, ", ")+
		"\r\n渲染引擎无法启动。请把绿色包 bin\\ 里的这几个 DLL 放在 tela.exe 旁边，"+
		"\r\n或安装 VC++ 2015-2022 x64 运行库：https://aka.ms/vs/17/release/vc_redist.x64.exe",
		"\r\n\r\nMissing Microsoft Visual C++ runtime: "+strings.Join(miss, ", ")+
			"\r\nThe render engine cannot start. Copy these DLLs from the package's bin\\ folder next to tela.exe, "+
			"\r\nor install the VC++ 2015-2022 x64 redistributable: https://aka.ms/vs/17/release/vc_redist.x64.exe")
}
