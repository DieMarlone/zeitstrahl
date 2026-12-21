package installation

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
)

const uninstallSchluessel = `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\Zeitstrahl`

// Pfade gehen über Umgebungsvariablen ins Skript, dann stört kein Leerzeichen oder Apostroph im Benutzernamen
const verknuepfungAnlegen = `
$ws = New-Object -ComObject WScript.Shell
foreach ($ort in @('Desktop', 'Programs')) {
  $l = $ws.CreateShortcut((Join-Path ([Environment]::GetFolderPath($ort)) 'Zeitstrahl.lnk'))
  $l.TargetPath = $env:ZS_EXE
  $l.WorkingDirectory = $env:ZS_ORDNER
  $l.IconLocation = $env:ZS_ICO + ',0'
  $l.Description = 'Musik-Partyspiel: Song hören, Jahr schätzen, einsortieren'
  $l.Save()
  if (-not (Test-Path $l.FullName)) { Write-Error ('nicht angelegt: ' + $l.FullName); exit 1 }
}
`

const verknuepfungEntfernen = `
foreach ($ort in @('Desktop', 'Programs')) {
  Remove-Item -Force -ErrorAction SilentlyContinue (Join-Path ([Environment]::GetFolderPath($ort)) 'Zeitstrahl.lnk')
}
`

func powershell(skript string, env ...string) error {
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", skript)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, out)
	}
	return nil
}

func windowsEinrichten(e *Ergebnis, icon512 []byte, version string) error {
	ico := filepath.Join(e.Ordner, "zeitstrahl.ico")
	daten, err := ICO(icon512)
	if err != nil {
		return err
	}
	if err := os.WriteFile(ico, daten, 0o644); err != nil {
		return err
	}
	if err := powershell(verknuepfungAnlegen, "ZS_EXE="+e.Exe, "ZS_ORDNER="+e.Ordner, "ZS_ICO="+ico); err != nil {
		e.Hinweise = append(e.Hinweise, "Desktop-Symbol ging nicht: "+err.Error())
	} else {
		e.Desktop, e.Menue = true, true
	}

	groesse := 0
	if fi, err := os.Stat(e.Exe); err == nil {
		groesse = int(fi.Size() / 1024)
	}
	werte := [][3]string{
		{"DisplayName", "REG_SZ", "Zeitstrahl"},
		{"DisplayVersion", "REG_SZ", version},
		{"Publisher", "REG_SZ", "Zeitstrahl"},
		{"DisplayIcon", "REG_SZ", ico},
		{"InstallLocation", "REG_SZ", e.Ordner},
		{"UninstallString", "REG_SZ", `"` + e.Exe + `" deinstallieren`},
		{"NoModify", "REG_DWORD", "1"},
		{"NoRepair", "REG_DWORD", "1"},
		{"EstimatedSize", "REG_DWORD", strconv.Itoa(groesse)},
	}
	for _, w := range werte {
		if err := exec.Command("reg", "add", uninstallSchluessel, "/v", w[0], "/t", w[1], "/d", w[2], "/f").Run(); err != nil {
			e.Hinweise = append(e.Hinweise, "Eintrag unter „Apps“ ging nicht, deinstallieren geht dann mit: zeitstrahl.exe deinstallieren")
			break
		}
	}
	return nil
}

func windowsEntfernen(ordner string, daten bool) error {
	powershell(verknuepfungEntfernen)
	exec.Command("reg", "delete", uninstallSchluessel, "/f").Run()
	// Die laufende .exe kann sich nicht selbst löschen: PowerShell wartet kurz und räumt dann auf
	skript := `Start-Sleep -Seconds 2
Remove-Item -Force -ErrorAction SilentlyContinue (Join-Path $env:ZS_ORDNER 'zeitstrahl.exe'), (Join-Path $env:ZS_ORDNER 'zeitstrahl.ico'), (Join-Path $env:ZS_ORDNER 'zeitstrahl.exe.alt')
if ($env:ZS_DATEN -eq '1') { Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $env:ZS_ORDNER } elseif (-not (Get-ChildItem $env:ZS_ORDNER)) { Remove-Item -Force $env:ZS_ORDNER }`
	d := "0"
	if daten {
		d = "1"
	}
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-ExecutionPolicy", "Bypass", "-Command", skript)
	cmd.Env = append(os.Environ(), "ZS_ORDNER="+ordner, "ZS_DATEN="+d)
	return cmd.Start()
}
